package db

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const recordExt = ".json"

// statPath is os.Stat, a variable so that a test can give the errors that a
// real file system gives only on some systems or to some users.
var statPath = os.Stat

// jsonStore keeps one JSON file per record in a single directory.
//
// The layout (<dir>/<id>.json, tab-indented) is the one written by
// golang-scribble, which earlier versions used, so existing libraries are
// read and updated in place.
type jsonStore struct {
	dir string
}

// write saves a record under the given ID, replacing any previous version.
// The data goes to a temporary file first so a failed write cannot leave a
// truncated record behind. If that file cannot replace the record, it is
// removed.
//
// The temporary file is a detail of how the record is written, so an error
// names the directory of the records instead of it. The name of the record
// file is left out as well: for a new record it is a random ID that nobody
// has seen.
func (s *jsonStore) write(id string, v interface{}) error {
	if id == "" {
		return fmt.Errorf("cannot save a record without an ID")
	}
	if err := os.MkdirAll(s.dir, 0755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(v, "", "\t")
	if err != nil {
		return err
	}

	finalPath := filepath.Join(s.dir, id+recordExt)
	tmpPath := finalPath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return s.writeError(err)
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		os.Remove(tmpPath)
		return s.writeError(err)
	}
	return nil
}

// writeError describes a failure to write a record file: where the records
// are and the reason, without the system call and the file name of err. The
// operating system error stays in the chain.
func (s *jsonStore) writeError(err error) error {
	var pathErr *fs.PathError
	var linkErr *os.LinkError
	switch {
	case errors.As(err, &pathErr):
		err = pathErr.Err
	case errors.As(err, &linkErr):
		err = linkErr.Err
	}

	return fmt.Errorf("cannot write to %s: %w", s.dir, err)
}

// storedRecord is one record file: its name and either its raw contents or
// the error that prevented reading it.
type storedRecord struct {
	name string
	data []byte
	err  error
}

// readAll returns every record file. It returns an error if the directory
// cannot be listed; that includes a directory that does not exist yet, i.e.
// nothing has ever been saved. A single file that cannot be read does not
// stop the others from being returned: its error is in its storedRecord.
func (s *jsonStore) readAll() ([]storedRecord, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}

	var records []storedRecord
	for _, entry := range entries {
		// Skip anything that is not a record, such as a leftover temporary
		// file from an interrupted write.
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), recordExt) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.dir, entry.Name()))
		records = append(records, storedRecord{name: entry.Name(), data: data, err: err})
	}
	return records, nil
}

// absent reports whether an error of readAll only means that the directory
// does not exist yet, so the library is empty.
//
// It is not absent if a file is in the place of the directory or of one of
// its parents: nothing can ever be saved there. Linux and macOS report that
// with an error of its own, but Windows reports it as "not found", so the
// error alone is not enough and the nearest thing that does exist is looked
// at.
func (s *jsonStore) absent(err error) bool {
	if !errors.Is(err, fs.ErrNotExist) {
		return false
	}

	for dir := s.dir; ; {
		stat, statErr := statPath(dir)
		if statErr == nil {
			return stat.IsDir()
		}
		if !errors.Is(statErr, fs.ErrNotExist) {
			return false
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return true
		}
		dir = parent
	}
}

// remove deletes the record with the given ID.
func (s *jsonStore) remove(id string) error {
	if id == "" {
		return fmt.Errorf("cannot delete a record without an ID")
	}
	return os.Remove(filepath.Join(s.dir, id+recordExt))
}

// newID returns a random (version 4) UUID in its usual text form.
func newID() string {
	var b [16]byte
	// crypto/rand.Read never returns an error on supported Go versions.
	rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40 // version 4
	b[8] = b[8]&0x3f | 0x80 // RFC 4122 variant
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

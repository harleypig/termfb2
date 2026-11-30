package db

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const recordExt = ".json"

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
// truncated record behind.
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
		return err
	}
	return os.Rename(tmpPath, finalPath)
}

// readAll returns the raw contents of every record. It returns an error if
// the directory does not exist yet, i.e. nothing has ever been saved.
func (s *jsonStore) readAll() ([][]byte, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}

	var records [][]byte
	for _, entry := range entries {
		// Skip anything that is not a record, such as a leftover temporary
		// file from an interrupted write.
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), recordExt) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		records = append(records, data)
	}
	return records, nil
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

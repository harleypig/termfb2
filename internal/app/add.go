package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	cf "github.com/harleypig/termreader/internal/config"
	"github.com/harleypig/termreader/internal/db"
)

// Adding books to the library without opening them (issue #162): the
// command line's -add.

// addWidth is the width the text of a book added to the library is
// formatted for: that of the reader in a terminal of 80 columns. The
// record keeps the number of lines at that width; the reader finds the
// place at any width, and the first save at another width puts in the
// number of lines there.
const addWidth = 78

// AddedBooks counts what AddBooks did.
type AddedBooks struct {
	// Added is the number of books that were added to the library.
	Added int
	// Present is the number of books that were in the library already and
	// were left as they were.
	Present int
	// Unreadable is the number of files that could not be added: a file
	// that looked like a book and could not be read, a file named that is
	// not a book, a file whose name the library cannot keep, a directory
	// that could not be read, and a name that does not exist.
	Unreadable int
	// Missing is the number of names given that do not exist; they are
	// counted in Unreadable too.
	Missing int
}

// AddError is why a file named, or found below a directory named, was not
// added to the library.
type AddError struct {
	// Path is the open path of the file.
	Path string
	// Err is the reason, without the name of the file.
	Err error
}

// Error names the file with each byte of its path that is not UTF-8 as
// \x and two hex digits.
func (e *AddError) Error() string {
	return "cannot add " + shownPath(e.Path) + ": " + e.Err.Error()
}

func (e *AddError) Unwrap() error {
	return e.Err
}

// errNameNotUTF8 is why a file whose stored path is not valid UTF-8 is not
// added: the library replaces the bytes that are not, so the record would
// never be found by the name of the file, nor open it.
//
// ICEBOX: 2026-12-02 - books whose file name is not valid UTF-8 (Latin-1,
// CP1251, KOI8-R names, U+FFFD, invalid encoding, mojibake) cannot be
// kept in the library; -add refuses them rather than store a broken
// record (issue #162). Revisit when the record store keeps such paths;
// then drop this check to add them.
var errNameNotUTF8 = errors.New("its name is not valid UTF-8, and the library keeps only names that are")

// shownPath returns path as it can be shown: as it is, with each byte that
// is not UTF-8 as \x and two hex digits.
func shownPath(path string) string {
	if utf8.ValidString(path) {
		return path
	}

	var shown strings.Builder
	for i := 0; i < len(path); {
		r, size := utf8.DecodeRuneInString(path[i:])
		if r == utf8.RuneError && size == 1 {
			fmt.Fprintf(&shown, `\x%02x`, path[i])
		} else {
			shown.WriteString(path[i : i+size])
		}
		i += size
	}
	return shown.String()
}

// AddBooks adds the books named by paths, and every book below the
// directories among them, to the library of conf, without showing them.
// paths are names from the command line (see ResolveBookPath).
//
// What a book is, is told from the content of a file, as when it is opened
// (ReadBook). A file below a directory that is no book at all is passed over
// without a word; one that was meant to be a book and cannot be read is
// told. Symbolic links to files are followed, those to directories are not.
//
// A book that is in the library already, under any spelling of its name,
// is left as it is and is not read. A new record is the one opening the
// book would make (Session.Start), at its first line, in a reader addWidth
// characters wide that shows none of it: not completed, not at its end.
//
// tell is given each thing to say on the way, in order: an *AddError for a
// file that was not added, a *DamagedBookError for a book that was added
// and is read in part only, a *TidyLibraryError for a record that could not
// be moved to the stored name of its book, and a *db.SkippedRecordsError
// for damaged records of the library, which is a warning.
//
// The error is a failure of the library: it cannot be read, or a record
// cannot be written, which ends the adding. The counts tell what was done
// up to then. The library must be on (conf.UseDb).
func AddBooks(conf *cf.Config, paths []string, tell func(error)) (AddedBooks, error) {
	s := &Session{conf: *conf}

	// Session.OpenLibrary without its look at the book files, which only
	// the list of the library shows.
	library, err := db.InitDb(s.conf.Dir())
	var skipped *db.SkippedRecordsError
	if err != nil && !errors.As(err, &skipped) {
		return AddedBooks{}, err
	}
	if err != nil {
		tell(err)
	}

	s.library = library
	if err := s.tidyLibrary(); err != nil {
		for _, part := range splitErrors(err) {
			tell(part)
		}
	}

	a := adder{s: s, tell: tell}
	for _, path := range paths {
		if err := a.addPath(ResolveBookPath(path)); err != nil {
			return a.counts, err
		}
	}

	return a.counts, nil
}

// splitErrors returns the parts of an error of JoinErrors.
func splitErrors(err error) []error {
	if joined, ok := err.(joinedError); ok {
		return joined
	}
	return []error{err}
}

// adder is a run of AddBooks.
type adder struct {
	s      *Session
	tell   func(error)
	counts AddedBooks
}

// unreadable tells why the file path was not added, and counts it.
func (a *adder) unreadable(path string, err error) {
	var openErr *bookOpenError
	if errors.As(err, &openErr) {
		err = openErr.reason
	}
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		err = pathErr.Err
	}

	a.counts.Unreadable++
	a.tell(&AddError{Path: path, Err: err})
}

// addPath adds a name given: a book, or the books below a directory. The
// error is a failure of the library.
func (a *adder) addPath(path string) error {
	stat, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			a.counts.Missing++
		}
		a.unreadable(path, err)
		return nil
	}

	if !stat.IsDir() {
		return a.addFile(path, true)
	}

	return filepath.WalkDir(path, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			a.unreadable(name, err)
			return nil
		}
		if !a.isFile(name, entry) {
			return nil
		}
		return a.addFile(name, false)
	})
}

// isFile tells whether an entry found below a directory is a file to look
// at: a regular file, or a symbolic link to one. Anything else, a device or
// a named pipe that opening would wait on, is passed over.
func (a *adder) isFile(name string, entry fs.DirEntry) bool {
	if entry.Type().IsRegular() {
		return true
	}
	if entry.Type()&fs.ModeSymlink == 0 {
		return false
	}

	stat, err := os.Stat(name)
	return err == nil && stat.Mode().IsRegular()
}

// addFile adds the book in the file path, unless the library has it. A file
// that is no book is told only if it was named (named), not found below a
// directory. The error is a failure of the library.
func (a *adder) addFile(path string, named bool) error {
	s := a.s
	if _, found := s.libraryRecord(path); found {
		a.counts.Present++
		return nil
	}

	book, err := ReadBook(path)
	if err != nil {
		var notBook *notBookError
		if named || !errors.As(err, &notBook) {
			a.unreadable(path, err)
		}
		return nil
	}

	s.file = BookStoredPath(&s.conf, path)
	if !utf8.ValidString(s.file) {
		a.unreadable(path, errNameNotUTF8)
		return nil
	}
	if err := s.setBook(book, s.layout(addWidth)); err != nil {
		a.unreadable(path, err)
		return nil
	}
	s.stampFile(path)
	s.showAt(0, s.rowPlace(0))
	// setBook keeps the damage for Finish, which this session has not
	s.failures = nil

	if err := s.recordBook(); err != nil {
		return err
	}

	a.counts.Added++
	if book.damage != nil {
		a.tell(book.damage)
	}
	return nil
}

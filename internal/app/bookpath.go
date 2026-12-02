package app

import (
	"path/filepath"
	"runtime"
	"strings"

	"github.com/harleypig/termreader/internal/common"
	cf "github.com/harleypig/termreader/internal/config"
)

// A book has two names.
//
// The open path is absolute and cleaned; it is what the file is opened with.
//
// The stored name is what is saved as the last opened book and as the key of
// the library record, and what the session keeps as the name of its book:
//
//   - normally it is the open path;
//   - in portable mode a book inside the directory tree of the executable is
//     stored relative to that directory, with forward slashes, so that the
//     whole directory can be moved, also between Windows and other systems.
//     A book anywhere else is stored by its open path.
//
// BookOpenPath and BookStoredPath convert between the two, and every place
// that opens, saves or compares a book name goes through them. A relative
// stored name is always relative to the directory of the executable, never
// to the current directory. Only a name typed on the command line is
// relative to the current directory; ResolveBookPath handles that one.
//
// Names written by earlier versions are not canonical: relative in normal
// mode (saved while running from the directory of the executable), or
// absolute but not cleaned. They are never compared as strings: SameBook
// compares open paths, and libraryRecord finds a library record whatever
// spelling it was saved under. A record under such a name is moved to the
// stored name when the library is opened (tidyLibrary), and if that fails,
// when its book is saved to the library (libraryRecordKey).
//
// Symbolic links are not resolved: a book reached through a link and the
// same book reached directly are two books. On Windows names are compared
// without regard to letter case; elsewhere, macOS included, exactly.
//
// Not handled: a relative name with backslashes, saved by an earlier version
// on Windows, read on another system; and on Windows an old stored name
// without a drive letter (\books\a.fb2) or relative to a drive's current
// directory (C:a.fb2).

// absPath is filepath.Abs, a variable so that a test can make it fail: it
// fails only when the current directory cannot be read.
var absPath = filepath.Abs

// ResolveBookPath turns a file name from the command line into the open path
// of the book. A relative name is relative to the current directory. If the
// current directory cannot be read, the name is used as it is, cleaned.
func ResolveBookPath(fileName string) string {
	if fileName == "" {
		return ""
	}

	absName, err := absPath(fileName)
	if err != nil {
		return filepath.Clean(fileName)
	}

	return absName
}

// BookOpenPath returns the open path of a book: absolute and cleaned. name is
// a stored name, of this or an earlier version, or an open path. A relative
// name is relative to the directory of the executable. An empty name stays
// empty.
func BookOpenPath(conf *cf.Config, name string) string {
	if name == "" {
		return ""
	}

	if !filepath.IsAbs(name) {
		name = filepath.Join(conf.BinPath, name)
		if !filepath.IsAbs(name) {
			// The directory of the executable is not known.
			if absName, err := filepath.Abs(name); err == nil {
				return absName
			}
		}
	}

	return filepath.Clean(name)
}

// BookStoredPath returns the stored name of a book: the one to save and to
// use as the library key for a new record. name is an open path or any stored
// name, so the function can be applied to its own result. An empty name stays
// empty.
func BookStoredPath(conf *cf.Config, name string) string {
	openPath := BookOpenPath(conf, name)
	if openPath == "" || !conf.Portable || conf.BinPath == "" {
		return openPath
	}

	// Rel compares the way the operating system does: on Windows without
	// regard to letter case, and paths on different drives give an error.
	rel, err := filepath.Rel(filepath.Clean(conf.BinPath), openPath)
	if err != nil || filepath.IsAbs(rel) || rel == "." || rel == ".." ||
		strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return openPath
	}

	return filepath.ToSlash(rel)
}

// SameBook tells whether two names, stored or open paths in any spelling,
// are the same book file.
func SameBook(conf *cf.Config, name1, name2 string) bool {
	return sameBook(runtime.GOOS, conf, name1, name2)
}

// sameBook is SameBook on the operating system goos, so that the comparison
// of each system can be tested on every one.
func sameBook(goos string, conf *cf.Config, name1, name2 string) bool {
	path1, path2 := BookOpenPath(conf, name1), BookOpenPath(conf, name2)
	if goos == "windows" {
		return strings.EqualFold(path1, path2)
	}

	return path1 == path2
}

// libraryRecord finds the library record of a book. name is an open path or
// a stored name in any spelling. The record is found as well if an earlier
// version saved it under a name that is not canonical; its FilePath is then
// that old name. If the book has a record under its stored name and another
// one under an old name, the one under the stored name is found. Without a
// library nothing is found.
func (s *Session) libraryRecord(name string) (common.BookRecord, bool) {
	if name == "" || s.library == nil {
		return common.BookRecord{}, false
	}

	if b, found := s.library.BookByFilePath(BookStoredPath(&s.conf, name)); found {
		return b, true
	}

	// The library can only be asked for an exact key, so a record under
	// another spelling is looked for among all the books.
	for _, b := range s.library.Books() {
		if SameBook(&s.conf, b.FilePath, name) {
			return b, true
		}
	}

	return common.BookRecord{}, false
}

// tidyLibrary gives every record of the library the stored name of its
// book, and makes one record of the records of one book. Earlier versions
// saved a book under whatever spelling it was opened with, and so could
// save a second record for it; db.FileDb.MergeBooks says what the merged
// record keeps. Only the names are compared, the files are not looked at.
//
// The error tells what could not be changed, a *TidyLibraryError for each
// record; those records stay as they were, and are found under their old
// names all the same.
func (s *Session) tidyLibrary() error {
	var groups [][]string
	group := map[string]int{}
	for _, b := range s.library.Books() {
		key := libraryKey(runtime.GOOS, &s.conf, b.FilePath)
		i, found := group[key]
		if !found {
			i = len(groups)
			group[key] = i
			groups = append(groups, nil)
		}
		groups[i] = append(groups[i], b.FilePath)
	}

	var errs []error
	for _, paths := range groups {
		// On Windows the names of one group can differ in letter case; the
		// stored name of the first is taken. A record under that name is in
		// the group, so MergeBooks can write over it.
		newPath := BookStoredPath(&s.conf, paths[0])
		if len(paths) > 1 || paths[0] != newPath {
			if err := s.library.MergeBooks(paths, newPath); err != nil {
				errs = append(errs, &TidyLibraryError{Err: err})
			}
		}
	}

	return JoinErrors(errs...)
}

// TidyLibraryError is a record of the library that could not be moved to the
// stored name of its book, or merged with the other records of the book,
// when the library was opened (tidyLibrary) or the book saved
// (libraryRecordKey). It is told, and is no failure of the run: the record
// is used under its old name, and the next start tries again.
type TidyLibraryError struct {
	// Err is the error of db.FileDb.MergeBooks.
	Err error
}

func (e *TidyLibraryError) Error() string {
	return e.Err.Error()
}

func (e *TidyLibraryError) Unwrap() error {
	return e.Err
}

// libraryKey returns a text that is the same for two names, stored or open
// paths in any spelling, of one book file on the operating system goos, as
// sameBook compares them. On Windows that is without regard to letter case.
func libraryKey(goos string, conf *cf.Config, name string) string {
	key := BookOpenPath(conf, name)
	if goos == "windows" {
		key = strings.ToLower(key)
	}

	return key
}

// libraryRecordKey returns the key to save a book to the library with: its
// stored name. A record that an earlier version saved under another spelling
// is moved to the stored name first, so that it is updated and no second
// record for the same book appears.
//
// If the record cannot be moved, its old key is returned with a
// *TidyLibraryError, so that the progress can still be saved in it.
func (s *Session) libraryRecordKey(name string) (string, error) {
	stored := BookStoredPath(&s.conf, name)
	b, found := s.libraryRecord(name)
	if !found || b.FilePath == stored {
		return stored, nil
	}

	if err := s.library.MergeBooks([]string{b.FilePath}, stored); err != nil {
		return b.FilePath, &TidyLibraryError{Err: err}
	}

	return stored, nil
}

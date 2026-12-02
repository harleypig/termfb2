package app

import (
	"errors"
	"os"
	"testing"
)

// What TestLibraryGoneWhenTheNameIsInvalid injects, the system reports here:
// Windows rejects a name with a ? in it as ERROR_INVALID_NAME (nameInvalid),
// and the record of such a file is gone, both when the library looks at the
// files and when the book fails to open from the list (issue #152, item 5).
//
// Runs only on Windows, so only in the weekly test on every system
// (cross-platform.yml). Goes red there if Windows reports another error for
// such a name - the first check names the error it saw - or if a record
// with that error is not marked as gone. Not covered: the other characters
// and reserved names (CON, NUL) Windows rejects, which may be reported
// differently.
func TestLibraryGoneWhenWindowsRejectsTheName(t *testing.T) {
	dir := t.TempDir()
	s := goneLibrary(t, dir, []string{"bad?name.fb2"})
	path := s.library.Books()[0].FilePath

	_, statErr := os.Stat(BookOpenPath(&s.conf, path))
	if !errors.Is(statErr, nameInvalid) {
		t.Fatalf("the system reports %v for %s, want ERROR_INVALID_NAME", statErr, path)
	}

	if got := s.LibraryList(); !got.Gone || !s.LibraryGone(0) {
		t.Errorf("LibraryList = %+v, LibraryGone(0) = %v, want the book gone", got, s.LibraryGone(0))
	}

	s.bookOpened(path, nil)
	_, openErr := os.Open(BookOpenPath(&s.conf, path))
	s.bookOpened(path, openErr)
	if !s.LibraryGone(0) {
		t.Errorf("a book whose name the system rejects when it is opened (%v) is not gone", openErr)
	}
}

package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/harleypig/termreader/internal/common"
)

// goneLibrary writes a library with a record for each of these files of
// dir, sorted by title in this order, and returns a session that has opened
// it. Only the files in present are written.
func goneLibrary(t *testing.T, dir string, files []string, present ...string) *Session {
	t.Helper()
	first := sessionIn(t, dir, true)
	if err := first.OpenLibrary(); err != nil {
		t.Fatal(err)
	}
	for i, file := range files {
		record := common.BookRecord{Title: string(rune('A' + i)), Genre: "prose"}
		if err := first.library.SaveBookPlace(filepath.Join(dir, file), 0, 10, common.Place{}, false, false, &record); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range present {
		if err := os.WriteFile(filepath.Join(dir, file), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	s := sessionIn(t, dir, true)
	if err := s.OpenLibrary(); err != nil {
		t.Fatal(err)
	}
	s.library.SetSortMode(common.FIELD_TITLE, true)
	return s
}

// The files of the records are looked at when the library is opened: a
// record whose file is gone is marked in the list and stays in it, and the
// line under the table says so for every cell of its row (#37). A record
// whose file is there is not marked.
func TestLibraryGone(t *testing.T) {
	dir := t.TempDir()
	s := goneLibrary(t, dir, []string{"a.fb2", "b.fb2", "c.fb2"}, "a.fb2", "c.fb2")

	list := s.LibraryList()
	if list.Books != 3 || !list.Gone {
		t.Fatalf("LibraryList = %+v, want 3 books, one of them gone", list)
	}
	for row, want := range []bool{false, true, false} {
		if got := s.LibraryGone(row); got != want {
			t.Errorf("LibraryGone(%d) = %v, want %v", row, got, want)
		}
	}
	for _, row := range []int{-1, 3} {
		if s.LibraryGone(row) {
			t.Errorf("LibraryGone(%d), a row outside the list, = true", row)
		}
	}

	tests := []struct {
		row, col int
		want     string
	}{
		{0, 1, "A"},
		{1, 1, "[file not found] B"},
		{1, 4, "[file not found] prose"},
		// a cell without a text says it all the same
		{1, 5, "[file not found]"},
		{1, -1, ""},
		{2, 1, "C"},
	}
	for _, tt := range tests {
		if got := s.LibraryStatus(tt.row, tt.col); got != tt.want {
			t.Errorf("LibraryStatus(%d, %d) = %q, want %q", tt.row, tt.col, got, tt.want)
		}
	}

	// a filter that hides the book leaves the mark in the list as a whole
	s.library.SetFilter("a.fb2")
	if list := s.LibraryList(); list.Books != 1 || !list.Gone || s.LibraryGone(0) {
		t.Errorf("filtered: LibraryList = %+v, LibraryGone(0) = %v; want the list marked and its row not", list, s.LibraryGone(0))
	}

	// the user removes the record, and the list has no mark any more
	s.library.SetFilter("")
	if _, ask, err := s.AskRemoveBook(1); !ask || err != nil {
		t.Fatalf("AskRemoveBook(1) = %v, %v; want the question", ask, err)
	}
	list, err := s.RemoveAskedBook()
	if err != nil || list.Books != 2 || list.Gone {
		t.Errorf("after the record was removed: LibraryList = %+v, %v; want 2 books and none gone", list, err)
	}
}

// A library whose files are all there has no mark, and neither has a
// session without a look at the files.
func TestLibraryNothingGone(t *testing.T) {
	dir := t.TempDir()
	s := goneLibrary(t, dir, []string{"a.fb2", "b.fb2"}, "a.fb2", "b.fb2")
	if list := s.LibraryList(); list.Gone || s.LibraryGone(0) || s.LibraryGone(1) {
		t.Errorf("LibraryList = %+v, LibraryGone = %v, %v; want nothing gone", list, s.LibraryGone(0), s.LibraryGone(1))
	}

	fake := &Session{library: &fakeDb{books: []common.BookRecord{{Title: "A"}}}}
	if fake.LibraryList().Gone || fake.LibraryGone(0) || fake.LibraryStatus(0, 1) != "A" {
		t.Error("a session that did not look at the files marks a book")
	}
}

// Only a file the system says does not exist is gone: one that cannot be
// looked at for another reason is not marked.
func TestLibraryGoneOnlyWhenItDoesNotExist(t *testing.T) {
	dir := t.TempDir()
	stat := statFile
	t.Cleanup(func() { statFile = stat })
	statFile = func(name string) (os.FileInfo, error) {
		switch filepath.Base(name) {
		case "denied.fb2":
			return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrPermission}
		case "gone.fb2":
			return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrNotExist}
		}
		return stat(name)
	}

	s := goneLibrary(t, dir, []string{"denied.fb2", "gone.fb2"})
	for row, want := range []bool{false, true} {
		if got := s.LibraryList(); !got.Gone {
			t.Fatalf("LibraryList = %+v, want a book gone", got)
		}
		if got := s.LibraryGone(row); got != want {
			t.Errorf("LibraryGone(%d) = %v, want %v", row, got, want)
		}
	}
}

// A file whose name the system rejects is gone, like one that does not
// exist: Windows reports ERROR_INVALID_NAME for a path with a character no
// Windows name can have. Where the system has no such error the test puts
// one in its place; either way the error is injected, and no run on Windows
// has seen the system report it.
func TestLibraryGoneWhenTheNameIsInvalid(t *testing.T) {
	invalid := nameInvalid
	t.Cleanup(func() { nameInvalid = invalid })
	if nameInvalid == nil {
		nameInvalid = errors.New("the name is not valid")
	}
	stat := statFile
	t.Cleanup(func() { statFile = stat })
	statFile = func(name string) (os.FileInfo, error) {
		if filepath.Base(name) == "bad.fb2" {
			return nil, &fs.PathError{Op: "stat", Path: name, Err: nameInvalid}
		}
		return stat(name)
	}

	s := goneLibrary(t, t.TempDir(), []string{"bad.fb2"})
	if got := s.LibraryList(); !got.Gone || !s.LibraryGone(0) {
		t.Errorf("LibraryList = %+v, LibraryGone(0) = %v, want the book gone", got, s.LibraryGone(0))
	}

	// and when it fails to open from the list
	path := s.library.Books()[0].FilePath
	s.bookOpened(path, nil)
	if s.LibraryGone(0) {
		t.Fatal("a book that opened is gone")
	}
	s.bookOpened(path, &fs.PathError{Op: "open", Path: path, Err: nameInvalid})
	if !s.LibraryGone(0) {
		t.Error("a book whose name is rejected when it is opened is not gone")
	}
}

// A look at the files that takes long does not make the library wait: the
// list waits for it once, for a short time, and takes what it found later
// the next time it is asked for.
func TestLibraryGoneOnASlowDrive(t *testing.T) {
	dir := t.TempDir()
	stat, wait := statFile, fileCheckWait
	t.Cleanup(func() { statFile, fileCheckWait = stat, wait })
	answer := make(chan struct{})
	statFile = func(name string) (os.FileInfo, error) {
		<-answer
		return stat(name)
	}
	fileCheckWait = 10 * time.Millisecond

	s := goneLibrary(t, dir, []string{"a.fb2", "b.fb2"}, "a.fb2")
	start := time.Now()
	if list := s.LibraryList(); list.Gone || list.Books != 2 {
		t.Errorf("LibraryList while the drive does not answer = %+v, want 2 books and none gone yet", list)
	}
	// the second time the list does not wait at all
	if list := s.LibraryList(); list.Gone {
		t.Errorf("LibraryList = %+v, want none gone yet", list)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("the list took %v while the drive did not answer", took)
	}

	// The drive answers. The test waits for the end of the look as the
	// first list does, without a limit that a slow machine could reach.
	close(answer)
	s.fileChecksWaited, fileCheckWait = false, time.Hour
	if list := s.LibraryList(); !list.Gone || !s.LibraryGone(1) || s.LibraryGone(0) {
		t.Errorf("after the drive answered: LibraryList = %+v, LibraryGone = %v, %v; want the second book gone", list, s.LibraryGone(0), s.LibraryGone(1))
	}
	if s.fileChecks != nil {
		t.Error("the look at the files has ended, but the session still waits for it")
	}
}

// DelayFileChecks, for the tests of a display: what the look at the files
// finds is not in the list that is shown first, and it is in the next list
// once release has returned; and restore puts back all three things it
// changed: the stat function, the wait, and the call at the end of the look.
//
// The functions are compared by their code (funcCode): a func value cannot
// be compared with ==. The ones DelayFileChecks puts in are closures of its
// own, whose code is not that of os.Stat or of what was there before, so a
// restore that leaves one of them behind goes red.
func TestDelayFileChecks(t *testing.T) {
	dir := t.TempDir()
	goneLibrary(t, dir, []string{"a.fb2", "b.fb2"}, "a.fb2")

	stat, ended := funcCode(statFile), funcCode(fileChecksEnded)
	release, restore := DelayFileChecks()
	if funcCode(statFile) == stat || funcCode(fileChecksEnded) == ended {
		t.Fatal("DelayFileChecks did not put in a stat function and a call at the end of its own: the checks of restore below would see nothing")
	}
	t.Cleanup(restore)
	s := sessionIn(t, dir, true)
	if err := s.OpenLibrary(); err != nil {
		t.Fatal(err)
	}
	s.library.SetSortMode(common.FIELD_TITLE, true)
	if list := s.LibraryList(); list.Gone {
		t.Errorf("the first list = %+v, want none gone yet", list)
	}

	release()
	if list := s.LibraryList(); !list.Gone || !s.LibraryGone(1) || s.LibraryGone(0) {
		t.Errorf("after release: LibraryList = %+v, LibraryGone = %v, %v; want the second book gone", list, s.LibraryGone(0), s.LibraryGone(1))
	}

	restore()
	if fileCheckWait != time.Second {
		t.Errorf("after restore the list waits %v for the look, want 1s", fileCheckWait)
	}
	if funcCode(statFile) != stat {
		t.Error("after restore the look at the files still uses the stat function of DelayFileChecks")
	}
	if funcCode(fileChecksEnded) != ended {
		t.Error("after restore the end of the look still calls the function of DelayFileChecks")
	}
}

// funcCode returns the address of the code of the function f, which tells
// two different functions apart.
func funcCode(f any) uintptr {
	return reflect.ValueOf(f).Pointer()
}

// Opening a book of the list tells about its file again: a file that is
// gone is marked when it fails to open, and a file that is back is no longer
// marked when it opens.
func TestLibraryGoneWhenItFailsToOpen(t *testing.T) {
	dir := t.TempDir()
	s := goneLibrary(t, dir, []string{"a.fb2", "b.fb2"}, "a.fb2", "b.fb2")
	if s.LibraryList().Gone {
		t.Fatal("a book is gone before any file was removed")
	}

	if err := os.Remove(filepath.Join(dir, "b.fb2")); err != nil {
		t.Fatal(err)
	}
	if s.LibraryList().Gone {
		t.Fatal("a file removed after the library was opened is gone before the book is opened")
	}
	if result := s.LibraryKey(KeyEnter, 0, 1, 40); result.Err == nil || !errors.Is(result.Err, fs.ErrNotExist) {
		t.Fatalf("opening a book whose file is gone: %+v", result)
	}
	if !s.LibraryList().Gone || !s.LibraryGone(1) {
		t.Error("a book that failed to open because its file is gone is not marked")
	}

	// the file is back, as a book
	data, err := os.ReadFile(sampleBookPath(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.fb2"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if result := s.LibraryKey(KeyEnter, 0, 1, 40); result.Err != nil {
		t.Fatalf("opening the book that is back: %v", result.Err)
	}
	if s.LibraryList().Gone {
		t.Error("a book that opened is still marked")
	}
}

// A file that is there but is not a book is not gone when it fails to open.
func TestLibraryNotGoneWhenItIsNoBook(t *testing.T) {
	dir := t.TempDir()
	s := goneLibrary(t, dir, []string{"a.fb2", "b.fb2"}, "a.fb2", "b.fb2")
	if result := s.LibraryKey(KeyEnter, 0, 1, 40); result.Err == nil {
		t.Fatal("an empty file opened as a book")
	}
	if s.LibraryList().Gone || s.LibraryGone(1) {
		t.Error("a file that is there but is no book is marked as gone")
	}
}

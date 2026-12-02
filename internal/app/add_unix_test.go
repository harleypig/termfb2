//go:build unix

package app

import (
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"
	"time"
)

// A named pipe below a directory is passed over: opening it would wait for
// a writer that never comes.
//
// Goes red, by its time limit, if the walk opens what is not a regular file.
func TestAddBooksNamedPipe(t *testing.T) {
	_, home := systemDirs(t)
	conf := addConf(t, filepath.Join(home, "conf"))
	books := filepath.Join(home, "books")
	copySampleBook(t, filepath.Join(books, "a.fb2"))
	if err := syscall.Mkfifo(filepath.Join(books, "pipe"), 0o644); err != nil {
		t.Skipf("no named pipe here: %v", err)
	}

	done := make(chan AddedBooks, 1)
	go func() {
		counts, _ := AddBooks(conf, []string{books}, func(error) {})
		done <- counts
	}()
	select {
	case counts := <-done:
		if counts != (AddedBooks{Added: 1}) {
			t.Errorf("counts %+v, want the book added", counts)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("AddBooks is waiting on the named pipe")
	}
}

// Symbolic links below a directory: a link to a file is followed, and as a
// book is in the library by its name, the link is a second record of the
// book it points to (the default taken on the issue); a link to a
// directory is not followed, so a link back up the tree ends nothing and a
// book reached only through one is not added; a link to nothing is passed
// over without a word.
//
// Goes red if the walk follows a link to a directory (the book below
// "other" is added, or the loop never ends, to go test's timeout), if a
// link to a file is passed over, or if a dangling link is told. A change
// of the default to resolve links before the name is compared makes it red
// too, on purpose: the count of records is then 1.
//
// — agent-authored
func TestAddBooksLinks(t *testing.T) {
	_, home := systemDirs(t)
	conf := addConf(t, filepath.Join(home, "conf"))
	books := filepath.Join(home, "books")
	book := filepath.Join(books, "a.fb2")
	copySampleBook(t, book)
	copySampleBook(t, filepath.Join(home, "other", "b.fb2"))
	for link, target := range map[string]string{
		"link.fb2":     book,
		"loop":         books,
		"other":        filepath.Join(home, "other"),
		"dangling.fb2": filepath.Join(home, "no-such.fb2"),
	} {
		if err := os.Symlink(target, filepath.Join(books, link)); err != nil {
			t.Fatal(err)
		}
	}

	counts, told, err := addAll(t, conf, books)
	if err != nil || counts != (AddedBooks{Added: 2}) || len(told) != 0 {
		t.Errorf("counts %+v, told %q, error %v; want 2 added and nothing told", counts, told, err)
	}
	var got []string
	for _, b := range libraryOf(t, conf) {
		got = append(got, b.FilePath)
	}
	if want := []string{book, filepath.Join(books, "link.fb2")}; !reflect.DeepEqual(got, want) {
		t.Errorf("library %q, want %q", got, want)
	}
}

// A directory below the one named that cannot be read is told and counted,
// and the books beside it are added all the same.
//
// Goes red if an unreadable directory ends the walk, is passed over
// without a word, or is not counted as unreadable.
//
// — agent-authored
func TestAddBooksUnreadableDirectory(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads any directory")
	}
	_, home := systemDirs(t)
	conf := addConf(t, filepath.Join(home, "conf"))
	books := filepath.Join(home, "books")
	locked := filepath.Join(books, "locked")
	copySampleBook(t, filepath.Join(books, "a.fb2"))
	copySampleBook(t, filepath.Join(locked, "b.fb2"))
	copySampleBook(t, filepath.Join(books, "z", "c.fb2"))
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o755) })

	counts, told, err := addAll(t, conf, books)
	if err != nil || counts != (AddedBooks{Added: 2, Unreadable: 1}) {
		t.Errorf("counts %+v, error %v; want 2 added and 1 that could not be read", counts, err)
	}
	if want := []string{"cannot add " + locked + ": permission denied"}; !reflect.DeepEqual(told, want) {
		t.Errorf("told %q, want %q", told, want)
	}
}

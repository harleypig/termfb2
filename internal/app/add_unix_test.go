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

// A book whose file name is not valid UTF-8 is not added, found below a
// directory or named: the library cannot keep the name as it is, and a
// record under another name would never be found again, so each run would
// add one more that does not open. It is told, with the bytes that are not
// UTF-8 shown as \x and two hex digits, and counted as one that could not
// be read; the book beside it is added. A file of such a name below the
// directory that is no book is passed over without a word, as any other.
//
// Goes red if such a book is added (a record on every run), passed over
// without a word, or not counted, if its name is written to the message
// with the bytes as they are, or if the name is told of a file that is no
// book.
func TestAddBooksNameNotUTF8(t *testing.T) {
	_, home := systemDirs(t)
	conf := addConf(t, filepath.Join(home, "conf"))
	books := filepath.Join(home, "books")
	copySampleBook(t, filepath.Join(books, "a.fb2"))
	bad := filepath.Join(books, "kniga\xe0\xe1.fb2")
	content, err := os.ReadFile(sampleBook)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, content, 0o644); err != nil {
		t.Skipf("no file name that is not UTF-8 here: %v", err)
	}
	if err := os.WriteFile(filepath.Join(books, "notes\xe0.txt"), []byte("Just some notes.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	want := []string{"cannot add " + books + `/kniga\xe0\xe1.fb2: its name is not valid UTF-8, and the library keeps only names that are`}

	for run := 1; run <= 2; run++ {
		counts, told, err := addAll(t, conf, books)
		wantCounts := AddedBooks{Added: 1, Unreadable: 1}
		if run == 2 {
			wantCounts = AddedBooks{Present: 1, Unreadable: 1}
		}
		if err != nil || counts != wantCounts || !reflect.DeepEqual(told, want) {
			t.Errorf("run %d: counts %+v, told %q, error %v; want %+v, %q", run, counts, told, err, wantCounts, want)
		}
	}

	counts, told, err := addAll(t, conf, bad)
	if err != nil || counts != (AddedBooks{Unreadable: 1}) || !reflect.DeepEqual(told, want) {
		t.Errorf("named: counts %+v, told %q, error %v; want 1 that could not be read, %q", counts, told, err, want)
	}

	if records := libraryOf(t, conf); len(records) != 1 || records[0].FilePath != filepath.Join(books, "a.fb2") {
		t.Errorf("records %+v, want the one of a.fb2", records)
	}
}

//go:build unix

package app

import (
	"path/filepath"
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

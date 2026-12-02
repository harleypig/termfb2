//go:build unix

package fb2text

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

const pipedBook = `<FictionBook><body><section><p>Text.</p></section></body></FictionBook>`

func TestOpenBookFromAPipe(t *testing.T) {
	// A book read from a pipe, as with "termreader <(zcat book.fb2.gz)", cannot
	// be rewound after its first bytes are looked at. ParseBook says so
	// instead of reading the book without its first bytes. Goes red if the
	// failed seek is not noticed. Only where named pipes exist: Windows has
	// none that os.Open can open.
	fifo := filepath.Join(t.TempDir(), "book.fb2")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}

	// Opening one end of a pipe waits for the other.
	written := make(chan error, 1)
	go func() {
		w, err := os.OpenFile(fifo, os.O_WRONLY, 0)
		if err != nil {
			written <- err
			return
		}
		// Shorter than PIPE_BUF (512 bytes at least, by POSIX), so it goes
		// into the pipe whole, before the reader can read its first bytes
		// and close its end.
		_, err = w.Write([]byte(pipedBook))
		w.Close()
		written <- err
	}()

	_, lines, err := ParseBook(fifo, true)
	if !errors.Is(err, syscall.ESPIPE) {
		t.Errorf("error = %v, want %v", err, syscall.ESPIPE)
	}
	if len(lines) != 0 {
		t.Errorf("%d lines read from a pipe, want none", len(lines))
	}
	if err := <-written; err != nil {
		t.Fatalf("writing to the pipe: %v", err)
	}
}

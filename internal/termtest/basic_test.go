//go:build terminal

package termtest

import (
	"strings"
	"testing"
	"time"
)

// The first terminal tests: enough to show that the harness can start the
// program, read its screen, press keys and see what it leaves behind. The
// features have test files of their own.

func TestOpenBookPageAndQuit(t *testing.T) {
	dir := t.TempDir()
	book := Book(t, dir, "english.fb2")
	s := Start(t, Options{Dir: dir}, book)

	// The title line: percent read, line of total, author and title.
	s.WaitTitle(goldenTitle(0))
	text := s.Text()
	if got := strings.TrimSpace(text[0]); got != "Jane Doe" {
		t.Errorf("first line of text = %q, want the centred title %q", got, "Jane Doe")
	}
	if joined := strings.Join(text, "\n"); !strings.Contains(joined, "Chapter One") ||
		!strings.Contains(joined, "The quick brown fox jumps over the lazy dog") {
		t.Errorf("the beginning of the book is not on the screen:\n%s", joined)
	}

	// One page down: the last visible line becomes the first.
	lastVisible := text[len(text)-1]
	s.Press("PageDown")
	s.WaitTitle(position(21, goldenLines))
	if got := s.Text()[0]; got != lastVisible {
		t.Errorf("after a page down the first line is %q, want the line that was last: %q", got, lastVisible)
	}

	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stderr := s.Stderr(); stderr != "" {
		t.Errorf("standard error is not empty:\n%s", stderr)
	}

	// The terminal is given back: nothing of the UI is left on the screen.
	if screen := strings.Join(s.Screen(), "\n"); strings.ContainsAny(screen, "╔║╚") {
		t.Errorf("the frame is still on the screen after the program ended:\n%s", screen)
	}

	// What was read is saved.
	gotBook, line, total := s.LastFile()
	if gotBook != book || line != 21 || total != goldenLines {
		t.Errorf("last file = %q %d/%d, want %q 21/%d", gotBook, line, total, book, goldenLines)
	}
	if records := s.LibraryRecords(); len(records) != 1 {
		t.Errorf("library records = %v, want one", records)
	}
}

func TestQuitNeedsCtrlQTwice(t *testing.T) {
	dir := t.TempDir()
	s := Start(t, Options{Dir: dir}, Book(t, dir, "english.fb2"))
	s.WaitTitle("The Golden Sample")

	// Once is not enough, and another key in between starts over: after
	// Ctrl+Q, j, Ctrl+Q the program must still run.
	s.Press("C-q", "j")
	s.WaitGone(goldenPosition(0))
	s.Press("C-q")
	time.Sleep(500 * time.Millisecond)
	if !s.Running() {
		t.Fatal("the program ended although the two Ctrl+Q were not pressed in a row")
	}

	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
}

func TestLibraryOpensAndCloses(t *testing.T) {
	dir := t.TempDir()
	s := Start(t, Options{Dir: dir}, Book(t, dir, "english.fb2"))
	s.WaitTitle("The Golden Sample")

	s.Press("F2")
	screen := s.WaitTitle("Book list []")
	if header := strings.Join(screen, "\n"); !strings.Contains(header, "Author") || !strings.Contains(header, "Title") {
		t.Errorf("the library has no column headers:\n%s", header)
	}

	s.Press("Escape")
	s.WaitTitle(goldenPosition(0) + " J.Doe - The Golden Sample")

	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
}

func TestMissingBookNeverStartsTheUI(t *testing.T) {
	dir := t.TempDir()
	s := Start(t, Options{Dir: dir}, dir+"/no-such-book.fb2")

	if code := s.WaitExit(); code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if stderr := s.Stderr(); !strings.Contains(stderr, "termfb2: cannot open book") || !strings.Contains(stderr, "no-such-book.fb2") {
		t.Errorf("standard error = %q, want the reason and the file name", stderr)
	}
	if screen := strings.Join(s.Screen(), "\n"); strings.ContainsAny(screen, "╔║╚") {
		t.Errorf("the UI was drawn:\n%s", screen)
	}
}

func TestNoBookShowsUsage(t *testing.T) {
	s := Start(t, Options{})

	if code := s.WaitExit(); code != 2 {
		t.Errorf("exit code = %d, want 2", code)
	}
	if stderr := s.Stderr(); !strings.Contains(stderr, "no book to open") || !strings.Contains(stderr, "Usage: termfb2") {
		t.Errorf("standard error = %q, want the usage text", stderr)
	}
}

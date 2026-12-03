//go:build terminal

package termtest

import (
	"path/filepath"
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
	s.WaitTitle(goldenPlace(21))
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

// A long run of arrow keys sent without waiting for the screen arrives as
// those keys, each one whole. On the Windows console such a run once arrived
// in part as Escape, "[" and a letter (issue #87): Escape closes the library,
// and the rest went into its filter.
//
// What makes it red: an arrow key that is split. Escape closes the library
// and the "qq" typed after the keys then closes the program (q in the
// reader); "[" and a letter go into the filter before "qq". Either way the
// title never shows the filter "qq" alone.
func TestHarnessLongRunOfArrowKeys(t *testing.T) {
	_, s := startStandardLibrary(t, Options{})
	s.Press("Down")
	s.WaitLibraryStatus("Bronte, Charlotte")
	s.Press("Up")
	s.WaitLibraryStatus("Asimov, Isaac")

	// Up and Down in turn, so that the selection does not run into the end
	// of the list; the run ends where it began.
	const keys = 200
	run := make([]string, 0, keys)
	for i := 0; i < keys/2; i++ {
		run = append(run, "Down", "Up")
	}
	s.Press(run...)
	// The keys are handled in order: when the filter shows, all of them have
	// been handled.
	s.Type("qq")
	s.WaitTitle("Book list [qq]")
	if !s.Running() {
		t.Fatal("the program ended")
	}
}

// A missing book is reported before the UI starts. The screen after the
// program ended cannot show that: a UI started and left again takes its
// frame with it. So the test reads what the program wrote to the terminal
// (ExpectCleanFailure, through ExpectNoUI): in tmux no escape sequence at
// all, on Windows no frame of a window; and the screen after it as well.
// Goes red if the UI is started for a moment before the error, which the
// screen alone let pass.
func TestMissingBookNeverStartsTheUI(t *testing.T) {
	dir := t.TempDir()
	s := StartProgram(t, ShellOptions{Options: Options{Dir: dir}}, binary, filepath.Join(dir, "no-such-book.fb2"))

	s.ExpectCleanFailure(1, "termreader: cannot open book", "no-such-book.fb2")
}

func TestNoBookShowsUsage(t *testing.T) {
	s := Start(t, Options{})

	if code := s.WaitExit(); code != 2 {
		t.Errorf("exit code = %d, want 2", code)
	}
	if stderr := s.Stderr(); !strings.Contains(stderr, "no book to open") || !strings.Contains(stderr, "Usage: termreader") {
		t.Errorf("standard error = %q, want the usage text", stderr)
	}
}

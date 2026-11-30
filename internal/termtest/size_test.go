//go:build terminal

package termtest

import (
	"fmt"
	"strings"
	"testing"
)

// Window sizes: the smallest terminal the reader and the library dialog can
// be used in, what happens below it, and a very large terminal.
//
// What the tests found (termfb2 with clui v1.2.1, in tmux):
//
//   - The reader widget is at least 25 columns and 14 rows (internal/tui),
//     the window adds a frame of one cell at each side: 27x16 is the smallest
//     terminal in which the reader is complete. The text is formatted for a
//     width of 25 characters there, and in every smaller terminal too, so the
//     limit of 20 characters of the text formatter is never reached.
//   - The library dialog has one more row, the line that shows the whole text
//     of the selected cell: 27x17 is the smallest terminal for it.
//   - One column or one row less only costs the border at that side: the text
//     of the reader is complete at 26x15, the library at 26x16.
//   - Below that nothing tells the reader that the terminal is too small. In
//     a narrower terminal the text is cut at the right edge. In a terminal of
//     14 rows or less the reader shows no text at all, only its title line
//     and an empty frame; the same for the library in 15 rows or less. The
//     program keeps running, the keys work, it ends with exit code 0.

// The smallest sizes at which everything is drawn.
const (
	minReaderCols, minReaderRows   = 27, 16
	minLibraryCols, minLibraryRows = 27, 17
)

// usableSizes are terminal sizes at which the reader and the library must be
// complete: the smallest one, the size the changelog names, the usual one.
var usableSizes = []struct{ cols, rows int }{
	{minLibraryCols, minLibraryRows},
	{40, 20},
	{80, 24},
}

func TestReaderAtUsableSizes(t *testing.T) {
	sizes := append([]struct{ cols, rows int }{{minReaderCols, minReaderRows}}, usableSizes...)
	for _, size := range sizes {
		t.Run(fmt.Sprintf("%dx%d", size.cols, size.rows), func(t *testing.T) {
			dir := t.TempDir()
			book := Book(t, dir, "english.fb2")
			s := Start(t, Options{Dir: dir, Cols: size.cols, Rows: size.rows}, book)

			screen := s.waitFrame("[1/", size.cols, size.rows)
			text := textOf(screen)
			if got := strings.TrimSpace(text[0]); got != "Jane Doe" {
				t.Errorf("first line of text = %q, want %q", got, "Jane Doe")
			}
			if joined := strings.Join(text, "\n"); !strings.Contains(joined, "Chapter One") {
				t.Errorf("the first chapter is not on the screen:\n%s", joined)
			}

			// The book is longer than the window at all these sizes. A page
			// down moves by one line less than the window shows: the last
			// line becomes the first, so nothing is skipped, and the text
			// fills the window down to its last line.
			last := text[len(text)-1]
			if strings.TrimSpace(last) == "" {
				t.Errorf("the last line of the window is empty:\n%s", strings.Join(screen, "\n"))
			}
			s.Press("PageDown")
			screen = s.waitFrame(fmt.Sprintf("[%d/", len(text)), size.cols, size.rows)
			if got := textOf(screen)[0]; got != last {
				t.Errorf("after a page down the first line is %q, want the line that was last: %q", got, last)
			}

			if code := s.Quit(); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if stderr := s.Stderr(); stderr != "" {
				t.Errorf("standard error is not empty:\n%s", stderr)
			}
			s.checkNoUI()
			if _, line, total := s.LastFile(); line < 0 || line >= total {
				t.Errorf("saved position is line %d of %d", line, total)
			}
		})
	}
}

func TestLibraryAtUsableSizes(t *testing.T) {
	for _, size := range usableSizes {
		t.Run(fmt.Sprintf("%dx%d", size.cols, size.rows), func(t *testing.T) {
			dir := t.TempDir()
			book := Book(t, dir, "english.fb2")
			opts := Options{Dir: dir, Cols: size.cols, Rows: size.rows}

			// A book is put into the library when it is closed, so read it
			// once to have something in the list.
			first := Start(t, opts, book)
			first.WaitTitle("[1/")
			if code := first.Quit(); code != 0 {
				t.Fatalf("exit code of the first run = %d, want 0", code)
			}

			opts.ConfDir = first.ConfDir
			s := Start(t, opts, book)
			s.WaitTitle("[1/")
			s.Press("F2")
			screen := s.waitFrame("Book list []", size.cols, size.rows)

			// The header, the book, and the scroll bars of the table.
			if !strings.HasPrefix(screen[1], "║#│Author          │Title") {
				t.Errorf("the header of the table is %q", screen[1])
			}
			if !strings.HasPrefix(screen[3], "║1│Doe, Jane") {
				t.Errorf("the first row of the table is %q, want the book of Jane Doe", screen[3])
			}
			if bar := screen[size.rows-3]; !strings.HasPrefix(bar, "║◄") || !strings.Contains(bar, "►") {
				t.Errorf("no horizontal scroll bar above the status line: %q", bar)
			}
			// The line under the table is for the text of the selected cell.
			if status := screen[size.rows-2]; strings.ContainsAny(status, "◄►░") {
				t.Errorf("the status line is missing, the line above the border is %q", status)
			}

			// The dialog works: Enter on the book that is open closes it.
			s.Press("Enter")
			s.waitFrame("[1/", size.cols, size.rows)

			if code := s.Quit(); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
		})
	}
}

// One column or one row less than the smallest size only costs the border at
// that side: every character of the text is still there.
func TestReaderOneCellBelowTheSmallestSize(t *testing.T) {
	dir := t.TempDir()
	book := Book(t, dir, "english.fb2")

	full := Start(t, Options{Dir: dir, Cols: minReaderCols, Rows: minReaderRows}, book)
	want := textOf(full.waitFrame("[1/", minReaderCols, minReaderRows))
	if code := full.Quit(); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}

	// Another directory for the settings: the position must not come from
	// the run above.
	s := Start(t, Options{Dir: dir, ConfDir: dir + "/conf-small", Cols: minReaderCols - 1, Rows: minReaderRows - 1}, book)
	screen := s.waitFor("the text of the first page", func(screen []string) bool {
		return len(screen) == minReaderRows-1 && strings.Contains(strings.Join(screen, "\n"), "terminal and")
	})
	for i, line := range screen[1:] {
		if got := strings.TrimRight(strings.TrimPrefix(line, "║"), " "); got != want[i] {
			t.Errorf("line %d of the text = %q, want %q", i, got, want[i])
		}
	}
	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
}

// tooSmall are terminals in which the reader cannot work: narrower than the
// narrowest text the formatter makes plus the frame, too low to show a line
// of text, and next to nothing.
var tooSmall = []struct{ cols, rows int }{
	{21, 24},
	{80, 14},
	{26, 15},
	{10, 5},
	{2, 2},
	{1, 1},
}

// A terminal that is too small must not crash or hang the program. Today it
// draws what fits and keeps working; a program that refuses to start with a
// message is right as well (see TestTooSmallTerminalIsReported).
func TestTooSmallTerminalDoesNotCrashOrHang(t *testing.T) {
	for _, size := range tooSmall {
		t.Run(fmt.Sprintf("%dx%d", size.cols, size.rows), func(t *testing.T) {
			if size.cols < 4 || size.rows < 4 {
				skipOnWindows(t, "in a console of fewer than 4 columns or rows the program crashes when it is closed (panic: The parameter is incorrect, from termbox SetCursor(3, 3) in clui.DeinitLibrary); also the console host draws three lines there, so the top of the window is not on the screen")
			}
			dir := t.TempDir()
			book := Book(t, dir, "english.fb2")
			s := Start(t, Options{Dir: dir, Cols: size.cols, Rows: size.rows}, book)

			if !s.waitStartedOrExited() {
				if code := s.WaitExit(); code == 0 {
					t.Errorf("the program ended at once with exit code 0")
				}
				if stderr := s.Stderr(); !strings.Contains(stderr, "termfb2:") {
					t.Errorf("the program ended without a message; standard error:\n%s", stderr)
				}
				s.checkNoCrash()
				return
			}

			// It runs: the keys must work and it must end when asked to. The
			// screen is too small to wait for anything on it, but keys are
			// read in the order they were pressed.
			s.Press("PageDown")
			if size.cols >= 20 {
				s.Press("F2")
				s.WaitFor("Book list")
				s.Press("Escape")
				s.WaitGone("Book list")
			}
			if code := s.Quit(); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			s.checkNoCrash()
			s.checkNoUI()

			// The page down was done and the position is one of the book.
			gotBook, line, total := s.LastFile()
			if gotBook != book || line <= 0 || line >= total {
				t.Errorf("last file = %q %d/%d, want %q at a line after the first one", gotBook, line, total, book)
			}
		})
	}
}

// In a terminal that is too small the program should say so and end with an
// error instead of showing a cut or empty window.
func TestTooSmallTerminalIsReported(t *testing.T) {
	knownBug(t, "a terminal that is too small is not reported: the window is cut, or shows no text at all in 14 rows or less, and the exit code is 0")

	for _, size := range tooSmall {
		t.Run(fmt.Sprintf("%dx%d", size.cols, size.rows), func(t *testing.T) {
			dir := t.TempDir()
			s := Start(t, Options{Dir: dir, Cols: size.cols, Rows: size.rows}, Book(t, dir, "english.fb2"))

			if code := s.WaitExit(); code == 0 {
				t.Errorf("exit code = 0, want an error")
			}
			if stderr := s.Stderr(); !strings.Contains(stderr, "termfb2:") || !strings.Contains(stderr, "terminal") {
				t.Errorf("standard error = %q, want a message about the size of the terminal", stderr)
			}
			s.checkNoCrash()
			s.checkNoUI()
		})
	}
}

// In a very wide terminal the text is formatted to the whole width.
func TestVeryLargeTerminal(t *testing.T) {
	const cols, rows = 300, 80
	dir := t.TempDir()
	book := Book(t, dir, "english.fb2")
	s := Start(t, Options{Dir: dir, Cols: cols, Rows: rows}, book)

	// Nothing of the title line is cut.
	screen := s.waitFrame("[3%] [1/27] J.Doe - The Golden Sample", cols, rows)
	text := textOf(screen)

	// The title is centred in 298 columns.
	if want := strings.Repeat(" ", (cols-2-len("Jane Doe"))/2) + "Jane Doe"; text[0] != want {
		t.Errorf("the first line is %q, want Jane Doe after %d spaces", strings.TrimSpace(text[0]), len(want)-len("Jane Doe"))
	}
	// An epigraph ends at the right edge.
	if !strings.HasSuffix(text[2], " A short epigraph.") || len(text[2]) != cols-2 {
		t.Errorf("the epigraph does not end at the right edge: line of %d characters ending in %q",
			len(text[2]), strings.TrimSpace(text[2]))
	}
	// A paragraph that fits is one line.
	const paragraph = "  The quick brown fox jumps over the lazy dog, and then keeps running through the forest until the paragraph is long enough to need wrapping at any sensible terminal width."
	if text[8] != paragraph {
		t.Errorf("line 8 = %q, want the whole first paragraph", text[8])
	}

	// The whole book is on the screen; a page down goes to its last line.
	s.Press("PageDown")
	s.waitFrame("[100%] [27/27]", cols, rows)

	s.Press("F2")
	screen = s.waitFrame("Book list []", cols, rows)
	if !strings.Contains(screen[1], "│FilePath") {
		t.Errorf("the last column of the library is not on the screen: %q", strings.TrimRight(screen[1], " ║▲"))
	}
	s.Press("Escape")
	s.waitFrame("[27/27]", cols, rows)

	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if _, line, total := s.LastFile(); line != 26 || total != 27 {
		t.Errorf("saved position = %d/%d, want 26/27", line, total)
	}
}

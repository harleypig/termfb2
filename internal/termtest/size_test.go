//go:build terminal

package termtest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/app"
)

// Window sizes: the smallest terminal the reader and the library dialog can
// be used in, what happens below it, and a very large terminal.
//
// How it is:
//
//   - The smallest terminal is app.MinTerminalWidth x app.MinTerminalHeight,
//     27x17: the text of the reader and the table of the library are at
//     least 25 columns and 14 rows, the window adds a frame of one cell at
//     each side,
//     and the library dialog has one more row, the line that shows the whole
//     text of the selected cell. The reader alone would fit into 27x16, but
//     there is one limit for both.
//   - The text is formatted for a width of 25 characters there, so the limit
//     of 20 characters of the text formatter is never reached.
//   - In a smaller terminal no window is drawn. A notice says that the
//     terminal is too small, how large it is and how large it has to be. The
//     program keeps running and shows its windows again when the terminal is
//     large enough. Until then the keys do nothing, except Ctrl+Q twice,
//     which ends the program as always, with exit code 0 and the position
//     saved as it was.

// The smallest size at which the program shows its windows.
const minCols, minRows = app.MinTerminalWidth, app.MinTerminalHeight

// usableSizes are terminal sizes at which the reader and the library must be
// complete: the smallest one, the size the changelog names, the usual one.
var usableSizes = []struct{ cols, rows int }{
	{minCols, minRows},
	{40, 20},
	{80, 24},
}

func TestReaderAtUsableSizes(t *testing.T) {
	for _, size := range usableSizes {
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
			// fills the window down to its last line. Where the book ends
			// within the next screen the page stops at its last position
			// (#227), and the line that was last is higher up on it.
			last := text[len(text)-1]
			if strings.TrimSpace(last) == "" {
				t.Errorf("the last line of the window is empty:\n%s", strings.Join(screen, "\n"))
			}
			_, lines := readerFormat(t, book, size.cols-2, false)
			top := min(len(text)-1, lastPosition(len(lines), len(text), 1, defaultEndSpace))
			s.Press("PageDown")
			screen = s.waitFrame(fmt.Sprintf("[%d/", top+1), size.cols, size.rows)
			if got := textOf(screen)[len(text)-1-top]; got != last {
				t.Errorf("after a page down row %d is %q, want the line that was last: %q", len(text)-top, got, last)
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

// One column or one row less than the smallest size is too small already:
// the notice is shown, and one cell more brings the reader.
func TestOneCellBelowTheSmallestSize(t *testing.T) {
	for _, size := range []struct{ cols, rows int }{
		{minCols - 1, minRows},
		{minCols, minRows - 1},
	} {
		t.Run(fmt.Sprintf("%dx%d", size.cols, size.rows), func(t *testing.T) {
			dir := t.TempDir()
			s := Start(t, Options{Dir: dir, Cols: size.cols, Rows: size.rows}, Book(t, dir, "english.fb2"))
			s.waitTooSmall(size.cols, size.rows)

			s.Resize(minCols, minRows)
			screen := s.waitFrame("[1/", minCols, minRows)
			if got := strings.TrimSpace(textOf(screen)[0]); got != "Jane Doe" {
				t.Errorf("first line of text = %q, want %q", got, "Jane Doe")
			}

			if code := s.Quit(); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
		})
	}
}

// tooSmall are terminals in which the program cannot work: narrower than the
// narrowest text the formatter makes plus the frame, too low to show a line
// of text, one cell short in both directions, and next to nothing.
var tooSmall = []struct{ cols, rows int }{
	{21, 24},
	{80, 14},
	{26, 16},
	{10, 5},
	{2, 2},
	{1, 1},
}

// In a terminal that is too small the program says so on the screen instead
// of showing a cut or empty window, and goes on when the terminal is large
// enough.
func TestTooSmallTerminalIsReported(t *testing.T) {
	for _, size := range tooSmall {
		t.Run(fmt.Sprintf("%dx%d", size.cols, size.rows), func(t *testing.T) {
			dir := t.TempDir()
			book := Book(t, dir, "english.fb2")
			s := Start(t, Options{Dir: dir, Cols: size.cols, Rows: size.rows}, book)

			screen := s.waitTooSmall(size.cols, size.rows)
			if size.cols >= 20 && size.rows >= 5 {
				// both sizes are named
				joined := strings.Join(strings.Fields(strings.Join(screen, " ")), " ")
				for _, want := range []string{
					"too small",
					fmt.Sprintf("%dx%d", size.cols, size.rows),
					fmt.Sprintf("%dx%d", minCols, minRows),
				} {
					if !strings.Contains(joined, want) {
						t.Errorf("the notice is %q, want %q in it", joined, want)
					}
				}
			}
			if !s.Running() {
				t.Fatalf("the program ended; standard error:\n%s", s.Stderr())
			}

			// Large enough: the reader is there, at the beginning of the
			// book, and the keys work.
			s.Resize(80, 24)
			s.waitFrame("[1/", 80, 24)
			s.Press("Down")
			s.waitFrame("[2/", 80, 24)

			if code := s.Quit(); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if stderr := s.Stderr(); stderr != "" {
				t.Errorf("standard error is not empty:\n%s", stderr)
			}
			s.checkNoUI()
			if gotBook, line, _ := s.LastFile(); gotBook != book || line != 1 {
				t.Errorf("last file = %q at line %d, want %q at line 1", gotBook, line, book)
			}
		})
	}
}

// While the terminal is too small the keys do nothing to the book that
// cannot be seen: no scrolling, no library dialog. Ctrl+Q twice ends the
// program as always, and the position is saved as it was.
func TestTooSmallTerminalKeysAndQuit(t *testing.T) {
	for _, size := range tooSmall {
		t.Run(fmt.Sprintf("%dx%d", size.cols, size.rows), func(t *testing.T) {
			dir := t.TempDir()
			book := Book(t, dir, "english.fb2")
			s := Start(t, Options{Dir: dir, Cols: size.cols, Rows: size.rows}, book)
			s.waitTooSmall(size.cols, size.rows)

			// Keys are read in the order they are pressed, so after the
			// quit below these have been handled.
			s.Press("PageDown", "Down", "F2", "End", "Escape", "Enter", "Tab", "Space")
			s.waitTooSmall(size.cols, size.rows)
			// what were the commands of the first UI library for the top
			// window: close it, send it to the back, change its size
			s.Press("C-w", "C-c", "C-w", "C-h", "C-w", "C-m", "C-s", "Left", "C-p", "Left", "Escape")
			s.waitTooSmall(size.cols, size.rows)

			if code := s.Quit(); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if stderr := s.Stderr(); stderr != "" {
				t.Errorf("standard error is not empty:\n%s", stderr)
			}
			s.checkNoCrash()
			s.checkNoUI()

			if gotBook, line, total := s.LastFile(); gotBook != book || line != 0 || total <= 0 {
				t.Errorf("last file = %q %d/%d, want %q at line 0", gotBook, line, total, book)
			}
		})
	}
}

// In a very wide terminal the text of one page is formatted to the whole
// width; two pages there are TestReaderTwoPages's (#121).
func TestVeryLargeTerminal(t *testing.T) {
	const cols, rows = 300, 80
	dir := t.TempDir()
	book := Book(t, dir, "english.fb2")
	s := Start(t, Options{Dir: dir, Cols: cols, Rows: rows}, "-o", "readerPages=one", book)

	// Nothing of the title line is cut.
	screen := s.waitFrame(positionIn(0, 26, rows-2)+" J.Doe - The Golden Sample", cols, rows)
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

	// The whole book is on the screen, so a page down does not scroll it
	// (#227): once the library is open, the page key was handled.
	s.Press("PageDown", "F2")
	screen = s.waitFrame("Book list []", cols, rows)
	if !strings.Contains(screen[1], "│FilePath") {
		t.Errorf("the last column of the library is not on the screen: %q", strings.TrimRight(screen[1], " ║▲"))
	}
	s.Press("Escape")
	s.waitFrame("[100%] [1/26]", cols, rows)

	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if _, line, total := s.LastFile(); line != 0 || total != 26 {
		t.Errorf("saved position = %d/%d, want 0/26", line, total)
	}
}

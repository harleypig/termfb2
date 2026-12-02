//go:build terminal

package termtest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/app"
	"github.com/harleypig/termreader/internal/fb2text"
)

// Resizing the terminal while the program runs.
//
// What the tests found: the window follows the terminal at once, with a
// complete frame at the new size, in the reader and in the library dialog.
// The text follows it as well (issue #13): it is formatted again for the new
// width, and the text at the top stays at the top (issue #118), so the line
// the reader is at and the number of lines are those of the new width. A
// terminal that becomes too small for the windows shows a notice until it
// is large enough again.

// startAtLine4 opens the English book in a terminal of 80x24, goes three
// lines down and returns the session and the text on the screen.
func startAtLine4(t *testing.T, opts Options) (s *Session, book string, text []string) {
	t.Helper()
	if opts.Dir == "" {
		opts.Dir = t.TempDir()
	}
	book = Book(t, opts.Dir, "english.fb2")
	s = Start(t, opts, book)
	s.WaitTitle(goldenPosition(0))
	s.Press("Down", "Down", "Down")
	return s, book, textOf(s.waitFrame(goldenTitle(3), 80, 24))
}

func TestResizeWindowFollowsTheTerminal(t *testing.T) {
	s, book, before := startAtLine4(t, Options{})

	for _, size := range []struct {
		name       string
		cols, rows int
	}{
		{"wider", 120, 24},
		{"narrower", 50, 24},
		{"shorter", 80, 17},
		{"taller", 80, 40},
		{"both at once", 60, 18},
	} {
		s.Resize(size.cols, size.rows)
		// The frame is complete at the new size and the reader is at the
		// line of the new width that holds the same text.
		top, total, lines := reflowedAt(t, book, 80, 3, size.cols)
		screen := s.waitFrame(fmt.Sprintf("[%d/%d]", top+1, total), size.cols, size.rows)
		if got, want := textOf(screen)[0], cut(lines[top], size.cols-2); got != want {
			t.Errorf("%s: the first line of text is %q, want %q", size.name, got, want)
		}
		if !s.Running() {
			t.Fatalf("%s: the program ended", size.name)
		}
	}

	// Back at the first size everything is as it was.
	s.Resize(80, 24)
	after := textOf(s.waitFrame(goldenTitle(3), 80, 24))
	if strings.Join(after, "\n") != strings.Join(before, "\n") {
		t.Errorf("after resizing back the text is\n%s\nwant\n%s", strings.Join(after, "\n"), strings.Join(before, "\n"))
	}

	// The keys still work.
	s.Press("Down")
	s.WaitTitle(goldenPosition(4))

	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stderr := s.Stderr(); stderr != "" {
		t.Errorf("standard error is not empty:\n%s", stderr)
	}
	s.checkNoUI()
	if gotBook, line, total := s.LastFile(); gotBook != book || line != 4 || total != goldenLines {
		t.Errorf("last file = %q %d/%d, want %q 4/%d", gotBook, line, total, book, goldenLines)
	}

	// The next start continues at that line.
	again := Start(t, Options{Dir: s.Dir, ConfDir: s.ConfDir}, book)
	text := textOf(again.waitFrame(goldenPosition(4), 80, 24))
	if text[0] != before[1] {
		t.Errorf("after the restart the first line is %q, want %q", text[0], before[1])
	}
	if code := again.Quit(); code != 0 {
		t.Errorf("exit code of the second run = %d, want 0", code)
	}
}

// A program that ends in a terminal of another size than it started in
// leaves nothing of its window behind. (Issue #86: on the Windows console
// the terminal library the program had then put the size of the start back
// when it was closed; after the console was enlarged, the console host
// cleared only the lines of the old size, and the end of the last window
// stayed on the screen.)
func TestQuitAfterAResizeLeavesNothingOnTheScreen(t *testing.T) {
	for _, tt := range []struct {
		name             string
		cols, rows       int // at the start
		newCols, newRows int
	}{
		{"enlarged", 40, 18, 80, 24},
		{"made smaller", 80, 24, 40, 18},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			book := Book(t, dir, "english.fb2")
			s := Start(t, Options{Dir: dir, Cols: tt.cols, Rows: tt.rows}, book)
			s.waitFrame("[1/", tt.cols, tt.rows)

			s.Resize(tt.newCols, tt.newRows)
			s.waitFrame("[1/", tt.newCols, tt.newRows)
			s.Press("Down")
			s.waitFrame("[2/", tt.newCols, tt.newRows)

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

// Resizes that follow each other at once, with no time for the program to
// draw in between, end like one resize to the last size: a complete window
// of that size, at the same place in the book, and the keys work.
//
// Issue #98: on the Windows console the terminal library the program had
// then (termbox-go) read the size of the console and wrote it back a few
// system calls later; a resize in between left the console with a size its
// terminal did not have, and the program drew for it until the next resize -
// in 70 of 100 such series. The tests paused after every resize because of
// it, and do not any more. The display that took the place of that library
// asks for the size and changes nothing: no series of 100 left a wrong
// frame.
func TestResizeManyTimesAtOnce(t *testing.T) {
	s, book, before := startAtLine4(t, Options{})

	for i, series := range [][][2]int{
		// larger and smaller, through sizes that are too small for the
		// program
		{{100, 30}, {60, 20}, {40, 10}, {120, 40}, {27, 17}, {90, 28}, {80, 24}},
		// a cell at a time, as a window that is dragged
		{{81, 24}, {82, 25}, {83, 26}, {82, 25}, {81, 24}, {80, 24}},
		{{26, 16}, {80, 24}, {26, 16}, {80, 24}, {10, 5}, {80, 24}},
		// and to another size than the one before the series
		{{120, 40}, {100, 30}, {61, 19}, {60, 18}},
		{{61, 19}, {80, 24}},
	} {
		for _, size := range series {
			s.Resize(size[0], size[1])
		}
		last := series[len(series)-1]
		top, total, lines := reflowedAt(t, book, 80, 3, last[0])
		screen := s.waitFrame(fmt.Sprintf("[%d/%d]", top+1, total), last[0], last[1])
		if got, want := textOf(screen)[0], cut(lines[top], last[0]-2); got != want {
			t.Errorf("series %d: the first line of text is %q, want %q", i, got, want)
		}

		// a key, and back: the program reads and draws as before
		s.Press("Down")
		s.waitFrame(fmt.Sprintf("[%d/%d]", top+2, total), last[0], last[1])
		s.Press("Up")
		s.waitFrame(fmt.Sprintf("[%d/%d]", top+1, total), last[0], last[1])
	}
	s.Resize(80, 24)
	if after := textOf(s.waitFrame(goldenPosition(3), 80, 24)); strings.Join(after, "\n") != strings.Join(before, "\n") {
		t.Errorf("back at 80x24 the text is\n%s\nwant\n%s", strings.Join(after, "\n"), strings.Join(before, "\n"))
	}

	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	s.checkNoUI()
	if gotBook, line, _ := s.LastFile(); gotBook != book || line != 3 {
		t.Errorf("last file = %q at line %d, want %q at line 3", gotBook, line, book)
	}
}

// After a resize the text is what it is when the book is opened in a
// terminal of the new size (#13).
func TestResizeFormatsTheTextAgain(t *testing.T) {
	for _, size := range []struct {
		name       string
		cols, rows int
	}{
		{"wider", 120, 24},
		{"narrower", 50, 24},
	} {
		t.Run(size.name, func(t *testing.T) {
			dir := t.TempDir()
			book := Book(t, dir, "english.fb2")

			fresh := Start(t, Options{Dir: dir, ConfDir: dir + "/conf-fresh", Cols: size.cols, Rows: size.rows}, book)
			want := fresh.waitFrame("[1/", size.cols, size.rows)

			s := Start(t, Options{Dir: dir}, book)
			s.waitFrame(goldenPosition(0), 80, 24)
			s.Resize(size.cols, size.rows)
			s.waitFor("the screen of a book opened at the new size:\n"+strings.Join(want, "\n")+"\n",
				func(screen []string) bool {
					return strings.Join(screen, "\n") == strings.Join(want, "\n")
				})

			if code := s.Quit(); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
		})
	}
}

// A terminal that is made too small for the window and large again: while it
// is too small the notice about that is on the screen and the keys do
// nothing, afterwards the same text is shown as before.
func TestResizeTooSmallAndBack(t *testing.T) {
	s, book, before := startAtLine4(t, Options{})

	for _, size := range []struct{ cols, rows int }{{80, 12}, {26, 16}, {20, 24}, {20, 10}, {2, 2}, {1, 1}} {
		s.Resize(size.cols, size.rows)
		s.waitTooSmall(size.cols, size.rows)
		s.Press("PageDown", "F2")
		s.waitTooSmall(size.cols, size.rows)
		if !s.Running() {
			t.Fatalf("the program ended at %dx%d; standard error:\n%s", size.cols, size.rows, s.Stderr())
		}

		// Large enough in between as well: the reader comes back each time.
		if size.cols == 20 && size.rows == 24 {
			top, total, _ := reflowedAt(t, book, 80, 3, app.MinTerminalWidth)
			s.Resize(app.MinTerminalWidth, app.MinTerminalHeight)
			s.waitFrame(fmt.Sprintf("[%d/%d]", top+1, total), app.MinTerminalWidth, app.MinTerminalHeight)
		}
	}

	s.Resize(80, 24)
	after := textOf(s.waitFrame(goldenTitle(3), 80, 24))
	if strings.Join(after, "\n") != strings.Join(before, "\n") {
		t.Errorf("after resizing back the text is\n%s\nwant\n%s", strings.Join(after, "\n"), strings.Join(before, "\n"))
	}

	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	s.checkNoCrash()
	if gotBook, line, total := s.LastFile(); gotBook != book || line != 3 || total != goldenLines {
		t.Errorf("last file = %q %d/%d, want %q 3/%d", gotBook, line, total, book, goldenLines)
	}
}

// The same with the library dialog open, and with the question whether to
// remove a book on top of it: what was on the screen comes back, and the
// window that had the keys has them again.
func TestResizeTooSmallAndBackWithDialogs(t *testing.T) {
	first, book, _ := startAtLine4(t, Options{})
	if code := first.Quit(); code != 0 {
		t.Fatalf("exit code of the first run = %d, want 0", code)
	}
	// A second book, so that there is one that can be removed: the open one
	// cannot.
	other := Book(t, first.Dir, "reader-lastname.fb2")
	second := Start(t, Options{Dir: first.Dir, ConfDir: first.ConfDir}, other)
	second.WaitTitle("[1/")
	if code := second.Quit(); code != 0 {
		t.Fatalf("exit code of the second run = %d, want 0", code)
	}

	s := Start(t, Options{Dir: first.Dir, ConfDir: first.ConfDir}, book)
	s.waitFrame(goldenPosition(3), 80, 24)
	s.Press("F2")
	withLibrary := s.waitFrame("Book list []", 80, 24)

	s.Resize(26, 10)
	s.waitTooSmall(26, 10)
	s.Press("Escape", "Down")
	s.waitTooSmall(26, 10)
	s.Resize(80, 24)
	s.waitFor("the library dialog as it was", func(screen []string) bool {
		return strings.Join(screen, "\n") == strings.Join(withLibrary, "\n")
	})

	// The dialog has the keys: the filter changes its title.
	s.Type("volt")
	s.waitFrame("Book list [volt]", 80, 24)
	s.Press("DC")
	withQuestion := s.WaitFor("Remove book")

	s.Resize(80, 10)
	s.waitTooSmall(80, 10)
	s.Press("Tab", "Space")
	s.waitTooSmall(80, 10)
	s.Resize(80, 24)
	s.waitFor("the question as it was", func(screen []string) bool {
		return strings.Join(screen, "\n") == strings.Join(withQuestion, "\n")
	})

	// The question has the keys: Space on Cancel, the default, closes it.
	s.Press("Space")
	s.WaitGone("Remove book")
	s.Press("Escape")
	s.waitFrame(goldenPosition(3), 80, 24)

	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stderr := s.Stderr(); stderr != "" {
		t.Errorf("standard error is not empty:\n%s", stderr)
	}
	if gotBook, line, total := s.LastFile(); gotBook != book || line != 3 || total != goldenLines {
		t.Errorf("last file = %q %d/%d, want %q 3/%d", gotBook, line, total, book, goldenLines)
	}
	if records := s.LibraryRecords(); len(records) != 2 {
		t.Errorf("library records = %v, want two: nothing was removed", records)
	}
}

func TestResizeWithTheLibraryOpen(t *testing.T) {
	// Read the book once, so that the library has it.
	first, book, before := startAtLine4(t, Options{})
	if code := first.Quit(); code != 0 {
		t.Fatalf("exit code of the first run = %d, want 0", code)
	}

	s := Start(t, Options{Dir: first.Dir, ConfDir: first.ConfDir}, book)
	s.waitFrame(goldenPosition(3), 80, 24)
	s.Press("F2")
	screen := s.waitFrame("Book list []", 80, 24)
	if strings.Contains(screen[1], "Completed") {
		t.Fatalf("the column Completed is on the screen at 80 columns already: %q", screen[1])
	}

	// Wider: the dialog fills the terminal and shows more columns.
	s.Resize(120, 30)
	screen = s.waitFrame("Book list []", 120, 30)
	if !strings.Contains(screen[1], "│Completed") {
		t.Errorf("wider: the header is %q, want more columns", screen[1])
	}
	if !strings.HasPrefix(screen[3], "║1│Doe, Jane") {
		t.Errorf("wider: the first row is %q, want the book of Jane Doe", screen[3])
	}

	// Narrower and shorter: fewer columns, the book is still there.
	s.Resize(50, 18)
	screen = s.waitFrame("Book list []", 50, 18)
	if !strings.HasPrefix(screen[1], "║#│Author          │Title") || strings.Contains(screen[1], "Sequence") {
		t.Errorf("narrower: the header is %q", screen[1])
	}
	if !strings.HasPrefix(screen[3], "║1│Doe, Jane") {
		t.Errorf("narrower: the first row is %q, want the book of Jane Doe", screen[3])
	}

	// Closing the dialog shows the reader at the size the terminal has now,
	// formatted for it, with the same text at the top.
	s.Press("Escape")
	top, total, lines := reflowedAt(t, book, 80, 3, 50)
	screen = s.waitFrame(fmt.Sprintf("[%d/%d]", top+1, total), 50, 18)
	if got, want := textOf(screen)[0], cut(lines[top], 48); got != want {
		t.Errorf("after the dialog the first line of text is %q, want %q", got, want)
	}

	// And the other way round: a resize with the reader on top, then the
	// dialog.
	s.Resize(80, 24)
	after := textOf(s.waitFrame(goldenPosition(3), 80, 24))
	if strings.Join(after, "\n") != strings.Join(before, "\n") {
		t.Errorf("after resizing back the text is\n%s\nwant\n%s", strings.Join(after, "\n"), strings.Join(before, "\n"))
	}
	s.Press("F2")
	s.waitFrame("Book list []", 80, 24)
	s.Press("Escape")
	s.waitFrame(goldenPosition(3), 80, 24)

	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stderr := s.Stderr(); stderr != "" {
		t.Errorf("standard error is not empty:\n%s", stderr)
	}
	if gotBook, line, total := s.LastFile(); gotBook != book || line != 3 || total != goldenLines {
		t.Errorf("last file = %q %d/%d, want %q 3/%d", gotBook, line, total, book, goldenLines)
	}
	if records := s.LibraryRecords(); len(records) != 1 {
		t.Errorf("library records = %v, want one", records)
	}
}

// reflowedAt returns where the reader is after the terminal changed its
// width from fromCols to toCols columns while line (from 0) was at the top:
// the line at the new width that holds the same place in the book (#118),
// the number of lines at the new width, and the lines. The book is
// formatted as the program does it, without justification.
func reflowedAt(t *testing.T, book string, fromCols, line, toCols int) (top, total int, lines []string) {
	t.Helper()
	_, parsed, err := fb2text.ParseBook(book, true)
	if err != nil {
		t.Fatalf("cannot parse %s: %v", book, err)
	}
	from, err := fb2text.FormatRows(parsed, max(fromCols, app.MinTerminalWidth)-2, false)
	if err != nil {
		t.Fatal(err)
	}
	to, err := fb2text.FormatRows(parsed, max(toCols, app.MinTerminalWidth)-2, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range to {
		lines = append(lines, r.Text)
	}
	return fb2text.RowOf(to, from[line].Line, from[line].Offset), len(to), lines
}

// A resize formats the book again for the new width (#13), and the text at
// the top of the reader stays at the top: the reader shows the line of the
// new width that holds the place it was at, a line in the middle of a
// paragraph as well (#118). Back at the first width the text is what it
// was, however often the width changed in between, and the place saved is
// the one the reader was at.
func TestResizeKeepsTheTextAtTheTop(t *testing.T) {
	dir := t.TempDir()
	book := Book(t, dir, "english.fb2")

	// a line in the middle of a paragraph, past the first page
	_, _, lines80 := reflowedAt(t, book, 80, 0, 80)
	_, parsed, err := fb2text.ParseBook(book, true)
	if err != nil {
		t.Fatal(err)
	}
	rows80, err := fb2text.FormatRows(parsed, 78, false)
	if err != nil {
		t.Fatal(err)
	}
	line := 0
	for i := 8; i < len(rows80); i++ {
		if rows80[i].Offset > 0 {
			line = i
			break
		}
	}
	if line == 0 {
		t.Fatal("the sample book has no line in the middle of a paragraph")
	}

	s := Start(t, Options{Dir: dir}, book)
	s.WaitTitle(goldenPosition(0))
	for range line {
		s.Press("Down")
	}
	before := textOf(s.waitFrame(goldenPosition(line), 80, 24))
	if before[0] != cut(lines80[line], 78) {
		t.Fatalf("at line %d the first row is %q, want %q", line, before[0], lines80[line])
	}
	firstWord := strings.Fields(before[0])[0]

	for _, size := range []struct {
		name       string
		cols, rows int
	}{
		{"narrower", 50, 24},
		{"wider", 120, 30},
		{"narrowest", app.MinTerminalWidth, app.MinTerminalHeight},
	} {
		top, total, lines := reflowedAt(t, book, 80, line, size.cols)
		s.Resize(size.cols, size.rows)
		screen := s.waitFrame(fmt.Sprintf("[%d/%d]", top+1, total), size.cols, size.rows)
		got := textOf(screen)[0]
		if want := cut(lines[top], size.cols-2); got != want {
			t.Errorf("%s: the first row is %q, want %q", size.name, got, want)
		}
		if !strings.Contains(got, firstWord) {
			t.Errorf("%s: the first row %q does not hold %q, the text that was at the top", size.name, got, firstWord)
		}
	}

	s.Resize(80, 24)
	after := textOf(s.waitFrame(goldenPosition(line), 80, 24))
	if strings.Join(after, "\n") != strings.Join(before, "\n") {
		t.Errorf("back at 80x24 the text is\n%s\nwant\n%s", strings.Join(after, "\n"), strings.Join(before, "\n"))
	}

	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if gotBook, gotLine, total := s.LastFile(); gotBook != book || gotLine != line || total != goldenLines {
		t.Errorf("last file = %q %d/%d, want %q %d/%d", gotBook, gotLine, total, book, line, goldenLines)
	}
}

// A reader started in a terminal that is too small has its text formatted
// for the smallest width; when the terminal is made large enough, the text
// is formatted for the width it has then, not left at 25 columns (#13).
func TestResizeStartedTooSmallThenEnlarged(t *testing.T) {
	dir := t.TempDir()
	book := Book(t, dir, "english.fb2")
	s := Start(t, Options{Dir: dir, Cols: 20, Rows: 10}, book)
	s.waitTooSmall(20, 10)

	s.Resize(80, 24)
	screen := s.waitFrame(goldenPosition(0), 80, 24)
	_, _, lines := reflowedAt(t, book, 80, 0, 80)
	for i, row := range textOf(screen) {
		if want := cut(lines[i], 78); row != want {
			t.Errorf("row %d = %q, want the line of a terminal of 80 columns, %q", i, row, want)
		}
	}

	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
}

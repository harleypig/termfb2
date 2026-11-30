//go:build terminal

package termtest

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// The keys and the mouse in the reading view (issue #58).
//
// Most of these tests read reader-long.fb2: 120 one-line paragraphs after an
// empty first line, 121 lines at any width, so a position is easy to see and
// several pages fit. WaitAt checks the title line and every row of the text,
// so "the reader is at line n" always means both.
//
// A key that must do nothing is followed by a key that moves one line. The
// program handles keys in the order they come, so if the reader then shows
// exactly the next line, the first key did not move it and did not open or
// close anything - and no test has to wait and see that nothing happens.

var (
	readerLineDownKeys = []string{"Down", "j", "J"}
	readerLineUpKeys   = []string{"Up", "k", "K"}
	readerPageDownKeys = []string{"PageDown", "Space", "d", "D"}
	readerPageUpKeys   = []string{"PageUp", "u", "U"}
)

func TestReaderLineKeys(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{})

	line := 0
	for _, key := range readerLineDownKeys {
		t.Logf("%s: one line down", key)
		r.Press(key)
		line++
		r.WaitAt(line)
	}
	// once more, to be sure every key was counted: three keys, three lines
	if line != 3 {
		t.Fatalf("line = %d, want 3", line)
	}
	for _, key := range readerLineUpKeys {
		t.Logf("%s: one line up", key)
		r.Press(key)
		line--
		r.WaitAt(line)
	}
}

func TestReaderPageKeys(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{})
	if r.Page() != 21 {
		t.Fatalf("a page is %d lines, want 21 in a terminal of 24 rows", r.Page())
	}

	line := 0
	rows := r.WaitAt(line)
	for _, key := range readerPageDownKeys {
		t.Logf("%s: one page down", key)
		lastVisible := rows[len(rows)-1]
		r.Press(key)
		line += r.Page()
		rows = r.WaitAt(line)
		// the page overlaps by one line, so that the place is not lost
		if rows[0] != lastVisible {
			t.Errorf("%s: the first line is %q, want the line that was the last visible one: %q", key, rows[0], lastVisible)
		}
	}
	for _, key := range readerPageUpKeys {
		t.Logf("%s: one page up", key)
		firstVisible := rows[0]
		r.Press(key)
		line -= r.Page()
		rows = r.WaitAt(line)
		if rows[len(rows)-1] != firstVisible {
			t.Errorf("%s: the last line is %q, want the line that was the first visible one: %q", key, rows[len(rows)-1], firstVisible)
		}
	}
}

// Home and End are not in the README; they are keys of the widget.
func TestReaderHomeAndEnd(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{})

	r.Press("End")
	rows := r.WaitAt(r.Last())
	if want := "  Paragraph 120 of the long book."; rows[0] != want {
		t.Errorf("after End the first line is %q, want the last line of the book %q", rows[0], want)
	}

	r.Press("Home")
	r.WaitAt(0)

	// from the middle as well
	r.Press("PageDown", "Down")
	r.WaitAt(r.Page() + 1)
	r.Press("Home")
	r.WaitAt(0)
}

func TestReaderStopsAtTheFirstLine(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{})

	keys := append(append([]string{}, readerLineUpKeys...), readerPageUpKeys...)
	keys = append(keys, "Home")
	for _, key := range keys {
		t.Logf("%s at the first line", key)
		r.Press(key, "Down")
		r.WaitAt(1)
		r.Press("Up")
		r.WaitAt(0)
	}

	// A page up that does not have a whole page above it stops at the first
	// line.
	r.Press("Down", "Down", "Down")
	r.WaitAt(3)
	r.Press("PageUp")
	r.WaitAt(0)
}

func TestReaderStopsAtTheLastLine(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{})
	last := r.Last()
	r.Press("End")
	r.WaitAt(last)

	keys := append(append([]string{}, readerLineDownKeys...), readerPageDownKeys...)
	keys = append(keys, "End")
	for _, key := range keys {
		t.Logf("%s at the last line", key)
		r.Press(key, "Up")
		r.WaitAt(last - 1)
		r.Press("Down")
		r.WaitAt(last)
	}

	// A page down that does not have a whole page below it stops at the last
	// line.
	r.Press("Up", "Up", "Up")
	r.WaitAt(last - 3)
	r.Press("PageDown")
	r.WaitAt(last)
}

func TestReaderEndMarker(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{})

	// Not while the text fills the window.
	if screen := strings.Join(r.Screen(), "\n"); strings.Contains(screen, endMarker) {
		t.Errorf("the end marker is on the first page of a long book:\n%s", screen)
	}

	// With the last line at the top: five empty rows, then the marker in
	// the middle of the row, and nothing else.
	r.Press("End")
	rows := r.WaitAt(r.Last())
	for i, row := range rows {
		switch {
		case i == 0:
			if row == "" {
				t.Errorf("the last line of the book is not on the first row")
			}
		case i == 1+endMarkerGap:
			if strings.TrimSpace(row) != endMarker {
				t.Errorf("row %d = %q, want the end marker", i+1, row)
			}
			left := utf8.RuneCountInString(row) - len(endMarker)
			right := r.Width - utf8.RuneCountInString(row)
			if left != right && left+1 != right {
				t.Errorf("the end marker is not centred: %d spaces before it and %d after it", left, right)
			}
		default:
			if row != "" {
				t.Errorf("row %d = %q, want an empty row past the end of the book", i+1, row)
			}
		}
	}

	// It comes into view from below as the end gets near: one page before
	// the end the last line is on the last row and the marker is not shown
	// yet, a few lines later it is.
	r.Press("PageUp")
	rows = r.WaitAt(r.Last() - r.Page())
	if screen := strings.Join(rows, "\n"); strings.Contains(screen, endMarker) {
		t.Errorf("the end marker is shown although the last line is on the last row:\n%s", screen)
	}
	for i := 0; i <= endMarkerGap; i++ {
		r.Press("Down")
	}
	rows = r.WaitAt(r.Last() - r.Page() + endMarkerGap + 1)
	if got := strings.TrimSpace(rows[len(rows)-1]); got != endMarker {
		t.Errorf("the last row is %q, want the end marker", got)
	}
}

// A book that is shorter than the window shows the marker from the start.
func TestReaderEndMarkerOfAShortBook(t *testing.T) {
	r := openReader(t, "reader-cyrillic.fb2", readerOptions{})
	if len(r.Lines) != 3 {
		t.Fatalf("the book has %d lines, want 3", len(r.Lines))
	}
	rows := r.WaitAt(0)
	if got := strings.TrimSpace(rows[3+endMarkerGap]); got != endMarker {
		t.Errorf("row %d = %q, want the end marker", 3+endMarkerGap+1, got)
	}
}

func TestReaderF2OpensTheLibrary(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{})
	r.Press("Down", "Down")
	r.WaitAt(2)

	r.Press("F2")
	r.WaitTitle("Book list []")

	// Closing it shows the reader where it was.
	r.Press("Escape")
	r.WaitAt(2)
}

func TestReaderF2DoesNothingWithoutTheLibrary(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{Conf: "useDb = 0\n"})
	r.Press("Down", "Down")
	r.WaitAt(2)

	// If F2 had opened the library, the Down that follows would not move
	// the reader, and the title would be the one of the library.
	r.Press("F2", "Down")
	r.WaitAt(3)
	if screen := strings.Join(r.Screen(), "\n"); strings.Contains(screen, "Book list") {
		t.Errorf("the library is open although it is switched off:\n%s", screen)
	}
	r.Press("F2", "Up")
	r.WaitAt(2)
}

func TestReaderOtherKeysDoNothing(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{})
	line := 5
	for i := 0; i < line; i++ {
		r.Press("Down")
	}
	r.WaitAt(line)

	// Keys of other readers and pagers, keys next to the ones that are
	// used, and keys that mean something in the library. Not here: Ctrl+Q,
	// Ctrl+S, Ctrl+P and Ctrl+W, which the UI library takes for itself (see
	// TestReaderKeyAfterCtrlQActsTwice and the notes in the pull request),
	// and F2 (see above).
	keys := []string{
		"Left", "Right", "Enter", "Tab", "BTab", "Escape", "BSpace", "DC", "IC",
		"F1", "F3", "F4", "F5", "F10", "F12",
		"h", "l", "g", "G", "q", "Q", "n", "N", "p", "b", "f", "x", "z",
		"0", "1", "9", "/", "?", ".", ",", "+", "<", ">",
		"C-a", "C-b", "C-d", "C-e", "C-f", "C-n", "C-u", "C-l", "C-r",
	}
	for _, key := range keys {
		t.Logf("%s", key)
		r.Press(key, "Down")
		line++
		r.WaitAt(line)
	}

	if code := r.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if _, saved, total := r.LastFile(); saved != line || total != len(r.Lines) {
		t.Errorf("saved position = %d/%d, want %d/%d", saved, total, line, len(r.Lines))
	}
}

// After Ctrl+Q the next key acts twice, if it is a key with a name: an arrow,
// Page Down, Home. This is not wanted, it is how the UI library works (clui
// v1.2.1, Composer.processKey): Ctrl+Q, Ctrl+S, Ctrl+P and Ctrl+W start a
// two-key command; if the second key does not complete one, it is passed to
// the window once as an ordinary key and then a second time as the end of the
// unfinished command. The second time only the code of the key is passed on,
// not its character, so a letter such as j acts once. The test pins this down
// so that a change is noticed; it should go away with the UI library (#19).
func TestReaderKeyAfterCtrlQActsTwice(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{})
	r.Press("Down")
	r.WaitAt(1)

	// Down after Ctrl+Q: from line 2 to line 4, as seen in a real terminal.
	r.Press("C-q", "Down")
	r.WaitAt(3)
	// The key after that is an ordinary one again.
	r.Press("Down")
	r.WaitAt(4)

	// The same for the other keys with a name ...
	r.Press("C-q", "Up")
	r.WaitAt(2)
	r.Press("C-q", "PageDown")
	r.WaitAt(2 + 2*r.Page())
	r.Press("Up")
	r.WaitAt(1 + 2*r.Page())
	r.Press("C-q", "PageUp")
	r.WaitAt(1)

	// ... but a letter acts once.
	r.Press("C-q", "j")
	r.WaitAt(2)
	r.Press("j")
	r.WaitAt(3)
	r.Press("C-q", "d")
	r.WaitAt(3 + r.Page())

	// And the program still closes with two Ctrl+Q after all that.
	if code := r.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
}

// The widget takes a click of the left button as a page key: in the upper
// half of the text one page up, in the lower half one page down.
func TestReaderMouseClickTurnsThePage(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{})
	page := r.Page()

	// The text area starts on the second row of the terminal. With 22 rows
	// of text, rows 2 to 12 are the upper half and rows 13 to 23 the lower.
	const firstRow, lastUpperRow, firstLowerRow, lastRow = 2, 12, 13, 23

	readerMouse(r.Session, 0, 40, lastRow)
	r.WaitAt(page)
	readerMouse(r.Session, 0, 2, firstLowerRow)
	r.WaitAt(2 * page)
	readerMouse(r.Session, 0, 79, firstLowerRow)
	r.WaitAt(3 * page)

	readerMouse(r.Session, 0, 40, firstRow)
	r.WaitAt(2 * page)
	readerMouse(r.Session, 0, 79, lastUpperRow)
	r.WaitAt(page)
	readerMouse(r.Session, 0, 2, lastUpperRow)
	r.WaitAt(0)

	// At the first line a click in the upper half does nothing.
	readerMouse(r.Session, 0, 40, firstRow)
	r.Press("Down")
	r.WaitAt(1)
}

// The wheel and the other buttons do nothing in the reader. For the wheel
// that is what the widget does, not what a reader would expect; it is pinned
// here and listed in the pull request as a question.
func TestReaderMouseWheelAndOtherButtonsDoNothing(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{})
	line := 5
	for i := 0; i < line; i++ {
		r.Press("Down")
	}
	r.WaitAt(line)

	events := []struct {
		name   string
		button int
		row    int
	}{
		{"wheel down", 65, 20},
		{"wheel up", 64, 5},
		{"wheel down in the upper half", 65, 5},
		{"wheel up in the lower half", 64, 20},
		{"middle button", 1, 20},
		{"right button", 2, 20},
		{"right button in the upper half", 2, 5},
	}
	for _, ev := range events {
		t.Logf("%s", ev.name)
		readerMouse(r.Session, ev.button, 40, ev.row)
		r.Press("Down")
		line++
		r.WaitAt(line)
	}
}

// The title bar of the reader has the buttons of the UI library. The one on
// the right closes the window - and the program goes on running behind an
// empty screen, where no key but Ctrl+Q Ctrl+Q does anything. Ctrl+W Ctrl+C
// is the same command from the keyboard.
//
// Either would be right: the program ends, as it does for Ctrl+Q Ctrl+Q, or
// the reader stays. The test accepts both and refuses the empty screen.
func TestReaderCloseButtonDoesNotLeaveAnEmptyScreen(t *testing.T) {
	t.Skip("known bug: closing the reader window (click on [■] in the title bar, or Ctrl+W Ctrl+C) leaves an empty screen with the program still running")

	closeIt := map[string]func(r *readerView){
		"click on the close button": func(r *readerView) { readerMouse(r.Session, 0, 79, 1) },
		"Ctrl+W Ctrl+C":             func(r *readerView) { r.Press("C-w", "C-c") },
	}
	for name, closeWindow := range closeIt {
		t.Run(name, func(t *testing.T) {
			r := openReader(t, "reader-long.fb2", readerOptions{})
			r.Press("Down", "Down")
			r.WaitAt(2)

			closeWindow(r)
			r.Press("Down")
			r.waitFor("the program to end or the reader to go on", func(screen []string) bool {
				return !r.Running() || titleOf(screen) == r.TitleAt(3)
			})
			if r.Running() {
				r.WaitAt(3)
				return
			}
			if code := r.WaitExit(); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
		})
	}
}

// The button "^" at the left of the title bar switches the window between
// the whole terminal and its smallest size. The text is not formatted again
// for the small window, it is cut. Whether the reader should have this button
// at all is a question for the pull request; the test pins what it does: a
// second click brings the reader back as it was.
func TestReaderMaximizeButtonShrinksAndRestoresTheWindow(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{})
	r.Press("Down", "Down")
	r.WaitAt(2)

	// ╔[_^]═ : the button is the fourth character of the title bar
	readerMouse(r.Session, 0, 4, 1)
	screen := r.waitFor("a window smaller than the terminal", func(screen []string) bool {
		return utf8.RuneCountInString(screen[0]) < 80 && strings.HasPrefix(screen[0], "╔")
	})
	if !strings.Contains(strings.Join(screen, "\n"), "Paragraph 002") {
		t.Errorf("the small window does not show the text:\n%s", strings.Join(screen, "\n"))
	}

	readerMouse(r.Session, 0, 4, 1)
	r.WaitAt(2)
}

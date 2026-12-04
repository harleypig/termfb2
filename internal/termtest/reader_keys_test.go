//go:build terminal

package termtest

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/harleypig/termreader/internal/app"
)

// The keys and the mouse in the reading view (issue #58).
//
// Most of these tests read reader-long.fb2: 120 one-line paragraphs, 120
// lines at any width (longSampleLines), so a position is easy to see and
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
	readerPageDownKeys = []string{"PageDown", "Space", "f", "F", "C-f"}
	readerPageUpKeys   = []string{"PageUp", "b", "B", "C-b"}
	// d and u move by half a page, as in less and vi (#112), and so do
	// Ctrl+D and Ctrl+U (#152)
	readerHalfDownKeys = []string{"d", "D", "C-d"}
	readerHalfUpKeys   = []string{"u", "U", "C-u"}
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

func TestReaderHalfPageKeys(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{})
	if r.HalfPage() != 11 {
		t.Fatalf("half a page is %d lines, want 11 in a terminal of 24 rows", r.HalfPage())
	}

	line := 0
	for _, key := range readerHalfDownKeys {
		t.Logf("%s: half a page down", key)
		r.Press(key)
		line += r.HalfPage()
		r.WaitAt(line)
	}
	for _, key := range readerHalfUpKeys {
		t.Logf("%s: half a page up", key)
		r.Press(key)
		line -= r.HalfPage()
		r.WaitAt(line)
	}
}

// Home and g go to the first line; End and G show the last page: the last
// line, the empty rows after it and the end marker, readerEndSpace above the
// bottom (#112, #227): at 24 rows two empty rows below the marker.
func TestReaderHomeAndEnd(t *testing.T) {
	for _, keys := range [][2]string{{"Home", "End"}, {"g", "G"}} {
		t.Run(keys[0]+" and "+keys[1], func(t *testing.T) {
			r := openReader(t, "reader-long.fb2", readerOptions{})
			end := r.EndRow()
			if end != r.Height-3 {
				t.Fatalf("the end marker is on row %d of %d at the last position, want two empty rows below it", end+1, r.Height)
			}

			r.Press(keys[1])
			rows := r.WaitAt(r.LastPage())
			if want := "  Paragraph 120 of the long book."; rows[end-endMarkerGap-1] != want {
				t.Errorf("after %s the line above the empty rows is %q, want the last line of the book %q", keys[1], rows[end-endMarkerGap-1], want)
			}
			if got := strings.TrimSpace(rows[end]); got != endMarker {
				t.Errorf("after %s row %d is %q, want the end marker", keys[1], end+1, got)
			}
			for i := end + 1; i < len(rows); i++ {
				if rows[i] != "" {
					t.Errorf("after %s row %d below the end marker is %q, want it empty", keys[1], i+1, rows[i])
				}
			}

			r.Press(keys[0])
			r.WaitAt(0)

			// from the middle as well
			r.Press("PageDown", "Down")
			r.WaitAt(r.Page() + 1)
			r.Press(keys[0])
			r.WaitAt(0)
		})
	}
}

func TestReaderStopsAtTheFirstLine(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{})

	keys := append(append([]string{}, readerLineUpKeys...), readerPageUpKeys...)
	keys = append(append(keys, readerHalfUpKeys...), "Home", "g")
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

// The end of the book is one place for every key (#227): End goes to the
// last position, and no key moves the text further from there.
func TestReaderStopsAtTheLastPosition(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{})
	last := r.LastPage()
	r.Press("End")
	r.WaitAt(last)
	r.Press("PageDown", "Up")
	r.WaitAt(last - 1)

	keys := append(append([]string{}, readerLineDownKeys...), readerPageDownKeys...)
	keys = append(append(keys, readerHalfDownKeys...), "End", "G")
	for _, key := range keys {
		t.Logf("%s at the last position", key)
		r.Press("Down")
		r.WaitAt(last)
		r.Press(key, "Up")
		r.WaitAt(last - 1)
	}

	// A page down that does not have a whole page below it stops at the last
	// position.
	r.Press("Up", "Up")
	r.WaitAt(last - 3)
	r.Press("PageDown")
	r.WaitAt(last)

	// So does Page Down from the top: the last press stops there rather than
	// scrolling on by a whole page.
	r.Press("Home")
	r.WaitAt(0)
	for line := 0; line < last; line += r.Page() {
		r.Press("PageDown")
		r.WaitAt(min(line+r.Page(), last))
	}
}

func TestReaderEndMarker(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{})

	// Not while the text fills the window.
	if screen := strings.Join(r.Screen(), "\n"); strings.Contains(screen, endMarker) {
		t.Errorf("the end marker is on the first page of a long book:\n%s", screen)
	}

	// At the end of the book: the last line, five empty rows, then the
	// marker in the middle of the row, and nothing else below it.
	r.Press("End")
	rows := r.WaitAt(r.LastPage())
	end := r.EndRow()
	for i, row := range rows {
		switch {
		case i < end-endMarkerGap:
			if row == "" {
				t.Errorf("row %d of the book is empty", i+1)
			}
		case i == end:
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
	for top := r.LastPage(); top > r.Last()-r.Page(); top-- {
		r.Press("Up")
	}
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
	const lines = 2
	if len(r.Lines) != lines {
		t.Fatalf("the book has %d lines, want %d", len(r.Lines), lines)
	}
	rows := r.WaitAt(0)
	if got := strings.TrimSpace(rows[lines+endMarkerGap]); got != endMarker {
		t.Errorf("row %d = %q, want the end marker", lines+endMarkerGap+1, got)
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

	// F2 closes it as well (#37).
	r.Press("F2")
	r.WaitTitle("Book list []")
	r.Press("F2")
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
	// used, and keys that mean something in the library. Not here: Ctrl+Q
	// and q, and Ctrl+S, Ctrl+P and Ctrl+W, which were keys of the first UI
	// library (see TestReaderKeyAfterAPrefixKeyActsOnce), F2 (see above),
	// and the keys of the help (keys_help_test.go). Ctrl+L draws the screen
	// again and moves nothing.
	keys := []string{
		"Left", "Right", "Enter", "Tab", "BTab", "Escape", "BSpace", "DC", "IC",
		"F3", "F4", "F5", "F10", "F12",
		"l", "p", "x", "z",
		"0", "1", "9", ".", ",", "+", "<", ">",
		"C-a", "C-e", "C-n", "C-l", "C-r",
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

// After Ctrl+Q, the first key of the only two-key command of the program,
// and after Ctrl+W, Ctrl+S and Ctrl+P, which began the two-key commands of
// the UI library the program was first written with, a key that does not
// complete a command acts once, as it always does.
//
// It used to act twice if it was a key with a name: an arrow, Page Down,
// Home (#65). That was how that library worked (clui v1.2.1,
// Composer.processKey): the second key was passed to the window once as an
// ordinary key and then a second time as the end of the unfinished command.
// Only Ctrl+Q waits for a second key now.
func TestReaderKeyAfterAPrefixKeyActsOnce(t *testing.T) {
	for _, prefix := range []string{"C-q", "C-w", "C-s", "C-p"} {
		t.Run(prefix, func(t *testing.T) {
			r := openReader(t, "reader-long.fb2", readerOptions{})
			page := r.Page()
			r.Press("Down")
			r.WaitAt(1)

			r.Press(prefix, "Down")
			r.WaitAt(2)
			// The key after that is an ordinary one as well.
			r.Press("Down")
			r.WaitAt(3)

			r.Press(prefix, "Up")
			r.WaitAt(2)
			r.Press(prefix, "PageDown")
			r.WaitAt(2 + page)
			r.Press("Up")
			r.WaitAt(1 + page)
			r.Press(prefix, "PageUp")
			r.WaitAt(1)
			r.Press(prefix, "Space")
			r.WaitAt(1 + page)
			r.Press(prefix, "End")
			r.WaitAt(r.LastPage())
			r.Press(prefix, "Home")
			r.WaitAt(0)

			// Letters always acted once.
			r.Press(prefix, "j")
			r.WaitAt(1)
			r.Press("j")
			r.WaitAt(2)
			r.Press(prefix, "d")
			r.WaitAt(2 + r.HalfPage())
			r.Press(prefix, "u")
			r.WaitAt(2)

			// A key that does not move the text - Up at the first line, a
			// key the reader does not know - is not doubled either, and
			// nor is the key after it.
			r.Press("Home")
			r.WaitAt(0)
			r.Press(prefix, "Up", "Down")
			r.WaitAt(1)
			r.Press(prefix, "x", "Down")
			r.WaitAt(2)

			// Any key ends the two-key command: the first key does not
			// wait for more. So the program closes with two Ctrl+Q right
			// after it, and not with three. (clui kept Ctrl+S and Ctrl+P
			// waiting after an arrow key, and Ctrl+W after its command.)
			for _, key := range []string{"Left", "Right", "Tab", "Enter", "C-c", "C-h"} {
				r.Press(prefix, key)
			}
			r.Press(prefix, "Left")
			if code := r.Quit(); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if _, saved, total := r.LastFile(); saved != 2 || total != len(r.Lines) {
				t.Errorf("saved position = %d/%d, want 2/%d", saved, total, len(r.Lines))
			}
		})
	}
}

// A click of the left button is a page key in the bands at the top and the
// bottom of the terminal, and nothing between them (issue #225): with the
// default readerClickArea of 10 each band of 24 rows is 2 rows, the title
// row and the frame's bottom row included.
func TestReaderMouseClickTurnsThePage(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{})
	page := r.Page()

	// terminal rows from 1: the top band 1-2, the bottom band 23-24
	const topRow, lastTopRow, firstBottomRow, bottomRow = 1, 2, 23, 24

	readerMouse(r.Session, 0, 40, bottomRow)
	r.WaitAt(page)
	readerMouse(r.Session, 0, 1, firstBottomRow)
	r.WaitAt(2 * page)
	readerMouse(r.Session, 0, 80, firstBottomRow)
	r.WaitAt(3 * page)

	readerMouse(r.Session, 0, 40, topRow)
	r.WaitAt(2 * page)
	readerMouse(r.Session, 0, 80, lastTopRow)
	r.WaitAt(page)
	readerMouse(r.Session, 0, 1, lastTopRow)
	r.WaitAt(0)

	// At the first line a click in the top band does nothing; nor do the
	// rows just outside the bands, and the middle.
	readerMouse(r.Session, 0, 40, topRow)
	r.Press("Down")
	r.WaitAt(1)
	for _, row := range []int{lastTopRow + 1, 12, firstBottomRow - 1} {
		readerMouse(r.Session, 0, 40, row)
		r.Press("Down")
	}
	r.WaitAt(4)
}

// Holding the left button and moving the mouse is one click, where the
// button went down. The terminal reports every cell the mouse moves over, and
// each report used to turn one more page.
func TestReaderMouseDragIsOneClick(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{})
	page := r.Page()

	readerMouseDrag(r.Session, [][2]int{{40, 23}, {41, 23}, {42, 23}, {42, 24}, {43, 24}})
	r.WaitAt(page)
	r.Press("Down")
	r.WaitAt(page + 1)

	// from the bottom band into the top band: still one page down
	readerMouseDrag(r.Session, [][2]int{{40, 23}, {40, 12}, {40, 2}})
	r.Press("Down")
	r.WaitAt(2*page + 2)

	// from the top band into the bottom band: one page up
	readerMouseDrag(r.Session, [][2]int{{40, 2}, {40, 12}, {40, 23}})
	r.Press("Down")
	r.WaitAt(page + 3)
}

// The wheel scrolls the text by a few lines, wherever the mouse is, and stops
// at both ends of the book (#65).
func TestReaderMouseWheelScrolls(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{})
	const step = app.WheelLines
	const wheelUp, wheelDown = 64, 65

	// At the first line the wheel up does nothing.
	readerMouse(r.Session, wheelUp, 40, 5)
	r.Press("Down")
	r.WaitAt(1)

	readerMouse(r.Session, wheelDown, 40, 20)
	r.WaitAt(1 + step)
	// the top band, where a click pages up: the wheel still goes down
	readerMouse(r.Session, wheelDown, 40, 2)
	r.WaitAt(1 + 2*step)
	// on the frame
	readerMouse(r.Session, wheelDown, 1, 1)
	r.WaitAt(1 + 3*step)
	readerMouse(r.Session, wheelUp, 40, 20)
	r.WaitAt(1 + 2*step)
	readerMouse(r.Session, wheelUp, 40, 5)
	r.WaitAt(1 + step)

	// Not past the first line ...
	readerMouse(r.Session, wheelUp, 40, 5)
	r.WaitAt(1)
	readerMouse(r.Session, wheelUp, 40, 5)
	r.WaitAt(0)
	readerMouse(r.Session, wheelUp, 40, 5)
	r.Press("Down")
	r.WaitAt(1)

	// ... and not past the last position, where End goes (#227): a turn
	// that would go further stops there.
	last := r.LastPage()
	r.Press("End", "Up", "Up")
	r.WaitAt(last - 2)
	readerMouse(r.Session, wheelDown, 40, 20)
	r.WaitAt(last)
	readerMouse(r.Session, wheelDown, 40, 20)
	r.Press("Up")
	r.WaitAt(last - 1)

	// Keys go on from where the wheel left the text, and that is the place
	// that is saved.
	readerMouse(r.Session, wheelUp, 40, 20)
	r.WaitAt(last - 1 - step)
	if code := r.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if _, saved, total := r.LastFile(); saved != last-1-step || total != len(r.Lines) {
		t.Errorf("saved position = %d/%d, want %d/%d", saved, total, last-1-step, len(r.Lines))
	}
}

// The wheel between Ctrl+Q and Ctrl+Q does not take the first Ctrl+Q back.
func TestReaderMouseWheelBetweenCtrlQ(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{})

	r.Press("C-q")
	readerMouse(r.Session, 65, 40, 20)
	r.WaitAt(app.WheelLines)
	r.Press("C-q")
	if code := r.WaitExit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
}

// The middle and the right button do nothing in the reader.
func TestReaderMouseOtherButtonsDoNothing(t *testing.T) {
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
		{"middle button in the bottom band", 1, 23},
		{"middle button in the top band", 1, 2},
		{"right button in the bottom band", 2, 23},
		{"right button in the top band", 2, 2},
	}
	for _, ev := range events {
		t.Logf("%s", ev.name)
		readerMouse(r.Session, ev.button, 40, ev.row)
		r.Press("Down")
		line++
		r.WaitAt(line)
	}
}

// The reader window cannot be closed (#65). The UI library the program was
// first written with closed the window on top for Ctrl+W Ctrl+C, and for a
// click on the close button it gave every window - and the program went on
// running behind an empty screen, where no key but Ctrl+Q Ctrl+Q did
// anything. The reader has no such button, and the keys do nothing; the
// program ends with Ctrl+Q Ctrl+Q only.
//
// The close button was on the title row, which is in the top click band at
// the default readerClickArea (issue #225): there the click is a page up
// from line 2, which goes to the first line, and nothing else - the window
// stays, with its frame and the text of line 0. With readerClickArea = 0 the
// same click does nothing at all. Both are run, so the guard holds at the
// default as well as with the bands off.
//
// Goes red if a click on the title row or the keys close, empty or end the
// reader, if the click at the default does not page (the band lost the
// title row), or if it pages with the bands off.
func TestReaderCloseButtonDoesNotLeaveAnEmptyScreen(t *testing.T) {
	closeIt := map[string]struct {
		conf string
		do   func(r *readerView)
		// the line at the top afterwards, from line 2
		at int
	}{
		"click where the close button was": {"", func(r *readerView) { readerMouse(r.Session, 0, 79, 1) }, 0},
		"click where the close button was, no click bands": {"readerClickArea = 0\n",
			func(r *readerView) { readerMouse(r.Session, 0, 79, 1) }, 2},
		"Ctrl+W Ctrl+C":       {"", func(r *readerView) { r.Press("C-w", "C-c") }, 2},
		"Ctrl+W Ctrl+C twice": {"", func(r *readerView) { r.Press("C-w", "C-c", "C-w", "C-c") }, 2},
		// Enter closes the library, and after Ctrl+Q the library gets it
		// twice (see TestReaderKeyAfterAPrefixKeyActsOnce; the library is
		// not protected from that). The second time there is no library
		// to close any more, and the reader is asked to close.
		"the library closed twice": {"", func(r *readerView) {
			r.Press("F2")
			r.WaitTitle("Book list [")
			r.Press("C-q", "Enter")
			r.WaitTitle(r.TitleAt(2))
		}, 2},
	}
	for name, tt := range closeIt {
		t.Run(name, func(t *testing.T) {
			r := openReader(t, "reader-long.fb2", readerOptions{Conf: tt.conf})
			r.Press("Down", "Down")
			r.WaitAt(2)

			tt.do(r)
			r.Press("Down")
			r.WaitAt(tt.at + 1)
			checkFrame(t, r.Screen(), 80, 24)
			if !r.Running() {
				t.Fatal("the program ended")
			}
			// the library still opens, and closes
			r.Press("F2")
			r.WaitTitle("Book list [")
			r.Press("Escape")
			r.WaitAt(tt.at + 1)

			if code := r.Quit(); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if _, saved, total := r.LastFile(); saved != tt.at+1 || total != len(r.Lines) {
				t.Errorf("saved position = %d/%d, want %d/%d", saved, total, tt.at+1, len(r.Lines))
			}
		})
	}
}

// A click on the frame in a click band, at the default readerClickArea,
// where a page has nowhere to go (issue #225): on the title row (where the
// close button was) and in the top left corner at the first line, and on
// the bottom border and in the bottom right corner at the last position
// (#227). The text stays where it is, the frame stays whole, and the reader
// still takes keys. On the way, a click on the bottom border a few lines
// before the end goes as far as the page key does from there: to the last
// position, not a page on.
//
// Goes red if a click in a band at either end of the book moves the text
// past it, breaks the frame, or leaves the reader not answering; or if a
// page down by click and by key end in different places.
func TestReaderFrameClickAtTheEndsOfTheBook(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{})

	// The keys are handled in order: once the reader shows line 1, the
	// clicks before Down were handled, and moved nothing.
	readerMouse(r.Session, 0, 79, 1)
	readerMouse(r.Session, 0, 1, 1)
	readerMouse(r.Session, 0, 40, 2)
	r.Press("Down")
	r.WaitAt(1)
	checkFrame(t, r.Screen(), 80, 24)

	last := r.LastPage()
	r.Press("End", "Up", "Up", "Up")
	r.WaitAt(last - 3)
	readerMouse(r.Session, 0, 40, 24)
	r.WaitAt(last)
	r.Press("Up", "Up", "Up", "PageDown")
	r.WaitAt(last)

	// at the last position a page on has nowhere to go
	readerMouse(r.Session, 0, 80, 24)
	readerMouse(r.Session, 0, 40, 23)
	r.Press("Up")
	r.WaitAt(last - 1)
	checkFrame(t, r.Screen(), 80, 24)

	if code := r.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
}

// The title bar of the reader has no buttons: it is the corner, the title
// and the frame up to the other corner (#65).
func TestReaderTitleBarHasNoButtons(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{})

	want := "╔" + r.TitleAt(0)
	want += strings.Repeat("═", 80-1-utf8.RuneCountInString(want)) + "╗"
	if got := r.Screen()[0]; got != want {
		t.Errorf("the title bar is\n%q, want\n%q", got, want)
	}
}

// The reader window always fills the terminal (#65). The UI library the
// program was first written with switched a window between the whole
// terminal and its smallest size for a click on the button "^" it gave every
// window, and for Ctrl+W Ctrl+M; the reader became a window of 27x16 with
// the text cut. It resized a window for Ctrl+S and moved it for Ctrl+P, each
// followed by arrow keys, and for dragging its border or its title with the
// mouse. None of that does anything to the reader. An arrow key after Ctrl+S
// or Ctrl+P is the arrow key it always is.
//
// Run twice: with readerClickArea = 0, where no click pages, and at the
// default, where a click or a drag that starts on the title row or the
// bottom border is in a click band (issue #225) and turns one page, back or
// on, and nothing more. turn says which way, at the default.
//
// Goes red if a click or a drag on the frame shrinks, resizes or moves the
// window or breaks its frame, at either setting; or if a press in a band
// does anything but turn one page, or one outside the bands turns one.
func TestReaderWindowCannotBeShrunkResizedOrMoved(t *testing.T) {
	drag := func(r *readerView, col, row, toCol, toRow int) {
		readerMouseDrag(r.Session, [][2]int{{col, row}, {(col + toCol) / 2, (row + toRow) / 2}, {toCol, toRow}})
	}

	// What is tried, how many lines down the text is afterwards (the arrow
	// keys of a resize or move command still scroll), and which way the
	// page turns at the default bands: -1 back, 1 on.
	commands := []struct {
		name  string
		do    func(r *readerView)
		moved int
		turn  int
	}{
		{"click where the maximize button was", func(r *readerView) { readerMouse(r.Session, 0, 4, 1) }, 0, -1},
		{"click where the bottom button was", func(r *readerView) { readerMouse(r.Session, 0, 3, 1) }, 0, -1},
		{"Ctrl+W Ctrl+M", func(r *readerView) { r.Press("C-w", "C-m") }, 0, 0},
		{"Ctrl+W Ctrl+H", func(r *readerView) { r.Press("C-w", "C-h") }, 0, 0},
		{"Ctrl+S Down Down", func(r *readerView) { r.Press("C-s", "Down", "Down") }, 2, 0},
		{"Ctrl+S Up", func(r *readerView) { r.Press("C-s", "Up") }, -1, 0},
		{"Ctrl+S Left Left Right", func(r *readerView) { r.Press("C-s", "Left", "Left", "Right") }, 0, 0},
		{"Ctrl+P Down", func(r *readerView) { r.Press("C-p", "Down") }, 1, 0},
		{"Ctrl+P Right Right Left", func(r *readerView) { r.Press("C-p", "Right", "Right", "Left") }, 0, 0},
		{"drag the title", func(r *readerView) { drag(r, 40, 1, 45, 4) }, 0, -1},
		{"drag the left border", func(r *readerView) { drag(r, 1, 10, 6, 10) }, 0, 0},
		{"drag the right border", func(r *readerView) { drag(r, 80, 10, 70, 10) }, 0, 0},
		{"drag the bottom border", func(r *readerView) { drag(r, 40, 24, 40, 18) }, 0, 1},
		{"drag the top left corner", func(r *readerView) { drag(r, 1, 1, 5, 4) }, 0, -1},
		{"drag the bottom right corner", func(r *readerView) { drag(r, 80, 24, 70, 18) }, 0, 1},
	}

	for _, bands := range []bool{false, true} {
		t.Run(map[bool]string{false: "no click bands", true: "default click bands"}[bands], func(t *testing.T) {
			conf := "readerClickArea = 0\n"
			if bands {
				conf = ""
			}
			r := openReader(t, "reader-long.fb2", readerOptions{Conf: conf})
			line := 5
			for i := 0; i < line; i++ {
				r.Press("Down")
			}
			r.WaitAt(line)

			for _, command := range commands {
				t.Logf("%s", command.name)
				command.do(r)
				if bands && command.turn != 0 {
					line = min(max(line+command.turn*r.Page(), 0), r.Last())
				}
				// The keys are handled in order: when the reader shows the
				// next line, the command has been handled. WaitAt checks
				// every row of the text; the frame is checked here.
				r.Press("Down")
				line += command.moved + 1
				r.WaitAt(line)
				checkFrame(t, r.Screen(), 80, 24)
			}

			if code := r.Quit(); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if _, saved, total := r.LastFile(); saved != line || total != len(r.Lines) {
				t.Errorf("saved position = %d/%d, want %d/%d", saved, total, line, len(r.Lines))
			}
		})
	}
}

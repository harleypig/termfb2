package tui

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/harleypig/termreader/internal/app"
	"github.com/harleypig/termreader/internal/fb2text"
	"github.com/harleypig/termreader/internal/testsupport"
)

// The keys that move the text, each from the middle of the book, in a
// terminal of 24 rows: 22 rows of text, so a page is 21 lines.
func TestReaderKeysMoveTheText(t *testing.T) {
	s := openBook(t, bookOptions{})
	if got := s.display.page(); got != 21 {
		t.Fatalf("a page is %d lines, want 21 in a terminal of 24 rows", got)
	}
	if len(s.lines) != longBookLines {
		t.Fatalf("the book has %d lines, want %d", len(s.lines), longBookLines)
	}
	s.wantAt(0)

	const start = 50
	for _, tt := range []struct {
		key  string
		want int
	}{
		{"Up", start - 1}, {"k", start - 1}, {"K", start - 1},
		{"Down", start + 1}, {"j", start + 1}, {"J", start + 1},
		{"PageUp", start - 21}, {"b", start - 21}, {"B", start - 21}, {"C-b", start - 21},
		{"PageDown", start + 21}, {"Space", start + 21}, {"f", start + 21}, {"F", start + 21}, {"C-f", start + 21},
		// half of the 22 rows of text (#112)
		{"u", start - 11}, {"U", start - 11},
		{"d", start + 11}, {"D", start + 11},
		// Ctrl+U and Ctrl+D as u and d, as in less and vi (#152)
		{"C-u", start - 11}, {"C-d", start + 11},
		{"Home", 0}, {"g", 0},
		// the last page: the last line, five empty rows and the marker of
		// the end in the 22 rows of text (#112), two rows above the bottom
		// (#227)
		{"End", longBookEnd}, {"G", longBookEnd},
	} {
		s.press("Home")
		for range start {
			s.press("Down")
		}
		s.wantAt(start)

		s.press(tt.key)
		if s.display.book.top != tt.want {
			t.Errorf("%s from line %d goes to line %d, want %d", tt.key, start, s.display.book.top, tt.want)
		}
		s.wantAt(s.display.book.top)
	}
}

// The text stops at the first line of the book and at its last position
// (#227): a key that would go past it goes to it, and one that is pressed
// there changes nothing.
func TestReaderStopsAtBothEnds(t *testing.T) {
	s := openBook(t, bookOptions{})
	last := longBookEnd

	for _, key := range []string{"Up", "k", "K", "PageUp", "b", "C-b", "u", "U", "Home", "g"} {
		s.press(key)
		s.wantAt(0)
	}
	s.press("Down", "Down", "Down", "PageUp")
	s.wantAt(0)

	// End shows the last page (#112); the keys that move on stop there too
	// (#227).
	s.press("End")
	s.wantAt(last)
	s.press("PageDown")
	s.wantAt(last)
	for _, key := range []string{"Down", "j", "J", "PageDown", "Space", "f", "C-f", "d", "D", "End", "G"} {
		s.press(key)
		s.wantAt(last)
	}
	s.press("Up", "Up", "Up", "PageDown")
	s.wantAt(last)
}

// Every other key leaves the reader as it is. Ctrl with a letter is not the
// letter. F2 opens the library, and does nothing if the library is switched
// off.
func TestReaderOtherKeysDoNothing(t *testing.T) {
	for name, conf := range map[string]string{"with the library": "", "without the library": "useDb = 0\n"} {
		t.Run(name, func(t *testing.T) {
			s := openBook(t, bookOptions{conf: conf})
			s.press("Down", "Down", "Down", "Down", "Down")
			before := s.display

			keys := []string{"F2"}
			if conf == "" {
				keys = nil
			}
			for _, key := range append(keys,
				"Left", "Right", "Enter", "Tab", "BTab", "Escape", "BSpace", "DC", "IC",
				"F3", "F4", "F5", "F10", "F12",
				"l", "p", "x", "z",
				"0", "1", "9", ".", ",", "+", "<", ">",
				"C-a", "C-e", "C-j", "C-k", "C-n", "C-r", "C-w", "C-s", "C-p", "C-c", "C-h",
			) {
				s.press(key)
				if !reflect.DeepEqual(s.display, before) {
					t.Errorf("%s changed the reader: %+v, was %+v", key, s.display, before)
					s.display = before
				}
			}
			s.wantAt(5)

			s.press("F2")
			if open := s.display.libraryOpen; open != (conf == "") {
				t.Errorf("after F2 the library is open: %v", open)
			}
		})
	}
}

// Keys as terminals with the newer keyboard protocols report them: with the
// state of the lock keys, as a key of the number pad, with the key of the US
// keyboard next to the letter of another layout.
func TestReaderKeysOfNewerKeyboardProtocols(t *testing.T) {
	s := openBook(t, bookOptions{})

	for _, tt := range []struct {
		name, input string
		want        int
	}{
		{"Down with Num Lock on", "\x1b[1;129B", 1},
		{"Down with Caps Lock on", "\x1b[1;65B", 2},
		{"Page Down with Num Lock on", "\x1b[6;129~", 23},
		{"j with Caps Lock on", "\x1b[106;65u", 24},
		{"Escape", "\x1b[27u", 24},
		{"Down of the number pad", "\x1b[57420u", 25},
		{"Page Up of the number pad", "\x1b[57421u", 4},
		{"Home of the number pad", "\x1b[57423u", 0},
		// End shows the last page (#112), which Page Down does not pass (#227)
		{"End of the number pad", "\x1b[57424u", longBookEnd},
		{"Up of the number pad", "\x1b[57419u", longBookEnd - 1},
		{"Page Down of the number pad", "\x1b[57422u", longBookEnd},
		{"Home", "\x1b[H", 0},
		// a capital letter, as the letter with Shift and as itself with Shift
		{"J, the key j with Shift", "\x1b[106;2u", 1},
		{"J, the character with Shift", "\x1b[27;2;74~", 2},
		{"D, the character with Shift", "\x1b[27;2;68~", 13},
		{"U, the key u with Shift", "\x1b[117;2u", 2},
		{"K, the character with Shift", "\x1b[27;2;75~", 1},
	} {
		if quits(s.send(typed(t, tt.input)...)) {
			t.Fatalf("%s ended the program", tt.name)
		}
		if s.display.book.top != tt.want {
			t.Errorf("after %s the reader is at line %d, want %d", tt.name, s.display.book.top, tt.want)
		}
	}

	// Held with a key that is no lock, a key is another key, and none of the
	// reader's. From the middle of the book, where every key could move.
	for range 49 {
		s.press("Down")
	}
	for name, input := range map[string]string{
		"Shift+Down":      "\x1b[1;2B",
		"Ctrl+Up":         "\x1b[1;5A",
		"Ctrl+Home":       "\x1b[1;5H",
		"Ctrl+End":        "\x1b[1;5F",
		"Shift+Page Down": "\x1b[6;2~",
		"Ctrl+j":          "\x1b[106;5u",
		"Ctrl+Shift+j":    "\x1b[106;6u",
		"Ctrl+e":          "\x1b[27;5;101~",
		"Shift+Space":     "\x1b[32;2u",
		"Super+k":         "\x1b[107;9u",
	} {
		if quits(s.send(typed(t, input)...)) {
			t.Fatalf("%s ended the program", name)
		}
		if s.display.book.top != 50 {
			t.Errorf("%s moved the text to line %d", name, s.display.book.top)
			s.press("Home")
			for range 50 {
				s.press("Down")
			}
		}
	}

	// Ctrl+Q as the newer protocols report it, twice each: as the key q with
	// Ctrl; with the letter of a Russian layout and, next to it, the key of
	// the US keyboard; as the character with Ctrl.
	for name, input := range map[string]string{
		"the key q with Ctrl":              "\x1b[113;5u",
		"the key q with Ctrl and Num Lock": "\x1b[113;133u",
		"a Russian layout":                 "\x1b[1081::113;5u",
		"the character q with Ctrl":        "\x1b[27;5;113~",
	} {
		s := openBook(t, bookOptions{})
		if quits(s.send(typed(t, input)...)) {
			t.Fatalf("one Ctrl+Q (%s) ended the program", name)
		}
		if !quits(s.send(typed(t, input)...)) {
			t.Errorf("Ctrl+Q twice (%s) does not end the program", name)
		}
	}
	// the same letter of the Russian layout without the key of the US
	// keyboard, and Ctrl+Shift+Q, are other keys
	for name, input := range map[string]string{
		"the letter of a Russian layout alone": "\x1b[1081;5u",
		"Ctrl+Shift+Q":                         "\x1b[113;6u",
		"Ctrl+Alt+Q":                           "\x1b[113;7u",
	} {
		s := openBook(t, bookOptions{})
		s.send(typed(t, input)...)
		if quits(s.send(typed(t, input)...)) {
			t.Errorf("%s twice ends the program", name)
		}
	}
}

// Ctrl+Q twice ends the program, and in the reader q does at once (#112).
func TestReaderQuitsWithCtrlQTwice(t *testing.T) {
	s := openBook(t, bookOptions{})

	if quits(s.send(typed(t, "\x11")...)) {
		t.Fatal("one Ctrl+Q ends the program")
	}
	if !quits(s.send(typed(t, "\x11")...)) {
		t.Fatal("the second Ctrl+Q does not end the program")
	}

	// q and Q end it at once, also after a Ctrl+Q, as they do in less and
	// more.
	for _, keys := range []string{"q", "Q", "\x11q"} {
		s = openBook(t, bookOptions{})
		if !quits(s.send(typed(t, keys)...)) {
			t.Errorf("%q does not end the program", keys)
		}
	}

	// The other keys that end other programs do not end this one. Ctrl+D
	// moves half a page down (#152), and Ctrl+U back up to the top.
	s = openBook(t, bookOptions{})
	s.press("Escape", "C-c", "C-d", "C-u", "Escape", "Escape", "C-z", "C-w", "C-c", "C-x")
	s.wantAt(0)
}

// Any key between two Ctrl+Q takes the first one back, and does what it
// always does, once. Escape is such a key and does nothing else.
func TestReaderKeyBetweenTwoCtrlQ(t *testing.T) {
	for _, tt := range []struct {
		key  string
		line int // where the reader is after the key
	}{
		{"Down", 1}, {"j", 1}, {"PageDown", 21}, {"Space", 21}, {"End", longBookEnd},
		{"Up", 0}, {"x", 0}, {"Escape", 0}, {"Enter", 0}, {"F3", 0}, {"Left", 0},
		{"C-w", 0}, {"C-s", 0}, {"C-p", 0}, {"C-c", 0},
	} {
		s := openBook(t, bookOptions{})
		s.press("C-q", tt.key)
		s.wantAt(tt.line)
		s.press("C-q")
		// not taken back by the last one: now it is two in a row
		if !quits(s.send(typed(t, "\x11")...)) {
			t.Errorf("after Ctrl+Q, %s, Ctrl+Q another Ctrl+Q does not end the program", tt.key)
		}
	}
}

// A terminal sends Alt with a key as Escape and the key, so Escape that is
// followed at once by a key arrives as that key with Alt. It is Escape and
// then the key here: Ctrl+Q, Escape, Ctrl+Q is not Ctrl+Q twice, however
// fast it is typed, and Escape, j moves the text.
func TestReaderEscapeAndAKeyInOnePiece(t *testing.T) {
	s := openBook(t, bookOptions{})

	msgs := typed(t, "\x1b\x11")
	if key, ok := msgs[0].(tea.KeyPressMsg); len(msgs) != 1 || !ok || !key.Mod.Contains(tea.ModAlt) {
		t.Fatalf("Escape and Ctrl+Q in one piece are read as %v, want one key with Alt: the test is of nothing else", msgs)
	}

	s.press("C-q")
	if quits(s.send(msgs...)) {
		t.Fatal("Ctrl+Q, then Escape and Ctrl+Q in one piece, ends the program")
	}
	// the Ctrl+Q of that piece is the first of two
	if !quits(s.send(typed(t, "\x11")...)) {
		t.Error("the Ctrl+Q after Escape is not counted: one more does not end the program")
	}

	s = openBook(t, bookOptions{})
	s.send(typed(t, "\x1bj")...)
	s.wantAt(1)
	s.send(typed(t, "\x1b\x1b[6~")...)
	s.wantAt(22)
}

// The mouse wheel moves the text by app.WheelLines lines wherever the mouse
// is, stops at the first line and at the last position of the book (#227),
// and does not take a Ctrl+Q back.
func TestReaderMouseWheel(t *testing.T) {
	s := openBook(t, bookOptions{})
	const up, down = 64, 65
	const step = app.WheelLines
	last := longBookEnd

	s.click(up, 40, 5)
	s.wantAt(0)
	s.click(down, 40, 20)
	s.wantAt(step)
	// in the upper half, where a click turns the page back
	s.click(down, 40, 5)
	s.wantAt(2 * step)
	// on the frame
	s.click(down, 1, 1)
	s.wantAt(3 * step)
	s.click(down, 80, 24)
	s.wantAt(4 * step)
	s.click(up, 40, 20)
	s.wantAt(3 * step)

	s.press("Home", "Down")
	s.click(up, 40, 5)
	s.wantAt(0)

	s.press("End", "PageDown", "Up", "Up")
	s.click(down, 40, 20)
	s.wantAt(last)
	s.click(down, 40, 20)
	s.wantAt(last)

	s.press("C-q")
	s.click(up, 40, 20)
	s.wantAt(last - step)
	if !quits(s.send(typed(t, "\x11")...)) {
		t.Error("the wheel between two Ctrl+Q takes the first one back")
	}
}

// The left button turns the page in the bands at the top and the bottom of
// the terminal (issue #225): with the default readerClickArea of 10 each
// band of 24 rows is 2 rows, the title line and the bottom line of the
// frame included, across the whole row. A click between the bands, the
// other buttons, moving the mouse with a button held and letting the button
// go do nothing.
func TestReaderMouseClick(t *testing.T) {
	s := openBook(t, bookOptions{})
	const left, middle, right = 0, 1, 2
	const page = 21
	// terminal rows from 1: the top band 1-2, the bottom band 23-24
	const topRow, lastTopRow, firstBottomRow, bottomRow = 1, 2, 23, 24

	s.click(left, 40, bottomRow)
	s.wantAt(page)
	s.click(left, 1, firstBottomRow)
	s.wantAt(2 * page)
	s.click(left, 80, firstBottomRow)
	s.wantAt(3 * page)
	s.click(left, 40, topRow)
	s.wantAt(2 * page)
	s.click(left, 80, lastTopRow)
	s.wantAt(page)
	s.click(left, 1, lastTopRow)
	s.wantAt(0)
	s.click(left, 40, topRow)
	s.wantAt(0)

	s.press("PageDown")
	for _, at := range [][2]int{
		// just outside each band, the middle, the borders between the bands
		{40, lastTopRow + 1}, {40, firstBottomRow - 1}, {40, 12}, {1, 10}, {80, 10}, {1, 20}, {80, 20},
	} {
		s.click(left, at[0], at[1])
		s.wantAt(page)
	}
	for _, button := range []int{middle, right} {
		s.click(button, 40, topRow)
		s.click(button, 40, bottomRow)
		s.wantAt(page)
	}

	// A drag is one click, where the button went down.
	drag := func(path ...[2]int) {
		input := mouseDown(left, path[0][0], path[0][1])
		for _, at := range path[1:] {
			input += mouseDown(left+32, at[0], at[1])
		}
		end := path[len(path)-1]
		input += mouseUp(left, end[0], end[1])
		s.send(typed(t, input)...)
	}
	drag([2]int{40, 23}, [2]int{41, 23}, [2]int{42, 24}, [2]int{43, 24})
	s.wantAt(2 * page)
	// from the bottom band into the top band: still one page on
	drag([2]int{40, 23}, [2]int{40, 12}, [2]int{40, 2})
	s.wantAt(3 * page)
	// from the top band into the bottom band: one page back
	drag([2]int{40, 2}, [2]int{40, 12}, [2]int{40, 23})
	s.wantAt(2 * page)
	// from the middle into a band: nothing
	drag([2]int{40, 12}, [2]int{45, 4}, [2]int{45, 1})
	s.wantAt(2 * page)

	// A click does not take a Ctrl+Q back.
	s.press("C-q")
	s.click(left, 40, bottomRow)
	s.wantAt(3 * page)
	if !quits(s.send(typed(t, "\x11")...)) {
		t.Error("a click between two Ctrl+Q takes the first one back")
	}
}

// readerClickArea = 50 is the halves of 0.10.0, counted over the terminal:
// every row turns the page. With an odd number of rows the bands of 23 rows
// are round(11.5) = 12 rows each and meet in the middle row, which belongs
// to the top band.
func TestReaderMouseClickWithAnOddNumberOfRows(t *testing.T) {
	// 21 rows of text: a page is 20 lines
	s := openBook(t, bookOptions{cols: 80, rows: 23, conf: "readerClickArea = 50\n"})
	s.press("PageDown", "PageDown")
	s.wantAt(40)

	s.click(0, 40, 12)
	s.wantAt(20)
	s.click(0, 40, 13)
	s.wantAt(40)
	s.click(0, 40, 1)
	s.wantAt(20)
	s.click(0, 40, 23)
	s.wantAt(40)
}

// Text that is pasted into the terminal is not typed: its letters are no
// keys of the reader.
func TestReaderIgnoresPastedText(t *testing.T) {
	s := openBook(t, bookOptions{})
	s.send(tea.PasteStartMsg{}, tea.PasteMsg{Content: "jjjj d\x11\x11"}, tea.PasteEndMsg{})
	s.wantAt(0)
}

// A change of the size of the terminal formats the book again for the new
// width (#13), and the text at the top stays the text that was there: the
// line that holds the place the reader was at (#118). The title counts the
// lines at the new width. However often the width changes, the place does
// not move: back at the first size the text is what it was. The reader keeps
// to one page here; two pages are TestTwoPagesResize's. The book is long
// enough not to fit even 300x80, where it would be held back to its first
// line (its last position, #227) and the place would move with it.
func TestReaderResize(t *testing.T) {
	paragraph := "The quick brown fox jumps over the lazy dog, and then keeps running through the forest until the paragraph is long enough to need wrapping at any sensible terminal width."
	var paragraphs []string
	for i := range 100 {
		paragraphs = append(paragraphs, fmt.Sprintf("%d. %s", i+1, paragraph))
	}
	s := openBook(t, bookOptions{paragraphs: paragraphs, conf: "readerPages = one\n"})
	s.press("Down", "Down", "Down", "Down")
	s.checkFrame(80, 24)
	before := s.text()

	_, parsed, err := fb2text.ParseBook(s.path, true)
	if err != nil {
		t.Fatal(err)
	}
	formatted := func(cols int) []fb2text.Row {
		rows, err := fb2text.FormatRows(parsed, textWidth(cols), s.conf.Justify)
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	place := formatted(80)[4]

	for _, size := range []struct{ cols, rows int }{{120, 24}, {50, 24}, {80, 17}, {80, 40}, {60, 18}, {27, 17}, {300, 80}, {20, 10}} {
		s.resize(size.cols, size.rows)
		if app.TerminalTooSmall(size.cols, size.rows) {
			continue
		}
		s.checkFrame(size.cols, size.rows)
		rows := formatted(size.cols)
		top := fb2text.RowOf(rows, place.Line, place.Offset)
		if rows[top].Line != place.Line {
			t.Fatalf("at %dx%d the place %+v is in no line: %+v", size.cols, size.rows, place, rows[top])
		}
		if s.display.book.top != top || s.display.book.lines != len(rows) {
			t.Errorf("at %dx%d the reader is at line %d of %d, want %d of %d",
				size.cols, size.rows, s.display.book.top, s.display.book.lines, top, len(rows))
		}
		if got, want := s.title(), shortTitle(testsupport.ReaderTitle(top, len(rows), size.rows-2, s.info.FirstName, s.info.LastName, s.info.Title), size.cols-2); got != want {
			t.Errorf("at %dx%d the title is %q, want %q", size.cols, size.rows, got, want)
		}

		text := s.text()
		if len(text) != size.rows-2 {
			t.Fatalf("at %dx%d the text has %d rows, want %d", size.cols, size.rows, len(text), size.rows-2)
		}
		for i := 0; i < len(text) && top+i < len(rows); i++ {
			if want := strings.TrimRight(rows[top+i].Text, " "); text[i] != want {
				t.Errorf("at %dx%d row %d = %q, want the line of the book at this width, %q", size.cols, size.rows, i, text[i], want)
			}
		}
	}

	s.resize(80, 24)
	if got := s.text(); strings.Join(got, "\n") != strings.Join(before, "\n") {
		t.Errorf("back at 80x24 the text is\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(before, "\n"))
	}

	// A page is what the reader shows now.
	s.resize(80, 12)
	s.resize(80, 17)
	s.press("Home", "PageDown")
	if s.display.book.top != 14 {
		t.Errorf("a page down in 17 rows goes to line %d, want 14", s.display.book.top)
	}
}

// A reader that was started in a terminal below the smallest size has its
// text formatted for the smallest width; once the terminal is large enough
// the text is formatted for the width it has then (#13).
func TestReaderStartedTooSmallIsFormattedWhenEnlarged(t *testing.T) {
	paragraph := "The quick brown fox jumps over the lazy dog, and then keeps running through the forest until the paragraph is long enough to need wrapping at any sensible terminal width."
	s := openBook(t, bookOptions{cols: 20, rows: 10, paragraphs: []string{paragraph, paragraph}})
	if len(s.lines) == 0 || s.display.book.lines != len(s.lines) {
		t.Fatalf("started with %d lines, the reader has %d", len(s.lines), s.display.book.lines)
	}

	s.resize(80, 24)
	s.checkFrame(80, 24)
	_, parsed, err := fb2text.ParseBook(s.path, true)
	if err != nil {
		t.Fatal(err)
	}
	want, err := fb2text.FormatBook(parsed, textWidth(80), s.conf.Justify)
	if err != nil {
		t.Fatal(err)
	}
	if s.display.book.lines != len(want) {
		t.Errorf("enlarged to 80x24, the book has %d lines, want the %d of width %d", s.display.book.lines, len(want), textWidth(80))
	}
	for i, row := range s.text()[:len(want)] {
		if row != strings.TrimRight(want[i], " ") {
			t.Errorf("row %d = %q, want %q", i, row, want[i])
		}
	}
}

// In a terminal that is too small the notice is shown and nothing else, and
// nothing can be done to the book, which cannot be seen. Ctrl+Q twice ends
// the program all the same. When the terminal is large enough the reader is
// back where it was.
func TestReaderTooSmall(t *testing.T) {
	s := openBook(t, bookOptions{})
	s.press("Down", "Down", "Down")

	for _, size := range []struct{ cols, rows int }{
		{26, 17}, {27, 16}, {80, 12}, {26, 16}, {21, 24}, {20, 10}, {10, 5}, {2, 2}, {1, 1}, {0, 0},
	} {
		s.resize(size.cols, size.rows)

		screen := s.screen()
		joined := strings.Join(screen, "\n")
		if strings.ContainsAny(joined, frameTopLeft+frameVertical+frameBottomLeft+frameHorizontal) {
			t.Errorf("at %dx%d a part of the frame is on the screen:\n%s", size.cols, size.rows, joined)
		}
		if len(screen) > max(size.rows, 1) {
			t.Errorf("at %dx%d the screen has %d lines", size.cols, size.rows, len(screen))
		}
		for _, line := range screen {
			if len(line) > size.cols {
				t.Errorf("at %dx%d a line is %d cells wide: %q", size.cols, size.rows, len(line), line)
			}
		}
		// broken into lines to fit, in the middle of a word if need be
		got := strings.Join(strings.Fields(joined), "")
		want := strings.ReplaceAll(app.TooSmallMessage(size.cols, size.rows), " ", "")
		if !strings.HasPrefix(want, got) || (got == "" && size.cols > 0 && size.rows > 0) {
			t.Errorf("at %dx%d the screen shows %q, want the beginning of %q", size.cols, size.rows, got, want)
		}
		if size.cols >= 20 && size.rows >= 5 && got != want {
			t.Errorf("at %dx%d the notice is not complete: %q, want %q", size.cols, size.rows, got, want)
		}

		before := s.display
		s.press("PageDown", "Down", "F2", "End", "Escape", "Enter", "Tab", "Space", "j", "d", "C-w", "C-c", "C-s", "Left", "C-p", "Left")
		s.click(0, 1, 1)
		s.click(65, 1, 1)
		if !reflect.DeepEqual(s.display, before) {
			t.Errorf("at %dx%d keys and the mouse changed the reader: %+v, was %+v", size.cols, size.rows, s.display, before)
		}

		if size.cols == 21 {
			// large enough in between as well
			s.resize(app.MinTerminalWidth, app.MinTerminalHeight)
			s.checkFrame(app.MinTerminalWidth, app.MinTerminalHeight)
			s.wantAt(s.reflowed(80, app.MinTerminalWidth, 3))
		}
	}

	s.press("C-q")
	if !quits(s.send(typed(t, "\x11")...)) {
		t.Error("Ctrl+Q twice does not end the program while the terminal is too small")
	}

	s.resize(80, 24)
	s.checkFrame(80, 24)
	s.wantAt(s.reflowed(80, 80, 3))
}

// The notice is in the middle of the terminal, on as many lines as it needs.
func TestReaderTooSmallNoticeIsCentred(t *testing.T) {
	s := openBook(t, bookOptions{})

	s.resize(80, 14)
	want := make([]string, 0, 7)
	for range 6 {
		want = append(want, "")
	}
	want = append(want, strings.Repeat(" ", 6)+"Terminal too small: 80x14. Needs 27x17 or more. Ctrl+Q twice quits.")
	if got := s.screen(); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("at 80x14 the screen is\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	s.resize(26, 16)
	want = []string{"", "", "", "", "", "",
		// a line that is as wide as the terminal begins at its edge
		"Terminal too small: 26x16.",
		"   Needs 27x17 or more.",
		"   Ctrl+Q twice quits.",
	}
	if got := s.screen(); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("at 26x16 the screen is\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A book that is opened in a terminal too narrow for the reader is formatted
// for the narrowest reader there is, and is there when the terminal is made
// larger.
func TestReaderStartsInATerminalThatIsTooSmall(t *testing.T) {
	for _, size := range []struct{ cols, rows int }{{21, 24}, {80, 14}, {2, 2}, {1, 1}} {
		s := openBook(t, bookOptions{cols: size.cols, rows: size.rows})
		if !s.display.tooSmall() {
			t.Fatalf("%dx%d is not too small", size.cols, size.rows)
		}
		if width := textWidth(size.cols); width < app.MinTerminalWidth-2 {
			t.Errorf("the text of a terminal of %d columns is %d characters wide, want %d or more", size.cols, width, app.MinTerminalWidth-2)
		}

		s.resize(80, 24)
		s.checkFrame(80, 24)
		s.wantAt(s.reflowed(size.cols, 80, 0))
		s.press("Down")
		s.wantAt(1)
	}
}

// What the terminal is used for: all of it, on the alternate screen, with
// the mouse reported and no cursor, whatever is shown.
func TestReaderViewAsksForTheTerminal(t *testing.T) {
	s := openBook(t, bookOptions{})
	for _, size := range []struct{ cols, rows int }{{80, 24}, {20, 10}} {
		s.resize(size.cols, size.rows)
		view := s.display.View()
		if !view.AltScreen {
			t.Errorf("at %dx%d the view is not on the alternate screen", size.cols, size.rows)
		}
		if view.MouseMode != tea.MouseModeCellMotion {
			t.Errorf("at %dx%d the mouse mode is %v, want clicks and the wheel", size.cols, size.rows, view.MouseMode)
		}
		if view.Cursor != nil {
			t.Errorf("at %dx%d the view has a cursor", size.cols, size.rows)
		}
	}
	if cmd := s.display.Init(); cmd != nil {
		t.Errorf("Init returns a command")
	}
}

// reflowed makes the lines the test expects those of the book in a
// terminal of toCols columns, as the reader formats it again when the
// terminal changes its width (#13), and returns the line of them that holds
// the place line was at in a terminal of fromCols columns.
func (s *shown) reflowed(fromCols, toCols, line int) int {
	s.t.Helper()
	_, parsed, err := fb2text.ParseBook(s.path, true)
	if err != nil {
		s.t.Fatal(err)
	}
	from, err := fb2text.FormatRows(parsed, textWidth(fromCols), s.conf.Justify)
	if err != nil {
		s.t.Fatal(err)
	}
	to, err := fb2text.FormatRows(parsed, textWidth(toCols), s.conf.Justify)
	if err != nil {
		s.t.Fatal(err)
	}
	s.lines = make([]string, len(to))
	for i, r := range to {
		s.lines[i] = r.Text
	}
	return fb2text.RowOf(to, from[line].Line, from[line].Offset)
}

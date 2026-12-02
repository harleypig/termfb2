package tui

import (
	"image/color"
	"strings"
	"testing"
	"unicode"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// The whole screen of a short book in the smallest terminal there is but
// two: the title after the corner, the lines of the book, and after five
// empty rows the mark of its end in the middle of its row.
func TestScreenOfAShortBook(t *testing.T) {
	s := openBook(t, bookOptions{cols: 30, rows: 17, first: "Ann", last: "Bee", title: "C", paragraphs: []string{"One.", "Two."}})

	want := []string{
		"╔[100%] [1/2] A.Bee - C══════╗",
		"║  One.                      ║",
		"║  Two.                      ║",
		"║                            ║",
		"║                            ║",
		"║                            ║",
		"║                            ║",
		"║                            ║",
		"║      --- THE END ---       ║",
		"║                            ║",
		"║                            ║",
		"║                            ║",
		"║                            ║",
		"║                            ║",
		"║                            ║",
		"║                            ║",
		"╚F1 help  q quit═════════════╝",
	}
	if got := s.screen(); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the screen is\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// without settings there is not one escape sequence in it
	if content := s.display.View().Content; strings.Contains(content, "\x1b") {
		t.Errorf("the screen selects colours although none is configured: %q", content)
	}

	// From the last line: the line, five empty rows, the mark. End shows the
	// last page, which is the first one in a book this short (#112); Page
	// Down goes on to the last line.
	s.press("PageDown")
	want = []string{
		"╔[100%] [2/2] A.Bee - C══════╗",
		"║  Two.                      ║",
		"║                            ║",
		"║                            ║",
		"║                            ║",
		"║                            ║",
		"║                            ║",
		"║      --- THE END ---       ║",
	}
	if got := s.screen()[:len(want)]; strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("at the last line the screen begins\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// The mark of the end is in the middle of its row; with an odd number of
// cells left over, the one more is at its right.
func TestEndMarkerIsCentred(t *testing.T) {
	for _, cols := range []int{27, 30, 31, 80, 81} {
		s := openBook(t, bookOptions{cols: cols, rows: 24, paragraphs: []string{"One."}})
		s.press("PageDown")

		row := strings.TrimSuffix(strings.TrimPrefix(s.screen()[1+1+endMarkerGap], frameVertical), frameVertical)
		left := len(row) - len(strings.TrimLeft(row, " "))
		right := len(row) - len(strings.TrimRight(row, " "))
		if strings.TrimSpace(row) != endMarker || (left != right && left+1 != right) {
			t.Errorf("at %d columns the row of the end marker is %q: %d spaces before it and %d after it", cols, row, left, right)
		}
	}
}

func TestTitleLine(t *testing.T) {
	for _, tt := range []struct {
		name, title string
		width       int
		cells       ansi.Method
		want        string
	}{
		{"fits", "[1%] A - B", 20, ansi.WcWidth, "╔[1%] A - B════════╗"},
		{"fits exactly", "0123456789", 12, ansi.WcWidth, "╔0123456789╗"},
		{"one too long", "0123456789A", 12, ansi.WcWidth, "╔0123456...╗"},
		{"much too long", strings.Repeat("0123456789", 20), 12, ansi.WcWidth, "╔0123456...╗"},
		{"empty", "", 6, ansi.WcWidth, "╔════╗"},
		{"Russian, by characters and not by bytes", "Война и мир", 13, ansi.WcWidth, "╔Война и мир╗"},
		{"Russian, cut", "Война и мир, том первый", 13, ansi.WcWidth, "╔Война и ...╗"},
		// two cells for each character
		{"Chinese", "宽字符", 12, ansi.WcWidth, "╔宽字符════╗"},
		{"Chinese, fits exactly", "宽字符宽字", 12, ansi.WcWidth, "╔宽字符宽字╗"},
		{"Chinese, cut", "宽字符宽字符", 12, ansi.WcWidth, "╔宽字符...═╗"},
		{"Chinese, cut between two characters", "宽字符宽字符", 13, ansi.WcWidth, "╔宽字符宽...╗"},
		// what a terminal takes for a command is not shown
		{"control characters", "A\x1b[31mB\tC\u009bD\x00", 20, ansi.WcWidth, "╔A [31mB C D ══════╗"},
		{"a tag of the old UI library", "<c:red>A<b:blue>", 20, ansi.WcWidth, "╔<c:red>A<b:blue>══╗"},
		// room for the dots only, and for less than them
		{"three cells", "0123456789", 5, ansi.WcWidth, "╔...╗"},
		{"two cells", "0123456789", 4, ansi.WcWidth, "╔══╗"},
		{"no cells", "0123456789", 2, ansi.WcWidth, "╔╗"},
	} {
		// the top line of a window that is as wide as that, and three rows
		// high
		screen := newCanvas(tt.width, 3, tt.cells, nil)
		screen.window(0, 0, tt.width, 3, tt.title, frameOnTop, false)
		got, _, _ := strings.Cut(screen.String(), "\n")
		if got != tt.want {
			t.Errorf("%s: the title line of %q in %d cells is %q, want %q", tt.name, tt.title, tt.width, got, tt.want)
		}
		if width := tt.cells.StringWidth(got); width != tt.width {
			t.Errorf("%s: the line is %d cells wide, want %d: %q", tt.name, width, tt.width, got)
		}
	}
}

func TestPlain(t *testing.T) {
	for text, want := range map[string]string{
		"":                               "",
		"The quick brown fox.":           "The quick brown fox.",
		"Война и мир":                    "Война и мир",
		"中文 e\u0301 \U0001F600":          "中文 e\u0301 \U0001F600",
		"<c:red>red <b:blue><t:>":        "<c:red>red <b:blue><t:>",
		"\x1b[31mred\x1b[0m":             " [31mred [0m",
		"\x1b]0;title\x07":               " ]0;title ",
		"a\tb\nc\rd\x00e\x7ff\x08":       "a b c d e f ",
		"\u009b31m \u0085 \u0090 \u009c": " 31m      ",
		"ok\xff":                         "ok\ufffd",
	} {
		got := plain(text)
		if got != want {
			t.Errorf("plain(%q) = %q, want %q", text, got, want)
		}
		for _, r := range got {
			if unicode.IsControl(r) {
				t.Errorf("plain(%q) = %q has the control character %U", text, got, r)
			}
		}
	}
}

func TestCut(t *testing.T) {
	for _, tt := range []struct {
		text  string
		width int
		cells ansi.Method
		head  string
		used  int
	}{
		{"", 5, ansi.WcWidth, "", 0},
		{"abc", 5, ansi.WcWidth, "abc", 3},
		{"abcde", 5, ansi.WcWidth, "abcde", 5},
		{"abcdef", 5, ansi.WcWidth, "abcde", 5},
		{"abc", 0, ansi.WcWidth, "", 0},
		{"abc", -3, ansi.WcWidth, "", 0},
		{"абвгде", 5, ansi.WcWidth, "абвгд", 5},
		// a character of two cells does not fit into the one cell that is left
		{"中文中文", 5, ansi.WcWidth, "中文", 4},
		{"a中文中文", 5, ansi.WcWidth, "a中文", 5},
		// a mark that is drawn over its letter takes no cell
		{"Cafe\u0301 au lait", 5, ansi.WcWidth, "Cafe\u0301 ", 5},
		{"Cafe\u0301", 4, ansi.WcWidth, "Cafe\u0301", 4},
		// a family of four: one character of two cells for a terminal that
		// counts characters as they are drawn, four of two cells each for one
		// that counts them one by one
		{"\U0001F468\u200d\U0001F469\u200d\U0001F467\u200d\U0001F466!", 4, ansi.GraphemeWidth, "\U0001F468\u200d\U0001F469\u200d\U0001F467\u200d\U0001F466!", 3},
		{"\U0001F468\u200d\U0001F469\u200d\U0001F467\u200d\U0001F466!", 4, ansi.WcWidth, "", 0},
	} {
		head, used := cut(tt.text, tt.width, tt.cells)
		if head != tt.head || used != tt.used {
			t.Errorf("cut(%q, %d) = %q in %d cells, want %q in %d", tt.text, tt.width, head, used, tt.head, tt.used)
		}
		if tt.width >= 0 {
			// drawn into a row that is as wide as that, the text is what
			// was cut, and the row is still that wide
			screen := newCanvas(tt.width, 1, tt.cells, nil)
			if drawn := screen.text(0, 0, tt.width, tt.text, lookTerminal); drawn != tt.used {
				t.Errorf("%q drawn into %d cells takes %d, want %d", tt.text, tt.width, drawn, tt.used)
			}
			if row := screen.String(); tt.cells.StringWidth(row) != tt.width || strings.TrimRight(row, " ") != strings.TrimRight(tt.head, " ") {
				t.Errorf("%q drawn into %d cells is %q, want %q and spaces up to that width", tt.text, tt.width, row, tt.head)
			}
		}
	}
}

// laidOut returns the screen of the reader as Bubble Tea lays it out for the
// terminal, cell by cell: the text of the view is drawn into a buffer of the
// size of the terminal exactly as its renderer does it.
func (s *shown) laidOut() uv.ScreenBuffer {
	s.t.Helper()
	buf := uv.NewScreenBuffer(s.display.width, s.display.height)
	buf.Method = s.display.cells
	uv.NewStyledString(s.display.View().Content).Draw(buf, buf.Bounds())
	return buf
}

// checkLaidOutFrame fails the test unless the frame is whole in what Bubble
// Tea makes of the screen: every row begins and ends with the border in the
// first and the last cell of the terminal.
func (s *shown) checkLaidOutFrame() {
	s.t.Helper()
	buf := s.laidOut()
	cols, rows := s.display.width, s.display.height
	at := func(x, y int) string {
		if cell := buf.CellAt(x, y); cell != nil {
			return cell.Content
		}
		return ""
	}

	lines := s.frame()
	corners := [][3]any{{0, 0, lines.topLeft}, {cols - 1, 0, lines.topRight}, {0, rows - 1, lines.bottomLeft}, {cols - 1, rows - 1, lines.bottomRight}}
	for _, corner := range corners {
		if got := at(corner[0].(int), corner[1].(int)); got != corner[2] {
			s.t.Errorf("the cell %d,%d is %q, want the corner %q", corner[0], corner[1], got, corner[2])
		}
	}
	for y := 1; y < rows-1; y++ {
		if left, right := at(0, y), at(cols-1, y); left != lines.vertical || right != lines.vertical {
			s.t.Errorf("row %d begins with %q and ends with %q, want the border at both ends: %q", y, left, right, s.screen()[y])
		}
	}
	// the bottom line has the keys of the help and of leaving the view
	// (#112) right after the corner, and the border after them
	bottom := []rune(s.bottomLine(cols))
	for x := 1; x < cols-1; x++ {
		if got := at(x, rows-1); got != string(bottom[x]) {
			s.t.Errorf("the cell %d of the bottom line is %q, want %q", x, got, string(bottom[x]))
		}
	}
}

// wideParagraphs are lines of text whose characters are not one cell wide
// each, short enough to fit into the reader.
var wideParagraphs = []string{
	"中文 abc 汉字.",
	"日本語 かな カナ.",
	"中文，中文。 Ａ end.",
	"Cafe\u0301 nai\u0308ve o\u0302 end.",
	"Smile \U0001F600 rocket \U0001F680 end.",
	// a family, a flag, a heart that is an emoji only by the mark after it
	"Family \U0001F468\u200d\U0001F469\u200d\U0001F467\u200d\U0001F466 flag \U0001F1E9\U0001F1EA heart \u2764\ufe0f end.",
}

// Characters that are two cells wide, marks that take none and emoji keep
// the frame whole, whichever way the terminal counts their cells, and a line
// of them that is wider than the reader is cut at the frame (issue #72: with
// the old libraries such a line pushed the border off the screen).
func TestWideCharactersKeepTheFrame(t *testing.T) {
	long := strings.Repeat("这是一个很长的中文段落，", 12)
	paragraphs := append(append([]string{"First plain line."}, wideParagraphs...), long, "Last plain line.")

	for _, size := range []struct{ cols, rows int }{{80, 24}, {40, 30}, {27, 40}} {
		s := openBook(t, bookOptions{cols: size.cols, rows: size.rows, first: "伟", last: "张", title: "宽字符 \U0001F600", paragraphs: paragraphs})

		for name, report := range map[string]string{
			"cells counted character by character": "",
			// the answer of a terminal that counts them as they are drawn
			"cells counted as they are drawn": "\x1b[?2027;2$y",
		} {
			if report != "" {
				s.send(typed(t, report)...)
				if s.display.cells != ansi.GraphemeWidth {
					t.Fatalf("%s: the reader still counts cells character by character", name)
				}
			}
			for line := 0; line < len(s.lines); line++ {
				s.checkFrame(size.cols, size.rows)
				s.checkLaidOutFrame()
				s.press("Down")
			}
			s.press("Home")

			// the short lines are whole
			if size.cols == 80 {
				text := strings.Join(s.text(), "\n")
				for _, paragraph := range wideParagraphs {
					if !strings.Contains(text, "  "+paragraph) {
						t.Errorf("%s: the line %q is not whole on the screen:\n%s", name, paragraph, text)
					}
				}
			}
		}
	}
}

// How the terminal counts cells is what it answers when Bubble Tea asks it;
// an answer that says it does not know the question changes nothing.
func TestReaderCountsCellsAsTheTerminalDoes(t *testing.T) {
	for report, want := range map[string]ansi.Method{
		"\x1b[?2027;0$y": ansi.WcWidth,       // not recognised
		"\x1b[?2027;4$y": ansi.WcWidth,       // permanently reset
		"\x1b[?2027;1$y": ansi.GraphemeWidth, // set
		"\x1b[?2027;2$y": ansi.GraphemeWidth, // reset: it can be set
		"\x1b[?2027;3$y": ansi.GraphemeWidth, // permanently set
		"\x1b[?2026;2$y": ansi.WcWidth,       // the answer to another question
	} {
		s := openBook(t, bookOptions{paragraphs: []string{"One."}})
		s.send(typed(t, report)...)
		if s.display.cells != want {
			t.Errorf("after the answer %q cells are counted as %v, want %v", report, s.display.cells, want)
		}
	}
}

// Nothing in a book can act as a command to the terminal: an escape or
// another control character in its text, its title or the name of its author
// is not on the screen, and no cell is drawn in another colour because of
// it. The parser leaves such characters out of an FB2 book, as the EPUB
// reader does (fb2text.Invisible); a record of the library that holds one
// is the display's own case (TestLibraryTextIsShownAsItIs). Text that is
// shaped like a colour tag of the old UI library (issue #93) is text.
func TestBookTextCannotControlTheTerminal(t *testing.T) {
	const tag = "A <c:red>tag<b:blue> and <t:green> stay."
	s := openBook(t, bookOptions{
		first: "J\u009b31mane", last: "D\u0085oe", title: "Bad\u009b2JBook <c:red>",
		paragraphs: []string{
			"Red \u009b31mtext\u009b0m and a tab\there.",
			"A title \u009d0;owned\u009c for the window.",
			tag,
		},
	})

	content := s.display.View().Content
	for _, r := range content {
		if unicode.IsControl(r) && r != '\n' {
			t.Fatalf("the screen has the control character %U:\n%q", r, content)
		}
	}

	text := strings.Join(s.text(), "\n")
	for _, want := range []string{"  Red 31mtext0m and a tab here.", "  A title 0;owned for the window.", "  " + tag} {
		if !strings.Contains(text, want) {
			t.Errorf("the line %q is not on the screen:\n%s", want, text)
		}
	}
	if got, want := s.title(), "[100%] [1/3] J.Doe - Bad2JBook <c:red>"; got != want {
		t.Errorf("title = %q, want %q", got, want)
	}

	buf := s.laidOut()
	for y := 0; y < s.display.height; y++ {
		for x := 0; x < s.display.width; x++ {
			if cell := buf.CellAt(x, y); cell != nil && !cell.Style.IsZero() {
				t.Fatalf("the cell %d,%d (%q) has a style: %+v", x, y, cell.Content, cell.Style)
			}
		}
	}
	s.checkLaidOutFrame()
}

// The colours of the settings are the colours of every cell of the text -
// the characters, the cells around them, the empty rows and the mark of the
// end - and of nothing else: the frame and the title keep the terminal's
// own. A colour that is not configured is the terminal's own as well.
func TestReaderColours(t *testing.T) {
	for _, tt := range []struct {
		conf   string
		fg, bg color.Color
		attrs  uint8
	}{
		{"", nil, nil, 0},
		{"textColor = default\nbackColor = default\n", nil, nil, 0},
		{"textColor = red\nbackColor = blue\n", ansi.Red, ansi.Blue, 0},
		{"textColor = cyan\nbackColor = magenta\n", ansi.Cyan, ansi.Magenta, 0},
		{"textColor = red\n", ansi.Red, nil, 0},
		{"backColor = blue\n", nil, ansi.Blue, 0},
		{"textColor = bold green\n", ansi.Green, nil, uv.AttrBold},
		{"textColor = white reverse\nbackColor = black\n", ansi.White, ansi.Black, uv.AttrReverse},
	} {
		t.Run(strings.ReplaceAll(strings.TrimSpace(tt.conf), "\n", ", "), func(t *testing.T) {
			s := openBook(t, bookOptions{conf: tt.conf})
			// rows with text, empty rows and the mark of the end: the last
			// page (#112)
			s.press("End")
			if text := strings.Join(s.text(), "\n"); !strings.Contains(text, endMarker) || !strings.Contains(text, "Paragraph 120") {
				t.Fatalf("the end of the book is not on the screen:\n%s", text)
			}

			buf := s.laidOut()
			for y := 0; y < s.display.height; y++ {
				for x := 0; x < s.display.width; x++ {
					cell := buf.CellAt(x, y)
					if cell == nil {
						t.Fatalf("no cell at %d,%d", x, y)
					}
					want := uv.Style{}
					if y > 0 && y < s.display.height-1 && x > 0 && x < s.display.width-1 {
						want = uv.Style{Fg: tt.fg, Bg: tt.bg, Attrs: tt.attrs}
					}
					if !cell.Style.Equal(&want) {
						t.Fatalf("the cell %d,%d (%q) has the style %+v, want %+v", x, y, cell.Content, cell.Style, want)
					}
				}
			}

			// The notice of a terminal that is too small is no text of the
			// book.
			s.resize(20, 10)
			if content := s.display.View().Content; strings.Contains(content, "\x1b") {
				t.Errorf("the notice selects colours: %q", content)
			}
		})
	}
}

// endKept keeps the end of a text whole in a place that is too narrow for
// the whole text: the beginning is cut and "…" put in its place. A text that
// fits, or that has no end to keep, is as it was; in a place that has no
// room for any of the beginning the end of the text is what is left.
func TestEndKept(t *testing.T) {
	tests := []struct {
		name, text, end string
		room            int
		want            string
	}{
		{"fits", "Foundation #2", " #2", 16, "Foundation #2"},
		{"fits exactly", "Foundation #2", " #2", 13, "Foundation #2"},
		{"the name is cut", "Chronicles of Narnia #4", " #4", 16, "Chronicles o… #4"},
		{"a space before the cut goes", "The Wheel of Time #14", " #14", 15, "The Wheel… #14"},
		{"one character of the name", "Saga #12", " #12", 6, "S… #12"},
		{"no room for the name", "Saga #12", " #12", 5, "a #12"},
		{"no room for the number", "Saga #123456", " #123456", 4, "3456"},
		{"nothing to keep", "Chronicles of Narnia", "", 10, "Chronicles of Narnia"},
		{"not the end of the text", "Chronicles of Narnia", " #4", 10, "Chronicles of Narnia"},
		{"wide characters", "宽字符宽字符 #2", " #2", 10, "宽字符… #2"},
		{"a wide character that has half a cell", "宽字符宽字符 #2", " #2", 9, "宽字… #2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := endKept(tt.text, tt.end, tt.room, ansi.WcWidth); got != tt.want {
				t.Errorf("endKept(%q, %q, %d) = %q, want %q", tt.text, tt.end, tt.room, got, tt.want)
			}
		})
	}
}

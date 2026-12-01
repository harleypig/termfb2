package teaui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// A canvas is written out as rows of exactly its width, with the escape
// sequences of a look around the cells that have it, and none for the
// terminal's own colours. A row ends in the terminal's own colours.
func TestCanvasString(t *testing.T) {
	c := newCanvas(10, 3, ansi.WcWidth, ansi.Style{}.ForegroundColor(ansi.Red))
	if got, want := c.String(), strings.Repeat(" ", 10)+"\n"+strings.Repeat(" ", 10)+"\n"+strings.Repeat(" ", 10); got != want {
		t.Errorf("an empty canvas is %q, want three rows of ten spaces", got)
	}

	c.text(0, 0, 10, "plain", lookTerminal)
	c.text(6, 0, 4, "sel", lookSelected)
	c.text(0, 1, 10, "text", lookText)
	c.text(4, 1, 6, "title", lookBookTitle)
	c.text(9, 1, 1, "!", lookSelected)
	c.fill(8, 2, 2, 1, lookSelected)

	want := "plain \x1b[7msel\x1b[m \n" +
		"\x1b[31mtext\x1b[m\x1b[1;32mtitle\x1b[m\x1b[7m!\x1b[m\n" +
		"        \x1b[7m  \x1b[m"
	if got := c.String(); got != want {
		t.Errorf("the canvas is\n%q, want\n%q", got, want)
	}

	// Without colours in the settings the text of a book has the terminal's
	// own: nothing is selected, also between two other looks.
	c = newCanvas(6, 1, ansi.WcWidth, nil)
	c.text(0, 0, 2, "ab", lookText)
	c.text(2, 0, 2, "cd", lookTerminal)
	c.text(4, 0, 2, "ef", lookText)
	if got := c.String(); got != "abcdef" {
		t.Errorf("text without a style is %q, want no escape sequence", got)
	}
}

// Text is drawn into the cells it is given and no further. A character of
// two cells is not drawn in half: not at the end of the room, not at the
// edge of the canvas, and not when something is drawn over one of its cells.
// A mark that is drawn over a character stays with it.
func TestCanvasText(t *testing.T) {
	row := func(c *canvas) string { return c.String() }

	c := newCanvas(8, 1, ansi.WcWidth, nil)
	if used := c.text(0, 0, 5, "宽字符", lookTerminal); used != 4 || row(c) != "宽字    " {
		t.Errorf("three characters of two cells in five: %d cells, %q", used, row(c))
	}
	if used := c.text(2, 0, 100, "abcdefghijkl", lookTerminal); used != 6 || row(c) != "宽abcdef" {
		t.Errorf("a text that is longer than the canvas: %d cells, %q", used, row(c))
	}
	if used := c.text(7, 0, 2, "宽", lookTerminal); used != 0 || row(c) != "宽abcdef" {
		t.Errorf("a character of two cells in the last cell: %d cells, %q", used, row(c))
	}
	// drawn over the second half, and then over the first half of the next
	c = newCanvas(8, 1, ansi.WcWidth, nil)
	c.text(0, 0, 8, "宽字符宽", lookTerminal)
	c.text(1, 0, 1, "x", lookSelected)
	c.text(4, 0, 1, "y", lookTerminal)
	if got, want := row(c), " \x1b[7mx\x1b[m字y 宽"; got != want {
		t.Errorf("after drawing over halves of wide characters the row is %q, want %q", got, want)
	}
	if width := ansi.StringWidthWc(ansi.Strip(row(c))); width != 8 {
		t.Errorf("the row is %d cells wide, want 8", width)
	}
	// a wide character over two halves
	c = newCanvas(8, 1, ansi.WcWidth, nil)
	c.text(0, 0, 8, "宽字符宽", lookTerminal)
	c.text(1, 0, 2, "新", lookTerminal)
	if got, want := row(c), " 新 符宽"; got != want {
		t.Errorf("a wide character over the halves of two others: %q, want %q", got, want)
	}

	// marks: e with an acute accent is one cell; a mark with nothing before
	// it is left out
	c = newCanvas(4, 1, ansi.WcWidth, nil)
	if used := c.text(0, 0, 4, "\u0301e\u0301\u0302x", lookTerminal); used != 2 || row(c) != "e\u0301\u0302x  " {
		t.Errorf("marks: %d cells, %q", used, row(c))
	}

	// outside the canvas nothing is drawn, and nothing breaks
	c = newCanvas(3, 2, ansi.WcWidth, nil)
	c.text(-2, 0, 10, "abcdef", lookTerminal)
	c.text(1, 5, 10, "abc", lookTerminal)
	c.text(1, -1, 10, "abc", lookTerminal)
	c.fill(-5, -5, 100, 6, lookTerminal)
	c.run(2, 0, 10, "|", true)
	c.run(0, 1, 10, "-", false)
	if got := c.String(); got != "  |\n---" {
		t.Errorf("after drawing outside the canvas it is %q", got)
	}
	if got := newCanvas(-1, 5, ansi.WcWidth, nil).String(); strings.TrimSpace(got) != "" {
		t.Errorf("a canvas without cells is %q", got)
	}
}

// A window on a canvas: the frame, the title in the top line, and for a
// window that can be closed the close button at the end of the title bar.
// The frame of a window behind another one is a single line.
func TestCanvasWindow(t *testing.T) {
	c := newCanvas(20, 6, ansi.WcWidth, nil)
	c.window(0, 0, 20, 6, "Behind", frameBehind, false)
	c.window(2, 1, 16, 4, "On top", frameOnTop, true)
	want := []string{
		"┌Behind────────────┐",
		"│ ╔On top══════[■] │",
		"│ ║              ║ │",
		"│ ║              ║ │",
		"│ ╚══════════════╝ │",
		"└──────────────────┘",
	}
	if got := c.String(); got != strings.Join(want, "\n") {
		t.Errorf("the windows are\n%s\nwant\n%s", got, strings.Join(want, "\n"))
	}
}

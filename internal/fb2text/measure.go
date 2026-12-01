package fb2text

import (
	"unicode"
	"unicode/utf8"

	"github.com/clipperhouse/displaywidth"
)

// measure tells how text begins on a terminal: size is the number of bytes
// of its first character as the terminal draws it (a grapheme cluster: a
// letter with its combining marks, an emoji made of several characters), and
// cells is the number of cells that character takes, 0, 1 or 2. For empty
// text it returns 0, 0.
type measure func(text string) (size, cells int)

// terminalCells is the measure the formatter uses: the clusters and widths
// of displaywidth, which the display counts with as well, except that a
// control character takes one cell, because the display draws a space for
// it.
func terminalCells(text string) (size, cells int) {
	if text == "" {
		return 0, 0
	}

	// Printable ASCII followed by more ASCII is one cell, and most text of
	// most books is that.
	if c := text[0]; c >= ' ' && c < utf8.RuneSelf && c != 0x7f && (len(text) == 1 || text[1] < utf8.RuneSelf) {
		return 1, 1
	}

	g := displaywidth.StringGraphemes(text)
	g.Next()
	cluster := g.Value()
	if r, _ := utf8.DecodeRuneInString(cluster); unicode.IsControl(r) {
		// A control character is a cluster of its own, or CR LF.
		return len(cluster), utf8.RuneCountInString(cluster)
	}
	return len(cluster), g.Width()
}

// cellsOf returns the number of cells text takes on a terminal.
func cellsOf(text string, m measure) int {
	cells := 0
	for len(text) > 0 {
		size, w := m(text)
		cells += w
		text = text[size:]
	}
	return cells
}

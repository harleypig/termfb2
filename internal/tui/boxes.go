package tui

import (
	"strings"

	"github.com/harleypig/termreader/internal/fb2text"
)

// Boxes (#172): a block of a book shown in a frame, as an author's note of
// an EPUB book. The session gives every row of the book with what it is to
// the frame of a box (app.Session.BookRow); the reader draws the frame
// around the text, and the text the cells in from it. A row of a frame
// holds no text of the book, so nothing about the place in the book, the
// copy key or the search changes here.

// boxLines is the frame of a box: a single line, as that of a window behind
// another, so that it is told apart from the double frame of the reader
// around it. It has no other characters for a terminal that cannot show
// these, as the frame of the reader has none.
var boxLines = frameBehind

// bookRow returns what row of the text shows of the book, counted from 0
// over all the pages: the row of the book with its frame and the cell its
// text begins at, and an empty row in no box below the last line of the
// book.
func (d display) bookRow(row int) fb2text.Row {
	return d.session.BookRow(d.book.top + row)
}

// drawBoxRow draws what a row of a page shows of the frame of a box: the
// top or the bottom line of the frame, with its corners; the two sides of a
// row of text or of space inside it, in the first and the last cell of the
// page; a line across the page above or below a box on a page too narrow
// for sides; and nothing for a row in no box. The page is width cells wide
// from column x of row y. The frame is in the colours of the text it is
// part of.
func drawBoxRow(screen *canvas, x, y, width int, f fb2text.Frame) {
	across := strings.Repeat(boxLines.horizontal, max(width-2, 0))

	switch f {
	case fb2text.FrameTop:
		screen.text(x, y, width, boxLines.topLeft+across+boxLines.topRight, lookText)

	case fb2text.FrameBottom:
		screen.text(x, y, width, boxLines.bottomLeft+across+boxLines.bottomRight, lookText)

	case fb2text.FrameText, fb2text.FrameSpace:
		screen.set(x, y, boxLines.vertical, 1, lookText)
		screen.set(x+width-1, y, boxLines.vertical, 1, lookText)

	case fb2text.RuleAbove, fb2text.RuleBelow:
		screen.text(x, y, width, strings.Repeat(boxLines.horizontal, width), lookText)
	}
}

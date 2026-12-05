package app

import fbutils "github.com/harleypig/termreader/internal/fb2text"

// Boxes (#172): a block of a book shown in a frame, as an author's note of
// an EPUB book. The parser marks the lines of a box (fbutils.Line.Box) and
// FormatRows frames them; the setting readerBoxes takes the marks away.

// shownLines returns the lines of a book as the reader shows them: with the
// marks of its styles where the looks part of readerBookStyles is on and
// the book was read with them (looks.go), else as parsed; and without
// their boxes where readerBoxes is off. The text of the lines is the same
// every way, so a place in the book is too.
func (s *Session) shownLines(book *Book) []fbutils.Line {
	parsed := book.parsed
	if s.conf.BookStyles.Looks() && book.looked != nil {
		parsed = book.looked
	}
	if s.conf.NoBoxes {
		return fbutils.WithoutBoxes(parsed)
	}
	return parsed
}

// belowBox tells whether a row of this kind is the line below a box, which
// has the place of the row of text above it.
func belowBox(f fbutils.Frame) bool {
	return f == fbutils.FrameBottom || f == fbutils.RuleBelow
}

// pastBoxEnd returns row, or the first row after it that is not a line below
// a box if it is one: the row a search that goes on after the row before
// row starts at.
func (s *Session) pastBoxEnd(row int) int {
	for row >= 0 && row < len(s.lines) && belowBox(s.lines[row].Frame) {
		row++
	}
	return row
}

// placeAfterBox returns the place, as a line of the book and a character of
// it, where the text after the line below a box at row begins; the end of
// the book if nothing follows.
func (s *Session) placeAfterBox(row int) (line, offset int) {
	if next := s.pastBoxEnd(row); next < len(s.lines) {
		return s.lines[next].Line, s.lines[next].Offset
	}
	return len(s.book.parsed), 0
}

// BookRow returns the formatted row of the current book to draw: its text
// as BookLine gives it, and what the display draws beside it - whether the
// row is a line of a frame or a row of text inside one (Frame), and the
// cell its text begins at (Indent). Search marks (SearchMarks) are for the
// characters of the text, so a mark's cell is Indent plus the cells of the
// characters before it. A row outside the book is an empty row.
func (s *Session) BookRow(ind int) fbutils.Row {
	if ind < 0 || ind >= len(s.lines) {
		return fbutils.Row{}
	}
	return s.lines[ind]
}

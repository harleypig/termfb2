package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/harleypig/termreader/internal/app"
)

// The reading view: a frame around the text of the open book, with the place
// in the book in its top line.

const (
	// endMarker is shown below the last line of a book, in the middle of
	// its row.
	endMarker = "--- THE END ---"
	// endMarkerGap is the number of empty rows between the last line of the
	// book and the marker.
	endMarkerGap = 5
	// noticeMark stands before and after the notice of a book that was read
	// in part, so that it is told apart from the text of the book without
	// colours.
	noticeMark = "***"
)

// reader is what the reading view shows of the open book. All of it is what
// the session said last: the session is told every move of the text
// (app.Session.ReaderMoved), so that it knows the place to save, and gives
// the title for it.
type reader struct {
	// lines is the number of lines of the book and top the line in the
	// first row of the text, from 0.
	lines, top int
	// title is the title of the view for that line.
	title string
	// notice is what is shown below the last line of a book that was read
	// in part; empty for a book that was read to its end.
	notice string
}

// readerOf returns the reader for a book as the session shows it.
func readerOf(view app.BookView) reader {
	return reader{lines: view.Lines, top: view.Position, title: view.Title, notice: view.Notice}
}

// textWidth returns the width of the text of the reader, in characters, in a
// terminal that is width cells wide: the terminal without the frame. A book
// is formatted for it when it is opened (app.Session.Start, and
// app.Session.LibraryKey for a book of the library), and again when the
// terminal changes its width (app.Session.ReaderResized).
//
// In a terminal that is too narrow for the program the text gets the width
// it has in the narrowest one that is not, so that the book is there when
// the terminal is made larger.
func textWidth(width int) int {
	return max(width, app.MinTerminalWidth) - 2
}

// textRows returns the number of rows the text of the reader has: the
// terminal without the title line and the bottom line of the frame.
func (d display) textRows() int {
	return textRowsOf(d.height)
}

// textRowsOf returns the number of rows the text of the reader has in a
// terminal that is height cells high. The session is told it (Start,
// ReaderResized), as whether the last line of the book is on the screen
// depends on it.
func textRowsOf(height int) int {
	return height - 2
}

// page is how many lines a page key moves the text: one less than the reader
// shows, so that the last line of a page is the first of the next and the
// place is not lost.
func (d display) page() int {
	return d.textRows() - 1
}

// halfPage is how many lines a key for half a page moves the text: half of
// what the reader shows, as in less and vi.
func (d display) halfPage() int {
	return max(d.textRows()/2, 1)
}

// lastPageTop returns the line at the top of the last page of the book: the
// page that ends with the marker of the end in its last row, below the
// notice of a damaged book if it has one, or the first line if the book is
// shorter than that.
func (d display) lastPageTop() int {
	return max(d.book.lines+len(d.noticeRows())+endMarkerGap+1-d.textRows(), 0)
}

// readerPressed returns the display after a key in the reader.
//
// End shows the last page (issue #112), and not the last line alone at the
// top of an empty page. If the reader is past the top of that page already,
// End leaves it where it is: End never moves the text back. The keys that
// move on by a line or a page still go on to the last line.
func (d display) readerPressed(key tea.Key) display {
	switch readerMoveOf(key) {
	case moveLineUp:
		return d.scrolled(-1)
	case moveLineDown:
		return d.scrolled(1)
	case movePageUp:
		return d.scrolled(-d.page())
	case movePageDown:
		return d.scrolled(d.page())
	case moveHalfUp:
		return d.scrolled(-d.halfPage())
	case moveHalfDown:
		return d.scrolled(d.halfPage())
	case moveHome:
		return d.scrolled(-d.book.top)
	case moveEnd:
		return d.scrolled(max(d.lastPageTop()-d.book.top, 0))
	}

	// The keys that do not move the text are the session's to give a
	// meaning.
	if key, _ := appKey(key); d.session.ReaderKey(key) == app.ReaderKeyLibrary {
		return d.openLibrary()
	}
	return d
}

// scrolled returns the display with the text moved by a number of lines:
// down for a number above 0, up for one below. The text stops at the first
// and at the last line of the book (app.ScrollTarget). The session is told
// the place, and gives the title for it, also when the text could not move:
// a key that tried to move counts for the end of a book that fits the
// reader (app.Session.ReaderMoved).
func (d display) scrolled(lines int) display {
	d.book.top = app.ScrollTarget(d.book.top, lines, d.book.lines)
	d.book.title = d.session.ReaderMoved(d.book.top, d.book.lines)
	return d
}

// readerWheeled returns the display after a turn of the mouse wheel in the
// reader, wherever the mouse is: the text moves by app.WheelLines lines.
func (d display) readerWheeled(button tea.MouseButton) display {
	switch button {
	case tea.MouseWheelUp:
		return d.scrolled(-app.WheelLines)
	case tea.MouseWheelDown:
		return d.scrolled(app.WheelLines)
	}
	return d
}

// readerClicked returns the display after the left mouse button was pressed
// in the reader, in column x of row y of the terminal.
//
// A click on the text turns the page: in the upper half of the text one page
// back, in the lower half one page on. A click on the frame does nothing,
// and so does every click in a reader that leaves the mouse to the terminal:
// such a terminal sends none, and one that still does is selecting.
func (d display) readerClicked(x, y int) display {
	if d.mouseSelects {
		return d
	}

	// the text is inside the frame: one cell from every edge
	row := y - 1
	if x < 1 || x > d.width-2 || row < 0 || row >= d.textRows() {
		return d
	}

	if row < d.textRows()/2 {
		return d.scrolled(-d.page())
	}
	return d.scrolled(d.page())
}

// screenText returns the text the copy key copies: the lines of the book on
// the screen, without the frame and with the rows of a paragraph joined
// (app.Session.ScreenText). The notice of a damaged book and the marker of
// the end are no part of the book and are not copied.
func (d display) screenText() string {
	return d.session.ScreenText(d.book.top, d.textRows())
}

// drawReader draws the reader: the frame with the title, and in it the text
// of the book from the line the reader is at.
func (d display) drawReader(screen *canvas) {
	screen.window(0, 0, d.width, d.height, d.book.title, frameOnTop, false)

	inner := d.width - 2
	notice := d.noticeRows()
	for row := range d.textRows() {
		// The colours of the settings are for the text and for all of its
		// rows, the empty ones as well; the frame keeps the terminal's.
		screen.fill(1, 1+row, inner, 1, lookText)
		screen.text(1, 1+row, inner, d.textRow(row, notice), lookText)
	}
}

// noticeRows returns the notice of the book as the rows it takes in the
// width of the text now, between the marks; none for a book that was read to
// its end. Unlike the lines of the book it follows the width of the
// terminal, as it is no part of the book: the place in the book is counted
// without it.
func (d display) noticeRows() []string {
	if d.book.notice == "" {
		return nil
	}
	text := noticeMark + " " + plain(d.book.notice) + " " + noticeMark
	return strings.Split(d.cells.Wrap(text, d.width-2, ""), "\n")
}

// textRow returns what a row of the text shows, counted from 0: a line of
// the book; below the last line of the book nothing, and after endMarkerGap
// such rows the marker of the end, in the middle of its row. The rows of a
// notice (noticeRows) come after one empty row below the last line, and
// push the marker down by as many rows.
func (d display) textRow(row int, notice []string) string {
	marker := d.book.lines + endMarkerGap
	if len(notice) > 0 {
		marker += len(notice)
	}

	switch line := d.book.top + row; {
	case line < d.book.lines:
		return plain(d.session.BookLine(line))
	case line > d.book.lines && line <= d.book.lines+len(notice):
		return notice[line-d.book.lines-1]
	case line == marker:
		return strings.Repeat(" ", max(d.width-2-len(endMarker), 0)/2) + endMarker
	}
	return ""
}

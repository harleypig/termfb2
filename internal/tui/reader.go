package tui

import (
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/harleypig/termreader/internal/app"
)

// The reading view: a frame around the text of the open book, with the place
// in the book in its top line.

const (
	// endMarkerGap is the number of empty rows between the last line of the
	// book and the marker of the end (readerEndMark). The row of the marker
	// is there whatever the setting says, so that the rows a book takes
	// and the last place in it do not depend on it.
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
	// placeNotice is what the bottom line of the frame says until the next
	// key: that the book opened at a place that is a guess
	// (app.BookView.PlaceNotice); empty once it has been read.
	placeNotice string
	// pages is the number of pages side by side, and pageWidth the width
	// of each (app.PageLayout, issue #121): the text runs down the left page
	// and on at the top of the right one. margin is the number of empty
	// columns at each side of a page (readerMargin, issue #187).
	pages, pageWidth, margin int
	// endMark is the marker of the end, the text of readerEndMark (issue
	// #227); empty for none, which leaves its row empty.
	endMark string
}

// readerOf returns the reader for a book as the session shows it.
func readerOf(view app.BookView) reader {
	return reader{
		lines: view.Lines, top: view.Position, title: view.Title, notice: view.Notice,
		placeNotice: view.PlaceNotice, pages: max(view.Pages, 1), pageWidth: view.PageWidth,
		margin: view.PageMargin, endMark: view.EndMark,
	}
}

// textWidth returns the width of the text of the reader, in characters, in a
// terminal that is width cells wide: the terminal without the frame. The
// pages of the reader share it (app.PageLayout), and a book is formatted for
// the width of one when it is opened (app.Session.Start, and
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
// terminal that is height cells high.
func textRowsOf(height int) int {
	return height - 2
}

// drawnRowsOf returns the number of rows of the book the reader draws on a
// page in a terminal of width x height cells: those of textRowsOf, and none
// in a terminal that is too small, which shows a notice instead. The session
// is told it (Start, ReaderResized), as whether the last line of the book is
// on the screen depends on it: no line counts as read while none is shown.
func drawnRowsOf(width, height int) int {
	if app.TerminalTooSmall(width, height) {
		return 0
	}
	return textRowsOf(height)
}

// shownRows returns the number of lines of the book the reader shows at
// once: the rows of the text on every page.
func (d display) shownRows() int {
	return d.book.pages * d.textRows()
}

// page is how many lines a page key moves the text: one less than the reader
// shows on all of its pages, so that the last line on the screen is the
// first of the next screen and the place is not lost.
func (d display) page() int {
	return d.shownRows() - 1
}

// halfPage is how many lines a key for half a page moves the text: half of
// what the reader shows, as in less and vi.
func (d display) halfPage() int {
	return max(d.shownRows()/2, 1)
}

// lastPageTop returns the last position of the book: the last line that may
// be at the top of the reader, which no key, search, entry of the table of
// contents, saved place or resize passes (issue #227), and where End goes.
//
// There the marker of the end stands readerEndSpace percent of a page's
// rows of text above the bottom of the last page, below the notice of a
// damaged book if it has one. Rows are rows of the text, without the frame;
// a page's rows are textRows, and the screen shows shownRows of them, on
// every page:
//
//	base  = lines + noticeRows + endMarkerGap + 1 - shownRows
//	space = (textRows*readerEndSpace + 50) / 100, at least 1 above 0
//	last  = base + space, or 0 where base <= 0, and lines - 1 at most
//
// base is the top that puts the marker in the last row of the last page;
// space is rounded to the nearest row, halves up, as clickTurn rounds its
// bands. A book whose marker fits the first screen (base <= 0) does not
// scroll at all, whatever the space. The space never takes the book's last
// line off the top of the screen: where a notice and the gap leave fewer
// rows than the space below it, as in the smallest terminal at 50%, the
// space is cut (#160). Nor does base: a notice longer than the screen would
// put the marker's row past the last line, and the reader would show no
// line of the book.
func (d display) lastPageTop() int {
	base := d.book.lines + len(d.noticeRows()) + endMarkerGap + 1 - d.shownRows()
	if base <= 0 {
		return 0
	}
	space := 0
	if percent := d.session.Config().EndSpace; percent > 0 {
		space = max((d.textRows()*percent+50)/100, 1)
	}
	return max(min(base+space, d.book.lines-1), 0)
}

// held returns the display with view, the book as the session shows it
// now, held to the last position (lastPageTop): a line at the top past it
// is put back to it. The session is told the last position and the line at
// the top, and gives the title for them (app.Session.ReaderHeld); it is no
// move. In a terminal that is too small no line is held back: nothing is
// drawn there, and the place is held when the terminal is large enough
// again.
func (d display) held(view app.BookView) display {
	d.book = readerOf(view)
	d.search.atMatch = false
	return d.heldAgain()
}

// heldAgain returns the display with the book it shows held to the last
// position, as held does, for a change of the display that can move the
// last position without a new view from the session.
func (d display) heldAgain() display {
	last := d.lastPageTop()
	if !d.tooSmall() && d.book.top > last {
		d.book.top, d.search.atMatch = last, false
	}
	d.book.title = d.session.ReaderHeld(d.book.top, last)
	return d
}

// readerPressed returns the display after a key in the reader.
//
// End shows the last page (issue #112), and not the last line alone at the
// top of an empty page: it goes to the last position (lastPageTop), where
// every key that moves on stops as well.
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
		return d.scrolled(d.lastPageTop() - d.book.top)
	}

	if searched, ok := d.searchPressed(key); ok {
		return searched
	}
	if isSettingsKey(key) {
		return d.openSettings()
	}
	if isEscape(key) {
		// Escape takes the marks of the matches away (issue #175)
		d.search.marked = false
		return d
	}
	if isContentsKey(key) {
		return d.openContents()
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
// line of the book and at its last position (lastPageTop, app.ScrollTarget).
// The session is told the place, and gives the title for it, also when the
// text could not move: a key that tried to move counts for the end of a book
// that fits the reader (app.Session.ReaderMoved).
func (d display) scrolled(lines int) display {
	top := app.ScrollTarget(d.book.top, lines, d.lastPageTop())
	if top != d.book.top {
		d.book.top, d.search.atMatch = top, false
	}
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
// in the reader, in row y of the terminal.
//
// A click in the band at the top of the terminal turns one page back, one in
// the band at the bottom one page on, and a click between them does nothing
// (clickTurn, issue #225): a click that only brings the window forward keeps
// the place. The bands are whole rows, the frame included, with one page and
// with two alike. Every click in a reader that leaves the mouse to the
// terminal does nothing too: such a terminal sends none, and one that still
// does is selecting.
func (d display) readerClicked(y int) display {
	if d.mouseSelects {
		return d
	}
	if turn := d.clickTurn(y); turn != 0 {
		return d.scrolled(turn * d.page())
	}
	return d
}

// clickTurn returns which way a click in row y of the terminal turns the
// reader's page: -1 back, 1 on, 0 not at all.
func (d display) clickTurn(y int) int {
	// Each band is readerClickArea percent of the terminal's height in rows,
	// rounded to the nearest row, halves up, and one row at least above 0:
	// band = max((height*percent+50)/100, 1). At 50 the bands meet, or
	// overlap by the middle row of an odd height, which is the top band's.
	percent := d.session.Config().ClickArea
	if percent <= 0 {
		return 0
	}
	band := max((d.height*percent+50)/100, 1)

	switch {
	case y >= 0 && y < band:
		return -1
	case y >= d.height-band && y < d.height:
		return 1
	}
	return 0
}

// pageLeft returns the column of the terminal the text of a page of the
// reader begins in, counted from 0 for the left page. Each page has its
// margin at both sides (issue #187); the pages with their margins and the
// gaps between them are centred in the text (issue #163); where the room
// left over is odd, the spare column is right of the last page, as it is
// where the pages fill the text but for one column.
func (d display) pageLeft(page int) int {
	pages, room := d.book.pages, d.book.pageWidth+2*d.book.margin
	used := pages*room + (pages-1)*app.PageGap
	centre := max(d.width-2-used, 0) / 2
	return 1 + centre + d.book.margin + page*(room+app.PageGap)
}

// screenText returns the text the copy key copies: the lines of the book on
// the screen, on all of its pages in the order they are read, without the
// frame and with the rows of a paragraph joined (app.Session.ScreenText).
// The notice of a damaged book and the marker of the end are no part of the
// book and are not copied.
func (d display) screenText() string {
	return d.session.ScreenText(d.book.top, d.shownRows())
}

// drawReader draws the reader: the frame with the title, and in it the text
// of the book from the line the reader is at, down the left page and on at
// the top of the right one where there are two. The title line is that of
// both pages, and nothing is drawn between them. The matches of the search
// on the screen are in reverse video (issue #175), over the styles of the
// text, each stretch of which is drawn in its look (readerStyles, #191). A
// block of the book in a box has its frame drawn around it, and its text
// the row's Indent cells in from each edge of the page (#172).
func (d display) drawReader(screen *canvas) {
	screen.window(0, 0, d.width, d.height, d.book.title, frameOnTop, false)

	inner := d.width - 2
	notice := d.noticeRows()
	marker := d.markerRow(notice)
	marks := d.searchMarks()
	styles := d.session.TextStyles(d.book.top, d.shownRows())
	for row := range d.textRows() {
		// The colours of the settings are for the text and for all of its
		// rows, the empty ones and the columns between the pages as well;
		// the frame keeps the terminal's.
		screen.fill(1, 1+row, inner, 1, lookText)
		for page := range d.book.pages {
			shown := page*d.textRows() + row
			text := d.textRow(shown, marker, notice)
			box := d.bookRow(shown)
			x, room := d.pageLeft(page)+box.Indent, d.book.pageWidth-2*box.Indent
			if shown < len(styles) && styles[shown] != nil {
				text = drawnLetters(text, styles[shown], d.cells)
			}
			screen.text(x, 1+row, room, text, lookText)
			if shown < len(styles) && styles[shown] != nil {
				screen.paint(x, 1+row, room, text, styledLooks(screen, text, styles[shown]))
			}
			if shown < len(marks) && marks[shown] != nil {
				screen.mark(x, 1+row, room, text, marks[shown], lookMatch)
			}
			drawBoxRow(screen, d.pageLeft(page), 1+row, d.book.pageWidth, box.Frame)
		}
	}
}

// styledLooks returns the look of every character (rune) of a row of the
// book whose text is text and whose stretches in a look of their own are
// stretches: the look of its stretch, and lookTerminal, which paint leaves
// alone, for a character in none.
func styledLooks(screen *canvas, text string, stretches []app.Styled) []look {
	looks := make([]look, utf8.RuneCountInString(text))
	for _, s := range stretches {
		l := screen.styled(s.Look)
		for k := max(s.Start, 0); k < min(s.End, len(looks)); k++ {
			looks[k] = l
		}
	}
	return looks
}

// noticeRows returns the notice of the book as the rows it takes in the
// width of a page now, between the marks; none for a book that was read to
// its end. Unlike the lines of the book it follows the width of the
// terminal, as it is no part of the book: the place in the book is counted
// without it.
func (d display) noticeRows() []string {
	if d.book.notice == "" {
		return nil
	}
	text := noticeMark + " " + plain(d.book.notice) + " " + noticeMark
	return strings.Split(d.cells.Wrap(text, d.book.pageWidth, ""), "\n")
}

// markerRow returns the row the marker of the end is shown in, counted from
// 0 over all the pages in the order they are read: endMarkerGap rows below
// the last line of the book, and below the rows of a notice (noticeRows),
// which come after one empty row. Where the book ends on the left page of
// two, the marker stays on that page, nearer to the last line if it has to,
// and the right page is empty; only a left page whose last row holds the end
// of the book leaves the marker to the right one.
func (d display) markerRow(notice []string) int {
	marker, last := d.book.lines+endMarkerGap, d.book.lines-1
	if len(notice) > 0 {
		marker, last = marker+len(notice), d.book.lines+len(notice)
	}
	row, lastRow := marker-d.book.top, last-d.book.top
	if pageRows := d.textRows(); d.book.pages > 1 && lastRow >= 0 && lastRow < pageRows-1 {
		row = min(row, pageRows-1)
	}
	return row
}

// textRow returns what a row of the text shows, counted from 0 over all the
// pages: a line of the book; below the last line of the book nothing, but
// the rows of a notice and the marker of the end in its row (markerRow), in
// the middle of the page.
func (d display) textRow(row, marker int, notice []string) string {
	switch line := d.book.top + row; {
	case line < d.book.lines:
		return plain(d.session.BookLine(line))
	case line > d.book.lines && line <= d.book.lines+len(notice):
		return notice[line-d.book.lines-1]
	case row == marker:
		return d.endMarkRow()
	}
	return ""
}

// endMarkRow returns the row of the marker of the end: its text in the
// middle of the page, as the cells of the terminal count it, cut to the
// page with three dots as a title too wide is (shownTitle), and with the
// characters a terminal takes for a command made spaces; empty with
// readerEndMark off.
func (d display) endMarkRow() string {
	text := shownTitle(d.book.endMark, d.book.pageWidth, d.cells)
	if text == "" {
		return ""
	}
	_, used := cut(text, d.book.pageWidth, d.cells)
	return strings.Repeat(" ", max(d.book.pageWidth-used, 0)/2) + text
}

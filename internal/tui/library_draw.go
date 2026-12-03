package tui

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/harleypig/termreader/internal/app"
	"github.com/harleypig/termreader/internal/common"
)

// How the library is drawn: the table, cell for cell, and the line under it.

// The characters the table is drawn with.
const (
	// the line under the names of the columns, the line between two columns,
	// and where the two cross
	tableRule   = "─"
	tableColumn = "│"
	tableCross  = "┼"

	// the mark of the order after the name of the column the list is sorted
	// by
	markAscending  = "▲"
	markDescending = "▼"

	// a scroll bar: its track, the mark of the selected item, and the arrows
	// at the ends of the bar of the rows and of the bar of the columns
	scrollTrack = "░"
	scrollMark  = "■"
	scrollUp    = "▲"
	scrollDown  = "▼"
	scrollLeft  = "◄"
	scrollRight = "►"

	// what takes the place of the part of a text that is left out where
	// the end of the text is kept
	cutMark = "…"

	// the mark in front of the number of the row of a book whose file is
	// gone: a character and not a colour, so that it is seen in a terminal
	// without colours too
	markGone = "!"
)

// aligned returns as much of a text as room cells hold, and the number of
// empty cells before it, for a place that keeps its text at one side: the
// beginning of a text that is too wide if it is kept at the left, its end if
// it is kept at the right, its middle if it is centred.
func aligned(text string, room int, align app.Align, cells ansi.Method) (shown string, before int) {
	width := cells.StringWidth(text)
	if width <= room {
		switch align {
		case app.AlignRight:
			return text, room - width
		case app.AlignCenter:
			return text, (room - width) / 2
		}
		return text, 0
	}

	switch align {
	case app.AlignRight:
		shown, used := cutEnd(text, room, cells)
		return shown, room - used
	case app.AlignCenter:
		// the same number of cells is left out at both ends, as far as
		// that can be
		text, _ = cutEnd(text, width-(width-room)/2, cells)
	}
	shown, _ = cut(text, room, cells)
	return shown, 0
}

// endKept returns a text for a place room cells wide that keeps the end of
// the text, end, whole: if the text is too wide, its beginning is cut and
// cutMark is put between what is left of it and the end. If not even one
// character of the beginning has room, as much of the end of the text as
// fits is what is left.
func endKept(text, end string, room int, cells ansi.Method) string {
	if end == "" || !strings.HasSuffix(text, end) || cells.StringWidth(text) <= room {
		return text
	}

	head := room - cells.StringWidth(end) - cells.StringWidth(cutMark)
	if head < 1 {
		tail, _ := cutEnd(text, room, cells)
		return tail
	}

	shown, _ := cut(strings.TrimSuffix(text, end), head, cells)
	return strings.TrimRight(shown, " ") + cutMark + end
}

// placed draws a text into the room cells from column x of row y on, at the
// side of them it is kept at.
func (c *canvas) placed(x, y, room int, text string, align app.Align, l look) {
	shown, before := aligned(plain(text), room, align, c.count)
	c.text(x+before, y, room-before, shown, l)
}

// drawLibrary draws the library: its frame, with these lines, the table and
// the line under it.
func (d display) drawLibrary(screen *canvas, lines frame) {
	t := d.layout()
	l := d.library.fittedSideways(t)
	screen.window(0, 0, d.width, d.height, l.title, lines, false)

	// the table is inside the frame, from its top left corner on
	const x, y = 1, 1
	// the first row with a book, and the number of such rows on the screen
	books := y + tableHeaderRows
	shown := min(d.pageWith(t.colsBar), l.books-l.top)

	screen.run(x, y+1, t.width, tableRule, false)

	// the numbers of the rows, and the line after them
	number := l.numberWidth()
	screen.placed(x, y, number, "#", app.AlignRight, lookTerminal)
	for i := range shown {
		label := strconv.Itoa(l.top + i + 1)
		if l.marks && d.session.LibraryGone(l.top+i) {
			label = markGone + label
		}
		screen.placed(x, books+i, number, label, app.AlignRight, lookTerminal)
	}
	d.drawColumnLine(screen, x+number, shown)

	// The columns, from the first one that is on the screen, up to the
	// scroll bar of the rows or the frame: the last of them is cut there.
	end := t.columnsWidth()
	for col, at := l.left, number+1; col < len(libraryColumns) && at < end; col++ {
		column := libraryColumns[col]
		room := min(column.Width, end-at)

		// the name, and after it the mark of the order
		name := room
		if col == l.sortColumn && l.sortOrder != app.SortNone {
			name--
			mark := markAscending
			if l.sortOrder == app.SortDesc {
				mark = markDescending
			}
			screen.set(x+at+name, y, mark, 1, lookTerminal)
		}
		screen.placed(x+at, y, name, column.Title, column.Align, lookTerminal)

		for i := range shown {
			row := l.top + i
			look := lookTerminal
			if row == l.row && col == l.col {
				look = lookSelected
			}
			text, _ := d.session.LibraryCell(row, col)
			if column.End != nil {
				text = endKept(plain(text), plain(d.session.LibraryCellEnd(row, col)), room, screen.count)
			}
			screen.fill(x+at, books+i, room, 1, look)
			screen.placed(x+at, books+i, room, text, column.Align, look)
		}

		at += column.Width
		if col < len(libraryColumns)-1 && at < end {
			d.drawColumnLine(screen, x+at, shown)
			at++
		}
	}

	// The scroll bars, those the table has: the one of the rows at the right,
	// from the names of the columns down, and the one of the columns under
	// the table. The cell where they meet is empty.
	if t.rowsBar {
		screen.scrollBar(x+t.width-1, y, t.rowsHeight(), true, l.row, l.books)
	}
	if t.colsBar {
		screen.scrollBar(x, y+t.height-1, t.columnsWidth(), false, l.col, len(libraryColumns))
	}
	if t.rowsBar && t.colsBar {
		screen.set(x+t.width-1, y+t.height-1, " ", 1, lookTerminal)
	}

	// the line under the table: as much of its text as it holds. A path
	// keeps the name of its file: its directories are left out from the
	// front as far as it takes.
	status := plain(l.status)
	if l.col >= 0 && libraryColumns[l.col].Field == common.FIELD_FILEPATH {
		status = app.ShortenPaths(status, d.statusWidth())
	}
	screen.text(x, d.height-2, d.statusWidth(), status, lookTerminal)
}

// scrollBar draws a scroll bar length cells long from column x of row y on,
// downwards if down is set and to the right if not: its track, an arrow at
// each end, and between them the mark of item number item of count items
// (thumbPosition). The library and the table of contents draw theirs with
// it.
func (c *canvas) scrollBar(x, y, length int, down bool, item, count int) {
	first, last, dx, dy := scrollLeft, scrollRight, 1, 0
	if down {
		first, last, dx, dy = scrollUp, scrollDown, 0, 1
	}

	c.run(x, y, length, scrollTrack, down)
	c.set(x, y, first, 1, lookTerminal)
	c.set(x+dx*(length-1), y+dy*(length-1), last, 1, lookTerminal)
	if mark := thumbPosition(item, count, length); mark >= 0 && mark < length-2 {
		c.set(x+dx*(1+mark), y+dy*(1+mark), scrollMark, 1, lookTerminal)
	}
}

// drawColumnLine draws the line between two columns of the table in column x
// of the screen: through the names of the columns and the line under them,
// and through as many rows with books as there are.
func (d display) drawColumnLine(screen *canvas, x, books int) {
	const y = 1
	screen.set(x, y, tableColumn, 1, lookTerminal)
	screen.set(x, y+1, tableCross, 1, lookTerminal)
	screen.run(x, y+tableHeaderRows, books, tableColumn, true)
}

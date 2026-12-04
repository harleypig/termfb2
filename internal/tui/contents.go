package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/harleypig/termreader/internal/app"
)

// The table of contents of the open book (issue #166): a list of its
// entries that fills the terminal over the reader, each indented by its
// depth, with a scroll bar at the right while not every entry has a row.
// The key t opens it with the entry the reader is in selected, and Enter
// goes to the selected entry.
//
//	╔[3/12] Contents══════════════════════════════╗
//	║ Part One                                 ▲ ║
//	║   Chapter 1 The Storm                    ■ ║  the selected entry
//	║   Chapter 2 A very long title that is cu…░ ║
//	║  ...                                     ▼ ║
//	╚F1 help  Esc back════════════════════════════╝
//
// The entries and the place they lead to are the session's
// (app.Session.Contents, GoToEntry); the selected entry and the part of
// the list that is on the screen are kept here.

const (
	// contentsIndent is how many cells an entry is indented for each level
	// it is nested in, and contentsMaxIndent the most it is indented: an
	// entry five levels deep or deeper starts in the same column, so that a
	// deep nesting does not push its title off the screen.
	contentsIndent    = 2
	contentsMaxIndent = 5 * contentsIndent
)

// contents is what the table of contents shows while contentsOpen is set.
type contents struct {
	// entries are the entries of the book, as the session gave them.
	entries []app.ContentsEntry
	// row is the selected entry and top the first one on the screen, from
	// 0.
	row, top int
}

// openContents returns the display after the key of the table of contents
// in the reader: the table, with the entry the reader is in selected, or
// the first one if the reader is before the first entry, and as near to the
// middle of the list on the screen as it can be. A book without a table
// opens nothing, and the bottom line says so until the next key.
func (d display) openContents() display {
	entries := d.session.Contents()
	if len(entries) == 0 {
		d.noContents = true
		return d
	}

	page := d.contentsPage()
	row := max(d.session.CurrentEntry(), 0)
	d.contents = contents{entries: entries, row: row, top: row - page/2}.fitted(page)
	d.contentsOpen = true
	return d
}

// fitted returns the table with the selected entry and the first entry on
// the screen as a list that shows page rows needs them: the same as for the
// rows of the library (app.LibraryRows).
func (c contents) fitted(page int) contents {
	c.row, c.top = app.LibraryRows(c.row, c.top, len(c.entries), page)
	return c
}

// moved returns the table with the selected entry moved by a number of
// entries, down for a number above 0, as far as the first and the last.
func (c contents) moved(entries, page int) contents {
	c.row += entries
	return c.fitted(page)
}

// contentsPage returns how many entries the table shows at a time: the rows
// inside the frame. In a terminal that is too small for the program it is
// what the smallest one has room for.
func (d display) contentsPage() int {
	return textRowsOf(max(d.height, app.MinTerminalHeight))
}

// contentsBar tells whether the table has a scroll bar: while not every
// entry has a row.
func (d display) contentsBar() bool {
	return len(d.contents.entries) > d.contentsPage()
}

// contentsPressed returns the display after a key while the table is open.
// The arrows Up and Down, Page Up and Page Down, Home and End move the
// selection; Enter goes to the selected entry, and Escape and t close the
// table where the reader was. Every other key does nothing: the keys of the
// reader that are not the table's - q, c, F2, the letters that move the
// text - do not reach the reader under it.
func (d display) contentsPressed(key tea.Key) display {
	page := d.contentsPage()
	switch moveOf(key) {
	case moveLineUp:
		d.contents = d.contents.moved(-1, page)
	case moveLineDown:
		d.contents = d.contents.moved(1, page)
	case movePageUp:
		d.contents = d.contents.moved(-page, page)
	case movePageDown:
		d.contents = d.contents.moved(page, page)
	case moveHome:
		d.contents = d.contents.moved(-len(d.contents.entries), page)
	case moveEnd:
		d.contents = d.contents.moved(len(d.contents.entries), page)
	}

	switch known, _ := appKey(key); {
	case known == app.KeyEnter:
		return d.wentTo(d.contents.row)
	case known == app.KeyEscape, isContentsKey(key):
		d.contentsOpen = false
	}
	return d
}

// wentTo returns the display after an entry of the table was chosen: the
// table is closed and the reader shows the entry's first line at the top,
// also where the reader was in that entry already; an entry in the last
// screen of the book is shown on it, with the last position at the top
// (lastPageTop). The session counts it as a move and saves the place as
// after any other (app.Session.GoToEntry).
func (d display) wentTo(entry int) display {
	d = d.held(d.session.GoToEntry(entry))
	d.contentsOpen = false
	return d
}

// contentsWheeled returns the display after a turn of the mouse wheel while
// the table is open, wherever the mouse is: the selection moves by
// app.WheelLines entries, as in the library.
func (d display) contentsWheeled(button tea.MouseButton) display {
	switch button {
	case tea.MouseWheelUp:
		d.contents = d.contents.moved(-app.WheelLines, d.contentsPage())
	case tea.MouseWheelDown:
		d.contents = d.contents.moved(app.WheelLines, d.contentsPage())
	}
	return d
}

// contentsClicked returns the display after the left mouse button was
// pressed while the table is open, in column x of row y of the terminal. A
// click on an entry goes to it. On the scroll bar, a click on an arrow
// moves the selection by one entry and one beside the mark of the selected
// entry by a page towards the click, as in the library. The frame, the
// empty column inside it at each side and the empty rows below the last
// entry take no clicks.
func (d display) contentsClicked(x, y int) display {
	row, page := y-1, d.contentsPage()
	left, width := d.buffered()
	if x < left || x >= left+width || row < 0 || row >= page {
		return d
	}

	if d.contentsBar() && x == d.contentsBarColumn() {
		c := d.contents
		switch mark := 1 + thumbPosition(c.row, len(c.entries), page); {
		case row == 0:
			c = c.moved(-1, page)
		case row == page-1:
			c = c.moved(1, page)
		case row < mark:
			c = c.moved(-page, page)
		case row > mark:
			c = c.moved(page, page)
		}
		d.contents = c
		return d
	}

	if entry := d.contents.top + row; entry < len(d.contents.entries) {
		return d.wentTo(entry)
	}
	return d
}

// contentsTitle returns the title of the table: which entry is selected of
// how many, as the reader shows its place first.
func (d display) contentsTitle() string {
	return fmt.Sprintf("[%d/%d] %s", d.contents.row+1, len(d.contents.entries), app.KeyViewName(app.ViewContents))
}

// entryText returns the title of an entry as the table shows it in room
// cells: all of it, or its beginning and cutMark if it is wider. A control
// character in it is shown as a space (plain): the title is text of the
// book.
func entryText(title string, room int, cells ansi.Method) string {
	title = plain(title)
	if cells.StringWidth(title) <= room {
		return title
	}
	shown, _ := cut(title, room-cells.StringWidth(cutMark), cells)
	return shown + cutMark
}

// entryIndent returns how many cells an entry at a depth is indented: none
// at the top level, contentsIndent more for each level below it, and at
// most contentsMaxIndent.
func entryIndent(depth int) int {
	return min(max(depth-1, 0)*contentsIndent, contentsMaxIndent)
}

// drawContents draws the table over the whole screen: the frame, an entry
// in each row inside it, and the scroll bar in the last column of the rows
// if the table has one; an empty column at each side (buffered).
func (d display) drawContents(screen *canvas) {
	screen.fill(0, 0, d.width, d.height, lookTerminal)
	screen.window(0, 0, d.width, d.height, d.contentsTitle(), frameOnTop, false)

	c, page := d.contents, d.contentsPage()
	x, room := d.buffered()
	if d.contentsBar() {
		room--
	}
	for row := range page {
		entry := c.top + row
		if entry >= len(c.entries) {
			break
		}
		look := lookTerminal
		if entry == c.row {
			look = lookSelected
		}
		indent := entryIndent(c.entries[entry].Depth)
		screen.fill(x, 1+row, room, 1, look)
		screen.text(x+indent, 1+row, room-indent, entryText(c.entries[entry].Title, room-indent, screen.count), look)
	}

	if d.contentsBar() {
		screen.scrollBar(d.contentsBarColumn(), 1, page, true, c.row, len(c.entries))
	}
}

// contentsBarColumn returns the column of the scroll bar of the table: the
// last one of its rows, inside the empty column at the right.
func (d display) contentsBarColumn() int {
	x, width := d.buffered()
	return x + width - 1
}

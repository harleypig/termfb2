package tui

import (
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"
	"github.com/harleypig/termreader/internal/app"
	"github.com/harleypig/termreader/internal/common"
)

// The library: the list of the books the program knows, as a table that
// fills the terminal, with a line under it for the whole text of the
// selected cell or for a message. F2 opens it over the reader.
//
// What the list holds, its filter and its order are the session's: the
// display asks for the text of a cell and tells the session what the user
// did (app.Session). The selected cell and the part of the table that is on
// the screen are kept here.
//
//	╔Book list [le]════════════════════════════════╗
//	║#│Author          │Title                    │▲║  the names of the columns
//	║─┼────────────────┼─────────────────────────┼░║
//	║1│Bronte, Charlott│Villette                 │■║  the books, numbered
//	║2│Dickens, Charles│Bleak House              │░║
//	║ ...                                         ░║
//	║                                             ▼║
//	║◄■░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░► ║  where the selected column is
//	║Bronte, Charlotte                             ║  the selected cell, in full
//	╚══════════════════════════════════════════════╝
//
// A scroll bar is there only while there is something to scroll: the one of
// the rows while not every book has a row on the screen, the one of the
// columns while not every column is on it in full (tableLayout). Without a
// bar the table has its row or its column for itself.
//
// The table is drawn here and not with a table of a library: it is the
// table the program always had, cell for cell, and the terminal tests hold
// it to that.

// libraryColumns are the columns of the table: what the application says
// they are (app.LibraryColumns).
var libraryColumns = app.LibraryColumns()

// library is what the library shows, apart from the books themselves.
type library struct {
	// title is the title of the window; the filter is in it.
	title string
	// books is the number of books in the list: the rows of the table.
	books int

	// row and col are the selected cell, from 0; row is -1 if the list is
	// empty.
	row, col int
	// file is the FilePath of the book of the selected row when it was
	// selected, so that failed can select that book again wherever the
	// list has it then.
	file string
	// top is the first row that is on the screen and left the first column.
	top, left int

	// sortColumn is the column whose name has the mark of the order the list
	// is sorted in, and sortOrder that order; -1 and app.SortNone if no
	// column has a mark. The mark is the table's: the session says what it
	// is when the library opens, and F4 turns it on from there.
	sortColumn int
	sortOrder  app.SortOrder

	// status is the text of the line under the table: the text of the
	// selected cell, or a message.
	status string

	// marks tells whether the numbers of the rows have a cell in front of
	// them for markGone: whether the file of a book of the library is gone
	// (app.LibraryList.Gone).
	marks bool
}

// The rows at the top of the table that never show a book: the names of the
// columns and the line under them.
const tableHeaderRows = 2

// tableLayout is the size of the table and the scroll bars it has.
type tableLayout struct {
	// width and height are the size of the table, with its scroll bars.
	width, height int
	// rowsBar tells whether the table has the scroll bar of the rows, in its
	// last column, and colsBar whether it has the one of the columns, in its
	// last row.
	rowsBar, colsBar bool
}

// columnsWidth returns the number of cells of the table from its left edge
// that are not the scroll bar of the rows: the room of the numbers of the
// rows and the columns, and the length of the scroll bar of the columns.
func (t tableLayout) columnsWidth() int {
	if t.rowsBar {
		return t.width - 1
	}
	return t.width
}

// rowsHeight returns the number of rows of the table that are not the scroll
// bar of the columns: the length of the scroll bar of the rows.
func (t tableLayout) rowsHeight() int {
	if t.colsBar {
		return t.height - 1
	}
	return t.height
}

// layout returns the size of the table and which scroll bars it needs: the
// one of the columns if they do not all fit, the one of the rows if the
// books do not. A bar takes room from the other direction, so the one of the
// rows can make the columns need theirs; the one of the columns makes a page
// shorter, which can only add to the books that need the bar of the rows.
func (d display) layout() tableLayout {
	t := tableLayout{width: d.tableWidth(), height: d.tableHeight()}
	t.colsBar = !d.library.columnsFit(t.width)
	t.rowsBar = d.library.books > d.pageWith(t.colsBar)
	if t.rowsBar && !t.colsBar {
		t.colsBar = !d.library.columnsFit(t.width - 1)
	}
	return t
}

// libraryPage returns the number of books the table shows at a time: the
// rows of the terminal without the frame, the line under the table, the
// rows of the table that show no book and the scroll bar of the columns if
// there is one. In a terminal that is too small for the program it is what
// the smallest one has room for.
func (d display) libraryPage() int {
	return d.pageWith(d.layout().colsBar)
}

// pageWith returns the number of books the table shows at a time with the
// scroll bar of the columns or without it.
func (d display) pageWith(colsBar bool) int {
	page := max(d.height, app.MinTerminalHeight) - 2 - 1 - tableHeaderRows
	if colsBar {
		page--
	}
	return page
}

// tableWidth returns the width of the table: the terminal without the
// frame.
func (d display) tableWidth() int {
	return d.width - 2
}

// tableHeight returns the height of the table, with the rows that show no
// book.
func (d display) tableHeight() int {
	return d.height - 2 - 1
}

// fittedSideways returns the library with the columns on the screen that a
// table laid out as t shows. Without a scroll bar of the columns that is
// all of them from the first: a table that was moved sideways in a narrower
// terminal shows all of its columns in one that is wide enough for them.
// With one, the selected column stays in full as colMoved put it, also when
// the scroll bar of the rows has come since and taken a cell, after a resize
// or a change of the filter.
func (l library) fittedSideways(t tableLayout) library {
	if !t.colsBar {
		l.left = 0
		return l
	}
	return l.colMoved(l.col, t.columnsWidth())
}

// statusWidth returns the width of the line under the table.
func (d display) statusWidth() int {
	return d.width - 2
}

// numberWidth returns the width of the numbers of the rows, which are in
// front of the first column: that of the largest one, and a cell for the
// mark of a book whose file is gone if the library has one.
func (l library) numberWidth() int {
	width := len(strconv.Itoa(l.books))
	if l.marks {
		width++
	}
	return width
}

// openLibrary returns the display with the library opened over the reader,
// as the session has it now: its first cell is selected, whatever was
// selected the last time, and its filter and its order are the ones it was
// left with.
func (d display) openLibrary() display {
	list := d.session.LibraryList()

	d.libraryOpen = true
	d.library = library{sortColumn: list.SortColumn, sortOrder: list.SortOrder}
	return d.listChanged(list)
}

// listChanged returns the display after the list of the library has changed:
// list is the list as the session returned it. The table has that many
// rows, a row is selected whenever there is one, and the line under the
// table shows the cell that is selected then.
func (d display) listChanged(list app.LibraryList) display {
	d.library.title = list.Title
	d.library.books = list.Books
	d.library.marks = list.Gone
	d.library = d.library.fitted(d.libraryPage())
	return d.cellShown()
}

// fitted returns the library with the selected row and the first row on the
// screen as a table that shows page rows needs them (app.LibraryRows): after
// the list has changed, and after the table has got another height.
func (l library) fitted(page int) library {
	l.row, l.top = app.LibraryRows(l.row, l.top, l.books, page)
	return l
}

// cellShown returns the display with the text of the selected cell in the
// line under the table.
func (d display) cellShown() display {
	d.library.status = d.session.LibraryStatus(d.library.row, d.library.col)
	d.library.file = ""
	if d.library.row >= 0 {
		d.library.file, _ = d.session.LibraryCell(d.library.row, filePathColumn)
	}
	return d
}

// filePathColumn is the column of the table that shows the FilePath of a
// book: what tells the books of the library apart.
var filePathColumn = slices.IndexFunc(libraryColumns, func(c app.LibraryColumn) bool {
	return c.Field == common.FIELD_FILEPATH
})

// failed returns the display with the reason why something could not be
// done in the line under the table. The line shows only the beginning of a
// text that is wider than it, so the message is made for its width
// (app.StatusText).
//
// A book that failed to open may have turned out to be gone, which can give
// the numbers of the rows the cell for its mark. The rows may have moved
// too (listMoved).
func (d display) failed(err error) display {
	d.library.status = app.StatusText(err, d.statusWidth())
	return d.listMoved(d.session.LibraryList(), false)
}

// saveFallenDue returns the display after the timer of the save while
// reading has ended: the session saves the place in the book if that is
// due. A timer started before the library was shown can end while it is,
// and the save then moves the open book in a list sorted by Done when the
// save at F2 failed (listMoved).
func (d display) saveFallenDue() display {
	if !d.libraryOpen {
		d.session.SaveIfDue()
		return d
	}

	cell := d.library.status == d.session.LibraryStatus(d.library.row, d.library.col)
	d.session.SaveIfDue()
	return d.listMoved(d.session.LibraryList(), cell)
}

// listMoved returns the display after the rows of the list may have moved
// while it was shown, the user doing nothing for it: the save of a book, or
// the look at the files that ended after the list was drawn, changes the
// order of a list sorted by Done. list is the list as the session returned
// it. The book that was selected stays selected, wherever the list has it
// now (reselected), so that Delete asks about the book the user selected.
// cell tells whether the line under the table showed the selected cell: it
// shows it again then, as it is now; a message there stays.
//
// A filter or an order the user asks for is the user's own change, and
// keeps the row (listChanged).
func (d display) listMoved(list app.LibraryList, cell bool) display {
	d.library.title = list.Title
	d.library.books = list.Books
	d.library.marks = list.Gone
	d.library = d.library.reselected(d.session).fitted(d.libraryPage())
	if cell {
		return d.cellShown()
	}
	return d
}

// reselected returns the library with the row selected that has the book
// of l.file, wherever the list has it now; as it is if no row has it.
func (l library) reselected(session *app.Session) library {
	if l.file == "" {
		return l
	}
	if file, _ := session.LibraryCell(l.row, filePathColumn); file == l.file {
		return l
	}

	for row := range l.books {
		if file, _ := session.LibraryCell(row, filePathColumn); file == l.file {
			l.row = row
			break
		}
	}
	return l
}

// libraryPressed returns the display after a key in the library.
//
// The arrows move the selected cell, Page Up and Page Down by a page of
// rows, Home and End to the first and the last column, Ctrl+Home and
// Ctrl+End to the first and the last row. Delete asks whether to remove the
// book of the selected row, and F4 sorts by the selected column. Every
// other key is the session's: what is typed is the filter, Enter opens the
// book of the selected row, Escape and F2 close the library.
func (d display) libraryPressed(key tea.Key) display {
	t := d.layout()
	d.library = d.library.fittedSideways(t)
	page, width := d.pageWith(t.colsBar), t.columnsWidth()

	if rows := libraryRowEnd(key); rows != 0 {
		before := d.library
		d.library = d.library.rowMoved(rows*d.library.books, page)
		return d.selectionMoved(before)
	}

	if m := moveOf(key); m != moveNone {
		before := d.library
		switch m {
		case moveLineUp:
			d.library = d.library.rowMoved(-1, page)
		case moveLineDown:
			d.library = d.library.rowMoved(1, page)
		case movePageUp:
			d.library = d.library.rowMoved(-page, page)
		case movePageDown:
			d.library = d.library.rowMoved(page, page)
		case moveLeft:
			if d.library.col > 0 {
				d.library = d.library.colMoved(d.library.col-1, width)
			}
		case moveRight:
			if d.library.col < len(libraryColumns)-1 {
				d.library = d.library.colMoved(d.library.col+1, width)
			}
		case moveHome:
			// all the way back, also if the first column is selected already
			d.library.left = 0
			d.library = d.library.colMoved(0, width)
		case moveEnd:
			d.library = d.library.colMoved(len(libraryColumns)-1, width)
		}
		return d.selectionMoved(before)
	}

	if held := heldWith(key); held == 0 {
		switch key.Code {
		case tea.KeyDelete, tea.KeyKpDelete:
			return d.askRemove()
		case tea.KeyF4:
			return d.sortedBy(d.library.col)
		}
	}

	known, text := appKey(key)
	if known == app.KeyChar {
		return d.libraryTyped(text)
	}
	return d.libraryKey(known, 0)
}

// libraryWheeled returns the display after a turn of the mouse wheel in the
// library, wherever the mouse is: the selected row moves by app.WheelLines
// rows, as the text of the reader does.
func (d display) libraryWheeled(button tea.MouseButton) display {
	before := d.library
	switch button {
	case tea.MouseWheelUp:
		d.library = d.library.rowMoved(-app.WheelLines, d.libraryPage())
	case tea.MouseWheelDown:
		d.library = d.library.rowMoved(app.WheelLines, d.libraryPage())
	}
	return d.selectionMoved(before)
}

// selectionMoved returns the display after the selected cell may have
// moved: before is the library as it was. A cell that is selected now and
// was not before is shown in the line under the table. A key that moved
// nothing leaves the line as it is, also if it has a message.
func (d display) selectionMoved(before library) display {
	if d.library.row != before.row || d.library.col != before.col {
		return d.cellShown()
	}
	return d
}

// libraryTyped returns the display after a text was typed in the library:
// every character of it is added to the filter, as plain leaves it: a soft
// hyphen typed as a key is left out, as a pasted one is.
func (d display) libraryTyped(text string) display {
	for _, char := range plain(text) {
		d = d.libraryKey(app.KeyChar, char)
	}
	return d
}

// libraryKey returns the display after a key of the library that the
// session gives a meaning (app.Session.LibraryKey): it is told the key and
// the selected row, and what it answers is shown.
func (d display) libraryKey(key app.Key, char rune) display {
	// a book that is opened is formatted for the width of the reader
	result := d.session.LibraryKey(key, char, d.library.row, textWidth(d.width))

	if result.Book != nil {
		d.book = readerOf(*result.Book)
	}
	if result.Err != nil {
		// the library stays open to show it
		d = d.failed(result.Err)
	}
	switch result.Action {
	case app.LibraryKeyFilterChanged:
		return d.listChanged(result.List)
	case app.LibraryKeyClose:
		d.libraryOpen = false
	}
	return d
}

// sortedBy returns the display after the list was sorted by a column: in
// ascending order the first time, in descending order the second time, and
// the third time in the order it has without that, with no mark. The mark of
// another column is gone.
func (d display) sortedBy(col int) display {
	if col < 0 || col >= len(libraryColumns) {
		return d
	}

	order := app.SortAsc
	if d.library.sortColumn == col {
		switch d.library.sortOrder {
		case app.SortAsc:
			order = app.SortDesc
		case app.SortDesc:
			order = app.SortNone
		}
	}
	d.library.sortColumn, d.library.sortOrder = col, order
	if order == app.SortNone {
		d.library.sortColumn = -1
	}

	return d.listChanged(d.session.SortLibrary(col, order))
}

// askRemove returns the display after Delete: with the question whether to
// remove the book of the selected row, or with the reason why it cannot be
// removed in the line under the table. In an empty list nothing happens.
func (d display) askRemove() display {
	if d.library.row < 0 {
		return d
	}

	_, ask, err := d.session.AskRemoveBook(d.library.row)
	if err != nil {
		d = d.failed(err)
	}
	if ask {
		d.asking = true
		d.question = question{}
	}
	return d
}

// rowMoved returns the library with the selected row moved by a number of
// rows, down for a number above 0. The selection stops at the first and at
// the last row, and the table is scrolled no further than it takes to show
// the selected row.
func (l library) rowMoved(rows, page int) library {
	if l.row < 0 {
		return l
	}
	l.row = min(max(l.row+rows, 0), l.books-1)
	return l.fitted(page)
}

// colMoved returns the library with the cell of column col selected, or of
// the first or last column if there is no such column, in a table that has
// width cells for the numbers of the rows and the columns. The table is scrolled sideways if the column is not on
// the screen in full, as far as it can be: the last column is wider than
// most terminals.
func (l library) colMoved(col, width int) library {
	l.col = min(max(col, 0), len(libraryColumns)-1)
	if l.colVisible(l.col, width) {
		return l
	}
	if l.col < l.left {
		l.left = l.col
		return l
	}

	// The selected column becomes the last one on the screen: as many
	// columns before it as fit are shown with it, each with the line after
	// it.
	room := l.columnsRoom(width) - libraryColumns[l.col].Width
	first := l.col
	for first > 0 && libraryColumns[first-1].Width+1 <= room {
		first--
		room -= libraryColumns[first].Width + 1
	}
	l.left = first

	return l
}

// columnsRoom returns the number of cells a table that has width cells for
// the numbers of the rows and the columns has for its columns: without the
// numbers of the rows and the line after them.
func (l library) columnsRoom(width int) int {
	return width - l.numberWidth() - 1
}

// columnsFit tells whether every column is on the screen in full, with the
// lines between them, in a table that has width cells for the numbers of
// the rows and the columns.
func (l library) columnsFit(width int) bool {
	need := len(libraryColumns) - 1
	for _, column := range libraryColumns {
		need += column.Width
	}
	return need <= l.columnsRoom(width)
}

// colVisible tells whether a column is on the screen in full, in a table
// that has width cells for the numbers of the rows and the columns: the
// columns before it on the screen, and the line after each, leave room for
// it.
func (l library) colVisible(col, width int) bool {
	if col < l.left {
		return false
	}

	room := l.columnsRoom(width)
	for i := l.left; i < len(libraryColumns); i++ {
		if i == col {
			return libraryColumns[i].Width <= room
		}
		room -= libraryColumns[i].Width + 1
	}
	return false
}

// libraryClicked returns the display after the left mouse button was
// pressed in the library, in column x of row y of the terminal.
//
// A click on a cell selects it, one on the number of a row that row. A
// click on the name of a column sorts by it, as F4 does. In a scroll bar a
// click on an arrow moves the selection by one, and one beside the mark of
// the selected row moves it by a page towards the click. Everything around
// the table - the frame, the line under it - takes no clicks. Where a scroll
// bar is not drawn the table is, and a click there is one in the table.
func (d display) libraryClicked(x, y int) display {
	// the table is inside the frame, from its top left corner on
	x, y = x-1, y-1
	t := d.layout()
	if x < 0 || y < 0 || x >= t.width || y >= t.height {
		return d
	}

	d.library = d.library.fittedSideways(t)
	l := d.library
	page, width := d.pageWith(t.colsBar), t.columnsWidth()
	before := l
	bar, bottom := t.width-1, t.height-1

	switch {
	case t.rowsBar && t.colsBar && x == bar && y == bottom:
		// the corner between the two scroll bars: the last cell of the table
		if l.books > 0 {
			l = l.rowMoved(l.books, page).colMoved(len(libraryColumns)-1, width)
		}

	case t.colsBar && y == bottom:
		// the scroll bar of the columns: the mark is one cell after the arrow
		length := t.columnsWidth()
		switch mark := 1 + thumbPosition(l.col, len(libraryColumns), length); {
		case x == 0, x < length-1 && x < mark:
			l = l.colMoved(l.col-1, width)
		case x == length-1, x > mark:
			l = l.colMoved(l.col+1, width)
		}

	case t.rowsBar && x == bar:
		// the scroll bar of the rows
		length := t.rowsHeight()
		switch mark := 1 + thumbPosition(l.row, l.books, length); {
		case y == 0:
			l = l.rowMoved(-1, page)
		case y == length-1:
			l = l.rowMoved(1, page)
		case y < mark:
			l = l.rowMoved(-page, page)
		case y > mark:
			l = l.rowMoved(page, page)
		}

	case y < tableHeaderRows:
		// the names of the columns and the line under them
		if col := l.colAt(x, width); col >= 0 {
			return d.sortedBy(col)
		}

	default:
		row := l.top + y - tableHeaderRows
		if row >= l.books {
			break
		}
		l.row = row
		if col := l.colAt(x, width); col >= 0 {
			l = l.colMoved(col, width)
		}
	}

	d.library = l
	return d.selectionMoved(before)
}

// colAt returns the column that is at cell x of a table that has width
// cells for the numbers of the rows and the columns, from its left edge; -1
// for the numbers of the rows. What is right of the last column belongs to
// it.
func (l library) colAt(x, width int) int {
	at := l.numberWidth() + 1
	if x < at {
		return -1
	}

	for col := l.left; col < len(libraryColumns)-1; col++ {
		at += libraryColumns[col].Width
		// The line between two columns belongs to the one after it, but for
		// a line in the last cell: no cell of the next column is on the
		// screen, and a click would select a column nothing shows.
		if x < at || x == at && at+1 >= width {
			return col
		}
		at++
	}
	return len(libraryColumns) - 1
}

// thumbPosition returns where in a scroll bar the mark of the selected item
// is: the number of cells between the first arrow and the mark, for item
// number item of count items in a bar that is length cells long with its
// two arrows. It is -1 if nothing is selected.
func thumbPosition(item, count, length int) int {
	length -= 2
	switch {
	case item < 0:
		return -1
	case item >= count-1:
		return length - 1
	case length < 4:
		return 0
	}
	return int(float32(item) / float32(count-1) * float32(length-1))
}

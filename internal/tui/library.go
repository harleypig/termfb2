package tui

import (
	"strconv"

	tea "charm.land/bubbletea/v2"
	"github.com/harleypig/termreader/internal/app"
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

// The rows of the table that never show a book: the names of the columns,
// the line under them, and the scroll bar at the bottom.
const tableFixedRows = 3

// libraryPage returns the number of books the table shows at a time: the
// rows of the terminal without the frame, the line under the table and the
// rows of the table that show no book. In a terminal that is too small for
// the program it is what the smallest one has room for.
func (d display) libraryPage() int {
	return max(d.height, app.MinTerminalHeight) - 2 - 1 - tableFixedRows
}

// tableWidth returns the width of the table: the terminal without the
// frame. Its last column is the scroll bar.
func (d display) tableWidth() int {
	return d.width - 2
}

// tableHeight returns the height of the table, with the rows that show no
// book.
func (d display) tableHeight() int {
	return d.height - 2 - 1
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
	return d
}

// failed returns the display with the reason why something could not be
// done in the line under the table. The line shows only the beginning of a
// text that is wider than it, so the message is made for its width
// (app.StatusText).
//
// A book that failed to open may have turned out to be gone, which can give
// the numbers of the rows the cell for its mark.
func (d display) failed(err error) display {
	d.library.status = app.StatusText(err, d.statusWidth())
	d.library.marks = d.session.LibraryList().Gone
	return d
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
	page := d.libraryPage()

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
				d.library = d.library.colMoved(d.library.col-1, d.tableWidth())
			}
		case moveRight:
			if d.library.col < len(libraryColumns)-1 {
				d.library = d.library.colMoved(d.library.col+1, d.tableWidth())
			}
		case moveHome:
			// all the way back, also if the first column is selected already
			d.library.left = 0
			d.library = d.library.colMoved(0, d.tableWidth())
		case moveEnd:
			d.library = d.library.colMoved(len(libraryColumns)-1, d.tableWidth())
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
// every character of it is added to the filter.
func (d display) libraryTyped(text string) display {
	for _, char := range text {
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
// the first or last column if there is no such column, in a table that is
// width cells wide. The table is scrolled sideways if the column is not on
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
	// columns before it as fit are shown with it.
	room := l.columnsRoom(width) - libraryColumns[l.col].Width
	first := l.col
	for first > 0 && libraryColumns[first-1].Width <= room {
		first--
		room -= libraryColumns[first].Width
	}
	l.left = first

	return l
}

// columnsRoom returns the number of cells a table that is width cells wide
// has for its columns: without the numbers of the rows, the line after them
// and the scroll bar.
func (l library) columnsRoom(width int) int {
	return width - 1 - l.numberWidth() - 1
}

// colVisible tells whether a column is on the screen in full, in a table
// that is width cells wide.
func (l library) colVisible(col, width int) bool {
	if col < l.left {
		return false
	}

	room := l.columnsRoom(width)
	for i := l.left; i < len(libraryColumns); i++ {
		if i == col {
			return libraryColumns[i].Width <= room
		}
		room -= libraryColumns[i].Width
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
// the table - the frame, the line under it - takes no clicks.
func (d display) libraryClicked(x, y int) display {
	// the table is inside the frame, from its top left corner on
	x, y = x-1, y-1
	width, height := d.tableWidth(), d.tableHeight()
	if x < 0 || y < 0 || x >= width || y >= height {
		return d
	}

	l := d.library
	page := d.libraryPage()
	before := l
	bar, bottom := width-1, height-1

	switch {
	case x == bar && y == bottom:
		// the corner between the two scroll bars: the last cell of the table
		if l.books > 0 {
			l = l.rowMoved(l.books, page).colMoved(len(libraryColumns)-1, width)
		}

	case y == bottom:
		// the scroll bar of the columns: the mark is one cell after the arrow
		switch mark := 1 + thumbPosition(l.col, len(libraryColumns), width-1); {
		case x == 0, x < bar-1 && x < mark:
			l = l.colMoved(l.col-1, width)
		case x == bar-1, x > mark:
			l = l.colMoved(l.col+1, width)
		}

	case x == bar:
		// the scroll bar of the rows
		switch mark := 1 + thumbPosition(l.row, l.books, height-1); {
		case y == 0:
			l = l.rowMoved(-1, page)
		case y == bottom-1:
			l = l.rowMoved(1, page)
		case y < mark:
			l = l.rowMoved(-page, page)
		case y > mark:
			l = l.rowMoved(page, page)
		}

	case y < tableFixedRows-1:
		// the names of the columns and the line under them
		if col := l.colAt(x); col >= 0 {
			return d.sortedBy(col)
		}

	default:
		row := l.top + y - (tableFixedRows - 1)
		if row >= l.books {
			break
		}
		l.row = row
		if col := l.colAt(x); col >= 0 {
			l = l.colMoved(col, width)
		}
	}

	d.library = l
	return d.selectionMoved(before)
}

// colAt returns the column that is at cell x of the table, from its left
// edge; -1 for the numbers of the rows. What is right of the last column
// belongs to it.
func (l library) colAt(x int) int {
	at := l.numberWidth() + 1
	if x < at {
		return -1
	}

	for col := l.left; col < len(libraryColumns)-1; col++ {
		at += libraryColumns[col].Width
		if x < at {
			return col
		}
		// the line between two columns belongs to the one after it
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

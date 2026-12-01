package tui

import (
	"strconv"

	ui "github.com/VladimirMarkelov/clui"
	"github.com/harleypig/termfb2/internal/app"
)

// Text that does not come from the program - a title, an author, the name
// of a file, the filter the user types - on its way to clui (issue #93).
//
// clui reads a text it draws for colour tags, such as "<c:red>", and the
// program takes them out of its way (see plain.go of the app package). That
// is done here, where a text is handed to clui, and nowhere before: the
// program keeps and measures every text as it is.
//
// A text that does not fit into its place has to be cut before that, by the
// program and not by clui. The place has the size of the terminal, which
// changes, so the titles of the two large windows and the bottom line of the
// library are kept as they are meant (ControlList), and what the widgets
// hold is made of them every time the window is drawn: clui draws the
// controls of a window in their order and the title bar after them, and a
// painter that comes first sets what the others show. They are made when
// they are set as well; only following the terminal to another size is left
// to the painters.

// titleWidth returns the number of characters the title bar of a window has
// room for, as clui v1.2.1 works it out (Window.drawTitle): the width of the
// window without its corners and without the buttons of the title bar.
func titleWidth(window *ui.Window) int {
	width, _ := window.Size()
	width -= 2

	buttons := window.TitleButtons()
	left := 0
	if buttons&ui.ButtonMaximize != 0 {
		left++
	}
	if buttons&ui.ButtonBottom != 0 {
		left++
	}
	if left > 0 {
		width -= left + 3
	}
	if buttons&ui.ButtonClose != 0 {
		width -= 3
	}

	return width
}

// fitWindowTitle gives a window the title it shows for a title that is
// meant as it is, at the size the window has now.
func fitWindowTitle(window *ui.Window, title string) {
	window.SetTitle(app.PlainTitle(title, titleWidth(window)))
}

// setReaderTitle sets the title of the reader window.
func setReaderTitle(controls *ControlList, title string) {
	controls.readerTitle = title
	fitWindowTitle(controls.mainWindow, title)
}

// setLibraryTitle sets the title of the library dialog.
func setLibraryTitle(controls *ControlList, title string) {
	controls.libraryTitle = title
	fitWindowTitle(controls.bookListWindow, title)
}

// fitLibraryStatus gives the bottom line of the library what it shows of its
// text at the width it has now: the beginning, if the text is wider.
func fitLibraryStatus(controls *ControlList) {
	if controls.bookInfoDetail == nil {
		return
	}
	width, _ := controls.bookInfoDetail.Size()
	controls.bookInfoDetail.SetTitle(app.PlainFit(controls.libraryStatus, width, ui.AlignLeft))
}

// setLibraryStatus sets the text of the bottom line of the library.
func setLibraryStatus(controls *ControlList, text string) {
	controls.libraryStatus = text
	fitLibraryStatus(controls)
}

// cellWidth returns the number of characters of a cell of a column that the
// table draws, as clui v1.2.1 works it out (TableView.drawCells): the width
// of the column, or what is left of the table for the last column on the
// screen. In front of the columns that are on the screen there are the
// numbers of the rows and a line; between two columns there is a line; the
// last cell of the table belongs to its scroll bar.
func cellWidth(table *ui.TableView, col int) int {
	columns := table.Columns()
	if col < 0 || col >= len(columns) {
		return 0
	}
	width, _ := table.Size()
	end := width - 1

	at := 0
	if table.ShowRowNumber() {
		at = len(strconv.Itoa(table.RowCount()))
		if table.ShowLines() {
			at++
		}
	}
	first, _, _, _ := table.VisibleArea()
	for c := first; c < col; c++ {
		at += columns[c].Width
		if table.ShowLines() && at < end && c < len(columns)-1 {
			at++
		}
	}

	return max(min(columns[col].Width, end-at), 0)
}

// libraryCell returns the text of a cell of the library table as clui must
// be given it: what fits into the cell, with the alignment of its column.
func libraryCell(table *ui.TableView, col int, alignment ui.Align, text string) string {
	return app.PlainFit(text, cellWidth(table, col), alignment)
}

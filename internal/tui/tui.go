package tui

import (
	"errors"
	"fmt"
	"strings"

	ui "github.com/VladimirMarkelov/clui"
	"github.com/harleypig/termfb2/internal/app"
	"github.com/harleypig/termfb2/internal/common"
	cf "github.com/harleypig/termfb2/internal/config"
	term "github.com/nsf/termbox-go"
)

// ControlList is a list of all UI widgets that are managed by
// the application
type ControlList struct {
	// The very main Window widget
	mainWindow *ui.Window
	// The widget to display a book text
	reader *ui.TextReader
	// The book library - used only if book library is ON (default is ON)
	bookListWindow *ui.Window
	// The TableView widget that shows book library
	bookTable *ui.TableView
	// The bottom widget to display full text of the currently selected
	// table cell
	bookInfoDetail *ui.Label

	// Widgets for delete book confirmation dialog
	// used only in case of book library is ON
	askWindow *ui.Window
	askLabel  *ui.Label
	askRemove *ui.Button
	askCancel *ui.Button
	// The row and the title of the book the confirmation dialog asks about
	askRow   int
	askTitle string

	// The titles of the reader window and of the library dialog and the text
	// of the bottom line of the library, as they are meant. What the widgets
	// hold is made of them for the size the widgets have (see plain.go).
	readerTitle, libraryTitle, libraryStatus string

	// Failures to add a book to the library when it was opened, and to save
	// the progress of a book that was replaced by another one from the
	// library. Nothing can be printed while the UI is active, so they are
	// kept until Run returns.
	saveErrors []error
}

// fixWindow takes away what clui v1.2.1 lets a user do to every window but
// what a window of this program was never meant for (issue #65): it leaves
// only the given buttons in the title bar and switches off resizing and
// moving. Without the maximize button and without being sizable the window
// also ignores Ctrl+W Ctrl+M, Ctrl+S with arrows and dragging its border;
// without being movable it ignores Ctrl+P with arrows and dragging its title.
func fixWindow(window *ui.Window, buttons ui.ViewButton) {
	window.SetTitleButtons(buttons)
	window.SetSizable(false)
	window.SetMovable(false)
}

// refuseClose is the OnClose callback of the reader window: the window is
// never closed. clui would remove it and go on running with an empty screen,
// because the hidden confirmation dialog is still a window. The program ends
// with Ctrl+Q Ctrl+Q only; a close command that reaches the reader - a second
// "close the dialog" event that arrives after the library is already gone, or
// Ctrl+W Ctrl+C if the reader did not take the Ctrl+W back (see
// cancelKeyPrefix) - does nothing.
func refuseClose(ui.Event) bool {
	return false
}

// readerControl is the reader widget as the main window sees it. It adds to
// clui's TextReader what cannot be attached to it with a callback:
//
//   - The mouse wheel scrolls the text. The widget itself handles only the
//     left button.
//   - A move of the mouse with the left button held is not a click. The
//     widget takes every such report of the terminal as one more click and
//     turns a page for each; and a window that cannot be moved passes on the
//     drags that start on its frame as well.
//   - It stays active. It is the only control of its window, and an inactive
//     reader ignores all keys. clui makes the controls of a window inactive
//     when the window is clicked where no control is, and for a window that
//     cannot be moved or resized that includes its frame.
//   - After every key but Escape, afterKey is called (see cancelKeyPrefix).
//     The reader is the first to get the keys of its window.
type readerControl struct {
	*ui.TextReader
	afterKey func()
}

// SetActive keeps the reader active whatever is asked for.
func (r *readerControl) SetActive(bool) {
	r.TextReader.SetActive(true)
}

// ProcessEvent handles the mouse wheel, drops the moves of the mouse and
// leaves everything else to the widget.
func (r *readerControl) ProcessEvent(ev ui.Event) bool {
	if ev.Type == ui.EventMouse {
		if lines, isWheel := wheelLines(ev.Key); isWheel {
			if top := app.ScrollTarget(r.TopLine(), lines, r.LineCount()); top != r.TopLine() {
				r.SetTopLine(top)
			}
			return true
		}
		if ev.Mod&term.ModMotion != 0 {
			return true
		}
	}

	handled := r.TextReader.ProcessEvent(ev)
	// Not for Escape: that is the key cancelKeyPrefix sends.
	if ev.Type == ui.EventKey && ev.Key != term.KeyEsc && r.afterKey != nil {
		r.afterKey()
	}
	return handled
}

// tableControl is the library table as its window sees it: a TableView that
// stays active. It is the only control of the library that takes keys, and
// without the focus it ignores them: Delete and the sort keys do nothing and
// the first arrow key only brings the focus back. clui takes the focus away
// on a click on the status line below the table, and on a click on the frame
// of a window that cannot be moved or resized.
//
// The calls of ui.ActivateControl for the TableView itself do not find it in
// the window any more and change nothing; they are not needed.
type tableControl struct {
	*ui.TableView
}

// SetActive keeps the table active whatever is asked for.
func (t *tableControl) SetActive(bool) {
	t.TableView.SetActive(true)
}

// cancelKeyPrefix makes clui forget a prefix key (Ctrl+Q, Ctrl+W, Ctrl+S or
// Ctrl+P) that was pressed before the key that is being handled now. The
// reader calls it for every key it gets, so in the reader a prefix key is
// forgotten with the next key, whatever that is. The only two-key command
// left there is Ctrl+Q Ctrl+Q: clui never passes a prefix key on, so the
// second Ctrl+Q does not come here.
//
// This is for two things clui v1.2.1 does (Composer.processKey):
//
//   - A key that follows a prefix key and is not a command of it is sent to
//     the window twice: once as every key is, and once more after the prefix
//     is found to have no command for it (the second time without its
//     character, so letters were not affected). Down after a single Ctrl+Q
//     moved two lines.
//   - A prefix key stays in force after a command or an arrow key, for the
//     command to be repeated. After Ctrl+W Ctrl+C or Ctrl+S Left the next
//     Ctrl+Q only ended that, and the program needed Ctrl+Q three times.
//
// The application is not told about a prefix key, and it cannot tell the
// second event of a key from a pressed key. But the key itself is passed on
// before clui looks at the prefix, and an Escape key event is what makes clui
// forget a prefix. So an Escape is sent while the key is handled; clui then
// finds no prefix, sends nothing twice and runs no window command.
//
// If no prefix key was pressed, the Escape goes to the window on top like a
// pressed key. That is the reader window, as only the window on top gets
// keys, and Escape does nothing there. No key is dropped by this.
func cancelKeyPrefix() {
	ui.ProcessEvent(ui.Event{Type: ui.EventKey, Key: term.KeyEsc})
}

// createView creates the main Window - a book reader view
func createView(controls *ControlList, conf *cf.Config) {
	controls.readerTitle = "TermFB2"
	controls.mainWindow = ui.AddWindow(0, 0, 12, 7, controls.readerTitle)
	controls.mainWindow.SetPack(ui.Vertical)
	// the reader fills the terminal: no buttons, no resizing, no moving, and
	// it cannot be closed
	fixWindow(controls.mainWindow, ui.ButtonDefault)
	controls.mainWindow.OnClose(refuseClose)

	controls.mainWindow.OnKeyDown(func(ev ui.Event, data any) bool {
		if ev.Key == term.KeyF2 && conf.UseDb {
			createBookListDialog(controls, conf)
			return true
		}
		return false
	}, nil)
	// the widget is put into the window as a readerControl; what
	// CreateTextReader does with a parent is done here for it
	controls.reader = ui.CreateTextReader(nil, minWidth, minHeight, 1)
	controls.reader.SetParent(controls.mainWindow)
	reader := &readerControl{TextReader: controls.reader, afterKey: cancelKeyPrefix}
	controls.mainWindow.AddChild(reader)
	// The colours of the configuration are for the text only; a colour that
	// is not configured, and everything around the text, is in the
	// terminal's own colours.
	useTerminalColours(controls.mainWindow)
	// the title is cut for the width the window has when it is drawn
	controls.mainWindow.AddChild(newPainter(func() {
		fitWindowTitle(controls.mainWindow, controls.readerTitle)
	}))
	controls.reader.SetTextColor(orTerminal(colourAttribute(conf.TextColor)))
	controls.reader.SetBackColor(orTerminal(colourAttribute(conf.BackColor)))
	ui.ActivateControl(controls.mainWindow, reader)
	controls.mainWindow.SetMaximized(true)
	controls.mainWindow.SetModal(true)
}

// Opens a book of the book library.
// If the book cannot be read, the current book stays open and the error is
// returned.
func loadBook(controls *ControlList, conf *cf.Config, b common.BookRecord) error {
	width, _ := controls.reader.Size()
	lastPosition, err := app.PrepareLibraryBook(conf, b, width)
	if err != nil {
		return err
	}
	showBook(controls, conf, lastPosition)

	return nil
}

// setReaderPosition tells the reader widget that the book has lines lines
// (more than 0) and shows it from the line position (0 to lines-1).
//
// The top line is moved to the first line before the number of lines is set
// because of how clui v1.2.1 works: SetLineCount does nothing at all if the
// current top line equals the new number of lines, and SetTopLine ignores a
// line that is outside the current number of lines. Without the first step,
// opening a book that has as many lines as the line number the previous book
// was left at would keep the previous book's length in the widget.
func setReaderPosition(reader *ui.TextReader, lines, position int) {
	reader.SetTopLine(0)
	reader.SetLineCount(lines)
	reader.SetTopLine(position)
}

// showBook shows the current book of conf in the reader from the line
// position, and makes the saved position and the window title match it. The
// title is set here and not left to the reader's OnPositionChanged callback:
// the widget does not call it for every change (see setReaderPosition).
func showBook(controls *ControlList, conf *cf.Config, position int) {
	lines := len(conf.Lines)
	setReaderPosition(controls.reader, lines, position)

	conf.LastPosition = position
	conf.LastLength = lines
	setReaderTitle(controls, app.ReaderTitle(position, lines, conf.Info))
}

// tableFixedRows is the number of rows of a clui TableView that never show a
// row of the list: the header, the line under it and the scroll bar at the
// bottom.
const tableFixedRows = 3

// selectTableRow selects a row of the table, -1 for none, and leaves the
// table with exactly the rows up to that one.
//
// clui v1.2.1 has no call that selects a given row: SetSelectedRow only
// limits a row to the list, but a row past the end becomes the last row. So
// the table is told that the row is its last one.
func selectTableRow(table *ui.TableView, row int) {
	table.SetRowCount(row + 1)
	table.SetSelectedRow(row + 1)
}

// scrollTableTo makes top the first row of the table on the screen, for a
// table that shows page rows at a time. It leaves the table with another
// selected row and another number of rows; the caller sets both afterwards.
//
// clui v1.2.1 has no call for that either. The table scrolls only to bring
// its selected row onto the screen, and only if it has more rows than it
// can show: up until the selected row is the first one on the screen, down
// until it is the last one. So the table is given more rows than a page, and
// then top is selected, which scrolls the table up if it was further down,
// and after it the row that is the last one of the page that starts with top,
// which scrolls it down if it was further up.
func scrollTableTo(table *ui.TableView, top, page int) {
	enough := top + 2*page + 1

	selectTableRow(table, top)
	table.SetRowCount(enough)
	table.EnsureRowVisible()

	selectTableRow(table, top+page-1)
	table.SetRowCount(enough)
	table.EnsureRowVisible()
}

// setLibraryRowCount tells the library table how many books there are now,
// keeps a row selected whenever there is one, and keeps that row and nothing
// but rows of the list on the screen (app.LibraryRows decides which). It is
// also what to call when the table has got another height.
//
// clui v1.2.1 does none of that on its own (issue #78):
//
//   - SetRowCount leaves the selected row where it was, so after a filter or
//     a delete has shortened the list the selection can point past its end.
//   - An empty list has no selected row (-1), and that stays so when the
//     books come back: Enter and Delete would do nothing until an arrow key
//     is pressed.
//   - The table keeps the number of the first row on the screen, and
//     EnsureRowVisible does not look at it when all rows fit on the screen.
//     After a list that was scrolled down got short, the table went on
//     drawing from that row: no rows at all, or the list without its first
//     rows, and no key brought them back.
//
// The table reports every change of the selected row (OnSelectCell), also
// the rows that are selected for a moment here, which may not be in the
// list. If a row stays selected, that is the one it reports last.
func setLibraryRowCount(table *ui.TableView, count int) {
	_, height := table.Size()
	page := max(height-tableFixedRows, 1)
	_, top, _, _ := table.VisibleArea()

	selected, newTop := app.LibraryRows(table.SelectedRow(), top, count, page)
	if newTop != top {
		scrollTableTo(table, newTop, page)
	}
	selectTableRow(table, selected)
	table.SetRowCount(count)
}

// showLibraryCell shows the full text of the selected cell in the bottom
// line of the library dialog, or clears the line if no cell is selected.
//
// clui reports a selection only when the number of the row or the column
// changes: not when the dialog opens, and not when a filter, a sort or a
// delete puts another book into the selected row. So this is called from
// every place that changes the list, see libraryListChanged.
func showLibraryCell(controls *ControlList, conf *cf.Config) {
	table := controls.bookTable
	setLibraryStatus(controls,
		app.LibraryStatusText(conf.DbDriver, table.SelectedRow(), table.SelectedCol()))
}

// showLibraryError shows why something could not be done in the bottom line
// of the library dialog. The line shows only the beginning of a text that is
// longer than the window is wide, so the message is made for the width of
// the line (app.StatusText).
func showLibraryError(controls *ControlList, err error) {
	width, _ := controls.bookInfoDetail.Size()
	setLibraryStatus(controls, app.StatusText(err, width))
}

// libraryListChanged makes the library dialog match the book list after it
// has changed (and when the dialog opens): the number of rows, the selected
// row, the filter in the title and the bottom line.
func libraryListChanged(controls *ControlList, conf *cf.Config) {
	setLibraryRowCount(controls.bookTable, len(conf.DbDriver.FilteredBooks()))
	setLibraryTitle(controls, app.LibraryTitle(conf.DbDriver.Filter()))
	showLibraryCell(controls, conf)
}

// closeBookConfirm hides the delete confirmation and gives the keyboard back
// to the library.
func closeBookConfirm(controls *ControlList) {
	controls.askWindow.SetModal(false)
	controls.askWindow.SetVisible(false)
	ui.ActivateControl(controls.bookListWindow, controls.bookTable)
}

// removeAskedBook removes the book the confirmation asks about and closes
// the confirmation.
func removeAskedBook(controls *ControlList, conf *cf.Config) {
	err := conf.DbDriver.DeleteBookByIndex(controls.askRow)
	// the real list: the book is still there if deleting failed
	libraryListChanged(controls, conf)
	closeBookConfirm(controls)

	if err != nil {
		showLibraryError(controls, err)
	}
}

// setSize makes a control exactly this large. SetSize alone makes it no
// smaller than the smallest size it was given before.
func setSize(control ui.Control, width, height int) {
	control.SetConstraints(width, height)
	control.SetSize(width, height)
}

// placeBookConfirm gives the delete confirmation the size and the place it
// needs in a terminal of width x height cells, with the question about the
// book it asks about (RemoveBookConfirm). It is called when the
// confirmation is shown and when the size of the terminal changes while it
// is open: the window used to get its size once, when the program started
// (issue #83).
func placeBookConfirm(controls *ControlList, width, height int) {
	layout := RemoveBookConfirm(controls.askTitle, width, height)
	window := controls.askWindow

	// The label gets the question with its line breaks and must not break a
	// line itself: it does that where the line is full, in the middle of a
	// word. It also goes on to the next line after a line that is exactly as
	// wide as itself, so it is one cell wider than the question: that cell
	// is the empty column at the right.
	controls.askLabel.SetTitle(strings.Join(layout.Lines, "\n"))
	setSize(controls.askLabel, layout.TextWidth+1, len(layout.Lines))

	setSize(window, layout.Width, layout.Height)
	window.SetPos(layout.X, layout.Y)
	window.ResizeChildren()
	window.PlaceChildren()
}

// showBookConfirm asks whether to remove the book in a row of the library,
// in a window that is made for the size the terminal has now.
func showBookConfirm(controls *ControlList, row int, title string) {
	controls.askRow = row
	controls.askTitle = title
	width, height := term.Size()
	placeBookConfirm(controls, width, height)
	// The library stays modal under the confirmation. It used to be made not
	// modal here and stayed so after Remove or Cancel, and then Ctrl+W Ctrl+H
	// sent it behind the reader, still open.
	controls.askWindow.SetModal(true)
	controls.askWindow.SetVisible(true)
	ui.ActivateControl(controls.askWindow, controls.askCancel)
}

// resizeBookConfirm makes a delete confirmation that is open follow the
// terminal to a new size: it is laid out again for the same book, and the
// button that had the focus keeps it. Closing it instead would answer the
// question for the user, who only resized the terminal.
//
// Nothing is done in a terminal that is too small: the windows are off the
// screen then (see sizeGuard), and this is called again when it is large
// enough. It has to be called after the sizeGuard has seen the new size,
// which puts the windows back where they were.
func resizeBookConfirm(controls *ControlList, width, height int) {
	if controls.askWindow.Visible() && !TerminalTooSmall(width, height) {
		placeBookConfirm(controls, width, height)
	}
}

// buildBookConfirm puts the widgets of the delete confirmation into its
// window: an empty row, the question with an empty column at its left, an
// empty row, and the two buttons at the right.
//
// The window and its rows are made as small as they can be here, and
// placeBookConfirm sets the sizes. clui keeps the size a row has when a
// widget is put into it as the smallest size of that row: a window that is
// built for one size of the terminal does not fit into a smaller one.
func buildBookConfirm(controls *ControlList, window *ui.Window) {
	controls.askWindow = window
	window.SetPack(ui.Vertical)
	// only the close button: without the maximize button Ctrl+W Ctrl+M does
	// nothing either
	window.SetTitleButtons(ui.ButtonClose)

	ui.CreateFrame(window, 1, 1, ui.BorderNone, ui.Fixed)
	question := ui.CreateFrame(window, 1, 1, ui.BorderNone, 1)
	ui.CreateFrame(question, 1, 1, ui.BorderNone, ui.Fixed)
	controls.askLabel = ui.CreateLabel(question, 1, 1, "", 1)
	controls.askLabel.SetMultiline(true)

	ui.CreateFrame(window, 1, 1, ui.BorderNone, ui.Fixed)
	buttons := ui.CreateFrame(window, 1, 1, ui.BorderNone, ui.Fixed)
	ui.CreateFrame(buttons, 1, 1, ui.BorderNone, 1)
	controls.askRemove = ui.CreateButton(buttons, ui.AutoSize, ui.AutoSize, "Remove", ui.Fixed)
	controls.askCancel = ui.CreateButton(buttons, ui.AutoSize, ui.AutoSize, "Cancel", ui.Fixed)

	useTerminalColours(window)
}

// Creates a confirmation dialog to use it when asking about
// deleting a book from the library
func createBookConfirm(controls *ControlList, conf *cf.Config) {
	// The window is kept, hidden, as long as the program runs. It has no
	// place of its own: it is off the screen until it is shown for the first
	// time (see showBookConfirm).
	buildBookConfirm(controls, ui.AddWindow(offScreen, offScreen, 1, 1, "Remove book"))
	controls.askWindow.SetModal(false)
	// The dialog is shown only from the library, so the library is ON here.
	// The row to delete is set when the dialog is shown.
	controls.askRemove.OnClick(func(ev ui.Event) {
		removeAskedBook(controls, conf)
	})
	controls.askCancel.OnClick(func(ev ui.Event) {
		closeBookConfirm(controls)
	})
	// The buttons of clui react to Space only, and nothing in a window
	// reacts to Escape. The window gets the keys its buttons did not use,
	// and the application says what they do (app.HandleConfirmKey): Escape
	// cancels and Enter presses the button that has the focus.
	controls.askWindow.OnKeyDown(func(ev ui.Event, data any) bool {
		key, _ := appKey(ev.Key, ev.Ch)
		switch app.HandleConfirmKey(key) {
		case app.ConfirmKeyCancel:
			closeBookConfirm(controls)
			return true
		case app.ConfirmKeyPress:
			if ui.ActiveControl(controls.askWindow) == ui.Control(controls.askRemove) {
				removeAskedBook(controls, conf)
			} else {
				closeBookConfirm(controls)
			}
			return true
		}
		return false
	}, nil)

	controls.askWindow.SetVisible(false)
	controls.askWindow.OnClose(func(ev ui.Event) bool {
		controls.askWindow.SetVisible(false)
		controls.bookListWindow.SetModal(true)
		ui.ActivateControl(controls.bookListWindow, controls.bookTable)
		return false
	})
}

// libraryColumns returns the columns of the library table, with the sort
// mark of the order the library is in. What the columns are is described by
// the application (app.LibraryColumns); the table is made from that.
func libraryColumns(db common.BookDb) []ui.Column {
	// Every column has to be at least one character wider than its name:
	// the table draws the sort mark in the last character of the header.
	// The widths the application gives leave that room; a test sees to it
	// (TestLibraryColumnsHaveRoomForTheSortMark).
	var cols []ui.Column
	for _, column := range app.LibraryColumns() {
		cols = append(cols, ui.Column{Title: column.Title, Width: column.Width, Alignment: cluiAlign(column.Align)})
	}
	// The library keeps its sort order (and its filter) while the program
	// runs, so a dialog that is opened again must show the mark of that
	// order: a new table has none, and the first F4 would then only change
	// the mark.
	if col, sort := app.LibrarySortMark(db); col >= 0 && col < len(cols) {
		cols[col].Sort = cluiSort(sort)
	}

	return cols
}

// Creates and shows a book library dialog - available only if
// library is ON
func createBookListDialog(controls *ControlList, conf *cf.Config) {
	controls.libraryTitle = "Book list"
	controls.bookListWindow = ui.AddWindow(0, 0, 12, 7, controls.libraryTitle)
	controls.bookListWindow.SetPack(ui.Vertical)
	controls.bookListWindow.SetModal(true)
	// like the reader it fills the terminal; it is closed with Escape
	fixWindow(controls.bookListWindow, ui.ButtonDefault)

	// the table is put into the window as a tableControl; what
	// CreateTableView does with a parent is done here for it
	controls.bookTable = ui.CreateTableView(nil, minWidth, minHeight, 1)
	controls.bookTable.SetParent(controls.bookListWindow)
	table := &tableControl{TableView: controls.bookTable}
	controls.bookListWindow.AddChild(table)
	// The title of the dialog and its bottom line are cut for the width
	// they have when the dialog is drawn. This comes before the bottom line:
	// clui draws the controls of a window in their order, and the title bar
	// after them.
	controls.bookListWindow.AddChild(newPainter(func() {
		fitWindowTitle(controls.bookListWindow, controls.libraryTitle)
		fitLibraryStatus(controls)
	}))
	controls.bookInfoDetail = ui.CreateLabel(controls.bookListWindow, 1, 1, "", ui.Fixed)
	ui.ActivateControl(controls.bookListWindow, table)
	controls.bookTable.SetShowLines(true)
	controls.bookTable.SetShowRowNumber(true)
	useTerminalColours(controls.bookListWindow)
	controls.bookListWindow.SetMaximized(true)

	controls.bookTable.SetColumns(libraryColumns(conf.DbDriver))

	// override OnKeyDown to support incremental search and
	// opening selected book by pressing Enter
	// Escape closes the dialog without doing anything
	// what a key does is decided by app.HandleLibraryKey, only the widget
	// calls are here
	controls.bookListWindow.OnKeyDown(func(ev ui.Event, data any) bool {
		key, ch := appKey(ev.Key, ev.Ch)
		switch app.HandleLibraryKey(conf.DbDriver, key, ch) {
		case app.LibraryKeyHandled:
			return true
		case app.LibraryKeyFilterChanged:
			libraryListChanged(controls, conf)
			return true
		case app.LibraryKeyClose:
			go ui.PutEvent(ui.Event{Type: ui.EventCloseWindow})
			return true
		case app.LibraryKeyOpen:
			// The book is taken before the current one is saved: saving
			// can move rows if the list is sorted by progress.
			book, ok := app.LibraryBookAt(conf.DbDriver, controls.bookTable.SelectedRow())
			if ok {
				if !app.SameBook(conf, book.FilePath, conf.LastFile) {
					saveErr := app.CloseBook(conf)
					if err := loadBook(controls, conf, book); err != nil {
						// keep the current book and the dialog open
						showLibraryError(controls, err)
						return true
					}
					// the book that is open now is in the library from now
					// on; a failure is reported like a failed save
					saveErr = app.JoinErrors(saveErr, app.RecordBook(conf))
					if saveErr != nil {
						// the new book is open, but the progress of the
						// previous one is lost, or the new one could not
						// be recorded: keep the dialog open to show that,
						// and report it again on exit
						controls.saveErrors = append(controls.saveErrors, saveErr)
						showLibraryError(controls, saveErr)
						return true
					}
				}
			}
			go ui.PutEvent(ui.Event{Type: ui.EventCloseWindow})
			return true
		}
		return false
	}, nil)

	// without overriding this function TableView shows empty values
	controls.bookTable.OnDrawCell(func(info *ui.ColumnDrawInfo) {
		if info.CellSelected {
			// the table has one text colour for all its cells
			info.Fg = selected
		}
		if text, ok := app.LibraryCellText(conf.DbDriver, info.Row, info.Col); ok {
			info.Text = libraryCell(controls.bookTable, info.Col, info.Alignment, text)
		}
	})

	// override onSelect to display full cell text in a 'statusbar' - the
	// widget at the bottom of the dialog
	controls.bookTable.OnSelectCell(func(col, row int) {
		showLibraryCell(controls, conf)
	})

	// override it to do custom sorting and delete a book from library
	controls.bookTable.OnAction(func(ev ui.TableEvent) {
		if ev.Action == ui.TableActionDelete {
			book, ok := app.LibraryBookAt(conf.DbDriver, ev.Row)
			if !ok {
				return
			}

			if err := app.CheckBookRemovable(conf, book); err != nil {
				// no confirmation dialog: say why in the status line
				showLibraryError(controls, err)
				return
			}
			showBookConfirm(controls, ev.Row, book.Title)

			return
		}

		if ev.Action != ui.TableActionSort {
			return
		}

		app.ApplySort(conf.DbDriver, ev.Col, appSort(ev.Sort))
		libraryListChanged(controls, conf)
	})

	// A terminal of another size gives the table another height: more rows
	// fit, or the selected row does not fit anymore. clui has resized the
	// window and the table when it calls this. Neither the list nor the
	// selection has changed, so the bottom line stays as it is, also if it
	// shows a message.
	controls.bookListWindow.OnScreenResize(func(ui.Event) {
		status := controls.libraryStatus
		setLibraryRowCount(controls.bookTable, controls.bookTable.RowCount())
		setLibraryStatus(controls, status)
	})

	// the dialog opens with its list, title and bottom line up to date
	libraryListChanged(controls, conf)

	// The dialog covers the reader; the reader comes back when the dialog is
	// closed, whichever way: Escape, Enter or Ctrl+W Ctrl+C.
	hideReader(controls)
	controls.bookListWindow.OnClose(func(ui.Event) bool {
		showReader(controls)
		return true
	})
}

// hideReader keeps clui from drawing the reader window while the library
// dialog is open and covers all of it. It must be called with the dialog on
// top of the reader.
//
// After every event clui v1.2.1 draws all windows again, from the bottom one
// up, and sends each to the terminal on its own (RefreshScreen). So after
// every key in the library the whole reader was on the screen for a moment,
// and then the library again (issue #78). A window that is not visible is
// left out; nothing else keeps a window from being sent to the terminal,
// also not moving it off the screen: then an empty screen is sent.
//
// Window.SetVisible does more than its name says, and the two calls are made
// where that does no harm:
//
//   - Hiding the window on top would put another window on top. The reader
//     is hidden only while the dialog is on top of it.
//   - Hiding a window makes it not modal, and showing it puts it on top of
//     all windows. showReader runs when the dialog is about to be closed:
//     the reader is the window that is on top after that anyway, and it is
//     made modal again.
//
// The reader goes on being resized with the terminal and being moved off
// the screen with the other windows while the terminal is too small (see
// sizeGuard): neither asks whether a window is visible.
func hideReader(controls *ControlList) {
	controls.mainWindow.SetVisible(false)
}

// showReader makes clui draw the reader window again, on top of all windows.
// It does nothing if the reader is not hidden. The dialog that hid the reader
// calls it when clui asks whether the dialog may be closed; clui then removes
// the dialog and draws what is left.
func showReader(controls *ControlList) {
	if controls.mainWindow.Visible() {
		return
	}
	controls.mainWindow.SetVisible(true)
	controls.mainWindow.SetModal(true)
}

// ErrNoTerminal is the error of Run when the terminal UI cannot be started:
// the program is not run from a terminal at all, or the terminal is of a
// type that cannot be drawn on. The error Run returns wraps it and adds the
// reason as far as it is known (see noTerminalReason).
var ErrNoTerminal = errors.New("cannot start the terminal UI")

// startUI and stopUI switch the terminal to the UI and back (see console.go).
// They are variables so that tests can run without a terminal.
var (
	startUI = openUI
	stopUI  = closeUI
)

// Run starts the terminal UI, shows the book and returns after the user
// closes the application. The reading progress is saved before returning.
// book is the book to show; it is read before the UI starts (app.ReadBook),
// its FileName is the open path of the book (see app.ChooseBook).
//
// If there is no usable terminal, an error that wraps ErrNoTerminal is
// returned. If the book cannot be shown, an error is returned and nothing is
// saved. A book that is shown is added to the library at once
// (app.RecordBook). If that failed, or the progress of a book could not be
// saved, now or when another book was opened from the library, an error tells
// what was lost. The terminal is restored before Run returns in every case,
// so the caller can print the error.
//
// In a terminal smaller than MinTerminalWidth x MinTerminalHeight a notice
// is shown instead of the windows until the terminal is large enough.
func Run(conf *cf.Config, book *app.Book, lastFileConf string) error {
	var controls ControlList
	var width int
	// clui reports a terminal that cannot be set up only by this result;
	// creating a window after that would crash, and so would closing the
	// terminal that was never opened
	if !startUI() {
		return fmt.Errorf("%w: %s", ErrNoTerminal, noTerminalReason())
	}
	defer stopUI()

	// What a widget draws without setting a colour first, for example the
	// text colour of the empty cells it fills, is in the terminal's colours
	// too (see useTerminalColours for the widgets themselves).
	ui.SetTextColor(termDefault)
	ui.SetBackColor(termDefault)

	// create reader and format a book to fit the reader width
	createView(&controls, conf)
	createBookConfirm(&controls, conf)
	width, _ = controls.reader.Size()

	fileName := book.FileName
	if err := app.SetBook(conf, book, width); err != nil {
		return err
	}

	// restore the book position to the latest saved one
	// it is read from the last file info and database
	app.RestorePosition(conf, fileName, lastFileConf)

	// override OnPositionChanged to update the current positon and
	// percent read for an opened book
	controls.reader.OnPositionChanged(func(topLine int, totalLines int) {
		conf.LastPosition = topLine
		conf.LastLength = totalLines

		setReaderTitle(&controls, app.ReaderTitle(topLine, totalLines, conf.Info))
	})

	controls.reader.OnDrawLine(func(ind int) string {
		return plainReaderLine(app.BookLine(conf, ind))
	})
	showBook(&controls, conf, conf.LastPosition)

	// the book is in the library from the moment it is shown, not only after
	// it is closed; reading goes on if that fails, and the failure is
	// reported after the UI has closed
	controls.saveErrors = append(controls.saveErrors, app.RecordBook(conf))

	// In a terminal that is too small a notice takes the place of the
	// windows, now and whenever the size changes. The main window is told
	// about every change of the size.
	guard := sizeGuard{controls: &controls}
	controls.mainWindow.OnScreenResize(func(ev ui.Event) {
		guard.check(ev.Width, ev.Height)
		resizeBookConfirm(&controls, ev.Width, ev.Height)
	})
	guard.check(term.Size())

	// start UI loop
	ui.MainLoop()

	// save the current position and the last book file name on app close
	controls.saveErrors = append(controls.saveErrors, app.CloseBook(conf))

	return app.JoinErrors(controls.saveErrors...)
}

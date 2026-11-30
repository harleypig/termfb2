package tui

import (
	"errors"
	"fmt"
	ui "github.com/VladimirMarkelov/clui"
	"github.com/harleypig/termfb2/internal/app"
	"github.com/harleypig/termfb2/internal/common"
	cf "github.com/harleypig/termfb2/internal/config"
	term "github.com/nsf/termbox-go"
)

const (
	minWidth  = 25
	minHeight = 14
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
	// The row of the book the confirmation dialog asks about
	askRow int

	// Failures to add a book to the library when it was opened, and to save
	// the progress of a book that was replaced by another one from the
	// library. Nothing can be printed while the UI is active, so they are
	// kept until Run returns.
	saveErrors []error
}

// createView creates the main Window - a book reader view
func createView(controls *ControlList, conf *cf.Config) {
	controls.mainWindow = ui.AddWindow(0, 0, 12, 7, "TermFB2")
	controls.mainWindow.SetPack(ui.Vertical)

	controls.mainWindow.OnKeyDown(func(ev ui.Event, data any) bool {
		if ev.Key == term.KeyF2 && conf.UseDb {
			createBookListDialog(controls, conf)
			return true
		}
		return false
	}, nil)
	controls.reader = ui.CreateTextReader(controls.mainWindow, minWidth, minHeight, 1)
	controls.reader.SetTextColor(conf.TextColor)
	controls.reader.SetBackColor(conf.BackColor)
	ui.ActivateControl(controls.mainWindow, controls.reader)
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
	controls.mainWindow.SetTitle(app.ReaderTitle(position, lines, conf.Info))
}

// setLibraryRowCount tells the library table how many books there are now.
//
// clui's SetRowCount leaves the selected row where it was, so after a filter
// or a delete has shortened the list the selection can point past its end.
// SetSelectedRow limits a row to the list (and does nothing else in clui
// v1.2.1), so setting the selected row to itself brings it back inside.
func setLibraryRowCount(table *ui.TableView, count int) {
	table.SetRowCount(count)
	table.SetSelectedRow(table.SelectedRow())
}

// Creates a confirmation dialog to use it when asking about
// deleting a book from the library
func createBookConfirm(controls *ControlList, conf *cf.Config) {
	cw, ch := term.Size()
	halfWidth := cw / 2
	dlgWidth := (halfWidth - 5) * 2
	controls.askWindow = ui.AddWindow(5, ch/2-8, dlgWidth, 3, "Remove book")
	controls.askWindow.SetConstraints(dlgWidth, ui.KeepValue)
	controls.askWindow.SetModal(false)
	controls.askWindow.SetPack(ui.Vertical)

	ui.CreateFrame(controls.askWindow, 1, 1, ui.BorderNone, ui.Fixed)
	fbtn := ui.CreateFrame(controls.askWindow, 1, 1, ui.BorderNone, 1)
	ui.CreateFrame(fbtn, 1, 1, ui.BorderNone, ui.Fixed)
	controls.askLabel = ui.CreateLabel(fbtn, 10, 3, "Remove book?", 1)
	controls.askLabel.SetMultiline(true)
	ui.CreateFrame(fbtn, 1, 1, ui.BorderNone, ui.Fixed)

	ui.CreateFrame(controls.askWindow, 1, 1, ui.BorderNone, ui.Fixed)
	frm1 := ui.CreateFrame(controls.askWindow, 16, 4, ui.BorderNone, ui.Fixed)
	ui.CreateFrame(frm1, 1, 1, ui.BorderNone, 1)
	controls.askRemove = ui.CreateButton(frm1, ui.AutoSize, ui.AutoSize, "Remove", ui.Fixed)
	controls.askCancel = ui.CreateButton(frm1, ui.AutoSize, ui.AutoSize, "Cancel", ui.Fixed)
	// The dialog is shown only from the library, so the library is ON here.
	// The row to delete is set when the dialog is shown.
	controls.askRemove.OnClick(func(ev ui.Event) {
		err := conf.DbDriver.DeleteBookByIndex(controls.askRow)
		// the real length: the book is still there if deleting failed
		setLibraryRowCount(controls.bookTable, len(conf.DbDriver.FilteredBooks()))

		controls.askWindow.SetModal(false)
		controls.askWindow.SetVisible(false)
		ui.ActivateControl(controls.bookListWindow, controls.bookTable)

		if err != nil {
			controls.bookInfoDetail.SetTitle(err.Error())
		}
	})
	controls.askCancel.OnClick(func(ev ui.Event) {
		controls.askWindow.SetModal(false)
		controls.askWindow.SetVisible(false)
		ui.ActivateControl(controls.bookListWindow, controls.bookTable)
	})

	controls.askWindow.SetVisible(false)
	controls.askWindow.OnClose(func(ev ui.Event) bool {
		controls.askWindow.SetVisible(false)
		controls.bookListWindow.SetModal(true)
		ui.ActivateControl(controls.bookListWindow, controls.bookTable)
		return false
	})
}

// Creates and shows a book library dialog - available only if
// library is ON
func createBookListDialog(controls *ControlList, conf *cf.Config) {
	controls.bookListWindow = ui.AddWindow(0, 0, 12, 7, "Book list")
	controls.bookListWindow.SetPack(ui.Vertical)
	controls.bookListWindow.SetModal(true)

	controls.bookTable = ui.CreateTableView(controls.bookListWindow, minWidth, minHeight, 1)
	controls.bookInfoDetail = ui.CreateLabel(controls.bookListWindow, 1, 1, "", ui.Fixed)
	ui.ActivateControl(controls.bookListWindow, controls.bookTable)
	controls.bookTable.SetShowLines(true)
	controls.bookTable.SetShowRowNumber(true)
	controls.bookListWindow.SetMaximized(true)

	setLibraryRowCount(controls.bookTable, len(conf.DbDriver.FilteredBooks()))
	controls.bookListWindow.SetTitle(fmt.Sprintf("Book list [%s]", conf.DbDriver.Filter()))

	cols := []ui.Column{
		ui.Column{Title: "Author", Width: 16, Alignment: ui.AlignLeft},
		ui.Column{Title: "Title", Width: 25, Alignment: ui.AlignLeft},
		ui.Column{Title: "Done", Width: 4, Alignment: ui.AlignRight},
		ui.Column{Title: "Sequence", Width: 8, Alignment: ui.AlignLeft},
		ui.Column{Title: "Genre", Width: 8, Alignment: ui.AlignLeft},
		ui.Column{Title: "Added", Width: 20, Alignment: ui.AlignLeft},
		ui.Column{Title: "Completed", Width: 20, Alignment: ui.AlignLeft},
		ui.Column{Title: "FilePath", Width: 100, Alignment: ui.AlignLeft},
	}
	controls.bookTable.SetColumns(cols)

	// override OnKeyDown to support incremental search and
	// opening selected book by pressing Enter
	// Escape closes the dialog without doing anything
	// what a key does is decided by app.HandleLibraryKey, only the widget
	// calls are here
	controls.bookListWindow.OnKeyDown(func(ev ui.Event, data any) bool {
		switch app.HandleLibraryKey(conf.DbDriver, ev.Key, ev.Ch) {
		case app.LibraryKeyHandled:
			return true
		case app.LibraryKeyFilterChanged:
			setLibraryRowCount(controls.bookTable, len(conf.DbDriver.FilteredBooks()))
			controls.bookListWindow.SetTitle(app.LibraryTitle(conf.DbDriver.Filter()))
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
						controls.bookInfoDetail.SetTitle(err.Error())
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
						controls.bookInfoDetail.SetTitle(saveErr.Error())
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
		if text, ok := app.LibraryCellText(conf.DbDriver, info.Row, info.Col); ok {
			info.Text = text
		}
	})

	// override onSelect to display full cell text in a 'statusbar' - the
	// widget at the bottom of the dialog
	controls.bookTable.OnSelectCell(func(col, row int) {
		if col == -1 {
			return
		}
		if book, ok := app.LibraryBookAt(conf.DbDriver, row); ok {
			controls.bookInfoDetail.SetTitle(app.GetBookColumnText(book, col))
		}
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
				controls.bookInfoDetail.SetTitle(err.Error())
				return
			}
			controls.bookListWindow.SetModal(false)
			controls.askRow = ev.Row
			controls.askLabel.SetTitle(app.RemoveBookPrompt(book.Title))
			controls.askWindow.SetModal(true)
			controls.askWindow.SetVisible(true)
			ui.ActivateControl(controls.askWindow, controls.askCancel)

			return
		}

		if ev.Action != ui.TableActionSort {
			return
		}

		app.ApplySort(conf.DbDriver, ev.Col, ev.Sort)
	})
}

// ErrNoTerminal is returned by Run when the terminal UI cannot be started:
// there is no terminal to draw on, for example because the output is
// redirected to a file or the program is not run from a terminal at all.
var ErrNoTerminal = errors.New("cannot start the terminal UI: no terminal to draw on (is the output redirected?)")

// startUI and stopUI switch the terminal to the UI and back. They are
// variables so that tests can run without a terminal.
var (
	startUI = ui.InitLibrary
	stopUI  = ui.DeinitLibrary
)

// Run starts the terminal UI, shows the book and returns after the user
// closes the application. The reading progress is saved before returning.
// book is the book to show; it is read before the UI starts (app.ReadBook),
// its FileName is the open path of the book (see app.ChooseBook).
//
// If there is no terminal, ErrNoTerminal is returned. If the book cannot be
// shown, an error is returned and nothing is saved. A book that is shown is
// added to the library at once (app.RecordBook). If that failed, or the
// progress of a book could not be saved, now or when another book was opened
// from the library, an error tells what was lost. The terminal is restored
// before Run returns in every case, so the caller can print the error.
func Run(conf *cf.Config, book *app.Book, lastFileConf string) error {
	var controls ControlList
	var width int
	// clui reports a terminal that cannot be set up only by this result;
	// creating a window after that would crash, and so would closing the
	// terminal that was never opened
	if !startUI() {
		return ErrNoTerminal
	}
	defer stopUI()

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

		controls.mainWindow.SetTitle(app.ReaderTitle(topLine, totalLines, conf.Info))
	})

	controls.reader.OnDrawLine(func(ind int) string {
		return app.BookLine(conf, ind)
	})
	showBook(&controls, conf, conf.LastPosition)

	// the book is in the library from the moment it is shown, not only after
	// it is closed; reading goes on if that fails, and the failure is
	// reported after the UI has closed
	controls.saveErrors = append(controls.saveErrors, app.RecordBook(conf))

	// start UI loop
	ui.MainLoop()

	// save the current position and the last book file name on app close
	controls.saveErrors = append(controls.saveErrors, app.CloseBook(conf))

	return app.JoinErrors(controls.saveErrors...)
}

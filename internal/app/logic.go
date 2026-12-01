package app

import (
	"fmt"
	"unicode/utf8"

	ui "github.com/VladimirMarkelov/clui"
	"github.com/harleypig/termfb2/internal/common"
	cf "github.com/harleypig/termfb2/internal/config"
	fbutils "github.com/harleypig/termfb2/internal/fb2text"
	term "github.com/nsf/termbox-go"
)

// This file holds the application logic that does not need a terminal, so it
// can be unit tested. The widgets and event handlers in termfb2.go call it.

// ChooseBook decides which book to open at startup: the one given on the
// command line (argFile, see ResolveBookPath) or, without an argument, the
// last opened one. It returns the open path of the book and the last opened
// file as it was read from the configuration. conf.LastFile becomes the
// stored name of the chosen book (see BookStoredPath).
func ChooseBook(conf *cf.Config, argFile string) (fileName string, lastFileConf string) {
	lastFileConf = conf.LastFile
	if argFile == "" {
		argFile = conf.LastFile
	}

	fileName = BookOpenPath(conf, argFile)
	conf.LastFile = BookStoredPath(conf, fileName)

	return fileName, lastFileConf
}

// ScalePosition converts a saved reading position to the book as it is
// formatted now. position is the line that was at the top of the reader when
// the book had total lines; lines is the number of lines the book has at the
// current width. The result is always a valid line: from 0 to lines-1, or 0
// if the book has no lines.
//
// The first line maps to the first line and the last line to the last one;
// the lines between them are spread evenly:
//
//	position * (lines-1) / (total-1)
//
// rounded down, so rounding never moves the reader forward and a position
// that is not on the last line never becomes "the end". With total == lines
// the position does not change.
//
// A saved position outside the saved book (negative, or total and more) is
// limited to its first or last line before scaling. If total is not known
// (0 or less) the position is used as a line of the current book and only
// limited to it.
func ScalePosition(position, total, lines int) int {
	if lines <= 0 || position <= 0 {
		return 0
	}
	if total <= 0 {
		return min(position, lines-1)
	}
	if position >= total-1 {
		return lines - 1
	}

	// here 0 < position < total-1, so total-1 is at least 2; int64 keeps the
	// product from overflowing where int is 32 bits wide
	return int(int64(position) * int64(lines-1) / int64(total-1))
}

// RestorePosition sets the position to start reading from, scaled to the
// current number of lines (see ScalePosition). The last opened book
// continues from the position saved with it. Any other book continues from
// the position saved in the library; if the library is off or does not have
// the book, it starts from the beginning.
//
// fileName and lastFileConf may be open paths or stored names in any
// spelling: the books are compared with SameBook and the library record is
// looked up with LibraryRecord.
//
// If the book could not be loaded there is nothing to restore. The length is
// cleared so that closing the application saves nothing and the progress
// saved earlier for that book survives.
func RestorePosition(conf *cf.Config, fileName, lastFileConf string) {
	lines := len(conf.Lines)
	if lines == 0 {
		conf.LastLength = 0
		return
	}

	position, total := conf.LastPosition, conf.LastLength
	if fileName != "" && !SameBook(conf, lastFileConf, conf.LastFile) {
		// not the book the saved position belongs to
		position, total = 0, 0
		if b, found := LibraryRecord(conf, fileName); found {
			position, total = b.LineLast, b.LineTotal
		}
	}

	conf.LastPosition = ScalePosition(position, total, lines)
	conf.LastLength = lines
}

// PrepareLibraryBook opens a book from the library and makes it the current
// one. It returns the line to show first: the position saved in the library
// record, scaled to the length of the formatted book (see ScalePosition). If
// the book cannot be read an error is returned and the current book is left
// as it is.
func PrepareLibraryBook(conf *cf.Config, b common.BookRecord, width int) (int, error) {
	fileName := BookOpenPath(conf, b.FilePath)

	if err := OpenBook(conf, fileName, width); err != nil {
		return 0, err
	}
	conf.LastLength = len(conf.Lines)
	conf.LastFile = BookStoredPath(conf, fileName)

	return ScalePosition(b.LineLast, b.LineTotal, conf.LastLength), nil
}

// ReaderTitle generates the reader window title: percent read, the current
// line out of the total, and a short book description. topLine starts from 0.
// Without a book (no lines) the position is shown as 0 of 0. The percent is
// common.PercentRead, the same as in the library.
func ReaderTitle(topLine, totalLines int, info fbutils.BookInfo) string {
	if totalLines <= 0 {
		return fmt.Sprintf("[0%%] [0/0] %s", TitleForBook(info))
	}

	return fmt.Sprintf("[%v%%] [%v/%v] %s",
		common.PercentRead(topLine, totalLines),
		topLine+1, totalLines, TitleForBook(info))
}

// LibraryTitle generates the library dialog title that shows the filter.
func LibraryTitle(filter string) string {
	return fmt.Sprintf("Book list [%s]", filter)
}

// RemoveBookPrompt generates the question for the delete confirmation dialog.
func RemoveBookPrompt(title string) string {
	return fmt.Sprintf("Information about book <c:bright green>'%s'<c:> will be removed from the library. Continue?", title)
}

// CheckBookRemovable tells whether a book may be removed from the library.
// The book that is open in the reader may not: it is in the library from the
// moment it is opened, and its progress is saved there when it is closed,
// which would put it straight back. The error is the message to show to the
// user.
func CheckBookRemovable(conf *cf.Config, book common.BookRecord) error {
	if conf.LastFile != "" && SameBook(conf, book.FilePath, conf.LastFile) {
		return fmt.Errorf("'%s' is open in the reader and cannot be removed from the library", book.Title)
	}

	return nil
}

// FilterAddRune appends a typed character to the library filter and returns
// the new filter.
func FilterAddRune(db common.BookDb, ch rune) string {
	filter := db.Filter() + string(ch)
	db.SetFilter(filter)

	return filter
}

// FilterBackspace removes the last character of the library filter. It
// returns the new filter and whether anything changed.
func FilterBackspace(db common.BookDb) (string, bool) {
	filter := db.Filter()
	if filter == "" {
		return filter, false
	}

	_, size := utf8.DecodeLastRuneInString(filter)
	filter = filter[:len(filter)-size]
	db.SetFilter(filter)

	return filter, true
}

// FilterClear empties the library filter. It reports whether anything
// changed.
func FilterClear(db common.BookDb) bool {
	if db.Filter() == "" {
		return false
	}

	db.SetFilter("")

	return true
}

// LibraryKeyAction tells the library dialog what a key press resulted in.
type LibraryKeyAction int

const (
	// LibraryKeyIgnored - the key is not one of the dialog's own keys.
	LibraryKeyIgnored LibraryKeyAction = iota
	// LibraryKeyHandled - the key belongs to the dialog but changed nothing,
	// e.g. Backspace on an empty filter.
	LibraryKeyHandled
	// LibraryKeyFilterChanged - the filter was edited, so the book list and
	// the dialog title must be refreshed.
	LibraryKeyFilterChanged
	// LibraryKeyClose - close the dialog without opening a book.
	LibraryKeyClose
	// LibraryKeyOpen - open the selected book and close the dialog.
	LibraryKeyOpen
)

// HandleLibraryKey decides what a key press in the library dialog does and
// applies filter changes to the library. key and ch are the Key and Ch of
// the terminal event: termbox reports a printable character in ch with a
// zero key, and everything else - including Space - as a key with a zero ch.
//
// Backspace has two codes because terminals disagree on what the key sends:
// 0x08 (KeyBackspace, the same as Ctrl+H) or 0x7F (KeyBackspace2, what most
// Linux and macOS terminals send).
func HandleLibraryKey(db common.BookDb, key term.Key, ch rune) LibraryKeyAction {
	if ch != 0 {
		FilterAddRune(db, ch)
		return LibraryKeyFilterChanged
	}

	switch key {
	case term.KeySpace:
		FilterAddRune(db, ' ')
		return LibraryKeyFilterChanged
	case term.KeyBackspace, term.KeyBackspace2:
		if _, changed := FilterBackspace(db); changed {
			return LibraryKeyFilterChanged
		}
		return LibraryKeyHandled
	case term.KeyCtrlU:
		if FilterClear(db) {
			return LibraryKeyFilterChanged
		}
		return LibraryKeyHandled
	case term.KeyEsc:
		return LibraryKeyClose
	case term.KeyEnter:
		return LibraryKeyOpen
	}

	return LibraryKeyIgnored
}

// LibraryBookAt returns the book in a row of the library table. The second
// value is false if there is no such row: the table can still point at a row
// that a filter or a delete has just removed.
func LibraryBookAt(db common.BookDb, row int) (common.BookRecord, bool) {
	filtered := db.FilteredBooks()
	if row < 0 || row >= len(filtered) {
		return common.BookRecord{}, false
	}

	return filtered[row], true
}

// LibraryCellText returns the text of a library table cell. The second value
// is false if the row is outside the filtered book list.
func LibraryCellText(db common.BookDb, row, col int) (string, bool) {
	filtered := db.FilteredBooks()
	if row >= len(filtered) {
		return "", false
	}

	return GetBookColumnText(filtered[row], col), true
}

// LibraryStatusText returns the text for the bottom line of the library
// dialog: the full text of the selected cell, which the table may show cut to
// the width of its column. It is empty if no cell is selected (row or col is
// -1, as the table reports it for an empty list) or the row is outside the
// filtered book list.
func LibraryStatusText(db common.BookDb, row, col int) string {
	if col < 0 {
		return ""
	}
	book, ok := LibraryBookAt(db, row)
	if !ok {
		return ""
	}

	return GetBookColumnText(book, col)
}

// LibraryRows decides which row of the library table is selected and which
// row is the first one on the screen, after the list has changed or the
// table has got another height. selected and top are what the table has now
// (selected is -1 if no row is selected), count is the number of books in the
// list now and page the number of rows the table can show.
//
// The rows on the screen are always rows of the list, and the selected row
// is one of them:
//
//   - An empty list has no selected row.
//   - A selection past the end of the list moves to the last row; a list
//     that had no selected row gets its first row selected.
//   - A list that fits on the screen is shown from its first row.
//   - A longer list fills the screen: it is never scrolled further than to
//     its last page. It is scrolled no more than it takes to bring the
//     selected row onto the screen.
func LibraryRows(selected, top, count, page int) (newSelected, newTop int) {
	if count <= 0 {
		return -1, 0
	}
	page = max(page, 1)

	newSelected = min(max(selected, 0), count-1)
	if count <= page {
		return newSelected, 0
	}

	newTop = min(max(top, 0), count-page)
	if newSelected < newTop {
		newTop = newSelected
	} else if newSelected >= newTop+page {
		newTop = newSelected - page + 1
	}

	return newSelected, newTop
}

// libraryColumnFields lists the field every column of the library table
// sorts by, in the order of the columns (see GetBookColumnText).
var libraryColumnFields = []string{
	common.FIELD_AUTHOR,
	common.FIELD_TITLE,
	common.FIELD_PERCENT,
	common.FIELD_SEQUENCE,
	common.FIELD_GENRE,
	common.FIELD_ADDED,
	common.FIELD_COMPLETED,
	common.FIELD_FILEPATH,
}

// ApplySort changes the library sort mode after a column is chosen for
// sorting. Every column sorts by its own field (see libraryColumnFields).
func ApplySort(db common.BookDb, col int, sort ui.SortOrder) {
	if col == -1 {
		return
	}

	if sort == ui.SortNone || col >= len(libraryColumnFields) {
		db.SetSortMode(common.FIELD_AUTHOR, true)
		return
	}

	db.SetSortMode(libraryColumnFields[col], sort == ui.SortAsc)
}

// LibrarySortMark tells which column header of the library table must show a
// sort mark for the order the library is in, and which one. It is the
// reverse of ApplySort and is used when the dialog is opened: the library
// keeps its order while the program runs, a new table knows nothing of it.
//
// The column is -1 and the order SortNone if no header gets a mark: for the
// default order (by author, ascending), which is also what switching the
// sort off gives, and for a field that has no column.
func LibrarySortMark(db common.BookDb) (col int, sort ui.SortOrder) {
	field, asc := db.SortMode()
	if field == common.FIELD_AUTHOR && asc {
		return -1, ui.SortNone
	}

	for i, f := range libraryColumnFields {
		if f == field {
			if asc {
				return i, ui.SortAsc
			}
			return i, ui.SortDesc
		}
	}

	return -1, ui.SortNone
}

// ConfirmKeyAction tells the "Remove book" confirmation what a key press
// resulted in.
type ConfirmKeyAction int

const (
	// ConfirmKeyIgnored - the key is not one of the confirmation's own keys.
	ConfirmKeyIgnored ConfirmKeyAction = iota
	// ConfirmKeyCancel - close the confirmation and remove nothing.
	ConfirmKeyCancel
	// ConfirmKeyPress - press the button that has the focus.
	ConfirmKeyPress
)

// HandleConfirmKey decides what a key that the buttons of the "Remove book"
// confirmation did not use does. The buttons of the UI library react to
// Space only, and nothing in a window reacts to Escape; people expect Escape
// to cancel and Enter to press the button that has the focus.
func HandleConfirmKey(key term.Key) ConfirmKeyAction {
	switch key {
	case term.KeyEsc:
		return ConfirmKeyCancel
	case term.KeyEnter:
		return ConfirmKeyPress
	}

	return ConfirmKeyIgnored
}

// BookRecordFromInfo copies the book description to a library record.
func BookRecordFromInfo(info fbutils.BookInfo) common.BookRecord {
	var brec common.BookRecord
	brec.FirstName = info.FirstName
	brec.LastName = info.LastName
	brec.Title = info.Title
	brec.Language = info.Language
	brec.Sequence = info.Sequence
	brec.Genre = info.Genre

	return brec
}

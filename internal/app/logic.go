package app

import (
	"fmt"
	"math/bits"
	"os"
	"time"
	"unicode/utf8"

	"github.com/harleypig/termreader/internal/common"
	cf "github.com/harleypig/termreader/internal/config"
	fbutils "github.com/harleypig/termreader/internal/fb2text"
)

// This file holds the steps of what the program does with a book and with
// the library, each on its own: where reading continues, what a key means,
// what a row of the list shows. None of it needs a terminal, so it can be
// unit tested. The session (session.go) puts the steps together for the
// display (package tui).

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

	// Here 0 < position < total-1. The product can need more than 64 bits,
	// so it is taken in 128; its high half is less than total-1, as
	// Div64 requires, and the quotient is less than lines-1.
	hi, lo := bits.Mul64(uint64(position), uint64(lines-1))
	line, _ := bits.Div64(hi, lo, uint64(total-1))

	return int(line)
}

// restorePosition sets the position to start reading from, and the place
// it holds. The last opened book continues from where it was left as the
// last file says. Any other book continues from where it was left as the
// library says; if the library is off or does not have the book, it starts
// from the beginning. The place found is shown, see findPlace.
//
// fileName, the name the book was read from, and the name of the last
// opened book may be open paths or stored names in any spelling: the books
// are compared with SameBook and the library record is looked up with
// libraryRecord.
//
// If the book could not be loaded there is nothing to restore. The length is
// cleared so that closing the application saves nothing and the progress
// saved earlier for that book survives.
//
// The size and the time of the book's file are taken then (stampFile), to
// be saved with its place. A last file of an earlier version, which has no
// place, was saved when the file was last changed: a book file that is
// newer has changed since (see restorePlace).
func (s *Session) restorePosition(fileName string) {
	if len(s.lines) == 0 {
		s.length = 0
		return
	}
	s.stampFile(fileName)

	place, position, total := s.saved.Place, s.saved.Position, s.saved.Length
	changed := place == nil && !s.lastSaved.IsZero() && s.fileTime.After(s.lastSaved)
	if fileName != "" && !SameBook(&s.conf, s.saved.File, s.file) {
		// not the book the saved position belongs to
		place, position, total, changed = nil, 0, 0, false
		if b, found := s.libraryRecord(fileName); found {
			place, position, total = b.Place, b.LineLast, b.LineTotal
			changed = s.library.NoteBookFile(b.FilePath, s.fileSize, s.fileTime)
		}
	}

	s.position, s.place = s.restorePlace(place, position, total, changed)
	s.length = len(s.lines)
}

// GuessNotice is what the bottom line of the reader says when a book is
// opened at a place that is a guess: it was saved by an earlier version as
// a line and a number of lines only, and the book's file has changed since.
const GuessNotice = "this book has changed since it was read: the place it opened at is a guess"

// restorePlace returns the line to show first for a saved place, and the
// place it holds, as findPlace does; changed tells that the book's file has
// changed since the place was saved.
//
// A place that has only a line and a number of lines, in a book whose file
// has changed, cannot be found exactly. Proportion (ScalePosition) is known
// to be wrong then: a book that has grown puts the same share of its lines
// further on, in the text that was added. The line is taken as a line of
// the book as it is now instead, which is exact for a book that has grown
// after the place and is read at the width it was read at; the reader is
// told that the place is a guess (GuessNotice).
func (s *Session) restorePlace(place *common.Place, position, total int, changed bool) (int, common.Place) {
	s.placeNotice = ""
	if place == nil && changed {
		s.placeNotice = GuessNotice
		line := ScalePosition(position, 0, len(s.lines))
		return line, s.rowPlace(line)
	}
	return s.findPlace(place, position, total)
}

// stampFile takes the size and the time of the file a book was read from,
// to be saved with its place (savedPlace); none if the file cannot be
// looked at.
func (s *Session) stampFile(fileName string) {
	s.fileSize, s.fileTime = 0, time.Time{}
	if info, err := os.Stat(fileName); err == nil {
		s.fileSize, s.fileTime = info.Size(), info.ModTime()
	}
}

// findPlace returns the line of the formatted book to show first for a
// place that was saved, and the place it holds.
//
// A saved place (common.Place) is found exactly, at any width
// (fbutils.RowOf), and stays the place. A place with a mark is first moved
// to the text the mark is of, if the line at its number is not that text
// now (followMark): the file of the book has changed, or what the parser
// makes of it. If that text is nowhere, the place goes beside the text that
// was next to it; if that is gone as well, the saved number decides. Either
// way the reader is not told. A place that is not in the book any
// more - its file has changed since - is the nearest that is, and the place
// of the line found takes its place then. The place returned has no mark and
// no file: they are taken again when the place is saved (savedPlace).
//
// Without a place - the last file and the records of earlier versions have
// none - the line is found by proportion from the saved line and number of
// lines (see ScalePosition), and the place is the one of the line found.
func (s *Session) findPlace(place *common.Place, position, total int) (int, common.Place) {
	if place == nil {
		line := ScalePosition(position, total, len(s.lines))
		return line, s.rowPlace(line)
	}

	found, _ := followMark(s.book.parsed, *place)
	found = common.Place{Paragraph: found.Paragraph, Offset: found.Offset}
	line := fbutils.RowOf(s.lines, found.Paragraph, found.Offset)
	if !s.inBook(found) || s.lines[line].Line != found.Paragraph {
		return line, s.rowPlace(line)
	}
	return line, found
}

// inBook tells whether a place is one of the open book: a character of one
// of its lines, or the end of one.
func (s *Session) inBook(place common.Place) bool {
	parsed := s.book.parsed
	return place.Paragraph >= 0 && place.Paragraph < len(parsed) &&
		place.Offset >= 0 && place.Offset <= utf8.RuneCountInString(parsed[place.Paragraph].Text)
}

// currentPlace returns the place the book is read at, to be saved: the
// place of the session if the line at the top holds it, else the place that
// line begins at.
func (s *Session) currentPlace() common.Place {
	if fbutils.RowOf(s.lines, s.place.Paragraph, s.place.Offset) == s.position {
		return s.place
	}
	return s.rowPlace(s.position)
}

// savedPlace returns the place the book is read at as it is saved:
// currentPlace with its mark, and the size and the time of the book's file
// as it was read (stampFile); without them if the file could not be looked
// at.
//
// While the display holds the reader at the last position with the place
// further on (ReaderHeld, issue #227), the place is saved, not the line
// held at: the program saves at its end without a move as well (Finish),
// and a book opened once in a taller terminal must not lose its place.
func (s *Session) savedPlace() common.Place {
	if s.lastTop >= 0 && s.position == s.lastTop &&
		fbutils.RowOf(s.lines, s.place.Paragraph, s.place.Offset) > s.position {
		return s.markPlace(s.place)
	}
	return s.markPlace(s.currentPlace())
}

// markPlace returns a place of the open book with what is saved beside it:
// its mark, and the size and the time of the book's file; see savedPlace.
func (s *Session) markPlace(place common.Place) common.Place {
	place.Mark = placeMark(s.book.parsed, place.Paragraph)
	if !s.fileTime.IsZero() {
		place.FileSize = s.fileSize
		place.FileTime = s.fileTime.UTC().Format(time.RFC3339Nano)
	}
	return place
}

// rowPlace returns the place a line of the formatted book begins at; the
// beginning of the book for a line before it, or for a book of no lines.
// A line past the end, the top line of a damaged book whose notice is
// longer than the screen, has the place of the last line (#160): the
// beginning would lose the reader's place when it is saved.
func (s *Session) rowPlace(line int) common.Place {
	if line < 0 || len(s.lines) == 0 {
		return common.Place{}
	}
	line = min(line, len(s.lines)-1)
	return common.Place{Paragraph: s.lines[line].Line, Offset: s.lines[line].Offset}
}

// prepareLibraryBook opens a book from the library and makes it the current
// one. It returns the line to show first, and the place it holds: where the
// library record says the book was left (see findPlace). The position of the
// session is not changed; the caller sets it when the book is shown. If the
// book cannot be read an error is returned and the current book is left as
// it is.
func (s *Session) prepareLibraryBook(b common.BookRecord, width int) (int, common.Place, error) {
	fileName := BookOpenPath(&s.conf, b.FilePath)

	err := s.openBook(fileName, width)
	s.bookOpened(b.FilePath, err)
	if err != nil {
		return 0, common.Place{}, err
	}
	s.length = len(s.lines)
	s.file = BookStoredPath(&s.conf, fileName)
	s.stampFile(fileName)

	changed := s.library != nil && s.library.NoteBookFile(b.FilePath, s.fileSize, s.fileTime)
	position, place := s.restorePlace(b.Place, b.LineLast, b.LineTotal, changed)
	return position, place, nil
}

// ReaderTitle generates the reader window title for a reader that shows no
// more than its top line: ReaderPageTitle with no rows.
func ReaderTitle(topLine, totalLines int, info fbutils.BookInfo) string {
	return ReaderPageTitle(topLine, totalLines, 0, info)
}

// ReaderPageTitle generates the default reader window title (ReaderTopLine
// without the setting): percent read, the current line out of the total,
// and a short book description, "[35%] [56/160] J.Doe - Sample". topLine
// starts from 0, and rows is the number of rows of text the reader shows.
// Without a book (no lines) the position is shown as 0 of 0.
func ReaderPageTitle(topLine, totalLines, rows int, info fbutils.BookInfo) string {
	return ReaderTopLine(cf.TopLine{}, topLine, totalLines, rows, info)
}

// LibraryTitle generates the library dialog title that shows the filter.
func LibraryTitle(filter string) string {
	return fmt.Sprintf("Book list [%s]", filter)
}

// checkBookRemovable tells whether a book may be removed from the library.
// The book that is open in the reader may not: it is in the library from the
// moment it is opened, and its progress is saved there when it is closed,
// which would put it straight back. The error is the message to show to the
// user.
func (s *Session) checkBookRemovable(book common.BookRecord) error {
	if s.file != "" && SameBook(&s.conf, book.FilePath, s.file) {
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
// applies filter changes to the library. ch is the character of a KeyChar
// and is not looked at for any other key. Opening a book is left to the
// caller (Session.LibraryKey).
//
// A typed character, a space as well, is added to the filter. Backspace
// takes the last character of the filter back and Ctrl+U all of them;
// Escape closes the dialog, and so does F2, which opened it (issue #37), and
// Enter opens the selected book.
func HandleLibraryKey(db common.BookDb, key Key, ch rune) LibraryKeyAction {
	switch key {
	case KeyChar:
		// a key that types nothing is no key of the dialog
		if ch == 0 {
			return LibraryKeyIgnored
		}
		FilterAddRune(db, ch)
		return LibraryKeyFilterChanged
	case KeyBackspace:
		if _, changed := FilterBackspace(db); changed {
			return LibraryKeyFilterChanged
		}
		return LibraryKeyHandled
	case KeyCtrlU:
		if FilterClear(db) {
			return LibraryKeyFilterChanged
		}
		return LibraryKeyHandled
	case KeyEscape, KeyF2:
		return LibraryKeyClose
	case KeyEnter:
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

// LibraryCellText returns the text of a library table cell, with its times in
// zone. The second value is false if the row is outside the filtered book
// list, -1 included.
func LibraryCellText(db common.BookDb, row, col int, zone *time.Location) (string, bool) {
	book, ok := LibraryBookAt(db, row)
	if !ok {
		return "", false
	}

	return GetBookColumnText(book, col, zone), true
}

// LibraryStatusText returns the text for the bottom line of the library
// dialog: the full text of the selected cell, which the table may show cut to
// the width of its column. It is empty if no cell is selected (row or col is
// -1, as the table reports it for an empty list) or the row is outside the
// filtered book list. Times are in zone.
func LibraryStatusText(db common.BookDb, row, col int, zone *time.Location) string {
	if col < 0 {
		return ""
	}
	book, ok := LibraryBookAt(db, row)
	if !ok {
		return ""
	}

	return GetBookColumnText(book, col, zone)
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

// ConfirmKeyAction tells the "Remove book" confirmation what a key press
// resulted in.
type ConfirmKeyAction int

const (
	// ConfirmKeyIgnored - the key is not one of the confirmation's own keys.
	ConfirmKeyIgnored ConfirmKeyAction = iota
	// ConfirmKeyCancel - close the confirmation and remove nothing.
	ConfirmKeyCancel
	// ConfirmKeyChosen - give the answer that is chosen at the moment.
	ConfirmKeyChosen
)

// HandleConfirmKey decides what a key does in the "Remove book"
// confirmation. The question has two answers, to remove the book and to
// cancel, and one of them is always the chosen one. How the user moves the
// choice to the other answer, and how the chosen answer is told from the
// other, is the display's; what the two answers do is the session's
// (RemoveAskedBook, or nothing). The keys here are the same whichever answer
// is chosen: Escape cancels, and Enter gives the chosen answer.
func HandleConfirmKey(key Key) ConfirmKeyAction {
	switch key {
	case KeyEscape:
		return ConfirmKeyCancel
	case KeyEnter:
		return ConfirmKeyChosen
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
	brec.SequenceNumber = info.SequenceNumber
	brec.Genre = info.Genre

	return brec
}

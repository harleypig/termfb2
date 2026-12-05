package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/harleypig/termreader/internal/common"
	cf "github.com/harleypig/termreader/internal/config"
	"github.com/harleypig/termreader/internal/db"
	fbutils "github.com/harleypig/termreader/internal/fb2text"
)

// Session is the program while it runs, apart from its display: the book
// that is open and where it is read, the library, and what went wrong on the
// way and has to wait until the display has closed.
//
// The display tells the session what the user did - a key, a row of the
// library that was chosen, a move of the text - with one call for each, and
// shows what the call returns. The session never calls the display.
//
// The order of the calls is that of a run of the program: NewSession,
// ChooseBook, OpenLibrary, Start, then whatever the user does, and Finish.
type Session struct {
	// conf is the settings and the places of the files. It is a copy: the
	// session does not change the settings.
	conf cf.Config
	// library is the library of books; nil if it is off.
	library common.BookDb
	// saved is the last opened book, as it was read when the session
	// began: the book that is opened if none is asked for, and the position
	// it continues from.
	saved cf.LastFileInfo
	// zone is the time zone the library shows its times in.
	zone *time.Location
	// now tells the time; a seam for the tests of the save while reading.
	now func() time.Time

	// book is the open book as it was read, and file the name it is stored
	// under (see bookpath.go); file is set before the book is read, by
	// ChooseBook.
	book Book
	file string
	// lines are the lines of the book, formatted for width, the width of a
	// page of the reader, and pages the number of pages it shows side by
	// side, with margin empty columns at each side of a page (pages.go).
	lines  []fbutils.Row
	width  int
	pages  int
	margin int
	// position is the line at the top of the reader, from 0, and length
	// the number of lines the book has; 0 as long as no book is shown.
	position int
	length   int
	// place is where the book is read, the same at every width: the place
	// that is saved, and that the line at the top holds. It follows the
	// reader when it moves, and stays as it is when the book is formatted
	// again for another width, so that the text does not move back by a
	// part of a line with every resize.
	place common.Place
	// rows is the number of rows of text a page of the reader shows, as the
	// display said last (Start, ReaderResized); 0 while it shows none of
	// the book, in a terminal that is too small. With position and pages it
	// tells whether the last line is on the screen (shownRows).
	rows int
	// lastTop is the last line that may be at the top of the reader, as the
	// display said last (ReaderHeld): the end of the book with the rows
	// below it the display draws there (readerEndSpace, issue #227). -1
	// until it has said, for a book just shown or formatted again.
	lastTop int
	// goneTo is the entry of the table of contents the reader went to last
	// (GoToEntry); goneToPending is set until the display has said where
	// it shows it (ReaderHeld). entryHeld is set while the reader shows that
	// entry below the top, at the last position (issue #227): it is the
	// entry the reader is in (CurrentEntry) until the text moves.
	goneTo        int
	goneToPending bool
	entryHeld     bool
	// tried is set when a key has moved or tried to move the reader in the
	// book that is shown (ReaderMoved); see completed.
	tried bool
	// fileSize and fileTime are the size and the time of the file of the
	// book when it was opened (stampFile), saved with its place; lastSaved
	// is the time of the last file when the session began, which is when it
	// was saved. placeNotice is told by the next view of the reader, once
	// (see restorePlace).
	fileSize    int64
	fileTime    time.Time
	lastSaved   time.Time
	placeNotice string
	// tellPassedOver is set by TellPassedOver, for the command-line option
	// -show-passed-over: a book that opens says in placeNotice what of its
	// styles was passed over (passedOverNotice).
	tellPassedOver bool

	// moved is set when the reader moves and cleared when the place is
	// saved, and movedAt is when it was set: the place is saved while
	// reading saveInterval after that (SaveWait, SaveIfDue).
	moved   bool
	movedAt time.Time
	// saveFailed is set once a save while reading has failed: the failure
	// is kept for Finish once, not once for every save that fails.
	saveFailed bool

	// askedID and askedPath are the Id and the FilePath of the record of the
	// book that the user is asked about, whether to remove it, and
	// askedTitle its title. The record is found by them when the answer
	// comes, not by its row: the rows of a list sorted by Done can move
	// while the question is open (a save while reading falls due).
	askedID    string
	askedPath  string
	askedTitle string

	// gone holds the FilePath of every record whose book file is gone, as
	// far as the session knows (see gone.go). fileChecks brings what the
	// look at the files finds; nil once it has all been taken.
	// fileChecksWaited is set once the list has waited for it.
	gone             map[string]bool
	fileChecks       <-chan fileState
	fileChecksWaited bool

	// search is the last search in the book, which n and N repeat
	// (search.go). folded are the lines of the book with their letter case
	// folded by fold, for the book whose first line foldedOf is.
	search   lastSearch
	folded   []string
	foldedOf *fbutils.Line
	fold     runeFolder

	// failures are what could not be saved while the display was there:
	// a book that could not be added to the library when it was opened, the
	// progress of a book that was replaced by another one from the library.
	// Nothing can be printed then, so Finish returns them.
	failures []error
}

// NewSession begins a session with these settings. It reads the last opened
// book and where it was left. The library shows its times in the local time
// zone.
func NewSession(conf *cf.Config) *Session {
	s := &Session{conf: *conf, saved: conf.ReadLastFileInfo(), zone: time.Local, now: time.Now, lastTop: -1}
	if info, err := os.Stat(filepath.Join(conf.Dir(), common.LASTFILE)); err == nil {
		s.lastSaved = info.ModTime()
	}
	return s
}

// OpenLibrary opens the library and reads it, if the settings have it on;
// without it the session has no library. The error is the one of db.InitDb:
// a *db.SkippedRecordsError is a warning and leaves a library that can be
// used.
//
// The records that earlier versions saved under other spellings of the
// names of their books are moved to the stored names then, and the records
// of one book are merged into one (see tidyLibrary). What cannot be changed
// does not keep the library from being used; Finish tells it.
func (s *Session) OpenLibrary() error {
	if !s.conf.UseDb {
		return nil
	}

	library, err := db.InitDb(s.conf.Dir())
	s.library = library
	s.failures = append(s.failures, s.tidyLibrary())
	s.checkFiles()
	return err
}

// ChooseBook decides which book to open at startup: the one given on the
// command line (argFile, see ResolveBookPath) or, without an argument, the
// last opened one. It returns the open path of the book, and keeps its
// stored name as that of the book of the session (see BookStoredPath).
func (s *Session) ChooseBook(argFile string) string {
	if argFile == "" {
		argFile = s.saved.File
	}

	fileName := BookOpenPath(&s.conf, argFile)
	s.file = BookStoredPath(&s.conf, fileName)

	return fileName
}

// BookView is what the reader shows of the book that is open.
type BookView struct {
	// Lines is the number of lines of the book, more than 0. The text of a
	// line is BookLine's.
	Lines int
	// Position is the line at the top of the reader, from 0 to Lines-1.
	Position int
	// Title is the title of the reader for this line.
	Title string
	// Notice is what the reader shows below the last line of a book that
	// was read only in part (see DamagedBookError.Notice); empty for a
	// book that was read to its end.
	Notice string
	// PlaceNotice is what the bottom line of the reader says until the next
	// key: that the place the book opened at is a guess (GuessNotice). It is
	// in the first view of a book only; empty in every other.
	PlaceNotice string
	// Pages is the number of pages the reader shows side by side, 1 or 2,
	// and PageWidth the width of each in characters, which the lines are
	// formatted for (PageLayout). The text runs down the first page and on
	// at the top of the next. PageMargin is the number of empty columns at
	// each side of a page, between it and the frame or the gap between the
	// pages (readerMargin, issue #187).
	Pages      int
	PageWidth  int
	PageMargin int
	// EndMark is the line shown below the last line of the book
	// (readerEndMark, issue #227), as the settings give it; empty for none.
	// It is no part of the book: its row is there whatever it says, so the
	// rows of the book and the place in it do not depend on it.
	EndMark string
}

// showAt makes position the line the book is read at, and place the place
// it holds, and returns what the reader shows then.
func (s *Session) showAt(position int, place common.Place) BookView {
	s.position = position
	s.place = place
	s.length = len(s.lines)
	s.tried = false
	s.lastTop = -1
	s.goneToPending, s.entryHeld = false, false

	return s.view()
}

// view returns what the reader shows of the book at the line it is read at.
func (s *Session) view() BookView {
	view := BookView{
		Lines:      s.length,
		Position:   s.position,
		Title:      s.topLine(s.position, s.length),
		Pages:      max(s.pages, 1),
		PageWidth:  s.width,
		PageMargin: s.margin,
		EndMark:    s.conf.EndMark.Text(),
		// told once
		PlaceNotice: s.placeNotice,
	}
	s.placeNotice = ""
	if s.book.damage != nil {
		view.Notice = s.book.damage.Notice()
	}
	return view
}

// Start opens the book of ChooseBook, which was read with ReadBook, in a
// reader whose text is width characters wide in all and rows rows high (0
// where the reader shows none of it), and returns what the reader shows: the
// book at the line it was left at. The width is shared by the pages the
// setting and the width give (PageLayout), and the book is formatted for the
// width of one.
//
// If the book cannot be formatted an error is returned, and the session has
// no book to save anything of. A book that is shown is in the library from
// then on, not only after it is closed, and the last file names it at the
// place it opened at, so that a program that dies before the next save
// does not reopen the book read before; reading goes on if either cannot be
// written, and Finish returns why.
func (s *Session) Start(book *Book, width, rows int) (BookView, error) {
	s.rows = rows
	if err := s.setBook(book, s.layout(width)); err != nil {
		return BookView{}, err
	}
	// the position is read from the last file and from the library
	s.restorePosition(book.FileName)
	view := s.showAt(s.position, s.place)

	s.failures = append(s.failures, s.savePlace())

	return view, nil
}

// ReaderMoved tells the session that a key moved the reader, or tried to
// move it where the text could not go: topLine is the line at its top now,
// from 0, of totalLines lines. It returns the title of the reader for that
// line.
//
// A new place is saved saveInterval after the first move that is not saved
// yet, at the latest (see SaveWait); later moves do not put that off. A key
// that did not move the reader has nothing to save.
func (s *Session) ReaderMoved(topLine, totalLines int) string {
	s.tried = true
	if topLine != s.position || totalLines != s.length {
		s.position = topLine
		s.length = totalLines
		s.place = s.rowPlace(topLine)
		s.entryHeld = false
		if !s.moved {
			s.moved, s.movedAt = true, s.now()
		}
	}

	return s.topLine(topLine, totalLines)
}

// ReaderHeld tells the session the last line that may be at the top of the
// reader now, lastTop, and the line at its top, topLine: the line the
// session gave, or lastTop where that was past it. It returns the title of
// the reader for that line. The display tells it after every view the
// session gives (Start, ReaderResized, GoToEntry, Configure, a book of the
// library), as the last position depends on how the display draws the end
// of the book (readerEndSpace, issue #227).
//
// Holding the line back is no move: nothing falls due to be saved, and a
// book that was only opened does not count as tried (see completed). The
// place stays the one the reader was at: a terminal made taller for a
// while, or a width at which the book fits, does not lose it, and the next
// view at another size starts from it and is held again there. An entry of
// the table of contents gone to that is held back stays the entry the
// reader is in until the text moves, though its line is not at the top
// (CurrentEntry).
func (s *Session) ReaderHeld(topLine, lastTop int) string {
	s.lastTop = lastTop
	if s.goneToPending {
		s.goneToPending, s.entryHeld = false, topLine != s.position
	}
	s.position = topLine

	return s.topLine(s.position, s.length)
}

// ReaderResized tells the session that the text of the reader is width
// characters wide in all and rows rows high from now on (issue #13), 0 rows
// while it shows none of the book, and returns what the reader shows then.
// The width can make one page two, or two pages one (PageLayout).
//
// At another page width than the one the book is formatted for, the book is
// formatted again for the new one, and the line at the top is the one that
// holds the place the book is read at: the same text stays at the top, as
// near as a line of the new width allows, however often the width changes
// (issue #118). The place itself does not change, so nothing is saved for
// a resize. A width the book cannot be formatted for (less than
// fb2text.MinWidth) leaves the book as it is.
func (s *Session) ReaderResized(width, rows int) BookView {
	s.rows = rows
	if width = s.layout(width); width != s.width && s.length > 0 {
		if lines, err := s.formatRows(&s.book, width); err == nil && len(lines) > 0 {
			s.lines, s.width = lines, width
			s.position = fbutils.RowOf(lines, s.place.Paragraph, s.place.Offset)
			s.length = len(lines)
		}

	} else if s.lastTop >= 0 && s.position == s.lastTop && s.length > 0 {
		// held at the last position with the place further on (ReaderHeld):
		// a taller terminal held it back, and a lower one may show it again
		s.position = max(s.position, fbutils.RowOf(s.lines, s.place.Paragraph, s.place.Offset))
	}

	return s.view()
}

// ReaderKeyAction tells the reader what a key press resulted in.
type ReaderKeyAction int

const (
	// ReaderKeyIgnored - the key is not one the application has a use for
	// in the reader: it is left to the display, which moves the text.
	ReaderKeyIgnored ReaderKeyAction = iota
	// ReaderKeyLibrary - show the library.
	ReaderKeyLibrary
)

// ReaderKey decides what a key does in the reader, apart from the keys that
// move the text. F2 shows the library, unless the library is off.
//
// Before the library is shown the place of the open book is saved, to the
// library and to the last file, so that its row shows where the reader is
// now and not where the book was opened: "Done", "Completed" if the reader
// is at the end, and the place of the row in a list sorted by them. That is
// the save while reading too: none falls due while the library is shown,
// where the reader does not move. Without a move since the last save only
// the library is asked, which writes nothing for a row that has not
// changed, and the last file is left alone: F2 pressed again and again
// writes nothing.
//
// If the save fails the row shows the place that was saved last. That is
// not told now: the save while reading is still due, and its timer can
// end while the library is shown, and move the row then; the place is
// saved again when the book is closed as well, and Finish tells if that
// fails too.
func (s *Session) ReaderKey(key Key) ReaderKeyAction {
	if key == KeyF2 && s.library != nil {
		if !s.moved {
			_ = s.recordBook()
		} else if s.savePlace() == nil {
			s.moved = false
		}
		return ReaderKeyLibrary
	}

	return ReaderKeyIgnored
}

// The methods below are for the library while it is shown. It is shown only
// when ReaderKey says so, so the session has a library then.

// LibraryList is the list of the library as a whole. What is in a row is
// LibraryCell's.
type LibraryList struct {
	// Books is the number of books in the list: those the filter lets
	// through.
	Books int
	// Title is the title of the library; the filter is in it.
	Title string
	// SortColumn is the column whose header shows that the list is sorted
	// by it, and SortOrder the order; -1 and SortNone if no header shows
	// anything (see LibrarySortMark). The library keeps its order while the
	// program runs, so a list that is shown again has to show it.
	SortColumn int
	SortOrder  SortOrder
	// Gone tells whether the book file of a record of the library is gone,
	// whatever the filter lets through: the rows of such books are marked
	// (see LibraryGone).
	Gone bool
}

// LibraryList returns the list of the library as it is now, with what the
// look at the book files has found so far: the first time it waits for
// that a little (see gone.go).
func (s *Session) LibraryList() LibraryList {
	col, order := LibrarySortMark(s.library)
	s.takeFileChecks()

	return LibraryList{
		Books:      len(s.library.FilteredBooks()),
		Title:      LibraryTitle(s.library.Filter()),
		SortColumn: col,
		SortOrder:  order,
		Gone:       s.anyGone(),
	}
}

// LibraryCell returns the text of a cell of the list of the library; see
// LibraryCellText.
func (s *Session) LibraryCell(row, col int) (string, bool) {
	return LibraryCellText(s.library, row, col, s.zone)
}

// LibraryCellEnd returns the end of the text of a cell of the list of the
// library that the table keeps when the cell is too narrow for the whole
// text; see GetBookColumnEnd. It is empty for a row outside the list.
func (s *Session) LibraryCellEnd(row, col int) string {
	book, ok := LibraryBookAt(s.library, row)
	if !ok {
		return ""
	}

	return GetBookColumnEnd(book, col)
}

// LibraryStatus returns the text for the bottom line of the library while
// the cell in this row and this column is the selected one; see
// LibraryStatusText. In the row of a book whose file is gone, GoneStatus is
// in front of it.
func (s *Session) LibraryStatus(row, col int) string {
	text := LibraryStatusText(s.library, row, col, s.zone)
	if col >= 0 && s.LibraryGone(row) {
		return strings.TrimRight(GoneStatus+text, " ")
	}

	return text
}

// SortLibrary sorts the list of the library by a column (see ApplySort) and
// returns the list as it is then.
func (s *Session) SortLibrary(col int, order SortOrder) LibraryList {
	ApplySort(s.library, col, order)

	return s.LibraryList()
}

// LibraryKeyResult tells the library what a key press resulted in.
type LibraryKeyResult struct {
	// Action is what the library does. It is never LibraryKeyOpen: the
	// book of the selected row is opened, or is not, before the result is
	// returned, and the library closes or stays as it is.
	Action LibraryKeyAction
	// List is the list as it is now, if Action is LibraryKeyFilterChanged.
	List LibraryList
	// Book is what the reader shows from now on, if the key opened another
	// book than the one that was open; nil if the reader stays as it is.
	Book *BookView
	// Err is what went wrong, to be told in the library, which stays open
	// for that.
	Err error
}

// LibraryKey decides what a key press in the library does, and does it; see
// HandleLibraryKey for the keys. ch is the character of a KeyChar. row is
// the selected row of the list and width the width of the text of the
// reader in characters; they are looked at for the key that opens a book.
//
// Enter opens the book of the selected row and closes the library:
//
//   - If that is the book that is open already, or there is no such row, the
//     library only closes.
//   - The progress of the book that was open is saved, and the book that is
//     open now is in the library and in the last file from now on, as after
//     Start.
//   - If the book cannot be read, the one that was open stays open, and the
//     library stays as well, to tell why (Err). If the progress of the open
//     book could not be saved either, Err tells both, the book first. Finish
//     does not repeat that: the progress is saved again then, and it tells
//     if that fails.
//   - If the progress of the book that was open could not be saved, or the
//     new one could not be recorded, the new book is open all the same. The
//     library stays to tell that, and Finish tells it again.
func (s *Session) LibraryKey(key Key, ch rune, row, width int) LibraryKeyResult {
	action := HandleLibraryKey(s.library, key, ch)
	switch action {
	case LibraryKeyFilterChanged:
		return LibraryKeyResult{Action: action, List: s.LibraryList()}
	case LibraryKeyOpen:
		return s.openLibraryBook(row, width)
	}

	return LibraryKeyResult{Action: action}
}

// openLibraryBook opens the book in a row of the library; see LibraryKey.
func (s *Session) openLibraryBook(row, width int) LibraryKeyResult {
	// The book is taken before the current one is saved: saving can move
	// rows if the list is sorted by progress.
	book, ok := LibraryBookAt(s.library, row)
	if !ok || SameBook(&s.conf, book.FilePath, s.file) {
		return LibraryKeyResult{Action: LibraryKeyClose}
	}

	saveErr := s.closeBook()
	position, place, err := s.prepareLibraryBook(book, s.layout(width))
	if err != nil {
		// The current book stays open. If its progress could not be saved
		// just now, that is told as well, after the reason the user asked
		// for (issue #106: it was dropped). It is not kept for Finish: the
		// progress is saved again when the book is closed, and Finish tells
		// if that fails too. Telling at the end about a failure that a later
		// save has made good would be a false alarm.
		return LibraryKeyResult{Action: LibraryKeyHandled, Err: JoinErrors(err, saveErr)}
	}
	view := s.showAt(position, place)

	// a book that cannot be recorded, or named in the last file, is
	// reported like a failed save
	saveErr = JoinErrors(saveErr, s.savePlace())
	if saveErr != nil {
		s.failures = append(s.failures, saveErr)
		return LibraryKeyResult{Action: LibraryKeyHandled, Book: &view, Err: saveErr}
	}

	return LibraryKeyResult{Action: LibraryKeyClose, Book: &view}
}

// AskRemoveBook is called when the user wants the book in a row of the
// library removed from it. If the book may be removed, ask is true and title
// is the title of the book: the user is to be asked whether to go on (see
// RemoveBookQuestion), and RemoveAskedBook removes the book then. If it may
// not, the error says why (see checkBookRemovable). Without such a row there
// is nothing to do, and nothing is returned.
func (s *Session) AskRemoveBook(row int) (title string, ask bool, err error) {
	book, ok := LibraryBookAt(s.library, row)
	if !ok {
		return "", false, nil
	}
	if err := s.checkBookRemovable(book); err != nil {
		return "", false, err
	}

	s.askedID, s.askedPath, s.askedTitle = book.Id, book.FilePath, book.Title

	return book.Title, true, nil
}

// AskedTitle returns the title of the book the user was last asked about
// (AskRemoveBook), for a display that has to put the question again while
// it is open.
func (s *Session) AskedTitle() string {
	return s.askedTitle
}

// RemoveAskedBook removes the book the user was asked about from the
// library, wherever its row is now. It returns the list as it is then, and
// an error if the book could not be removed: it is still in the list in that
// case. A book that is no longer in the list is not removed, nor is any
// other in its place, and the error says so.
//
// The book that is open in the reader is refused here as well as when the
// question is asked (checkBookRemovable): the library would delete it, as
// it does not know which book is open (db.FileDb.DeleteBookByIndex).
func (s *Session) RemoveAskedBook() (LibraryList, error) {
	books := s.library.FilteredBooks()
	row := slices.IndexFunc(books, func(b common.BookRecord) bool {
		return b.Id == s.askedID && b.FilePath == s.askedPath
	})
	if row < 0 {
		return s.LibraryList(), fmt.Errorf("'%s' is not in the list any more, and nothing was removed", s.askedTitle)
	}
	if err := s.checkBookRemovable(books[row]); err != nil {
		return s.LibraryList(), err
	}
	err := s.library.DeleteBookByIndex(row)

	return s.LibraryList(), err
}

// saveInterval is how long the place in the book may be left unsaved while
// reading. A program that is ended by something that gives it no chance to
// save - the power goes, the process is killed - loses no more than the
// reading of that time (issue #115).
const saveInterval = 30 * time.Second

// saveAfter is saveInterval, a variable for SaveAtOnce, or the shorter wait
// SaveIntervalEnv asks for.
var saveAfter = saveIntervalFrom(os.Getenv(SaveIntervalEnv))

// SaveIntervalEnv is a hook for the terminal tests, which run the program
// itself and cannot wait out saveInterval cheaply (#160): a Go duration
// from minSaveInterval up to saveInterval that the program, read once at
// its start, waits instead. It is not for readers and is told nowhere they
// look: not in -h, -paths, the settings file or the README.
const SaveIntervalEnv = "TERMREADER_TEST_SAVE_INTERVAL"

// minSaveInterval is the shortest wait SaveIntervalEnv is taken for: a
// save on every few moves of a key held down would only cost writes.
const minSaveInterval = 100 * time.Millisecond

// saveIntervalFrom returns the wait the value of SaveIntervalEnv asks for,
// or saveInterval for anything that is not a duration within the bounds:
// the hook can only shorten the wait, and a stray value is no error.
func saveIntervalFrom(value string) time.Duration {
	wait, err := time.ParseDuration(value)
	if err != nil || wait < minSaveInterval || wait > saveInterval {
		return saveInterval
	}
	return wait
}

// SaveAtOnce makes the save while reading due as soon as the reader has
// moved, for a test of a display, which cannot steer the clock of the
// session. restore puts the wait back. Not for two tests at once.
func SaveAtOnce() (restore func()) {
	saveAfter = 0
	return func() { saveAfter = saveInterval }
}

// SaveWait tells whether the place in the book has to be saved while
// reading, and in how much time: 0 if that is due now. Without a move since
// the last save there is nothing to save, and no time to wait for.
func (s *Session) SaveWait() (time.Duration, bool) {
	if !s.moved {
		return 0, false
	}
	return max(s.movedAt.Add(saveAfter).Sub(s.now()), 0), true
}

// SaveIfDue saves the place in the book if that is due (see SaveWait): to
// the last file, and to the library if it is on, as Finish does. A book
// that is at its end is marked as completed then, as it would be at the
// end of the program: it was read to the end, whenever that is saved.
//
// A save that fails does not stop the reading. The first failure is told
// by Finish; the place is tried again at the next move and at the end.
func (s *Session) SaveIfDue() {
	if wait, ok := s.SaveWait(); !ok || wait > 0 {
		return
	}
	if err := s.closeBook(); err != nil && !s.saveFailed {
		s.saveFailed = true
		s.failures = append(s.failures, err)
	}
}

// LastFileInfo returns what the session saves as the last opened book: the
// stored name of its book, the line it is read at, its number of lines, and
// the place it is read at, with its mark (savedPlace); no place while no
// book is shown.
func (s *Session) LastFileInfo() cf.LastFileInfo {
	last := cf.LastFileInfo{File: s.file, Position: s.position, Length: s.length}
	if s.length > 0 {
		place := s.savedPlace()
		last.Place = &place
	}
	return last
}

// Finish ends the session, after the display has closed: the book that is
// open and where it was left are saved for the next start, and to the
// library. The error tells everything that could not be saved, now or
// earlier in the session, on one line (see JoinErrors); nil if nothing went
// wrong.
func (s *Session) Finish() error {
	s.failures = append(s.failures, s.closeBook())

	return JoinErrors(s.failures...)
}

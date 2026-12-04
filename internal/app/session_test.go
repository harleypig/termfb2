package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/harleypig/termreader/internal/common"
	cf "github.com/harleypig/termreader/internal/config"
	"github.com/harleypig/termreader/internal/db"
	fbutils "github.com/harleypig/termreader/internal/fb2text"
)

// Tests for the session: what the display calls, one call for each thing the
// user does. The steps the calls are made of are tested where they are
// (logic_test.go, book_test.go, bookpath_test.go).

// A session shows the times of the library in the local time zone of the
// machine.
func TestNewSessionShowsLocalTimes(t *testing.T) {
	if s := sessionIn(t, t.TempDir(), true); s.zone != time.Local {
		t.Errorf("the zone of a new session is %v, want the local one", s.zone)
	}
}

func TestOpenLibrary(t *testing.T) {
	s := sessionIn(t, t.TempDir(), false)
	if err := s.OpenLibrary(); err != nil {
		t.Errorf("OpenLibrary with the library off: %v", err)
	}
	if s.library != nil {
		t.Error("the library was created although UseDb is false")
	}

	s.conf.UseDb = true
	if err := s.OpenLibrary(); err != nil {
		t.Errorf("OpenLibrary of a new library: %v", err)
	}
	if s.library == nil {
		t.Fatal("the library is nil although UseDb is true")
	}
	if n := len(s.library.FilteredBooks()); n != 0 {
		t.Errorf("new database has %d books, want 0", n)
	}
}

func TestOpenLibraryReportsDamagedLibrary(t *testing.T) {
	booksDir := filepath.Join(t.TempDir(), "conf", common.DBFILE, common.DBCOLLECTION)
	if err := os.MkdirAll(booksDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(booksDir, "corrupt.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	confDir := filepath.Dir(filepath.Dir(booksDir))

	// A damaged record is a warning: the library is there to be used.
	s := sessionIn(t, confDir, true)
	var skipped *db.SkippedRecordsError
	if err := s.OpenLibrary(); !errors.As(err, &skipped) {
		t.Errorf("OpenLibrary error = %v, want a *db.SkippedRecordsError", err)
	}
	if s.library == nil {
		t.Fatal("the library is nil next to a damaged record")
	}
	if n := len(s.library.FilteredBooks()); n != 0 {
		t.Errorf("library has %d books, want 0", n)
	}

	// A library that cannot be read at all is a failure: a file is where the
	// directory of the records must be.
	if err := os.RemoveAll(booksDir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(booksDir, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	s = sessionIn(t, confDir, true)
	if err := s.OpenLibrary(); err == nil || errors.As(err, &skipped) {
		t.Errorf("OpenLibrary error = %v, want a failure to read the library", err)
	}

	// With the library off its state does not matter.
	s = sessionIn(t, confDir, false)
	if err := s.OpenLibrary(); err != nil || s.library != nil {
		t.Errorf("library off: error %v, library %v; want neither", err, s.library)
	}
}

// A start shows the book from its first line, puts it into the library at
// once, and the next start continues where the reader was when the session
// finished.
func TestSessionStartAndFinish(t *testing.T) {
	for _, useDb := range []bool{true, false} {
		name := "library on"
		if !useDb {
			name = "library off"
		}
		t.Run(name, func(t *testing.T) {
			confDir := t.TempDir()
			bookPath := sampleBookPath(t)

			s, view := startSession(t, confDir, bookPath, useDb)
			// the reader is moved to line 5 below
			if view.Lines < 6 {
				t.Fatalf("the sample book has %d lines at width 60, the test needs 6", view.Lines)
			}
			info := fbutils.BookInfo{
				FirstName: "Jane", LastName: "Doe", Title: "Sample Book",
				Sequence: "Samples", Language: "en", Genre: "sf",
			}
			if want := (BookView{Lines: view.Lines, Position: 0, Title: ReaderTitle(0, view.Lines, info), Pages: 1, PageWidth: 60, EndMark: cf.DefaultEndMark}); view != want {
				t.Errorf("the reader shows %+v, want %+v", view, want)
			}
			if s.BookLine(0) == "" && s.BookLine(1) == "" || s.BookLine(view.Lines) != "" {
				t.Errorf("the lines of the book are not the %d the reader was told of", view.Lines)
			}
			if got, want := s.LastFileInfo(), (cf.LastFileInfo{File: bookPath, Position: 0, Length: view.Lines, Place: placeOf(s, 0)}); !reflect.DeepEqual(got, want) {
				t.Errorf("the session would save %+v, want %+v", got, want)
			}
			// in the library before anything is read, and in the last file
			// (#160: a program that dies before the next save reopens this
			// book, not the one read before)
			if useDb {
				if b, found := s.library.BookByFilePath(bookPath); !found || b.LineLast != 0 || b.LineTotal != view.Lines {
					t.Errorf("library record after the start = %+v (found %v), want the book at 0/%d", b, found, view.Lines)
				}
			}
			if got, want := s.conf.ReadLastFileInfo(), (cf.LastFileInfo{File: bookPath, Position: 0, Length: view.Lines, Place: placeOf(s, 0)}); !reflect.DeepEqual(got, want) {
				t.Errorf("the last file holds %+v after the start, want %+v", got, want)
			}

			// the reader moves: the title follows, nothing is saved
			if got, want := s.ReaderMoved(5, view.Lines), ReaderTitle(5, view.Lines, info); got != want {
				t.Errorf("title after a move = %q, want %q", got, want)
			}
			if err := s.Finish(); err != nil {
				t.Fatalf("Finish: %v", err)
			}
			if got, want := s.conf.ReadLastFileInfo(), (cf.LastFileInfo{File: bookPath, Position: 5, Length: view.Lines, Place: placeOf(s, 5)}); !reflect.DeepEqual(got, want) {
				t.Errorf("the last file holds %+v, want %+v", got, want)
			}

			// the next start, without an argument
			again, view2 := startSession(t, confDir, "", useDb)
			if want := (BookView{Lines: view.Lines, Position: 5, Title: ReaderTitle(5, view.Lines, info), Pages: 1, PageWidth: 60, EndMark: cf.DefaultEndMark}); view2 != want {
				t.Errorf("the reader shows %+v after a restart, want %+v", view2, want)
			}
			if useDb {
				if books := again.library.FilteredBooks(); len(books) != 1 || books[0].LineLast != 5 {
					t.Errorf("library after a restart = %+v, want the one book at line 5", books)
				}
			} else if again.library != nil {
				t.Error("the session has a library although it is off")
			}
		})
	}
}

// A book that cannot be formatted is not shown, and nothing of it is saved.
func TestSessionStartBookCannotBeFormatted(t *testing.T) {
	confDir := t.TempDir()
	s := sessionIn(t, confDir, true)
	book, err := ReadBook(s.ChooseBook(sampleBookPath(t)))
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeDb{}
	s.library = fake

	view, err := s.Start(book, fbutils.MinWidth-1, 0)
	if err == nil {
		t.Fatal("Start in a reader that is too narrow returned no error")
	}
	if view != (BookView{}) || s.BookLine(0) != "" {
		t.Errorf("a book is shown although it could not be formatted: %+v, first line %q", view, s.BookLine(0))
	}
	if fake.updates != 0 {
		t.Errorf("the library was written %d time(s)", fake.updates)
	}
	if s.LastFileInfo().Length != 0 {
		t.Errorf("the session would save %+v, want no lines so that nothing is saved", s.LastFileInfo())
	}
}

// A book that cannot be put into the library when it is opened is read all
// the same. The failure waits until the session is finished, and is told
// once although the library cannot be written then either.
func TestSessionStartReportsLibraryFailureAtFinish(t *testing.T) {
	confDir := t.TempDir()
	s := sessionIn(t, confDir, true)
	book, err := ReadBook(s.ChooseBook(sampleBookPath(t)))
	if err != nil {
		t.Fatal(err)
	}
	libraryErr := errors.New("library is read-only")
	fake := &fakeDb{updateErr: libraryErr}
	s.library = fake

	view, err := s.Start(book, 60, 0)
	if err != nil || view.Lines == 0 {
		t.Fatalf("Start: %+v, error %v; want the book and no error", view, err)
	}
	if fake.updates != 1 {
		t.Errorf("the library was asked %d time(s) at the start, want once", fake.updates)
	}

	err = s.Finish()
	if err != libraryErr {
		t.Errorf("Finish error = %v, want the error of the library itself, once", err)
	}
	if fake.updates != 2 {
		t.Errorf("the library was asked %d time(s) in all, want twice", fake.updates)
	}
	// the other half of the progress is saved
	if got := s.conf.ReadLastFileInfo(); got.File != sampleBookPath(t) || got.Length != view.Lines {
		t.Errorf("the last file holds %+v", got)
	}
}

func TestReaderKey(t *testing.T) {
	keys := []Key{KeyOther, KeyChar, KeyBackspace, KeyCtrlU, KeyEscape, KeyEnter, KeyF2}

	// F2 shows the library, and no other key does anything.
	withLibrary := &Session{library: &fakeDb{}}
	for _, key := range keys {
		want := ReaderKeyIgnored
		if key == KeyF2 {
			want = ReaderKeyLibrary
		}
		if got := withLibrary.ReaderKey(key); got != want {
			t.Errorf("library on: ReaderKey(%v) = %v, want %v", key, got, want)
		}
	}

	// With the library off there is nothing to show.
	for _, key := range keys {
		if got := (&Session{}).ReaderKey(key); got != ReaderKeyIgnored {
			t.Errorf("library off: ReaderKey(%v) = %v, want it ignored", key, got)
		}
	}
}

// The row of the open book shows where the reader is when the library is
// opened, not where the book was opened (issue #37): F2 saves the place.
func TestReaderKeyLibraryShowsTheOpenBookWhereItIsRead(t *testing.T) {
	const doneCol, completedCol = 2, 7
	bookPath := sampleBookPath(t)
	s, view := startSession(t, t.TempDir(), bookPath, true)
	last := view.Lines - 1

	tests := []struct {
		name          string
		position      int
		withCompleted bool
	}{
		{"moved down", 5, false},
		{"at the end", last, true},
		// Completed stays once it is set
		{"back to the start", 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s.ReaderMoved(tt.position, view.Lines)
			if got := s.ReaderKey(KeyF2); got != ReaderKeyLibrary {
				t.Fatalf("ReaderKey(F2) = %v, want the library", got)
			}
			row := rowOf(t, s, bookPath)
			want := fmt.Sprintf("%v%%", common.PercentRead(tt.position, view.Lines))
			if got, _ := s.LibraryCell(row, doneCol); got != want {
				t.Errorf("Done = %q, want %q", got, want)
			}
			if got, _ := s.LibraryCell(row, completedCol); (got != "") != tt.withCompleted {
				t.Errorf("Completed = %q, want it set: %v", got, tt.withCompleted)
			}
		})
	}
}

// The save at F2 can move the open book in a list sorted by progress. That
// happens before the list is shown, so Enter takes the book that is shown in
// the row (pull request #45 fixed a wrong row after such a move).
func TestReaderKeyLibrarySortedByProgress(t *testing.T) {
	confDir := t.TempDir()
	first, second := twoBooks(t)

	// the second book was read up to line 3
	s, _ := startSession(t, confDir, second, true)
	s.ReaderMoved(3, s.length)
	if err := s.Finish(); err != nil {
		t.Fatal(err)
	}

	s, view := startSession(t, confDir, first, true)
	s.SortLibrary(2, SortDesc)
	if rowOf(t, s, first) != 1 {
		t.Fatalf("at 0%% the open book is not after the other one: %+v", s.library.FilteredBooks())
	}

	s.ReaderMoved(view.Lines-1, view.Lines)
	s.ReaderKey(KeyF2)
	if got := rowOf(t, s, first); got != 0 {
		t.Errorf("at the end the open book is in row %d, want 0", got)
	}
	if got := s.LibraryKey(KeyEnter, 0, 1, 60); got.Book == nil || s.LastFileInfo().File != second {
		t.Errorf("Enter on row 1: %+v, the open book is %q; want %q", got, s.LastFileInfo().File, second)
	}
}

// A save at F2 that fails does not keep the library from opening, and is not
// told at the end when the save at the end works.
func TestReaderKeyLibrarySaveFails(t *testing.T) {
	s, view := startSession(t, t.TempDir(), sampleBookPath(t), false)
	libraryErr := errors.New("library is read-only")
	fake := &fakeDb{updateErr: libraryErr}
	s.library = fake

	s.ReaderMoved(5, view.Lines)
	if got := s.ReaderKey(KeyF2); got != ReaderKeyLibrary {
		t.Errorf("ReaderKey(F2) with a library that cannot be written = %v, want the library", got)
	}
	if fake.updates != 1 || fake.lastPosition != 5 || fake.lastLength != view.Lines {
		t.Errorf("the library was asked %d time(s), last for %d/%d; want once, for 5/%d",
			fake.updates, fake.lastPosition, fake.lastLength, view.Lines)
	}

	fake.updateErr = nil
	if err := s.Finish(); err != nil {
		t.Errorf("Finish error = %v, want none: the save at the end worked", err)
	}
}

// The keys of the library that do not open a book: the session does what
// HandleLibraryKey decides, and gives the list along when it has changed.
func TestSessionLibraryKeyFilter(t *testing.T) {
	fake := &fakeDb{books: []common.BookRecord{{Title: "War and Peace"}, {Title: "Villette"}}}
	s := &Session{library: fake}
	// the list of the two books, never sorted, under a title
	list := func(title string) LibraryList {
		return LibraryList{Books: 2, Title: title, SortColumn: -1, SortOrder: SortNone}
	}

	tests := []struct {
		name string
		key  Key
		ch   rune
		want LibraryKeyResult
	}{
		{"a character", KeyChar, 'w', LibraryKeyResult{Action: LibraryKeyFilterChanged, List: list("Book list [w]")}},
		{"another one", KeyChar, 'a', LibraryKeyResult{Action: LibraryKeyFilterChanged, List: list("Book list [wa]")}},
		{"backspace", KeyBackspace, 0, LibraryKeyResult{Action: LibraryKeyFilterChanged, List: list("Book list [w]")}},
		{"a key of the table", KeyOther, 0, LibraryKeyResult{Action: LibraryKeyIgnored}},
		{"F2, which opened it, closes it (#37)", KeyF2, 0, LibraryKeyResult{Action: LibraryKeyClose}},
		{"clear", KeyCtrlU, 0, LibraryKeyResult{Action: LibraryKeyFilterChanged, List: list("Book list []")}},
		{"clear again", KeyCtrlU, 0, LibraryKeyResult{Action: LibraryKeyHandled}},
		{"escape", KeyEscape, 0, LibraryKeyResult{Action: LibraryKeyClose}},
	}
	for _, tt := range tests {
		// the row and the width are for Enter only
		if got := s.LibraryKey(tt.key, tt.ch, 1, 60); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %+v, want %+v", tt.name, got, tt.want)
		}
	}
	if fake.updates != 0 || len(fake.deleted) != 0 {
		t.Errorf("the library was written: %d updates, deleted %v", fake.updates, fake.deleted)
	}
}

// Enter opens the book of the selected row: the progress of the book that
// was open is saved, the new one is shown from the line saved for it, and
// the library closes.
func TestSessionLibraryKeyOpensBook(t *testing.T) {
	confDir := t.TempDir()
	first, second := twoBooks(t)

	// the second book was read before, to line 4
	s, view := startSession(t, confDir, second, true)
	s.ReaderMoved(4, view.Lines)
	if err := s.Finish(); err != nil {
		t.Fatal(err)
	}

	s, view = startSession(t, confDir, first, true)
	lines := view.Lines
	s.ReaderMoved(2, lines)

	got := s.LibraryKey(KeyEnter, 0, rowOf(t, s, second), 60)
	if got.Action != LibraryKeyClose || got.Err != nil || got.Book == nil {
		t.Fatalf("Enter on another book: %+v, want the library closed, a book to show and no error", got)
	}
	if want := (BookView{Lines: lines, Position: 4, Title: ReaderTitle(4, lines, s.book.Info), Pages: 1, PageWidth: 60, EndMark: cf.DefaultEndMark}); *got.Book != want {
		t.Errorf("the reader shows %+v, want %+v", *got.Book, want)
	}
	if got, want := s.LastFileInfo(), (cf.LastFileInfo{File: second, Position: 4, Length: lines, Place: placeOf(s, 4)}); !reflect.DeepEqual(got, want) {
		t.Errorf("the session would save %+v, want %+v", got, want)
	}
	// the book that was open is saved where it was left
	if b, _ := s.library.BookByFilePath(first); b.LineLast != 2 || b.LineTotal != lines {
		t.Errorf("library record of the book that was open = %d/%d, want 2/%d", b.LineLast, b.LineTotal, lines)
	}
	// and the last file names the book opened, at the line saved for it,
	// at once (#160): a program that dies now reopens the second book
	if got, want := s.conf.ReadLastFileInfo(), (cf.LastFileInfo{File: second, Position: 4, Length: lines, Place: placeOf(s, 4)}); !reflect.DeepEqual(got, want) {
		t.Errorf("the last file holds %+v, want %+v", got, want)
	}
	if err := s.Finish(); err != nil {
		t.Errorf("Finish: %v", err)
	}
	if got := s.conf.ReadLastFileInfo(); got.File != second || got.Position != 4 {
		t.Errorf("the last file holds %+v after the session, want the second book at line 4", got)
	}
}

// A book opened from the command line that is not the last one read is
// named in the last file at once, at the line saved for it (#160): a
// program that dies before the next save reopens it, not the book read
// before. Opened and not moved in, it keeps its place and is not read.
//
// Goes red if the start leaves the last file naming the book read before,
// or writes the book there at line 0 or marks it completed.
func TestSessionStartNamesTheBookInTheLastFile(t *testing.T) {
	confDir := t.TempDir()
	first, second := twoBooks(t)

	s, view := startSession(t, confDir, second, true)
	s.ReaderMoved(4, view.Lines)
	if err := s.Finish(); err != nil {
		t.Fatal(err)
	}
	s, _ = startSession(t, confDir, first, true)
	s.ReaderMoved(2, view.Lines)
	if err := s.Finish(); err != nil {
		t.Fatal(err)
	}

	s, _ = startSession(t, confDir, second, true)
	if got, want := s.conf.ReadLastFileInfo(), (cf.LastFileInfo{File: second, Position: 4, Length: view.Lines, Place: placeOf(s, 4)}); !reflect.DeepEqual(got, want) {
		t.Errorf("the last file holds %+v after the start, want %+v", got, want)
	}
	if b, _ := s.library.BookByFilePath(second); b.LineLast != 4 || b.Completed != "" {
		t.Errorf("the record of the book opened is %+v, want line 4 and not completed", b)
	}
	if b, _ := s.library.BookByFilePath(first); b.LineLast != 2 {
		t.Errorf("the record of the book read before is at line %d, want 2", b.LineLast)
	}
	if err := s.Finish(); err != nil {
		t.Errorf("Finish: %v", err)
	}
}

// Enter on the book that is open, or without a row, only closes the
// library: nothing is read and nothing is saved.
func TestSessionLibraryKeyOnTheOpenBook(t *testing.T) {
	bookPath := sampleBookPath(t)
	fake := &fakeDb{books: []common.BookRecord{{FilePath: bookPath, LineLast: 9, LineTotal: 10}}}
	s := &Session{library: fake, file: bookPath, position: 3, length: 50, lines: rowsOf("a line")}
	before := s.LastFileInfo()

	for _, row := range []int{0, 1, -1} {
		got := s.LibraryKey(KeyEnter, 0, row, 60)
		if !reflect.DeepEqual(got, LibraryKeyResult{Action: LibraryKeyClose}) {
			t.Errorf("row %d: %+v, want the library closed and nothing else", row, got)
		}
		if !reflect.DeepEqual(s.LastFileInfo(), before) || s.BookLine(0) != "a line" || fake.updates != 0 {
			t.Errorf("row %d: the session was changed (%+v, %q) or the library written (%d)",
				row, s.LastFileInfo(), s.BookLine(0), fake.updates)
		}
	}
}

// A book that cannot be read: the one that was open stays, and so does the
// library, to tell why. The failure is not one of saving, so Finish has
// nothing to tell.
func TestSessionLibraryKeyBookCannotBeRead(t *testing.T) {
	confDir := t.TempDir()
	bookPath := sampleBookPath(t)
	missing := filepath.Join(t.TempDir(), "missing.fb2")

	s, view := startSession(t, confDir, bookPath, false)
	fake := &fakeDb{books: []common.BookRecord{{FilePath: missing, LineLast: 7, LineTotal: 70}}}
	s.library = fake
	s.ReaderMoved(3, view.Lines)
	before, firstLine := s.LastFileInfo(), s.BookLine(0)

	got := s.LibraryKey(KeyEnter, 0, 0, 60)
	if got.Action != LibraryKeyHandled || got.Book != nil || !errors.Is(got.Err, fs.ErrNotExist) {
		t.Errorf("Enter on a missing book: %+v, want the library kept open with the error and no book to show", got)
	}
	if !reflect.DeepEqual(s.LastFileInfo(), before) || s.BookLine(0) != firstLine {
		t.Errorf("the open book was changed: %+v, want %+v", s.LastFileInfo(), before)
	}
	// the progress of the open book was saved before the other one was tried
	if fake.updates != 1 || fake.lastPath != bookPath || fake.lastPosition != 3 {
		t.Errorf("the library was asked %d time(s), last for %q at %d; want once for the open book at 3",
			fake.updates, fake.lastPath, fake.lastPosition)
	}
	if err := s.Finish(); err != nil {
		t.Errorf("Finish: %v", err)
	}
}

// A book that cannot be read while the progress of the open one cannot be
// saved either (#106): the library tells both, first why the book was not
// opened. The failed save was dropped without a word.
//
// The open book stays open, so its progress is saved again at the end. What
// Finish tells is how that goes: nothing if it works by then, the failure
// once if it still does not.
func TestSessionLibraryKeyBookCannotBeReadAndSaveFails(t *testing.T) {
	libraryErr := errors.New("library is read-only")

	open := func(t *testing.T) (*Session, *fakeDb) {
		t.Helper()
		bookPath := sampleBookPath(t)
		missing := filepath.Join(t.TempDir(), "missing.fb2")

		s, view := startSession(t, t.TempDir(), bookPath, false)
		fake := &fakeDb{
			books:     []common.BookRecord{{FilePath: missing, LineLast: 7, LineTotal: 70}},
			updateErr: libraryErr,
		}
		s.library = fake
		s.ReaderMoved(3, view.Lines)
		before, firstLine := s.LastFileInfo(), s.BookLine(0)

		got := s.LibraryKey(KeyEnter, 0, 0, 60)
		if got.Action != LibraryKeyHandled || got.Book != nil {
			t.Errorf("Enter on a missing book: %+v, want the library kept open and no book to show", got)
		}
		if !errors.Is(got.Err, fs.ErrNotExist) || !errors.Is(got.Err, libraryErr) {
			t.Errorf("error = %v, want both why the book was not opened and that the progress was not saved", got.Err)
		}
		// in the bottom line: the book the user asked for first
		status := StatusText(got.Err, 500)
		if !strings.HasPrefix(status, "cannot open book: ") || !strings.HasSuffix(status, "; "+libraryErr.Error()) {
			t.Errorf("status text = %q, want the book first and the failed save after it", status)
		}
		if !reflect.DeepEqual(s.LastFileInfo(), before) || s.BookLine(0) != firstLine {
			t.Errorf("the open book was changed: %+v, want %+v", s.LastFileInfo(), before)
		}
		// the save was tried, once, for the open book
		if fake.updates != 1 || fake.lastPath != bookPath || fake.lastPosition != 3 {
			t.Errorf("the library was asked %d time(s), last for %q at %d; want once for the open book at 3",
				fake.updates, fake.lastPath, fake.lastPosition)
		}
		return s, fake
	}

	t.Run("the save works at the end", func(t *testing.T) {
		s, fake := open(t)
		fake.updateErr = nil
		if err := s.Finish(); err != nil {
			t.Errorf("Finish: %v, want nothing: the progress is saved now", err)
		}
		if fake.updates != 2 || fake.lastPosition != 3 {
			t.Errorf("the library was asked %d time(s), last at %d; want a second time at 3", fake.updates, fake.lastPosition)
		}
	})

	t.Run("the save still fails at the end", func(t *testing.T) {
		s, _ := open(t)
		if err := s.Finish(); err != libraryErr {
			t.Errorf("Finish error = %v, want the failure of the library, once", err)
		}
	})
}

// The progress of the book that was open cannot be saved, or the new book
// cannot be recorded: the new book is open, the library stays to tell what
// went wrong, and Finish tells it again.
func TestSessionLibraryKeyReportsSaveFailure(t *testing.T) {
	confDir := t.TempDir()
	first, second := twoBooks(t)

	s, view := startSession(t, confDir, first, false)
	libraryErr := errors.New("library is read-only")
	fake := &fakeDb{
		books:     []common.BookRecord{{FilePath: second, LineLast: 6, LineTotal: view.Lines}},
		updateErr: libraryErr,
	}
	s.library = fake

	got := s.LibraryKey(KeyEnter, 0, 0, 60)
	if got.Action != LibraryKeyHandled || got.Err != libraryErr {
		t.Errorf("Enter with a library that cannot be written: %+v, want the library kept open with its error", got)
	}
	if got.Book == nil || got.Book.Position != 6 || got.Book.Lines != view.Lines {
		t.Fatalf("the reader shows %+v, want the new book at line 6", got.Book)
	}
	if got, want := s.LastFileInfo(), (cf.LastFileInfo{File: second, Position: 6, Length: view.Lines, Place: placeOf(s, 6)}); !reflect.DeepEqual(got, want) {
		t.Errorf("the session would save %+v, want %+v", got, want)
	}
	// once for the book that was open and once for the new one
	if fake.updates != 2 || fake.lastPath != second {
		t.Errorf("the library was asked %d time(s), last for %q; want twice, last for the new book", fake.updates, fake.lastPath)
	}

	fake.updateErr = nil
	if err := s.Finish(); err != libraryErr {
		t.Errorf("Finish error = %v, want the failure that was shown in the library", err)
	}
}

// The book is taken from the row before the one that was open is saved:
// saving can move the rows of a list that is sorted by progress.
func TestSessionLibraryKeyTakesTheRowBeforeSaving(t *testing.T) {
	confDir := t.TempDir()
	first, second := twoBooks(t)

	s, view := startSession(t, confDir, first, false)
	fake := &fakeDb{books: []common.BookRecord{
		{FilePath: first, LineTotal: view.Lines},
		{FilePath: second, LineTotal: view.Lines},
	}}
	// saving turns the list round
	fake.onUpdate = func() {
		fake.books = []common.BookRecord{fake.books[1], fake.books[0]}
	}
	s.library = fake

	got := s.LibraryKey(KeyEnter, 0, 1, 60)
	if got.Action != LibraryKeyClose || got.Book == nil || s.LastFileInfo().File != second {
		t.Errorf("Enter on the second row: %+v, the open book is %q; want the book that was in that row, %q",
			got, s.LastFileInfo().File, second)
	}
}

func TestSessionRemoveBook(t *testing.T) {
	dir := t.TempDir()
	open := filepath.Join(dir, "open.fb2")
	fake := &fakeDb{books: []common.BookRecord{
		{FilePath: filepath.Join(dir, "other.fb2"), Title: "Villette"},
		{FilePath: open, Title: "Sample Book"},
		{FilePath: filepath.Join(dir, "third.fb2"), Title: ""},
	}}
	s := &Session{library: fake, file: open}

	// no such row: nothing to ask and nothing to tell
	for _, row := range []int{-1, 3} {
		if title, ask, err := s.AskRemoveBook(row); title != "" || ask || err != nil {
			t.Errorf("row %d: title %q, ask %v, error %v; want nothing", row, title, ask, err)
		}
	}

	// the book that is open is not removed, and the user is not asked
	title, ask, err := s.AskRemoveBook(1)
	if ask || title != "" || err == nil ||
		err.Error() != "'Sample Book' is open in the reader and cannot be removed from the library" {
		t.Errorf("the open book: title %q, ask %v, error %v; want the reason only", title, ask, err)
	}

	// another book: the user is asked about it, and it is removed on a yes
	title, ask, err = s.AskRemoveBook(0)
	if title != "Villette" || !ask || err != nil {
		t.Errorf("another book: title %q, ask %v, error %v; want the question about Villette", title, ask, err)
	}
	if got := s.AskedTitle(); got != "Villette" {
		t.Errorf("AskedTitle = %q, want Villette", got)
	}
	if len(fake.deleted) != 0 {
		t.Errorf("rows %v were removed before the question was answered", fake.deleted)
	}
	list, err := s.RemoveAskedBook()
	if err != nil || !reflect.DeepEqual(fake.deleted, []int{0}) {
		t.Errorf("RemoveAskedBook: error %v, removed rows %v; want row 0", err, fake.deleted)
	}
	if want := (LibraryList{Books: 3, Title: "Book list []", SortColumn: -1}); list != want {
		t.Errorf("the list after removing = %+v, want what the library says: %+v", list, want)
	}

	// a book without a title is asked about like any other
	if title, ask, err := s.AskRemoveBook(2); title != "" || !ask || err != nil {
		t.Errorf("a book without a title: title %q, ask %v, error %v; want the question", title, ask, err)
	}

	// a book that cannot be removed stays in the list, and the error is told
	fake.deleteErr = errors.New("library is read-only")
	list, err = s.RemoveAskedBook()
	if err != fake.deleteErr || !reflect.DeepEqual(fake.deleted, []int{0, 2}) {
		t.Errorf("RemoveAskedBook: error %v, removed rows %v; want the error of the library for row 2", err, fake.deleted)
	}
	if list.Books != 3 {
		t.Errorf("the list after a failure has %d books, want the 3 the library has", list.Books)
	}
}

// The rows of a list sorted by Done can move while the question is open:
// the save at F2 failed (here the last file), so the save while reading,
// whose time was set before the library was shown, falls due then, and a
// resize since has brought the last line of the open book onto the screen,
// which takes it to 100%. Remove removes the book the question named,
// wherever its row is now (#160 - remove by book).
func TestRemoveAskedBookAfterTheRowsMoved(t *testing.T) {
	confDir := t.TempDir()
	first, second := twoBooks(t)

	// the second book was read half way
	s, view := startSession(t, confDir, second, true)
	s.ReaderMoved(view.Lines/2, view.Lines)
	if err := s.Finish(); err != nil {
		t.Fatal(err)
	}

	s, view = startSession(t, confDir, first, true)
	c := &clock{at: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	s.now = c.now
	s.ReaderMoved(view.Lines/4, view.Lines)
	restore := failLastFile(t, confDir)
	s.ReaderKey(KeyF2)
	restore()
	s.SortLibrary(2, SortDesc)
	if rowOf(t, s, second) != 0 || rowOf(t, s, first) != 1 {
		t.Fatalf("sorted by Done the half read book is not first: %+v", s.library.FilteredBooks())
	}

	if title, ask, err := s.AskRemoveBook(0); !ask || err != nil {
		t.Fatalf("AskRemoveBook(0) = %q, %v, %v; want the question", title, ask, err)
	}
	s.ReaderResized(60, view.Lines)
	c.at = c.at.Add(saveInterval)
	s.SaveIfDue()
	if rowOf(t, s, first) != 0 {
		t.Fatalf("the save did not move the open book to the top: %+v", s.library.FilteredBooks())
	}

	list, err := s.RemoveAskedBook()
	if err != nil || list.Books != 1 {
		t.Fatalf("RemoveAskedBook = %+v, %v; want one book left", list, err)
	}
	if _, found := s.library.BookByFilePath(second); found {
		t.Errorf("the book the question named, %s, is still in the library", second)
	}
	if _, found := s.library.BookByFilePath(first); !found {
		t.Errorf("the open book, %s, was removed in place of the one asked about", first)
	}
}

// A book that is no longer in the list when the question is answered is
// not removed, and no other book is removed in its place; the error says so.
func TestRemoveAskedBookThatIsGone(t *testing.T) {
	dir := t.TempDir()
	fake := &fakeDb{books: []common.BookRecord{
		{Id: "1", FilePath: filepath.Join(dir, "a.fb2"), Title: "Villette"},
		{Id: "2", FilePath: filepath.Join(dir, "b.fb2"), Title: "Shirley"},
	}}
	s := &Session{library: fake, file: filepath.Join(dir, "open.fb2")}

	if _, ask, err := s.AskRemoveBook(0); !ask || err != nil {
		t.Fatalf("AskRemoveBook(0) = %v, %v; want the question", ask, err)
	}
	fake.books = fake.books[1:]

	list, err := s.RemoveAskedBook()
	if len(fake.deleted) != 0 {
		t.Errorf("rows %v were removed; want none", fake.deleted)
	}
	want := "'Villette' is not in the list any more, and nothing was removed"
	if err == nil || err.Error() != want {
		t.Errorf("RemoveAskedBook error = %v, want %q", err, want)
	}
	if list.Books != 1 {
		t.Errorf("the list has %d books, want the 1 the library has", list.Books)
	}
}

// The asked book is the open book's neighbour, and the save that falls due
// while the question is open moves the open book past it, in either order
// of a list sorted by Done: up past it in descending order, down past it in
// ascending order. Either way the asked book is removed and the open book
// stays (#160 - remove by book). Red if Remove takes the asked row number:
// in both orders the open book holds that row by then.
func TestRemoveAskedBookNextToTheOpenBook(t *testing.T) {
	for _, tt := range []struct {
		name  string
		order SortOrder
		// the rows of the asked and of the open book before the save
		asked, open int
	}{
		{"descending", SortDesc, 0, 1},
		{"ascending", SortAsc, 1, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			confDir := t.TempDir()
			first, second := twoBooks(t)

			// second was read half way; first, the open book, a quarter
			s, view := startSession(t, confDir, second, true)
			s.ReaderMoved(view.Lines/2, view.Lines)
			if err := s.Finish(); err != nil {
				t.Fatal(err)
			}
			s, view = startSession(t, confDir, first, true)
			c := &clock{at: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
			s.now = c.now
			s.ReaderMoved(view.Lines/4, view.Lines)
			// the save at F2 fails, so the save while reading stays due
			restore := failLastFile(t, confDir)
			s.ReaderKey(KeyF2)
			restore()
			s.SortLibrary(2, tt.order)
			if rowOf(t, s, second) != tt.asked || rowOf(t, s, first) != tt.open {
				t.Fatalf("before the save: %+v", s.library.FilteredBooks())
			}

			if _, ask, err := s.AskRemoveBook(tt.asked); !ask || err != nil {
				t.Fatalf("AskRemoveBook(%d) = %v, %v; want the question", tt.asked, ask, err)
			}
			// the last line of the open book comes onto the screen, and
			// the save takes it to 100%
			s.ReaderResized(60, view.Lines)
			c.at = c.at.Add(saveInterval)
			s.SaveIfDue()
			if rowOf(t, s, first) != tt.asked {
				t.Fatalf("the save did not move the open book into the asked row: %+v", s.library.FilteredBooks())
			}

			if _, err := s.RemoveAskedBook(); err != nil {
				t.Fatal(err)
			}
			if _, found := s.library.BookByFilePath(second); found {
				t.Errorf("the asked book %s is still in the library", second)
			}
			if _, found := s.library.BookByFilePath(first); !found {
				t.Errorf("the open book %s was removed in place of the asked one", first)
			}
		})
	}
}

// removeLibrary returns a session over a real library of three records,
// sorted by title: Emma of the genre prose, Shirley and Villette of the
// genre zqgenre, a word no temporary path holds, for a filter that lets
// through only those two. No book is open. It returns the records' Ids too,
// by title.
func removeLibrary(t *testing.T, dir string) (*Session, map[string]string) {
	t.Helper()
	s := sessionIn(t, dir, true)
	if err := s.OpenLibrary(); err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, b := range []struct{ title, genre string }{
		{"Emma", "prose"}, {"Shirley", "zqgenre"}, {"Villette", "zqgenre"},
	} {
		path := filepath.Join(dir, b.title+".fb2")
		record := common.BookRecord{Title: b.title, Genre: b.genre}
		if err := s.library.SaveBookPlace(path, 0, 10, common.Place{}, false, false, &record); err != nil {
			t.Fatal(err)
		}
		saved, _ := s.library.BookByFilePath(path)
		ids[b.title] = saved.Id
	}
	s.library.SetSortMode(common.FIELD_TITLE, true)
	return s, ids
}

// libraryTitles returns the titles of the whole library, whatever the
// filter lets through, in the order of their names.
func libraryTitles(s *Session) string {
	var titles []string
	for _, b := range s.library.Books() {
		titles = append(titles, b.Title)
	}
	sort.Strings(titles)
	return strings.Join(titles, " ")
}

// A filter typed before the question: the row asked about is a row of the
// filtered list, and the book of that row is removed, not another (#160 -
// remove by book). Red if Remove looks the record up in the whole library
// and removes that index of the filtered list: Shirley is row 1 of the
// whole library sorted by title, and row 1 of the filtered list is
// Villette.
func TestRemoveAskedBookWithAFilter(t *testing.T) {
	dir := t.TempDir()
	s, _ := removeLibrary(t, dir)
	s.library.SetFilter("zqgenre")
	if title, ask, err := s.AskRemoveBook(0); !ask || err != nil || title != "Shirley" {
		t.Fatalf("AskRemoveBook(0) = %q, %v, %v; want Shirley", title, ask, err)
	}

	list, err := s.RemoveAskedBook()
	if err != nil || list.Books != 1 {
		t.Fatalf("RemoveAskedBook = %+v, %v; want one book left in the filtered list", list, err)
	}
	if got := libraryTitles(s); got != "Emma Villette" {
		t.Errorf("the library holds %q, want %q", got, "Emma Villette")
	}
}

// The record file of the asked book is deleted by hand while the question
// is open: Remove takes the book out of the list all the same, with no
// error, and no other book goes (#160 - remove by book). The library in
// memory is not read again, so the book is still in the list then. Red if
// the removal of a record whose file is gone failed (db.FileDb ignores
// fs.ErrNotExist there): the error would say the book could not be removed
// while the list still showed it.
func TestRemoveAskedBookWhoseRecordWasDeleted(t *testing.T) {
	dir := t.TempDir()
	s, ids := removeLibrary(t, dir)
	if title, ask, err := s.AskRemoveBook(1); !ask || err != nil || title != "Shirley" {
		t.Fatalf("AskRemoveBook(1) = %q, %v, %v; want Shirley", title, ask, err)
	}
	record := filepath.Join(dir, "book.db", "books", ids["Shirley"]+".json")
	if err := os.Remove(record); err != nil {
		t.Fatal(err)
	}

	if _, err := s.RemoveAskedBook(); err != nil {
		t.Fatalf("RemoveAskedBook: %v; want no error", err)
	}
	if got := libraryTitles(s); got != "Emma Villette" {
		t.Errorf("the library holds %q, want %q", got, "Emma Villette")
	}
	for _, title := range []string{"Emma", "Villette"} {
		if _, err := os.Stat(filepath.Join(dir, "book.db", "books", ids[title]+".json")); err != nil {
			t.Errorf("the record file of %s: %v", title, err)
		}
	}
}

// Two records of one path, which a reader running beside -add can leave
// until the library is next opened: the one asked about is removed, found
// by its Id, and the other stays (#160 - remove by book). Red if Remove
// found the record by its path alone: the first of the two, row 0, would
// go.
func TestRemoveAskedBookOfTwoRecordsOfOnePath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.fb2")
	fake := &fakeDb{books: []common.BookRecord{
		{Id: "1", FilePath: path, Title: "Villette"},
		{Id: "2", FilePath: path, Title: "Villette"},
	}}
	s := &Session{library: fake, file: filepath.Join(dir, "open.fb2")}

	if _, ask, err := s.AskRemoveBook(1); !ask || err != nil {
		t.Fatalf("AskRemoveBook(1) = %v, %v; want the question", ask, err)
	}
	if _, err := s.RemoveAskedBook(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fake.deleted, []int{1}) {
		t.Errorf("rows %v were removed; want [1], the record with Id 2", fake.deleted)
	}
}

func TestSessionLibraryList(t *testing.T) {
	fake := &fakeDb{
		books: []common.BookRecord{
			{FirstName: "Leo", LastName: "Tolstoy", Title: "War and Peace"},
			{FirstName: "Charlotte", LastName: "Bronte", Title: "Villette"},
		},
		filter: "e",
	}
	s := &Session{library: fake}

	if got, want := s.LibraryList(), (LibraryList{Books: 2, Title: "Book list [e]", SortColumn: -1}); got != want {
		t.Errorf("LibraryList = %+v, want %+v", got, want)
	}
	if text, ok := s.LibraryCell(1, 1); text != "Villette" || !ok {
		t.Errorf("LibraryCell(1, 1) = %q, %v; want Villette", text, ok)
	}
	if _, ok := s.LibraryCell(2, 1); ok {
		t.Error("LibraryCell found a row after the list")
	}
	fake.books[1].Sequence, fake.books[1].SequenceNumber = "Novels", "7"
	if got := s.LibraryCellEnd(1, 3); got != " #7" {
		t.Errorf("LibraryCellEnd(1, 3) = %q, want the number", got)
	}
	if got := s.LibraryCellEnd(2, 3); got != "" {
		t.Errorf("LibraryCellEnd after the list = %q, want nothing", got)
	}
	if got := s.LibraryStatus(0, 0); got != "Tolstoy, Leo" {
		t.Errorf("LibraryStatus(0, 0) = %q, want the author", got)
	}
	if got := s.LibraryStatus(-1, -1); got != "" {
		t.Errorf("LibraryStatus without a selected cell = %q, want nothing", got)
	}

	// the times are shown in the zone of the session
	s.zone = time.FixedZone("UTC+3", 3*60*60)
	fake.books[0].Added = "2026-11-30T18:14:45Z"
	if text, _ := s.LibraryCell(0, 6); text != "2026-11-30 21:14" {
		t.Errorf("LibraryCell(0, 6) in UTC+3 = %q, want 2026-11-30 21:14", text)
	}
	if got := s.LibraryStatus(0, 6); got != "2026-11-30 21:14" {
		t.Errorf("LibraryStatus(0, 6) in UTC+3 = %q, want 2026-11-30 21:14", got)
	}

	// sorting: the library is told, and the list comes back with the mark
	// for the header of the column; a list that is asked for later has it
	// too
	sorted := LibraryList{Books: 2, Title: "Book list [e]", SortColumn: 1, SortOrder: SortDesc}
	if got := s.SortLibrary(1, SortDesc); got != sorted {
		t.Errorf("SortLibrary = %+v, want %+v", got, sorted)
	}
	if want := []sortCall{{common.FIELD_TITLE, false}}; !reflect.DeepEqual(fake.sortCalls, want) {
		t.Errorf("the library was sorted %+v, want %+v", fake.sortCalls, want)
	}
	if got := s.LibraryList(); got != sorted {
		t.Errorf("LibraryList after sorting = %+v, want %+v", got, sorted)
	}
}

// A record that an earlier version saved under another spelling of the name
// of its book, and that was not moved when the library was opened, is moved
// to the stored name as soon as the book is opened, at the start and from
// the library, and keeps everything else it holds (#42).
func TestOpeningABookMovesItsOldRecord(t *testing.T) {
	confDir := t.TempDir()
	first, second := twoBooks(t)
	dir := filepath.Dir(first)
	oldFirst := rawPath(dir, ".", "x", "..", "first.fb2")
	oldSecond := rawPath(dir, ".", "second.fb2")

	// what an earlier version left behind
	old := sessionIn(t, confDir, true)
	if err := old.OpenLibrary(); err != nil {
		t.Fatal(err)
	}
	book, err := ReadBook(first)
	if err != nil {
		t.Fatal(err)
	}
	brec := BookRecordFromInfo(book.Info)
	for _, name := range []string{oldFirst, oldSecond} {
		if err := old.library.SaveBookPlace(name, 2, 10, common.Place{}, false, false, &brec); err != nil {
			t.Fatal(err)
		}
	}
	before := map[string]common.BookRecord{}
	for _, b := range old.library.Books() {
		before[b.FilePath] = b
	}

	// moved checks that the library on disk has the record of oldName under
	// newName, the same record but for its name and its place, and that the
	// record under stays is still there.
	moved := func(t *testing.T, oldName, newName, stays string) {
		t.Helper()
		reread, err := db.InitDb(old.conf.Dir())
		if err != nil {
			t.Fatal(err)
		}
		books := reread.Books()
		if len(books) != 2 {
			t.Fatalf("the library has %d records, want 2: %+v", len(books), books)
		}
		got, found := reread.BookByFilePath(newName)
		want := before[oldName]
		if !found || got.Id != want.Id || got.Added != want.Added || got.Title != want.Title {
			t.Errorf("record under %q = %+v (found %v), want the record of %q: %+v", newName, got, found, oldName, want)
		}
		if _, found := reread.BookByFilePath(stays); !found {
			t.Errorf("the record under %q is gone; it is not opened and stays", stays)
		}
	}

	// The library is read without OpenLibrary, as if moving the records
	// had failed when it was opened.
	s := sessionIn(t, confDir, true)
	book, err = ReadBook(s.ChooseBook(first))
	if err != nil {
		t.Fatal(err)
	}
	if s.library, err = db.InitDb(s.conf.Dir()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Start(book, 60, 0); err != nil {
		t.Fatal(err)
	}
	t.Run("at the start", func(t *testing.T) {
		moved(t, oldFirst, first, oldSecond)
	})

	t.Run("from the library", func(t *testing.T) {
		if got := s.LibraryKey(KeyEnter, 0, rowOf(t, s, oldSecond), 60); got.Book == nil || got.Err != nil {
			t.Fatalf("Enter on the row of the second book: %+v", got)
		}
		reread, err := db.InitDb(old.conf.Dir())
		if err != nil {
			t.Fatal(err)
		}
		if _, found := reread.BookByFilePath(oldSecond); found {
			t.Errorf("the record under %q is still there", oldSecond)
		}
		moved(t, oldSecond, second, first)
	})
}

// Enter opens the book of the row that was selected, also when saving the
// book that was open moves the rows (#42). F2 saves the place before the
// list is shown, so that save moves nothing as a rule; here it failed, and
// the save at Enter adds the open book to the top of the list.
func TestLibraryEnterTakesTheRowBeforeTheSave(t *testing.T) {
	first, second := twoBooks(t)
	s, _ := startSession(t, t.TempDir(), first, false)
	fake := &fakeDb{books: []common.BookRecord{{FilePath: second, Title: "second"}}}
	fake.onUpdate = func() {
		if len(fake.books) == 1 {
			fake.books = append([]common.BookRecord{{FilePath: first, Title: "first"}}, fake.books...)
		}
	}
	s.library = fake

	got := s.LibraryKey(KeyEnter, 0, 0, 60)
	if got.Book == nil || s.LastFileInfo().File != second {
		t.Errorf("Enter on row 0: %+v, the open book is %q; want %q", got, s.LastFileInfo().File, second)
	}
}

// Opening the library merges the records that an earlier version left for
// one book under two spellings, and moves a record under an old spelling to
// the stored name. A record that cannot be moved stays, the library is used
// all the same, and Finish tells why (#42).
func TestOpenLibraryTidiesOldRecords(t *testing.T) {
	confDir := t.TempDir()
	first, second := twoBooks(t)
	dir := filepath.Dir(first)
	third := filepath.Join(dir, "third.fb2")

	old := sessionIn(t, confDir, true)
	library, err := db.InitDb(old.conf.Dir())
	if err != nil {
		t.Fatal(err)
	}
	put := func(name string, line int, info common.BookRecord) common.BookRecord {
		t.Helper()
		if err := library.SaveBookPlace(name, line, 100, common.Place{}, false, false, &info); err != nil {
			t.Fatal(err)
		}
		b, _ := library.BookByFilePath(name)
		return b
	}
	// the first book twice; the record with the series is read less far
	added := put(rawPath(dir, ".", "first.fb2"), 10, common.BookRecord{Title: "First", Sequence: "Saga", SequenceNumber: "1"})
	further := put(rawPath(dir, "x", "..", "first.fb2"), 60, common.BookRecord{Title: "First"})
	moved := put(rawPath(dir, "x", "..", "second.fb2"), 5, common.BookRecord{Title: "Second"})
	blocked := put(rawPath(dir, ".", "third.fb2"), 7, common.BookRecord{Title: "Third"})
	// the record of the third book cannot be written
	recordsDir := filepath.Join(old.conf.Dir(), common.DBFILE, common.DBCOLLECTION)
	if err := os.Mkdir(filepath.Join(recordsDir, blocked.Id+".json.tmp"), 0o755); err != nil {
		t.Fatal(err)
	}

	s := sessionIn(t, confDir, true)
	if err := s.OpenLibrary(); err != nil {
		t.Fatalf("OpenLibrary: %v", err)
	}

	reread, err := db.InitDb(old.conf.Dir())
	if err != nil {
		t.Fatal(err)
	}
	for _, lib := range []struct {
		name string
		db   common.BookDb
	}{{"in memory", s.library}, {"on disk", reread}} {
		if books := lib.db.Books(); len(books) != 3 {
			t.Errorf("%s: %d records, want 3: %+v", lib.name, len(books), books)
		}
		want := further
		want.FilePath, want.Added = first, added.Added
		want.Sequence, want.SequenceNumber = "Saga", "1"
		if got, _ := lib.db.BookByFilePath(first); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: merged record\n got  %+v\n want %+v", lib.name, got, want)
		}
		want = moved
		want.FilePath = second
		if got, _ := lib.db.BookByFilePath(second); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: moved record\n got  %+v\n want %+v", lib.name, got, want)
		}
		if got, found := lib.db.BookByFilePath(blocked.FilePath); !found || !reflect.DeepEqual(got, blocked) {
			t.Errorf("%s: the record that cannot be written = %+v (found %v), want it as it was", lib.name, got, found)
		}
	}
	if _, found := s.libraryRecord(third); !found {
		t.Error("the record that could not be moved is not found under its old name")
	}

	// the record of the third book could not be written: that is told at
	// the end, although nothing else failed
	if err := s.Finish(); err == nil || !strings.Contains(err.Error(), third) {
		t.Errorf("Finish error = %v, want one that names %s", err, third)
	}
}

func TestChooseBook(t *testing.T) {
	check := func(t *testing.T, s *Session, argFile, wantFile, wantLastConf, wantStored string) {
		t.Helper()
		fileName := s.ChooseBook(argFile)
		if fileName != wantFile || s.saved.File != wantLastConf || s.file != wantStored {
			t.Errorf("got file %q, last %q, s.file %q; want %q, %q, %q",
				fileName, s.saved.File, s.file, wantFile, wantLastConf, wantStored)
		}
	}

	t.Run("no argument and no last book", func(t *testing.T) {
		check(t, &Session{}, "", "", "", "")
		check(t, &Session{conf: cf.Config{Portable: true, BinPath: t.TempDir()}}, "", "", "", "")
	})

	// A relative last book was written by an earlier version while running
	// from the directory of the executable. It is opened from there whatever
	// the current directory is now, and its stored name becomes canonical.
	t.Run("relative last book is opened from the executable directory", func(t *testing.T) {
		binPath := t.TempDir()
		t.Chdir(t.TempDir())
		last := filepath.Join(binPath, "last.fb2")
		check(t, &Session{saved: cf.LastFileInfo{File: "last.fb2"}, conf: cf.Config{BinPath: binPath}}, "", last, "last.fb2", last)
	})

	t.Run("relative last book stays relative in portable mode", func(t *testing.T) {
		binPath := t.TempDir()
		t.Chdir(t.TempDir())
		s := &Session{saved: cf.LastFileInfo{File: "books/last.fb2"}, conf: cf.Config{BinPath: binPath, Portable: true}}
		check(t, s, "", filepath.Join(binPath, "books", "last.fb2"), "books/last.fb2", "books/last.fb2")
	})

	t.Run("absolute last book is opened as it is", func(t *testing.T) {
		last := filepath.Join(t.TempDir(), "last.fb2")
		check(t, &Session{saved: cf.LastFileInfo{File: last}, conf: cf.Config{BinPath: t.TempDir()}}, "", last, last, last)
		check(t, &Session{saved: cf.LastFileInfo{File: last}, conf: cf.Config{BinPath: t.TempDir(), Portable: true}}, "", last, last, last)
	})

	t.Run("argument replaces the last book", func(t *testing.T) {
		binPath := t.TempDir()
		newBook := filepath.Join(t.TempDir(), "new.fb2")
		check(t, &Session{saved: cf.LastFileInfo{File: "last.fb2"}, conf: cf.Config{BinPath: binPath}}, newBook, newBook, "last.fb2", newBook)
	})

	// Before issue #7 a relative argument was kept relative when the
	// application was started from the directory of the executable.
	t.Run("argument from the executable directory", func(t *testing.T) {
		binPath := t.TempDir()
		t.Chdir(binPath)
		book := filepath.Join(binPath, "books", "new.fb2")
		arg := ResolveBookPath(filepath.Join("books", "new.fb2"))
		check(t, &Session{conf: cf.Config{BinPath: binPath}}, arg, book, "", book)
		check(t, &Session{conf: cf.Config{BinPath: binPath, Portable: true}}, arg, book, "", "books/new.fb2")
	})

	t.Run("argument outside the executable directory in portable mode", func(t *testing.T) {
		newBook := filepath.Join(t.TempDir(), "new.fb2")
		check(t, &Session{conf: cf.Config{BinPath: t.TempDir(), Portable: true}}, newBook, newBook, "", newBook)
	})
}

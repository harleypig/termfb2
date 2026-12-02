package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/harleypig/termreader/internal/common"
	fbutils "github.com/harleypig/termreader/internal/fb2text"
)

const sampleBook = "testdata/sample.fb2"

func checkSampleInfo(t *testing.T, info fbutils.BookInfo) {
	t.Helper()
	want := fbutils.BookInfo{
		FirstName: "Jane",
		LastName:  "Doe",
		Title:     "Sample Book",
		Sequence:  "Samples",
		// testdata/sample.fb2 is number 1 of its series
		SequenceNumber: "1",
		Language:       "en",
		Genre:          "sf",
	}
	if info != want {
		t.Errorf("book info = %+v, want %+v", info, want)
	}
}

func TestTitleForBook(t *testing.T) {
	tests := []struct {
		name string
		info fbutils.BookInfo
		want string
	}{
		{"full name", fbutils.BookInfo{FirstName: "Jane", LastName: "Doe", Title: "Sample"}, "J.Doe - Sample"},
		{"no first name", fbutils.BookInfo{LastName: "Doe", Title: "Sample"}, "Doe - Sample"},
		{"non-ASCII initial", fbutils.BookInfo{FirstName: "Лев", LastName: "Толстой", Title: "Война и мир"}, "Л.Толстой - Война и мир"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := TitleForBook(tt.info); got != tt.want {
				t.Errorf("TitleForBook() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGetBookColumnText(t *testing.T) {
	// seven hours behind UTC: the times show the day before
	zone := time.FixedZone("UTC-7", -7*60*60)
	book := common.BookRecord{
		FilePath:  "/books/sample.fb2",
		Added:     "2024-01-02T03:04:05Z",
		Completed: "2024-02-03T04:05:06Z",
		LineLast:  25,
		LineTotal: 200,
		FirstName: "Jane",
		LastName:  "Doe",
		Title:     "Sample Book",
		Sequence:  "Samples",
		Genre:     "sf",
	}
	want := []string{
		"Doe, Jane",
		"Sample Book",
		"13%", // line 26 of 200, as the reader's title shows it
		"Samples",
		"sf",
		"2024-01-01 20:04",
		"2024-02-02 21:05",
		"/books/sample.fb2",
		"", // out of range column
	}
	for col, w := range want {
		if got := GetBookColumnText(book, col, zone); got != w {
			t.Errorf("column %d = %q, want %q", col, got, w)
		}
	}

	book.LineTotal = 0
	if got := GetBookColumnText(book, 2, time.UTC); got != "0%" {
		t.Errorf("percent with zero total = %q, want %q", got, "0%")
	}
}

// The "Done" column of the library and the title of the reader show the same
// percent at every line of a book (issue #70): a book left at line 32 of 63
// was 50% in the reader and 49% in the library, and a finished one 98%.
func TestDoneColumnAgreesWithReaderTitle(t *testing.T) {
	info := fbutils.BookInfo{FirstName: "Jane", LastName: "Doe", Title: "Sample"}
	for _, total := range []int{1, 2, 33, 63, 100, 200, 1001} {
		for line := 0; line < total; line++ {
			done := GetBookColumnText(common.BookRecord{LineLast: line, LineTotal: total}, 2, time.UTC)
			title := ReaderTitle(line, total, info)
			if !strings.HasPrefix(title, "["+done+"] ") {
				t.Fatalf("line %d of %d: Done = %q, the reader's title = %q", line+1, total, done, title)
			}
		}
	}

	for _, tt := range []struct {
		line, total int
		want        string
	}{
		{31, 63, "50%"},
		{62, 63, "100%"},
		{61, 63, "98%"},
		{0, 63, "1%"},
	} {
		if got := GetBookColumnText(common.BookRecord{LineLast: tt.line, LineTotal: tt.total}, 2, time.UTC); got != tt.want {
			t.Errorf("Done at line %d of %d = %q, want %q", tt.line+1, tt.total, got, tt.want)
		}
	}
}

// openSampleBook does what the start-up does with a book given on the command
// line, up to the point where the book is shown: choose it, read it, format
// it and restore its position.
func openSampleBook(t *testing.T, s *Session) {
	t.Helper()
	fileName := s.ChooseBook(sampleBookPath(t))
	book, err := ReadBook(fileName)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.setBook(book, 60); err != nil {
		t.Fatal(err)
	}
	s.restorePosition(fileName)
}

// savedLibrary reads the library from disk, as the next run would.
func savedLibrary(t *testing.T) []common.BookRecord {
	t.Helper()
	s := mustNewSession(t)
	if err := s.OpenLibrary(); err != nil {
		t.Fatalf("OpenLibrary: %v", err)
	}
	return s.library.FilteredBooks()
}

// A book is in the library as soon as it is opened, not only after it is
// closed (issue #73).
func TestRecordBookAddsTheOpenedBook(t *testing.T) {
	started := time.Now()
	s, _ := newTestSession(t)
	if err := s.OpenLibrary(); err != nil {
		t.Fatalf("OpenLibrary: %v", err)
	}
	openSampleBook(t, s)
	lines := len(s.lines)
	if lines < 5 {
		t.Fatalf("the sample book has %d lines, the test needs 5", lines)
	}

	if err := s.recordBook(); err != nil {
		t.Fatalf("recordBook: %v", err)
	}

	// the library dialog lists it at once ...
	listed := s.library.FilteredBooks()
	if len(listed) != 1 || listed[0].Title != "Sample Book" {
		t.Fatalf("the library lists %+v, want the opened book", listed)
	}
	if got := GetBookColumnText(listed[0], 2, time.UTC); !strings.HasPrefix(ReaderTitle(0, lines, s.book.Info), "["+got+"] ") {
		t.Errorf("Done = %q, want the percent of %q", got, ReaderTitle(0, lines, s.book.Info))
	}

	// ... and it is on disk, so it is there if the program is killed
	saved := savedLibrary(t)
	if len(saved) != 1 {
		t.Fatalf("%d records on disk, want 1", len(saved))
	}
	first := saved[0]
	if first.FilePath != sampleBookPath(t) || first.LineLast != 0 || first.LineTotal != lines {
		t.Errorf("record = %q %d/%d, want %q 0/%d", first.FilePath, first.LineLast, first.LineTotal, sampleBookPath(t), lines)
	}
	if first.FirstName != "Jane" || first.LastName != "Doe" || first.Title != "Sample Book" ||
		first.Sequence != "Samples" || first.SequenceNumber != "1" || first.Language != "en" || first.Genre != "sf" {
		t.Errorf("record details = %+v", first)
	}
	if first.Completed != "" {
		t.Errorf("Completed = %q for a book that was just opened at its first line", first.Completed)
	}
	// "Added" is when the book was first opened
	added, err := time.Parse(time.RFC3339, first.Added)
	if err != nil || added.Before(started.Add(-2*time.Second)) || added.After(time.Now().Add(2*time.Second)) {
		t.Errorf("Added = %q (%v), want the time of this test", first.Added, err)
	}

	// Recording the same book again changes nothing.
	if err := s.recordBook(); err != nil {
		t.Fatalf("second recordBook: %v", err)
	}
	if again := savedLibrary(t); len(again) != 1 || !reflect.DeepEqual(again[0], first) {
		t.Errorf("recording twice gave %+v, want the one record %+v", again, first)
	}

	// The position is still saved on close, to the same record.
	s.position = 3
	if err := s.closeBook(); err != nil {
		t.Fatalf("closeBook: %v", err)
	}
	closed := savedLibrary(t)
	if len(closed) != 1 {
		t.Fatalf("%d records after closing, want 1", len(closed))
	}
	want := first
	want.LineLast = 3
	want.Place = placeOf(s, 3)
	if !reflect.DeepEqual(closed[0], want) {
		t.Errorf("record after closing = %+v, want %+v", closed[0], want)
	}
}

// Opening a book from the library dialog records it too. The book has its
// record already, so nothing is added and nothing changes.
func TestRecordBookOfABookFromTheLibrary(t *testing.T) {
	s, _ := newTestSession(t)
	if err := s.OpenLibrary(); err != nil {
		t.Fatalf("OpenLibrary: %v", err)
	}
	openSampleBook(t, s)
	s.position = 3
	if err := s.closeBook(); err != nil {
		t.Fatalf("closeBook: %v", err)
	}
	before := savedLibrary(t)
	if len(before) != 1 {
		t.Fatalf("%d records, want 1", len(before))
	}

	// the same width, so the book has the same lines
	position, _, err := s.prepareLibraryBook(before[0], 60)
	if err != nil {
		t.Fatalf("prepareLibraryBook: %v", err)
	}
	s.position = position // what showing the book does
	if err := s.recordBook(); err != nil {
		t.Fatalf("recordBook: %v", err)
	}

	if after := savedLibrary(t); len(after) != 1 || !reflect.DeepEqual(after[0], before[0]) {
		t.Errorf("the library after opening its book = %+v, want it unchanged: %+v", after, before)
	}
}

// A book that is opened at its last line - a book of one line, or one whose
// record was left there by a version that did not mark it - is completed.
func TestRecordBookAtTheLastLineIsCompleted(t *testing.T) {
	s, _ := newTestSession(t)
	if err := s.OpenLibrary(); err != nil {
		t.Fatalf("OpenLibrary: %v", err)
	}
	s.file = sampleBookPath(t)
	s.position = 49
	s.length = 50

	if err := s.recordBook(); err != nil {
		t.Fatalf("recordBook: %v", err)
	}

	saved := savedLibrary(t)
	if len(saved) != 1 {
		t.Fatalf("%d records, want 1", len(saved))
	}
	if _, err := time.Parse(time.RFC3339, saved[0].Completed); err != nil {
		t.Errorf("Completed = %q, want a time: %v", saved[0].Completed, err)
	}
	if got := GetBookColumnText(saved[0], 2, time.UTC); got != "100%" {
		t.Errorf("Done = %q, want 100%%", got)
	}
}

func TestRecordBookWithTheLibraryOff(t *testing.T) {
	s, confDir := newTestSession(t)
	s.conf.UseDb = false
	s.file = "book.fb2"
	s.position = 5
	s.length = 50

	// the library is nil and must not be used
	if err := s.recordBook(); err != nil {
		t.Errorf("recordBook with the library off: %v", err)
	}
	if _, err := os.Stat(filepath.Join(confDir, common.DBFILE)); !os.IsNotExist(err) {
		t.Errorf("library directory exists although the library is off (stat error: %v)", err)
	}
}

// Without a book - none was opened, or it could not be formatted - there is
// nothing to record.
func TestRecordBookWithNothingOpen(t *testing.T) {
	for _, tt := range []struct {
		name     string
		lastFile string
		lastLen  int
	}{
		{"no book", "", 100},
		{"empty book", "book.fb2", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, _ := newTestSession(t)
			fake := &fakeDb{updateErr: errors.New("must not be called")}
			s.library = fake
			s.file = tt.lastFile
			s.length = tt.lastLen

			if err := s.recordBook(); err != nil || fake.updates != 0 {
				t.Errorf("recordBook: error %v, %d library updates; want neither", err, fake.updates)
			}
		})
	}
}

// A book that cannot be recorded is still read: recordBook only returns the
// error, and saves nothing else.
func TestRecordBookReportsFailure(t *testing.T) {
	s, confDir := newTestSession(t)
	libraryErr := errors.New("library is read-only")
	fake := &fakeDb{updateErr: libraryErr}
	s.library = fake
	s.file = "book.fb2"
	s.position = 5
	s.length = 50
	s.lines = rowsOf("a line")

	if err := s.recordBook(); !errors.Is(err, libraryErr) {
		t.Errorf("recordBook error = %v, want the error of the library", err)
	}
	if fake.updates != 1 || fake.lastPath != "book.fb2" && !strings.HasSuffix(fake.lastPath, "book.fb2") ||
		fake.lastPosition != 5 || fake.lastLength != 50 {
		t.Errorf("the library was asked %d time(s), last for %q %d/%d; want once for book.fb2 5/50",
			fake.updates, fake.lastPath, fake.lastPosition, fake.lastLength)
	}
	// the book stays open and the last file is not its business
	if len(s.lines) != 1 || s.file != "book.fb2" || s.position != 5 || s.length != 50 {
		t.Errorf("the open book was changed: %q %d/%d, %d lines", s.file, s.position, s.length, len(s.lines))
	}
	if _, err := os.Stat(filepath.Join(confDir, common.LASTFILE)); !os.IsNotExist(err) {
		t.Errorf("the last file was written (stat error: %v)", err)
	}
}

// The library that cannot be written when a book is opened cannot be written
// when it is closed either. The failure is reported once.
func TestJoinErrorsReportsAFailureOnce(t *testing.T) {
	onOpen := fmt.Errorf("cannot add book.fb2 to the library: %w", os.ErrPermission)
	lastFile := errors.New("cannot save the last opened book")
	onClose := fmt.Errorf("cannot add book.fb2 to the library: %w", os.ErrPermission)

	err := JoinErrors(onOpen, JoinErrors(lastFile, onClose))
	if got, want := err.Error(), onOpen.Error()+"; "+lastFile.Error(); got != want {
		t.Errorf("message = %q, want %q", got, want)
	}
	if !errors.Is(err, os.ErrPermission) || !errors.Is(err, lastFile) {
		t.Errorf("joined error %v lost an error of its chain", err)
	}

	// nothing else failed: the one error is passed on as it is
	if err := JoinErrors(onOpen, nil, JoinErrors(nil, onClose)); err != onOpen {
		t.Errorf("JoinErrors of the same failure twice = %v, want the first one itself", err)
	}

	// different failures are all kept, in their order
	other := errors.New("cannot save the progress of other.fb2")
	if got, want := JoinErrors(JoinErrors(other, lastFile), onOpen).Error(),
		other.Error()+"; "+lastFile.Error()+"; "+onOpen.Error(); got != want {
		t.Errorf("message = %q, want %q", got, want)
	}
}

// A record written before the number of a book in its series was kept gets
// the number when its book is opened again; the rest of the record stays
// (#36).
func TestRecordBookGivesAnOldRecordItsNumber(t *testing.T) {
	s, _ := newTestSession(t)
	if err := s.OpenLibrary(); err != nil {
		t.Fatalf("OpenLibrary: %v", err)
	}
	openSampleBook(t, s)

	// the record as an earlier version saved it: the series without a number
	old := BookRecordFromInfo(s.book.Info)
	old.SequenceNumber = ""
	if err := s.library.SaveBookPlace(s.file, 3, len(s.lines), s.rowPlace(3), false, false, &old); err != nil {
		t.Fatal(err)
	}
	if saved := savedLibrary(t); len(saved) != 1 || saved[0].SequenceNumber != "" {
		t.Fatalf("the old record is %+v, want one without a number", saved)
	}

	s.position = 3
	if err := s.recordBook(); err != nil {
		t.Fatalf("recordBook: %v", err)
	}
	saved := savedLibrary(t)
	if len(saved) != 1 {
		t.Fatalf("%d records on disk, want 1", len(saved))
	}
	if got := saved[0]; got.Sequence != "Samples" || got.SequenceNumber != "1" || got.LineLast != 3 {
		t.Errorf("record = %+v, want the series Samples, number 1, at line 3", got)
	}
}

// If the old record of a book cannot be moved to the stored name, the
// progress is saved in it under its old name all the same, and the reason is
// told.
func TestRecordBookWhenTheOldRecordCannotBeMoved(t *testing.T) {
	s, _ := newTestSession(t)
	openSampleBook(t, s)
	oldName := rawPath(filepath.Dir(s.file), ".", filepath.Base(s.file))
	moveErr := errors.New("library is read-only")
	fake := &fakeDb{books: []common.BookRecord{{FilePath: oldName}}, mergeErr: moveErr}
	s.library = fake
	s.position = 4

	err := s.recordBook()
	if !errors.Is(err, moveErr) {
		t.Errorf("recordBook error = %v, want %v", err, moveErr)
	}
	if fake.updates != 1 || fake.lastPath != oldName || fake.lastPosition != 4 {
		t.Errorf("saved %d time(s), last under %q at %d; want once, under %q at 4",
			fake.updates, fake.lastPath, fake.lastPosition, oldName)
	}

	// a save that fails as well is told after the move
	saveErr := errors.New("cannot save the progress")
	fake.updateErr = saveErr
	if err := s.recordBook(); !errors.Is(err, moveErr) || !errors.Is(err, saveErr) {
		t.Errorf("recordBook error = %v, want both %v and %v", err, moveErr, saveErr)
	}
}

// closeBook is tested against the real configuration and library code, with
// the home directory pointing to a temporary directory.

func TestCloseBookSavesProgress(t *testing.T) {
	s, _ := newTestSession(t)
	s.OpenLibrary()

	bookPath := sampleBookPath(t)
	s.file = bookPath
	s.position = 12
	s.length = 340
	s.book.Info = fbutils.BookInfo{
		FirstName: "Jane", LastName: "Doe", Title: "Sample Book",
		Sequence: "Samples", Language: "en", Genre: "sf",
	}

	s.closeBook()

	// The "last" file is written ...
	reread := mustNewSession(t)
	if reread.saved.File != bookPath || reread.saved.Position != 12 || reread.saved.Length != 340 {
		t.Errorf("last file info = %q %d/%d, want %q 12/340",
			reread.saved.File, reread.saved.Position, reread.saved.Length, bookPath)
	}

	// ... and the book is added to the library.
	reread.OpenLibrary()
	b, found := reread.library.BookByFilePath(bookPath)
	if !found {
		t.Fatal("book was not added to the library")
	}
	if b.LineLast != 12 || b.LineTotal != 340 {
		t.Errorf("library position = %d/%d, want 12/340", b.LineLast, b.LineTotal)
	}
	if b.FirstName != "Jane" || b.LastName != "Doe" || b.Title != "Sample Book" ||
		b.Sequence != "Samples" || b.Language != "en" || b.Genre != "sf" {
		t.Errorf("library metadata = %+v", b)
	}

	// Closing again further on updates the same record.
	reread.file = bookPath
	reread.position = 200
	reread.length = 340
	reread.closeBook()

	again := mustNewSession(t)
	again.OpenLibrary()
	if n := len(again.library.FilteredBooks()); n != 1 {
		t.Errorf("library has %d books after closing the same book twice, want 1", n)
	}
	if b, _ := again.library.BookByFilePath(bookPath); b.LineLast != 200 {
		t.Errorf("library position after the second close = %d, want 200", b.LineLast)
	}
}

func TestCloseBookWithoutLibrary(t *testing.T) {
	s, confDir := newTestSession(t)
	s.conf.UseDb = false
	s.file = "book.fb2"
	s.position = 5
	s.length = 50

	s.closeBook() // the library is nil and must not be used

	if _, err := os.Stat(filepath.Join(confDir, common.LASTFILE)); err != nil {
		t.Errorf("last file was not written: %v", err)
	}
	if _, err := os.Stat(filepath.Join(confDir, common.DBFILE)); !os.IsNotExist(err) {
		t.Errorf("library directory exists although the library is off (stat error: %v)", err)
	}
}

func TestCloseBookWithNothingOpen(t *testing.T) {
	tests := []struct {
		name     string
		lastFile string
		lastLen  int
	}{
		{"no book", "", 100},
		{"empty book", "book.fb2", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, confDir := newTestSession(t)
			s.OpenLibrary()
			s.file = tt.lastFile
			s.length = tt.lastLen

			s.closeBook()

			if _, err := os.Stat(filepath.Join(confDir, common.LASTFILE)); !os.IsNotExist(err) {
				t.Errorf("last file was written (stat error: %v), want nothing saved", err)
			}
			reread := mustNewSession(t)
			reread.OpenLibrary()
			if n := len(reread.library.FilteredBooks()); n != 0 {
				t.Errorf("library has %d books, want 0", n)
			}
		})
	}
}

// The tests below check that a failed save is reported (issue #6).

func openBookForClose(s *Session) {
	s.file = "book.fb2"
	s.position = 5
	s.length = 50
}

func TestCloseBookSucceeds(t *testing.T) {
	s, _ := newTestSession(t)
	if err := s.OpenLibrary(); err != nil {
		t.Fatalf("OpenLibrary: %v", err)
	}
	openBookForClose(s)
	if err := s.closeBook(); err != nil {
		t.Errorf("closeBook: %v", err)
	}

	// Nothing open: nothing to save and nothing to report.
	s, _ = newTestSession(t)
	fake := &fakeDb{updateErr: errors.New("must not be called")}
	s.library = fake
	if err := s.closeBook(); err != nil || fake.updates != 0 {
		t.Errorf("closeBook with nothing open: error %v, %d library updates; want neither", err, fake.updates)
	}
}

func TestCloseBookReportsLibraryFailure(t *testing.T) {
	s, confDir := newTestSession(t)
	libraryErr := errors.New("library is read-only")
	s.library = &fakeDb{updateErr: libraryErr}
	openBookForClose(s)

	if err := s.closeBook(); !errors.Is(err, libraryErr) {
		t.Errorf("closeBook error = %v, want the error of the library", err)
	}
	// The other half of the progress is still saved.
	if _, err := os.Stat(filepath.Join(confDir, common.LASTFILE)); err != nil {
		t.Errorf("last file was not written: %v", err)
	}
}

func TestCloseBookReportsEveryFailure(t *testing.T) {
	// A file where the configuration directory must be: neither the last
	// file nor the library can be written.
	s, confDir := newTestSession(t)
	if err := os.Remove(confDir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(confDir, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	// The last file fails first; the library is still tried.
	libraryErr := errors.New("library is read-only")
	fake := &fakeDb{updateErr: libraryErr}
	s.library = fake
	openBookForClose(s)
	err := s.closeBook()
	if err == nil || fake.updates != 1 {
		t.Fatalf("closeBook error = %v with %d library updates, want an error and 1 update", err, fake.updates)
	}
	if !errors.Is(err, libraryErr) {
		t.Errorf("error %v does not include the error of the library", err)
	}
	msg := err.Error()
	if !strings.Contains(msg, "cannot save the last opened book") || !strings.Contains(msg, libraryErr.Error()) ||
		strings.Contains(msg, "\n") {
		t.Errorf("error = %q, want both failures on one line", msg)
	}

	// The same with the real library. Whether opening it already fails
	// depends on the platform; saving must fail on all of them.
	s.OpenLibrary()
	err = s.closeBook()
	if err == nil {
		t.Fatal("closeBook with nothing writable returned no error")
	}
	msg = err.Error()
	if !strings.Contains(msg, "cannot save the last opened book") || !strings.Contains(msg, "to the library") ||
		strings.Contains(msg, "\n") {
		t.Errorf("error = %q, want both failures on one line", msg)
	}
	if _, found := s.library.BookByFilePath("book.fb2"); found {
		t.Error("a book that was not saved is in the library")
	}

	// With the library off only the last file is reported.
	s.conf.UseDb = false
	s.library = nil
	if err := s.closeBook(); err == nil || strings.Contains(err.Error(), "library") {
		t.Errorf("closeBook with the library off: error = %v, want only the last file", err)
	}
}

func TestJoinErrors(t *testing.T) {
	first, second, third := errors.New("first"), errors.New("second"), errors.New("third")

	if err := JoinErrors(); err != nil {
		t.Errorf("JoinErrors() = %v, want nil", err)
	}
	if err := JoinErrors(nil, nil); err != nil {
		t.Errorf("JoinErrors(nil, nil) = %v, want nil", err)
	}
	// A single error is passed through as it is.
	if err := JoinErrors(nil, second, nil); err != second {
		t.Errorf("JoinErrors(nil, second, nil) = %v, want second itself", err)
	}

	err := JoinErrors(first, nil, second, third)
	if got, want := err.Error(), "first; second; third"; got != want {
		t.Errorf("message = %q, want %q", got, want)
	}
	for _, e := range []error{first, second, third} {
		if !errors.Is(err, e) {
			t.Errorf("joined error does not match %v", e)
		}
	}
	if errors.Is(err, fs.ErrNotExist) {
		t.Error("joined error matches an error that is not in it")
	}
}

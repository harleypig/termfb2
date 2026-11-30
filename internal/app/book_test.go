package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/harleypig/termfb2/internal/common"
	cf "github.com/harleypig/termfb2/internal/config"
	fbutils "github.com/harleypig/termfb2/internal/fb2text"
)

const sampleBook = "testdata/sample.fb2"

func checkSampleInfo(t *testing.T, info fbutils.BookInfo) {
	t.Helper()
	want := fbutils.BookInfo{
		FirstName: "Jane",
		LastName:  "Doe",
		Title:     "Sample Book",
		Sequence:  "Samples",
		Language:  "en",
		Genre:     "sf",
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
		"2024-01-02T03:04:05Z",
		"2024-02-03T04:05:06Z",
		"/books/sample.fb2",
		"", // out of range column
	}
	for col, w := range want {
		if got := GetBookColumnText(book, col); got != w {
			t.Errorf("column %d = %q, want %q", col, got, w)
		}
	}

	book.LineTotal = 0
	if got := GetBookColumnText(book, 2); got != "0%" {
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
			done := GetBookColumnText(common.BookRecord{LineLast: line, LineTotal: total}, 2)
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
		if got := GetBookColumnText(common.BookRecord{LineLast: tt.line, LineTotal: tt.total}, 2); got != tt.want {
			t.Errorf("Done at line %d of %d = %q, want %q", tt.line+1, tt.total, got, tt.want)
		}
	}
}

// openSampleBook does what the start-up does with a book given on the command
// line, up to the point where the book is shown: choose it, read it, format
// it and restore its position.
func openSampleBook(t *testing.T, conf *cf.Config) {
	t.Helper()
	fileName, lastFileConf := ChooseBook(conf, sampleBookPath(t))
	book, err := ReadBook(fileName)
	if err != nil {
		t.Fatal(err)
	}
	if err := SetBook(conf, book, 60); err != nil {
		t.Fatal(err)
	}
	RestorePosition(conf, fileName, lastFileConf)
}

// savedLibrary reads the library from disk, as the next run would.
func savedLibrary(t *testing.T) []common.BookRecord {
	t.Helper()
	conf := mustInitConfig(t)
	if err := conf.InitDatabase(); err != nil {
		t.Fatalf("InitDatabase: %v", err)
	}
	return conf.DbDriver.FilteredBooks()
}

// A book is in the library as soon as it is opened, not only after it is
// closed (issue #73).
func TestRecordBookAddsTheOpenedBook(t *testing.T) {
	started := time.Now()
	conf, _ := newTestConfig(t)
	if err := conf.InitDatabase(); err != nil {
		t.Fatalf("InitDatabase: %v", err)
	}
	openSampleBook(t, conf)
	lines := len(conf.Lines)
	if lines < 5 {
		t.Fatalf("the sample book has %d lines, the test needs 5", lines)
	}

	if err := RecordBook(conf); err != nil {
		t.Fatalf("RecordBook: %v", err)
	}

	// the library dialog lists it at once ...
	listed := conf.DbDriver.FilteredBooks()
	if len(listed) != 1 || listed[0].Title != "Sample Book" {
		t.Fatalf("the library lists %+v, want the opened book", listed)
	}
	if got := GetBookColumnText(listed[0], 2); !strings.HasPrefix(ReaderTitle(0, lines, conf.Info), "["+got+"] ") {
		t.Errorf("Done = %q, want the percent of %q", got, ReaderTitle(0, lines, conf.Info))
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
		first.Sequence != "Samples" || first.Language != "en" || first.Genre != "sf" {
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
	if err := RecordBook(conf); err != nil {
		t.Fatalf("second RecordBook: %v", err)
	}
	if again := savedLibrary(t); len(again) != 1 || again[0] != first {
		t.Errorf("recording twice gave %+v, want the one record %+v", again, first)
	}

	// The position is still saved on close, to the same record.
	conf.LastPosition = 3
	if err := CloseBook(conf); err != nil {
		t.Fatalf("CloseBook: %v", err)
	}
	closed := savedLibrary(t)
	if len(closed) != 1 {
		t.Fatalf("%d records after closing, want 1", len(closed))
	}
	want := first
	want.LineLast = 3
	if closed[0] != want {
		t.Errorf("record after closing = %+v, want %+v", closed[0], want)
	}
}

// Opening a book from the library dialog records it too. The book has its
// record already, so nothing is added and nothing changes.
func TestRecordBookOfABookFromTheLibrary(t *testing.T) {
	conf, _ := newTestConfig(t)
	if err := conf.InitDatabase(); err != nil {
		t.Fatalf("InitDatabase: %v", err)
	}
	openSampleBook(t, conf)
	conf.LastPosition = 3
	if err := CloseBook(conf); err != nil {
		t.Fatalf("CloseBook: %v", err)
	}
	before := savedLibrary(t)
	if len(before) != 1 {
		t.Fatalf("%d records, want 1", len(before))
	}

	// the same width, so the book has the same lines
	position, err := PrepareLibraryBook(conf, before[0], 60)
	if err != nil {
		t.Fatalf("PrepareLibraryBook: %v", err)
	}
	conf.LastPosition = position // what showing the book does
	if err := RecordBook(conf); err != nil {
		t.Fatalf("RecordBook: %v", err)
	}

	if after := savedLibrary(t); len(after) != 1 || after[0] != before[0] {
		t.Errorf("the library after opening its book = %+v, want it unchanged: %+v", after, before)
	}
}

// A book that is opened at its last line - a book of one line, or one whose
// record was left there by a version that did not mark it - is completed.
func TestRecordBookAtTheLastLineIsCompleted(t *testing.T) {
	conf, _ := newTestConfig(t)
	if err := conf.InitDatabase(); err != nil {
		t.Fatalf("InitDatabase: %v", err)
	}
	conf.LastFile = sampleBookPath(t)
	conf.LastPosition = 49
	conf.LastLength = 50

	if err := RecordBook(conf); err != nil {
		t.Fatalf("RecordBook: %v", err)
	}

	saved := savedLibrary(t)
	if len(saved) != 1 {
		t.Fatalf("%d records, want 1", len(saved))
	}
	if _, err := time.Parse(time.RFC3339, saved[0].Completed); err != nil {
		t.Errorf("Completed = %q, want a time: %v", saved[0].Completed, err)
	}
	if got := GetBookColumnText(saved[0], 2); got != "100%" {
		t.Errorf("Done = %q, want 100%%", got)
	}
}

func TestRecordBookWithTheLibraryOff(t *testing.T) {
	conf, confDir := newTestConfig(t)
	conf.UseDb = false
	conf.LastFile = "book.fb2"
	conf.LastPosition = 5
	conf.LastLength = 50

	// DbDriver is nil and must not be used
	if err := RecordBook(conf); err != nil {
		t.Errorf("RecordBook with the library off: %v", err)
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
			conf, _ := newTestConfig(t)
			fake := &fakeDb{updateErr: errors.New("must not be called")}
			conf.DbDriver = fake
			conf.LastFile = tt.lastFile
			conf.LastLength = tt.lastLen

			if err := RecordBook(conf); err != nil || fake.updates != 0 {
				t.Errorf("RecordBook: error %v, %d library updates; want neither", err, fake.updates)
			}
		})
	}
}

// A book that cannot be recorded is still read: RecordBook only returns the
// error, and saves nothing else.
func TestRecordBookReportsFailure(t *testing.T) {
	conf, confDir := newTestConfig(t)
	libraryErr := errors.New("library is read-only")
	fake := &fakeDb{updateErr: libraryErr}
	conf.DbDriver = fake
	conf.LastFile = "book.fb2"
	conf.LastPosition = 5
	conf.LastLength = 50
	conf.Lines = []string{"a line"}

	if err := RecordBook(conf); !errors.Is(err, libraryErr) {
		t.Errorf("RecordBook error = %v, want the error of the library", err)
	}
	if fake.updates != 1 || fake.lastPath != "book.fb2" && !strings.HasSuffix(fake.lastPath, "book.fb2") ||
		fake.lastPosition != 5 || fake.lastLength != 50 {
		t.Errorf("the library was asked %d time(s), last for %q %d/%d; want once for book.fb2 5/50",
			fake.updates, fake.lastPath, fake.lastPosition, fake.lastLength)
	}
	// the book stays open and the last file is not its business
	if len(conf.Lines) != 1 || conf.LastFile != "book.fb2" || conf.LastPosition != 5 || conf.LastLength != 50 {
		t.Errorf("the open book was changed: %q %d/%d, %d lines", conf.LastFile, conf.LastPosition, conf.LastLength, len(conf.Lines))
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

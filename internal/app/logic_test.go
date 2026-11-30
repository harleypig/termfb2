package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	ui "github.com/VladimirMarkelov/clui"
	fbutils "github.com/VladimirMarkelov/fb2text"
	"github.com/harleypig/termfb2/internal/common"
	cf "github.com/harleypig/termfb2/internal/config"
	term "github.com/nsf/termbox-go"
)

// fakeDb is an in-memory common.BookDb that records how it was called.
type fakeDb struct {
	books          []common.BookRecord
	filter         string
	setFilterCalls int
	sortCalls      []sortCall
	deleted        []int
	updates        int
	// updateErr is returned by UpdateBookInDb
	updateErr error
}

type sortCall struct {
	field string
	asc   bool
}

func (f *fakeDb) ReadDatabase() error { return nil }

func (f *fakeDb) SetFilter(filter string) {
	f.filter = filter
	f.setFilterCalls++
}

func (f *fakeDb) Filter() string { return f.filter }

func (f *fakeDb) FilteredBooks() []common.BookRecord { return f.books }

func (f *fakeDb) DeleteBookByIndex(index int) error {
	f.deleted = append(f.deleted, index)
	return nil
}

func (f *fakeDb) UpdateBookInDb(bookPath string, position, length int, bookInfo *common.BookRecord) error {
	f.updates++
	return f.updateErr
}

func (f *fakeDb) SetSortMode(field string, asc bool) {
	f.sortCalls = append(f.sortCalls, sortCall{field, asc})
}

func (f *fakeDb) BookByFilePath(filePath string) (common.BookRecord, bool) {
	for _, b := range f.books {
		if b.FilePath == filePath {
			return b, true
		}
	}
	return common.BookRecord{}, false
}

// newTestConfig returns a configuration whose files live under a temporary
// home directory, which is also returned.
func newTestConfig(t *testing.T) (*cf.Config, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	conf := cf.InitConfig()
	if conf.Portable {
		t.Fatal("test configuration is portable: a termfb2.conf sits next to the test binary")
	}
	return conf, filepath.Join(home, common.VENDOR, common.APPNAME)
}

func sampleBookPath(t *testing.T) string {
	t.Helper()
	p, err := filepath.Abs(sampleBook)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestResolveBookPath(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	absBook := filepath.Join(cwd, "books", "a.fb2")
	relBook := filepath.Join("books", "a.fb2")
	elsewhere := filepath.Join(cwd, "bin")

	tests := []struct {
		name     string
		fileName string
		currDir  string
		binPath  string
		want     string
	}{
		{"no file", "", cwd, elsewhere, ""},
		{"absolute path is kept", absBook, cwd, elsewhere, absBook},
		{"absolute path is kept next to the executable", absBook, cwd, cwd, absBook},
		{"relative path is made absolute", relBook, cwd, elsewhere, absBook},
		// Documents today's behaviour; path handling is reviewed in issue #7.
		{"relative path is kept when run from the executable's directory", relBook, cwd, cwd, relBook},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ResolveBookPath(tt.fileName, tt.currDir, tt.binPath); got != tt.want {
				t.Errorf("ResolveBookPath() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestChooseBook(t *testing.T) {
	t.Run("no argument opens the last book", func(t *testing.T) {
		conf := &cf.Config{LastFile: "last.fb2"}
		fileName, lastFileConf := ChooseBook(conf, "")
		if fileName != "last.fb2" || lastFileConf != "last.fb2" || conf.LastFile != "last.fb2" {
			t.Errorf("got file %q, last %q, conf.LastFile %q; want last.fb2 for all",
				fileName, lastFileConf, conf.LastFile)
		}
	})

	t.Run("no argument and no last book", func(t *testing.T) {
		conf := &cf.Config{}
		fileName, lastFileConf := ChooseBook(conf, "")
		if fileName != "" || lastFileConf != "" || conf.LastFile != "" {
			t.Errorf("got file %q, last %q, conf.LastFile %q; want all empty",
				fileName, lastFileConf, conf.LastFile)
		}
	})

	t.Run("relative last book is opened from the executable directory", func(t *testing.T) {
		binPath := t.TempDir()
		conf := &cf.Config{LastFile: "last.fb2", BinPath: binPath}
		fileName, lastFileConf := ChooseBook(conf, "")
		// The stored name stays relative so that a portable setup can move.
		if fileName != filepath.Join(binPath, "last.fb2") || lastFileConf != "last.fb2" || conf.LastFile != "last.fb2" {
			t.Errorf("got file %q, last %q, conf.LastFile %q; want %q, last.fb2, last.fb2",
				fileName, lastFileConf, conf.LastFile, filepath.Join(binPath, "last.fb2"))
		}
	})

	t.Run("absolute last book is opened as it is", func(t *testing.T) {
		last := filepath.Join(t.TempDir(), "last.fb2")
		conf := &cf.Config{LastFile: last, BinPath: t.TempDir()}
		fileName, lastFileConf := ChooseBook(conf, "")
		if fileName != last || lastFileConf != last || conf.LastFile != last {
			t.Errorf("got file %q, last %q, conf.LastFile %q; want %q for all",
				fileName, lastFileConf, conf.LastFile, last)
		}
	})

	t.Run("argument replaces the last book", func(t *testing.T) {
		conf := &cf.Config{LastFile: "last.fb2"}
		fileName, lastFileConf := ChooseBook(conf, "new.fb2")
		if fileName != "new.fb2" || lastFileConf != "last.fb2" || conf.LastFile != "new.fb2" {
			t.Errorf("got file %q, last %q, conf.LastFile %q; want new.fb2, last.fb2, new.fb2",
				fileName, lastFileConf, conf.LastFile)
		}
	})
}

func TestOpenBook(t *testing.T) {
	conf := &cf.Config{}
	if err := OpenBook(conf, sampleBook, 40); err != nil {
		t.Fatalf("OpenBook: %v", err)
	}
	checkSampleInfo(t, conf.Info)
	if len(conf.Lines) == 0 {
		t.Fatal("OpenBook produced no lines")
	}
	for i, line := range conf.Lines {
		if n := utf8.RuneCountInString(line); n > 40 {
			t.Errorf("line %d is %d runes wide, want at most 40", i, n)
		}
	}
	plain := conf.Lines

	// The justify option is passed on to the formatter.
	conf = &cf.Config{Justify: true}
	if err := OpenBook(conf, sampleBook, 40); err != nil {
		t.Fatalf("OpenBook: %v", err)
	}
	if reflect.DeepEqual(conf.Lines, plain) {
		t.Error("justified text is identical to plain text")
	}

	// A narrower reader needs more lines.
	conf = &cf.Config{}
	if err := OpenBook(conf, sampleBook, 25); err != nil {
		t.Fatalf("OpenBook: %v", err)
	}
	if len(conf.Lines) <= len(plain) {
		t.Errorf("width 25 gives %d lines, width 40 gives %d; want more for the narrower width",
			len(conf.Lines), len(plain))
	}

	// A book that cannot be read is an error and the previous book stays.
	narrow := conf.Lines
	if err := OpenBook(conf, filepath.Join(t.TempDir(), "missing.fb2"), 40); err == nil {
		t.Error("OpenBook of a missing book returned no error")
	}
	if !reflect.DeepEqual(conf.Lines, narrow) {
		t.Errorf("missing book changed the lines of the current book")
	}
	checkSampleInfo(t, conf.Info)
}

func TestRestorePosition(t *testing.T) {
	inLibrary := common.BookRecord{FilePath: "library.fb2", LineLast: 30, LineTotal: 300}
	lines := make([]string, 200)

	tests := []struct {
		name string
		// state before the call
		lastFile, lastFileConf string
		lastPos, lastLen       int
		useDb                  bool
		// arguments
		fileName string
		// expected state
		wantPos, wantLen int
	}{
		{
			name:     "last book, same length: position is kept",
			lastFile: "last.fb2", lastFileConf: "last.fb2", lastPos: 50, lastLen: 200, useDb: true,
			fileName: "last.fb2", wantPos: 50, wantLen: 200,
		},
		{
			name:     "last book, different width: position is scaled",
			lastFile: "last.fb2", lastFileConf: "last.fb2", lastPos: 50, lastLen: 100, useDb: true,
			fileName: "last.fb2", wantPos: 100, wantLen: 100,
		},
		{
			name:     "last book, scaled down",
			lastFile: "last.fb2", lastFileConf: "last.fb2", lastPos: 300, lastLen: 400, useDb: true,
			fileName: "last.fb2", wantPos: 150, wantLen: 400,
		},
		{
			name:     "no saved length: position is kept",
			lastFile: "last.fb2", lastFileConf: "last.fb2", lastPos: 7, lastLen: 0, useDb: true,
			fileName: "last.fb2", wantPos: 7, wantLen: 0,
		},
		{
			name:     "another book found in the library: its position is used",
			lastFile: "library.fb2", lastFileConf: "last.fb2", lastPos: 50, lastLen: 200, useDb: true,
			fileName: "library.fb2", wantPos: 30, wantLen: 300,
		},
		{
			name:     "another book not in the library: starts from the beginning",
			lastFile: "new.fb2", lastFileConf: "last.fb2", lastPos: 50, lastLen: 200, useDb: true,
			fileName: "new.fb2", wantPos: 0, wantLen: 200,
		},
		{
			// Documents today's behaviour: without the library a new book
			// starts at the previous book's position.
			name:     "another book with the library off: position is not reset",
			lastFile: "new.fb2", lastFileConf: "last.fb2", lastPos: 50, lastLen: 200, useDb: false,
			fileName: "new.fb2", wantPos: 50, wantLen: 200,
		},
		{
			name:     "no book at all",
			lastFile: "", lastFileConf: "", lastPos: 0, lastLen: 0, useDb: true,
			fileName: "", wantPos: 0, wantLen: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conf := &cf.Config{
				LastFile:     tt.lastFile,
				LastPosition: tt.lastPos,
				LastLength:   tt.lastLen,
				UseDb:        tt.useDb,
				Lines:        lines,
			}
			if tt.useDb {
				conf.DbDriver = &fakeDb{books: []common.BookRecord{inLibrary}}
			}

			RestorePosition(conf, tt.fileName, tt.lastFileConf)

			if conf.LastPosition != tt.wantPos || conf.LastLength != tt.wantLen {
				t.Errorf("position = %d/%d, want %d/%d",
					conf.LastPosition, conf.LastLength, tt.wantPos, tt.wantLen)
			}
		})
	}
}

// A book that cannot be loaded must not cost the progress saved for it: with
// the length cleared, CloseBook saves nothing.
func TestRestorePositionBookNotLoaded(t *testing.T) {
	inLibrary := common.BookRecord{FilePath: "library.fb2", LineLast: 30, LineTotal: 300}

	tests := []struct {
		name                   string
		lastFile, lastFileConf string
	}{
		{"last book", "last.fb2", "last.fb2"},
		{"another book", "library.fb2", "last.fb2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conf := &cf.Config{
				LastFile:     tt.lastFile,
				LastPosition: 50,
				LastLength:   200,
				UseDb:        true,
				DbDriver:     &fakeDb{books: []common.BookRecord{inLibrary}},
			}

			RestorePosition(conf, tt.lastFile, tt.lastFileConf)

			if conf.LastLength != 0 {
				t.Errorf("length = %d, want 0 so that nothing is saved on close", conf.LastLength)
			}
		})
	}
}

// The whole start-up path without the terminal: a book is closed, the
// application starts again without an argument, and the same book comes back
// at the saved position.
func TestStartupReopensLastBook(t *testing.T) {
	for _, useDb := range []bool{true, false} {
		name := "library on"
		if !useDb {
			name = "library off"
		}
		t.Run(name, func(t *testing.T) {
			first, _ := newTestConfig(t)
			first.UseDb = useDb
			first.InitDatabase()

			bookPath := sampleBookPath(t)
			OpenBook(first, bookPath, 40)
			total := len(first.Lines)
			if total < 4 {
				t.Fatalf("sample book has only %d lines at width 40", total)
			}
			first.LastFile = bookPath
			first.LastPosition = total / 2
			first.LastLength = total
			CloseBook(first)

			// Second run, same width.
			second := cf.InitConfig()
			second.UseDb = useDb
			fileName, lastFileConf := ChooseBook(second, "")
			if fileName != bookPath {
				t.Fatalf("book to open = %q, want %q", fileName, bookPath)
			}
			second.InitDatabase()
			OpenBook(second, fileName, 40)
			RestorePosition(second, fileName, lastFileConf)
			if second.LastPosition != total/2 {
				t.Errorf("position at the same width = %d, want %d", second.LastPosition, total/2)
			}

			// Third run in a narrower terminal: same place in the book.
			third := cf.InitConfig()
			third.UseDb = useDb
			fileName, lastFileConf = ChooseBook(third, "")
			third.InitDatabase()
			OpenBook(third, fileName, 25)
			RestorePosition(third, fileName, lastFileConf)
			if want := (total / 2) * len(third.Lines) / total; third.LastPosition != want {
				t.Errorf("position at width 25 = %d, want %d", third.LastPosition, want)
			}
		})
	}
}

// The last book is gone (deleted, or its drive is not mounted): starting and
// closing the application must keep the progress saved for it.
func TestStartupKeepsProgressOfMissingLastBook(t *testing.T) {
	first, _ := newTestConfig(t)
	first.InitDatabase()

	bookPath := filepath.Join(t.TempDir(), "missing.fb2")
	first.LastFile = bookPath
	first.LastPosition = 12
	first.LastLength = 340
	CloseBook(first)

	second := cf.InitConfig()
	fileName, lastFileConf := ChooseBook(second, "")
	second.InitDatabase()
	OpenBook(second, fileName, 40)
	RestorePosition(second, fileName, lastFileConf)
	CloseBook(second)

	third := cf.InitConfig()
	if third.LastFile != bookPath || third.LastPosition != 12 || third.LastLength != 340 {
		t.Errorf("last file info = %q %d/%d, want %q 12/340",
			third.LastFile, third.LastPosition, third.LastLength, bookPath)
	}
	third.InitDatabase()
	if b, _ := third.DbDriver.BookByFilePath(bookPath); b.LineLast != 12 || b.LineTotal != 340 {
		t.Errorf("library position = %d/%d, want 12/340", b.LineLast, b.LineTotal)
	}
}

func TestRestorePositionScalesLibraryPosition(t *testing.T) {
	t.Skip("known bug: a position from the library is not scaled to the current width (issue #4)")

	conf := &cf.Config{
		LastFile: "library.fb2",
		UseDb:    true,
		Lines:    make([]string, 600),
		DbDriver: &fakeDb{books: []common.BookRecord{{FilePath: "library.fb2", LineLast: 30, LineTotal: 300}}},
	}
	RestorePosition(conf, "library.fb2", "last.fb2")
	if conf.LastPosition != 60 {
		t.Errorf("position = %d, want 60 (30 of 300 lines scaled to 600 lines)", conf.LastPosition)
	}
}

func TestPrepareLibraryBook(t *testing.T) {
	bookPath := sampleBookPath(t)

	conf := &cf.Config{LastFile: "previous.fb2", LastPosition: 77, LastLength: 999}
	pos, err := PrepareLibraryBook(conf, common.BookRecord{FilePath: bookPath, LineLast: 3}, 40)
	if err != nil {
		t.Fatalf("PrepareLibraryBook: %v", err)
	}

	if pos != 3 {
		t.Errorf("start position = %d, want the saved position 3", pos)
	}
	checkSampleInfo(t, conf.Info)
	if conf.LastFile != bookPath {
		t.Errorf("LastFile = %q, want %q", conf.LastFile, bookPath)
	}
	if len(conf.Lines) == 0 || conf.LastLength != len(conf.Lines) {
		t.Errorf("LastLength = %d with %d lines, want them equal and non-zero", conf.LastLength, len(conf.Lines))
	}
	// The caller sets the position after resizing the reader widget.
	if conf.LastPosition != 77 {
		t.Errorf("LastPosition = %d, want it untouched (77)", conf.LastPosition)
	}

	// A saved position past the end is limited to the last line.
	total := len(conf.Lines)
	for _, saved := range []int{total, total + 100} {
		pos, err = PrepareLibraryBook(conf, common.BookRecord{FilePath: bookPath, LineLast: saved}, 40)
		if err != nil || pos != total-1 {
			t.Errorf("saved position %d of %d lines: start = %d (error %v), want %d", saved, total, pos, err, total-1)
		}
	}
	if pos, err = PrepareLibraryBook(conf, common.BookRecord{FilePath: bookPath, LineLast: total - 1}, 40); err != nil || pos != total-1 {
		t.Errorf("saved position on the last line: start = %d (error %v), want %d", pos, err, total-1)
	}

	// A negative saved position starts from the first line.
	if pos, err = PrepareLibraryBook(conf, common.BookRecord{FilePath: bookPath, LineLast: -5}, 40); err != nil || pos != 0 {
		t.Errorf("negative saved position: start = %d (error %v), want 0", pos, err)
	}
}

func TestPrepareLibraryBookMissingFile(t *testing.T) {
	conf := &cf.Config{}
	missing := filepath.Join(t.TempDir(), "missing.fb2")
	pos, err := PrepareLibraryBook(conf, common.BookRecord{FilePath: missing, LineLast: 10}, 40)
	if pos < 0 {
		t.Errorf("start position = %d, want 0 or more", pos)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("error = %v, want one that reports a missing file", err)
	}
}

func TestPrepareLibraryBookKeepsCurrentBookOnError(t *testing.T) {
	bookPath := sampleBookPath(t)
	conf := &cf.Config{}
	if _, err := PrepareLibraryBook(conf, common.BookRecord{FilePath: bookPath}, 40); err != nil {
		t.Fatalf("PrepareLibraryBook: %v", err)
	}
	conf.LastPosition = 4
	lines, length := conf.Lines, conf.LastLength

	notBook := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(notBook, []byte("just some text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(t.TempDir(), "missing.fb2"), t.TempDir(), notBook} {
		pos, err := PrepareLibraryBook(conf, common.BookRecord{FilePath: path, LineLast: 10}, 40)
		if err == nil || pos != 0 {
			t.Errorf("%s: start = %d, error = %v; want 0 and an error", path, pos, err)
		}
		if conf.LastFile != bookPath || conf.LastPosition != 4 || conf.LastLength != length ||
			!reflect.DeepEqual(conf.Lines, lines) {
			t.Errorf("%s: the current book was changed: file %q, position %d/%d, %d lines",
				path, conf.LastFile, conf.LastPosition, conf.LastLength, len(conf.Lines))
		}
		checkSampleInfo(t, conf.Info)
	}
}

func TestReaderTitle(t *testing.T) {
	info := fbutils.BookInfo{FirstName: "Jane", LastName: "Doe", Title: "Sample"}
	tests := []struct {
		topLine, total int
		want           string
	}{
		{0, 200, "[0%] [1/200] J.Doe - Sample"},
		{1, 200, "[1%] [2/200] J.Doe - Sample"},
		{99, 200, "[50%] [100/200] J.Doe - Sample"},
		{198, 200, "[99%] [199/200] J.Doe - Sample"},
		{199, 200, "[100%] [200/200] J.Doe - Sample"},
		{0, 1, "[100%] [1/1] J.Doe - Sample"},
	}
	for _, tt := range tests {
		if got := ReaderTitle(tt.topLine, tt.total, info); got != tt.want {
			t.Errorf("ReaderTitle(%d, %d) = %q, want %q", tt.topLine, tt.total, got, tt.want)
		}
	}
}

func TestReaderTitleEmptyBook(t *testing.T) {
	ReaderTitle(0, 0, fbutils.BookInfo{}) // must not panic

	info := fbutils.BookInfo{FirstName: "Jane", LastName: "Doe", Title: "Sample"}
	for _, top := range []int{0, -1, 5} {
		if got, want := ReaderTitle(top, 0, info), "[0%] [0/0] J.Doe - Sample"; got != want {
			t.Errorf("ReaderTitle(%d, 0) = %q, want %q", top, got, want)
		}
	}
}

func TestLibraryTitle(t *testing.T) {
	if got := LibraryTitle(""); got != "Book list []" {
		t.Errorf("LibraryTitle(\"\") = %q", got)
	}
	if got := LibraryTitle("война"); got != "Book list [война]" {
		t.Errorf("LibraryTitle(\"война\") = %q", got)
	}
}

func TestRemoveBookPrompt(t *testing.T) {
	want := "Information about book <c:bright green>'Sample Book'<c:> will be removed from the library. Continue?"
	if got := RemoveBookPrompt("Sample Book"); got != want {
		t.Errorf("RemoveBookPrompt() = %q, want %q", got, want)
	}
}

func TestFilterEditing(t *testing.T) {
	db := &fakeDb{}

	// Backspace on an empty filter changes nothing.
	if filter, changed := FilterBackspace(db); filter != "" || changed || db.setFilterCalls != 0 {
		t.Errorf("backspace on empty filter: %q changed=%v calls=%d, want no change",
			filter, changed, db.setFilterCalls)
	}

	for i, step := range []struct {
		ch   rune
		want string
	}{{'w', "w"}, {'a', "wa"}, {'я', "waя"}, {'r', "waяr"}} {
		if got := FilterAddRune(db, step.ch); got != step.want || db.filter != step.want {
			t.Errorf("after typing %q: returned %q, stored %q, want %q", step.ch, got, db.filter, step.want)
		}
		if db.setFilterCalls != i+1 {
			t.Errorf("SetFilter called %d times after %d characters", db.setFilterCalls, i+1)
		}
	}

	// Backspace removes whole characters, including multi-byte ones.
	for _, want := range []string{"waя", "wa", "w", ""} {
		got, changed := FilterBackspace(db)
		if got != want || db.filter != want || !changed {
			t.Errorf("backspace: returned %q, stored %q, changed=%v; want %q, true", got, db.filter, changed, want)
		}
	}
	if _, changed := FilterBackspace(db); changed {
		t.Error("backspace reported a change on an emptied filter")
	}
}

func TestFilterClear(t *testing.T) {
	db := &fakeDb{}

	if FilterClear(db) || db.setFilterCalls != 0 {
		t.Errorf("clearing an empty filter: calls=%d, want no change", db.setFilterCalls)
	}

	db.filter = "war and"
	if !FilterClear(db) || db.filter != "" || db.setFilterCalls != 1 {
		t.Errorf("clearing: stored %q, calls=%d; want empty filter set once", db.filter, db.setFilterCalls)
	}
}

func TestHandleLibraryKey(t *testing.T) {
	// The key codes are part of the terminal protocol. If these change, the
	// two Backspace cases below no longer test two different keys.
	if term.KeyBackspace != 0x08 || term.KeyBackspace2 != 0x7F {
		t.Fatalf("unexpected Backspace codes %#x and %#x", term.KeyBackspace, term.KeyBackspace2)
	}

	tests := []struct {
		name       string
		filter     string // the filter before the key press
		key        term.Key
		ch         rune
		want       LibraryKeyAction
		wantFilter string
		wantCalls  int // how many times the filter must be set
	}{
		{"printable character", "wa", 0, 'r', LibraryKeyFilterChanged, "war", 1},
		{"multi-byte character", "во", 0, 'й', LibraryKeyFilterChanged, "вой", 1},
		{"first character", "", 0, 'w', LibraryKeyFilterChanged, "w", 1},
		{"space", "war", term.KeySpace, 0, LibraryKeyFilterChanged, "war ", 1},
		{"space inside a phrase", "war and", term.KeySpace, 0, LibraryKeyFilterChanged, "war and ", 1},
		{"backspace 0x08", "war", term.KeyBackspace, 0, LibraryKeyFilterChanged, "wa", 1},
		{"backspace 0x7F", "war", term.KeyBackspace2, 0, LibraryKeyFilterChanged, "wa", 1},
		{"backspace 0x7F removes a whole multi-byte character", "вой", term.KeyBackspace2, 0, LibraryKeyFilterChanged, "во", 1},
		{"backspace removes a space", "war ", term.KeyBackspace2, 0, LibraryKeyFilterChanged, "war", 1},
		{"backspace 0x08 on an empty filter", "", term.KeyBackspace, 0, LibraryKeyHandled, "", 0},
		{"backspace 0x7F on an empty filter", "", term.KeyBackspace2, 0, LibraryKeyHandled, "", 0},
		{"clear", "war and peace", term.KeyCtrlU, 0, LibraryKeyFilterChanged, "", 1},
		{"clear on an empty filter", "", term.KeyCtrlU, 0, LibraryKeyHandled, "", 0},
		{"escape keeps the filter", "war", term.KeyEsc, 0, LibraryKeyClose, "war", 0},
		{"enter keeps the filter", "war", term.KeyEnter, 0, LibraryKeyOpen, "war", 0},
		{"unhandled key", "war", term.KeyF5, 0, LibraryKeyIgnored, "war", 0},
		{"table navigation key", "war", term.KeyArrowDown, 0, LibraryKeyIgnored, "war", 0},
		{"sort key", "war", term.KeyF4, 0, LibraryKeyIgnored, "war", 0},
		{"delete key", "war", term.KeyDelete, 0, LibraryKeyIgnored, "war", 0},
		{"event without key and character", "war", 0, 0, LibraryKeyIgnored, "war", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := &fakeDb{filter: tt.filter}
			if got := HandleLibraryKey(db, tt.key, tt.ch); got != tt.want {
				t.Errorf("HandleLibraryKey() = %d, want %d", got, tt.want)
			}
			if db.filter != tt.wantFilter {
				t.Errorf("filter = %q, want %q", db.filter, tt.wantFilter)
			}
			if db.setFilterCalls != tt.wantCalls {
				t.Errorf("SetFilter called %d times, want %d", db.setFilterCalls, tt.wantCalls)
			}
		})
	}
}

// Typing "war and", as in the issue, must give a filter with the space in it.
func TestHandleLibraryKeyTypesPhrase(t *testing.T) {
	db := &fakeDb{}
	for _, ch := range "war and" {
		if ch == ' ' {
			HandleLibraryKey(db, term.KeySpace, 0)
		} else {
			HandleLibraryKey(db, 0, ch)
		}
	}
	if db.filter != "war and" {
		t.Errorf("filter = %q, want %q", db.filter, "war and")
	}
}

func TestLibraryCellText(t *testing.T) {
	db := &fakeDb{books: []common.BookRecord{
		{FirstName: "Isaac", LastName: "Asimov", Title: "Foundation", LineLast: 50, LineTotal: 100},
		{FirstName: "Ray", LastName: "Bradbury", Title: "Dandelion Wine"},
	}}

	tests := []struct {
		row, col int
		want     string
		wantOK   bool
	}{
		{0, 0, "Asimov, Isaac", true},
		{0, 1, "Foundation", true},
		{0, 2, "50%", true},
		{1, 1, "Dandelion Wine", true},
		{1, 99, "", true}, // unknown column of an existing row
		{2, 0, "", false}, // the table can ask for rows that were just filtered out
		{10, 1, "", false},
	}
	for _, tt := range tests {
		got, ok := LibraryCellText(db, tt.row, tt.col)
		if got != tt.want || ok != tt.wantOK {
			t.Errorf("LibraryCellText(row %d, col %d) = %q, %v; want %q, %v",
				tt.row, tt.col, got, ok, tt.want, tt.wantOK)
		}
	}

	if _, ok := LibraryCellText(&fakeDb{}, 0, 0); ok {
		t.Error("LibraryCellText reported a cell in an empty library")
	}
}

func TestApplySort(t *testing.T) {
	author := common.FIELD_AUTHOR
	tests := []struct {
		name string
		col  int
		sort ui.SortOrder
		want []sortCall
	}{
		{"no column selected", -1, ui.SortAsc, nil},
		{"author ascending", 0, ui.SortAsc, []sortCall{{author, true}}},
		{"author descending", 0, ui.SortDesc, []sortCall{{author, false}}},
		{"title", 1, ui.SortAsc, []sortCall{{common.FIELD_TITLE, true}}},
		{"percent descending", 2, ui.SortDesc, []sortCall{{common.FIELD_PERCENT, false}}},
		{"genre", 4, ui.SortAsc, []sortCall{{common.FIELD_GENRE, true}}},
		{"added descending", 5, ui.SortDesc, []sortCall{{common.FIELD_ADDED, false}}},
		{"completed", 6, ui.SortAsc, []sortCall{{common.FIELD_COMPLETED, true}}},
		{"sorting switched off returns to the default", 1, ui.SortNone, []sortCall{{author, true}}},
		{"sequence ascending", 3, ui.SortAsc, []sortCall{{common.FIELD_SEQUENCE, true}}},
		{"sequence descending", 3, ui.SortDesc, []sortCall{{common.FIELD_SEQUENCE, false}}},
		{"file path ascending", 7, ui.SortAsc, []sortCall{{common.FIELD_FILEPATH, true}}},
		{"file path descending", 7, ui.SortDesc, []sortCall{{common.FIELD_FILEPATH, false}}},
		{"file path switched off returns to the default", 7, ui.SortNone, []sortCall{{author, true}}},
		{"column outside the table returns to the default", 8, ui.SortDesc, []sortCall{{author, true}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := &fakeDb{}
			ApplySort(db, tt.col, tt.sort)
			if !reflect.DeepEqual(db.sortCalls, tt.want) {
				t.Errorf("SetSortMode calls = %+v, want %+v", db.sortCalls, tt.want)
			}
		})
	}
}

func TestBookRecordFromInfo(t *testing.T) {
	info := fbutils.BookInfo{
		FirstName: "Jane", LastName: "Doe", Title: "Sample Book",
		Sequence: "Samples", Language: "en", Genre: "sf",
	}
	want := common.BookRecord{
		FirstName: "Jane", LastName: "Doe", Title: "Sample Book",
		Sequence: "Samples", Language: "en", Genre: "sf",
	}
	if got := BookRecordFromInfo(info); got != want {
		t.Errorf("BookRecordFromInfo() = %+v, want %+v", got, want)
	}
}

// CloseBook is tested against the real configuration and library code, with
// the home directory pointing to a temporary directory.

func TestCloseBookSavesProgress(t *testing.T) {
	conf, _ := newTestConfig(t)
	conf.InitDatabase()

	bookPath := sampleBookPath(t)
	conf.LastFile = bookPath
	conf.LastPosition = 12
	conf.LastLength = 340
	conf.Info = fbutils.BookInfo{
		FirstName: "Jane", LastName: "Doe", Title: "Sample Book",
		Sequence: "Samples", Language: "en", Genre: "sf",
	}

	CloseBook(conf)

	// The "last" file is written ...
	reread := cf.InitConfig()
	if reread.LastFile != bookPath || reread.LastPosition != 12 || reread.LastLength != 340 {
		t.Errorf("last file info = %q %d/%d, want %q 12/340",
			reread.LastFile, reread.LastPosition, reread.LastLength, bookPath)
	}

	// ... and the book is added to the library.
	reread.InitDatabase()
	b, found := reread.DbDriver.BookByFilePath(bookPath)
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
	reread.LastFile = bookPath
	reread.LastPosition = 200
	reread.LastLength = 340
	CloseBook(reread)

	again := cf.InitConfig()
	again.InitDatabase()
	if n := len(again.DbDriver.FilteredBooks()); n != 1 {
		t.Errorf("library has %d books after closing the same book twice, want 1", n)
	}
	if b, _ := again.DbDriver.BookByFilePath(bookPath); b.LineLast != 200 {
		t.Errorf("library position after the second close = %d, want 200", b.LineLast)
	}
}

func TestCloseBookWithoutLibrary(t *testing.T) {
	conf, confDir := newTestConfig(t)
	conf.UseDb = false
	conf.LastFile = "book.fb2"
	conf.LastPosition = 5
	conf.LastLength = 50

	CloseBook(conf) // DbDriver is nil and must not be used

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
			conf, confDir := newTestConfig(t)
			conf.InitDatabase()
			conf.LastFile = tt.lastFile
			conf.LastLength = tt.lastLen

			CloseBook(conf)

			if _, err := os.Stat(filepath.Join(confDir, common.LASTFILE)); !os.IsNotExist(err) {
				t.Errorf("last file was written (stat error: %v), want nothing saved", err)
			}
			reread := cf.InitConfig()
			reread.InitDatabase()
			if n := len(reread.DbDriver.FilteredBooks()); n != 0 {
				t.Errorf("library has %d books, want 0", n)
			}
		})
	}
}

// The tests below check that a failed save is reported (issue #6).

func openBookForClose(conf *cf.Config) {
	conf.LastFile = "book.fb2"
	conf.LastPosition = 5
	conf.LastLength = 50
}

func TestCloseBookSucceeds(t *testing.T) {
	conf, _ := newTestConfig(t)
	if err := conf.InitDatabase(); err != nil {
		t.Fatalf("InitDatabase: %v", err)
	}
	openBookForClose(conf)
	if err := CloseBook(conf); err != nil {
		t.Errorf("CloseBook: %v", err)
	}

	// Nothing open: nothing to save and nothing to report.
	conf, _ = newTestConfig(t)
	fake := &fakeDb{updateErr: errors.New("must not be called")}
	conf.DbDriver = fake
	if err := CloseBook(conf); err != nil || fake.updates != 0 {
		t.Errorf("CloseBook with nothing open: error %v, %d library updates; want neither", err, fake.updates)
	}
}

func TestCloseBookReportsLibraryFailure(t *testing.T) {
	conf, confDir := newTestConfig(t)
	libraryErr := errors.New("library is read-only")
	conf.DbDriver = &fakeDb{updateErr: libraryErr}
	openBookForClose(conf)

	if err := CloseBook(conf); !errors.Is(err, libraryErr) {
		t.Errorf("CloseBook error = %v, want the error of the library", err)
	}
	// The other half of the progress is still saved.
	if _, err := os.Stat(filepath.Join(confDir, common.LASTFILE)); err != nil {
		t.Errorf("last file was not written: %v", err)
	}
}

func TestCloseBookReportsEveryFailure(t *testing.T) {
	// A file where the configuration directory must be: neither the last
	// file nor the library can be written.
	conf, confDir := newTestConfig(t)
	if err := os.MkdirAll(filepath.Dir(confDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(confDir, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	// The last file fails first; the library is still tried.
	libraryErr := errors.New("library is read-only")
	fake := &fakeDb{updateErr: libraryErr}
	conf.DbDriver = fake
	openBookForClose(conf)
	err := CloseBook(conf)
	if err == nil || fake.updates != 1 {
		t.Fatalf("CloseBook error = %v with %d library updates, want an error and 1 update", err, fake.updates)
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
	conf.InitDatabase()
	err = CloseBook(conf)
	if err == nil {
		t.Fatal("CloseBook with nothing writable returned no error")
	}
	msg = err.Error()
	if !strings.Contains(msg, "cannot save the last opened book") || !strings.Contains(msg, "to the library") ||
		strings.Contains(msg, "\n") {
		t.Errorf("error = %q, want both failures on one line", msg)
	}
	if _, found := conf.DbDriver.BookByFilePath("book.fb2"); found {
		t.Error("a book that was not saved is in the library")
	}

	// With the library off only the last file is reported.
	conf.UseDb = false
	conf.DbDriver = nil
	if err := CloseBook(conf); err == nil || strings.Contains(err.Error(), "library") {
		t.Errorf("CloseBook with the library off: error = %v, want only the last file", err)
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

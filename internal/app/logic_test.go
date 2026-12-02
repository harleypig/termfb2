package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/harleypig/termfb2/internal/common"
	cf "github.com/harleypig/termfb2/internal/config"
	fbutils "github.com/harleypig/termfb2/internal/fb2text"
)

// fakeDb is an in-memory common.BookDb that records how it was called.
type fakeDb struct {
	books          []common.BookRecord
	filter         string
	setFilterCalls int
	sortCalls      []sortCall
	deleted        []int
	updates        int
	// what the last UpdateBookInDb was called with
	lastPath                 string
	lastPosition, lastLength int
	// updateErr is returned by UpdateBookInDb
	updateErr error
	// onUpdate, if it is set, is called by UpdateBookInDb
	onUpdate func()
	// deleteErr is returned by DeleteBookByIndex
	deleteErr error
	// merged are the MergeBooks calls; mergeErr is returned by MergeBooks,
	// which changes nothing then
	merged   []mergeCall
	mergeErr error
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

// Books returns every book; the fake does not filter.
func (f *fakeDb) Books() []common.BookRecord { return f.books }

// MergeBooks keeps the first record under paths, under newPath, and drops
// the other ones; the fake does not merge their fields. The books are copied
// first, as a test may share them between fakes.
func (f *fakeDb) MergeBooks(paths []string, newPath string) error {
	f.merged = append(f.merged, mergeCall{paths, newPath})
	if f.mergeErr != nil {
		return f.mergeErr
	}

	kept := false
	books := make([]common.BookRecord, 0, len(f.books))
	for _, b := range f.books {
		if slices.Contains(paths, b.FilePath) {
			if kept {
				continue
			}
			b.FilePath, kept = newPath, true
		}
		books = append(books, b)
	}
	f.books = books
	return nil
}

type mergeCall struct {
	paths   []string
	newPath string
}

func (f *fakeDb) DeleteBookByIndex(index int) error {
	f.deleted = append(f.deleted, index)
	return f.deleteErr
}

func (f *fakeDb) UpdateBookInDb(bookPath string, position, length int, atEnd bool, bookInfo *common.BookRecord) error {
	f.updates++
	f.lastPath, f.lastPosition, f.lastLength = bookPath, position, length
	if f.onUpdate != nil {
		f.onUpdate()
	}
	return f.updateErr
}

func (f *fakeDb) SetSortMode(field string, asc bool) {
	f.sortCalls = append(f.sortCalls, sortCall{field, asc})
}

// SortMode returns what the last SetSortMode call set; like the library, a
// fake that was never sorted is in the default order.
func (f *fakeDb) SortMode() (string, bool) {
	if len(f.sortCalls) == 0 {
		return common.FIELD_AUTHOR, true
	}
	last := f.sortCalls[len(f.sortCalls)-1]
	return last.field, last.asc
}

func (f *fakeDb) BookByFilePath(filePath string) (common.BookRecord, bool) {
	for _, b := range f.books {
		if b.FilePath == filePath {
			return b, true
		}
	}
	return common.BookRecord{}, false
}

// mustNewSession begins a session as a start of the program does: with the
// configuration and the last opened book read from the home directory set up
// by newTestSession. The library is not opened.
func mustNewSession(t *testing.T) *Session {
	t.Helper()
	conf, err := cf.InitConfigIn("")
	if err != nil {
		t.Fatalf("InitConfigIn: %v", err)
	}
	return NewSession(conf)
}

// newTestSession returns a session whose files live under a temporary home
// directory, and the directory of its configuration. The executable is in a
// temporary directory of its own (conf.BinPath).
func newTestSession(t *testing.T) (*Session, string) {
	t.Helper()
	_, home := systemDirs(t)
	// an earlier installation, so that all files are in one directory
	if err := os.MkdirAll(filepath.Join(home, common.VENDOR, common.APPNAME), 0o755); err != nil {
		t.Fatal(err)
	}

	s := mustNewSession(t)
	if s.conf.Portable {
		t.Fatal("test configuration is portable: a termfb2.conf sits next to the executable")
	}
	return s, filepath.Join(home, common.VENDOR, common.APPNAME)
}

// systemDirs gives the test a directory of the executable and a home
// directory of its own (config.SetSystemDirs) and clears the environment
// variable that names a configuration directory. Nothing is written next to
// the test binary or below the home directory of the user who runs the
// tests, and no other environment variable is changed.
func systemDirs(t *testing.T) (binDir, home string) {
	t.Helper()
	binDir, home = t.TempDir(), t.TempDir()
	t.Cleanup(cf.SetSystemDirs(binDir, home))
	t.Setenv(cf.ConfigDirEnv, "")
	return binDir, home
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
	// A name on the command line is relative to the current directory,
	// wherever the executable is (issue #7).
	cwd := t.TempDir()
	t.Chdir(cwd)
	absBook := filepath.Join(cwd, "books", "a.fb2")

	tests := []struct {
		name     string
		fileName string
		want     string
	}{
		{"no file", "", ""},
		{"absolute path is kept", absBook, absBook},
		{"absolute path is cleaned", rawPath(cwd, "other", "..", "books", ".", "a.fb2"), absBook},
		{"relative path is made absolute", filepath.Join("books", "a.fb2"), absBook},
		{"relative path is cleaned", rawPath(".", "books", "..", "books", "a.fb2"), absBook},
		{"relative path above the current directory", rawPath("..", "a.fb2"), filepath.Join(filepath.Dir(cwd), "a.fb2")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ResolveBookPath(tt.fileName); got != tt.want {
				t.Errorf("ResolveBookPath(%q) = %q, want %q", tt.fileName, got, tt.want)
			}
		})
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

func TestOpenBook(t *testing.T) {
	s := &Session{}
	if err := s.openBook(sampleBook, 40); err != nil {
		t.Fatalf("openBook: %v", err)
	}
	checkSampleInfo(t, s.book.Info)
	if len(s.lines) == 0 {
		t.Fatal("openBook produced no lines")
	}
	for i, line := range s.lines {
		if n := utf8.RuneCountInString(line); n > 40 {
			t.Errorf("line %d is %d runes wide, want at most 40", i, n)
		}
	}
	plain := s.lines

	// The justify option is passed on to the formatter.
	s = &Session{conf: cf.Config{Justify: true}}
	if err := s.openBook(sampleBook, 40); err != nil {
		t.Fatalf("openBook: %v", err)
	}
	if reflect.DeepEqual(s.lines, plain) {
		t.Error("justified text is identical to plain text")
	}

	// A narrower reader needs more lines.
	s = &Session{}
	if err := s.openBook(sampleBook, 25); err != nil {
		t.Fatalf("openBook: %v", err)
	}
	if len(s.lines) <= len(plain) {
		t.Errorf("width 25 gives %d lines, width 40 gives %d; want more for the narrower width",
			len(s.lines), len(plain))
	}

	// A book that cannot be read is an error and the previous book stays.
	narrow := s.lines
	if err := s.openBook(filepath.Join(t.TempDir(), "missing.fb2"), 40); err == nil {
		t.Error("openBook of a missing book returned no error")
	}
	if !reflect.DeepEqual(s.lines, narrow) {
		t.Errorf("missing book changed the lines of the current book")
	}
	checkSampleInfo(t, s.book.Info)
}

func TestRestorePosition(t *testing.T) {
	// The book is formatted to 200 lines in every case. After the call the
	// saved length is always those 200 lines: the position is a line of the
	// book as it is formatted now.
	lines := make([]string, 200)
	library := []common.BookRecord{
		{FilePath: "library.fb2", LineLast: 30, LineTotal: 300},
		{FilePath: "same.fb2", LineLast: 120, LineTotal: 200},
		{FilePath: "finished.fb2", LineLast: 299, LineTotal: 300},
		{FilePath: "past.fb2", LineLast: 900, LineTotal: 300},
		{FilePath: "negative.fb2", LineLast: -3, LineTotal: 300},
		{FilePath: "nototal.fb2", LineLast: 12, LineTotal: 0},
	}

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
			// 50 * 199 / 99 = 100.5
			name:     "last book, narrower terminal: position is scaled up",
			lastFile: "last.fb2", lastFileConf: "last.fb2", lastPos: 50, lastLen: 100, useDb: true,
			fileName: "last.fb2", wantPos: 100, wantLen: 200,
		},
		{
			// 300 * 199 / 399 = 149.6
			name:     "last book, wider terminal: position is scaled down",
			lastFile: "last.fb2", lastFileConf: "last.fb2", lastPos: 300, lastLen: 400, useDb: true,
			fileName: "last.fb2", wantPos: 149, wantLen: 200,
		},
		{
			name:     "last book, library off: position is scaled",
			lastFile: "last.fb2", lastFileConf: "last.fb2", lastPos: 50, lastLen: 100, useDb: false,
			fileName: "last.fb2", wantPos: 100, wantLen: 200,
		},
		{
			name:     "last book reopened without an argument: position is scaled",
			lastFile: "last.fb2", lastFileConf: "last.fb2", lastPos: 50, lastLen: 100, useDb: false,
			fileName: "", wantPos: 100, wantLen: 200,
		},
		{
			name:     "last book on its last line stays on the last line",
			lastFile: "last.fb2", lastFileConf: "last.fb2", lastPos: 99, lastLen: 100, useDb: true,
			fileName: "last.fb2", wantPos: 199, wantLen: 200,
		},
		{
			name:     "no saved length: position is kept",
			lastFile: "last.fb2", lastFileConf: "last.fb2", lastPos: 7, lastLen: 0, useDb: true,
			fileName: "last.fb2", wantPos: 7, wantLen: 200,
		},
		{
			name:     "no saved length, position past the end: last line",
			lastFile: "last.fb2", lastFileConf: "last.fb2", lastPos: 200, lastLen: 0, useDb: true,
			fileName: "last.fb2", wantPos: 199, wantLen: 200,
		},
		{
			name:     "saved position past the saved length: last line",
			lastFile: "last.fb2", lastFileConf: "last.fb2", lastPos: 5000, lastLen: 100, useDb: true,
			fileName: "last.fb2", wantPos: 199, wantLen: 200,
		},
		{
			name:     "negative saved position: first line",
			lastFile: "last.fb2", lastFileConf: "last.fb2", lastPos: -50, lastLen: 100, useDb: false,
			fileName: "last.fb2", wantPos: 0, wantLen: 200,
		},
		{
			name:     "negative saved length: position is only limited",
			lastFile: "last.fb2", lastFileConf: "last.fb2", lastPos: 50, lastLen: -100, useDb: false,
			fileName: "last.fb2", wantPos: 50, wantLen: 200,
		},
		{
			// 30 * 199 / 299 = 19.9
			name:     "another book found in the library: its position is scaled",
			lastFile: "library.fb2", lastFileConf: "last.fb2", lastPos: 50, lastLen: 200, useDb: true,
			fileName: "library.fb2", wantPos: 19, wantLen: 200,
		},
		{
			name:     "another book, library position at the same width",
			lastFile: "same.fb2", lastFileConf: "last.fb2", lastPos: 50, lastLen: 100, useDb: true,
			fileName: "same.fb2", wantPos: 120, wantLen: 200,
		},
		{
			name:     "another book, library position on the last line",
			lastFile: "finished.fb2", lastFileConf: "last.fb2", lastPos: 50, lastLen: 200, useDb: true,
			fileName: "finished.fb2", wantPos: 199, wantLen: 200,
		},
		{
			name:     "another book, library position past the end: last line",
			lastFile: "past.fb2", lastFileConf: "last.fb2", lastPos: 50, lastLen: 200, useDb: true,
			fileName: "past.fb2", wantPos: 199, wantLen: 200,
		},
		{
			name:     "another book, negative library position: first line",
			lastFile: "negative.fb2", lastFileConf: "last.fb2", lastPos: 50, lastLen: 200, useDb: true,
			fileName: "negative.fb2", wantPos: 0, wantLen: 200,
		},
		{
			name:     "another book, library record without a length: position is only limited",
			lastFile: "nototal.fb2", lastFileConf: "last.fb2", lastPos: 50, lastLen: 100, useDb: true,
			fileName: "nototal.fb2", wantPos: 12, wantLen: 200,
		},
		{
			name:     "another book not in the library: starts from the beginning",
			lastFile: "new.fb2", lastFileConf: "last.fb2", lastPos: 50, lastLen: 200, useDb: true,
			fileName: "new.fb2", wantPos: 0, wantLen: 200,
		},
		{
			name:     "another book with the library off: starts from the beginning",
			lastFile: "new.fb2", lastFileConf: "last.fb2", lastPos: 50, lastLen: 200, useDb: false,
			fileName: "new.fb2", wantPos: 0, wantLen: 200,
		},
		{
			// the library is not asked when it is off, even about a book
			// that would be found in it
			name:     "another book with the library off, different width: starts from the beginning",
			lastFile: "library.fb2", lastFileConf: "last.fb2", lastPos: 50, lastLen: 100, useDb: false,
			fileName: "library.fb2", wantPos: 0, wantLen: 200,
		},
		{
			name:     "first start: no last book, book not in the library",
			lastFile: "new.fb2", lastFileConf: "", lastPos: 0, lastLen: 0, useDb: true,
			fileName: "new.fb2", wantPos: 0, wantLen: 200,
		},
		{
			name:     "no file name and nothing saved",
			lastFile: "", lastFileConf: "", lastPos: 0, lastLen: 0, useDb: true,
			fileName: "", wantPos: 0, wantLen: 200,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &Session{
				file:  tt.lastFile,
				saved: cf.LastFileInfo{File: tt.lastFileConf, Position: tt.lastPos, Length: tt.lastLen},
				lines: lines,
			}
			if tt.useDb {
				s.library = &fakeDb{books: library}
			}

			s.restorePosition(tt.fileName)

			if s.position != tt.wantPos || s.length != tt.wantLen {
				t.Errorf("position = %d/%d, want %d/%d",
					s.position, s.length, tt.wantPos, tt.wantLen)
			}
		})
	}
}

// A book that cannot be loaded must not cost the progress saved for it: with
// the length cleared, closeBook saves nothing.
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
			s := &Session{
				file:     tt.lastFile,
				saved:    cf.LastFileInfo{File: tt.lastFileConf, Position: 50, Length: 200},
				position: 50,
				length:   200,
				library:  &fakeDb{books: []common.BookRecord{inLibrary}},
			}

			s.restorePosition(tt.lastFile)

			if s.length != 0 {
				t.Errorf("length = %d, want 0 so that nothing is saved on close", s.length)
			}
		})
	}
}

func TestScalePosition(t *testing.T) {
	// int64, so that the cases past 32 bits are written once; where an int
	// has 32 bits they are skipped (#52)
	tests := []struct {
		name                   string
		position, total, lines int64
		want                   int64
	}{
		{"same width", 50, 200, 200, 50},
		{"same width, first line", 0, 200, 200, 0},
		{"same width, last line", 199, 200, 200, 199},
		{"narrower terminal: more lines", 30, 300, 600, 60},    // 30*599/299 = 60.1
		{"narrower terminal, rounded down", 50, 100, 200, 100}, // 50*199/99 = 100.5
		{"wider terminal: fewer lines", 300, 400, 200, 149},    // 300*199/399 = 149.6
		{"wider terminal, exact", 100, 201, 101, 50},           // 100*100/200
		{"first line stays first", 0, 100, 250, 0},
		{"last line stays last, more lines", 99, 100, 250, 249},
		{"last line stays last, fewer lines", 249, 250, 100, 99},
		{"line before the last is not the end", 98, 100, 250, 246}, // 98*249/99 = 246.5
		{"line before the last is not the end, fewer lines", 248, 250, 100, 98},
		{"second line of a long book in a short one", 1, 1000, 10, 0},
		{"past the end", 100, 100, 250, 249},
		{"far past the end", 1 << 40, 100, 250, 249},
		{"negative position", -1, 100, 250, 0},
		{"very negative position", -1 << 40, 100, 250, 0},
		{"total of 0: position is kept", 7, 0, 250, 7},
		{"total of 0, position past the end", 250, 0, 250, 249},
		{"total of 0, negative position", -7, 0, 250, 0},
		{"negative total: position is kept", 7, -100, 250, 7},
		{"total of 1", 0, 1, 250, 0},
		{"total of 1, position past the end", 1, 1, 250, 249},
		{"total of 2, second line is the last", 1, 2, 250, 249},
		{"book of one line", 50, 100, 1, 0},
		{"book of one line, last line", 99, 100, 1, 0},
		{"book of two lines", 50, 100, 2, 0},
		{"book of two lines, last line", 99, 100, 2, 1},
		{"no lines", 50, 100, 0, 0},
		{"negative lines", 50, 100, -5, 0},
		{"nothing at all", 0, 0, 0, 0},
		{"huge book does not overflow", 1 << 30, 1 << 31, 1 << 31, 1 << 30},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			position, total, lines, want := int(tt.position), int(tt.total), int(tt.lines), int(tt.want)
			if int64(position) != tt.position || int64(total) != tt.total || int64(lines) != tt.lines || int64(want) != tt.want {
				t.Skip("the numbers do not fit an int of this system")
			}
			if got := ScalePosition(position, total, lines); got != want {
				t.Errorf("ScalePosition(%d, %d, %d) = %d, want %d",
					position, total, lines, got, want)
			}
		})
	}
}

// The rule as a whole, for every position of small books: the result is a
// line of the book, the ends map to the ends, the order of positions is
// kept, and nothing changes at the same width.
func TestScalePositionProperties(t *testing.T) {
	for total := -1; total <= 40; total++ {
		for lines := 1; lines <= 40; lines++ {
			prev := 0
			for position := -3; position <= total+3; position++ {
				got := ScalePosition(position, total, lines)
				if got < 0 || got > lines-1 {
					t.Fatalf("ScalePosition(%d, %d, %d) = %d, outside 0..%d", position, total, lines, got, lines-1)
				}
				if got < prev {
					t.Fatalf("ScalePosition(%d, %d, %d) = %d, less than %d for the line before",
						position, total, lines, got, prev)
				}
				prev = got

				if position <= 0 && got != 0 {
					t.Fatalf("ScalePosition(%d, %d, %d) = %d, want 0", position, total, lines, got)
				}
				if total > 0 && position >= total-1 && position > 0 && got != lines-1 {
					t.Fatalf("ScalePosition(%d, %d, %d) = %d, want the last line %d", position, total, lines, got, lines-1)
				}
				if total > 2 && lines > 1 && position > 0 && position < total-1 && lines >= total && got == lines-1 {
					t.Fatalf("ScalePosition(%d, %d, %d) = %d: a line before the last became the last",
						position, total, lines, got)
				}
				if total == lines && position >= 0 && position < total && got != position {
					t.Fatalf("ScalePosition(%d, %d, %d) = %d, want it unchanged", position, total, lines, got)
				}
			}
		}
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
			first, _ := newTestSession(t)
			first.conf.UseDb = useDb
			first.OpenLibrary()

			bookPath := sampleBookPath(t)
			first.openBook(bookPath, 40)
			total := len(first.lines)
			if total < 4 {
				t.Fatalf("sample book has only %d lines at width 40", total)
			}
			first.file = bookPath
			first.position = total / 2
			first.length = total
			first.closeBook()

			// Second run, same width.
			second := mustNewSession(t)
			second.conf.UseDb = useDb
			fileName := second.ChooseBook("")
			if fileName != bookPath {
				t.Fatalf("book to open = %q, want %q", fileName, bookPath)
			}
			second.OpenLibrary()
			second.openBook(fileName, 40)
			second.restorePosition(fileName)
			if second.position != total/2 {
				t.Errorf("position at the same width = %d, want %d", second.position, total/2)
			}

			// Third run in a narrower terminal: same place in the book.
			third := mustNewSession(t)
			third.conf.UseDb = useDb
			fileName = third.ChooseBook("")
			third.OpenLibrary()
			third.openBook(fileName, 25)
			third.restorePosition(fileName)
			narrow := len(third.lines)
			if narrow <= total {
				t.Fatalf("sample book has %d lines at width 25 and %d at width 40, want more", narrow, total)
			}
			if want := (total / 2) * (narrow - 1) / (total - 1); third.position != want {
				t.Errorf("position at width 25 = %d, want %d", third.position, want)
			}
			if third.length != narrow {
				t.Errorf("length at width 25 = %d, want %d", third.length, narrow)
			}
		})
	}
}

// The last book is gone (deleted, or its drive is not mounted): starting and
// closing the application must keep the progress saved for it.
func TestStartupKeepsProgressOfMissingLastBook(t *testing.T) {
	first, _ := newTestSession(t)
	first.OpenLibrary()

	bookPath := filepath.Join(t.TempDir(), "missing.fb2")
	first.file = bookPath
	first.position = 12
	first.length = 340
	first.closeBook()

	second := mustNewSession(t)
	fileName := second.ChooseBook("")
	second.OpenLibrary()
	second.openBook(fileName, 40)
	second.restorePosition(fileName)
	second.closeBook()

	third := mustNewSession(t)
	if third.saved.File != bookPath || third.saved.Position != 12 || third.saved.Length != 340 {
		t.Errorf("last file info = %q %d/%d, want %q 12/340",
			third.saved.File, third.saved.Position, third.saved.Length, bookPath)
	}
	third.OpenLibrary()
	if b, _ := third.library.BookByFilePath(bookPath); b.LineLast != 12 || b.LineTotal != 340 {
		t.Errorf("library position = %d/%d, want 12/340", b.LineLast, b.LineTotal)
	}
}

func TestRestorePositionScalesLibraryPosition(t *testing.T) {
	s := &Session{
		file:    "library.fb2",
		saved:   cf.LastFileInfo{File: "last.fb2"},
		lines:   make([]string, 600),
		library: &fakeDb{books: []common.BookRecord{{FilePath: "library.fb2", LineLast: 30, LineTotal: 300}}},
	}
	s.restorePosition("library.fb2")
	if s.position != 60 {
		t.Errorf("position = %d, want 60 (30 of 300 lines scaled to 600 lines)", s.position)
	}
}

func TestPrepareLibraryBook(t *testing.T) {
	bookPath := sampleBookPath(t)

	s := &Session{file: "previous.fb2", position: 77, length: 999}
	pos, err := s.prepareLibraryBook(common.BookRecord{FilePath: bookPath, LineLast: 3}, 40)
	if err != nil {
		t.Fatalf("prepareLibraryBook: %v", err)
	}

	if pos != 3 {
		t.Errorf("start position = %d, want the saved position 3", pos)
	}
	checkSampleInfo(t, s.book.Info)
	if s.file != bookPath {
		t.Errorf("file = %q, want %q", s.file, bookPath)
	}
	if len(s.lines) == 0 || s.length != len(s.lines) {
		t.Errorf("length = %d with %d lines, want them equal and non-zero", s.length, len(s.lines))
	}
	// The caller sets the position after resizing the reader widget.
	if s.position != 77 {
		t.Errorf("position = %d, want it untouched (77)", s.position)
	}

	// A saved position past the end is limited to the last line.
	total := len(s.lines)
	for _, saved := range []int{total, total + 100} {
		pos, err = s.prepareLibraryBook(common.BookRecord{FilePath: bookPath, LineLast: saved}, 40)
		if err != nil || pos != total-1 {
			t.Errorf("saved position %d of %d lines: start = %d (error %v), want %d", saved, total, pos, err, total-1)
		}
	}
	if pos, err = s.prepareLibraryBook(common.BookRecord{FilePath: bookPath, LineLast: total - 1}, 40); err != nil || pos != total-1 {
		t.Errorf("saved position on the last line: start = %d (error %v), want %d", pos, err, total-1)
	}

	// A negative saved position starts from the first line.
	if pos, err = s.prepareLibraryBook(common.BookRecord{FilePath: bookPath, LineLast: -5}, 40); err != nil || pos != 0 {
		t.Errorf("negative saved position: start = %d (error %v), want 0", pos, err)
	}
}

// A position saved in the library at another width is scaled to the book as
// it is formatted for the reader now.
func TestPrepareLibraryBookScalesPosition(t *testing.T) {
	bookPath := sampleBookPath(t)

	s := &Session{}
	if err := s.openBook(bookPath, 40); err != nil {
		t.Fatalf("openBook: %v", err)
	}
	total := len(s.lines)
	if total < 4 {
		t.Fatalf("sample book has only %d lines at width 40", total)
	}

	tests := []struct {
		name             string
		lineLast, saved  int
		wantPos, wantLen int
	}{
		{"same width", total / 2, total, total / 2, total},
		{"saved in a narrower terminal", total, 2*total - 1, total / 2, total},
		{"saved in a wider terminal", 1, 3, (total - 1) / 2, total},
		{"first line", 0, 5 * total, 0, total},
		{"last line, saved in a narrower terminal", 5*total - 1, 5 * total, total - 1, total},
		{"last line, saved in a wider terminal", 1, 2, total - 1, total},
		{"past the end of the saved length", 7 * total, 5 * total, total - 1, total},
		{"negative", -1, 5 * total, 0, total},
		{"no saved length", 2, 0, 2, total},
		{"no saved length, past the end", total + 3, 0, total - 1, total},
		{"negative saved length", 2, -10, 2, total},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &Session{file: "previous.fb2", position: 77, length: 999}
			b := common.BookRecord{FilePath: bookPath, LineLast: tt.lineLast, LineTotal: tt.saved}
			pos, err := s.prepareLibraryBook(b, 40)
			if err != nil {
				t.Fatalf("prepareLibraryBook: %v", err)
			}
			if pos != tt.wantPos || s.length != tt.wantLen {
				t.Errorf("saved %d/%d: start = %d of %d, want %d of %d",
					tt.lineLast, tt.saved, pos, s.length, tt.wantPos, tt.wantLen)
			}
		})
	}
}

func TestPrepareLibraryBookMissingFile(t *testing.T) {
	s := &Session{}
	missing := filepath.Join(t.TempDir(), "missing.fb2")
	pos, err := s.prepareLibraryBook(common.BookRecord{FilePath: missing, LineLast: 10}, 40)
	if pos < 0 {
		t.Errorf("start position = %d, want 0 or more", pos)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("error = %v, want one that reports a missing file", err)
	}
}

func TestPrepareLibraryBookKeepsCurrentBookOnError(t *testing.T) {
	bookPath := sampleBookPath(t)
	s := &Session{}
	if _, err := s.prepareLibraryBook(common.BookRecord{FilePath: bookPath}, 40); err != nil {
		t.Fatalf("prepareLibraryBook: %v", err)
	}
	s.position = 4
	lines, length := s.lines, s.length

	notBook := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(notBook, []byte("just some text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(t.TempDir(), "missing.fb2"), t.TempDir(), notBook} {
		pos, err := s.prepareLibraryBook(common.BookRecord{FilePath: path, LineLast: 10}, 40)
		if err == nil || pos != 0 {
			t.Errorf("%s: start = %d, error = %v; want 0 and an error", path, pos, err)
		}
		if s.file != bookPath || s.position != 4 || s.length != length ||
			!reflect.DeepEqual(s.lines, lines) {
			t.Errorf("%s: the current book was changed: file %q, position %d/%d, %d lines",
				path, s.file, s.position, s.length, len(s.lines))
		}
		checkSampleInfo(t, s.book.Info)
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

func TestCheckBookRemovable(t *testing.T) {
	dir := t.TempDir()
	open := filepath.Join(dir, "books", "open.fb2")
	other := filepath.Join(dir, "books", "other.fb2")
	s := &Session{file: open, conf: cf.Config{BinPath: dir}}

	if err := s.checkBookRemovable(common.BookRecord{FilePath: other, Title: "Other"}); err != nil {
		t.Errorf("a book that is not open cannot be removed: %v", err)
	}

	// The open book is refused under any spelling of its path, including the
	// relative one an earlier version or portable mode stores.
	for _, spelling := range []string{
		open,
		filepath.Join(dir, "books", ".", "x", "..", "open.fb2"),
		filepath.Join("books", "open.fb2"),
		"books/open.fb2",
	} {
		err := s.checkBookRemovable(common.BookRecord{FilePath: spelling, Title: "Sample Book"})
		if err == nil {
			t.Errorf("the open book stored as %q can be removed", spelling)
			continue
		}
		want := "'Sample Book' is open in the reader and cannot be removed from the library"
		if err.Error() != want {
			t.Errorf("message = %q, want %q", err.Error(), want)
		}
	}

	// Portable mode stores the open book by a relative name.
	portable := &Session{file: "books/open.fb2", conf: cf.Config{BinPath: dir, Portable: true}}
	if err := portable.checkBookRemovable(common.BookRecord{FilePath: open}); err == nil {
		t.Error("portable mode: the open book can be removed")
	}
	if err := portable.checkBookRemovable(common.BookRecord{FilePath: other}); err != nil {
		t.Errorf("portable mode: a book that is not open cannot be removed: %v", err)
	}

	// With no book open nothing is refused.
	if err := (&Session{conf: cf.Config{BinPath: dir}}).checkBookRemovable(common.BookRecord{FilePath: open}); err != nil {
		t.Errorf("no book open: %v", err)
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

// What the display reports as which key - the two codes terminals send for
// Backspace, the space bar - is tested where the display is (package tui).
func TestHandleLibraryKey(t *testing.T) {
	tests := []struct {
		name       string
		filter     string // the filter before the key press
		key        Key
		ch         rune
		want       LibraryKeyAction
		wantFilter string
		wantCalls  int // how many times the filter must be set
	}{
		{"printable character", "wa", KeyChar, 'r', LibraryKeyFilterChanged, "war", 1},
		{"multi-byte character", "во", KeyChar, 'й', LibraryKeyFilterChanged, "вой", 1},
		{"first character", "", KeyChar, 'w', LibraryKeyFilterChanged, "w", 1},
		{"space", "war", KeyChar, ' ', LibraryKeyFilterChanged, "war ", 1},
		{"space inside a phrase", "war and", KeyChar, ' ', LibraryKeyFilterChanged, "war and ", 1},
		{"backspace", "war", KeyBackspace, 0, LibraryKeyFilterChanged, "wa", 1},
		{"backspace removes a whole multi-byte character", "вой", KeyBackspace, 0, LibraryKeyFilterChanged, "во", 1},
		{"backspace removes a space", "war ", KeyBackspace, 0, LibraryKeyFilterChanged, "war", 1},
		{"backspace on an empty filter", "", KeyBackspace, 0, LibraryKeyHandled, "", 0},
		{"clear", "war and peace", KeyCtrlU, 0, LibraryKeyFilterChanged, "", 1},
		{"clear on an empty filter", "", KeyCtrlU, 0, LibraryKeyHandled, "", 0},
		{"escape keeps the filter", "war", KeyEscape, 0, LibraryKeyClose, "war", 0},
		{"enter keeps the filter", "war", KeyEnter, 0, LibraryKeyOpen, "war", 0},
		{"F2 closes and keeps the filter (#37)", "war", KeyF2, 0, LibraryKeyClose, "war", 0},
		// the keys of the table (the arrows, the sort key, Delete) and
		// every other key the application has no use for
		{"unhandled key", "war", KeyOther, 0, LibraryKeyIgnored, "war", 0},
		{"a key that types nothing", "war", KeyChar, 0, LibraryKeyIgnored, "war", 0},
		// the character is that of a typed character only
		{"backspace with a character", "war", KeyBackspace, 'x', LibraryKeyFilterChanged, "wa", 1},
		{"escape with a character", "war", KeyEscape, 'x', LibraryKeyClose, "war", 0},
		{"unhandled key with a character", "war", KeyOther, 'x', LibraryKeyIgnored, "war", 0},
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
		HandleLibraryKey(db, KeyChar, ch)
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
		{0, 2, "51%", true},
		{1, 1, "Dandelion Wine", true},
		{1, 99, "", true}, // unknown column of an existing row
		{2, 0, "", false}, // the table can ask for rows that were just filtered out
		{10, 1, "", false},
	}
	for _, tt := range tests {
		got, ok := LibraryCellText(db, tt.row, tt.col, time.UTC)
		if got != tt.want || ok != tt.wantOK {
			t.Errorf("LibraryCellText(row %d, col %d) = %q, %v; want %q, %v",
				tt.row, tt.col, got, ok, tt.want, tt.wantOK)
		}
	}

	if _, ok := LibraryCellText(&fakeDb{}, 0, 0, time.UTC); ok {
		t.Error("LibraryCellText reported a cell in an empty library")
	}

	// a time is shown in the zone that is given
	db.books[1].Added = "2026-11-30T18:14:45Z"
	if got, _ := LibraryCellText(db, 1, 5, time.FixedZone("UTC-7", -7*60*60)); got != "2026-11-30 11:14" {
		t.Errorf("Added in UTC-7 = %q, want %q", got, "2026-11-30 11:14")
	}
}

func TestApplySort(t *testing.T) {
	author := common.FIELD_AUTHOR
	tests := []struct {
		name string
		col  int
		sort SortOrder
		want []sortCall
	}{
		{"no column selected", -1, SortAsc, nil},
		{"author ascending", 0, SortAsc, []sortCall{{author, true}}},
		{"author descending", 0, SortDesc, []sortCall{{author, false}}},
		{"title", 1, SortAsc, []sortCall{{common.FIELD_TITLE, true}}},
		{"percent descending", 2, SortDesc, []sortCall{{common.FIELD_PERCENT, false}}},
		{"genre", 4, SortAsc, []sortCall{{common.FIELD_GENRE, true}}},
		{"added descending", 5, SortDesc, []sortCall{{common.FIELD_ADDED, false}}},
		{"completed", 6, SortAsc, []sortCall{{common.FIELD_COMPLETED, true}}},
		{"sorting switched off returns to the default", 1, SortNone, []sortCall{{author, true}}},
		{"sequence ascending", 3, SortAsc, []sortCall{{common.FIELD_SEQUENCE, true}}},
		{"sequence descending", 3, SortDesc, []sortCall{{common.FIELD_SEQUENCE, false}}},
		{"file path ascending", 7, SortAsc, []sortCall{{common.FIELD_FILEPATH, true}}},
		{"file path descending", 7, SortDesc, []sortCall{{common.FIELD_FILEPATH, false}}},
		{"file path switched off returns to the default", 7, SortNone, []sortCall{{author, true}}},
		{"column outside the table returns to the default", 8, SortDesc, []sortCall{{author, true}}},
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

// LibrarySortMark is the reverse of ApplySort: whatever F4 did to a column,
// a table that is created afterwards marks the same column the same way.
func TestLibrarySortMark(t *testing.T) {
	for col := 0; col < 8; col++ {
		for _, sort := range []SortOrder{SortAsc, SortDesc, SortNone} {
			db := &fakeDb{}
			ApplySort(db, col, sort)

			gotCol, gotSort := LibrarySortMark(db)

			wantCol, wantSort := col, sort
			// no mark for the default order: sorting switched off, or
			// by the author ascending, which is the same order
			if sort == SortNone || (col == 0 && sort == SortAsc) {
				wantCol, wantSort = -1, SortNone
			}
			if gotCol != wantCol || gotSort != wantSort {
				t.Errorf("after ApplySort(%d, %v): mark = column %d, %v; want column %d, %v",
					col, sort, gotCol, gotSort, wantCol, wantSort)
			}
		}
	}
}

func TestLibrarySortMarkWithoutAColumn(t *testing.T) {
	tests := []struct {
		name  string
		field string
		asc   bool
	}{
		{"library that was never sorted", common.FIELD_AUTHOR, true},
		{"unknown field", "no such field", true},
		{"unknown field descending", "no such field", false},
		{"no field", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := &fakeDb{sortCalls: []sortCall{{tt.field, tt.asc}}}
			if col, sort := LibrarySortMark(db); col != -1 || sort != SortNone {
				t.Errorf("mark = column %d, %v; want none", col, sort)
			}
		})
	}

	if col, sort := LibrarySortMark(&fakeDb{}); col != -1 || sort != SortNone {
		t.Errorf("never sorted: mark = column %d, %v; want none", col, sort)
	}
}

func TestLibraryStatusText(t *testing.T) {
	db := &fakeDb{books: []common.BookRecord{
		{FirstName: "Isaac", LastName: "Asimov", Title: "Foundation", Genre: "sf", FilePath: "found.fb2"},
		{FirstName: "Leo", LastName: "Tolstoy", Title: "War and Peace", Sequence: "Epics", FilePath: "peace.fb2"},
	}}
	tests := []struct {
		name     string
		row, col int
		want     string
	}{
		{"first cell", 0, 0, "Asimov, Isaac"},
		{"title", 0, 1, "Foundation"},
		{"second row", 1, 1, "War and Peace"},
		{"sequence", 1, 3, "Epics"},
		{"empty cell", 0, 3, ""},
		{"file path", 1, 7, "peace.fb2"},
		{"no row selected", -1, 0, ""},
		{"no column selected", 0, -1, ""},
		{"nothing selected", -1, -1, ""},
		{"row after the list", 2, 1, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := LibraryStatusText(db, tt.row, tt.col, time.UTC); got != tt.want {
				t.Errorf("LibraryStatusText(%d, %d) = %q, want %q", tt.row, tt.col, got, tt.want)
			}
		})
	}

	// the same cell after the list changed under it
	db.books = db.books[1:]
	if got := LibraryStatusText(db, 0, 1, time.UTC); got != "War and Peace" {
		t.Errorf("after the list changed: %q, want %q", got, "War and Peace")
	}
	// a time is shown in the zone that is given
	db.books[0].Completed = "2026-11-30T11:14:45-07:00"
	if got := LibraryStatusText(db, 0, 6, time.FixedZone("UTC+1", 60*60)); got != "2026-11-30 19:14" {
		t.Errorf("Completed in UTC+1 = %q, want %q", got, "2026-11-30 19:14")
	}
	db.books = nil
	if got := LibraryStatusText(db, 0, 1, time.UTC); got != "" {
		t.Errorf("empty list: %q, want nothing", got)
	}
}

func TestLibraryRows(t *testing.T) {
	tests := []struct {
		name                       string
		selected, top, count, page int
		wantSelected, wantTop      int
	}{
		// issue #78: Page Down twice in 45 books (rows 20 to 37 on the screen,
		// row 37 selected), then a filter that leaves nine
		{"scrolled list gets shorter than a page", 36, 19, 9, 18, 8, 0},
		// and Ctrl+U: 45 books again, the selection in row 9
		{"short list gets long again", 8, 0, 45, 18, 8, 0},
		{"scrolled list gets as long as a page", 18, 1, 18, 18, 17, 0},
		{"last row of a list one longer than a page deleted", 18, 1, 18, 18, 17, 0},
		{"list that fits, shown from a later row", 2, 5, 9, 18, 2, 0},

		{"empty list", 36, 19, 0, 18, -1, 0},
		{"empty list, nothing selected", -1, 0, 0, 18, -1, 0},
		{"negative count", 3, 2, -1, 18, -1, 0},
		{"books come back to an empty list", -1, 0, 45, 18, 0, 0},
		{"books come back to a list that was scrolled", -1, 19, 45, 18, 0, 0},
		{"one book comes back", -1, 19, 1, 18, 0, 0},

		{"nothing to change at the start", 0, 0, 45, 18, 0, 0},
		{"nothing to change in the middle", 25, 19, 45, 18, 25, 19},
		{"selection in the first row of the screen", 19, 19, 45, 18, 19, 19},
		{"selection in the last row of the screen", 36, 19, 45, 18, 36, 19},
		{"nothing to change on the last page", 44, 27, 45, 18, 44, 27},
		{"list exactly one page long", 17, 0, 18, 18, 17, 0},

		// the list is scrolled only as far as its last page
		{"last row of the last page deleted", 44, 27, 44, 18, 43, 26},
		{"still longer than a page but shorter than where it was scrolled to", 44, 27, 30, 18, 29, 12},
		{"selection stays, list shorter than the last row on the screen", 20, 19, 30, 18, 20, 12},
		{"one row more than a page", 18, 27, 19, 18, 18, 1},

		// the selected row is brought onto the screen
		{"selection above the screen", 7, 19, 45, 18, 7, 7},
		{"selection below the screen", 40, 5, 45, 18, 40, 23},
		{"selection just below the screen", 37, 19, 45, 18, 37, 20},
		{"selection just above the screen", 18, 19, 45, 18, 18, 18},
		{"selection past the end and above the screen", 100, 30, 20, 18, 19, 2},

		// another height of the table
		{"table gets taller than the list", 44, 27, 45, 50, 44, 0},
		{"table gets taller", 44, 27, 45, 30, 44, 15},
		{"table gets shorter and loses the selected row", 36, 19, 45, 11, 36, 26},
		{"table gets shorter and keeps the selected row", 20, 19, 45, 11, 20, 19},

		// values that should not happen
		{"negative top", 3, -4, 45, 18, 3, 0},
		{"no room for a row", 5, 2, 45, 0, 5, 5},
		{"negative page", 5, 9, 45, -3, 5, 5},
		{"selection below -1", -7, 3, 45, 18, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			selected, top := LibraryRows(tt.selected, tt.top, tt.count, tt.page)
			if selected != tt.wantSelected || top != tt.wantTop {
				t.Errorf("LibraryRows(%d, %d, %d, %d) = selected %d, top %d; want selected %d, top %d",
					tt.selected, tt.top, tt.count, tt.page, selected, top, tt.wantSelected, tt.wantTop)
			}
		})
	}
}

// Whatever the table had before, the rows on the screen are rows of the list
// and the selected row is among them.
func TestLibraryRowsAreAlwaysOnTheScreen(t *testing.T) {
	for count := 0; count <= 40; count++ {
		for page := 1; page <= 20; page += 3 {
			for selected := -1; selected <= 45; selected++ {
				for top := 0; top <= 45; top++ {
					gotSelected, gotTop := LibraryRows(selected, top, count, page)
					fail := func(why string) {
						t.Helper()
						t.Fatalf("LibraryRows(%d, %d, %d, %d) = selected %d, top %d: %s",
							selected, top, count, page, gotSelected, gotTop, why)
					}

					if count == 0 {
						if gotSelected != -1 || gotTop != 0 {
							fail("want -1, 0 for an empty list")
						}
						continue
					}
					if gotSelected < 0 || gotSelected >= count {
						fail("the selected row is not in the list")
					}
					if gotSelected < gotTop || gotSelected >= gotTop+page {
						fail("the selected row is not on the screen")
					}
					if gotTop < 0 || gotTop > max(count-page, 0) {
						fail("the screen is not filled with rows of the list")
					}
					// a row that is selected and on the screen stays there
					if selected >= 0 && selected < count && gotSelected != selected {
						fail("the selection moved")
					}
					if top <= max(count-page, 0) && selected >= top && selected < top+page && selected < count && gotTop != top {
						fail("the list was scrolled without need")
					}
				}
			}
		}
	}
}

func TestHandleConfirmKey(t *testing.T) {
	tests := []struct {
		name string
		key  Key
		want ConfirmKeyAction
	}{
		{"Escape cancels", KeyEscape, ConfirmKeyCancel},
		{"Enter presses the focused button", KeyEnter, ConfirmKeyChosen},
		// Space is the button's own key and does not get here; if it did,
		// it must not answer the question a second time
		{"Space or a letter", KeyChar, ConfirmKeyIgnored},
		{"Backspace", KeyBackspace, ConfirmKeyIgnored},
		{"Ctrl+U", KeyCtrlU, ConfirmKeyIgnored},
		{"Delete, F2 and the like", KeyOther, ConfirmKeyIgnored},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := HandleConfirmKey(tt.key); got != tt.want {
				t.Errorf("HandleConfirmKey(%v) = %v, want %v", tt.key, got, tt.want)
			}
		})
	}
}

func TestBookRecordFromInfo(t *testing.T) {
	info := fbutils.BookInfo{
		FirstName: "Jane", LastName: "Doe", Title: "Sample Book",
		Sequence: "Samples", SequenceNumber: "2", Language: "en", Genre: "sf",
	}
	want := common.BookRecord{
		FirstName: "Jane", LastName: "Doe", Title: "Sample Book",
		Sequence: "Samples", SequenceNumber: "2", Language: "en", Genre: "sf",
	}
	if got := BookRecordFromInfo(info); got != want {
		t.Errorf("BookRecordFromInfo() = %+v, want %+v", got, want)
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

func TestLibraryBookAt(t *testing.T) {
	db := &fakeDb{books: []common.BookRecord{{Title: "First"}, {Title: "Second"}}}

	for row, want := range []string{"First", "Second"} {
		if b, ok := LibraryBookAt(db, row); !ok || b.Title != want {
			t.Errorf("row %d = %q, %v; want %q, true", row, b.Title, ok, want)
		}
	}
	// -1 is "no selection"; 2 is a row that a filter or delete just removed.
	for _, row := range []int{-1, -5, 2, 100} {
		if b, ok := LibraryBookAt(db, row); ok || b != (common.BookRecord{}) {
			t.Errorf("row %d = %+v, %v; want nothing", row, b, ok)
		}
	}
	if _, ok := LibraryBookAt(&fakeDb{}, 0); ok {
		t.Error("a row was found in an empty library")
	}
}

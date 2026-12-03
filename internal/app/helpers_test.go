package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/harleypig/termreader/internal/common"
	cf "github.com/harleypig/termreader/internal/config"
	fbutils "github.com/harleypig/termreader/internal/fb2text"
	"github.com/harleypig/termreader/internal/testsupport"
)

// fakeDb is an in-memory common.BookDb that records how it was called.
type fakeDb struct {
	books          []common.BookRecord
	filter         string
	setFilterCalls int
	sortCalls      []sortCall
	deleted        []int
	updates        int
	// what the last SaveBookPlace was called with
	lastPath                 string
	lastPosition, lastLength int
	lastPlace                common.Place
	// updateErr is returned by SaveBookPlace
	updateErr error
	// onUpdate, if it is set, is called by SaveBookPlace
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

func (f *fakeDb) SaveBookPlace(bookPath string, position, length int, place common.Place, lastShown, completed bool, bookInfo *common.BookRecord) error {
	f.updates++
	f.lastPath, f.lastPosition, f.lastLength, f.lastPlace = bookPath, position, length, place
	if f.onUpdate != nil {
		f.onUpdate()
	}
	return f.updateErr
}

// NoteBookFile tells that no file has changed.
func (f *fakeDb) NoteBookFile(filePath string, size int64, modTime time.Time) bool { return false }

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
	unspaced(conf)
	return NewSession(conf)
}

// newTestSession returns a session whose files live under a temporary home
// directory, and the directory of its configuration. The executable is in a
// temporary directory of its own (conf.BinPath).
func newTestSession(t *testing.T) (*Session, string) {
	t.Helper()
	_, home := systemDirs(t)
	// an earlier installation, so that all files are in one directory
	if err := os.MkdirAll(filepath.Join(home, common.VENDOR, common.OLDAPPNAME), 0o755); err != nil {
		t.Fatal(err)
	}

	s := mustNewSession(t)
	if s.conf.Portable {
		t.Fatal("test configuration is portable: a termreader.conf sits next to the executable")
	}
	return s, filepath.Join(home, common.VENDOR, common.OLDAPPNAME)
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

// texts returns the texts of formatted rows.
func texts(rows []fbutils.Row) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Text
	}
	return out
}

// rowsOf returns formatted rows with these texts, each from a line of its
// own, for a session whose book is not formatted by the formatter.
func rowsOf(lines ...string) []fbutils.Row {
	out := make([]fbutils.Row, len(lines))
	for i, l := range lines {
		out[i] = fbutils.Row{Text: l, Line: i}
	}
	return out
}

// placeOf returns the place a line of the book that is open in a session
// begins at, as it is saved for that line.
func placeOf(s *Session, line int) *common.Place {
	place := s.markPlace(s.rowPlace(line))
	return &place
}

// rawPath joins path elements with the separator of the operating system
// and, unlike filepath.Join, does not clean the result: "." and ".."
// elements stay in it.
func rawPath(elem ...string) string {
	return strings.Join(elem, string(filepath.Separator))
}

// copySampleBook copies the sample book to the given path, creating the
// directories on the way.
func copySampleBook(t *testing.T, to string) {
	t.Helper()
	content, err := os.ReadFile(sampleBook)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, content, 0o644); err != nil {
		t.Fatal(err)
	}
}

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

func epubPage(body string) string {
	return `<?xml version="1.0" encoding="UTF-8"?><html xmlns="http://www.w3.org/1999/xhtml"><head><title>x</title></head><body>` +
		body + `</body></html>`
}

// writeArchive creates a zip archive with the given files, name and content
// in turn, and returns its path.
func writeArchive(t *testing.T, name string, files ...string) string {
	t.Helper()
	return testsupport.TempFile(t, name, testsupport.Zip(t, files...))
}

// writeZip creates a zip archive with one member and returns its path.
func writeZip(t *testing.T, name, member string, content []byte) string {
	t.Helper()
	return testsupport.TempFile(t, name, testsupport.Zip(t, member, string(content)))
}

func writeGzip(t *testing.T, name string, content []byte) string {
	t.Helper()
	return testsupport.TempFile(t, name, testsupport.Gzip(t, content))
}

// sessionIn begins a session whose files are in dir, with the library on or
// off. The library is not opened.
func sessionIn(t *testing.T, dir string, useDb bool) *Session {
	t.Helper()
	conf, err := cf.InitConfigIn(dir)
	if err != nil {
		t.Fatalf("InitConfigIn: %v", err)
	}
	conf.UseDb = useDb
	unspaced(conf)
	return NewSession(conf)
}

// unspaced sets readerParagraphSpace and readerMargin to 0, the look of the
// reader before they were known (#187), where the settings file does not
// set them: the tests that pin rows and widths pin them for that look.
func unspaced(conf *cf.Config) {
	for _, s := range conf.Settings() {
		if s.Source != cf.SourceDefault {
			continue
		}
		switch s.Name {
		case "readerParagraphSpace":
			conf.ParagraphSpace = 0
		case "readerMargin":
			conf.Margin = 0
		}
	}
}

// startSession does what main and the display do to show a book: it begins
// a session in confDir, chooses the book (argFile, or the last opened one),
// reads it, opens the library if it is on, and starts in a reader that is 60
// characters wide.
func startSession(t *testing.T, confDir, argFile string, useDb bool) (*Session, BookView) {
	t.Helper()
	s := sessionIn(t, confDir, useDb)
	book, err := ReadBook(s.ChooseBook(argFile))
	if err != nil {
		t.Fatalf("ReadBook: %v", err)
	}
	if err := s.OpenLibrary(); err != nil {
		t.Fatalf("OpenLibrary: %v", err)
	}
	view, err := s.Start(book, 60, 0)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	return s, view
}

// twoBooks puts two copies of the sample book into a new directory and
// returns their names.
func twoBooks(t *testing.T) (first, second string) {
	t.Helper()
	dir := t.TempDir()
	first, second = filepath.Join(dir, "first.fb2"), filepath.Join(dir, "second.fb2")
	copySampleBook(t, first)
	copySampleBook(t, second)
	return first, second
}

// rowOf returns the row of the list of the library that shows a book.
func rowOf(t *testing.T, s *Session, filePath string) int {
	t.Helper()
	for row, b := range s.library.FilteredBooks() {
		if b.FilePath == filePath {
			return row
		}
	}
	t.Fatalf("%s is not in the list of the library", filePath)
	return -1
}

// clock is a time that a test moves on.
type clock struct{ at time.Time }

func (c *clock) now() time.Time { return c.at }

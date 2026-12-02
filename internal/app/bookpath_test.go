package app

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/common"
	cf "github.com/harleypig/termreader/internal/config"
	"github.com/harleypig/termreader/internal/db"
)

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

func TestBookOpenPath(t *testing.T) {
	binPath := t.TempDir()
	outside := t.TempDir()
	// Nothing here may depend on the current directory.
	t.Chdir(t.TempDir())

	inBin := filepath.Join(binPath, "books", "a.fb2")
	inOutside := filepath.Join(outside, "books", "a.fb2")

	tests := []struct {
		name     string
		bookName string
		want     string
	}{
		{"no book", "", ""},
		{"absolute path is kept", inOutside, inOutside},
		{"absolute path is cleaned", rawPath(outside, ".", "x", "..", "books", "a.fb2"), inOutside},
		{"relative name is relative to the executable", filepath.Join("books", "a.fb2"), inBin},
		{"relative name with forward slashes", "books/a.fb2", inBin},
		{"relative name is cleaned", rawPath(".", "x", "..", "books", ".", "a.fb2"), inBin},
		{"relative name above the executable", rawPath("..", "a.fb2"), filepath.Join(filepath.Dir(binPath), "a.fb2")},
	}
	for _, portable := range []bool{false, true} {
		conf := &cf.Config{BinPath: binPath, Portable: portable}
		for _, tt := range tests {
			if got := BookOpenPath(conf, tt.bookName); got != tt.want {
				t.Errorf("%s (portable %v): BookOpenPath(%q) = %q, want %q",
					tt.name, portable, tt.bookName, got, tt.want)
			}
		}
	}
}

// If the directory of the executable is not known, the result is still an
// absolute path.
func TestBookOpenPathWithoutBinPath(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)

	want := filepath.Join(cwd, "a.fb2")
	if got := BookOpenPath(&cf.Config{}, "a.fb2"); got != want {
		t.Errorf("BookOpenPath() = %q, want %q", got, want)
	}
	if got := BookStoredPath(&cf.Config{Portable: true}, "a.fb2"); got != want {
		t.Errorf("BookStoredPath() = %q, want %q", got, want)
	}
}

func TestBookStoredPath(t *testing.T) {
	binPath := t.TempDir()
	outside := t.TempDir()
	t.Chdir(t.TempDir())

	inBin := filepath.Join(binPath, "books", "a.fb2")
	inOutside := filepath.Join(outside, "books", "a.fb2")
	aboveBin := filepath.Join(filepath.Dir(binPath), "a.fb2")
	// a directory next to the executable's whose name starts the same way
	sibling := filepath.Join(binPath+"-old", "a.fb2")
	// a name inside the executable's directory that starts with two dots
	dotted := filepath.Join(binPath, "..books", "a.fb2")

	tests := []struct {
		name         string
		bookName     string
		wantNormal   string
		wantPortable string
	}{
		{"no book", "", "", ""},
		{"inside the tree", inBin, inBin, "books/a.fb2"},
		{"inside the tree, not cleaned", rawPath(binPath, ".", "x", "..", "books", "a.fb2"), inBin, "books/a.fb2"},
		{"inside the tree, through the parent", rawPath(binPath, "..", filepath.Base(binPath), "books", "a.fb2"), inBin, "books/a.fb2"},
		{"next to the executable", filepath.Join(binPath, "a.fb2"), filepath.Join(binPath, "a.fb2"), "a.fb2"},
		{"stored name of this version", "books/a.fb2", inBin, "books/a.fb2"},
		{"old relative name", rawPath(".", "books", "a.fb2"), inBin, "books/a.fb2"},
		{"outside the tree", inOutside, inOutside, inOutside},
		{"outside the tree, not cleaned", rawPath(outside, "books", ".", "a.fb2"), inOutside, inOutside},
		{"outside the tree, starting inside", rawPath(binPath, "..", "a.fb2"), aboveBin, aboveBin},
		{"relative name that leaves the tree", rawPath("..", "a.fb2"), aboveBin, aboveBin},
		{"directory with the same prefix", sibling, sibling, sibling},
		{"name that starts with two dots", dotted, dotted, "..books/a.fb2"},
		{"the executable's directory itself", binPath, binPath, binPath},
	}
	normal := &cf.Config{BinPath: binPath}
	portable := &cf.Config{BinPath: binPath, Portable: true}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := BookStoredPath(normal, tt.bookName); got != tt.wantNormal {
				t.Errorf("normal mode: BookStoredPath(%q) = %q, want %q", tt.bookName, got, tt.wantNormal)
			}
			if got := BookStoredPath(portable, tt.bookName); got != tt.wantPortable {
				t.Errorf("portable mode: BookStoredPath(%q) = %q, want %q", tt.bookName, got, tt.wantPortable)
			}

			// The stored name leads back to the same file, and storing it
			// again changes nothing.
			for _, conf := range []*cf.Config{normal, portable} {
				stored := BookStoredPath(conf, tt.bookName)
				if got, want := BookOpenPath(conf, stored), BookOpenPath(conf, tt.bookName); got != want {
					t.Errorf("portable %v: stored name %q opens %q, want %q", conf.Portable, stored, got, want)
				}
				if again := BookStoredPath(conf, stored); again != stored {
					t.Errorf("portable %v: stored name %q is stored again as %q", conf.Portable, stored, again)
				}
			}
		})
	}
}

// Every way to name one book gives one stored name and one open path.
func TestBookSpellings(t *testing.T) {
	binPath := t.TempDir()
	t.Chdir(binPath)
	book := filepath.Join(binPath, "books", "a.fb2")

	spellings := []string{
		book,
		rawPath(binPath, "books", ".", "a.fb2"),
		rawPath(binPath, "x", "..", "books", "a.fb2"),
		"books/a.fb2",
		filepath.Join("books", "a.fb2"),
		rawPath(".", "books", "a.fb2"),
		rawPath("books", "x", "..", "a.fb2"),
		// from the command line, with the current directory being the
		// executable's
		ResolveBookPath(filepath.Join("books", "a.fb2")),
		ResolveBookPath(rawPath(".", "books", "..", "books", "a.fb2")),
	}

	for _, portable := range []bool{false, true} {
		conf := &cf.Config{BinPath: binPath, Portable: portable}
		wantStored := book
		if portable {
			wantStored = "books/a.fb2"
		}
		for _, s := range spellings {
			if got := BookOpenPath(conf, s); got != book {
				t.Errorf("portable %v: BookOpenPath(%q) = %q, want %q", portable, s, got, book)
			}
			if got := BookStoredPath(conf, s); got != wantStored {
				t.Errorf("portable %v: BookStoredPath(%q) = %q, want %q", portable, s, got, wantStored)
			}
			if !SameBook(conf, s, spellings[0]) {
				t.Errorf("portable %v: SameBook(%q, %q) = false", portable, s, spellings[0])
			}
		}
	}
}

func TestSameBook(t *testing.T) {
	binPath := t.TempDir()
	conf := &cf.Config{BinPath: binPath}
	book := filepath.Join(binPath, "books", "a.fb2")

	if SameBook(conf, book, filepath.Join(binPath, "books", "b.fb2")) {
		t.Error("two different books are the same")
	}
	if SameBook(conf, book, "") || SameBook(conf, "", book) {
		t.Error("a book is the same as no book")
	}
	if !SameBook(conf, "", "") {
		t.Error("no book is not the same as no book")
	}
	// A relative name is relative to the executable, not to anything else.
	if SameBook(conf, "a.fb2", filepath.Join(t.TempDir(), "a.fb2")) {
		t.Error("a relative name matched a book outside the executable's directory")
	}

	// Letter case matters everywhere but on Windows.
	upper := filepath.Join(binPath, "BOOKS", "A.FB2")
	if got, want := SameBook(conf, book, upper), runtime.GOOS == "windows"; got != want {
		t.Errorf("SameBook(%q, %q) = %v, want %v on %s", book, upper, got, want, runtime.GOOS)
	}
}

func TestLibraryRecord(t *testing.T) {
	binPath := t.TempDir()
	outside := t.TempDir()
	t.Chdir(t.TempDir())

	canonical := filepath.Join(outside, "canonical.fb2")
	library := []common.BookRecord{
		{FilePath: canonical, LineLast: 1},
		// written by an earlier version
		{FilePath: "relative.fb2", LineLast: 2},
		{FilePath: rawPath(".", "sub", "relative.fb2"), LineLast: 3},
		{FilePath: rawPath(outside, ".", "x", "..", "unclean.fb2"), LineLast: 4},
	}

	tests := []struct {
		name     string
		bookName string
		wantLine int
	}{
		{"canonical key", canonical, 1},
		{"canonical key, another spelling", rawPath(outside, ".", "canonical.fb2"), 1},
		{"old relative key by the open path", filepath.Join(binPath, "relative.fb2"), 2},
		{"old relative key by itself", "relative.fb2", 2},
		{"old relative key in a sub-directory", filepath.Join(binPath, "sub", "relative.fb2"), 3},
		{"old key that is not cleaned", filepath.Join(outside, "unclean.fb2"), 4},
		{"book that is not in the library", filepath.Join(outside, "new.fb2"), 0},
		{"same file name in another directory", filepath.Join(outside, "relative.fb2"), 0},
		{"no book", "", 0},
	}
	for _, portable := range []bool{false, true} {
		for _, tt := range tests {
			db := &fakeDb{books: library}
			s := &Session{conf: cf.Config{BinPath: binPath, Portable: portable}, library: db}

			b, found := s.libraryRecord(tt.bookName)
			if found != (tt.wantLine != 0) || b.LineLast != tt.wantLine {
				t.Errorf("%s (portable %v): found %v, line %d; want line %d",
					tt.name, portable, found, b.LineLast, tt.wantLine)
			}

			// The key is always the stored name. A record found under
			// another key is moved to it first.
			stored := BookStoredPath(&s.conf, tt.bookName)
			if key, err := s.libraryRecordKey(tt.bookName); key != stored || err != nil {
				t.Errorf("%s (portable %v): libraryRecordKey = %q, %v; want %q", tt.name, portable, key, err, stored)
			}
			var wantMoved []mergeCall
			if found && b.FilePath != stored {
				wantMoved = []mergeCall{{[]string{b.FilePath}, stored}}
			}
			if !reflect.DeepEqual(db.merged, wantMoved) {
				t.Errorf("%s (portable %v): records moved %q, want %q", tt.name, portable, db.merged, wantMoved)
			}
		}
	}

	t.Run("letter case", func(t *testing.T) {
		s := &Session{conf: cf.Config{BinPath: binPath}, library: &fakeDb{books: library}}
		_, found := s.libraryRecord(filepath.Join(outside, "CANONICAL.FB2"))
		if want := runtime.GOOS == "windows"; found != want {
			t.Errorf("found = %v, want %v on %s", found, want, runtime.GOOS)
		}
	})

	t.Run("library is off", func(t *testing.T) {
		s := &Session{conf: cf.Config{BinPath: binPath}}
		if _, found := s.libraryRecord(canonical); found {
			t.Error("a record was found without a library")
		}
		if key, err := s.libraryRecordKey(canonical); key != canonical || err != nil {
			t.Errorf("libraryRecordKey = %q, %v; want %q", key, err, canonical)
		}
	})

	// The search looks at all the books and leaves the filter of the
	// library dialog alone: changing it rebuilds the list twice (#42).
	t.Run("filter is not touched", func(t *testing.T) {
		db := &fakeDb{books: library, filter: "tolstoy"}
		s := &Session{conf: cf.Config{BinPath: binPath}, library: db}
		if _, found := s.libraryRecord(filepath.Join(binPath, "relative.fb2")); !found {
			t.Error("the record was not found")
		}
		if db.filter != "tolstoy" || db.setFilterCalls != 0 {
			t.Errorf("filter = %q, set %d time(s); want it left as it was", db.filter, db.setFilterCalls)
		}
	})

	// A record under the stored name wins over one under an old name, and
	// the old one is left as it is (merging them is not done here).
	t.Run("records under the stored name and an old name", func(t *testing.T) {
		stored := filepath.Join(binPath, "both.fb2")
		db := &fakeDb{books: []common.BookRecord{
			{FilePath: "both.fb2", LineLast: 1},
			{FilePath: stored, LineLast: 2},
		}}
		s := &Session{conf: cf.Config{BinPath: binPath}, library: db}
		if b, found := s.libraryRecord("both.fb2"); !found || b.LineLast != 2 {
			t.Errorf("found %v, line %d; want the record under the stored name, line 2", found, b.LineLast)
		}
		if key, err := s.libraryRecordKey("both.fb2"); key != stored || err != nil || len(db.merged) != 0 {
			t.Errorf("libraryRecordKey = %q, %v, records moved %q; want %q and nothing moved", key, err, db.merged, stored)
		}
	})

	// A record that cannot be moved keeps its old key, which is returned
	// with the error, so the progress is saved in it.
	t.Run("record cannot be moved", func(t *testing.T) {
		moveErr := errors.New("library is read-only")
		db := &fakeDb{books: library, mergeErr: moveErr}
		s := &Session{conf: cf.Config{BinPath: binPath}, library: db}
		if key, err := s.libraryRecordKey("relative.fb2"); key != "relative.fb2" || !errors.Is(err, moveErr) {
			t.Errorf("libraryRecordKey = %q, %v; want the old key and %v", key, err, moveErr)
		}
	})
}

// A library record of an earlier version has a relative path: it is opened
// from the directory of the executable, not from the current directory.
func TestPrepareLibraryBookRelativePath(t *testing.T) {
	binPath := t.TempDir()
	copySampleBook(t, filepath.Join(binPath, "books", "old.fb2"))
	t.Chdir(t.TempDir())

	for _, portable := range []bool{false, true} {
		s := &Session{conf: cf.Config{BinPath: binPath, Portable: portable}}
		b := common.BookRecord{FilePath: rawPath("books", "old.fb2"), LineLast: 3}
		pos, _, err := s.prepareLibraryBook(b, 40)
		if err != nil || pos != 3 {
			t.Fatalf("portable %v: start = %d, error = %v; want 3 and no error", portable, pos, err)
		}

		want := filepath.Join(binPath, "books", "old.fb2")
		if portable {
			want = "books/old.fb2"
		}
		if s.file != want {
			t.Errorf("portable %v: file = %q, want %q", portable, s.file, want)
		}
		if !SameBook(&s.conf, s.file, b.FilePath) {
			t.Errorf("portable %v: the opened book %q is not the book of the record %q",
				portable, s.file, b.FilePath)
		}
	}
}

// startBook does what main and tui.Run do to show a book, without the
// terminal: argFile is the command line argument as it was typed, or empty.
// It returns the session with the book open and the position restored.
func startBook(t *testing.T, argFile string, useDb bool) *Session {
	t.Helper()
	s := mustNewSession(t)
	s.conf.UseDb = useDb
	fileName := s.ChooseBook(ResolveBookPath(argFile))
	if err := CheckBookFile(fileName); err != nil {
		t.Fatalf("start with argument %q: %v", argFile, err)
	}
	if err := s.OpenLibrary(); err != nil {
		t.Fatalf("OpenLibrary: %v", err)
	}
	if err := s.openBook(fileName, 40); err != nil {
		t.Fatalf("start with argument %q: %v", argFile, err)
	}
	s.restorePosition(fileName)

	return s
}

// readTo moves to a line of the open book and closes the application.
func readTo(t *testing.T, s *Session, position int) {
	t.Helper()
	s.position = position
	if err := s.closeBook(); err != nil {
		t.Fatalf("closeBook: %v", err)
	}
}

// libraryBooks reads the library from the disk.
func libraryBooks(t *testing.T) []common.BookRecord {
	t.Helper()
	s := mustNewSession(t)
	s.OpenLibrary()
	return s.library.FilteredBooks()
}

// lastFileName reads the name of the last opened book as it is on the disk.
func lastFileName(t *testing.T, confDir string) string {
	t.Helper()
	file, err := os.Open(filepath.Join(confDir, common.LASTFILE))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Scan()
	return scanner.Text()
}

// The same book opened under different spellings of its name is one book:
// one library record, and the reading continues where it stopped.
func TestStartupSameBookUnderTwoSpellings(t *testing.T) {
	for _, useDb := range []bool{true, false} {
		name := "library on"
		if !useDb {
			name = "library off"
		}
		t.Run(name, func(t *testing.T) {
			_, confDir := newTestSession(t)
			dir := t.TempDir()
			book := filepath.Join(dir, "books", "book.fb2")
			copySampleBook(t, book)

			// First run: a relative name from the directory above.
			t.Chdir(dir)
			first := startBook(t, rawPath("books", "book.fb2"), useDb)
			if first.file != book || first.position != 0 {
				t.Fatalf("first run: book %q at %d, want %q at 0", first.file, first.position, book)
			}
			total := len(first.lines)
			if total < 8 {
				t.Fatalf("sample book has only %d lines at width 40", total)
			}
			readTo(t, first, 3)

			// Second run: another relative name from another directory.
			t.Chdir(filepath.Join(dir, "books"))
			second := startBook(t, rawPath("..", "books", ".", "book.fb2"), useDb)
			if second.file != book || second.position != 3 {
				t.Errorf("second run: book %q at %d, want %q at 3", second.file, second.position, book)
			}
			readTo(t, second, 5)

			// Third run: an absolute name that is not cleaned.
			third := startBook(t, rawPath(dir, "books", "x", "..", "book.fb2"), useDb)
			if third.file != book || third.position != 5 {
				t.Errorf("third run: book %q at %d, want %q at 5", third.file, third.position, book)
			}
			readTo(t, third, 6)

			// Fourth run: no argument.
			fourth := startBook(t, "", useDb)
			if fourth.file != book || fourth.position != 6 {
				t.Errorf("fourth run: book %q at %d, want %q at 6", fourth.file, fourth.position, book)
			}
			readTo(t, fourth, 7)

			if got := lastFileName(t, confDir); got != book {
				t.Errorf("last file on the disk = %q, want %q", got, book)
			}
			if !useDb {
				return
			}
			books := libraryBooks(t)
			if len(books) != 1 {
				t.Fatalf("library has %d books after opening one book four times, want 1: %+v", len(books), books)
			}
			if books[0].FilePath != book || books[0].LineLast != 7 || books[0].LineTotal != total {
				t.Errorf("library record = %q %d/%d, want %q 7/%d",
					books[0].FilePath, books[0].LineLast, books[0].LineTotal, book, total)
			}
		})
	}
}

// Another book is opened in between, so the position of the first one comes
// from its library record, which is looked up under another spelling.
func TestStartupFindsLibraryRecordUnderAnotherSpelling(t *testing.T) {
	newTestSession(t)
	dir := t.TempDir()
	book := filepath.Join(dir, "book.fb2")
	other := filepath.Join(dir, "other.fb2")
	copySampleBook(t, book)
	copySampleBook(t, other)
	t.Chdir(dir)

	readTo(t, startBook(t, book, true), 4)
	readTo(t, startBook(t, other, true), 2)

	again := startBook(t, rawPath(".", "book.fb2"), true)
	if again.position != 4 {
		t.Errorf("position = %d, want 4 from the library", again.position)
	}
	readTo(t, again, 6)

	if n := len(libraryBooks(t)); n != 2 {
		t.Errorf("library has %d books, want 2", n)
	}
}

// The data of an earlier version keeps working without a migration: a last
// file and library records with a relative name (saved while running from
// the directory of the executable) or with an absolute name that is not
// cleaned. The records are found, not duplicated, and moved to the stored
// name when their book is saved, with everything else they hold (#42).
func TestStartupWithOldStyleNames(t *testing.T) {
	// What the earlier version left behind.
	old, confDir := newTestSession(t)
	binDir := old.conf.BinPath
	booksDir := filepath.Join(binDir, "old-style-books")
	relBook := filepath.Join(booksDir, "relative.fb2")
	copySampleBook(t, relBook)

	outside := t.TempDir()
	absBook := filepath.Join(outside, "absolute.fb2")
	copySampleBook(t, absBook)

	oldRelName := rawPath("old-style-books", "relative.fb2")
	oldAbsName := rawPath(outside, ".", "x", "..", "absolute.fb2")

	old.OpenLibrary()
	if err := old.openBook(relBook, 40); err != nil {
		t.Fatal(err)
	}
	total := len(old.lines)
	if total < 8 {
		t.Fatalf("sample book has only %d lines at width 40", total)
	}
	brec := BookRecordFromInfo(old.book.Info)
	old.file, old.position, old.length = oldRelName, 3, total
	for _, err := range []error{
		old.library.SaveBookPlace(oldRelName, 2, total, old.rowPlace(2), false, false, &brec),
		old.library.SaveBookPlace(oldAbsName, 4, total, old.rowPlace(4), false, false, &brec),
		old.conf.SaveLastFileInfo(old.LastFileInfo()),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}

	// The library as it is on disk, read without OpenLibrary, which would
	// move the records.
	library, err := db.InitDb(old.conf.Dir())
	if err != nil {
		t.Fatal(err)
	}
	oldRecords := map[string]common.BookRecord{}
	for _, b := range library.Books() {
		oldRecords[b.FilePath] = b
	}

	// The current directory is neither the executable's nor a book's.
	t.Chdir(t.TempDir())

	// A filter that hides the book does not hide its record from the
	// search, and is left as it was.
	s := mustNewSession(t)
	s.library = library
	s.library.SetFilter("no such book")
	if b, found := s.libraryRecord(relBook); !found || b.FilePath != oldRelName {
		t.Errorf("with a filter: found %v, record %q; want %q", found, b.FilePath, oldRelName)
	}
	if got := s.library.Filter(); got != "no such book" {
		t.Errorf("filter = %q after the search, want it as it was", got)
	}

	// No argument: the relative last book is opened from the directory of
	// the executable and continues from the position of the last file.
	first := startBook(t, "", true)
	if first.file != relBook || first.position != 3 {
		t.Errorf("last book: %q at %d, want %q at 3", first.file, first.position, relBook)
	}
	readTo(t, first, 5)
	if got := lastFileName(t, confDir); got != relBook {
		t.Errorf("last file on the disk = %q, want the canonical %q", got, relBook)
	}

	// The book with the absolute old name: found in the library.
	second := startBook(t, absBook, true)
	if second.position != 4 {
		t.Errorf("book with an old absolute name: position = %d, want 4 from the library", second.position)
	}
	readTo(t, second, 6)

	// Back to the first one by its absolute name: found in the library
	// under the relative name.
	third := startBook(t, relBook, true)
	if third.position != 5 {
		t.Errorf("book with an old relative name: position = %d, want 5 from the library", third.position)
	}
	readTo(t, third, 7)

	// The records are under the stored names now, each the record it was
	// with its progress updated.
	books := libraryBooks(t)
	if len(books) != 2 {
		t.Fatalf("library has %d books, want the 2 it had: %+v", len(books), books)
	}
	want := map[string]struct {
		oldName string
		line    int
	}{relBook: {oldRelName, 7}, absBook: {oldAbsName, 6}}
	for _, b := range books {
		w, ok := want[b.FilePath]
		if !ok {
			t.Errorf("library record %q; want records under %q and %q", b.FilePath, relBook, absBook)
			continue
		}
		wantRecord := oldRecords[w.oldName]
		wantRecord.FilePath, wantRecord.LineLast = b.FilePath, w.line
		// both books are the sample book, read at the same width
		wantRecord.Place = placeOf(third, w.line)
		if !reflect.DeepEqual(b, wantRecord) {
			t.Errorf("library record\n got  %+v\n want %+v", b, wantRecord)
		}
	}
}

// Portable mode: the configuration, the last file and the library are next
// to the executable, and a book inside its directory tree is stored with a
// relative name whatever name it was opened with.
func TestStartupPortable(t *testing.T) {
	// nothing may be written to the home directory
	binDir, home := systemDirs(t)
	booksDir := filepath.Join(binDir, "portable-books")
	if err := os.WriteFile(filepath.Join(binDir, common.CONFIGFILE), []byte("useDb = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	inside := filepath.Join(booksDir, "inside.fb2")
	copySampleBook(t, inside)
	outsideDir := t.TempDir()
	outside := filepath.Join(outsideDir, "outside.fb2")
	copySampleBook(t, outside)
	const insideStored = "portable-books/inside.fb2"

	// First run: from the directory of the executable, by a relative name.
	t.Chdir(binDir)
	first := startBook(t, rawPath("portable-books", "inside.fb2"), true)
	if !first.conf.Portable {
		t.Fatal("the configuration is not portable")
	}
	if first.file != insideStored || first.position != 0 {
		t.Fatalf("first run: book %q at %d, want %q at 0", first.file, first.position, insideStored)
	}
	total := len(first.lines)
	if total < 8 {
		t.Fatalf("sample book has only %d lines at width 40", total)
	}
	readTo(t, first, 3)
	if got := lastFileName(t, binDir); got != insideStored {
		t.Errorf("last file on the disk = %q, want %q", got, insideStored)
	}

	// Second run: from somewhere else, without an argument.
	t.Chdir(outsideDir)
	second := startBook(t, "", true)
	if second.file != insideStored || second.position != 3 {
		t.Errorf("second run: book %q at %d, want %q at 3", second.file, second.position, insideStored)
	}
	readTo(t, second, 4)

	// Third run: a book outside the tree is stored by its absolute path.
	third := startBook(t, "outside.fb2", true)
	if third.file != outside || third.position != 0 {
		t.Errorf("third run: book %q at %d, want %q at 0", third.file, third.position, outside)
	}
	readTo(t, third, 2)

	// Fourth run: the first book by an absolute name that is not cleaned;
	// the position comes from the library.
	fourth := startBook(t, rawPath(binDir, ".", "portable-books", "inside.fb2"), true)
	if fourth.file != insideStored || fourth.position != 4 {
		t.Errorf("fourth run: book %q at %d, want %q at 4", fourth.file, fourth.position, insideStored)
	}
	readTo(t, fourth, 5)

	books := libraryBooks(t)
	if len(books) != 2 {
		t.Fatalf("library has %d books, want 2: %+v", len(books), books)
	}
	want := map[string]int{insideStored: 5, outside: 2}
	for _, b := range books {
		line, ok := want[b.FilePath]
		if !ok || b.LineLast != line {
			t.Errorf("library record %q at line %d; want records %v", b.FilePath, b.LineLast, want)
		}
	}
	if _, err := os.Stat(filepath.Join(home, common.VENDOR)); !os.IsNotExist(err) {
		t.Errorf("something was written to the home directory in portable mode (stat error: %v)", err)
	}
}

func TestSameBookOnEachSystem(t *testing.T) {
	// SameBook compares without regard to letter case on Windows and exactly
	// everywhere else, macOS included. Both comparisons run on every system.
	// Goes red if the comparisons are swapped, or if one of them is used on
	// every system.
	binPath := t.TempDir()
	conf := &cf.Config{BinPath: binPath}
	book := filepath.Join(binPath, "books", "a.fb2")
	upper := filepath.Join(binPath, "BOOKS", "A.FB2")
	other := filepath.Join(binPath, "books", "b.fb2")

	tests := []struct {
		goos         string
		upper, other bool
	}{
		{goos: "windows", upper: true, other: false},
		{goos: "linux", upper: false, other: false},
		{goos: "darwin", upper: false, other: false},
	}
	for _, tt := range tests {
		t.Run(tt.goos, func(t *testing.T) {
			if got := sameBook(tt.goos, conf, book, upper); got != tt.upper {
				t.Errorf("sameBook(%q, %q) = %v, want %v", book, upper, got, tt.upper)
			}
			if got := sameBook(tt.goos, conf, book, other); got != tt.other {
				t.Errorf("sameBook(%q, %q) = %v, want %v", book, other, got, tt.other)
			}
			// The names are compared as open paths, whatever the system.
			if !sameBook(tt.goos, conf, "books/a.fb2", book) {
				t.Errorf("a stored name and the open path of the same book differ")
			}
		})
	}
}

func TestResolveBookPathWithoutCurrentDirectory(t *testing.T) {
	// When the current directory cannot be read (it was removed while the
	// program started), a name from the command line is used as it was
	// typed, cleaned, so that the book can still be tried. Goes red if the
	// name is lost or not cleaned. Swaps absPath, so not parallel.
	saved := absPath
	t.Cleanup(func() { absPath = saved })
	absPath = func(string) (string, error) {
		return "", errors.New("no current directory")
	}

	name := rawPath("books", "..", "a.fb2")
	if got, want := ResolveBookPath(name), "a.fb2"; got != want {
		t.Errorf("ResolveBookPath(%q) = %q, want %q", name, got, want)
	}
	if got := ResolveBookPath(""); got != "" {
		t.Errorf("ResolveBookPath(\"\") = %q, want no name", got)
	}
}

func TestLibraryKey(t *testing.T) {
	binPath := t.TempDir()
	conf := &cf.Config{BinPath: binPath}
	book := filepath.Join(binPath, "books", "a.fb2")
	upper := filepath.Join(binPath, "BOOKS", "A.FB2")
	spellings := []string{book, "books/a.fb2", rawPath(binPath, ".", "books", "x", "..", "a.fb2")}

	for _, goos := range []string{"windows", "linux", "darwin"} {
		t.Run(goos, func(t *testing.T) {
			for _, name := range append(spellings, upper, filepath.Join(binPath, "books", "b.fb2")) {
				for _, other := range spellings {
					same := libraryKey(goos, conf, name) == libraryKey(goos, conf, other)
					if want := sameBook(goos, conf, name, other); same != want {
						t.Errorf("keys of %q and %q are the same: %v; sameBook says %v", name, other, same, want)
					}
				}
			}
		})
	}
}

// When the library is opened every record is given the stored name of its
// book, and the records of one book are merged (#42).
func TestTidyLibrary(t *testing.T) {
	binPath := t.TempDir()
	outside := t.TempDir()
	aStored := filepath.Join(binPath, "a.fb2")
	cStored := filepath.Join(outside, "c.fb2")
	dStored := filepath.Join(outside, "d.fb2")
	library := []common.BookRecord{
		{FilePath: "a.fb2"},
		{FilePath: dStored},
		{FilePath: rawPath(binPath, ".", "a.fb2")},
		{FilePath: rawPath(outside, "x", "..", "c.fb2")},
		{FilePath: cStored},
		{FilePath: rawPath(binPath, "b.fb2", "..", "b.fb2")},
	}

	tests := []struct {
		name     string
		portable bool
		want     []mergeCall
	}{
		{"normal", false, []mergeCall{
			{[]string{"a.fb2", rawPath(binPath, ".", "a.fb2")}, aStored},
			{[]string{rawPath(outside, "x", "..", "c.fb2"), cStored}, cStored},
			{[]string{rawPath(binPath, "b.fb2", "..", "b.fb2")}, filepath.Join(binPath, "b.fb2")},
		}},
		{"portable", true, []mergeCall{
			{[]string{"a.fb2", rawPath(binPath, ".", "a.fb2")}, "a.fb2"},
			{[]string{rawPath(outside, "x", "..", "c.fb2"), cStored}, cStored},
			{[]string{rawPath(binPath, "b.fb2", "..", "b.fb2")}, "b.fb2"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := &fakeDb{books: library}
			s := &Session{conf: cf.Config{BinPath: binPath, Portable: tt.portable}, library: db}
			if err := s.tidyLibrary(); err != nil {
				t.Errorf("tidyLibrary: %v", err)
			}
			if !reflect.DeepEqual(db.merged, tt.want) {
				t.Errorf("merged\n got  %q\n want %q", db.merged, tt.want)
			}
			if err := s.tidyLibrary(); err != nil || len(db.merged) != len(tt.want) {
				t.Errorf("a second tidyLibrary: %v, merged %q; want nothing more to do", err, db.merged[len(tt.want):])
			}
		})
	}

	t.Run("nothing to do", func(t *testing.T) {
		db := &fakeDb{books: []common.BookRecord{{FilePath: cStored}, {FilePath: dStored}}}
		s := &Session{conf: cf.Config{BinPath: binPath}, library: db}
		if err := s.tidyLibrary(); err != nil || len(db.merged) != 0 {
			t.Errorf("tidyLibrary: %v, merged %q; want nothing", err, db.merged)
		}
	})

	// Every book is tried, and every failure told.
	t.Run("merges fail", func(t *testing.T) {
		mergeErr := errors.New("library is read-only")
		db := &fakeDb{books: library, mergeErr: mergeErr}
		s := &Session{conf: cf.Config{BinPath: binPath}, library: db}
		err := s.tidyLibrary()
		if !errors.Is(err, mergeErr) || len(db.merged) != 3 {
			t.Errorf("tidyLibrary: %v after %d merges; want %v after 3", err, len(db.merged), mergeErr)
		}
		// each failure is one that does not fail the run, the record kept
		// under its old name: with the failure to save the book the same
		// failure of the record of the book is told once (JoinErrors). The
		// three failures here have one message, which is told once.
		parts := []error{err}
		if joined, ok := err.(interface{ Unwrap() []error }); ok {
			parts = joined.Unwrap()
		}
		for _, part := range parts {
			var tidy *TidyLibraryError
			if !errors.As(part, &tidy) {
				t.Errorf("a failure of tidyLibrary is %T, want a *TidyLibraryError", part)
			}
		}
		if again := JoinErrors(err, errors.Unwrap(parts[0])); again.Error() != err.Error() {
			t.Errorf("joined with one of its parts the error is %q, want %q", again, err)
		}
	})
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

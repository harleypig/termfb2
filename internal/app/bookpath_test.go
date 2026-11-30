package app

import (
	"bufio"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/harleypig/termfb2/internal/common"
	cf "github.com/harleypig/termfb2/internal/config"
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
			conf := &cf.Config{BinPath: binPath, Portable: portable, UseDb: true, DbDriver: db}

			b, found := LibraryRecord(conf, tt.bookName)
			if found != (tt.wantLine != 0) || b.LineLast != tt.wantLine {
				t.Errorf("%s (portable %v): found %v, line %d; want line %d",
					tt.name, portable, found, b.LineLast, tt.wantLine)
			}

			wantKey := BookStoredPath(conf, tt.bookName)
			if found {
				wantKey = library[tt.wantLine-1].FilePath
			}
			if key := LibraryKey(conf, tt.bookName); key != wantKey {
				t.Errorf("%s (portable %v): LibraryKey = %q, want %q", tt.name, portable, key, wantKey)
			}
		}
	}

	t.Run("letter case", func(t *testing.T) {
		conf := &cf.Config{BinPath: binPath, UseDb: true, DbDriver: &fakeDb{books: library}}
		_, found := LibraryRecord(conf, filepath.Join(outside, "CANONICAL.FB2"))
		if want := runtime.GOOS == "windows"; found != want {
			t.Errorf("found = %v, want %v on %s", found, want, runtime.GOOS)
		}
	})

	t.Run("library is off", func(t *testing.T) {
		conf := &cf.Config{BinPath: binPath}
		if _, found := LibraryRecord(conf, canonical); found {
			t.Error("a record was found without a library")
		}
		if key := LibraryKey(conf, canonical); key != canonical {
			t.Errorf("LibraryKey = %q, want %q", key, canonical)
		}
	})

	t.Run("filter is put back", func(t *testing.T) {
		db := &fakeDb{books: library, filter: "tolstoy"}
		conf := &cf.Config{BinPath: binPath, UseDb: true, DbDriver: db}
		if _, found := LibraryRecord(conf, filepath.Join(binPath, "relative.fb2")); !found {
			t.Error("the record was not found")
		}
		if db.filter != "tolstoy" {
			t.Errorf("filter = %q after the search, want it put back", db.filter)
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
		conf := &cf.Config{BinPath: binPath, Portable: portable}
		b := common.BookRecord{FilePath: rawPath("books", "old.fb2"), LineLast: 3}
		pos, err := PrepareLibraryBook(conf, b, 40)
		if err != nil || pos != 3 {
			t.Fatalf("portable %v: start = %d, error = %v; want 3 and no error", portable, pos, err)
		}

		want := filepath.Join(binPath, "books", "old.fb2")
		if portable {
			want = "books/old.fb2"
		}
		if conf.LastFile != want {
			t.Errorf("portable %v: LastFile = %q, want %q", portable, conf.LastFile, want)
		}
		if !SameBook(conf, conf.LastFile, b.FilePath) {
			t.Errorf("portable %v: the opened book %q is not the book of the record %q",
				portable, conf.LastFile, b.FilePath)
		}
	}
}

// startBook does what main and tui.Run do to show a book, without the
// terminal: argFile is the command line argument as it was typed, or empty.
// It returns the configuration with the book open and the position restored.
func startBook(t *testing.T, argFile string, useDb bool) *cf.Config {
	t.Helper()
	conf := mustInitConfig(t)
	conf.UseDb = useDb
	fileName, lastFileConf := ChooseBook(conf, ResolveBookPath(argFile))
	if err := CheckBookFile(fileName); err != nil {
		t.Fatalf("start with argument %q: %v", argFile, err)
	}
	if err := conf.InitDatabase(); err != nil {
		t.Fatalf("InitDatabase: %v", err)
	}
	if err := OpenBook(conf, fileName, 40); err != nil {
		t.Fatalf("start with argument %q: %v", argFile, err)
	}
	RestorePosition(conf, fileName, lastFileConf)

	return conf
}

// readTo moves to a line of the open book and closes the application.
func readTo(t *testing.T, conf *cf.Config, position int) {
	t.Helper()
	conf.LastPosition = position
	if err := CloseBook(conf); err != nil {
		t.Fatalf("CloseBook: %v", err)
	}
}

// libraryBooks reads the library from the disk.
func libraryBooks(t *testing.T) []common.BookRecord {
	t.Helper()
	conf := mustInitConfig(t)
	conf.InitDatabase()
	return conf.DbDriver.FilteredBooks()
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
			_, confDir := newTestConfig(t)
			dir := t.TempDir()
			book := filepath.Join(dir, "books", "book.fb2")
			copySampleBook(t, book)

			// First run: a relative name from the directory above.
			t.Chdir(dir)
			first := startBook(t, rawPath("books", "book.fb2"), useDb)
			if first.LastFile != book || first.LastPosition != 0 {
				t.Fatalf("first run: book %q at %d, want %q at 0", first.LastFile, first.LastPosition, book)
			}
			total := len(first.Lines)
			if total < 8 {
				t.Fatalf("sample book has only %d lines at width 40", total)
			}
			readTo(t, first, 3)

			// Second run: another relative name from another directory.
			t.Chdir(filepath.Join(dir, "books"))
			second := startBook(t, rawPath("..", "books", ".", "book.fb2"), useDb)
			if second.LastFile != book || second.LastPosition != 3 {
				t.Errorf("second run: book %q at %d, want %q at 3", second.LastFile, second.LastPosition, book)
			}
			readTo(t, second, 5)

			// Third run: an absolute name that is not cleaned.
			third := startBook(t, rawPath(dir, "books", "x", "..", "book.fb2"), useDb)
			if third.LastFile != book || third.LastPosition != 5 {
				t.Errorf("third run: book %q at %d, want %q at 5", third.LastFile, third.LastPosition, book)
			}
			readTo(t, third, 6)

			// Fourth run: no argument.
			fourth := startBook(t, "", useDb)
			if fourth.LastFile != book || fourth.LastPosition != 6 {
				t.Errorf("fourth run: book %q at %d, want %q at 6", fourth.LastFile, fourth.LastPosition, book)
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
	newTestConfig(t)
	dir := t.TempDir()
	book := filepath.Join(dir, "book.fb2")
	other := filepath.Join(dir, "other.fb2")
	copySampleBook(t, book)
	copySampleBook(t, other)
	t.Chdir(dir)

	readTo(t, startBook(t, book, true), 4)
	readTo(t, startBook(t, other, true), 2)

	again := startBook(t, rawPath(".", "book.fb2"), true)
	if again.LastPosition != 4 {
		t.Errorf("position = %d, want 4 from the library", again.LastPosition)
	}
	readTo(t, again, 6)

	if n := len(libraryBooks(t)); n != 2 {
		t.Errorf("library has %d books, want 2", n)
	}
}

// binDirForTest returns the directory of the test binary, which is what the
// configuration takes for the directory of the executable. The test is
// skipped if nothing can be written there.
func binDirForTest(t *testing.T) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binDir := filepath.Dir(exe)

	probe, err := os.MkdirTemp(binDir, "probe")
	if err != nil {
		t.Skipf("cannot write next to the test binary: %v", err)
	}
	os.Remove(probe)

	return binDir
}

// The data of an earlier version keeps working without a migration: a last
// file and library records with a relative name (saved while running from
// the directory of the executable) or with an absolute name that is not
// cleaned. The records are found and updated, not duplicated.
func TestStartupWithOldStyleNames(t *testing.T) {
	binDir := binDirForTest(t)
	booksDir := filepath.Join(binDir, "old-style-books")
	t.Cleanup(func() { os.RemoveAll(booksDir) })
	relBook := filepath.Join(booksDir, "relative.fb2")
	copySampleBook(t, relBook)

	outside := t.TempDir()
	absBook := filepath.Join(outside, "absolute.fb2")
	copySampleBook(t, absBook)

	oldRelName := rawPath("old-style-books", "relative.fb2")
	oldAbsName := rawPath(outside, ".", "x", "..", "absolute.fb2")

	// What the earlier version left behind.
	old, confDir := newTestConfig(t)
	old.InitDatabase()
	if err := OpenBook(old, relBook, 40); err != nil {
		t.Fatal(err)
	}
	total := len(old.Lines)
	if total < 8 {
		t.Fatalf("sample book has only %d lines at width 40", total)
	}
	brec := BookRecordFromInfo(old.Info)
	old.LastFile, old.LastPosition, old.LastLength = oldRelName, 3, total
	for _, err := range []error{
		old.DbDriver.UpdateBookInDb(oldRelName, 2, total, &brec),
		old.DbDriver.UpdateBookInDb(oldAbsName, 4, total, &brec),
		old.SaveLastFileInfo(),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}

	// The current directory is neither the executable's nor a book's.
	t.Chdir(t.TempDir())

	// No argument: the relative last book is opened from the directory of
	// the executable and continues from the position of the last file.
	first := startBook(t, "", true)
	if first.LastFile != relBook || first.LastPosition != 3 {
		t.Errorf("last book: %q at %d, want %q at 3", first.LastFile, first.LastPosition, relBook)
	}
	readTo(t, first, 5)
	if got := lastFileName(t, confDir); got != relBook {
		t.Errorf("last file on the disk = %q, want the canonical %q", got, relBook)
	}

	// The book with the absolute old name: found in the library.
	second := startBook(t, absBook, true)
	if second.LastPosition != 4 {
		t.Errorf("book with an old absolute name: position = %d, want 4 from the library", second.LastPosition)
	}
	readTo(t, second, 6)

	// Back to the first one by its absolute name: found in the library
	// under the relative name.
	third := startBook(t, relBook, true)
	if third.LastPosition != 5 {
		t.Errorf("book with an old relative name: position = %d, want 5 from the library", third.LastPosition)
	}
	readTo(t, third, 7)

	// The records were updated under the keys they had.
	books := libraryBooks(t)
	if len(books) != 2 {
		t.Fatalf("library has %d books, want the 2 it had: %+v", len(books), books)
	}
	want := map[string]int{oldRelName: 7, oldAbsName: 6}
	for _, b := range books {
		line, ok := want[b.FilePath]
		if !ok || b.LineLast != line {
			t.Errorf("library record %q at line %d; want records %v", b.FilePath, b.LineLast, want)
		}
	}

	// A filter that hides the book does not hide its record from the search.
	conf := mustInitConfig(t)
	conf.InitDatabase()
	conf.DbDriver.SetFilter("no such book")
	if b, found := LibraryRecord(conf, relBook); !found || b.FilePath != oldRelName {
		t.Errorf("with a filter: found %v, record %q; want %q", found, b.FilePath, oldRelName)
	}
	if got := conf.DbDriver.Filter(); got != "no such book" {
		t.Errorf("filter = %q after the search, want it put back", got)
	}
}

// Portable mode: the configuration, the last file and the library are next
// to the executable, and a book inside its directory tree is stored with a
// relative name whatever name it was opened with.
func TestStartupPortable(t *testing.T) {
	binDir := binDirForTest(t)
	booksDir := filepath.Join(binDir, "portable-books")
	confFile := filepath.Join(binDir, common.CONFIGFILE)
	t.Cleanup(func() {
		os.Remove(confFile)
		os.Remove(filepath.Join(binDir, common.LASTFILE))
		os.RemoveAll(filepath.Join(binDir, common.DBFILE))
		os.RemoveAll(booksDir)
	})
	if err := os.WriteFile(confFile, []byte("useDb = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// nothing may be written to the home directory
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	inside := filepath.Join(booksDir, "inside.fb2")
	copySampleBook(t, inside)
	outsideDir := t.TempDir()
	outside := filepath.Join(outsideDir, "outside.fb2")
	copySampleBook(t, outside)
	const insideStored = "portable-books/inside.fb2"

	// First run: from the directory of the executable, by a relative name.
	t.Chdir(binDir)
	first := startBook(t, rawPath("portable-books", "inside.fb2"), true)
	if !first.Portable {
		t.Fatal("the configuration is not portable")
	}
	if first.LastFile != insideStored || first.LastPosition != 0 {
		t.Fatalf("first run: book %q at %d, want %q at 0", first.LastFile, first.LastPosition, insideStored)
	}
	total := len(first.Lines)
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
	if second.LastFile != insideStored || second.LastPosition != 3 {
		t.Errorf("second run: book %q at %d, want %q at 3", second.LastFile, second.LastPosition, insideStored)
	}
	readTo(t, second, 4)

	// Third run: a book outside the tree is stored by its absolute path.
	third := startBook(t, "outside.fb2", true)
	if third.LastFile != outside || third.LastPosition != 0 {
		t.Errorf("third run: book %q at %d, want %q at 0", third.LastFile, third.LastPosition, outside)
	}
	readTo(t, third, 2)

	// Fourth run: the first book by an absolute name that is not cleaned;
	// the position comes from the library.
	fourth := startBook(t, rawPath(binDir, ".", "portable-books", "inside.fb2"), true)
	if fourth.LastFile != insideStored || fourth.LastPosition != 4 {
		t.Errorf("fourth run: book %q at %d, want %q at 4", fourth.LastFile, fourth.LastPosition, insideStored)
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

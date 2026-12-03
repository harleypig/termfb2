package app

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/harleypig/termreader/internal/common"
	cf "github.com/harleypig/termreader/internal/config"
	"github.com/harleypig/termreader/internal/db"
	fbutils "github.com/harleypig/termreader/internal/fb2text"

	"github.com/harleypig/termreader/internal/testsupport"
)

// Adding books to the library without opening them (issue #162).

// addConf returns the settings of a run whose files are in dir, with the
// library on.
func addConf(t *testing.T, dir string) *cf.Config {
	t.Helper()
	conf, err := cf.InitConfigIn(dir)
	if err != nil {
		t.Fatalf("InitConfigIn: %v", err)
	}
	conf.UseDb = true
	unspaced(conf)
	return conf
}

// addAll runs AddBooks and returns its counts, what it told, as text, and
// its error.
func addAll(t *testing.T, conf *cf.Config, paths ...string) (AddedBooks, []string, error) {
	t.Helper()
	var told []string
	counts, err := AddBooks(conf, paths, func(problem error) {
		told = append(told, problem.Error())
	})
	return counts, told, err
}

// libraryOf reads the library of conf as it is on disk, sorted by path.
func libraryOf(t *testing.T, conf *cf.Config) []common.BookRecord {
	t.Helper()
	library, err := db.InitDb(conf.Dir())
	if err != nil {
		t.Fatalf("InitDb: %v", err)
	}
	books := library.Books()
	sort.Slice(books, func(i, j int) bool { return books[i].FilePath < books[j].FilePath })
	return books
}

// readSampleBook returns the content of the sample book.
func readSampleBook(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(sampleBook)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// epubParts are the files of an EPUB with the two chapters given, for
// testsupport.Zip.
func epubParts(chapter1, chapter2 string) []string {
	return []string{
		"mimetype", "application/epub+zip",
		"META-INF/container.xml", epubContainer,
		"OEBPS/content.opf", epubPackage,
		"OEBPS/ch1.xhtml", epubPage(chapter1),
		"OEBPS/ch2.xhtml", epubPage(chapter2),
	}
}

// A directory is added whole: the books at every depth below it, of both
// formats and packed, and nothing else, without a word for the files that
// are no books.
//
// Goes red if the walk stops at the top directory (two books found, not
// five), if a file that is no book is told or counted, and if a book is
// told by its name rather than its content (the EPUB is called .zip, the
// FB2 has no extension).
func TestAddBooksDirectory(t *testing.T) {
	_, home := systemDirs(t)
	conf := addConf(t, filepath.Join(home, "conf"))
	books := filepath.Join(home, "books")
	sample := readSampleBook(t)

	want := map[string]string{
		filepath.Join(books, "top.fb2"):                     "Sample Book",
		filepath.Join(books, "plain"):                       "Sample Book",
		filepath.Join(books, "deep", "packed.fb2.zip"):      "Sample Book",
		filepath.Join(books, "deep", "er", "packed.fb2.gz"): "Sample Book",
		filepath.Join(books, "deep", "er", "an-epub.zip"):   "An EPUB Sample",
	}
	testsupport.WriteFile(t, filepath.Join(books, "top.fb2"), sample)
	testsupport.WriteFile(t, filepath.Join(books, "plain"), sample)
	testsupport.WriteFile(t, filepath.Join(books, "deep", "packed.fb2.zip"), testsupport.Zip(t, "book.fb2", string(sample)))
	testsupport.WriteFile(t, filepath.Join(books, "deep", "er", "packed.fb2.gz"), testsupport.Gzip(t, sample))
	testsupport.WriteFile(t, filepath.Join(books, "deep", "er", "an-epub.zip"),
		testsupport.Zip(t, epubParts(epubChapter1, epubChapter2)...))

	// no books
	testsupport.WriteFile(t, filepath.Join(books, "notes.txt"), []byte("Just some notes.\n"))
	testsupport.WriteFile(t, filepath.Join(books, "deep", "cover.jpg"), []byte("\xff\xd8\xff\xe0\x00\x10JFIF\x00"))
	testsupport.WriteFile(t, filepath.Join(books, "deep", "paper.pdf"), []byte("%PDF-1.7\n"))
	testsupport.WriteFile(t, filepath.Join(books, "deep", "er", "papers.zip"), testsupport.Zip(t, "readme.txt", "Nothing.\n"))
	testsupport.WriteFile(t, filepath.Join(books, "deep", "er", "list.xml"), []byte("<?xml version=\"1.0\"?><list><item/></list>"))
	testsupport.WriteFile(t, filepath.Join(books, "empty"), nil)
	if err := os.MkdirAll(filepath.Join(books, "empty-dir"), 0o755); err != nil {
		t.Fatal(err)
	}

	counts, told, err := addAll(t, conf, books)
	if err != nil {
		t.Fatalf("AddBooks: %v", err)
	}
	if counts != (AddedBooks{Added: len(want)}) || len(told) != 0 {
		t.Errorf("counts %+v, told %q; want %d added and nothing told", counts, told, len(want))
	}

	got := map[string]string{}
	for _, b := range libraryOf(t, conf) {
		got[b.FilePath] = b.Title
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("library = %v, want %v", got, want)
	}
}

// A book that is in the library already is left as it is: its record is
// not written, whatever its place and dates, and its file is not read.
//
// Goes red if a book that has a record is added again (a second record) or
// saved (the record file changes: the place goes back to the first line).
func TestAddBooksKeepsTheRecords(t *testing.T) {
	_, home := systemDirs(t)
	confDir := filepath.Join(home, "conf")
	books := filepath.Join(home, "books")
	book := filepath.Join(books, "read.fb2")
	copySampleBook(t, book)

	// read some way into the book in the reader, and end
	s, view := startSession(t, confDir, book, true)
	s.ReaderMoved(view.Position+3, view.Lines)
	if err := s.Finish(); err != nil {
		t.Fatalf("Finish: %v", err)
	}
	records, err := filepath.Glob(filepath.Join(confDir, common.DBFILE, common.DBCOLLECTION, "*.json"))
	if err != nil || len(records) != 1 {
		t.Fatalf("records: %v, %v; want one", records, err)
	}
	before, err := os.ReadFile(records[0])
	if err != nil {
		t.Fatal(err)
	}
	stat, err := os.Stat(records[0])
	if err != nil {
		t.Fatal(err)
	}

	// a second book beside it, and the first named again by another
	// spelling of its name
	copySampleBook(t, filepath.Join(books, "new.fb2"))
	conf := addConf(t, confDir)
	counts, told, err := addAll(t, conf, books, rawPath(books, ".", "read.fb2"))
	if err != nil {
		t.Fatalf("AddBooks: %v", err)
	}
	if counts != (AddedBooks{Added: 1, Present: 2}) || len(told) != 0 {
		t.Errorf("counts %+v, told %q; want 1 added, 2 present and nothing told", counts, told)
	}

	after, err := os.ReadFile(records[0])
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Errorf("the record was changed:\n%s\nwant\n%s", after, before)
	}
	if stat2, err := os.Stat(records[0]); err != nil || !stat2.ModTime().Equal(stat.ModTime()) {
		t.Errorf("the record was written again (%v)", err)
	}
	if n := len(libraryOf(t, conf)); n != 2 {
		t.Errorf("%d records, want 2", n)
	}
}

// The record of a book that is added is the one opening the book makes: in
// a reader as wide as addWidth that shows none of it, at the first line, not
// completed. Only its ID and the time it was added differ.
//
// Goes red if the record is made at another line or place, with another
// number of lines, completed or at its end, or with other details.
func TestAddBooksRecordIsTheOneOpeningMakes(t *testing.T) {
	_, home := systemDirs(t)
	book := filepath.Join(home, "books", "a.fb2")
	copySampleBook(t, book)
	epub := testsupport.WriteFile(t, filepath.Join(home, "books", "b.epub"),
		testsupport.Zip(t, epubParts(epubChapter1, epubChapter2)...))

	for _, path := range []string{book, epub} {
		t.Run(filepath.Base(path), func(t *testing.T) {
			added := addConf(t, filepath.Join(t.TempDir(), "added"))
			if counts, told, err := addAll(t, added, path); err != nil || counts.Added != 1 {
				t.Fatalf("AddBooks: %+v, %q, %v", counts, told, err)
			}

			opened := sessionIn(t, filepath.Join(t.TempDir(), "opened"), true)
			b, err := ReadBook(opened.ChooseBook(path))
			if err != nil {
				t.Fatal(err)
			}
			if err := opened.OpenLibrary(); err != nil {
				t.Fatal(err)
			}
			if _, err := opened.Start(b, addWidth, 0); err != nil {
				t.Fatal(err)
			}

			got, want := libraryOf(t, added), libraryOf(t, &opened.conf)
			if len(got) != 1 || len(want) != 1 {
				t.Fatalf("records: added %d, opened %d; want one each", len(got), len(want))
			}
			for _, r := range []*common.BookRecord{&got[0], &want[0]} {
				if r.Id == "" || r.Added == "" {
					t.Errorf("record without an ID or the time it was added: %+v", *r)
				}
				r.Id, r.Added = "", ""
			}
			if !reflect.DeepEqual(got[0], want[0]) {
				t.Errorf("added record\n%+v\nwant the one opening the book makes\n%+v", got[0], want[0])
			}
			if got[0].LineLast != 0 || got[0].Completed != "" || got[0].AtEnd || got[0].LineTotal < 2 {
				t.Errorf("record %+v, want it at the first of its lines, not completed", got[0])
			}
		})
	}
}

// The record of a book that is added keeps the size and the time of its
// file, as opening it does (issue #173), so that a file made again later is
// known as changed, even one whose time is older than the record, as a copy
// that keeps its time has. The file as it was added is not changed.
//
// Goes red if the added record has no file stamp: the record file is newer
// than the copied book then, and the change is missed.
func TestAddedBookKnowsItsFileChanged(t *testing.T) {
	_, home := systemDirs(t)
	book := filepath.Join(home, "books", "a.fb2")
	copySampleBook(t, book)
	conf := addConf(t, filepath.Join(t.TempDir(), "added"))
	if counts, told, err := addAll(t, conf, book); err != nil || counts.Added != 1 {
		t.Fatalf("AddBooks: %+v, %q, %v", counts, told, err)
	}

	noted := func() bool {
		t.Helper()
		library, err := db.InitDb(conf.Dir())
		if err != nil {
			t.Fatalf("InitDb: %v", err)
		}
		books := library.Books()
		if len(books) != 1 {
			t.Fatalf("%d records, want 1", len(books))
		}
		stat, err := os.Stat(book)
		if err != nil {
			t.Fatal(err)
		}
		return library.NoteBookFile(books[0].FilePath, stat.Size(), stat.ModTime())
	}

	if noted() {
		t.Error("the file as it was added is taken as changed")
	}

	grown := append(readSampleBook(t), '\n')
	testsupport.WriteFile(t, book, grown)
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(book, old, old); err != nil {
		t.Fatal(err)
	}
	if !noted() {
		t.Error("a file made again with an older time is not taken as changed")
	}
}

// In portable mode a book below the directory of the program is stored by
// its name relative to that directory, and any other book by its open path,
// as when it is opened.
//
// Goes red if the record is kept under the open path of a book below the
// directory of the program.
func TestAddBooksPortable(t *testing.T) {
	binDir, home := systemDirs(t)
	conf := addConf(t, binDir)
	conf.Portable, conf.BinPath = true, binDir
	inside := filepath.Join(binDir, "books", "in.fb2")
	outside := filepath.Join(home, "out.fb2")
	copySampleBook(t, inside)
	copySampleBook(t, outside)

	if counts, told, err := addAll(t, conf, filepath.Join(binDir, "books"), outside); err != nil || counts.Added != 2 {
		t.Fatalf("AddBooks: %+v, %q, %v", counts, told, err)
	}

	var got []string
	for _, b := range libraryOf(t, conf) {
		got = append(got, b.FilePath)
	}
	want := []string{"books/in.fb2", outside}
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("stored names %q, want %q", got, want)
	}
}

// A file that was meant to be a book and cannot be read is told, and the
// others are added all the same. A book that can be read in part is added,
// as it is opened, and that is told too.
//
// Goes red if a damaged book without text is passed over without a word
// (as a file that is no book is), if one with text is not added, and if a
// book too large to be read whole is not told as such.
func TestAddBooksDamaged(t *testing.T) {
	_, home := systemDirs(t)
	conf := addConf(t, filepath.Join(home, "conf"))
	books := filepath.Join(home, "books")

	good := filepath.Join(books, "good.fb2")
	copySampleBook(t, good)
	cut := testsupport.WriteFile(t, filepath.Join(books, "cut.fb2"), []byte(cutFB2))
	noText := testsupport.WriteFile(t, filepath.Join(books, "no-text.fb2"),
		[]byte(`<FictionBook><description><title-info><book-title>Nothing</book-title></title-info></description><body><p`))
	drm := testsupport.WriteFile(t, filepath.Join(books, "drm.epub"),
		testsupport.Zip(t, append(epubParts(epubChapter1, epubChapter2),
			"META-INF/encryption.xml", `<encryption><EncryptedData><CipherData><CipherReference URI="OEBPS/ch1.xhtml"/></CipherData></EncryptedData></encryption>`)...))
	// the second chapter is larger than a document of an EPUB may be
	// (32 MiB); packed, the file is small
	big := testsupport.WriteFile(t, filepath.Join(books, "big.epub"),
		testsupport.Zip(t, epubParts(epubChapter1, "<p>"+strings.Repeat("word ", 7<<20)+"</p>")...))

	counts, told, err := addAll(t, conf, books)
	if err != nil {
		t.Fatalf("AddBooks: %v", err)
	}
	if counts != (AddedBooks{Added: 3, Unreadable: 2}) {
		t.Errorf("counts %+v, want 3 added and 2 that could not be read", counts)
	}

	want := []string{
		"the book " + big + " is too large to be read whole and a part of its text is missing: OEBPS/ch2.xhtml",
		"the book " + cut + " is damaged and its text ends early: XML syntax error on line 1: unexpected EOF",
		"cannot add " + drm + ": " + "the EPUB is protected with DRM and cannot be read",
		"cannot add " + noText + ": the book is damaged: XML syntax error on line 1: unexpected EOF",
	}
	if !reflect.DeepEqual(told, want) {
		t.Errorf("told\n%q\nwant\n%q", told, want)
	}

	var got []string
	for _, b := range libraryOf(t, conf) {
		got = append(got, b.FilePath)
	}
	if wantPaths := []string{big, cut, good}; !reflect.DeepEqual(got, wantPaths) {
		t.Errorf("library %q, want %q", got, wantPaths)
	}
}

// A file that cannot be opened is told, as it may be a book.
func TestAddBooksUnreadableFile(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("a file cannot be made unreadable here")
	}
	_, home := systemDirs(t)
	conf := addConf(t, filepath.Join(home, "conf"))
	book := filepath.Join(home, "books", "locked.fb2")
	copySampleBook(t, book)
	if err := os.Chmod(book, 0); err != nil {
		t.Fatal(err)
	}

	counts, told, err := addAll(t, conf, filepath.Dir(book))
	if err != nil || counts != (AddedBooks{Unreadable: 1}) {
		t.Errorf("counts %+v, error %v; want one that could not be read", counts, err)
	}
	if want := []string{"cannot add " + book + ": permission denied"}; !reflect.DeepEqual(told, want) {
		t.Errorf("told %q, want %q", told, want)
	}
}

// A file named that is no book is told, unlike one found below a directory,
// and so is a name that does not exist, which is counted apart.
//
// Goes red if a file named that is no book is passed over, or a name that
// does not exist is not counted as missing.
func TestAddBooksNamed(t *testing.T) {
	_, home := systemDirs(t)
	conf := addConf(t, filepath.Join(home, "conf"))
	notes := testsupport.WriteFile(t, filepath.Join(home, "notes.txt"), []byte("Just some notes.\n"))
	missing := filepath.Join(home, "no-such-book.fb2")
	book := filepath.Join(home, "a.fb2")
	copySampleBook(t, book)

	counts, told, err := addAll(t, conf, notes, missing, book)
	if err != nil {
		t.Fatalf("AddBooks: %v", err)
	}
	if counts != (AddedBooks{Added: 1, Unreadable: 2, Missing: 1}) {
		t.Errorf("counts %+v, want 1 added, 2 that could not be read, 1 missing", counts)
	}
	want := []string{
		"cannot add " + notes + ": no FB2 text found",
		"cannot add " + missing + ": " + osNotExist(t, missing),
	}
	if !reflect.DeepEqual(told, want) {
		t.Errorf("told %q, want %q", told, want)
	}
}

// osNotExist returns the text the operating system gives for a file that
// does not exist.
func osNotExist(t *testing.T, path string) string {
	t.Helper()
	_, err := os.Stat(path)
	var pathErr *os.PathError
	if !errors.As(err, &pathErr) {
		t.Fatalf("Stat(%s) = %v, want an error of the operating system", path, err)
	}
	return pathErr.Err.Error()
}

// A library whose records cannot be written ends the adding with the
// error, and the counts say what was done.
//
// Goes red if a failure to write a record is told as a file that could not
// be read and the adding goes on.
func TestAddBooksLibraryCannotBeWritten(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("a directory cannot be made read-only here")
	}
	_, home := systemDirs(t)
	conf := addConf(t, filepath.Join(home, "conf"))
	books := filepath.Join(home, "books")
	copySampleBook(t, filepath.Join(books, "a.fb2"))
	copySampleBook(t, filepath.Join(books, "b.fb2"))
	libDir := filepath.Join(conf.Dir(), common.DBFILE, common.DBCOLLECTION)
	if err := os.MkdirAll(libDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(libDir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(libDir, 0o755) })

	counts, told, err := addAll(t, conf, books)
	if counts != (AddedBooks{}) || len(told) != 0 {
		t.Errorf("counts %+v, told %q; want nothing", counts, told)
	}
	want := "cannot add " + filepath.Join(books, "a.fb2") + " to the library: cannot write to " + libDir + ": permission denied"
	if err == nil || err.Error() != want {
		t.Errorf("error = %v, want %q", err, want)
	}
}

// A library that cannot be read is the error, and nothing is added.
func TestAddBooksLibraryCannotBeRead(t *testing.T) {
	_, home := systemDirs(t)
	conf := addConf(t, filepath.Join(home, "conf"))
	book := filepath.Join(home, "a.fb2")
	copySampleBook(t, book)
	testsupport.WriteFile(t, filepath.Join(conf.Dir(), common.DBFILE), []byte("not a directory"))

	counts, _, err := addAll(t, conf, book)
	if err == nil || !strings.HasPrefix(err.Error(), "cannot read the library: ") || counts != (AddedBooks{}) {
		t.Errorf("counts %+v, error %v; want nothing added and the library not read", counts, err)
	}
}

// Damaged records of the library are a warning; the books are added.
func TestAddBooksSkippedRecords(t *testing.T) {
	_, home := systemDirs(t)
	conf := addConf(t, filepath.Join(home, "conf"))
	book := filepath.Join(home, "a.fb2")
	copySampleBook(t, book)
	libDir := filepath.Join(conf.Dir(), common.DBFILE, common.DBCOLLECTION)
	testsupport.WriteFile(t, filepath.Join(libDir, "corrupt.json"), []byte("{not json"))

	var told []error
	counts, err := AddBooks(conf, []string{book}, func(problem error) { told = append(told, problem) })
	var skipped *db.SkippedRecordsError
	if err != nil || counts.Added != 1 || len(told) != 1 || !errors.As(told[0], &skipped) {
		t.Errorf("counts %+v, told %v, error %v; want the book added and the warning told", counts, told, err)
	}
}

// The parsers' errors for a file that is no book are marked as such, and
// those of a book are not; the message stays that of the parser.
func TestReadBookNotABook(t *testing.T) {
	sample := readSampleBook(t)
	tests := []struct {
		name    string
		content []byte
		notBook bool
	}{
		{"text", []byte("Just some notes.\n"), true},
		{"picture", []byte("\xff\xd8\xff\xe0\x00\x10JFIF\x00"), true},
		{"PDF", []byte("%PDF-1.7\n"), true},
		{"archive of something else", testsupport.Zip(t, "readme.txt", "Nothing.\n"), true},
		{"other XML", []byte(`<?xml version="1.0"?><list/>`), true},
		{"FB2 without text", []byte(`<FictionBook><description><title-info><book-title>T</book-title></title-info></description></FictionBook>`), false},
		{"EPUB without text", testsupport.Zip(t, epubParts("", "")...), false},
		{"packed FB2 cut before its text", testsupport.Zip(t, "a.fb2", string(sample[:len(sample)/4])), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := testsupport.TempFile(t, "file", tt.content)
			_, err := ReadBook(path)
			if err == nil {
				t.Fatal("ReadBook: no error")
			}
			var nb *notBookError
			if got := errors.As(err, &nb); got != tt.notBook {
				t.Errorf("ReadBook(%s) = %v; marked no book %v, want %v", tt.name, err, got, tt.notBook)
			}
		})
	}

	var unsupported *UnsupportedFormatError
	_, err := ReadBook(testsupport.TempFile(t, "paper", []byte("%PDF-1.7\n")))
	if !errors.As(err, &unsupported) {
		t.Errorf("a PDF document: %v, want an *UnsupportedFormatError in the chain", err)
	}
	if _, err := ReadBook(testsupport.TempFile(t, "papers.zip", testsupport.Zip(t, "readme.txt", "x"))); !errors.Is(err, fbutils.ErrNoBookInArchive) {
		t.Errorf("an archive without a book: %v, want ErrNoBookInArchive in the chain", err)
	}
}

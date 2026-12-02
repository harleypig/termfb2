package app

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/common"
	"github.com/harleypig/termreader/internal/testsupport"
)

// More cases of adding books to the library without opening them (issue
// #162), from the testing evaluation of the change.
//
// — agent-authored

// One run that reaches a book more than once, by naming it twice, by naming
// a directory twice, or by naming a book and the directory that holds it,
// makes one record of it: the later ones find the record the first one
// made and count the book as in the library already.
//
// Goes red if a book reached twice in one run is added twice (two records
// for one path, which the next start never merges), or if the later
// reaches are counted as added or as unreadable rather than as present.
// It does not cover two spellings that resolve to one file through a
// symbolic link; see TestAddBooksLinks.
//
// — agent-authored
func TestAddBooksTwiceInOneRun(t *testing.T) {
	_, home := systemDirs(t)
	conf := addConf(t, filepath.Join(home, "conf"))
	books := filepath.Join(home, "books")
	book := filepath.Join(books, "a.fb2")
	copySampleBook(t, book)

	counts, told, err := addAll(t, conf, book, books, books, book)
	if err != nil {
		t.Fatalf("AddBooks: %v", err)
	}
	if counts != (AddedBooks{Added: 1, Present: 3}) || len(told) != 0 {
		t.Errorf("counts %+v, told %q; want 1 added, 3 present and nothing told", counts, told)
	}
	if records := libraryOf(t, conf); len(records) != 1 || records[0].FilePath != book {
		t.Errorf("records %+v, want the one of %s", records, book)
	}
}

// A book that was added opens at its first line at any width of the
// reader, one page or two: the record keeps the place of its first line,
// and the number of lines at addWidth does not move it at another width.
// The library shows the share an opened book at its first line shows,
// PercentRead(0, lines): above 0% for a book of few lines, as for one that
// was opened and left at once.
//
// Goes red if the record of an added book places it anywhere but its first
// line at a width other than addWidth (a narrow reader, an 80-column one,
// or a wide one that shows two pages), or if its share read differs from
// that of line 0.
//
// — agent-authored
func TestAddBooksOpensAtTheFirstLine(t *testing.T) {
	_, home := systemDirs(t)
	// long enough at every width below that a place other than the first
	// line can be shown: the sample book fits a screen, which would open
	// at line 0 whatever the record said
	var text strings.Builder
	for i := range 200 {
		fmt.Fprintf(&text, "<p>Paragraph %d of a book that is long enough to need many lines.</p>", i)
	}
	book := testsupport.WriteFile(t, filepath.Join(home, "books", "long.fb2"), []byte(
		`<FictionBook><description><title-info><book-title>Long</book-title></title-info></description><body><section>`+
			text.String()+`</section></body></FictionBook>`))

	for _, width := range []int{30, addWidth, 80, 198} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "conf")
			if counts, told, err := addAll(t, addConf(t, dir), book); err != nil || counts.Added != 1 {
				t.Fatalf("AddBooks: %+v, %q, %v", counts, told, err)
			}
			records := libraryOf(t, addConf(t, dir))
			if len(records) != 1 {
				t.Fatalf("%d records, want 1", len(records))
			}
			if got, want := records[0].Percent(), common.PercentRead(0, records[0].LineTotal); got != want {
				t.Errorf("the library shows %d%%, want %d%%, that of the first line", got, want)
			}

			s := sessionIn(t, dir, true)
			b, err := ReadBook(s.ChooseBook(book))
			if err != nil {
				t.Fatal(err)
			}
			if err := s.OpenLibrary(); err != nil {
				t.Fatal(err)
			}
			view, err := s.Start(b, width, 5)
			if err != nil {
				t.Fatal(err)
			}
			if view.Position != 0 {
				t.Errorf("opened at line %d of %d (%d pages), want the first line", view.Position, view.Lines, view.Pages)
			}
			if width == 198 && view.Pages != 2 {
				t.Errorf("%d pages at width %d, want 2: the case of two pages is not tested", view.Pages, width)
			}
		})
	}
}

// Whether a book is in the library is decided by the name of its file, and
// the file is not read: a file replaced by another book under the same name
// keeps the record of the first, and a record whose file is gone is left
// as it is, without a word.
//
// Goes red if adding reads a file that has a record and writes that record
// again (the title of the new book in place of the old one), or if a
// record whose file is gone is removed or told.
//
// — agent-authored
func TestAddBooksDecidesByName(t *testing.T) {
	_, home := systemDirs(t)
	conf := addConf(t, filepath.Join(home, "conf"))
	books := filepath.Join(home, "books")
	replaced := filepath.Join(books, "replaced.fb2")
	gone := filepath.Join(books, "gone.fb2")
	copySampleBook(t, replaced)
	copySampleBook(t, gone)
	if counts, told, err := addAll(t, conf, books); err != nil || counts.Added != 2 {
		t.Fatalf("AddBooks: %+v, %q, %v", counts, told, err)
	}

	testsupport.WriteFile(t, replaced, testsupport.Zip(t, epubParts(epubChapter1, epubChapter2)...))
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}

	counts, told, err := addAll(t, conf, books)
	if err != nil || counts != (AddedBooks{Present: 1}) || len(told) != 0 {
		t.Errorf("counts %+v, told %q, error %v; want 1 present and nothing told", counts, told, err)
	}
	want := map[string]string{gone: "Sample Book", replaced: "Sample Book"}
	got := map[string]string{}
	for _, b := range libraryOf(t, conf) {
		got[b.FilePath] = b.Title
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("library %v, want %v", got, want)
	}
}

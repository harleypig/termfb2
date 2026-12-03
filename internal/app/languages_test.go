package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/harleypig/termreader/internal/common"
)

// An EPUB book that names several languages shows the first of them in the
// library's Lang column (#161, #160), whether it comes in by -add or by
// being opened and closed: the record keeps that one language, as the book
// writes it. Red if the record takes the last language, or all of them.
func TestLibraryLanguageOfAnEPUBOfSeveral(t *testing.T) {
	languages := `<dc:language>fr-CA</dc:language>
    <dc:language>en</dc:language>
    <dc:language>de</dc:language>`
	opf := strings.Replace(epubPackage, `<dc:language>en</dc:language>`, languages, 1)
	if opf == epubPackage {
		t.Fatal("the package file of the test has no language to replace")
	}
	write := func(t *testing.T, name string) string {
		return writeArchive(t, name,
			"mimetype", "application/epub+zip",
			"META-INF/container.xml", epubContainer,
			"OEBPS/content.opf", opf,
			"OEBPS/ch1.xhtml", epubPage(epubChapter1),
			"OEBPS/ch2.xhtml", epubPage(epubChapter2))
	}
	col := slices.IndexFunc(LibraryColumns(), func(c LibraryColumn) bool { return c.Field == common.FIELD_LANGUAGE })
	if col < 0 {
		t.Fatal("the library has no column for the language")
	}
	lang := func(t *testing.T, b common.BookRecord) {
		t.Helper()
		if got := GetBookColumnText(b, col, time.UTC); got != "fr-CA" {
			t.Errorf("Lang = %q, want the first language, fr-CA", got)
		}
	}

	t.Run("added", func(t *testing.T) {
		conf := addConf(t, t.TempDir())
		book := write(t, "several.epub")
		if counts, told, err := addAll(t, conf, book); err != nil || len(told) != 0 || counts.Added != 1 {
			t.Fatalf("AddBooks: %+v, told %q, %v", counts, told, err)
		}
		books := libraryOf(t, conf)
		if len(books) != 1 {
			t.Fatalf("%d records, want 1", len(books))
		}
		lang(t, books[0])
	})

	t.Run("opened", func(t *testing.T) {
		confDir := t.TempDir()
		book := write(t, "several.epub")
		s, _ := startAt(t, confDir, book, true, 40)
		s.closeBook()
		reread := sessionIn(t, confDir, true)
		if err := reread.OpenLibrary(); err != nil {
			t.Fatal(err)
		}
		b, found := reread.library.BookByFilePath(book)
		if !found {
			t.Fatal("the book was not added to the library")
		}
		lang(t, b)
	})
}

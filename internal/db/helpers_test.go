package db

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/common"
)

// Tests reopen the database (InitDb on the same directory) before checking
// results. That verifies what was persisted through the storage dependency,
// and is independent of the in-memory caches.

const (
	pathFoundation = "/books/asimov/foundation.fb2"
	pathDandelion  = "/books/bradbury/dandelion.fb2.zip"
	pathChildhood  = "/books/clarke/childhoods_end.fb2"
)

// openDb opens the library in dir, which must be readable without errors.
func openDb(t *testing.T, dir string) *FileDb {
	t.Helper()
	d, err := InitDb(dir)
	if err != nil {
		t.Fatalf("InitDb: %v", err)
	}
	return d
}

func addBook(d *FileDb, filePath, first, last, title, genre, sequence string, pos, total int) {
	d.SaveBookPlace(filePath, pos, total, common.Place{}, false, false, &common.BookRecord{
		FirstName: first,
		LastName:  last,
		Title:     title,
		Genre:     genre,
		Sequence:  sequence,
		Language:  "en",
	})

}

// newLibrary creates a database with three books and returns its directory.
// "Childhood's End" is read to the end, so it is the only completed book.
func newLibrary(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	d := openDb(t, dir)
	addBook(d, pathFoundation, "Isaac", "Asimov", "Foundation", "sf", "Foundation", 50, 100)
	addBook(d, pathDandelion, "Ray", "Bradbury", "Dandelion Wine", "prose", "Green Town", 0, 100)
	addBook(d, pathChildhood, "Arthur", "Clarke", "Childhood's End", "sf", "", 10, 100)

	d = openDb(t, dir)
	d.SaveBookPlace(pathChildhood, 99, 100, common.Place{}, false, false, &common.BookRecord{})

	return dir
}

func titles(books []common.BookRecord) string {
	names := make([]string, 0, len(books))
	for _, b := range books {
		names = append(names, b.Title)
	}
	return strings.Join(names, " | ")
}

func checkTitles(t *testing.T, what string, books []common.BookRecord, want ...string) {
	t.Helper()
	if got, w := titles(books), strings.Join(want, " | "); got != w {
		t.Errorf("%s:\n got  %s\n want %s", what, got, w)
	}
}

func booksDir(dir string) string {
	return filepath.Join(dir, common.DBFILE, common.DBCOLLECTION)
}

// writeRecord puts a record file into the library, as an earlier version of
// the program left it.
func writeRecord(t *testing.T, dir string, b common.BookRecord) {
	t.Helper()
	if err := (&jsonStore{dir: booksDir(dir)}).write(b.Id, &b); err != nil {
		t.Fatal(err)
	}
}

// addToSeries adds a book of the author Jane Doe to the series name with
// the number number.
func addToSeries(d *FileDb, filePath, title, name, number string) {
	d.SaveBookPlace(filePath, 0, 100, common.Place{}, false, false, &common.BookRecord{
		FirstName: "Jane", LastName: "Doe", Title: title,
		Sequence: name, SequenceNumber: number,
	})

}

// countRecords returns the number of record files of a library.
func countRecords(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(dir, common.DBFILE, common.DBCOLLECTION))
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

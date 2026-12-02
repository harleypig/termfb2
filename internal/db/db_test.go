package db

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/harleypig/termfb2/internal/common"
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
	d.UpdateBookInDb(filePath, pos, total, false, &common.BookRecord{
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
	d.UpdateBookInDb(pathChildhood, 99, 100, false, &common.BookRecord{})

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

func TestEmptyDatabase(t *testing.T) {
	d := openDb(t, t.TempDir())

	if n := len(d.FilteredBooks()); n != 0 {
		t.Errorf("FilteredBooks has %d entries, want 0", n)
	}
	if _, found := d.BookByFilePath(pathFoundation); found {
		t.Error("BookByFilePath found a book in an empty database")
	}

	// None of these may panic on an empty database.
	d.SetFilter("abc")
	d.SetSortMode(common.FIELD_TITLE, false)
	d.DeleteBookByIndex(0)
	d.DeleteBookByIndex(-1)
	d.ReadDatabase()

	if got := d.Filter(); got != "abc" {
		t.Errorf("Filter() = %q, want %q", got, "abc")
	}
}

func TestAddBookPersists(t *testing.T) {
	dir := t.TempDir()
	before := time.Now().Add(-time.Minute)

	d := openDb(t, dir)
	addBook(d, pathFoundation, "Isaac", "Asimov", "Foundation", "sf", "Foundation", 7, 300)
	addBook(d, pathDandelion, "Ray", "Bradbury", "Dandelion Wine", "prose", "Green Town", 0, 100)

	d = openDb(t, dir)
	if n := len(d.FilteredBooks()); n != 2 {
		t.Fatalf("reopened database has %d books, want 2", n)
	}

	b, found := d.BookByFilePath(pathFoundation)
	if !found {
		t.Fatal("book not found by file path after reopening")
	}
	if b.FirstName != "Isaac" || b.LastName != "Asimov" || b.Title != "Foundation" ||
		b.Genre != "sf" || b.Sequence != "Foundation" || b.Language != "en" {
		t.Errorf("metadata not preserved: %+v", b)
	}
	if b.FilePath != pathFoundation || b.LineLast != 7 || b.LineTotal != 300 {
		t.Errorf("got path %q position %d/%d, want %q 7/300", b.FilePath, b.LineLast, b.LineTotal, pathFoundation)
	}
	if b.Completed != "" {
		t.Errorf("Completed = %q, want empty for an unfinished book", b.Completed)
	}

	added, err := time.Parse(time.RFC3339, b.Added)
	if err != nil {
		t.Fatalf("Added = %q is not RFC 3339: %v", b.Added, err)
	}
	if added.Before(before) || added.After(time.Now().Add(time.Minute)) {
		t.Errorf("Added = %v is not close to now", added)
	}

	other, _ := d.BookByFilePath(pathDandelion)
	if b.Id == "" || other.Id == "" || b.Id == other.Id {
		t.Errorf("book IDs must be non-empty and unique, got %q and %q", b.Id, other.Id)
	}
}

func TestUpdateProgressPersists(t *testing.T) {
	dir := t.TempDir()
	d := openDb(t, dir)
	addBook(d, pathFoundation, "Isaac", "Asimov", "Foundation", "sf", "", 0, 100)

	d = openDb(t, dir)
	original, _ := d.BookByFilePath(pathFoundation)
	// Metadata passed on update is ignored; only the position changes.
	d.UpdateBookInDb(pathFoundation, 42, 120, false, &common.BookRecord{Title: "Other"})

	d = openDb(t, dir)
	b, found := d.BookByFilePath(pathFoundation)
	if !found {
		t.Fatal("book disappeared after update")
	}
	if n := len(d.FilteredBooks()); n != 1 {
		t.Errorf("update created a duplicate: %d books, want 1", n)
	}
	if b.LineLast != 42 || b.LineTotal != 120 {
		t.Errorf("position = %d/%d, want 42/120", b.LineLast, b.LineTotal)
	}
	if b.Title != "Foundation" || b.Id != original.Id || b.Added != original.Added {
		t.Errorf("update changed identity or metadata: %+v (was %+v)", b, original)
	}
	if b.Completed != "" {
		t.Errorf("Completed = %q, want empty before the last line is reached", b.Completed)
	}

	// Reaching the last line marks the book completed.
	d.UpdateBookInDb(pathFoundation, 119, 120, false, &common.BookRecord{})
	d = openDb(t, dir)
	b, _ = d.BookByFilePath(pathFoundation)
	if _, err := time.Parse(time.RFC3339, b.Completed); err != nil {
		t.Fatalf("Completed = %q is not RFC 3339: %v", b.Completed, err)
	}
	completed := b.Completed

	// Rereading and finishing again keeps the first completion date.
	d.UpdateBookInDb(pathFoundation, 5, 120, false, &common.BookRecord{})
	d = openDb(t, dir)
	d.UpdateBookInDb(pathFoundation, 119, 120, false, &common.BookRecord{})
	d = openDb(t, dir)
	b, _ = d.BookByFilePath(pathFoundation)
	if b.Completed != completed {
		t.Errorf("Completed changed from %q to %q", completed, b.Completed)
	}
}

func TestFilter(t *testing.T) {
	d := openDb(t, newLibrary(t))

	tests := []struct {
		filter string
		want   []string
	}{
		{"", []string{"Foundation", "Dandelion Wine", "Childhood's End"}},
		{"dandelion", []string{"Dandelion Wine"}},  // title, case-insensitive
		{"CLARKE", []string{"Childhood's End"}},    // last name
		{"isaac", []string{"Foundation"}},          // first name
		{"green town", []string{"Dandelion Wine"}}, // sequence
		{".zip", []string{"Dandelion Wine"}},       // file path
		{"PROSE", []string{"Dandelion Wine"}},      // genre, case-insensitive
		{"sf", []string{"Foundation", "Childhood's End"}},
		{"a", []string{"Foundation", "Dandelion Wine", "Childhood's End"}},
		{"no such book", nil},
	}
	for _, tt := range tests {
		d.SetFilter(tt.filter)
		if got := d.Filter(); got != tt.filter {
			t.Errorf("Filter() = %q, want %q", got, tt.filter)
		}
		checkTitles(t, "filter "+tt.filter, d.FilteredBooks(), tt.want...)
	}

	// Clearing the filter restores everything, in the current sort order.
	d.SetFilter("")
	checkTitles(t, "cleared filter", d.FilteredBooks(), "Foundation", "Dandelion Wine", "Childhood's End")
}

func TestSort(t *testing.T) {
	d := openDb(t, newLibrary(t))

	const (
		a = "Foundation"      // Asimov, sf, 50%, not completed, sequence "Foundation"
		b = "Dandelion Wine"  // Bradbury, prose, 0%, not completed, sequence "Green Town"
		c = "Childhood's End" // Clarke, sf, 99%, completed, no sequence
	)

	checkTitles(t, "default order", d.FilteredBooks(), a, b, c)

	tests := []struct {
		field string
		asc   bool
		want  []string
	}{
		{common.FIELD_AUTHOR, false, []string{c, b, a}},
		{common.FIELD_AUTHOR, true, []string{a, b, c}},
		{common.FIELD_TITLE, true, []string{c, b, a}},
		{common.FIELD_TITLE, false, []string{a, b, c}},
		{common.FIELD_GENRE, true, []string{b, a, c}},
		{common.FIELD_GENRE, false, []string{c, a, b}},
		{common.FIELD_PERCENT, true, []string{b, a, c}},
		{common.FIELD_PERCENT, false, []string{c, a, b}},
		{common.FIELD_COMPLETED, true, []string{a, b, c}},
		{common.FIELD_COMPLETED, false, []string{c, b, a}},
		// A book without a sequence comes first, as an empty string does.
		{common.FIELD_SEQUENCE, true, []string{c, a, b}},
		{common.FIELD_SEQUENCE, false, []string{b, a, c}},
		{common.FIELD_FILEPATH, true, []string{a, b, c}},
		{common.FIELD_FILEPATH, false, []string{c, b, a}},
		{"unknown field", true, []string{a, b, c}},
		{"unknown field", false, []string{c, b, a}},
	}
	for _, tt := range tests {
		d.SetSortMode(tt.field, tt.asc)
		what := "sort by " + tt.field + " descending"
		if tt.asc {
			what = "sort by " + tt.field + " ascending"
		}
		checkTitles(t, what, d.FilteredBooks(), tt.want...)
	}

	// The sort order is kept when the filter changes.
	d.SetSortMode(common.FIELD_TITLE, true)
	if field, asc := d.SortMode(); field != common.FIELD_TITLE || !asc {
		t.Errorf("SortMode() = %q, %v; want %q, true", field, asc, common.FIELD_TITLE)
	}
	d.SetFilter("tion")
	checkTitles(t, "filter after sort", d.FilteredBooks(), a)
	d.SetFilter("")
	checkTitles(t, "cleared filter after sort", d.FilteredBooks(), c, b, a)
}

func TestSortByAdded(t *testing.T) {
	// Each book is added at a time of its own, given by the clock of the
	// store, and not in the order of the author or of the title.
	times := []time.Time{
		time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC),
		time.Date(2023, 6, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2024, 1, 2, 3, 4, 6, 0, time.UTC),
	}
	dir := t.TempDir()
	d := openDb(t, dir)
	addAt := func(at time.Time, path, last, title string) {
		d.now = func() time.Time { return at }
		addBook(d, path, "", last, title, "sf", "", 0, 100)
	}
	addAt(times[0], pathFoundation, "Asimov", "Foundation")
	addAt(times[1], pathDandelion, "Bradbury", "Dandelion Wine")
	addAt(times[2], pathChildhood, "Clarke", "Childhood's End")

	d = openDb(t, dir)
	d.SetSortMode(common.FIELD_ADDED, true)
	checkTitles(t, "added ascending", d.FilteredBooks(), "Dandelion Wine", "Foundation", "Childhood's End")
	d.SetSortMode(common.FIELD_ADDED, false)
	checkTitles(t, "added descending", d.FilteredBooks(), "Childhood's End", "Foundation", "Dandelion Wine")
}

func TestDeleteBook(t *testing.T) {
	dir := newLibrary(t)
	d := openDb(t, dir)

	// Out-of-range indexes are ignored.
	d.DeleteBookByIndex(-1)
	d.DeleteBookByIndex(3)
	if n := len(d.FilteredBooks()); n != 3 {
		t.Fatalf("out-of-range delete removed a book: %d left", n)
	}

	// The index refers to the filtered, sorted view.
	d.SetFilter("wine")
	d.DeleteBookByIndex(0)
	checkTitles(t, "filtered view after delete", d.FilteredBooks())
	d.SetFilter("")
	checkTitles(t, "after delete", d.FilteredBooks(), "Foundation", "Childhood's End")
	d = openDb(t, dir)
	checkTitles(t, "after delete and reopen", d.FilteredBooks(), "Foundation", "Childhood's End")
	if _, found := d.BookByFilePath(pathDandelion); found {
		t.Error("deleted book is still found by file path after reopening")
	}

	// Deleting the last row.
	d.DeleteBookByIndex(1)
	d = openDb(t, dir)
	checkTitles(t, "after deleting the last row", d.FilteredBooks(), "Foundation")
}

// The tests below check the in-memory state right after a change, without
// reopening the database (issue #3).

// countRecords returns the number of record files of a library.
func countRecords(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(dir, common.DBFILE, common.DBCOLLECTION))
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

func TestNewBookVisibleWithoutReopen(t *testing.T) {
	d := openDb(t, t.TempDir())
	addBook(d, pathFoundation, "Isaac", "Asimov", "Foundation", "sf", "", 0, 100)
	checkTitles(t, "after add", d.FilteredBooks(), "Foundation")
}

func TestUpdateVisibleWithoutReopen(t *testing.T) {
	d := openDb(t, newLibrary(t))
	d.UpdateBookInDb(pathFoundation, 75, 100, false, &common.BookRecord{})

	if b, _ := d.BookByFilePath(pathFoundation); b.LineLast != 75 {
		t.Errorf("BookByFilePath position = %d, want 75", b.LineLast)
	}
	if b := d.FilteredBooks()[0]; b.LineLast != 75 {
		t.Errorf("FilteredBooks position = %d, want 75", b.LineLast)
	}
}

func TestDeletedBookNotFoundWithoutReopen(t *testing.T) {
	d := openDb(t, newLibrary(t))
	d.DeleteBookByIndex(0)
	if _, found := d.BookByFilePath(pathFoundation); found {
		t.Error("deleted book is still found by file path")
	}
}

func TestNewBookWithActiveFilter(t *testing.T) {
	const (
		pathMartian = "/books/bradbury/martian.fb2"
		pathSolaris = "/books/lem/solaris.fb2"
	)
	d := openDb(t, newLibrary(t))
	d.SetSortMode(common.FIELD_TITLE, false)
	d.SetFilter("bradbury")
	checkTitles(t, "before add", d.FilteredBooks(), "Dandelion Wine")

	// A matching book is shown at once, at its place in the sort order.
	addBook(d, pathMartian, "Ray", "Bradbury", "The Martian Chronicles", "sf", "", 0, 100)
	checkTitles(t, "matching book added", d.FilteredBooks(), "The Martian Chronicles", "Dandelion Wine")

	// A book that does not match stays hidden, but is in the library.
	addBook(d, pathSolaris, "Stanislaw", "Lem", "Solaris", "sf", "", 0, 100)
	checkTitles(t, "other book added", d.FilteredBooks(), "The Martian Chronicles", "Dandelion Wine")
	if _, found := d.BookByFilePath(pathSolaris); !found {
		t.Error("a new book hidden by the filter is not found by file path")
	}
	if got := d.Filter(); got != "bradbury" {
		t.Errorf("Filter() = %q after adding books, want %q", got, "bradbury")
	}

	d.SetFilter("")
	checkTitles(t, "filter cleared", d.FilteredBooks(),
		"The Martian Chronicles", "Solaris", "Foundation", "Dandelion Wine", "Childhood's End")
}

func TestUpdateKeepsSortOrder(t *testing.T) {
	d := openDb(t, newLibrary(t))
	d.SetSortMode(common.FIELD_PERCENT, true)
	checkTitles(t, "before update", d.FilteredBooks(), "Dandelion Wine", "Foundation", "Childhood's End")

	// Dandelion Wine goes from 0% to 80%, past Foundation at 50%.
	d.UpdateBookInDb(pathDandelion, 80, 100, false, &common.BookRecord{})
	checkTitles(t, "after update", d.FilteredBooks(), "Foundation", "Dandelion Wine", "Childhood's End")
	if b := d.FilteredBooks()[1]; b.LineLast != 80 {
		t.Errorf("FilteredBooks position = %d, want 80", b.LineLast)
	}

	// The same holds while a filter is active.
	d.SetFilter("o") // all three books
	d.UpdateBookInDb(pathFoundation, 90, 100, false, &common.BookRecord{})
	checkTitles(t, "after update with a filter", d.FilteredBooks(),
		"Dandelion Wine", "Foundation", "Childhood's End")

	// An update that changes nothing leaves everything as it was.
	d.UpdateBookInDb(pathFoundation, 90, 100, false, &common.BookRecord{})
	checkTitles(t, "after an unchanged update", d.FilteredBooks(),
		"Dandelion Wine", "Foundation", "Childhood's End")
}

func TestCompletionVisibleWithoutReopen(t *testing.T) {
	d := openDb(t, newLibrary(t))
	d.SetSortMode(common.FIELD_COMPLETED, false)
	d.UpdateBookInDb(pathDandelion, 99, 100, false, &common.BookRecord{})

	b, _ := d.BookByFilePath(pathDandelion)
	if _, err := time.Parse(time.RFC3339, b.Completed); err != nil {
		t.Errorf("Completed = %q is not RFC 3339: %v", b.Completed, err)
	}
	// Foundation is the only book left that is not completed.
	if books := d.FilteredBooks(); books[2].Title != "Foundation" {
		t.Errorf("last by completion is %q, want Foundation", books[2].Title)
	}
}

func TestDeleteThenAddSamePath(t *testing.T) {
	dir := newLibrary(t)
	d := openDb(t, dir)
	old, _ := d.BookByFilePath(pathFoundation)

	d.DeleteBookByIndex(0)
	checkTitles(t, "after delete", d.FilteredBooks(), "Dandelion Wine", "Childhood's End")

	// Updating another book must not bring the deleted one back.
	d.UpdateBookInDb(pathDandelion, 5, 100, false, &common.BookRecord{})
	if n := countRecords(t, dir); n != 2 {
		t.Errorf("library has %d records after delete, want 2", n)
	}

	// The same file opened again is a new book: new metadata, new progress.
	addBook(d, pathFoundation, "Isaac", "Asimov", "Foundation (2nd ed.)", "sf", "", 3, 200)
	checkTitles(t, "after adding again", d.FilteredBooks(),
		"Foundation (2nd ed.)", "Dandelion Wine", "Childhood's End")
	b, found := d.BookByFilePath(pathFoundation)
	if !found {
		t.Fatal("book added again is not found by file path")
	}
	if b.LineLast != 3 || b.LineTotal != 200 || b.Title != "Foundation (2nd ed.)" {
		t.Errorf("book added again kept old data: %+v", b)
	}
	if b.Id == "" || b.Id == old.Id {
		t.Errorf("book added again has ID %q, want a new one (old %q)", b.Id, old.Id)
	}

	// Later updates go to the new record and do not create another one.
	d.UpdateBookInDb(pathFoundation, 10, 200, false, &common.BookRecord{})
	if n := countRecords(t, dir); n != 3 {
		t.Errorf("library has %d records, want 3", n)
	}
	d = openDb(t, dir)
	checkTitles(t, "after reopen", d.FilteredBooks(),
		"Foundation (2nd ed.)", "Dandelion Wine", "Childhood's End")
	if b, _ := d.BookByFilePath(pathFoundation); b.LineLast != 10 {
		t.Errorf("position after reopen = %d, want 10", b.LineLast)
	}
}

func TestDeleteWithActiveFilter(t *testing.T) {
	dir := newLibrary(t)
	d := openDb(t, dir)
	d.SetSortMode(common.FIELD_TITLE, true)
	d.SetFilter("a") // all three books
	shown := d.FilteredBooks()

	d.DeleteBookByIndex(1) // Dandelion Wine
	checkTitles(t, "after delete", d.FilteredBooks(), "Childhood's End", "Foundation")
	// A list taken before the delete is not changed under the caller.
	checkTitles(t, "list taken before delete", shown, "Childhood's End", "Dandelion Wine", "Foundation")

	if _, found := d.BookByFilePath(pathDandelion); found {
		t.Error("deleted book is still found by file path")
	}
	for _, p := range []string{pathFoundation, pathChildhood} {
		if _, found := d.BookByFilePath(p); !found {
			t.Errorf("%s is not found after deleting another book", p)
		}
	}
	if n := countRecords(t, dir); n != 2 {
		t.Errorf("library has %d records after delete, want 2", n)
	}
}

func TestReadDatabaseTwice(t *testing.T) {
	dir := newLibrary(t)
	d := openDb(t, dir)
	d.ReadDatabase()
	d.ReadDatabase()
	checkTitles(t, "read three times", d.FilteredBooks(), "Foundation", "Dandelion Wine", "Childhood's End")

	// Rereading picks up what another instance saved and drops what it
	// deleted, and keeps the filter and the sort mode.
	other := openDb(t, dir)
	other.DeleteBookByIndex(0) // Foundation
	other.UpdateBookInDb(pathDandelion, 40, 100, false, &common.BookRecord{})

	d.SetSortMode(common.FIELD_TITLE, true)
	d.SetFilter("d")
	d.ReadDatabase()
	checkTitles(t, "reread with a filter", d.FilteredBooks(), "Childhood's End", "Dandelion Wine")
	if _, found := d.BookByFilePath(pathFoundation); found {
		t.Error("a book deleted on disk is still found after rereading")
	}
	if b, _ := d.BookByFilePath(pathDandelion); b.LineLast != 40 {
		t.Errorf("position after rereading = %d, want 40", b.LineLast)
	}

	// Changes made after rereading still update one record each.
	d.UpdateBookInDb(pathDandelion, 41, 100, false, &common.BookRecord{})
	if n := countRecords(t, dir); n != 2 {
		t.Errorf("library has %d records, want 2", n)
	}
}

func TestReturnedBooksAreCopies(t *testing.T) {
	d := openDb(t, newLibrary(t))

	b, _ := d.BookByFilePath(pathFoundation)
	b.LineLast = 1
	d.FilteredBooks()[0].Title = "Changed"
	d.SetSortMode(common.FIELD_AUTHOR, false)

	checkTitles(t, "after changing returned records", d.FilteredBooks(),
		"Childhood's End", "Dandelion Wine", "Foundation")
	if b, _ := d.BookByFilePath(pathFoundation); b.LineLast != 50 {
		t.Errorf("position = %d, want 50", b.LineLast)
	}
}

func TestSortTieBreaks(t *testing.T) {
	// Same last name everywhere, so the order is decided by the first name,
	// then the title, then the sequence.
	const (
		janeAlpha1 = "/books/jane-alpha-1.fb2"
		janeAlpha2 = "/books/jane-alpha-2.fb2"
		janeBeta   = "/books/jane-beta.fb2"
		johnAlpha  = "/books/john-alpha.fb2"
	)
	// One fixed time for every book: taken from the clock, it could tick
	// between two books and make the Added modes order them by time
	// (issue #52).
	added := func() time.Time { return time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC) }
	dir := t.TempDir()
	d := openDb(t, dir)
	d.now = added
	addBook(d, johnAlpha, "John", "Doe", "Alpha", "sf", "", 0, 100)
	addBook(d, janeBeta, "Jane", "Doe", "Beta", "sf", "", 0, 100)
	addBook(d, janeAlpha2, "Jane", "Doe", "Alpha", "sf", "2", 0, 100)
	addBook(d, janeAlpha1, "Jane", "Doe", "Alpha", "sf", "1", 0, 100)

	paths := func(books []common.BookRecord) string {
		var names []string
		for _, b := range books {
			names = append(names, b.FilePath)
		}
		return strings.Join(names, " ")
	}
	ascending := strings.Join([]string{janeAlpha1, janeAlpha2, janeBeta, johnAlpha}, " ")
	descending := strings.Join([]string{johnAlpha, janeBeta, janeAlpha2, janeAlpha1}, " ")

	d = openDb(t, dir)
	if got := paths(d.FilteredBooks()); got != ascending {
		t.Errorf("default order:\n got  %s\n want %s", got, ascending)
	}

	// Every other mode falls back to the same comparison when its own field
	// is equal, which is the case for all four books here.
	for _, field := range []string{
		common.FIELD_AUTHOR, common.FIELD_GENRE, common.FIELD_PERCENT,
		common.FIELD_ADDED, common.FIELD_COMPLETED,
	} {
		d.SetSortMode(field, false)
		if got := paths(d.FilteredBooks()); got != descending {
			t.Errorf("%s descending:\n got  %s\n want %s", field, got, descending)
		}
		d.SetSortMode(field, true)
		if got := paths(d.FilteredBooks()); got != ascending {
			t.Errorf("%s ascending:\n got  %s\n want %s", field, got, ascending)
		}
	}

	// By title the two "Alpha" groups come first, ordered by author.
	d.SetSortMode(common.FIELD_TITLE, true)
	want := strings.Join([]string{janeAlpha1, janeAlpha2, johnAlpha, janeBeta}, " ")
	if got := paths(d.FilteredBooks()); got != want {
		t.Errorf("title ascending:\n got  %s\n want %s", got, want)
	}

	// By sequence the two books without one tie and are ordered by author,
	// in the direction of the sort.
	d.SetSortMode(common.FIELD_SEQUENCE, true)
	want = strings.Join([]string{janeBeta, johnAlpha, janeAlpha1, janeAlpha2}, " ")
	if got := paths(d.FilteredBooks()); got != want {
		t.Errorf("sequence ascending:\n got  %s\n want %s", got, want)
	}
	d.SetSortMode(common.FIELD_SEQUENCE, false)
	want = strings.Join([]string{janeAlpha2, janeAlpha1, johnAlpha, janeBeta}, " ")
	if got := paths(d.FilteredBooks()); got != want {
		t.Errorf("sequence descending:\n got  %s\n want %s", got, want)
	}

	// A file path is unique in the library, so this mode never ties: the
	// order follows the path alone, whatever the author is.
	const aaronLast = "/books/zz-last.fb2"
	d.now = added
	addBook(d, aaronLast, "Aaron", "Aaronson", "Aardvark", "sf", "", 0, 100)
	d = openDb(t, dir)
	d.SetSortMode(common.FIELD_FILEPATH, true)
	want = ascending + " " + aaronLast
	if got := paths(d.FilteredBooks()); got != want {
		t.Errorf("file path ascending:\n got  %s\n want %s", got, want)
	}
	d.SetSortMode(common.FIELD_FILEPATH, false)
	want = aaronLast + " " + descending
	if got := paths(d.FilteredBooks()); got != want {
		t.Errorf("file path descending:\n got  %s\n want %s", got, want)
	}
}

func TestSortEmptyListKeepsMode(t *testing.T) {
	// Changing the sort mode while nothing matches the filter must still
	// apply once books are shown again.
	d := openDb(t, newLibrary(t))
	d.SetFilter("no such book")
	d.SetSortMode(common.FIELD_TITLE, true)
	d.SetFilter("")
	checkTitles(t, "sort mode set on an empty list", d.FilteredBooks(),
		"Childhood's End", "Dandelion Wine", "Foundation")
}

func TestSetFilterUnchanged(t *testing.T) {
	d := openDb(t, newLibrary(t))
	d.SetFilter("wine")
	before := d.FilteredBooks()
	d.SetFilter("wine")
	checkTitles(t, "same filter set twice", d.FilteredBooks(), titles(before))
}

// The tests below check what happens when the disk does not cooperate
// (issue #6). File permissions do not stop a write on every platform, so the
// failures are forced with a file where a directory is needed, or a
// directory where a file is needed.

func booksDir(dir string) string {
	return filepath.Join(dir, common.DBFILE, common.DBCOLLECTION)
}

func TestCorruptRecordIsSkipped(t *testing.T) {
	dir := newLibrary(t)
	bad := filepath.Join(booksDir(dir), "corrupt.json")
	if err := os.WriteFile(bad, []byte("{ not json"), 0644); err != nil {
		t.Fatal(err)
	}
	// valid JSON of the wrong shape is damaged as well
	if err := os.WriteFile(filepath.Join(booksDir(dir), "array.json"), []byte("[1, 2]"), 0644); err != nil {
		t.Fatal(err)
	}

	d, err := InitDb(dir)
	if d == nil {
		t.Fatal("InitDb returned no library next to a corrupt record")
	}
	if n := len(d.FilteredBooks()); n != 3 {
		t.Errorf("loaded %d books next to a corrupt record, want 3", n)
	}

	// The skipped records are reported by name, on one line.
	var skipped *SkippedRecordsError
	if !errors.As(err, &skipped) {
		t.Fatalf("InitDb error = %v, want a *SkippedRecordsError", err)
	}
	if got := strings.Join(skipped.Files, " "); got != "array.json corrupt.json" {
		t.Errorf("skipped files = %q, want %q", got, "array.json corrupt.json")
	}
	msg := err.Error()
	if !strings.Contains(msg, "corrupt.json") || !strings.Contains(msg, "array.json") ||
		!strings.Contains(msg, booksDir(dir)) || strings.Contains(msg, "\n") {
		t.Errorf("message %q must name the files and their directory on one line", msg)
	}

	// The library works as usual and the damaged file is left for the user.
	if err := d.UpdateBookInDb(pathFoundation, 60, 100, false, nil); err != nil {
		t.Errorf("update next to a corrupt record: %v", err)
	}
	if err := d.DeleteBookByIndex(1); err != nil {
		t.Errorf("delete next to a corrupt record: %v", err)
	}
	if data, err := os.ReadFile(bad); err != nil || string(data) != "{ not json" {
		t.Errorf("corrupt record was changed: %q, %v", data, err)
	}

	// Rereading reports the same records again.
	if err := d.ReadDatabase(); !errors.As(err, &skipped) || len(skipped.Files) != 2 {
		t.Errorf("ReadDatabase error = %v, want a *SkippedRecordsError for 2 files", err)
	}
	checkTitles(t, "reread next to a corrupt record", d.FilteredBooks(), "Foundation", "Childhood's End")
}

func TestSkippedRecordsErrorMessage(t *testing.T) {
	one := &SkippedRecordsError{Dir: "lib", Files: []string{"a.json"}}
	if got, want := one.Error(), "skipped 1 damaged library record(s) in lib: a.json"; got != want {
		t.Errorf("message = %q, want %q", got, want)
	}

	// A long list is cut so that the message stays readable.
	var files []string
	for i := 0; i < maxSkippedNames+5; i++ {
		files = append(files, fmt.Sprintf("r%02d.json", i))
	}
	msg := (&SkippedRecordsError{Dir: "lib", Files: files}).Error()
	last := fmt.Sprintf("r%02d.json", maxSkippedNames-1)
	cut := fmt.Sprintf("r%02d.json", maxSkippedNames)
	if !strings.HasPrefix(msg, fmt.Sprintf("skipped %d damaged", len(files))) ||
		!strings.HasSuffix(msg, last+" and 5 more") || strings.Contains(msg, cut) {
		t.Errorf("message = %q, want %d names and the number of the others", msg, maxSkippedNames)
	}
}

func TestUpdateWhenLibraryCannotBeWritten(t *testing.T) {
	// The configuration directory is a file, so nothing can be created in it.
	notADir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notADir, nil, 0644); err != nil {
		t.Fatal(err)
	}

	// That is reported when the library is opened, on every platform, and the
	// library that is returned is empty but usable.
	d, err := InitDb(notADir)
	if err == nil {
		t.Error("opening a library below a file returned no error")
	}
	if d == nil {
		t.Fatal("InitDb returned no library")
	}

	err = d.UpdateBookInDb(pathFoundation, 0, 100, false, &common.BookRecord{Title: "Foundation"})
	if err == nil {
		t.Fatal("adding a book to a library that cannot be written returned no error")
	}
	if !strings.Contains(err.Error(), pathFoundation) {
		t.Errorf("error %q does not name the book", err)
	}

	// A book that was not saved is not shown either.
	if n := len(d.FilteredBooks()); n != 0 {
		t.Errorf("FilteredBooks has %d books after a failed save, want 0", n)
	}
	if _, found := d.BookByFilePath(pathFoundation); found {
		t.Error("a book that was not saved is found by file path")
	}
	if err := d.DeleteBookByIndex(0); err != nil {
		t.Errorf("delete in an empty library: %v", err)
	}

	reopened, _ := InitDb(notADir)
	if n := len(reopened.FilteredBooks()); n != 0 {
		t.Errorf("found %d books in a library that cannot be written, want 0", n)
	}
}

func TestUpdateFailureKeepsMemoryUnchanged(t *testing.T) {
	dir := newLibrary(t)
	d := openDb(t, dir)
	d.SetSortMode(common.FIELD_PERCENT, true)
	before := d.FilteredBooks()
	checkTitles(t, "before", before, "Dandelion Wine", "Foundation", "Childhood's End")
	book, _ := d.BookByFilePath(pathDandelion)

	// A record is written to a temporary file first. A directory with that
	// name makes the write fail.
	recordPath := filepath.Join(booksDir(dir), book.Id+".json")
	onDisk, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(recordPath+".tmp", 0755); err != nil {
		t.Fatal(err)
	}

	// Reaching the last line would also set the completion date.
	err = d.UpdateBookInDb(pathDandelion, 99, 100, false, &common.BookRecord{})
	if err == nil {
		t.Fatal("update that cannot be written returned no error")
	}
	if !strings.Contains(err.Error(), pathDandelion) {
		t.Errorf("error %q does not name the book", err)
	}

	if got, _ := d.BookByFilePath(pathDandelion); got != book {
		t.Errorf("record in memory changed after a failed save:\n got  %+v\n want %+v", got, book)
	}
	if got := d.FilteredBooks(); !reflect.DeepEqual(got, before) {
		t.Errorf("list changed after a failed save:\n got  %+v\n want %+v", got, before)
	}
	if data, err := os.ReadFile(recordPath); err != nil || string(data) != string(onDisk) {
		t.Errorf("record on disk changed after a failed save (error %v)", err)
	}

	// Once the disk works again the same update goes through.
	if err := os.Remove(recordPath + ".tmp"); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateBookInDb(pathDandelion, 99, 100, false, &common.BookRecord{}); err != nil {
		t.Fatalf("update after the disk recovered: %v", err)
	}
	if got, _ := openDb(t, dir).BookByFilePath(pathDandelion); got.LineLast != 99 || got.Completed == "" {
		t.Errorf("saved record = %+v, want position 99 and a completion date", got)
	}
}

func TestUpdateWithoutBookInfo(t *testing.T) {
	d := openDb(t, newLibrary(t))

	// A new book cannot be added without its details; this used to panic.
	if err := d.UpdateBookInDb("/books/new.fb2", 1, 10, false, nil); err == nil {
		t.Error("adding a book without details returned no error")
	}
	if _, found := d.BookByFilePath("/books/new.fb2"); found {
		t.Error("a book without details was added")
	}
	if n := len(d.FilteredBooks()); n != 3 {
		t.Errorf("library has %d books, want 3", n)
	}

	// A book that is in the library does not need them.
	if err := d.UpdateBookInDb(pathFoundation, 51, 100, false, nil); err != nil {
		t.Errorf("update of a known book without details: %v", err)
	}
	if b, _ := d.BookByFilePath(pathFoundation); b.LineLast != 51 {
		t.Errorf("position = %d, want 51", b.LineLast)
	}
}

func TestDeleteFailureKeepsBook(t *testing.T) {
	dir := newLibrary(t)
	d := openDb(t, dir)
	book, _ := d.BookByFilePath(pathFoundation)

	// A directory that is not empty in place of the record cannot be removed
	// the way a record is.
	recordPath := filepath.Join(booksDir(dir), book.Id+".json")
	if err := os.Remove(recordPath); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(recordPath, "sub"), 0755); err != nil {
		t.Fatal(err)
	}

	err := d.DeleteBookByIndex(0)
	if err == nil {
		t.Fatal("delete that cannot be done on disk returned no error")
	}
	if !strings.Contains(err.Error(), "Foundation") {
		t.Errorf("error %q does not name the book", err)
	}
	checkTitles(t, "after a failed delete", d.FilteredBooks(), "Foundation", "Dandelion Wine", "Childhood's End")
	if _, found := d.BookByFilePath(pathFoundation); !found {
		t.Error("a book that could not be deleted is not found by file path")
	}
}

func TestDeleteBookWhoseRecordIsGone(t *testing.T) {
	dir := newLibrary(t)
	d := openDb(t, dir)
	book, _ := d.BookByFilePath(pathFoundation)
	if err := os.Remove(filepath.Join(booksDir(dir), book.Id+".json")); err != nil {
		t.Fatal(err)
	}

	// Nothing is left to remove from disk, so the delete is done.
	if err := d.DeleteBookByIndex(0); err != nil {
		t.Errorf("delete of a book whose record is already gone: %v", err)
	}
	checkTitles(t, "after delete", d.FilteredBooks(), "Dandelion Wine", "Childhood's End")
}

func TestReadDatabaseWhenLibraryCannotBeRead(t *testing.T) {
	dir := newLibrary(t)
	d := openDb(t, dir)

	// Put a file where the directory of the records is.
	if err := os.Rename(booksDir(dir), booksDir(dir)+".moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(booksDir(dir), nil, 0644); err != nil {
		t.Fatal(err)
	}

	// Rereading fails and keeps what was loaded before.
	err := d.ReadDatabase()
	if err == nil {
		t.Fatal("ReadDatabase of a library that cannot be read returned no error")
	}
	var skipped *SkippedRecordsError
	if errors.As(err, &skipped) {
		t.Errorf("error %v is a warning about skipped records, want a failure", err)
	}
	checkTitles(t, "after a failed reread", d.FilteredBooks(), "Foundation", "Dandelion Wine", "Childhood's End")

	// Opening it reports the same failure, with an empty library.
	fresh, err := InitDb(dir)
	if err == nil {
		t.Error("InitDb of a library that cannot be read returned no error")
	}
	if fresh == nil {
		t.Fatal("InitDb returned no library")
	}
	if n := len(fresh.FilteredBooks()); n != 0 {
		t.Errorf("library that cannot be read has %d books, want 0", n)
	}
	if _, found := fresh.BookByFilePath(pathFoundation); found {
		t.Error("a book was found in a library that cannot be read")
	}
}

func TestReadDatabaseAfterLibraryIsRemoved(t *testing.T) {
	dir := newLibrary(t)
	d := openDb(t, dir)
	if err := os.RemoveAll(booksDir(dir)); err != nil {
		t.Fatal(err)
	}

	// A library that does not exist is empty, not broken.
	if err := d.ReadDatabase(); err != nil {
		t.Errorf("ReadDatabase without a library directory: %v", err)
	}
	if n := len(d.FilteredBooks()); n != 0 {
		t.Errorf("library has %d books after its directory was removed, want 0", n)
	}
	if _, found := d.BookByFilePath(pathFoundation); found {
		t.Error("a book is still found after the library was removed")
	}
}

func TestCompareHelpers(t *testing.T) {
	book := common.BookRecord{
		FirstName: "Jane", LastName: "Doe", Title: "Alpha", Sequence: "1",
		Genre: "sf", Added: "2024-01-01T00:00:00Z", LineLast: 50, LineTotal: 200,
	}
	same := book
	d := openDb(t, t.TempDir())

	// Identical books are never placed before each other, in either direction.
	if d.compareByAuthorTitleSequence(&book, &same, true) || d.compareByAuthorTitleSequence(&book, &same, false) {
		t.Error("identical books are reported as ordered")
	}
	for _, field := range []string{
		common.FIELD_AUTHOR, common.FIELD_TITLE, common.FIELD_GENRE, common.FIELD_ADDED,
		common.FIELD_COMPLETED, common.FIELD_PERCENT, common.FIELD_SEQUENCE,
		common.FIELD_FILEPATH, "unknown",
	} {
		if c := d.compareByField(&book, &same, field); c != 0 {
			t.Errorf("compareByField(%s) of identical books = %d, want 0", field, c)
		}
	}

	// Sequence and file path are compared by their own value only.
	later := book
	later.Sequence = "Zeta"
	later.FilePath = "/books/z.fb2"
	later.LastName = "Aaronson"
	early := book
	early.Sequence = "Alpha"
	early.FilePath = "/books/a.fb2"
	for _, field := range []string{common.FIELD_SEQUENCE, common.FIELD_FILEPATH} {
		if c := d.compareByField(&early, &later, field); c >= 0 {
			t.Errorf("compareByField(%s) = %d, want negative", field, c)
		}
		if c := d.compareByField(&later, &early, field); c <= 0 {
			t.Errorf("compareByField(%s) reversed = %d, want positive", field, c)
		}
	}

	// Sorting by author has no field of its own, even for different authors.
	other := book
	other.LastName = "Smith"
	if c := d.compareByField(&book, &other, common.FIELD_AUTHOR); c != 0 {
		t.Errorf("compareByField(author) = %d, want 0", c)
	}

	if got := percentRead(&book); got != 25 {
		t.Errorf("percentRead = %d, want 25", got)
	}
	unread := common.BookRecord{LineLast: 10}
	if got := percentRead(&unread); got != 0 {
		t.Errorf("percentRead with no total = %d, want 0", got)
	}
	if c := d.compareByField(&unread, &book, common.FIELD_PERCENT); c >= 0 {
		t.Errorf("compareByField(percent) of 0%% and 25%% = %d, want negative", c)
	}
}

func TestRecordWithoutIDIsSkipped(t *testing.T) {
	dir := newLibrary(t)
	booksDir := filepath.Join(dir, common.DBFILE, common.DBCOLLECTION)
	for name, content := range map[string]string{
		"empty-object.json": "{}",
		"no-id.json":        "{\"FilePath\": \"/books/no-id.fb2\", \"Title\": \"No ID\"}",
	} {
		if err := os.WriteFile(filepath.Join(booksDir, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	d, err := InitDb(dir)

	var skipped *SkippedRecordsError
	if !errors.As(err, &skipped) {
		t.Fatalf("InitDb error = %v, want a SkippedRecordsError", err)
	}
	if got := strings.Join(skipped.Files, " "); got != "empty-object.json no-id.json" {
		t.Errorf("skipped files = %q, want the two records without an ID", got)
	}
	checkTitles(t, "books next to records without an ID", d.FilteredBooks(),
		"Foundation", "Dandelion Wine", "Childhood's End")
	if _, found := d.BookByFilePath("/books/no-id.fb2"); found {
		t.Error("a record without an ID is in the library")
	}
}

func TestLibraryDirectoryMissingOrBlocked(t *testing.T) {
	base := t.TempDir()
	file := filepath.Join(base, "file")
	if err := os.WriteFile(file, nil, 0644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		dir     string
		wantErr bool
	}{
		{"nothing there yet", filepath.Join(base, "new"), false},
		{"nothing there yet, several levels down", filepath.Join(base, "a", "b", "c"), false},
		{"the configuration directory is a file", file, true},
		{"a parent of the configuration directory is a file", filepath.Join(file, "conf"), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, err := InitDb(tt.dir)
			if (err != nil) != tt.wantErr {
				t.Errorf("InitDb error = %v, want an error: %v", err, tt.wantErr)
			}
			if d == nil || len(d.FilteredBooks()) != 0 {
				t.Error("want an empty library in every case")
			}
		})
	}

	// The books directory itself is a file.
	conf := filepath.Join(base, "conf")
	if err := os.MkdirAll(filepath.Join(conf, common.DBFILE), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(conf, common.DBFILE, common.DBCOLLECTION), nil, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := InitDb(conf); err == nil {
		t.Error("a file in place of the books directory returned no error")
	}
}

// A book that is at its last line when its record is created is completed
// (issue #70): Completed used to be set only when an existing record was
// updated.
func TestNewBookAtTheLastLineIsCompleted(t *testing.T) {
	dir := t.TempDir()
	d := openDb(t, dir)
	addBook(d, pathFoundation, "Isaac", "Asimov", "Foundation", "sf", "", 99, 100)
	addBook(d, pathDandelion, "Ray", "Bradbury", "Dandelion Wine", "prose", "", 98, 100)
	addBook(d, pathChildhood, "Arthur", "Clarke", "Childhood's End", "sf", "", 0, 1)

	for _, lib := range []*FileDb{d, openDb(t, dir)} {
		b, _ := lib.BookByFilePath(pathFoundation)
		if _, err := time.Parse(time.RFC3339, b.Completed); err != nil {
			t.Errorf("new book at its last line: Completed = %q is not RFC 3339: %v", b.Completed, err)
		}
		if b.Completed != b.Added {
			t.Errorf("Completed = %q, Added = %q; want the same time, both are now", b.Completed, b.Added)
		}
		if b, _ := lib.BookByFilePath(pathDandelion); b.Completed != "" {
			t.Errorf("new book at the line before the last: Completed = %q, want it empty", b.Completed)
		}
		if b, _ := lib.BookByFilePath(pathChildhood); b.Completed == "" {
			t.Error("new book of one line: Completed is empty")
		}
	}
}

// writeRecord puts a record file into the library, as an earlier version of
// the program left it.
func writeRecord(t *testing.T, dir string, b common.BookRecord) {
	t.Helper()
	if err := (&jsonStore{dir: booksDir(dir)}).write(b.Id, &b); err != nil {
		t.Fatal(err)
	}
}

// A record that is at its last line without a completion time - saved by a
// version that did not set it for a new record - gets the time the next time
// the book is saved, although its position has not changed (issue #70).
func TestUnchangedPositionAtTheLastLineIsCompleted(t *testing.T) {
	dir := t.TempDir()
	old := common.BookRecord{
		Id: "00000000-0000-4000-8000-000000000001", FilePath: pathFoundation, Title: "Foundation",
		Added: "2020-01-02T03:04:05Z", LineLast: 99, LineTotal: 100,
	}
	writeRecord(t, dir, old)

	d := openDb(t, dir)
	if err := d.UpdateBookInDb(pathFoundation, 99, 100, false, &common.BookRecord{}); err != nil {
		t.Fatalf("UpdateBookInDb: %v", err)
	}

	for _, lib := range []*FileDb{d, openDb(t, dir)} {
		b, _ := lib.BookByFilePath(pathFoundation)
		if _, err := time.Parse(time.RFC3339, b.Completed); err != nil {
			t.Fatalf("Completed = %q is not RFC 3339: %v", b.Completed, err)
		}
		want := old
		want.Completed = b.Completed
		if b != want {
			t.Errorf("record = %+v, want only Completed set: %+v", b, want)
		}
	}
}

// Once set, the completion time is never changed: not by saving the same
// position again, not by reading the book again, and not by a new length.
func TestCompletedIsNeverChanged(t *testing.T) {
	const completed = "2020-06-06T10:00:00Z"
	dir := t.TempDir()
	writeRecord(t, dir, common.BookRecord{
		Id: "00000000-0000-4000-8000-000000000001", FilePath: pathFoundation, Title: "Foundation",
		Added: "2020-01-02T03:04:05Z", Completed: completed, LineLast: 99, LineTotal: 100,
	})
	recordPath := filepath.Join(booksDir(dir), "00000000-0000-4000-8000-000000000001.json")
	onDisk, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatal(err)
	}

	d := openDb(t, dir)
	// the same position: nothing to save, the file is not written again
	if err := d.UpdateBookInDb(pathFoundation, 99, 100, false, &common.BookRecord{}); err != nil {
		t.Fatalf("UpdateBookInDb: %v", err)
	}
	if data, err := os.ReadFile(recordPath); err != nil || string(data) != string(onDisk) {
		t.Errorf("the record file changed although nothing did (error %v):\n%s", err, data)
	}

	for _, step := range []struct{ pos, length int }{
		{0, 100}, {99, 100}, {40, 80}, {79, 80}, {79, 80}, {10, 80},
	} {
		if err := d.UpdateBookInDb(pathFoundation, step.pos, step.length, false, &common.BookRecord{}); err != nil {
			t.Fatalf("UpdateBookInDb(%d, %d): %v", step.pos, step.length, err)
		}
		for _, lib := range []*FileDb{d, openDb(t, dir)} {
			b, _ := lib.BookByFilePath(pathFoundation)
			if b.Completed != completed || b.LineLast != step.pos || b.LineTotal != step.length {
				t.Fatalf("at %d/%d: record is at %d/%d with Completed = %q, want it kept as %q",
					step.pos, step.length, b.LineLast, b.LineTotal, b.Completed, completed)
			}
		}
	}
}

// A book that is not at its last line is not completed by being saved, new
// or not.
func TestUnfinishedBookIsNotCompleted(t *testing.T) {
	dir := t.TempDir()
	d := openDb(t, dir)
	addBook(d, pathFoundation, "Isaac", "Asimov", "Foundation", "sf", "", 0, 100)
	for _, pos := range []int{0, 50, 98, 98} {
		if err := d.UpdateBookInDb(pathFoundation, pos, 100, false, &common.BookRecord{}); err != nil {
			t.Fatal(err)
		}
		if b, _ := openDb(t, dir).BookByFilePath(pathFoundation); b.Completed != "" {
			t.Fatalf("at line %d of 100: Completed = %q, want it empty", pos+1, b.Completed)
		}
	}
}

// The sort key of the "Done" column is the number the column shows
// (common.PercentRead): the line is counted from 1, as in the reader's title.
func TestPercentReadIsTheNumberOfTheDoneColumn(t *testing.T) {
	for _, tt := range []struct{ line, total, want int }{
		{31, 63, 50}, {62, 63, 100}, {61, 63, 98}, {0, 63, 1}, {0, 0, 0}, {10, 0, 0}, {0, 1, 100},
	} {
		b := common.BookRecord{LineLast: tt.line, LineTotal: tt.total}
		if got := percentRead(&b); got != tt.want {
			t.Errorf("percentRead(line %d of %d) = %d, want %d", tt.line, tt.total, got, tt.want)
		}
		if got := common.PercentRead(tt.line, tt.total); got != tt.want {
			t.Errorf("common.PercentRead(%d, %d) = %d, want %d", tt.line, tt.total, got, tt.want)
		}
	}

	// a finished book sorts after one that is at the line before the last
	dir := t.TempDir()
	d := openDb(t, dir)
	addBook(d, pathFoundation, "Isaac", "Asimov", "Foundation", "sf", "", 62, 63)
	addBook(d, pathDandelion, "Ray", "Bradbury", "Dandelion Wine", "prose", "", 61, 63)
	addBook(d, pathChildhood, "Arthur", "Clarke", "Childhood's End", "sf", "", 0, 63)
	d.SetSortMode(common.FIELD_PERCENT, true)
	checkTitles(t, "by percent", d.FilteredBooks(), "Childhood's End", "Dandelion Wine", "Foundation")
}

// A save that fails names the book and the library, not the temporary file
// the record is written to first (issue #70).
func TestFailedSaveDoesNotNameTheTemporaryFile(t *testing.T) {
	dir := newLibrary(t)
	d := openDb(t, dir)
	book, _ := d.BookByFilePath(pathDandelion)

	// A directory in the place of the temporary file makes the write fail.
	tmpPath := filepath.Join(booksDir(dir), book.Id+".json.tmp")
	if err := os.Mkdir(tmpPath, 0755); err != nil {
		t.Fatal(err)
	}

	err := d.UpdateBookInDb(pathDandelion, 40, 100, false, &common.BookRecord{})
	if err == nil {
		t.Fatal("update that cannot be written returned no error")
	}
	msg := err.Error()
	if strings.Contains(msg, ".tmp") || strings.Contains(msg, book.Id) {
		t.Errorf("error %q names the temporary file or the record ID", msg)
	}
	if want := "cannot save the progress of " + pathDandelion + ": cannot write to " + booksDir(dir) + ": "; !strings.HasPrefix(msg, want) {
		t.Errorf("error = %q, want it to begin with %q", msg, want)
	}
	if strings.Contains(msg, "\n") {
		t.Errorf("error %q is more than one line", msg)
	}
}

// The same for the last step of a write, putting the temporary file in the
// place of the record, and the reason stays in the chain of the error.
func TestStoreWriteErrorNamesTheDirectory(t *testing.T) {
	s := &jsonStore{dir: filepath.Join(t.TempDir(), "books")}
	// A directory that is not empty in the place of the record: the
	// temporary file is written but cannot replace it.
	if err := os.MkdirAll(filepath.Join(s.dir, "id.json", "in the way"), 0755); err != nil {
		t.Fatal(err)
	}

	err := s.write("id", struct{}{})
	if err == nil {
		t.Fatal("write over a directory returned no error")
	}
	msg := err.Error()
	if strings.Contains(msg, ".tmp") || strings.Contains(msg, "id.json") || strings.Contains(msg, "rename") {
		t.Errorf("error %q names the files or the system call of the write", msg)
	}
	if want := "cannot write to " + s.dir + ": "; !strings.HasPrefix(msg, want) {
		t.Errorf("error = %q, want it to begin with %q", msg, want)
	}

	var pathErr *os.PathError
	var linkErr *os.LinkError
	if errors.As(err, &pathErr) || errors.As(err, &linkErr) {
		t.Errorf("error %q still carries the path of the temporary file", msg)
	}
	if errors.Unwrap(err) == nil {
		t.Errorf("error %q has no reason in its chain", msg)
	}
	// the temporary file is not left behind (issue #37)
	if _, statErr := os.Lstat(filepath.Join(s.dir, "id.json.tmp")); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("the temporary file is still there after the failed write: %v", statErr)
	}
}

// Added and Completed are saved in UTC, whatever the local zone is (issue
// #119): a time with the local offset sorts by the clock on the wall.
func TestTimesAreSavedInUTC(t *testing.T) {
	dir := t.TempDir()
	d := openDb(t, dir)
	west := time.FixedZone("UTC-7", -7*60*60)
	d.now = func() time.Time { return time.Date(2026, 11, 30, 18, 14, 45, 0, west) }
	addBook(d, pathFoundation, "Isaac", "Asimov", "Foundation", "sf", "", 99, 100)

	const want = "2026-12-01T01:14:45Z"
	for _, lib := range []*FileDb{d, openDb(t, dir)} {
		b, _ := lib.BookByFilePath(pathFoundation)
		if b.Added != want || b.Completed != want {
			t.Errorf("Added = %q, Completed = %q; want both %q", b.Added, b.Completed, want)
		}
	}
}

// The Added and Completed columns are sorted by when the times were, not by
// their text, so records saved with a zone offset by earlier versions are in
// their right place (issue #119).
func TestSortByTimeNotText(t *testing.T) {
	dir := t.TempDir()
	for i, r := range []struct{ title, added, completed string }{
		// 2026-12-01 01:00 UTC; not completed
		{"Alpha", "2026-11-30T18:00:00-07:00", ""},
		// 2026-11-30 18:00 UTC; 2026-12-02 00:00 UTC
		{"Beta", "2026-11-30T20:00:00+02:00", "2026-12-02T09:00:00+09:00"},
		// 2026-11-30 23:00 UTC; 2026-12-02 01:00 UTC
		{"Gamma", "2026-11-30T23:00:00Z", "2026-12-01T20:00:00-05:00"},
		// a time that cannot be read; not completed
		{"Delta", "not a time", ""},
	} {
		writeRecord(t, dir, common.BookRecord{
			Id:       fmt.Sprintf("00000000-0000-4000-8000-00000000000%d", i),
			FilePath: "/books/" + r.title + ".fb2", Title: r.title, LastName: r.title,
			Added: r.added, Completed: r.completed, LineTotal: 100,
		})
	}
	d := openDb(t, dir)

	tests := []struct {
		field string
		asc   bool
		want  []string
	}{
		{common.FIELD_ADDED, true, []string{"Delta", "Beta", "Gamma", "Alpha"}},
		{common.FIELD_ADDED, false, []string{"Alpha", "Gamma", "Beta", "Delta"}},
		// the two books that are not completed tie and are in author order
		{common.FIELD_COMPLETED, true, []string{"Alpha", "Delta", "Beta", "Gamma"}},
		{common.FIELD_COMPLETED, false, []string{"Gamma", "Beta", "Delta", "Alpha"}},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s ascending %v", tt.field, tt.asc), func(t *testing.T) {
			d.SetSortMode(tt.field, tt.asc)
			checkTitles(t, "sorted", d.FilteredBooks(), tt.want...)
		})
	}
}

func TestCompareTimes(t *testing.T) {
	tests := []struct {
		name, t1, t2 string
		want         int
	}{
		{"earlier in UTC", "2026-11-30T23:00:00Z", "2026-12-01T00:00:00Z", -1},
		{"later by the clock, earlier in fact", "2026-11-30T20:00:00+02:00", "2026-11-30T18:00:00-07:00", -1},
		{"the same moment in two zones", "2026-12-01T01:00:00Z", "2026-11-30T18:00:00-07:00", 0},
		{"a time after an empty one", "2026-12-01T01:00:00Z", "", 1},
		{"an empty one before a time", "", "2026-12-01T01:00:00Z", -1},
		{"a time after one that cannot be read", "2026-12-01T01:00:00Z", "yesterday", 1},
		{"one that cannot be read before a time", "yesterday", "2026-12-01T01:00:00Z", -1},
		{"two that cannot be read, as text", "today", "yesterday", -1},
		{"empty before one that cannot be read", "", "yesterday", -1},
		{"two empty", "", "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := compareTimes(tt.t1, tt.t2); got != tt.want {
				t.Errorf("compareTimes(%q, %q) = %d, want %d", tt.t1, tt.t2, got, tt.want)
			}
		})
	}
}

// Sorting by a text column does not depend on letter case and puts the
// letters of every script in the order a reader expects, not in the order of
// their bytes (issue #37).
func TestSortIgnoresCaseAndScript(t *testing.T) {
	// in the root order of Unicode: Latin before Cyrillic, É with E
	words := []string{"apple", "Banana", "cherry", "Éclair", "zebra", "банан", "Яблоко"}

	dir := t.TempDir()
	// added in reverse, so the order of loading is not the answer
	for i := len(words) - 1; i >= 0; i-- {
		w := words[i]
		writeRecord(t, dir, common.BookRecord{
			Id:       fmt.Sprintf("00000000-0000-4000-8000-%012d", len(words)-i),
			FilePath: "/books/" + w + ".fb2", Title: w, LastName: w, FirstName: w,
			Genre: w, Sequence: w, Added: "2020-01-01T00:00:00Z", LineTotal: 100,
		})
	}
	d := openDb(t, dir)

	reversed := slices.Clone(words)
	slices.Reverse(reversed)
	for _, field := range []string{
		common.FIELD_AUTHOR, common.FIELD_TITLE, common.FIELD_GENRE,
		common.FIELD_SEQUENCE, common.FIELD_FILEPATH,
	} {
		t.Run(field, func(t *testing.T) {
			d.SetSortMode(field, true)
			checkTitles(t, "ascending", d.FilteredBooks(), words...)
			d.SetSortMode(field, false)
			checkTitles(t, "descending", d.FilteredBooks(), reversed...)
		})
	}
}

// Books that are equal in the sorted column, letter case aside, are in the
// default order, by author. Books that differ in nothing but letter case are
// ordered by their bytes, capitals first, whatever order they were loaded
// in (issue #37).
func TestSortTiesThatDifferInCase(t *testing.T) {
	tests := []struct {
		name  string
		books []common.BookRecord
		field string
		asc   bool
		want  []string
	}{
		{
			name: "same title in another case, by author",
			books: []common.BookRecord{
				{Title: "same", LastName: "Beta"},
				{Title: "Same", LastName: "Alpha"},
			},
			field: common.FIELD_TITLE, asc: true,
			want: []string{"Same", "same"},
		},
		{
			name: "same title in another case, by author, descending",
			books: []common.BookRecord{
				{Title: "same", LastName: "Alpha"},
				{Title: "Same", LastName: "Beta"},
			},
			field: common.FIELD_TITLE, asc: false,
			want: []string{"Same", "same"},
		},
		{
			name: "books that differ in case only",
			books: []common.BookRecord{
				{Title: "book", LastName: "doe"},
				{Title: "Book", LastName: "Doe"},
			},
			field: common.FIELD_AUTHOR, asc: true,
			want: []string{"Book", "book"},
		},
		{
			name: "books that differ in case only, descending",
			books: []common.BookRecord{
				{Title: "Book", LastName: "Doe"},
				{Title: "book", LastName: "doe"},
			},
			field: common.FIELD_AUTHOR, asc: false,
			want: []string{"book", "Book"},
		},
		{
			name: "books that differ in case only, by title",
			books: []common.BookRecord{
				{Title: "book", LastName: "doe"},
				{Title: "Book", LastName: "Doe"},
			},
			field: common.FIELD_TITLE, asc: true,
			want: []string{"Book", "book"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			// the first book is loaded first
			for i, b := range tt.books {
				b.Id = fmt.Sprintf("00000000-0000-4000-8000-%012d", i)
				b.FilePath = fmt.Sprintf("/books/%d.fb2", i)
				writeRecord(t, dir, b)
			}
			d := openDb(t, dir)
			d.SetSortMode(tt.field, tt.asc)
			checkTitles(t, "sorted", d.FilteredBooks(), tt.want...)
		})
	}
}

// addToSeries adds a book of the author Jane Doe to the series name with
// the number number.
func addToSeries(d *FileDb, filePath, title, name, number string) {
	d.UpdateBookInDb(filePath, 0, 100, false, &common.BookRecord{
		FirstName: "Jane", LastName: "Doe", Title: title,
		Sequence: name, SequenceNumber: number,
	})

}

// The Sequence column is sorted by the name of the series and then by the
// number of the book in it, by its value: 2 before 10 (#36). A book of the
// series without a number, such as one whose record was written before the
// number was kept, comes before the numbered ones; a number that is not a
// decimal number comes after them.
func TestSortBySequenceNumber(t *testing.T) {
	dir := t.TempDir()
	d := openDb(t, dir)
	addToSeries(d, "/books/f10.fb2", "Ten", "Foundation", "10")
	addToSeries(d, "/books/f2.fb2", "Two", "Foundation", "2")
	addToSeries(d, "/books/f1-5.fb2", "One and a Half", "Foundation", "1.5")
	addToSeries(d, "/books/f-roman.fb2", "Roman", "Foundation", "II")
	addToSeries(d, "/books/a3.fb2", "Another", "Alpha", "3")
	addToSeries(d, "/books/none.fb2", "No Series", "", "")
	// a record as an earlier version wrote it, without the field at all
	writeRecord(t, dir, common.BookRecord{
		Id: "old-record", FilePath: "/books/old.fb2", Added: "2020-01-01T00:00:00Z",
		LineTotal: 100, LastName: "Doe", FirstName: "Jane", Title: "Old", Sequence: "Foundation",
	})
	data, err := os.ReadFile(filepath.Join(booksDir(dir), "old-record.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "SequenceNumber") {
		t.Fatalf("the old record has the field of the number:\n%s", data)
	}

	d = openDb(t, dir)
	if n := len(d.FilteredBooks()); n != 7 {
		t.Fatalf("the library lists %d books, want 7 (the old record too)", n)
	}
	ascending := []string{"No Series", "Another", "Old", "One and a Half", "Two", "Ten", "Roman"}
	d.SetSortMode(common.FIELD_SEQUENCE, true)
	checkTitles(t, "sequence ascending", d.FilteredBooks(), ascending...)
	d.SetSortMode(common.FIELD_SEQUENCE, false)
	descending := slices.Clone(ascending)
	slices.Reverse(descending)
	checkTitles(t, "sequence descending", d.FilteredBooks(), descending...)

	// The default order breaks a tie of author, title and series by the
	// number, by its value too.
	tie := openDb(t, t.TempDir())
	addToSeries(tie, "/books/b.fb2", "Same", "Series", "10")
	addToSeries(tie, "/books/c.fb2", "Same", "Series", "2")
	addToSeries(tie, "/books/a.fb2", "Same", "Series", "")
	got := []string{}
	for _, b := range tie.FilteredBooks() {
		got = append(got, b.SequenceNumber)
	}
	if want := []string{"", "2", "10"}; !slices.Equal(got, want) {
		t.Errorf("default order of the numbers = %q, want %q", got, want)
	}
}

func TestCompareSequenceNumbers(t *testing.T) {
	tests := []struct {
		n1, n2 string
		want   int // the sign only
	}{
		{"", "", 0},
		{"2", "2", 0},
		{"2", "10", -1},
		{"10", "2", 1},
		{"9.99", "10", -1},
		{"1.5", "2", -1},
		{"1", "1.5", -1},
		{"1.25", "1.5", -1},
		{"1.5", "1.55", -1},
		{"0", "1", -1},
		// the same value written another way
		{"2", "2.0", 0},
		{"02", "2", 0},
		{"1.50", "1.5", 0},
		{"0", "00.0", 0},
		// longer than any integer type
		{"99", "123456789012345678901234567890", -1},
		{"123456789012345678901234567891", "123456789012345678901234567890", 1},
		// no number first, then numbers, then what is not a decimal number,
		// compared as text
		{"", "0", -1},
		{"1000", "II", -1},
		{"", "II", -1},
		{"2.2.1", "II", -1},
		{"II", "2.2.1", 1},
		{"5", "2.2.1", -1},
		{"1", "1.", -1},
		{"1", ".5", -1},
		{"1", "-1", -1},
		{"1", "1 000", -1},
	}
	sign := func(c int) int {
		switch {
		case c < 0:
			return -1
		case c > 0:
			return 1
		}
		return 0
	}
	for _, test := range tests {
		t.Run(test.n1+" vs "+test.n2, func(t *testing.T) {
			if got := sign(compareSequenceNumbers(test.n1, test.n2)); got != test.want {
				t.Errorf("compareSequenceNumbers(%q, %q) = %d, want %d", test.n1, test.n2, got, test.want)
			}
			if got := sign(compareSequenceNumbers(test.n2, test.n1)); got != -test.want {
				t.Errorf("compareSequenceNumbers(%q, %q) = %d, want %d", test.n2, test.n1, got, -test.want)
			}
		})
	}
}

// The filter looks in the series as the Sequence column shows it, with its
// number (#36).
func TestFilterBySequenceNumber(t *testing.T) {
	d := openDb(t, t.TempDir())
	// no digit in the paths, which the filter looks in too
	addToSeries(d, "/books/two.epub", "Two", "Foundation", "2")
	addToSeries(d, "/books/twelve.epub", "Twelve", "Foundation", "12")
	addToSeries(d, "/books/three.epub", "Three", "Foundation", "3")
	addToSeries(d, "/books/plain.epub", "Plain", "Foundation", "")

	tests := []struct {
		filter string
		want   []string
	}{
		{"foundation #2", []string{"Two"}},
		{"#2", []string{"Two"}},
		{"#1", []string{"Twelve"}},
		{"2", []string{"Twelve", "Two"}},
		{"#", []string{"Three", "Twelve", "Two"}},
		{"foundation", []string{"Plain", "Three", "Twelve", "Two"}},
	}
	for _, test := range tests {
		d.SetFilter(test.filter)
		checkTitles(t, "filter "+test.filter, d.FilteredBooks(), test.want...)
	}
}

// A record that is in the library takes the number of the book in its series
// when the book is saved again: a record written before the number was kept
// gets it when its book is next opened (#36). Only the number is taken, and
// only for the series the record has.
func TestUpdateGivesARecordItsNumber(t *testing.T) {
	const path = "/books/f2.fb2"
	tests := []struct {
		name       string
		info       *common.BookRecord
		wantNumber string
	}{
		{"the number of its series", &common.BookRecord{Sequence: "Foundation", SequenceNumber: "2"}, "2"},
		{"no details", nil, ""},
		{"another series", &common.BookRecord{Sequence: "Empire", SequenceNumber: "2"}, ""},
		{"no number", &common.BookRecord{Sequence: "Foundation"}, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			d := openDb(t, dir)
			addToSeries(d, path, "Two", "Foundation", "")

			// the same position: only the number can make it save the record
			if err := d.UpdateBookInDb(path, 0, 100, false, test.info); err != nil {
				t.Fatal(err)
			}
			b, _ := openDb(t, dir).BookByFilePath(path)
			if b.Sequence != "Foundation" || b.SequenceNumber != test.wantNumber {
				t.Errorf("saved series = %q, number %q; want %q, %q", b.Sequence, b.SequenceNumber, "Foundation", test.wantNumber)
			}
			if b, _ := d.BookByFilePath(path); b.SequenceNumber != test.wantNumber {
				t.Errorf("number in memory = %q, want %q", b.SequenceNumber, test.wantNumber)
			}
		})
	}

	// A number that is already there is not written again.
	dir := t.TempDir()
	d := openDb(t, dir)
	addToSeries(d, path, "Two", "Foundation", "2")
	b, _ := d.BookByFilePath(path)
	record := filepath.Join(booksDir(dir), b.Id+".json")
	if err := os.Remove(record); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateBookInDb(path, 0, 100, false, &common.BookRecord{Sequence: "Foundation", SequenceNumber: "2"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(record); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the record was written again for the same number: %v", err)
	}
}

// Books lists every record, also those the filter hides, and hands out
// copies.
func TestBooksIgnoresTheFilter(t *testing.T) {
	d := openDb(t, newLibrary(t))
	d.SetFilter("bradbury")
	checkTitles(t, "filtered", d.FilteredBooks(), "Dandelion Wine")

	// the order of the records read from disk is that of their file names
	books := d.Books()
	got := strings.Split(titles(books), " | ")
	slices.Sort(got)
	if want := []string{"Childhood's End", "Dandelion Wine", "Foundation"}; !slices.Equal(got, want) {
		t.Errorf("all books = %q, want %q", got, want)
	}

	for i := range books {
		books[i].Title = "changed"
	}
	if got, _ := d.BookByFilePath(pathFoundation); got.Title != "Foundation" {
		t.Errorf("a change to the result of Books changed the library: %q", got.Title)
	}
	if got := openDb(t, t.TempDir()).Books(); len(got) != 0 {
		t.Errorf("an empty library has books: %+v", got)
	}
}

// MergeBooks with one path moves a record to another path, on disk and in
// memory, and keeps the rest of it.
func TestMergeBooksMovesOneRecord(t *testing.T) {
	const newPath = "/library/a/foundation.fb2"
	dir := newLibrary(t)
	d := openDb(t, dir)
	d.SetSortMode(common.FIELD_FILEPATH, true)
	checkTitles(t, "before", d.FilteredBooks(), "Foundation", "Dandelion Wine", "Childhood's End")
	before, _ := d.BookByFilePath(pathFoundation)

	if err := d.MergeBooks([]string{pathFoundation}, newPath); err != nil {
		t.Fatalf("MergeBooks: %v", err)
	}

	want := before
	want.FilePath = newPath
	for _, lib := range []struct {
		name string
		d    *FileDb
	}{{"in memory", d}, {"on disk", openDb(t, dir)}} {
		if _, found := lib.d.BookByFilePath(pathFoundation); found {
			t.Errorf("%s: the old path still has a record", lib.name)
		}
		if got, found := lib.d.BookByFilePath(newPath); !found || got != want {
			t.Errorf("%s: record = %+v, want %+v", lib.name, got, want)
		}
		if n := len(lib.d.Books()); n != 3 {
			t.Errorf("%s: %d books, want 3", lib.name, n)
		}
	}
	// "/library" sorts after "/books"
	checkTitles(t, "after", d.FilteredBooks(), "Dandelion Wine", "Childhood's End", "Foundation")

	// a later update goes to the record under its new path
	if err := d.UpdateBookInDb(newPath, 60, 100, false, nil); err != nil {
		t.Fatalf("UpdateBookInDb: %v", err)
	}
	if got, _ := openDb(t, dir).BookByFilePath(newPath); got.LineLast != 60 || got.Id != before.Id {
		t.Errorf("record after the update = %+v, want line 60 and ID %s", got, before.Id)
	}
}

// A record that cannot be written keeps its old path, in memory and on
// disk.
func TestMoveFailureKeepsMemoryUnchanged(t *testing.T) {
	const newPath = "/library/foundation.fb2"
	dir := newLibrary(t)
	d := openDb(t, dir)
	book, _ := d.BookByFilePath(pathFoundation)
	recordPath := filepath.Join(booksDir(dir), book.Id+".json")
	if err := os.Mkdir(recordPath+".tmp", 0755); err != nil {
		t.Fatal(err)
	}

	err := d.MergeBooks([]string{pathFoundation}, newPath)
	if err == nil || !strings.Contains(err.Error(), newPath) {
		t.Fatalf("error = %v, want one that names %s", err, newPath)
	}
	for _, lib := range []struct {
		name string
		d    *FileDb
	}{{"in memory", d}, {"on disk", openDb(t, dir)}} {
		if got, found := lib.d.BookByFilePath(pathFoundation); !found || got != book {
			t.Errorf("%s: record under the old path = %+v, want %+v", lib.name, got, book)
		}
		if _, found := lib.d.BookByFilePath(newPath); found {
			t.Errorf("%s: the new path has a record", lib.name)
		}
	}
}

// putRecords writes records as they are, IDs included, to a new library and
// returns its directory.
func putRecords(t *testing.T, records ...common.BookRecord) string {
	t.Helper()
	dir := t.TempDir()
	store := &jsonStore{dir: booksDir(dir)}
	for _, r := range records {
		if err := store.write(r.Id, &r); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// MergeBooks makes one record of several of one book: the furthest
// progress, the earliest Added, any Completed, and the series of whichever
// has it (#42).
func TestMergeBooks(t *testing.T) {
	const (
		oldA, oldB, canonical = "books/a.fb2", "/bin/./books/a.fb2", "/bin/books/a.fb2"
		other                 = "/books/other.fb2"
	)
	// a is at line 30 of 100, b at line 20 of 50, which is further on
	a := common.BookRecord{
		Id: "a", FilePath: oldA, Title: "A", LineLast: 30, LineTotal: 100,
		Added: "2020-05-01T10:00:00Z", Sequence: "Saga", SequenceNumber: "3",
	}
	b := common.BookRecord{
		Id: "b", FilePath: oldB, Title: "B", LineLast: 20, LineTotal: 50,
		Added: "2021-01-01T10:00:00Z", Completed: "", Sequence: "Saga",
	}
	c := common.BookRecord{
		Id: "c", FilePath: canonical, Title: "C", LineLast: 1, LineTotal: 50,
		Added: "not a time", Completed: "2022-02-02T10:00:00Z",
	}
	o := common.BookRecord{Id: "o", FilePath: other, Title: "Other", LineLast: 5, LineTotal: 10}

	tests := []struct {
		name    string
		records []common.BookRecord
		paths   []string
		newPath string
		want    common.BookRecord
	}{
		{
			"two old records to a new path", []common.BookRecord{a, b, o}, []string{oldA, oldB}, canonical,
			common.BookRecord{
				Id: "b", FilePath: canonical, Title: "B", LineLast: 20, LineTotal: 50,
				Added: a.Added, Sequence: "Saga", SequenceNumber: "3",
			},
		},
		{
			"into the record under the new path", []common.BookRecord{a, b, c, o}, []string{oldA, oldB, canonical}, canonical,
			common.BookRecord{
				Id: "c", FilePath: canonical, Title: "B", LineLast: 20, LineTotal: 50,
				Added: a.Added, Completed: c.Completed, Sequence: "Saga", SequenceNumber: "3",
			},
		},
		{
			// b has the series without a number and comes first
			"the series with its number", []common.BookRecord{a, b, o}, []string{oldB, oldA}, canonical,
			common.BookRecord{
				Id: "b", FilePath: canonical, Title: "B", LineLast: 20, LineTotal: 50,
				Added: a.Added, Sequence: "Saga", SequenceNumber: "3",
			},
		},
		{
			"one record is moved", []common.BookRecord{a, o}, []string{oldA}, canonical,
			func() common.BookRecord { r := a; r.FilePath = canonical; return r }(),
		},
		{
			"an Added that cannot be read loses", []common.BookRecord{b, c, o}, []string{oldB, canonical}, canonical,
			common.BookRecord{
				Id: "c", FilePath: canonical, Title: "B", LineLast: 20, LineTotal: 50,
				Added: b.Added, Completed: c.Completed, Sequence: "Saga",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := putRecords(t, tt.records...)
			d := openDb(t, dir)
			if err := d.MergeBooks(tt.paths, tt.newPath); err != nil {
				t.Fatalf("MergeBooks: %v", err)
			}
			for _, lib := range []struct {
				name string
				d    *FileDb
			}{{"in memory", d}, {"on disk", openDb(t, dir)}} {
				books := lib.d.Books()
				if len(books) != 2 {
					t.Errorf("%s: %d records, want the merged one and the other book: %+v", lib.name, len(books), books)
				}
				if got, _ := lib.d.BookByFilePath(tt.newPath); got != tt.want {
					t.Errorf("%s: merged record\n got  %+v\n want %+v", lib.name, got, tt.want)
				}
				if got, _ := lib.d.BookByFilePath(other); got != o {
					t.Errorf("%s: the other book changed: %+v", lib.name, got)
				}
			}
		})
	}
}

// MergeBooks refuses records that are not there and a new path that has
// the record of another book, and changes nothing then; nor when the merged
// record cannot be written.
func TestMergeBooksRefused(t *testing.T) {
	a := common.BookRecord{Id: "a", FilePath: "books/a.fb2", LineLast: 3, LineTotal: 10}
	b := common.BookRecord{Id: "b", FilePath: "/bin/./books/a.fb2", LineLast: 5, LineTotal: 10}
	o := common.BookRecord{Id: "o", FilePath: "/bin/books/a.fb2", Title: "another book"}

	tests := []struct {
		name    string
		paths   []string
		newPath string
		block   string // the ID of a record whose write is made to fail
		wantErr string
	}{
		{"a path without a record", []string{a.FilePath, "/none.fb2"}, "/bin/new.fb2", "", "/none.fb2 is not in the library"},
		{"the new path has another record", []string{a.FilePath, b.FilePath}, o.FilePath, "", "has another record already"},
		{"the merged record cannot be written", []string{a.FilePath, b.FilePath}, "/bin/new.fb2", "b", "cannot merge the library records of /bin/new.fb2"},
		{"a moved record cannot be written", []string{a.FilePath}, "/bin/new.fb2", "a", "cannot move the library record of books/a.fb2 to /bin/new.fb2"},
		{"no paths", nil, "/bin/new.fb2", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := putRecords(t, a, b, o)
			d := openDb(t, dir)
			before := d.Books()
			if tt.block != "" {
				if err := os.Mkdir(filepath.Join(booksDir(dir), tt.block+".json.tmp"), 0o755); err != nil {
					t.Fatal(err)
				}
			}

			err := d.MergeBooks(tt.paths, tt.newPath)
			if tt.wantErr == "" && err != nil {
				t.Errorf("error = %v, want none", err)
			}
			if tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Errorf("error = %v, want one that says %q", err, tt.wantErr)
			}
			if got := d.Books(); !reflect.DeepEqual(got, before) {
				t.Errorf("library in memory changed:\n got  %+v\n want %+v", got, before)
			}
			if got := openDb(t, dir).Books(); !reflect.DeepEqual(got, before) {
				t.Errorf("library on disk changed:\n got  %+v\n want %+v", got, before)
			}
		})
	}
}

// A second record that cannot be removed stays beside the merged one, and
// the error says so.
func TestMergeBooksRemoveFails(t *testing.T) {
	a := common.BookRecord{Id: "a", FilePath: "books/a.fb2", LineLast: 3, LineTotal: 10}
	b := common.BookRecord{Id: "b", FilePath: "/bin/./books/a.fb2", LineLast: 5, LineTotal: 10}
	dir := putRecords(t, a, b)
	d := openDb(t, dir)
	// a directory that is not empty cannot be removed like a file
	recordA := filepath.Join(booksDir(dir), "a.json")
	if err := os.Remove(recordA); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(recordA, "x"), 0o755); err != nil {
		t.Fatal(err)
	}

	err := d.MergeBooks([]string{a.FilePath, b.FilePath}, "/bin/books/a.fb2")
	if err == nil || !strings.Contains(err.Error(), "cannot remove a second library record") {
		t.Errorf("error = %v, want one that says the second record was not removed", err)
	}
	if got, found := d.BookByFilePath(a.FilePath); !found || got != a {
		t.Errorf("record that could not be removed = %+v (found %v), want %+v", got, found, a)
	}
	if got, found := d.BookByFilePath("/bin/books/a.fb2"); !found || got.Id != "b" || got.LineLast != 5 {
		t.Errorf("merged record = %+v (found %v), want b at line 5", got, found)
	}
}

func TestFurtherRead(t *testing.T) {
	big := int64(math.MaxInt)
	// int64, so that the cases past 32 bits are written once; where an int
	// has 32 bits they are skipped (#52)
	tests := []struct {
		name                         string
		last1, total1, last2, total2 int64
		want                         bool
	}{
		{"a larger share of fewer lines", 20, 50, 30, 100, true},
		{"a smaller share of more lines", 30, 100, 20, 50, false},
		{"the same share", 10, 21, 20, 41, false},
		{"at the end against near it", 49, 50, 98, 100, true},
		{"past the end counts as the end", 80, 50, 49, 50, false},
		{"a book of one line read", 0, 1, 5, 10, true},
		{"no number of lines", 5, 0, 0, 10, false},
		{"a negative line", -5, 10, 0, 10, false},
		{"products past 64 bits", big - 2, big, big - 3, big, true},
		// the low 64 bits of the products compare the other way
		{"high halves decide", 4355693531291048100, 5193743734873177028, 3501332431411006492, 5699294076718560316, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			last1, total1, last2, total2 := int(tt.last1), int(tt.total1), int(tt.last2), int(tt.total2)
			if int64(last1) != tt.last1 || int64(total1) != tt.total1 || int64(last2) != tt.last2 || int64(total2) != tt.total2 {
				t.Skip("the numbers do not fit an int of this system")
			}
			b1 := &common.BookRecord{LineLast: last1, LineTotal: total1}
			b2 := &common.BookRecord{LineLast: last2, LineTotal: total2}
			if got := furtherRead(b1, b2); got != tt.want {
				t.Errorf("furtherRead(%d/%d, %d/%d) = %v, want %v", tt.last1, tt.total1, tt.last2, tt.total2, got, tt.want)
			}
		})
	}
}

func TestEarlierTime(t *testing.T) {
	tests := []struct {
		t, than string
		want    bool
	}{
		{"2020-01-01T00:00:00Z", "2021-01-01T00:00:00Z", true},
		{"2021-01-01T00:00:00Z", "2020-01-01T00:00:00Z", false},
		// the same moment in another zone is not earlier
		{"2020-01-01T02:00:00+02:00", "2020-01-01T00:00:00Z", false},
		{"2020-01-01T00:00:00Z", "", true},
		{"", "2020-01-01T00:00:00Z", false},
		{"", "", false},
		{"2020-01-01T00:00:00Z", "garbage", true},
		{"garbage", "2020-01-01T00:00:00Z", false},
		{"a", "b", true},
	}
	for _, tt := range tests {
		if got := earlierTime(tt.t, tt.than); got != tt.want {
			t.Errorf("earlierTime(%q, %q) = %v, want %v", tt.t, tt.than, got, tt.want)
		}
	}
}

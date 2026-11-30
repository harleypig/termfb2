package db

import (
	"os"
	"path/filepath"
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

func addBook(d *FileDb, filePath, first, last, title, genre, sequence string, pos, total int) {
	d.UpdateBookInDb(filePath, pos, total, &common.BookRecord{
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

	d := InitDb(dir)
	addBook(d, pathFoundation, "Isaac", "Asimov", "Foundation", "sf", "Foundation", 50, 100)
	addBook(d, pathDandelion, "Ray", "Bradbury", "Dandelion Wine", "prose", "Green Town", 0, 100)
	addBook(d, pathChildhood, "Arthur", "Clarke", "Childhood's End", "sf", "", 10, 100)

	d = InitDb(dir)
	d.UpdateBookInDb(pathChildhood, 99, 100, &common.BookRecord{})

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
	d := InitDb(t.TempDir())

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

	d := InitDb(dir)
	addBook(d, pathFoundation, "Isaac", "Asimov", "Foundation", "sf", "Foundation", 7, 300)
	addBook(d, pathDandelion, "Ray", "Bradbury", "Dandelion Wine", "prose", "Green Town", 0, 100)

	d = InitDb(dir)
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
	d := InitDb(dir)
	addBook(d, pathFoundation, "Isaac", "Asimov", "Foundation", "sf", "", 0, 100)

	d = InitDb(dir)
	original, _ := d.BookByFilePath(pathFoundation)
	// Metadata passed on update is ignored; only the position changes.
	d.UpdateBookInDb(pathFoundation, 42, 120, &common.BookRecord{Title: "Other"})

	d = InitDb(dir)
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
	d.UpdateBookInDb(pathFoundation, 119, 120, &common.BookRecord{})
	d = InitDb(dir)
	b, _ = d.BookByFilePath(pathFoundation)
	if _, err := time.Parse(time.RFC3339, b.Completed); err != nil {
		t.Fatalf("Completed = %q is not RFC 3339: %v", b.Completed, err)
	}
	completed := b.Completed

	// Rereading and finishing again keeps the first completion date.
	d.UpdateBookInDb(pathFoundation, 5, 120, &common.BookRecord{})
	d = InitDb(dir)
	d.UpdateBookInDb(pathFoundation, 119, 120, &common.BookRecord{})
	d = InitDb(dir)
	b, _ = d.BookByFilePath(pathFoundation)
	if b.Completed != completed {
		t.Errorf("Completed changed from %q to %q", completed, b.Completed)
	}
}

func TestFilter(t *testing.T) {
	d := InitDb(newLibrary(t))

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
	d := InitDb(newLibrary(t))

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
	d.SetFilter("tion")
	checkTitles(t, "filter after sort", d.FilteredBooks(), a)
	d.SetFilter("")
	checkTitles(t, "cleared filter after sort", d.FilteredBooks(), c, b, a)
}

func TestSortByAdded(t *testing.T) {
	// Added has one-second resolution, so books added in the same test share
	// a timestamp and fall back to the author order.
	d := InitDb(newLibrary(t))
	d.SetSortMode(common.FIELD_ADDED, true)
	if n := len(d.FilteredBooks()); n != 3 {
		t.Fatalf("got %d books, want 3", n)
	}
	books := d.FilteredBooks()
	for i := 1; i < len(books); i++ {
		if books[i-1].Added > books[i].Added {
			t.Errorf("books are not ordered by Added: %q before %q", books[i-1].Added, books[i].Added)
		}
	}
}

func TestDeleteBook(t *testing.T) {
	dir := newLibrary(t)
	d := InitDb(dir)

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
	d = InitDb(dir)
	checkTitles(t, "after delete and reopen", d.FilteredBooks(), "Foundation", "Childhood's End")
	if _, found := d.BookByFilePath(pathDandelion); found {
		t.Error("deleted book is still found by file path after reopening")
	}

	// Deleting the last row.
	d.DeleteBookByIndex(1)
	d = InitDb(dir)
	checkTitles(t, "after deleting the last row", d.FilteredBooks(), "Foundation")
}

// Known bugs tracked in issue #3. Remove the Skip calls when it is fixed.

func TestNewBookVisibleWithoutReopen(t *testing.T) {
	t.Skip("known bug: a new book is not added to the in-memory lists (issue #3)")

	d := InitDb(t.TempDir())
	addBook(d, pathFoundation, "Isaac", "Asimov", "Foundation", "sf", "", 0, 100)
	checkTitles(t, "after add", d.FilteredBooks(), "Foundation")
}

func TestUpdateVisibleWithoutReopen(t *testing.T) {
	t.Skip("known bug: updates are not written back to the in-memory copies (issue #3)")

	d := InitDb(newLibrary(t))
	d.UpdateBookInDb(pathFoundation, 75, 100, &common.BookRecord{})

	if b, _ := d.BookByFilePath(pathFoundation); b.LineLast != 75 {
		t.Errorf("BookByFilePath position = %d, want 75", b.LineLast)
	}
	if b := d.FilteredBooks()[0]; b.LineLast != 75 {
		t.Errorf("FilteredBooks position = %d, want 75", b.LineLast)
	}
}

func TestDeletedBookNotFoundWithoutReopen(t *testing.T) {
	t.Skip("known bug: delete does not remove the book from the path index (issue #3)")

	d := InitDb(newLibrary(t))
	d.DeleteBookByIndex(0)
	if _, found := d.BookByFilePath(pathFoundation); found {
		t.Error("deleted book is still found by file path")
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
	dir := t.TempDir()
	d := InitDb(dir)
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

	d = InitDb(dir)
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
	addBook(d, aaronLast, "Aaron", "Aaronson", "Aardvark", "sf", "", 0, 100)
	d = InitDb(dir)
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
	d := InitDb(newLibrary(t))
	d.SetFilter("no such book")
	d.SetSortMode(common.FIELD_TITLE, true)
	d.SetFilter("")
	checkTitles(t, "sort mode set on an empty list", d.FilteredBooks(),
		"Childhood's End", "Dandelion Wine", "Foundation")
}

func TestSetFilterUnchanged(t *testing.T) {
	d := InitDb(newLibrary(t))
	d.SetFilter("wine")
	before := d.FilteredBooks()
	d.SetFilter("wine")
	checkTitles(t, "same filter set twice", d.FilteredBooks(), titles(before))
}

func TestCorruptRecordIsSkipped(t *testing.T) {
	t.Skip("known bug: one unreadable record makes the application exit (issue #6)")

	dir := newLibrary(t)
	bad := filepath.Join(dir, common.DBFILE, common.DBCOLLECTION, "corrupt.json")
	if err := os.WriteFile(bad, []byte("{ not json"), 0644); err != nil {
		t.Fatal(err)
	}

	d := InitDb(dir)
	if n := len(d.FilteredBooks()); n != 3 {
		t.Errorf("loaded %d books next to a corrupt record, want 3", n)
	}
}

func TestUpdateWhenLibraryCannotBeWritten(t *testing.T) {
	// The configuration directory is a file, so nothing can be created in it.
	// Saving must not panic; reporting the failure is issue #6.
	notADir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notADir, nil, 0644); err != nil {
		t.Fatal(err)
	}

	d := InitDb(notADir)
	addBook(d, pathFoundation, "Isaac", "Asimov", "Foundation", "sf", "", 0, 100)
	d.DeleteBookByIndex(0)

	if n := len(InitDb(notADir).FilteredBooks()); n != 0 {
		t.Errorf("found %d books in a library that cannot be written, want 0", n)
	}
}

func TestCompareHelpers(t *testing.T) {
	book := common.BookRecord{
		FirstName: "Jane", LastName: "Doe", Title: "Alpha", Sequence: "1",
		Genre: "sf", Added: "2024-01-01T00:00:00Z", LineLast: 50, LineTotal: 200,
	}
	same := book

	// Identical books are never placed before each other, in either direction.
	if compareByAuthorTitleSequence(&book, &same, true) || compareByAuthorTitleSequence(&book, &same, false) {
		t.Error("identical books are reported as ordered")
	}
	for _, field := range []string{
		common.FIELD_AUTHOR, common.FIELD_TITLE, common.FIELD_GENRE, common.FIELD_ADDED,
		common.FIELD_COMPLETED, common.FIELD_PERCENT, common.FIELD_SEQUENCE,
		common.FIELD_FILEPATH, "unknown",
	} {
		if c := compareByField(&book, &same, field); c != 0 {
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
		if c := compareByField(&early, &later, field); c >= 0 {
			t.Errorf("compareByField(%s) = %d, want negative", field, c)
		}
		if c := compareByField(&later, &early, field); c <= 0 {
			t.Errorf("compareByField(%s) reversed = %d, want positive", field, c)
		}
	}

	// Sorting by author has no field of its own, even for different authors.
	other := book
	other.LastName = "Smith"
	if c := compareByField(&book, &other, common.FIELD_AUTHOR); c != 0 {
		t.Errorf("compareByField(author) = %d, want 0", c)
	}

	if got := percentRead(&book); got != 25 {
		t.Errorf("percentRead = %d, want 25", got)
	}
	unread := common.BookRecord{LineLast: 10}
	if got := percentRead(&unread); got != 0 {
		t.Errorf("percentRead with no total = %d, want 0", got)
	}
	if c := compareByField(&unread, &book, common.FIELD_PERCENT); c >= 0 {
		t.Errorf("compareByField(percent) of 0%% and 25%% = %d, want negative", c)
	}
}

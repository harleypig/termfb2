package db

import (
	"slices"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/common"
)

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

func TestSetFilterUnchanged(t *testing.T) {
	d := openDb(t, newLibrary(t))
	d.SetFilter("wine")
	before := d.FilteredBooks()
	d.SetFilter("wine")
	checkTitles(t, "same filter set twice", d.FilteredBooks(), titles(before))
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

// The filter does not look in the language: a code of two letters would
// match half of the titles and paths (#161).
func TestFilterIgnoresTheLanguage(t *testing.T) {
	dir := t.TempDir()
	writeRecord(t, dir, common.BookRecord{
		Id:       "00000000-0000-4000-8000-000000000001",
		FilePath: "/books/one.fb2", Title: "One", LastName: "Doe",
		Language: "xq", Added: "2020-01-01T00:00:00Z", LineTotal: 100,
	})
	d := openDb(t, dir)

	d.SetFilter("xq")
	checkTitles(t, "filter by the language", d.FilteredBooks())
	d.SetFilter("one")
	checkTitles(t, "filter by the title", d.FilteredBooks(), "One")
}

// The filter folds letter case fully, as Unicode does: ß matches SS and ss,
// and the final sigma matches a capital one.
func TestFilterFoldsCase(t *testing.T) {
	d := openDb(t, t.TempDir())
	addToSeries(d, "/books/a.epub", "Die Straße", "", "")
	addToSeries(d, "/books/b.epub", "STRASSENBAHN", "", "")
	addToSeries(d, "/books/c.epub", "Οδυσσεύς", "", "")

	tests := []struct {
		filter string
		want   []string
	}{
		{"STRASSE", []string{"Die Straße", "STRASSENBAHN"}},
		{"straße", []string{"Die Straße", "STRASSENBAHN"}},
		{"ΟΔΥΣΣΕΎΣ", []string{"Οδυσσεύς"}},
	}
	for _, test := range tests {
		d.SetFilter(test.filter)
		checkTitles(t, "filter "+test.filter, d.FilteredBooks(), test.want...)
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

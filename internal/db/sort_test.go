package db

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/harleypig/termreader/internal/common"
)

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

// Sorting by the language orders the books by the language as the book gives
// it, in both directions; a book that gives none comes first, as an empty
// string does (#161).
func TestSortByLanguage(t *testing.T) {
	dir := t.TempDir()
	// the authors in the reverse order of the languages, so the default
	// order is not the answer
	for i, b := range []struct{ title, last, language string }{
		{"Russian", "Adams", "ru"},
		{"English", "Baker", "en"},
		{"German", "Clark", "de-DE"},
		{"None", "Davis", ""},
	} {
		writeRecord(t, dir, common.BookRecord{
			Id:       fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1),
			FilePath: "/books/" + b.title + ".fb2", Title: b.title, LastName: b.last,
			Language: b.language, Added: "2020-01-01T00:00:00Z", LineTotal: 100,
		})
	}
	d := openDb(t, dir)

	d.SetSortMode(common.FIELD_LANGUAGE, true)
	checkTitles(t, "language ascending", d.FilteredBooks(), "None", "German", "English", "Russian")
	d.SetSortMode(common.FIELD_LANGUAGE, false)
	checkTitles(t, "language descending", d.FilteredBooks(), "Russian", "English", "German", "None")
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

func TestUpdateKeepsSortOrder(t *testing.T) {
	d := openDb(t, newLibrary(t))
	d.SetSortMode(common.FIELD_PERCENT, true)
	checkTitles(t, "before update", d.FilteredBooks(), "Dandelion Wine", "Foundation", "Childhood's End")

	// Dandelion Wine goes from 0% to 80%, past Foundation at 50%.
	d.SaveBookPlace(pathDandelion, 80, 100, common.Place{}, false, false, &common.BookRecord{})
	checkTitles(t, "after update", d.FilteredBooks(), "Foundation", "Dandelion Wine", "Childhood's End")
	if b := d.FilteredBooks()[1]; b.LineLast != 80 {
		t.Errorf("FilteredBooks position = %d, want 80", b.LineLast)
	}

	// The same holds while a filter is active.
	d.SetFilter("o") // all three books
	d.SaveBookPlace(pathFoundation, 90, 100, common.Place{}, false, false, &common.BookRecord{})
	checkTitles(t, "after update with a filter", d.FilteredBooks(),
		"Dandelion Wine", "Foundation", "Childhood's End")

	// An update that changes nothing leaves everything as it was.
	d.SaveBookPlace(pathFoundation, 90, 100, common.Place{}, false, false, &common.BookRecord{})
	checkTitles(t, "after an unchanged update", d.FilteredBooks(),
		"Dandelion Wine", "Foundation", "Childhood's End")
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
		common.FIELD_FILEPATH, common.FIELD_LANGUAGE, "unknown",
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
			Genre: w, Sequence: w, Language: w, Added: "2020-01-01T00:00:00Z", LineTotal: 100,
		})
	}
	d := openDb(t, dir)

	reversed := slices.Clone(words)
	slices.Reverse(reversed)
	for _, field := range []string{
		common.FIELD_AUTHOR, common.FIELD_TITLE, common.FIELD_GENRE,
		common.FIELD_SEQUENCE, common.FIELD_FILEPATH, common.FIELD_LANGUAGE,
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

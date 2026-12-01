package app

import (
	"testing"
	"unicode/utf8"

	"github.com/harleypig/termfb2/internal/common"
)

// The columns of the library as they have always been shown: their names,
// their order, their widths and the side their texts are kept at.
func TestLibraryColumns(t *testing.T) {
	want := []struct {
		title, field string
		width        int
		align        Align
	}{
		{"Author", common.FIELD_AUTHOR, 16, AlignLeft},
		{"Title", common.FIELD_TITLE, 25, AlignLeft},
		{"Done", common.FIELD_PERCENT, 5, AlignRight},
		{"Sequence", common.FIELD_SEQUENCE, 9, AlignLeft},
		{"Genre", common.FIELD_GENRE, 8, AlignLeft},
		{"Added", common.FIELD_ADDED, 20, AlignLeft},
		{"Completed", common.FIELD_COMPLETED, 20, AlignLeft},
		{"FilePath", common.FIELD_FILEPATH, 100, AlignLeft},
	}

	columns := LibraryColumns()
	if len(columns) != len(want) {
		t.Fatalf("%d columns, want %d", len(columns), len(want))
	}
	fields := map[string]bool{}
	for i, w := range want {
		c := columns[i]
		if c.Title != w.title || c.Field != w.field || c.Width != w.width || c.Align != w.align {
			t.Errorf("column %d is %q, field %q, %d wide, aligned %v; want %q, field %q, %d wide, aligned %v",
				i, c.Title, c.Field, c.Width, c.Align, w.title, w.field, w.width, w.align)
		}
		// a header has room for the mark of the sort order
		if c.Width <= utf8.RuneCountInString(c.Title) {
			t.Errorf("column %q is %d wide: no wider than its name", c.Title, c.Width)
		}
		if c.Text == nil {
			t.Errorf("column %q has no text", c.Title)
		}
		if fields[c.Field] {
			t.Errorf("column %q: the field %q has a column already", c.Title, c.Field)
		}
		fields[c.Field] = true
	}
}

// The text of a column, the field it is sorted by and the mark of that order
// are those of one and the same column.
func TestLibraryColumnsAreOneDescription(t *testing.T) {
	book := common.BookRecord{
		FilePath: "/books/sample.fb2", Added: "2024-01-02T03:04:05Z", Completed: "2024-02-03T04:05:06Z",
		LineLast: 25, LineTotal: 200,
		FirstName: "Jane", LastName: "Doe", Title: "Sample Book", Sequence: "Samples", Genre: "sf",
	}
	for col, column := range LibraryColumns() {
		if got, want := GetBookColumnText(book, col), column.Text(book); got != want {
			t.Errorf("column %q: GetBookColumnText = %q, its own text = %q", column.Title, got, want)
		}

		for _, sort := range []SortOrder{SortAsc, SortDesc} {
			db := &fakeDb{}
			ApplySort(db, col, sort)
			if want := []sortCall{{column.Field, sort == SortAsc}}; len(db.sortCalls) != 1 || db.sortCalls[0] != want[0] {
				t.Errorf("column %q, order %v: the library is sorted by %+v, want %+v", column.Title, sort, db.sortCalls, want)
			}
		}
	}

	if got := GetBookColumnText(book, -1); got != "" {
		t.Errorf("a column before the first one shows %q", got)
	}
}

// What LibraryColumns returns is the caller's own: changing it changes
// nothing for the next caller.
func TestLibraryColumnsReturnsACopy(t *testing.T) {
	columns := LibraryColumns()
	columns[0].Title = "changed"
	columns[0].Width = 1

	if again := LibraryColumns(); again[0].Title != "Author" || again[0].Width != 16 {
		t.Errorf("the first column is now %q, %d wide", again[0].Title, again[0].Width)
	}
}

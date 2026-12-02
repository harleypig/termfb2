package app

import (
	"reflect"
	"slices"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/harleypig/termreader/internal/common"
)

// The columns of the library: their names, their order, their widths and the
// side their texts are kept at. Added and Completed are as wide as the short
// time they show.
func TestLibraryColumns(t *testing.T) {
	want := []struct {
		title, field string
		width        int
		align        Align
	}{
		{"Author", common.FIELD_AUTHOR, 16, AlignLeft},
		{"Title", common.FIELD_TITLE, 25, AlignLeft},
		{"Done", common.FIELD_PERCENT, 5, AlignRight},
		{"Sequence", common.FIELD_SEQUENCE, 17, AlignLeft},
		{"Genre", common.FIELD_GENRE, 8, AlignLeft},
		{"Lang", common.FIELD_LANGUAGE, 5, AlignLeft},
		{"Added", common.FIELD_ADDED, 16, AlignLeft},
		{"Completed", common.FIELD_COMPLETED, 16, AlignLeft},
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
		if got, want := GetBookColumnText(book, col, time.UTC), column.Text(book, time.UTC); got != want {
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

	if got := GetBookColumnText(book, -1, time.UTC); got != "" {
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

// Added and Completed show a saved time as a short date and time in the zone
// they are given, whatever offset the time was saved with: since #124 a time
// is saved in UTC, and records of earlier versions have the local offset.
// An empty time shows nothing, and one that cannot be read is shown as it
// is saved.
func TestLibraryTimeColumns(t *testing.T) {
	east := time.FixedZone("UTC+5:30", 5*60*60+30*60)
	west := time.FixedZone("UTC-7", -7*60*60)
	tests := []struct {
		name  string
		saved string
		zone  *time.Location
		want  string
	}{
		{"saved in UTC, shown in UTC", "2026-11-30T18:14:45Z", time.UTC, "2026-11-30 18:14"},
		{"saved in UTC, shown east", "2026-11-30T18:14:45Z", east, "2026-11-30 23:44"},
		{"saved in UTC, shown west", "2026-11-30T18:14:45Z", west, "2026-11-30 11:14"},
		{"saved with an offset, shown in UTC", "2026-11-30T11:14:45-07:00", time.UTC, "2026-11-30 18:14"},
		{"saved with an offset, shown east", "2026-11-30T11:14:45-07:00", east, "2026-11-30 23:44"},
		{"saved with an offset, shown in its own zone", "2026-11-30T11:14:45-07:00", west, "2026-11-30 11:14"},
		{"the next day east", "2026-11-30T20:00:00Z", east, "2026-12-01 01:30"},
		{"the day before west", "2026-12-01T03:00:00+00:00", west, "2026-11-30 20:00"},
		{"seconds are dropped, not rounded", "2026-11-30T18:14:59Z", time.UTC, "2026-11-30 18:14"},
		{"empty", "", east, ""},
		{"not a time", "yesterday", east, "yesterday"},
		{"a date without a time", "2026-11-30", east, "2026-11-30"},
		{"no zone", "2026-11-30T18:14:45", east, "2026-11-30T18:14:45"},
	}
	columns := LibraryColumns()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			book := common.BookRecord{Added: tt.saved, Completed: tt.saved}
			for col, column := range columns {
				if column.Field != common.FIELD_ADDED && column.Field != common.FIELD_COMPLETED {
					continue
				}
				got := GetBookColumnText(book, col, tt.zone)
				if got != tt.want {
					t.Errorf("%s of %q = %q, want %q", column.Title, tt.saved, got, tt.want)
				}
				if tt.want != tt.saved && utf8.RuneCountInString(got) > column.Width {
					t.Errorf("%s shows %q, longer than its %d characters", column.Title, got, column.Width)
				}
			}
		})
	}
}

// No zone is the local one: a Session that is a zero value has none, and
// shows the times as NewSession does.
func TestLibraryTimeColumnsWithoutZone(t *testing.T) {
	const saved = "2026-11-30T18:14:45Z"
	want := shortTime(saved, time.Local)
	if got := shortTime(saved, nil); got != want {
		t.Errorf("shortTime(%q, nil) = %q, want %q as in the local zone", saved, got, want)
	}
	s := &Session{library: &fakeDb{books: []common.BookRecord{{Title: "A", Added: saved}}}}
	for col, column := range LibraryColumns() {
		if column.Field == common.FIELD_ADDED {
			if got, _ := s.LibraryCell(0, col); got != want {
				t.Errorf("a zero Session shows %q in Added, want %q", got, want)
			}
		}
	}
}

// The Sequence column shows the number of the book in its series after the
// name, as the book gives it, and the name alone if there is no number
// (#36).
func TestLibrarySequenceColumn(t *testing.T) {
	col := slices.IndexFunc(LibraryColumns(), func(c LibraryColumn) bool { return c.Field == common.FIELD_SEQUENCE })
	tests := []struct {
		name             string
		sequence, number string
		want, end        string
	}{
		{"name and number", "Foundation", "2", "Foundation #2", " #2"},
		{"a fraction", "Foundation", "1.5", "Foundation #1.5", " #1.5"},
		{"a name with a number in it", "Book #1 Saga", "3", "Book #1 Saga #3", " #3"},
		{"name alone", "Foundation", "", "Foundation", ""},
		{"a number without a name", "", "2", "", ""},
		{"no series", "", "", "", ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			book := common.BookRecord{Title: "Book", Sequence: test.sequence, SequenceNumber: test.number}
			if got := GetBookColumnText(book, col, time.UTC); got != test.want {
				t.Errorf("Sequence = %q, want %q", got, test.want)
			}
			// the number is what a cell that is too narrow keeps
			if got := GetBookColumnEnd(book, col); got != test.end {
				t.Errorf("the end of Sequence = %q, want %q", got, test.end)
			}
		})
	}
}

// The Lang column shows the language as the book gives it, a long one
// whole, and nothing for a record without one (#161).
func TestLibraryLanguageColumn(t *testing.T) {
	col := slices.IndexFunc(LibraryColumns(), func(c LibraryColumn) bool { return c.Field == common.FIELD_LANGUAGE })
	if col < 0 {
		t.Fatal("the library has no column for the language")
	}
	for _, language := range []string{"en", "ru", "de-DE", "sr-Latn-RS", ""} {
		book := common.BookRecord{Title: "Book", Genre: "sf", Language: language}
		if got := GetBookColumnText(book, col, time.UTC); got != language {
			t.Errorf("Lang of %q = %q", language, got)
		}
	}
}

// Only the Sequence column keeps the end of its text in a cell that is too
// narrow; the others, and a column the library does not have, keep none.
func TestLibraryColumnEnd(t *testing.T) {
	book := common.BookRecord{
		FilePath: "/books/sample.fb2", Added: "2024-01-02T03:04:05Z", LineLast: 25, LineTotal: 200,
		FirstName: "Jane", LastName: "Doe", Title: "Sample Book", Sequence: "Samples", SequenceNumber: "2", Genre: "sf",
	}
	for col, column := range LibraryColumns() {
		got := GetBookColumnEnd(book, col)
		want := ""
		if column.Field == common.FIELD_SEQUENCE {
			want = " #2"
		}
		if got != want {
			t.Errorf("column %q keeps the end %q, want %q", column.Title, got, want)
		}
	}
	for _, col := range []int{-1, len(LibraryColumns())} {
		if got := GetBookColumnEnd(book, col); got != "" {
			t.Errorf("column %d, which the library does not have, keeps the end %q", col, got)
		}
	}
}

func TestApplySort(t *testing.T) {
	author := common.FIELD_AUTHOR
	tests := []struct {
		name string
		col  int
		sort SortOrder
		want []sortCall
	}{
		{"no column selected", -1, SortAsc, nil},
		{"author ascending", 0, SortAsc, []sortCall{{author, true}}},
		{"author descending", 0, SortDesc, []sortCall{{author, false}}},
		{"title", 1, SortAsc, []sortCall{{common.FIELD_TITLE, true}}},
		{"percent descending", 2, SortDesc, []sortCall{{common.FIELD_PERCENT, false}}},
		{"genre", 4, SortAsc, []sortCall{{common.FIELD_GENRE, true}}},
		{"language ascending", 5, SortAsc, []sortCall{{common.FIELD_LANGUAGE, true}}},
		{"language descending", 5, SortDesc, []sortCall{{common.FIELD_LANGUAGE, false}}},
		{"added descending", 6, SortDesc, []sortCall{{common.FIELD_ADDED, false}}},
		{"completed", 7, SortAsc, []sortCall{{common.FIELD_COMPLETED, true}}},
		{"sorting switched off returns to the default", 1, SortNone, []sortCall{{author, true}}},
		{"sequence ascending", 3, SortAsc, []sortCall{{common.FIELD_SEQUENCE, true}}},
		{"sequence descending", 3, SortDesc, []sortCall{{common.FIELD_SEQUENCE, false}}},
		{"file path ascending", 8, SortAsc, []sortCall{{common.FIELD_FILEPATH, true}}},
		{"file path descending", 8, SortDesc, []sortCall{{common.FIELD_FILEPATH, false}}},
		{"file path switched off returns to the default", 8, SortNone, []sortCall{{author, true}}},
		{"column outside the table returns to the default", 9, SortDesc, []sortCall{{author, true}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := &fakeDb{}
			ApplySort(db, tt.col, tt.sort)
			if !reflect.DeepEqual(db.sortCalls, tt.want) {
				t.Errorf("SetSortMode calls = %+v, want %+v", db.sortCalls, tt.want)
			}
		})
	}
}

// LibrarySortMark is the reverse of ApplySort: whatever F4 did to a column,
// a table that is created afterwards marks the same column the same way.
func TestLibrarySortMark(t *testing.T) {
	for col := range LibraryColumns() {
		for _, sort := range []SortOrder{SortAsc, SortDesc, SortNone} {
			db := &fakeDb{}
			ApplySort(db, col, sort)

			gotCol, gotSort := LibrarySortMark(db)

			wantCol, wantSort := col, sort
			// no mark for the default order: sorting switched off, or
			// by the author ascending, which is the same order
			if sort == SortNone || (col == 0 && sort == SortAsc) {
				wantCol, wantSort = -1, SortNone
			}
			if gotCol != wantCol || gotSort != wantSort {
				t.Errorf("after ApplySort(%d, %v): mark = column %d, %v; want column %d, %v",
					col, sort, gotCol, gotSort, wantCol, wantSort)
			}
		}
	}
}

func TestLibrarySortMarkWithoutAColumn(t *testing.T) {
	tests := []struct {
		name  string
		field string
		asc   bool
	}{
		{"library that was never sorted", common.FIELD_AUTHOR, true},
		{"unknown field", "no such field", true},
		{"unknown field descending", "no such field", false},
		{"no field", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := &fakeDb{sortCalls: []sortCall{{tt.field, tt.asc}}}
			if col, sort := LibrarySortMark(db); col != -1 || sort != SortNone {
				t.Errorf("mark = column %d, %v; want none", col, sort)
			}
		})
	}

	if col, sort := LibrarySortMark(&fakeDb{}); col != -1 || sort != SortNone {
		t.Errorf("never sorted: mark = column %d, %v; want none", col, sort)
	}
}

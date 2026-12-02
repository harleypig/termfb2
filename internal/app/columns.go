package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/harleypig/termreader/internal/common"
)

// The list of the library: what its columns are and what order it is in.
// The display makes its table from this description.

// SortOrder is the order a column of the library is sorted in.
type SortOrder int

const (
	// SortNone - the column is not what the library is sorted by.
	SortNone SortOrder = iota
	// SortAsc - from the smallest value to the largest.
	SortAsc
	// SortDesc - from the largest value to the smallest.
	SortDesc
)

// Align is the side of its place a text is kept at.
type Align int

const (
	// AlignLeft - the text begins where its place begins.
	AlignLeft Align = iota
	// AlignRight - the text ends where its place ends.
	AlignRight
	// AlignCenter - the text is in the middle of its place.
	AlignCenter
)

// LibraryColumn describes a column of the list of the library.
type LibraryColumn struct {
	// Title is the name of the column, for its header.
	Title string
	// Field is the field of the library the column is sorted by: one of
	// the common.FIELD_ constants.
	Field string
	// Width is the width of the column in characters, unless the display
	// has a reason to give it another one. It is more than the length of
	// Title: a header has to have room for a mark of the sort order next
	// to the name.
	Width int
	// Align is the side of the column its texts are kept at.
	Align Align
	// Text returns what the column shows for a book. A time is shown in
	// zone.
	Text func(book common.BookRecord, zone *time.Location) string
	// End returns the end of Text that a cell too narrow for the whole text
	// still shows: the beginning is cut instead. It is nil for a column
	// whose text is cut at its end, and may return "" for a book.
	End func(book common.BookRecord) string
}

// libraryColumns are the columns of the library, in their order.
var libraryColumns = []LibraryColumn{
	{
		Title: "Author", Field: common.FIELD_AUTHOR, Width: 16, Align: AlignLeft,
		Text: func(book common.BookRecord, _ *time.Location) string { return book.LastName + ", " + book.FirstName },
	},
	{
		Title: "Title", Field: common.FIELD_TITLE, Width: 25, Align: AlignLeft,
		Text: func(book common.BookRecord, _ *time.Location) string { return book.Title },
	},
	{
		Title: "Done", Field: common.FIELD_PERCENT, Width: 5, Align: AlignRight,
		Text: func(book common.BookRecord, _ *time.Location) string {
			return fmt.Sprintf("%v%%", book.Percent())
		},
	},
	{
		// Wide enough for a usual name of a series and its number (issue #36):
		// the 8 cells Added and Completed gave up. In 80 columns Genre is
		// still whole after it while the list has fewer than 10 books.
		Title: "Sequence", Field: common.FIELD_SEQUENCE, Width: 17, Align: AlignLeft,
		Text: func(book common.BookRecord, _ *time.Location) string { return book.SequenceText() },
		// the number, which is what tells the books of a series apart
		End: func(book common.BookRecord) string { return strings.TrimPrefix(book.SequenceText(), book.Sequence) },
	},
	{
		Title: "Genre", Field: common.FIELD_GENRE, Width: 8, Align: AlignLeft,
		Text: func(book common.BookRecord, _ *time.Location) string { return book.Genre },
	},
	{
		Title: "Lang", Field: common.FIELD_LANGUAGE, Width: 5, Align: AlignLeft,
		Text: func(book common.BookRecord, _ *time.Location) string { return book.Language },
	},
	{
		Title: "Added", Field: common.FIELD_ADDED, Width: 16, Align: AlignLeft,
		Text: func(book common.BookRecord, zone *time.Location) string { return shortTime(book.Added, zone) },
	},
	{
		Title: "Completed", Field: common.FIELD_COMPLETED, Width: 16, Align: AlignLeft,
		Text: func(book common.BookRecord, zone *time.Location) string { return shortTime(book.Completed, zone) },
	},
	{
		Title: "FilePath", Field: common.FIELD_FILEPATH, Width: 100, Align: AlignLeft,
		Text: func(book common.BookRecord, _ *time.Location) string { return book.FilePath },
	},
}

// LibraryColumns returns the columns of the list of the library, in their
// order. The number of a column, where a function of this package takes one,
// is its place in this list, from 0.
func LibraryColumns() []LibraryColumn {
	return slices.Clone(libraryColumns)
}

// GetBookColumnText returns what a column of the library shows for a book,
// with its times in zone. It is empty for a column the library does not
// have.
func GetBookColumnText(book common.BookRecord, col int, zone *time.Location) string {
	if col < 0 || col >= len(libraryColumns) {
		return ""
	}

	return libraryColumns[col].Text(book, zone)
}

// GetBookColumnEnd returns the end of what a column of the library shows for
// a book that is kept when the cell is too narrow for the whole text (see
// LibraryColumn.End). It is empty for a column that has none, and for a
// column the library does not have.
func GetBookColumnEnd(book common.BookRecord, col int) string {
	if col < 0 || col >= len(libraryColumns) || libraryColumns[col].End == nil {
		return ""
	}

	return libraryColumns[col].End(book)
}

// shortTimeLayout is how the library shows a time: 16 characters, which is
// the width of its Added and Completed columns.
const shortTimeLayout = "2006-01-02 15:04"

// shortTime returns a saved time as the library shows it: the date and the
// time to the minute, in zone; a nil zone is the local one, as a Session
// that is a zero value has it. An empty time is empty. A time that cannot be
// read is shown as it is saved, as the sort keeps it (see compareTimes in
// the db package).
func shortTime(saved string, zone *time.Location) string {
	at, err := time.Parse(time.RFC3339, saved)
	if err != nil {
		return saved
	}
	if zone == nil {
		zone = time.Local
	}

	return at.In(zone).Format(shortTimeLayout)
}

// ApplySort changes the library sort mode after a column is chosen for
// sorting. Every column sorts by its own field (see LibraryColumn).
func ApplySort(db common.BookDb, col int, sort SortOrder) {
	if col == -1 {
		return
	}

	if sort == SortNone || col >= len(libraryColumns) {
		db.SetSortMode(common.FIELD_AUTHOR, true)
		return
	}

	db.SetSortMode(libraryColumns[col].Field, sort == SortAsc)
}

// LibrarySortMark tells which column header of the library must show a sort
// mark for the order the library is in, and which one. It is the reverse of
// ApplySort and is used when the library is shown: the library keeps its
// order while the program runs, a list that is made anew knows nothing of
// it.
//
// The column is -1 and the order SortNone if no header gets a mark: for the
// default order (by author, ascending), which is also what switching the
// sort off gives, and for a field that has no column.
func LibrarySortMark(db common.BookDb) (col int, sort SortOrder) {
	field, asc := db.SortMode()
	if field == common.FIELD_AUTHOR && asc {
		return -1, SortNone
	}

	for i, column := range libraryColumns {
		if column.Field == field {
			if asc {
				return i, SortAsc
			}
			return i, SortDesc
		}
	}

	return -1, SortNone
}

//go:build terminal

package termtest

import (
	"fmt"
	"strings"
	"testing"
)

// Sorting the library dialog with F4. Issue #59, "Sorting".

// librarySorted waits until the column has this sort mark in its header
// ("" for none) and the books are in this order (see Session.LibraryShows).
func librarySorted(s *Session, col int, mark, titles string) libraryView {
	s.t.Helper()
	return s.WaitLibrary(fmt.Sprintf("column %d marked %q and the books %q", col, mark, titles), func(v libraryView) bool {
		if col >= len(v.Header) || !s.LibraryShows(v, titles) {
			return false
		}
		marked := 0
		for _, h := range v.Header {
			if strings.HasSuffix(h, libMarkAscending) || strings.HasSuffix(h, libMarkDescending) {
				marked++
			}
		}
		if mark == "" {
			return marked == 0
		}
		return marked == 1 && strings.HasSuffix(v.Header[col], mark)
	})
}

// reverseTitles turns "a, b, c" into "c, b, a".
func reverseTitles(titles string) string {
	list := strings.Split(titles, ", ")
	for i, j := 0, len(list)-1; i < j; i, j = i+1, j-1 {
		list[i], list[j] = list[j], list[i]
	}
	return strings.Join(list, ", ")
}

// F4 sorts by the selected column: ascending, the second time descending,
// the third time back to the default order (author, title, sequence). The
// header of the column shows the direction.
func TestLibrarySortCycle(t *testing.T) {
	_, s := startStandardLibrary(t, Options{})
	librarySorted(s, libColTitle, "", libraryStandardOrder)

	s.Press("Right")
	s.WaitLibraryStatus("Foundation")

	s.Press("F4")
	v := librarySorted(s, libColTitle, libMarkAscending, "Anna Karenina, Bleak House, Foundation, Villette, War and Peace")
	if got := v.Header[libColTitle]; !strings.HasPrefix(got, "Title ") {
		t.Errorf("the header of the sorted column = %q, want the name and the mark", got)
	}
	// the rows keep their numbers, the books move
	if got := strings.Join(v.Column(libColNumber), " "); got != "1 2 3 4 5" {
		t.Errorf("the rows are numbered %q", got)
	}
	if got := v.Rows[0][libColAuthor]; got != "Tolstoy, Leo" {
		t.Errorf("the author in the first row = %q: the cells did not move with the title", got)
	}

	s.Press("F4")
	librarySorted(s, libColTitle, libMarkDescending, "War and Peace, Villette, Foundation, Bleak House, Anna Karenina")

	s.Press("F4")
	librarySorted(s, libColTitle, "", libraryStandardOrder)

	// and round again
	s.Press("F4")
	librarySorted(s, libColTitle, libMarkAscending, "Anna Karenina, Bleak House, Foundation, Villette, War and Peace")

	// sorting by another column takes the mark from the first one
	s.Press("Right", "Right", "Right", "F4")
	librarySorted(s, libColGenre, libMarkAscending, "Anna Karenina, War and Peace, Bleak House, Villette, Foundation")
}

// Each column sorts by its own value. The books of the standard library are
// in a different order for every column.
func TestLibrarySortByEveryColumn(t *testing.T) {
	_, s := startStandardLibrary(t, Options{Cols: libWideCols, Rows: 24})

	columns := []struct {
		name      string
		col       int
		ascending string
	}{
		// by the author, books of one author by their title
		{"Author", libColAuthor, libraryStandardOrder},
		{"Title", libColTitle, "Anna Karenina, Bleak House, Foundation, Villette, War and Peace"},
		// 0%, 9%, 25%, 49%, 98%: as numbers, not as text
		{"Done", libColDone, "Bleak House, War and Peace, Anna Karenina, Foundation, Villette"},
		// none, Chancery, Epics, Russia, Trantor
		{"Sequence", libColSequence, "Villette, Bleak House, War and Peace, Anna Karenina, Foundation"},
		// drama, history, prose, romance, sf
		{"Genre", libColGenre, "Anna Karenina, War and Peace, Bleak House, Villette, Foundation"},
		// none, en, en-GB-oxendict, fr, ru
		{"Lang", libColLanguage, "War and Peace, Foundation, Bleak House, Villette, Anna Karenina"},
		// 2020, 2021, 2022, 2023, 2024
		{"Added", libColAdded, "Villette, War and Peace, Bleak House, Foundation, Anna Karenina"},
		// the three unfinished books in the default order, then 2019, 2020
		{"Completed", libColCompleted, "Foundation, Bleak House, War and Peace, Anna Karenina, Villette"},
		// anna, bleak, found, peace, zzz
		{"FilePath", libColFilePath, "Anna Karenina, Bleak House, Foundation, War and Peace, Villette"},
	}

	seen := map[string]string{}
	for i, c := range columns {
		if other, ok := seen[c.ascending]; ok {
			t.Fatalf("the test cannot tell %s from %s: the same order", c.name, other)
		}
		seen[c.ascending] = c.name

		if i > 0 {
			s.Press("Right")
		}
		s.Press("F4")
		v := librarySorted(s, c.col, libMarkAscending, c.ascending)
		if !strings.HasPrefix(v.Header[c.col], c.name) {
			t.Errorf("column %d is headed %q, want %s", c.col, v.Header[c.col], c.name)
		}

		// books that are equal in the column are reversed as well
		s.Press("F4")
		librarySorted(s, c.col, libMarkDescending, reverseTitles(c.ascending))

		s.Press("F4")
		librarySorted(s, c.col, "", libraryStandardOrder)
	}
}

// The header of a sorted column keeps its name next to the mark.
func TestLibrarySortedColumnKeepsItsHeader(t *testing.T) {
	_, s := startStandardLibrary(t, Options{})
	s.Press("Right", "Right", "F4")
	v := librarySorted(s, libColDone, libMarkAscending, "Bleak House, War and Peace, Anna Karenina, Foundation, Villette")
	if got := v.Header[libColDone]; !strings.HasPrefix(got, "Done") {
		t.Errorf("the header of the sorted Done column = %q", got)
	}
	s.Press("Right", "F4")
	v = librarySorted(s, libColSequence, libMarkAscending, "Villette, Bleak House, War and Peace, Anna Karenina, Foundation")
	if got := v.Header[libColSequence]; !strings.HasPrefix(got, "Sequence") {
		t.Errorf("the header of the sorted Sequence column = %q", got)
	}
}

// Sorting keeps the filter, and filtering keeps the sort order.
func TestLibrarySortAndFilterTogether(t *testing.T) {
	_, s := startStandardLibrary(t, Options{})

	// sort first: by the title, descending
	s.Press("Right", "F4", "F4")
	librarySorted(s, libColTitle, libMarkDescending, "War and Peace, Villette, Foundation, Bleak House, Anna Karenina")

	// the filter keeps the order and the mark
	s.Type("le")
	s.WaitLibraryFilter("le", "War and Peace, Villette, Bleak House, Anna Karenina")
	librarySorted(s, libColTitle, libMarkDescending, "War and Peace, Villette, Bleak House, Anna Karenina")
	s.Type("o")
	s.WaitLibraryFilter("leo", "War and Peace, Anna Karenina")

	// sorting by another column keeps the filter
	s.Press("BSpace")
	s.WaitLibraryFilter("le", "War and Peace, Villette, Bleak House, Anna Karenina")
	s.Press("Right", "Right", "Right", "F4")
	v := librarySorted(s, libColGenre, libMarkAscending, "Anna Karenina, War and Peace, Bleak House, Villette")
	if v.Title != "Book list [le]" {
		t.Errorf("sorting changed the filter: %q", v.Title)
	}

	// switching the sort off keeps it too
	s.Press("F4", "F4")
	v = librarySorted(s, libColGenre, "", "Villette, Bleak House, Anna Karenina, War and Peace")
	if v.Title != "Book list [le]" {
		t.Errorf("switching the sort off changed the filter: %q", v.Title)
	}

	// and clearing the filter keeps the sort: by the genre again
	s.Press("F4")
	librarySorted(s, libColGenre, libMarkAscending, "Anna Karenina, War and Peace, Bleak House, Villette")
	s.Press("C-u")
	v = s.WaitLibraryFilter("", "Anna Karenina, War and Peace, Bleak House, Villette, Foundation")
	if !strings.HasSuffix(v.Header[libColGenre], libMarkAscending) {
		t.Errorf("clearing the filter took the sort mark: %q", v.Header)
	}
}

// Enter opens the book that is in the selected row after sorting.
func TestLibraryEnterAfterSorting(t *testing.T) {
	_, s := startStandardLibrary(t, Options{})

	s.Press("Right", "F4")
	librarySorted(s, libColTitle, libMarkAscending, "Anna Karenina, Bleak House, Foundation, Villette, War and Peace")
	// row 1 held the open book and holds Anna Karenina now
	s.WaitLibrarySelected("1", "Anna Karenina")
	s.Press("Enter")
	s.WaitTitle(libraryAnnaTitle)
	s.LibraryQuit()
}

// The filter and the sort order are kept when the dialog is closed and
// opened again, in the same run of the program, and the header shows the
// sort mark of that order (issue #69: a reopened dialog keeps its state
// rather than starting afresh). See also the next test.
func TestLibraryKeepsFilterAndOrderWhenReopened(t *testing.T) {
	_, s := startStandardLibrary(t, Options{})

	s.Press("Right", "F4", "F4")
	librarySorted(s, libColTitle, libMarkDescending, "War and Peace, Villette, Foundation, Bleak House, Anna Karenina")
	s.Type("le")
	s.WaitLibraryFilter("le", "War and Peace, Villette, Bleak House, Anna Karenina")
	s.Press("Escape")
	s.WaitTitle(libraryFoundationTitle)

	s.OpenLibrary()
	v := librarySorted(s, libColTitle, libMarkDescending, "War and Peace, Villette, Bleak House, Anna Karenina")
	if v.Title != "Book list [le]" {
		t.Errorf("the reopened library shows %q, want the filter it was closed with", v.Title)
	}
	// the selection starts at the first cell again
	s.WaitLibrarySelected("1", "Tolstoy, Leo")
	s.WaitLibraryStatus("Tolstoy, Leo")
}

// A reopened dialog that is still sorted says so in its header.
func TestLibraryReopenedShowsItsSortMark(t *testing.T) {
	_, s := startStandardLibrary(t, Options{})
	s.Press("Right", "F4", "F4")
	librarySorted(s, libColTitle, libMarkDescending, "War and Peace, Villette, Foundation, Bleak House, Anna Karenina")
	s.Press("Escape")
	s.WaitTitle(libraryFoundationTitle)

	s.OpenLibrary()
	librarySorted(s, libColTitle, libMarkDescending, "War and Peace, Villette, Foundation, Bleak House, Anna Karenina")

	// mark and order agree, so the next F4 goes on from there: descending
	// is followed by the default order without a mark
	s.Press("Right", "F4")
	librarySorted(s, libColTitle, "", libraryStandardOrder)
	s.Press("F4")
	librarySorted(s, libColTitle, libMarkAscending, "Anna Karenina, Bleak House, Foundation, Villette, War and Peace")
}

// Sorting does not depend on the case of the letters.
func TestLibrarySortIgnoresCase(t *testing.T) {
	lib := newLibrary(t,
		libBook{File: "a.fb2", First: "Ann", Last: "Author", Title: "apple"},
		libBook{File: "b.fb2", First: "Ann", Last: "Author", Title: "Banana"},
		libBook{File: "c.fb2", First: "Ann", Last: "Author", Title: "cherry"},
	)
	s := lib.Start("a.fb2", Options{})
	s.OpenLibrary()
	s.WaitLibraryTitles("apple, Banana, cherry")
	s.Press("Right", "F4", "F4")
	librarySorted(s, libColTitle, libMarkDescending, "cherry, Banana, apple")
}

// Books of one series are in the order of their numbers in the series, by
// their value: 2 before 10 (#36). The records of b and c have the number;
// that of a, the open book, gets it when the book is opened. A book of the
// series whose record has no number, as one of an earlier version, comes
// before the numbered ones.
func TestLibrarySortsASeriesByNumber(t *testing.T) {
	lib := newLibrary(t,
		libBook{File: "a.fb2", First: "Ann", Last: "Author", Title: "The Beginning", Sequence: "Saga", SeqNumber: 1},
		libBook{File: "b.fb2", First: "Ann", Last: "Author", Title: "A Middle", Sequence: "Saga", SeqNumber: 2, NumberInRecord: true},
		libBook{File: "c.fb2", First: "Ann", Last: "Author", Title: "An End", Sequence: "Saga", SeqNumber: 10, NumberInRecord: true},
		libBook{File: "d.fb2", First: "Ann", Last: "Author", Title: "Old Record", Sequence: "Saga", SeqNumber: 3, NoFile: true},
	)
	s := lib.Start("a.fb2", Options{})
	s.OpenLibrary()
	s.Press("Right", "Right", "Right", "F4")
	librarySorted(s, libColSequence, libMarkAscending, "Old Record, The Beginning, A Middle, An End")
	s.Press("F4")
	librarySorted(s, libColSequence, libMarkDescending, "An End, A Middle, The Beginning, Old Record")
}

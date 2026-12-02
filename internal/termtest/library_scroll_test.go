//go:build terminal

package termtest

import (
	"fmt"
	"strings"
	"testing"
)

// The library dialog with more books than fit on the screen. Issue #78.
//
// In a terminal of 80x24 the table shows 18 books at a time. Page Down moves
// the selection 18 rows down, and the list scrolls just far enough to show
// the selected row as its last one.

// libraryPage is the number of books the library shows at a time in a
// terminal of 80x24: the 24 rows without the frame, the header and the line
// under it, the scroll bar and the bottom line.
const libraryPage = 18

// libraryLongBooks returns a library of n books of one author with the
// titles "Tale 01", "Tale 02", ..., which is also the default order. For the
// filter:
//
//   - every fifth book (Tale 05, Tale 10, ...) has the genre "verse", the
//     others "prose";
//   - the first thirty books have the sequence "Saga", the others none.
func libraryLongBooks(n int) []libBook {
	books := make([]libBook, 0, n)
	for i := 1; i <= n; i++ {
		b := libBook{
			File:  fmt.Sprintf("tale-%02d.fb2", i),
			First: "Anna", Last: "Scribe", Title: libraryTale(i), Genre: "prose",
		}
		if i%5 == 0 {
			b.Genre = "verse"
		}
		if i <= 30 {
			b.Sequence = "Saga"
		}
		books = append(books, b)
	}
	return books
}

// libraryTale is the title of a book of the long library.
func libraryTale(i int) string {
	return fmt.Sprintf("Tale %02d", i)
}

// libraryTales returns the titles of the books first, first+step, ... up to
// last of the long library (down to last if step is negative), as
// libraryView.Titles has them.
func libraryTales(first, last, step int) string {
	var titles []string
	for i := first; (step > 0 && i <= last) || (step < 0 && i >= last); i += step {
		titles = append(titles, libraryTale(i))
	}
	return strings.Join(titles, ", ")
}

// startLongLibrary starts the program on the first book of a long library of
// n books in a terminal of 80x24, opens the library dialog and moves the
// selection to the Title column, so that the bottom line and the selected
// cell name the book of the selected row.
func startLongLibrary(t *testing.T, n int) (*library, *Session) {
	t.Helper()
	lib := newLibrary(t, libraryLongBooks(n)...)
	s := lib.Start("tale-01.fb2", Options{})
	s.OpenLibrary()
	s.Press("Right")
	s.WaitLibraryRows("", 1, libraryTales(1, min(n, libraryPage), 1), 1)
	return lib, s
}

// WaitLibraryRows waits until the library shows this filter in its title and
// exactly these books (see libraryView.Titles) in rows that are numbered
// from first on, with the cell of the Title column selected in the row
// selected, and the title of that book in the bottom line. It fails the test
// if the selected row is not one of the rows on the screen.
func (s *Session) WaitLibraryRows(filter string, first int, titles string, selected int) libraryView {
	s.t.Helper()

	list := strings.Split(titles, ", ")
	var numbers []string
	for i := range list {
		numbers = append(numbers, fmt.Sprint(first+i))
	}
	if selected < first || selected >= first+len(list) {
		s.t.Fatalf("the test expects row %d selected, which is not one of the rows %d to %d it expects on the screen",
			selected, first, first+len(list)-1)
	}
	selectedTitle := list[selected-first]

	title := "Book list [" + filter + "]"
	v := s.WaitLibrary(fmt.Sprintf("the title %q, the rows %d to %d with the books %q and %q in the bottom line",
		title, first, first+len(list)-1, titles, selectedTitle), func(v libraryView) bool {
		return v.Title == title && v.Titles() == titles &&
			strings.Join(v.Column(libColNumber), " ") == strings.Join(numbers, " ") &&
			v.Status == selectedTitle
	})
	s.WaitLibrarySelected(fmt.Sprint(selected), selectedTitle)
	return v
}

// The case of the issue: Page Down twice, then a filter that leaves nine
// books. The table went on drawing from row 20, which the list no longer
// had: no rows at all, and after Ctrl+U the rows 20 to 37 with the selection
// in row 9, off the screen.
func TestLibraryScrolledListThenShortFilter(t *testing.T) {
	_, s := startLongLibrary(t, 45)

	s.Press("PageDown")
	s.WaitLibraryRows("", 2, libraryTales(2, 19, 1), 19)
	s.Press("PageDown")
	s.WaitLibraryRows("", 20, libraryTales(20, 37, 1), 37)

	// nine books; the selection, which was past them, is in the last row
	s.Type("verse")
	s.WaitLibraryRows("verse", 1, libraryTales(5, 45, 5), 9)

	// the arrow keys move the selection where it can be seen
	s.Press("Up")
	s.WaitLibraryRows("verse", 1, libraryTales(5, 45, 5), 8)
	s.Press("Up", "Up", "Up", "Up", "Up", "Up", "Up")
	s.WaitLibraryRows("verse", 1, libraryTales(5, 45, 5), 1)
	s.Press("Down", "Down")
	s.WaitLibraryRows("verse", 1, libraryTales(5, 45, 5), 3)

	// all books again: the selection stays in its row, which is on the
	// screen
	s.Press("C-u")
	s.WaitLibraryRows("", 1, libraryTales(1, 18, 1), 3)

	// and the list scrolls as before
	s.Press("PageDown")
	s.WaitLibraryRows("", 4, libraryTales(4, 21, 1), 21)

	// Enter opens the book that is selected
	s.Press("Enter")
	s.WaitTitle("A.Scribe - " + libraryTale(21))
	s.LibraryQuit()
}

// The same with the filter cleared while the selection is in the last of
// the nine rows, as in the issue, and with a filter that is narrowed and
// widened letter by letter.
func TestLibraryScrolledListFilterTypedAndCleared(t *testing.T) {
	_, s := startLongLibrary(t, 45)

	s.Press("PageDown", "PageDown")
	s.WaitLibraryRows("", 20, libraryTales(20, 37, 1), 37)

	s.Type("verse")
	s.WaitLibraryRows("verse", 1, libraryTales(5, 45, 5), 9)
	s.Press("C-u")
	s.WaitLibraryRows("", 1, libraryTales(1, 18, 1), 9)

	// "sa" is in the sequence of the first thirty books; "saga 4" is in
	// nothing
	s.Press("PageDown", "PageDown", "PageDown")
	s.WaitLibraryRows("", 28, libraryTales(28, 45, 1), 45)
	s.Type("sa")
	s.WaitLibraryRows("sa", 13, libraryTales(13, 30, 1), 30)
	s.Type("ga 4")
	v := s.WaitLibrary("no books for the filter", func(v libraryView) bool {
		return v.Title == "Book list [saga 4]" && len(v.Rows) == 0 && v.Status == ""
	})
	if v.Titles() != "" {
		t.Errorf("the filter that matches nothing shows %q", v.Titles())
	}

	// the books come back with the first row selected, and on the screen
	s.Press("BSpace", "BSpace")
	s.WaitLibraryRows("saga", 1, libraryTales(1, 18, 1), 1)
	s.Press("C-u")
	s.WaitLibraryRows("", 1, libraryTales(1, 18, 1), 1)

	s.Press("Escape")
	s.WaitTitle("A.Scribe - " + libraryTale(1))
	s.LibraryQuit()
}

// A filter that leaves more books than fit on the screen, but fewer than
// the list was scrolled past: the last books fill the screen, with the
// selection in the last row.
func TestLibraryScrolledListThenLongFilter(t *testing.T) {
	_, s := startLongLibrary(t, 45)

	s.Press("PageDown", "PageDown", "PageDown")
	s.WaitLibraryRows("", 28, libraryTales(28, 45, 1), 45)

	s.Type("saga")
	s.WaitLibraryRows("saga", 13, libraryTales(13, 30, 1), 30)
	s.Press("Up")
	s.WaitLibraryRows("saga", 13, libraryTales(13, 30, 1), 29)

	// with all books the same rows stay on the screen
	s.Press("C-u")
	s.WaitLibraryRows("", 13, libraryTales(13, 30, 1), 29)

	s.Press("Escape")
	s.WaitTitle("A.Scribe - " + libraryTale(1))
	s.LibraryQuit()
}

// Deleting the last row of a list that is one book longer than the screen:
// the books that are left fit, and all of them are shown. The table went on
// drawing from the second row, and no key brought the first one back.
func TestLibraryDeleteLastRowOfScrolledList(t *testing.T) {
	lib, s := startLongLibrary(t, libraryPage+1)

	s.Press("PageDown", "PageDown")
	s.WaitLibraryRows("", 2, libraryTales(2, 19, 1), 19)

	libraryPressDelete(s)
	s.Press("Tab", "Space")
	s.WaitGone("Remove book")
	s.WaitLibraryRows("", 1, libraryTales(1, 18, 1), 18)
	if _, ok := lib.Records()["tale-19.fb2"]; ok {
		t.Error("the record of the deleted book is still there")
	}

	// the first row can be reached and seen
	s.Press("PageUp")
	s.WaitLibraryRows("", 1, libraryTales(1, 18, 1), 1)

	s.Press("Escape")
	s.WaitTitle("A.Scribe - " + libraryTale(1))
	s.LibraryQuit()
}

// Deleting the last row of a long list that is scrolled to its end: the
// list is one book shorter and still fills the screen. And deleting a row in
// the middle of the screen: the books below it move up, the selection stays
// in its row.
func TestLibraryDeleteInScrolledList(t *testing.T) {
	lib, s := startLongLibrary(t, 45)

	s.Press("PageDown", "PageDown", "PageDown")
	s.WaitLibraryRows("", 28, libraryTales(28, 45, 1), 45)

	libraryPressDelete(s)
	s.Press("Tab", "Space")
	s.WaitGone("Remove book")
	s.WaitLibraryRows("", 27, libraryTales(27, 44, 1), 44)

	s.Press("Up", "Up", "Up", "Up")
	s.WaitLibraryRows("", 27, libraryTales(27, 44, 1), 40)
	libraryPressDelete(s)
	s.Press("Tab", "Space")
	s.WaitGone("Remove book")
	// Tale 40 is gone: Tale 41 is in row 40 now, and the screen starts one
	// book earlier to stay full
	s.WaitLibraryRows("", 26, libraryTales(26, 39, 1)+", "+libraryTales(41, 44, 1), 40)

	if got := len(lib.Records()); got != 43 {
		t.Errorf("%d records, want 43", got)
	}
	s.Press("Escape")
	s.WaitTitle("A.Scribe - " + libraryTale(1))
	s.LibraryQuit()
}

// Sorting a list that is scrolled: the same rows stay on the screen with the
// books that are in them now, and the selection stays in its row.
func TestLibrarySortWhileScrolled(t *testing.T) {
	_, s := startLongLibrary(t, 45)

	s.Press("PageDown", "PageDown")
	s.WaitLibraryRows("", 20, libraryTales(20, 37, 1), 37)

	// by title, ascending: the order the list is in already, so only the
	// mark in the header shows that the key was handled
	s.Press("F4")
	librarySorted(s, libColTitle, libMarkAscending, libraryTales(20, 37, 1))
	s.WaitLibraryRows("", 20, libraryTales(20, 37, 1), 37)

	// descending: row 20 has the book that was in row 26, row 37 Tale 09
	s.Press("F4")
	librarySorted(s, libColTitle, libMarkDescending, libraryTales(26, 9, -1))
	s.WaitLibraryRows("", 20, libraryTales(26, 9, -1), 37)

	// a filter in that order, and back
	s.Type("verse")
	s.WaitLibraryRows("verse", 1, libraryTales(45, 5, -5), 9)
	s.Press("C-u")
	s.WaitLibraryRows("", 1, libraryTales(45, 28, -1), 9)

	// the default order again
	s.Press("F4")
	librarySorted(s, libColTitle, "", libraryTales(1, 18, 1))
	s.WaitLibraryRows("", 1, libraryTales(1, 18, 1), 9)

	s.Press("Escape")
	s.WaitTitle("A.Scribe - " + libraryTale(1))
	s.LibraryQuit()
}

// A dialog that is opened again starts at the first row, wherever the list
// was scrolled to before; the filter it keeps does not change that.
func TestLibraryScrollIsForgottenWhenReopened(t *testing.T) {
	_, s := startLongLibrary(t, 45)

	s.Press("PageDown", "PageDown")
	s.WaitLibraryRows("", 20, libraryTales(20, 37, 1), 37)
	s.Press("Escape")
	s.WaitTitle("A.Scribe - " + libraryTale(1))

	s.OpenLibrary()
	s.Press("Right")
	s.WaitLibraryRows("", 1, libraryTales(1, 18, 1), 1)

	s.Press("PageDown", "PageDown", "PageDown")
	s.WaitLibraryRows("", 28, libraryTales(28, 45, 1), 45)
	s.Type("verse")
	s.WaitLibraryRows("verse", 1, libraryTales(5, 45, 5), 9)
	s.Press("Escape")
	s.WaitTitle("A.Scribe - " + libraryTale(1))

	s.OpenLibrary()
	s.Press("Right")
	s.WaitLibraryRows("verse", 1, libraryTales(5, 45, 5), 1)

	s.Press("Escape")
	s.WaitTitle("A.Scribe - " + libraryTale(1))
	s.LibraryQuit()
}

// A terminal that gets taller shows more of a scrolled list: the books above
// the ones that were on the screen, down to all of them. One that gets
// shorter keeps the selected row on the screen.
func TestLibraryResizeWhileScrolled(t *testing.T) {
	_, s := startLongLibrary(t, 45)

	s.Press("PageDown", "PageDown", "PageDown")
	s.WaitLibraryRows("", 28, libraryTales(28, 45, 1), 45)

	// 34 rows: 28 books on the screen
	s.Resize(80, 34)
	s.WaitLibraryRows("", 18, libraryTales(18, 45, 1), 45)

	// 60 rows: room for all 45
	s.Resize(80, 60)
	s.WaitLibraryRows("", 1, libraryTales(1, 45, 1), 45)

	// back: the list was not scrolled, and the selected row would be far
	// below the screen
	s.Resize(80, 24)
	s.WaitLibraryRows("", 28, libraryTales(28, 45, 1), 45)

	// 20 rows: 14 books. The selected row, the last but one, stays on the
	// screen as its last row; the last book has no room.
	s.Press("Up")
	s.WaitLibraryRows("", 28, libraryTales(28, 45, 1), 44)
	s.Resize(80, 20)
	s.WaitLibraryRows("", 31, libraryTales(31, 44, 1), 44)

	// back: four rows more, for three books above and the last one below
	s.Resize(80, 24)
	s.WaitLibraryRows("", 28, libraryTales(28, 45, 1), 44)

	// 17 rows, the least the program works in: 11 books
	s.Resize(80, 17)
	s.WaitLibraryRows("", 34, libraryTales(34, 44, 1), 44)
	s.Resize(80, 24)
	s.WaitLibraryRows("", 28, libraryTales(28, 45, 1), 44)

	s.Press("Escape")
	s.WaitTitle("A.Scribe - " + libraryTale(1))
	s.LibraryQuit()
}

// libraryBars tells which scroll bars the library on a screen of cols x rows
// has: the one of the rows has its arrows in the last column of the table,
// the one of the columns in its last row. With both, the cell where they
// meet is empty.
func libraryBars(screen []string, cols, rows int) (rowsBar, colsBar bool) {
	if len(screen) != rows {
		return false, false
	}
	cell := func(x, y int) string {
		if r := []rune(screen[y]); x < len(r) {
			return string(r[x])
		}
		return ""
	}
	bar, bottom := cols-2, rows-3
	colsBar = cell(1, bottom) == "◄"
	switch {
	case colsBar && cell(bar, bottom) == " ":
		rowsBar = cell(bar, 1) == "▲" && cell(bar, bottom-1) == "▼"
	case colsBar:
		colsBar = cell(bar, bottom) == "►"
	default:
		rowsBar = cell(bar, 1) == "▲" && cell(bar, bottom) == "▼"
	}
	return rowsBar, colsBar
}

// A scroll bar is on the screen only while there is something to scroll
// (#113): the one of the rows while not every book has a row, the one of the
// columns while not every column is there in full. The terminal is
// libWideCols wide for every column, 80 for fewer; the standard library has
// five books, the long one twenty, one more than 24 rows hold without the
// bar of the columns. Where a bar is not, the table is.
func TestLibraryScrollBarsOnlyWhereNeeded(t *testing.T) {
	for _, c := range []struct {
		name             string
		books            int // 0 for the standard library
		cols             int
		rowsBar, colsBar bool
	}{
		{"everything fits", 0, libWideCols, false, false},
		{"the columns do not fit", 0, 80, false, true},
		{"the rows do not fit", 20, libWideCols, true, false},
		{"neither fits", 20, 80, true, true},
		// 19 books have rows without the bar of the columns, the last one
		// in the row where that bar would be
		{"the last row of the table shows a book", 19, libWideCols, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			opts := Options{Cols: c.cols, Rows: 24}
			var s *Session
			if c.books == 0 {
				_, s = startStandardLibrary(t, opts)
			} else {
				lib := newLibrary(t, libraryLongBooks(c.books)...)
				s = lib.Start("tale-01.fb2", opts)
				s.OpenLibrary()
			}
			screen := s.waitFor(fmt.Sprintf("the bar of the rows: %v, of the columns: %v", c.rowsBar, c.colsBar), func(screen []string) bool {
				rowsBar, colsBar := libraryBars(screen, c.cols, 24)
				return rowsBar == c.rowsBar && colsBar == c.colsBar
			})

			bottom := screen[24-3]
			if !c.colsBar && strings.ContainsAny(bottom, "◄►░■") {
				t.Errorf("the last row of the table has a part of the bar of the columns: %q", bottom)
			}
			if c.books == 19 && !strings.Contains(bottom, libraryTale(19)) {
				t.Errorf("the last row of the table is %q, want the last book", bottom)
			}
			v, _ := parseLibrary(screen)
			if !c.colsBar && v.Header[len(v.Header)-1] != "FilePath" {
				t.Errorf("the names of the columns are %q, want all of them", v.Header)
			}
			s.LibraryQuit()
		})
	}
}

// A click where a scroll bar would be, while it is not drawn, does nothing a
// bar does (#113): where the arrow up would be is the name of the last
// column, which sorts the list, and where the arrow left would be is below
// the last book, which takes no click.
func TestLibraryNoBarTakesNoClick(t *testing.T) {
	_, s := startStandardLibrary(t, Options{Cols: libWideCols, Rows: 24})
	s.Press("Down")
	s.WaitLibrarySelected("2", "Bronte, Charlott")

	before := s.Screen()
	readerMouse(s, 0, 2, 22)
	s.LibraryUnchanged(before)

	// the mark of the order is at the right end of the wide column
	readerMouse(s, 0, libWideCols-1, 2)
	s.WaitLibrary("the list sorted by FilePath", func(v libraryView) bool {
		if len(v.Header) <= libColFilePath {
			return false
		}
		name := v.Header[libColFilePath]
		return strings.HasPrefix(name, "FilePath") && strings.HasSuffix(name, libMarkAscending)
	})
	// the second row is still selected: an arrow up would have moved it
	s.WaitLibrarySelected("2", "Dickens, Charles")
	s.LibraryQuit()
}

//go:build terminal

package termtest

import (
	"strings"
	"testing"
)

// The right edge of the table in a real terminal (#160). The display's own
// tests make the same moves on a screen of their own; these send what a
// terminal sends, a mouse report at its last column and a change of its
// size, and read what it shows.

// libHeader returns the names of the columns of a view joined with spaces,
// without the mark of the order.
func libHeader(v libraryView) string {
	names := strings.Join(v.Header, " ")
	return strings.NewReplacer(libMarkAscending, "", libMarkDescending, "").Replace(names)
}

// At 80 columns the last cell of the table, the terminal's column 79, is the
// line after Genre, and no cell of Lang is on the screen. A click there in a
// row selects Genre of that row and does not move the table; one there in
// the names of the columns sorts by Genre. Goes red, with Lang selected and
// the table moved one column, if the line in the last cell is taken for the
// column after it again, as it was before #160.
func TestLibraryClickInTheLastCellOfTheTable(t *testing.T) {
	_, s := startStandardLibrary(t, Options{Cols: 80, Rows: 24})
	const shown = "# Author Title Done Sequence Genre"
	if v := s.WaitLibrary("Genre the last column", nil); libHeader(v) != shown {
		t.Fatalf("the names of the columns are %q, want %q", libHeader(v), shown)
	}

	readerMouse(s, 0, 79, 4)
	s.WaitLibrarySelected("1", "sf")
	if v := s.WaitLibrary("the status sf", func(v libraryView) bool { return v.Status == "sf" }); libHeader(v) != shown {
		t.Errorf("after a click in the last cell of a row the names of the columns are %q, want %q", libHeader(v), shown)
	}

	readerMouse(s, 0, 79, 2)
	s.WaitLibrary("sorted by Genre", func(v libraryView) bool {
		if len(v.Header) <= libColGenre {
			return false
		}
		name := v.Header[libColGenre]
		return strings.HasPrefix(name, "Genre") && strings.HasSuffix(name, libMarkAscending)
	})
	s.WaitLibraryTitles("Anna Karenina, War and Peace, Bleak House, Villette, Foundation")
	s.LibraryQuit()
}

// The selected column stays on the screen in full when the scroll bar of the
// rows comes and takes a cell: at 80x25 the 19 books of the long library
// have a row each and Genre, selected, fills the table to its last cell; at
// 80x24 they do not, the bar of the rows is there, and the table moves one
// column so that Genre is still there in full. A filter that leaves ten
// books takes the bar away, and clearing it brings it back with the same
// move. Goes red, with the header unchanged and Genre losing its last cell
// under the bar, if the column is fitted only when the selection moves.
func TestLibrarySelectedLastColumnWhenTheRowsBarComes(t *testing.T) {
	lib := newLibrary(t, libraryLongBooks(19)...)
	s := lib.Start("tale-01.fb2", Options{Cols: 80, Rows: 25})
	s.OpenLibrary()
	s.Press("Right", "Right", "Right", "Right")
	s.WaitLibrarySelected("1", "prose")
	const genre = "# Author Title Done Sequence Genre"
	if v := s.WaitLibrary("Genre selected", nil); libHeader(v) != genre {
		t.Fatalf("with Genre selected at 80x25 the names of the columns are %q, want %q", libHeader(v), genre)
	}

	const moved = "# Title Done Sequence Genre Lang Added"
	s.Resize(80, 24)
	s.WaitLibrary("the table moved for the bar of the rows", func(v libraryView) bool { return libHeader(v) == moved })
	s.WaitLibrarySelected("1", "prose")

	// the table stays where it was while Genre is in full; Home and the
	// arrows bring it back to its first column
	s.Type("Tale 1")
	s.WaitLibrary("ten books", func(v libraryView) bool { return len(v.Rows) == 10 })
	s.Press("Home", "Right", "Right", "Right", "Right")
	s.WaitLibrary("ten books, Genre the last column", func(v libraryView) bool {
		return len(v.Rows) == 10 && libHeader(v) == genre
	})
	s.Press("C-u")
	s.WaitLibrary("the filter cleared, the table moved again", func(v libraryView) bool {
		return v.Title == "Book list []" && libHeader(v) == moved
	})
	s.WaitLibrarySelected("1", "prose")
	s.LibraryQuit()
}

//go:build terminal

package termtest

import (
	"fmt"
	"testing"
)

// The filter of the library dialog. Issue #59, "Filter".

// Typing letters narrows the list with every letter and shows the filter in
// the title of the dialog.
func TestLibraryFilterNarrowsAsYouType(t *testing.T) {
	_, s := startStandardLibrary(t, Options{})

	// "l" and "le" are in every book but Foundation, "leo" only in Tolstoy's
	s.Type("l")
	s.WaitLibraryFilter("l", "Villette, Bleak House, Anna Karenina, War and Peace")
	s.Type("e")
	s.WaitLibraryFilter("le", "Villette, Bleak House, Anna Karenina, War and Peace")
	s.Type("o")
	v := s.WaitLibraryFilter("leo", "Anna Karenina, War and Peace")

	// the rows that are left are numbered from 1 again
	if got := v.Column(libColNumber); len(got) != 2 || got[0] != "1" || got[1] != "2" {
		t.Errorf("the rows are numbered %q, want 1 and 2", got)
	}

	s.Press("C-u")
	s.WaitLibraryFilter("", libraryStandardOrder)
	s.Type("war")
	s.WaitLibraryFilter("war", "War and Peace")
}

// The filter looks at the first and the last name of the author, the title,
// the sequence, the genre and the file path, without regard to case. Every
// word here is in that one field of one book only.
func TestLibraryFilterMatchesEveryField(t *testing.T) {
	_, s := startStandardLibrary(t, Options{})

	for _, c := range []struct{ field, filter, titles string }{
		{"first name", "ISAAC", "Foundation"},
		{"first name", "isaac", "Foundation"},
		{"last name", "dICKens", "Bleak House"},
		{"title", "KAREN", "Anna Karenina"},
		{"title", "war", "War and Peace"},
		{"sequence", "Chanc", "Bleak House"},
		{"sequence", "TRANTOR", "Foundation"},
		{"genre", "ROMAN", "Villette"},
		{"genre", "history", "War and Peace"},
		{"file path", "ZZZ", "Villette"},
		{"file path", "peace.FB2", "War and Peace"},
		// the extension is in the path of every book
		{"file path", ".fb2", libraryStandardOrder},
		// two fields of two books: a title and a first name
		{"title and first name", "LE", "Villette, Bleak House, Anna Karenina, War and Peace"},
	} {
		s.Type(c.filter)
		v := s.WaitLibrary(c.field+": the filter "+c.filter, func(v libraryView) bool {
			return v.Title == "Book list ["+c.filter+"]"
		})
		if !s.LibraryShows(v, c.titles) {
			t.Errorf("%s: the filter %q shows %q, want %q", c.field, c.filter, v.Titles(), c.titles)
		}
		s.Press("C-u")
		s.WaitLibraryFilter("", libraryStandardOrder)
	}
}

// A space can be typed; Backspace removes one character, with either of the
// two codes a terminal may send for it; Ctrl+U clears the filter.
func TestLibraryFilterEditing(t *testing.T) {
	_, s := startStandardLibrary(t, Options{})

	s.Type("leo")
	s.WaitLibraryFilter("leo", "Anna Karenina, War and Peace")

	// Backspace as most terminals send it (0x7F): the list grows again
	s.Press("BSpace")
	s.WaitLibraryFilter("le", "Villette, Bleak House, Anna Karenina, War and Peace")
	// Backspace as the others send it (0x08, the same as Ctrl+H)
	s.Press("C-h")
	s.WaitLibraryFilter("l", "Villette, Bleak House, Anna Karenina, War and Peace")
	s.Press("C-h")
	v := s.WaitLibraryFilter("", libraryStandardOrder)

	// with nothing left to remove, both do nothing
	before := s.Screen()
	s.Press("BSpace", "C-h", "C-u")
	s.LibraryUnchanged(before)
	if v.Title != "Book list []" {
		t.Errorf("the title = %q", v.Title)
	}

	// a space is a character of the filter like any other
	s.Type("and")
	s.WaitLibraryFilter("and", "War and Peace")
	s.Press("Space")
	s.WaitLibraryFilter("and ", "War and Peace")
	s.Type("p")
	s.WaitLibraryFilter("and p", "War and Peace")
	s.Press("BSpace")
	s.Press("Space")
	// "and  " with two spaces is in no book
	s.WaitLibraryFilter("and  ", "")
	s.Press("BSpace", "BSpace")
	s.WaitLibraryFilter("and", "War and Peace")

	s.Press("C-u")
	s.WaitLibraryFilter("", libraryStandardOrder)
}

// When the filter leaves fewer rows than the selected one, the selection
// moves into the list, and Enter opens the row that is shown as selected.
// (Before #45 the program crashed here.)
func TestLibraryFilterKeepsTheSelectionInTheList(t *testing.T) {
	_, s := startStandardLibrary(t, Options{})

	s.Press("Down", "Down", "Down", "Down")
	s.WaitLibraryStatus("Tolstoy, Leo")
	s.WaitLibrarySelected("5", "Tolstoy, Leo")

	s.Type("dick")
	s.WaitLibraryFilter("dick", "Bleak House")
	s.WaitLibrarySelected("1", "Dickens, Charles")
	s.WaitLibraryStatus("Dickens, Charles")

	s.Press("Enter")
	s.WaitTitle(libraryBleakTitle)
	s.LibraryQuit()
}

// The same with a selection in the middle and a filter that leaves two rows:
// the selection goes to the last of them.
func TestLibraryFilterMovesTheSelectionToTheLastRow(t *testing.T) {
	_, s := startStandardLibrary(t, Options{})

	s.Press("Down", "Down", "Down", "Right")
	s.WaitLibraryStatus("Anna Karenina")

	// Asimov and Tolstoy's "War and Peace" have an "ac"; row 4 is gone
	s.Type("ac")
	s.WaitLibraryFilter("ac", "Foundation, War and Peace")
	s.WaitLibrarySelected("2", "War and Peace")
	s.WaitLibraryStatus("War and Peace")

	s.Press("Enter")
	s.WaitTitle("[11%] [7/63] L.Tolstoy - War and Peace")
	s.LibraryQuit()
}

// The filter does not look in the language: a code of two letters would
// match half of the titles and paths (#161).
func TestLibraryFilterDoesNotLookInTheLanguage(t *testing.T) {
	_, s := startStandardLibrary(t, Options{})

	s.Type("oxendict")
	if v := s.WaitLibraryFilter("oxendict", ""); len(v.Rows) != 0 {
		t.Errorf("the language of Bleak House is matched: %q", v.Rows)
	}
	s.Press("C-u")
	s.WaitLibraryFilter("", libraryStandardOrder)
	s.LibraryQuit()
}

// A filter that matches nothing shows an empty list, and clearing it brings
// every book back in the same order.
func TestLibraryFilterThatMatchesNothing(t *testing.T) {
	lib, s := startStandardLibrary(t, Options{})

	s.Type("qq")
	v := s.WaitLibraryFilter("qq", "")
	if len(v.Rows) != 0 {
		t.Errorf("rows with a filter that matches nothing: %q", v.Rows)
	}
	if got := len(v.Header); got < 6 {
		t.Errorf("the header is gone: %q", v.Header)
	}

	s.Press("C-u")
	s.WaitLibraryFilter("", libraryStandardOrder)

	// the same with Backspace
	s.Type("qq")
	s.WaitLibraryFilter("qq", "")
	s.Press("BSpace", "BSpace")
	s.WaitLibraryFilter("", libraryStandardOrder)

	if got := lib.RecordFiles(); got != libraryStandardFiles {
		t.Errorf("records = %q, want %q", got, libraryStandardFiles)
	}
}

// After a filter that matched nothing is cleared, a row is selected again,
// so that Enter and Delete work on it.
func TestLibrarySelectionAfterAFilterThatMatchedNothing(t *testing.T) {
	_, s := startStandardLibrary(t, Options{})

	s.Press("Down", "Right")
	s.WaitLibraryStatus("Villette")
	s.Type("qq")
	s.WaitLibraryFilter("qq", "")
	s.Press("C-u")
	s.WaitLibraryFilter("", libraryStandardOrder)

	// some row is selected, and Enter opens it: not the open book, which is
	// in row 1 and would only close the dialog as well
	row, _, ok := s.LibrarySelected()
	if !ok {
		t.Fatal("no cell is selected after the filter was cleared")
	}
	s.Press("Home", "Right")
	want := map[string]string{
		"2": "C.Bronte - Villette", "3": "C.Dickens - Bleak House",
		"4": "L.Tolstoy - Anna Karenina", "5": "L.Tolstoy - War and Peace",
	}[row]
	if want == "" {
		// row 1: move off the open book
		s.Press("Down")
		want = "C.Bronte - Villette"
	}
	s.Press("Enter")
	s.WaitTitle(want)
}

// The bottom line shows the text of the selected cell also after the list
// has changed under the selection: when a filter, a sort or a delete puts
// another book into the selected row.
func TestLibraryBottomLineAfterTheListChanges(t *testing.T) {
	t.Run("filter", func(t *testing.T) {
		_, s := startStandardLibrary(t, Options{})
		s.Press("Right")
		s.WaitLibraryStatus("Foundation")
		s.Type("leo")
		s.WaitLibraryFilter("leo", "Anna Karenina, War and Peace")
		s.WaitLibrarySelected("1", "Anna Karenina")
		s.WaitLibraryStatus("Anna Karenina")
	})
	t.Run("sort", func(t *testing.T) {
		_, s := startStandardLibrary(t, Options{})
		s.Press("Right")
		s.WaitLibraryStatus("Foundation")
		s.Press("F4")
		s.WaitLibraryTitles("Anna Karenina, Bleak House, Foundation, Villette, War and Peace")
		s.WaitLibrarySelected("1", "Anna Karenina")
		s.WaitLibraryStatus("Anna Karenina")
	})
	t.Run("delete", func(t *testing.T) {
		_, s := startStandardLibrary(t, Options{})
		s.Press("Down", "Right")
		s.WaitLibraryStatus("Villette")
		libraryPressDelete(s)
		s.Press("Tab", "Space")
		s.WaitLibraryTitles("Foundation, Bleak House, Anna Karenina, War and Peace")
		s.WaitLibrarySelected("2", "Bleak House")
		s.WaitLibraryStatus("Bleak House")
	})
}

// LibraryShows holds a book that the filter finds through its path to the
// place the order of the library gives it, not to any place: here Beta,
// whose file name holds the filter, comes before Gamma, by its author. The
// program is not started; the views are made up.
func TestLibraryShowsPlacesBooksFoundThroughTheirPath(t *testing.T) {
	lib := newLibrary(t,
		libBook{File: "alpha.fb2", First: "A", Last: "Aaa", Title: "Alpha"},
		libBook{File: "zq-beta.fb2", First: "B", Last: "Bbb", Title: "Beta"},
		libBook{File: "gamma.fb2", First: "C", Last: "Ccc", Title: "Gamma zq"},
	)
	s := &Session{t: t, Dir: lib.Dir, ConfDir: lib.ConfDir}
	view := func(titles ...string) libraryView {
		v := libraryView{Title: "Book list [zq]", Header: []string{"#", "Author", "Title"}}
		for i, title := range titles {
			v.Rows = append(v.Rows, []string{fmt.Sprint(i + 1), "", title})
		}
		return v
	}

	if !s.LibraryShows(view("Beta", "Gamma zq"), "Gamma zq") {
		t.Error("the books in the order of the library are not taken")
	}
	if s.LibraryShows(view("Gamma zq", "Beta"), "Gamma zq") {
		t.Error("a book found through its path is taken at the wrong place")
	}
	if s.LibraryShows(view("Gamma zq"), "Gamma zq") {
		t.Error("a list without the book found through its path is taken")
	}
	// sorted by title, descending
	v := view("Gamma zq", "Beta")
	v.Header[2] = "Title" + libMarkDescending
	if !s.LibraryShows(v, "Gamma zq") {
		t.Error("the books in the order of the sorted library are not taken")
	}
}

// LibraryShows finds the books whose path holds the filter as the program
// does, with letter case folded fully (issue #152, item 9): the filter
// STRASS is in the file name straße.fb2, so the program shows Alpha, which
// no word of the test names. Goes red if the helper only lowers the case
// (strings.ToLower keeps ß, so "straße" does not hold "strass"): it would
// then take Alpha for a book that must not be shown. The program is not
// started; the view is made up.
func TestLibraryShowsFoldsCaseAsTheFilterDoes(t *testing.T) {
	lib := newLibrary(t,
		libBook{File: "straße.fb2", First: "A", Last: "Aaa", Title: "Alpha"},
		libBook{File: "beta.fb2", First: "B", Last: "Bbb", Title: "Beta"},
	)
	s := &Session{t: t, Dir: lib.Dir, ConfDir: lib.ConfDir}
	v := libraryView{
		Title:  "Book list [STRASS]",
		Header: []string{"#", "Author", "Title"},
		Rows:   [][]string{{"1", "", "Alpha"}},
	}
	if !s.LibraryShows(v, "") {
		t.Error("a book whose path holds the filter with its case folded is not taken")
	}
	v.Rows = append(v.Rows, []string{"2", "", "Beta"})
	if s.LibraryShows(v, "") {
		t.Error("a book that the filter does not find is taken")
	}
}

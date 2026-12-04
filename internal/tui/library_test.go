package tui

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/harleypig/termreader/internal/app"
	"github.com/harleypig/termreader/internal/common"
	"github.com/harleypig/termreader/internal/db"
	"github.com/harleypig/termreader/internal/testsupport"
)

// The whole screen of the library in a terminal of 60x17: the frame with the
// title, the names of the columns, the books with their numbers, the scroll
// bar of the columns, and the selected cell in full under the table. All
// five books have a row, so there is no scroll bar of the rows, and the last
// column has its cell (#113).
func TestLibraryScreen(t *testing.T) {
	o := standardLibrary()
	o.cols, o.rows = 60, 17
	s := openLibrary(t, o)

	want := []string{
		"╔Book list []══════════════════════════════════════════════╗",
		"║#│Author          │Title                    │ Done│Sequenc║",
		"║─┼────────────────┼─────────────────────────┼─────┼───────║",
		"║1│Asimov, Isaac   │Foundation               │  50%│Trantor║",
		"║2│Bronte, Charlott│Villette                 │ 100%│       ║",
		"║3│Dickens, Charles│Bleak House              │   1%│Chancer║",
		"║4│Tolstoy, Leo    │Anna Karenina            │  26%│Russia ║",
		"║5│Tolstoy, Leo    │War and Peace            │  11%│Epics  ║",
		"║                                                          ║",
		"║                                                          ║",
		"║                                                          ║",
		"║                                                          ║",
		"║                                                          ║",
		"║                                                          ║",
		"║◄■░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░►║",
		"║Asimov, Isaac                                             ║",
		"╚F1 help  Esc back═════════════════════════════════════════╝",
	}
	if got := s.screen(); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the screen is\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	s.checkLaidOutFrame()

	// The selected cell, all of it, is in reverse video, and nothing else
	// selects a colour.
	content := s.display.View().Content
	if want := "│\x1b[7mAsimov, Isaac   \x1b[m│"; !strings.Contains(content, want) || strings.Count(content, "\x1b") != 2 {
		t.Errorf("the screen does not show the selected cell, and only it, in reverse video: %q", content)
	}
	s.wantSelected("1", "Asimov, Isaac", "Asimov, Isaac")

	// Escape closes the library, and the reader is as it was.
	s.press("Escape")
	if s.display.libraryOpen {
		t.Fatal("Escape did not close the library")
	}
	if got := s.title(); got != standardReaderTitle {
		t.Errorf("after the library the title of the reader is %q, want %q", got, standardReaderTitle)
	}
}

// The selected cell follows the arrows, and the line under the table shows
// its whole text: Home and End go to the first and the last column, Page
// Down and Page Up move by a page of rows.
func TestLibrarySelectionFollowsTheKeys(t *testing.T) {
	s := openLibrary(t, standardLibrary())

	for i, step := range []struct{ key, row, cell, status string }{
		// the whole name, although the column cuts it
		{"Down", "2", "Bronte, Charlott", "Bronte, Charlotte"},
		{"Right", "2", "Villette", "Villette"},
		{"Right", "2", "100%", "100%"},
		{"Down", "3", "1%", "1%"},
		{"Up", "2", "100%", "100%"},
		{"Left", "2", "Villette", "Villette"},
		{"Home", "2", "Bronte, Charlott", "Bronte, Charlotte"},
		{"Right", "2", "Villette", "Villette"},
		// five books are less than a page: to the last and the first book
		{"PageDown", "5", "War and Peace", "War and Peace"},
		{"PageUp", "1", "Foundation", "Foundation"},
		{"Left", "1", "Asimov, Isaac", "Asimov, Isaac"},
		// at the edges nothing moves
		{"Left", "1", "Asimov, Isaac", "Asimov, Isaac"},
		{"Up", "1", "Asimov, Isaac", "Asimov, Isaac"},
		{"PageUp", "1", "Asimov, Isaac", "Asimov, Isaac"},
	} {
		s.press(step.key)
		s.wantSelected(step.row, step.cell, step.status)
		if t.Failed() {
			t.Fatalf("after step %d, %s", i, step.key)
		}
	}
	if got := s.titles(); got != standardOrder {
		t.Errorf("the list changed: %q", got)
	}
}

// The columns that do not fit into the window are reached with the right
// arrow, the table moving sideways no further than it must, and the left
// arrow brings the first ones back. End goes to the last column, which is
// wider than the window.
func TestLibraryColumnsThatDoNotFit(t *testing.T) {
	s := openLibrary(t, standardLibrary())
	// Genre is the last column that has room
	const first = "# Author Title Done Sequence Genre"
	if got := strings.Join(s.header(), " "); got != first {
		t.Fatalf("the names of the columns in 80 columns are %q, want %q", got, first)
	}

	// Lang is not on the screen: the table moves by one column, so that it
	// is there in full. Villette's language is cut in the cell and whole
	// under the table.
	s.press("Right", "Right", "Right", "Right", "Right")
	if got := strings.Join(s.header(), " "); got != "# Title Done Sequence Genre Lang Added" {
		t.Errorf("with Lang selected the columns are %q", got)
	}
	s.wantSelected("1", "en", "en")
	s.press("Down")
	s.wantSelected("2", "en-GB", "en-GB-oxendict")

	// Foundation's time was saved with an offset; it shows as the same time
	// saved in UTC would.
	s.press("Up", "Right")
	added := testsupport.ShownTime("2023-03-03T10:00:00Z")
	if got := strings.Join(s.header(), " "); got != "# Done Sequence Genre Lang Added Completed Fil" {
		t.Errorf("with Added selected the columns are %q", got)
	}
	s.wantSelected("1", added, added)

	s.press("Down", "Right")
	if got := strings.Join(s.header(), " "); got != "# Done Sequence Genre Lang Added Completed Fil" || s.status() != testsupport.ShownTime("2020-06-06T10:00:00Z") {
		t.Errorf("with Completed selected the columns are %q and the line is %q", got, s.status())
	}
	s.checkLaidOutFrame()

	// the path of the file, without as many of its directories as it takes
	// for the 78 cells of the line: the directory of a test has a long name
	// on some systems
	s.press("Right")
	file := s.file("zzz.fb2")
	if got := strings.Join(s.header(), " "); got != "# FilePath" || s.status() != s.underTable(file) {
		t.Errorf("with FilePath selected the columns are %q and the line is %q", got, s.status())
	}
	before := s.display
	s.press("Right")
	if !reflect.DeepEqual(s.display, before) {
		t.Errorf("Right in the last column changed the library")
	}

	s.press("Left", "Left", "Left", "Left", "Left", "Left", "Left", "Left")
	if got := strings.Join(s.header(), " "); got != first || s.status() != "Bronte, Charlotte" {
		t.Errorf("back in the first column the columns are %q and the line is %q", got, s.status())
	}

	s.press("End")
	if got := strings.Join(s.header(), " "); got != "# FilePath" {
		t.Errorf("after End the columns are %q", got)
	}
	s.press("Home")
	if got := strings.Join(s.header(), " "); got != first {
		t.Errorf("after Home the columns are %q", got)
	}
}

// A column the arrows select is on the screen in full: the lines between
// the columns count for the room they take. In 51 columns the table has 47
// cells for its columns: Author and Title with the line after each leave 4
// for Done, which is 5 wide, so the table moves by one column.
func TestLibrarySelectedColumnInFull(t *testing.T) {
	o := standardLibrary()
	o.cols, o.rows = 51, 24
	s := openLibrary(t, o)
	s.press("Right", "Right")
	if got := strings.Join(s.header(), " "); got != "# Title Done Sequence" {
		t.Errorf("with Done selected in 51 columns the names are %q", got)
	}
	s.wantSelected("1", "50%", "50%")
	s.checkLaidOutFrame()

	// and back to the first column, the table with it
	s.press("Left", "Left")
	if got := strings.Join(s.header(), " "); !strings.HasPrefix(got, "# Author Title") {
		t.Errorf("with Author selected again the names are %q", got)
	}
}

// A path that is longer than the line under the table keeps the name of its
// file there: its directories are left out from the front, as many as it
// takes, the mark of a book whose file is gone staying in front of it.
func TestLibraryLongPathKeepsTheName(t *testing.T) {
	deep := strings.Repeat("a-directory-with-a-long-name/", 4) + "the-name-of-the-book.fb2"
	o := bookOptions{
		records: []common.BookRecord{
			{FilePath: filepath.FromSlash(deep), FirstName: "Ann", LastName: "Aaberg", Title: "Deep"},
			{FilePath: "book.fb2", FirstName: "Jane", LastName: "Doe", Title: "The Long Sample"},
		},
		gone: []string{filepath.FromSlash(deep)},
	}
	s := openLibrary(t, o)
	s.press("End")

	sep := string(filepath.Separator)
	got := s.status()
	if !strings.HasPrefix(got, app.GoneStatus+"..."+sep) || !strings.HasSuffix(got, sep+"the-name-of-the-book.fb2") {
		t.Errorf("the line under the table is %q, want the mark, %q and the name of the file", got, "..."+sep)
	}
	if width := s.display.cells.StringWidth(got); width > s.display.statusWidth() {
		t.Errorf("the line under the table is %d cells wide, more than its %d", width, s.display.statusWidth())
	}
}

// In a list that is longer than the window Page Down and Page Up move the
// selection by a page, 18 rows in a terminal of 24, and the list moves no
// further than it takes to show the selected row. The numbers of the rows
// are as wide as the largest one.
func TestLibraryPagesThroughALongList(t *testing.T) {
	s := openLibrary(t, manyBooks(45))
	s.press("Right")
	if got := s.numbers(); !strings.HasPrefix(got, "1, 2, ") || !strings.HasSuffix(got, ", 18") {
		t.Fatalf("the rows of the first page are numbered %q", got)
	}
	if got := s.text()[2]; !strings.HasPrefix(got, " 1│Scribe, Anna") {
		t.Errorf("the first row is %q, want its number in two cells", got)
	}

	for i, step := range []struct {
		key         string
		first, last int
		selected    int
	}{
		{"PageDown", 2, 19, 19},
		{"PageDown", 20, 37, 37},
		{"PageDown", 28, 45, 45}, // the end of the list
		{"PageDown", 28, 45, 45},
		{"PageUp", 27, 44, 27},
		{"PageUp", 9, 26, 9},
		{"PageUp", 1, 18, 1}, // the beginning
		{"Down", 1, 18, 2},
		{"Up", 1, 18, 1},
	} {
		s.press(step.key)
		if got := s.titles(); got != tales(step.first, step.last) {
			t.Errorf("step %d, %s: the books on the screen are %q, want Tale %02d to %02d", i, step.key, got, step.first, step.last)
		}
		s.wantSelected(strings.TrimLeft(tale(step.selected)[5:], "0"), tale(step.selected), tale(step.selected))
	}
}

// What is typed is the filter: it is in the title, the list has the books
// it lets through, and the selection stays in the list. Backspace takes a
// character back, with either of the two codes a terminal may send for it,
// and Ctrl+U all of them.
func TestLibraryFilter(t *testing.T) {
	s := openLibrary(t, standardLibrary())
	s.press("Down", "Down", "Down", "Down")
	s.wantSelected("5", "Tolstoy, Leo", "Tolstoy, Leo")

	check := func(filter, titles string) {
		t.Helper()
		if got := s.title(); got != "Book list ["+filter+"]" {
			t.Errorf("the title is %q, want the filter %q in it", got, filter)
		}
		if got := s.titles(); got != titles {
			t.Errorf("the filter %q shows %q, want %q", filter, got, titles)
		}
	}

	s.typeText("tolsto")
	check("tolsto", "Anna Karenina, War and Peace")
	// the fifth row is gone: the selection is in the last one there is
	s.wantSelected("2", "Tolstoy, Leo", "Tolstoy, Leo")
	s.typeText("y")
	check("tolstoy", "Anna Karenina, War and Peace")

	// a space is a character like any other
	s.press("Space")
	check("tolstoy ", "")
	if rows, _ := s.reversed(); len(rows) != 0 || s.status() != "" {
		t.Errorf("an empty list has a selected cell, or the line %q under it", s.status())
	}

	// the books come back with the first row selected
	s.press("BSpace")
	check("tolstoy", "Anna Karenina, War and Peace")
	s.wantSelected("1", "Tolstoy, Leo", "Tolstoy, Leo")
	// Backspace as the other terminals send it: Ctrl+H
	s.press("C-h")
	check("tolsto", "Anna Karenina, War and Peace")

	s.press("C-u")
	check("", standardOrder)
	s.wantSelected("1", "Asimov, Isaac", "Asimov, Isaac")

	// with nothing left to take back, all three do nothing
	before := s.display
	s.press("BSpace", "C-h", "C-u")
	if !reflect.DeepEqual(s.display, before) {
		t.Errorf("Backspace and Ctrl+U changed a library without a filter")
	}

	// capital letters, and letters that are keys of the reader
	s.typeText("Villette")
	check("Villette", "Villette")
	s.press("C-u")
	s.typeText("kjud")
	check("kjud", "")
	s.press("C-u")

	// pasted text is added to the filter, as far as it is text
	s.send(tea.PasteStartMsg{}, tea.PasteMsg{Content: "Bleak\x1b[2J\n"}, tea.PasteEndMsg{})
	check("Bleak [2J ", "")
	s.press("C-u")
	s.send(tea.PasteMsg{Content: "bleak"})
	check("bleak", "Bleak House")

	// the session keeps the filter: a library that is opened again has it,
	// and its first cell selected
	s.press("Escape", "F2")
	check("bleak", "Bleak House")
	s.wantSelected("1", "Dickens, Charles", "Dickens, Charles")
}

// F4 sorts by the selected column: ascending, the second time descending,
// the third time back to the order without sorting. The name of the column
// shows the direction, ▲ for ascending and ▼ for descending as most programs
// draw it, and the selected row has the book that is in it now.
func TestLibrarySort(t *testing.T) {
	s := openLibrary(t, standardLibrary())
	marks := func() string {
		var marked []string
		for _, name := range s.header() {
			if strings.HasSuffix(name, markAscending) || strings.HasSuffix(name, markDescending) {
				marked = append(marked, name)
			}
		}
		return strings.Join(marked, " ")
	}

	s.press("Right")
	for i, step := range []struct{ key, mark, titles string }{
		{"F4", "Title▲", "Anna Karenina, Bleak House, Foundation, Villette, War and Peace"},
		{"F4", "Title▼", "War and Peace, Villette, Foundation, Bleak House, Anna Karenina"},
		{"F4", "", standardOrder},
		{"F4", "Title" + markAscending, "Anna Karenina, Bleak House, Foundation, Villette, War and Peace"},
	} {
		s.press(step.key)
		if marks() != step.mark || s.titles() != step.titles {
			t.Errorf("step %d: the mark is %q and the books are %q, want %q and %q", i, marks(), s.titles(), step.mark, step.titles)
		}
	}
	s.wantSelected("1", "Anna Karenina", "Anna Karenina")

	// another column takes the mark; Done is kept at the right, and its
	// name makes room for the mark
	s.press("Right", "F4")
	if marks() != "Done"+markAscending || s.titles() != "Bleak House, War and Peace, Anna Karenina, Foundation, Villette" {
		t.Errorf("by Done: the mark is %q and the books are %q", marks(), s.titles())
	}
	if got := s.text()[0]; !strings.Contains(got, "│Done"+markAscending+"│") {
		t.Errorf("the names of the columns are %q, want Done and its mark in the five cells of the column", got)
	}

	// The list is sorted by its author when nothing else is asked for, but
	// F4 on that column marks it all the same, and goes on to descending.
	s.press("Home", "F4")
	if marks() != "Author"+markAscending || s.titles() != standardOrder {
		t.Errorf("by Author: the mark is %q and the books are %q", marks(), s.titles())
	}
	s.press("F4")
	if marks() != "Author"+markDescending || s.titles() != "War and Peace, Anna Karenina, Bleak House, Villette, Foundation" {
		t.Errorf("by Author, descending: the mark is %q and the books are %q", marks(), s.titles())
	}

	// A library that is opened again is in the order it was left in, and
	// says so; the next F4 goes on from there.
	s.press("Escape", "F2")
	if marks() != "Author"+markDescending || s.titles() != "War and Peace, Anna Karenina, Bleak House, Villette, Foundation" {
		t.Errorf("opened again: the mark is %q and the books are %q", marks(), s.titles())
	}
	s.press("F4")
	if marks() != "" || s.titles() != standardOrder {
		t.Errorf("after one more F4: the mark is %q and the books are %q", marks(), s.titles())
	}
}

// The Sequence column shows the number of a book in its series after the
// name, and F4 on it sorts by the name and then by the number, by its
// value: 2 before 10. A book of the series without a number comes before
// the numbered ones (#36).
func TestLibrarySequenceNumber(t *testing.T) {
	record := func(file, title, sequence, number string) common.BookRecord {
		return common.BookRecord{FilePath: file, FirstName: "Anna", LastName: "Scribe", Title: title,
			Sequence: sequence, SequenceNumber: number, LineTotal: 2}
	}
	s := openLibrary(t, bookOptions{
		first: "Anna", last: "Scribe", title: "Alone", paragraphs: []string{"One."},
		records: []common.BookRecord{
			record("book.fb2", "Alone", "", ""),
			record("ring10.fb2", "Ring Ten", "Ring", "10"),
			record("ring2.fb2", "Ring Two", "Ring", "2"),
			record("ring.fb2", "Ring Extra", "Ring", ""),
			record("arc.fb2", "Arc One", "Arc", "1.5"),
		},
	})
	const sequence = 4 // the column of the rows

	s.press("Right", "Right", "Right")
	for _, step := range []struct{ titles, sequences string }{
		{"Alone, Arc One, Ring Extra, Ring Two, Ring Ten", ", Arc #1.5, Ring, Ring #2, Ring #10"},
		{"Ring Ten, Ring Two, Ring Extra, Arc One, Alone", "Ring #10, Ring #2, Ring, Arc #1.5, "},
	} {
		s.press("F4")
		if got := s.titles(); got != step.titles {
			t.Errorf("the books are %q, want %q", got, step.titles)
		}
		if got := s.column(sequence); got != step.sequences {
			t.Errorf("the Sequence column is %q, want %q", got, step.sequences)
		}
	}
}

// The Sequence column is wide enough for a usual name of a series with its
// number, in 80 columns. A name that is too long is cut, not the number:
// the end of the name gives way to "…". A number that is too long for the
// column shows as much of its end as fits (#36).
func TestLibrarySequenceNumberIsSeen(t *testing.T) {
	record := func(file, title, sequence, number string) common.BookRecord {
		return common.BookRecord{FilePath: file, FirstName: "Anna", LastName: "Scribe", Title: title,
			Sequence: sequence, SequenceNumber: number, LineTotal: 2}
	}
	s := openLibrary(t, bookOptions{
		first: "Anna", last: "Scribe", title: "Alone", paragraphs: []string{"One."},
		records: []common.BookRecord{
			record("book.fb2", "Alone", "", ""),
			record("found.fb2", "Foundation and Empire", "Foundation", "2"),
			record("long.fb2", "Many", "Saga", "123456789012345"),
			record("narnia.fb2", "Prince Caspian", "Chronicles of Narnia", "4"),
			record("wheel.fb2", "The Shadow Rising", "The Wheel of Time", "14"),
		},
	})
	const sequence = 4 // the column of the rows

	want := ", Foundation #2, #123456789012345, Chronicles of… #4, The Wheel of… #14"
	if got := s.column(sequence); got != want {
		t.Errorf("the Sequence column is %q, want %q", got, want)
	}
	// the line under the table has the whole text
	s.press("Down", "Down", "Down", "Right", "Right", "Right")
	s.wantSelected("4", "Chronicles of… #4", "Chronicles of Narnia #4")
}

// Enter opens the book of the selected row in the reader, at the line it
// was left at, and closes the library. The book that was open is saved
// first. Enter on the book that is open only closes the library.
func TestLibraryEnterOpensTheBook(t *testing.T) {
	s := openLibrary(t, standardLibrary())

	// the open book: nothing but the library changes
	before := s.display.book
	s.press("Enter")
	if s.display.libraryOpen || s.display.book != before {
		t.Fatalf("Enter on the open book: the library is open: %v, the reader is %+v, was %+v", s.display.libraryOpen, s.display.book, before)
	}

	// a few lines on, and then Bleak House, which was left at its first line
	s.press("Down", "Down", "F2", "Down", "Down", "Right")
	s.wantSelected("3", "Bleak House", "Bleak House")
	s.press("Enter")
	if s.display.libraryOpen {
		t.Fatalf("the library is still open, with %q under the table", s.display.library.status)
	}
	if got, want := s.title(), "[1%] [1/63] C.Dickens - Bleak House"; got != want {
		t.Errorf("the title of the reader is %q, want %q", got, want)
	}
	if got := s.text()[0]; got != "  Bleak House, paragraph 01." {
		t.Errorf("the reader shows %q, want the first paragraph of Bleak House", got)
	}
	// where the first book was left is saved, and the last file names the
	// book opened, at the line it was left at (#160)
	library, err := db.InitDb(s.conf.Dir())
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := library.BookByFilePath(s.path); b.LineLast != 33 {
		t.Errorf("the record of the first book is at line %d, want 33", b.LineLast)
	}
	bleak := filepath.Join(filepath.Dir(s.path), "bleak.fb2")
	if saved := s.conf.ReadLastFileInfo(); saved.File != bleak || saved.Position != 0 {
		t.Errorf("the last file is %+v, want %s at line 0", saved, bleak)
	}

	// the reader reads the new book, and the library lists both where they are
	s.press("Down", "F2")
	if got := s.column(3); got != "53%, 100%, 3%, 26%, 11%" {
		t.Errorf("the Done column is %q", got)
	}
}

// A book that cannot be read: the library stays open and the line under the
// table says why, with the reason first and as much of the name of the file
// as the line holds. The reader keeps its book.
func TestLibraryEnterOnABookThatIsGone(t *testing.T) {
	o := standardLibrary()
	o.gone = []string{"zzz.fb2"}
	s := openLibrary(t, o)
	before := s.display.book

	s.press("Down", "Enter")
	if !s.display.libraryOpen || s.display.book != before {
		t.Fatalf("the library is open: %v; the reader is %+v, was %+v", s.display.libraryOpen, s.display.book, before)
	}
	status := s.status()
	if !strings.HasPrefix(status, "cannot open book: ") || !strings.HasSuffix(status, "zzz.fb2)") || len([]rune(status)) > 78 {
		t.Errorf("the line under the table is %q, want the reason and the end of the name of the file in 78 characters", status)
	}
	s.wantSelected("!2", "Bronte, Charlott", status)

	// The message stays while nothing is selected anew, also in a terminal
	// of another size, and gives way to the next selected cell.
	s.press("Left", "F3")
	s.resize(100, 30)
	if got := s.status(); got != status {
		t.Errorf("the line under the table is %q, want the message still", got)
	}
	s.press("Right")
	s.wantSelected("!2", "Villette", "[file not found] Villette")

	// in a line that is wide enough the whole name is there
	gone := s.file("zzz.fb2")
	s.wideEnoughFor(gone)
	s.press("Enter")
	if got := s.status(); !strings.HasSuffix(got, " ("+gone+")") {
		t.Errorf("in %d columns the line under the table is %q, want the whole name of the file", s.display.width, got)
	}
}

// A book whose file is gone is marked in the list and stays in it: "!" in
// front of the number of its row, and the line under the table says so for
// every cell of the row. The mark is a character of the screen, not a
// colour. The other rows have no mark, and the numbers have a cell for it
// only while a book of the library is gone (#37).
func TestLibraryMarksBooksThatAreGone(t *testing.T) {
	s := openLibrary(t, standardLibrary())
	if got := s.numbers(); got != "1, 2, 3, 4, 5" {
		t.Errorf("with every file there the numbers are %q", got)
	}
	if got := s.text()[2]; !strings.HasPrefix(got, "1│Asimov") {
		t.Errorf("with every file there the first row is %q", got)
	}

	o := standardLibrary()
	o.gone = []string{"zzz.fb2", "peace.fb2"}
	s = openLibrary(t, o)
	if got := s.numbers(); got != "1, !2, 3, 4, !5" {
		t.Errorf("the numbers are %q, want the books that are gone marked", got)
	}
	for row, want := range map[int]string{2: " 1│Asimov", 3: "!2│Bronte", 4: " 3│Dickens"} {
		if got := s.text()[row]; !strings.HasPrefix(got, want) {
			t.Errorf("row %d of the screen is %q, want it to begin with %q", row, got, want)
		}
	}
	if got := s.titles(); got != standardOrder {
		t.Errorf("the books are %q, want all of them", got)
	}

	for _, step := range []struct{ key, row, cell, status string }{
		{"Down", "!2", "Bronte, Charlott", "[file not found] Bronte, Charlotte"},
		{"Right", "!2", "Villette", "[file not found] Villette"},
		{"Down", "3", "Bleak House", "Bleak House"},
	} {
		s.press(step.key)
		s.wantSelected(step.row, step.cell, step.status)
	}
}

// A file that is removed while the program runs is marked when its book
// fails to open from the list: the numbers get the cell for the mark then.
func TestLibraryMarksABookWhenItFailsToOpen(t *testing.T) {
	s := openLibrary(t, standardLibrary())
	if err := os.Remove(s.file("zzz.fb2")); err != nil {
		t.Fatal(err)
	}
	s.press("Down")
	if got := s.numbers(); got != "1, 2, 3, 4, 5" {
		t.Errorf("before the book is opened the numbers are %q", got)
	}

	s.press("Enter")
	if got := s.status(); !strings.HasPrefix(got, "cannot open book: ") {
		t.Errorf("the line under the table is %q, want the reason", got)
	}
	if got := s.numbers(); got != "1, !2, 3, 4, 5" {
		t.Errorf("after the book failed to open the numbers are %q", got)
	}
	s.press("Right")
	s.wantSelected("!2", "Villette", "[file not found] Villette")
}

// The book that is selected stays selected when the rows move under it
// while a message is shown: a look at the files that ends after the list was
// drawn changes the order of a list sorted by Done. The look cannot be made
// late from here, so the order is changed behind the display, the way it
// does: the session's list is sorted by title, last first, and Bleak House
// goes from row 3 to row 4.
func TestLibraryRowsMovedUnderAMessage(t *testing.T) {
	s := openLibrary(t, standardLibrary())
	s.press("Down", "Down", "Right")
	s.wantSelected("3", "Bleak House", "Bleak House")

	s.session.SortLibrary(1, app.SortDesc)
	s.display = s.display.failed(errors.New("something went wrong"))
	s.wantSelected("4", "Bleak House", "something went wrong")
}

// Delete on the book that is open: no question, and the line under the
// table says why. In an empty list Delete does nothing at all.
func TestLibraryDeleteWithoutAQuestion(t *testing.T) {
	s := openLibrary(t, standardLibrary())
	s.press("DC")
	if s.display.asking {
		t.Fatal("Delete asks about the open book")
	}
	s.wantSelected("1", "Asimov, Isaac", "'Foundation' is open in the reader and cannot be removed from the library")

	s.typeText("qqqq")
	before := s.display
	s.press("DC", "Down", "Up", "PageDown", "PageUp", "Left")
	if !reflect.DeepEqual(s.display, before) {
		t.Errorf("keys changed an empty library: %+v, was %+v", s.display.library, before.library)
	}
	// Right and F4 work without books: the sort mark is there
	s.press("Right", "F4")
	if got := s.header()[2]; got != "Title"+markAscending || s.titles() != "" {
		t.Errorf("in an empty list the name of the Title column is %q after F4", got)
	}
	// and Enter only closes
	s.press("Enter")
	if s.display.libraryOpen {
		t.Error("Enter in an empty list did not close the library")
	}
}

// The mouse in the table: a click on a cell selects it, one on the number
// of a row that row; a click on the name of a column sorts by it; the arrows
// of the scroll bars move the selection by one, and a click beside the mark
// of a bar by a page towards the click. What is around the table takes no
// clicks, and nor does the place below the last book.
func TestLibraryMouse(t *testing.T) {
	s := openLibrary(t, standardLibrary())
	const left = 0

	// "Bleak House" is in row 6 of the terminal; its title begins in column 21
	s.click(left, 25, 6)
	s.wantSelected("3", "Bleak House", "Bleak House")
	// the line between two columns belongs to the one after it
	s.click(left, 20, 4)
	s.wantSelected("1", "Foundation", "Foundation")
	s.click(left, 19, 4)
	s.wantSelected("1", "Asimov, Isaac", "Asimov, Isaac")
	// the number of a row: the row, in the column that was selected
	s.click(left, 25, 5)
	s.click(left, 2, 8)
	s.wantSelected("5", "War and Peace", "War and Peace")

	for _, at := range [][2]int{
		{40, 1}, {1, 10}, {80, 10}, {40, 24}, // the frame
		{40, 23},         // the line under the table
		{25, 9}, {2, 20}, // below the last book
	} {
		before := s.display
		s.click(left, at[0], at[1])
		if !reflect.DeepEqual(s.display, before) {
			t.Errorf("a click at %d,%d changed the library", at[0], at[1])
		}
	}
	// the other buttons do nothing; the wheel moves the selection (#112,
	// TestLibraryWheel)
	before := s.display
	s.click(1, 25, 4)
	s.click(2, 25, 4)
	if !reflect.DeepEqual(s.display, before) {
		t.Errorf("another button changed the library")
	}

	// the name of a column, and the line under the names
	s.click(left, 25, 2)
	if got := s.header()[2]; got != "Title"+markAscending {
		t.Errorf("after a click on the name of the Title column it is %q", got)
	}
	s.click(left, 25, 3)
	if got := s.header()[2]; got != "Title"+markDescending {
		t.Errorf("after a click under the name of the Title column it is %q", got)
	}
	s.click(left, 5, 2)
	if got := s.header(); got[1] != "Author"+markAscending || got[2] != "Title" {
		t.Errorf("after a click on the name of the Author column the names are %q", got)
	}
	// "#" is no column
	before = s.display
	s.click(left, 2, 2)
	if !reflect.DeepEqual(s.display, before) {
		t.Errorf("a click on # changed the library")
	}

	// All five books have a row, so the table has no scroll bar of the rows
	// (#113): the last column of the table is a column of cells, and a click
	// where an arrow or the track of that bar would be is one in the table.
	// The scroll bar of the columns is in row 22, from column 2 to column 79.
	s.press("Home", "PageUp")
	s.wantSelected("1", "Asimov, Isaac", "Asimov, Isaac")
	for _, at := range [][2]int{{79, 21}, {79, 15}, {79, 10}} {
		before := s.display
		s.click(left, at[0], at[1])
		if !reflect.DeepEqual(s.display, before) {
			t.Errorf("a click at %d,%d, below the last book, changed the library", at[0], at[1])
		}
	}

	s.click(left, 79, 22) // the arrow right
	s.wantSelected("1", "Foundation", "Foundation")
	s.click(left, 60, 22) // right of the mark
	s.wantSelected("1", "50%", "50%")
	s.click(left, 2, 22) // the arrow left
	s.wantSelected("1", "Foundation", "Foundation")
	s.click(left, 3, 22) // left of the mark
	s.wantSelected("1", "Asimov, Isaac", "Asimov, Isaac")

	// With one bar there is no corner: the cell where the corner would be
	// is the arrow right.
	s.press("End")
	s.click(left, 79, 22)
	if l := s.display.library; l.row != 0 || l.col != len(libraryColumns)-1 {
		t.Errorf("after End and a click where the corner would be the cell %d,%d is selected", l.row, l.col)
	}
}

// The last cell of the table in 80 columns, column 79, is the line after
// Genre, and no cell of Lang is on the screen. A click there is one on Genre,
// the column it shows the end of; it does not select Lang, which no cell
// shows, and the table does not move.
func TestLibraryClickAfterTheLastColumnShown(t *testing.T) {
	s := openLibrary(t, standardLibrary())
	const left = 0
	const shown = "# Author Title Done Sequence Genre"

	s.click(left, 79, 4)
	s.wantSelected("1", "sf", "sf")
	if got := strings.Join(s.header(), " "); got != shown {
		t.Errorf("after a click on the last cell of a row the names of the columns are %q, want %q", got, shown)
	}

	s.click(left, 79, 2)
	if got := s.header(); got[len(got)-1] != "Genre"+markAscending {
		t.Errorf("after a click on the last cell of the names the names are %q", got)
	}
}

// The scroll bar of the rows, in a list that is longer than the window and
// with the scroll bar of the columns too: it is in column 79, from row 2 to
// row 21, and the corner between the two bars is at 79,22. The arrows move
// the selection by one, a click beside the mark by a page towards the
// click, and the corner selects the last cell of the table.
func TestLibraryMouseOnTheBarOfTheRows(t *testing.T) {
	s := openLibrary(t, manyBooks(45))
	const left = 0
	wantRow := func(step string, row int) {
		t.Helper()
		if got := s.display.library.row; got != row {
			t.Errorf("after %s the selected row is %d, want %d", step, got, row)
		}
	}

	s.click(left, 79, 21)
	wantRow("the arrow down", 1)
	s.click(left, 79, 2)
	wantRow("the arrow up", 0)
	s.click(left, 79, 15)
	wantRow("a click below the mark", 18)
	s.click(left, 79, 4)
	wantRow("a click above the mark", 0)

	s.click(left, 79, 22)
	last := s.file("tale-45.fb2")
	if l := s.display.library; l.row != 44 || l.col != len(libraryColumns)-1 || s.status() != s.underTable(last) {
		t.Errorf("after a click on the corner the cell %d,%d is selected, with %q under the table", l.row, l.col, s.status())
	}
	// In 80 columns the paths of all the books may begin with the same 78
	// characters; in a window that holds the whole path, only this book's
	// is right.
	s.wideEnoughFor(last)
	if got := s.status(); got != last {
		t.Errorf("in %d columns the line under the table is %q, want %q", s.display.width, got, last)
	}
}

// A scroll bar is drawn only while there is something to scroll (#113): the
// one of the rows while not every book has a row, the one of the columns
// while not every column is on the screen in full, with the lines between
// them. Where a bar is not, the table is: the bottom row shows a book, the
// last column cells of the table. With both bars the cell where they meet is
// empty. The columns need 218 cells, 219 with two-digit numbers of rows.
func TestLibraryScrollBarsOnlyWhereThereIsSomethingToScroll(t *testing.T) {
	for _, c := range []struct {
		name             string
		books            int
		cols, rows       int
		rowsBar, colsBar bool
	}{
		// 19 rows for books without the bar of the columns, 18 with it
		{"rows and columns fit", 19, 230, 24, false, false},
		{"rows do not fit", 20, 230, 24, true, false},
		{"columns do not fit", 18, 80, 24, false, true},
		{"neither fits", 19, 80, 24, true, true},
		// the columns fit into the 219 cells of the table, but not beside
		// the bar of the rows
		{"the bar of the rows takes the room of the columns", 20, 221, 24, true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			o := manyBooks(c.books)
			o.cols, o.rows = c.cols, c.rows
			s := openLibrary(t, o)
			screen := s.screen()
			cell := func(x, y int) string { return string([]rune(screen[y])[x]) }
			bar, bottom := c.cols-2, c.rows-3

			rowsBar := cell(bar, 1) == scrollUp && cell(bar, bottom-1) == scrollDown
			if !c.colsBar {
				rowsBar = cell(bar, 1) == scrollUp && cell(bar, bottom) == scrollDown
			}
			colsBar := cell(1, bottom) == scrollLeft && cell(c.cols-2, bottom) == scrollRight
			if c.rowsBar && c.colsBar {
				colsBar = cell(1, bottom) == scrollLeft && cell(c.cols-3, bottom) == scrollRight && cell(bar, bottom) == " "
			}
			if rowsBar != c.rowsBar || colsBar != c.colsBar {
				t.Errorf("the bar of the rows is there: %v, want %v; the bar of the columns: %v, want %v; the screen is\n%s",
					rowsBar, c.rowsBar, colsBar, c.colsBar, strings.Join(screen, "\n"))
			}

			// nothing of a bar that is not drawn is on the screen
			marks := scrollTrack + scrollMark + scrollUp + scrollDown + scrollLeft + scrollRight
			// the bar of the columns, if there is one, ends in the last column
			if !c.rowsBar {
				end := bottom
				if c.colsBar {
					end--
				}
				for y := 1; y <= end; y++ {
					if strings.Contains(marks, cell(bar, y)) {
						t.Errorf("row %d has %q where the bar of the rows would be", y, cell(bar, y))
					}
				}
			}
			if !c.colsBar {
				// the bar of the rows, if there is one, ends in the last row
				if strings.ContainsAny(string([]rune(screen[bottom])[:bar]), marks) {
					t.Errorf("the bottom row of the table is %q, with a part of a bar", screen[bottom])
				}
				// the row the bar would take shows the last book
				if !strings.Contains(screen[bottom], tale(min(c.books, s.display.libraryPage()))) {
					t.Errorf("the bottom row of the table is %q, want a book", screen[bottom])
				}
				if got := s.header(); got[len(got)-1] != libraryColumns[len(libraryColumns)-1].Title {
					t.Errorf("the names of the columns are %q, want all of them", got)
				}
			}
			s.checkLaidOutFrame()
		})
	}
}

// A click where a scroll bar would be, while it is not drawn, is a click in
// the table: no arrow moves the selection by one, no track by a page, and
// there is no corner (#113).
func TestLibraryNoBarTakesNoClicks(t *testing.T) {
	o := manyBooks(19)
	o.cols, o.rows = 230, 24
	s := openLibrary(t, o)
	const left = 0
	last := len(libraryColumns) - 1

	// Where the arrow up of the bar of the rows would be is the name of the
	// last column: the list is sorted by it, and the selected row does not
	// move up.
	s.press("Down", "Down", "Down", "Down", "Down")
	s.click(left, 229, 2)
	if l := s.display.library; l.row != 5 || l.sortColumn != last {
		t.Errorf("after a click where the arrow up would be the row %d is selected and the list is sorted by column %d", l.row, l.sortColumn)
	}
	// Where the track would be below the mark is a cell of the table, not a
	// page down.
	s.click(left, 229, 15)
	if l := s.display.library; l.row != 11 || l.col != last {
		t.Errorf("after a click where the track would be the cell %d,%d is selected", l.row, l.col)
	}

	// Where the arrow left of the bar of the columns would be is the number
	// of the last row: it selects that row and keeps the column.
	s.click(left, 2, 22)
	if l := s.display.library; l.row != 18 || l.col != last {
		t.Errorf("after a click where the arrow left would be the cell %d,%d is selected", l.row, l.col)
	}
	// Where the corner would be is the last cell of the last row, and only
	// because the table is there.
	s.press("Home", "PageUp")
	s.click(left, 229, 22)
	if l := s.display.library; l.row != 18 || l.col != last {
		t.Errorf("after a click where the corner would be the cell %d,%d is selected", l.row, l.col)
	}
}

// A table that was moved sideways in a narrow window shows all of its
// columns from the first one in a window that is wide enough for them: with
// no scroll bar of the columns there would be no way back to them by mouse.
func TestLibraryWideEnoughShowsTheFirstColumn(t *testing.T) {
	s := openLibrary(t, standardLibrary())
	s.press("End")
	if got := s.header(); got[1] == "Author" {
		t.Fatalf("after End in 80 columns the names of the columns are %q", got)
	}

	s.resize(230, 24)
	want := "# Author Title Done Sequence Genre Lang Added Completed FilePath"
	if got := strings.Join(s.header(), " "); got != want {
		t.Errorf("in 230 columns the names of the columns are %q, want %q", got, want)
	}
	// the cell holds as much of the path as its column is wide: the
	// temporary directory of a test has a long name on some systems (macOS)
	file := s.file("book.fb2")
	cell, _ := cut(file, libraryColumns[len(libraryColumns)-1].Width, s.display.cells)
	s.wantSelected("1", cell, s.underTable(file))
}

// The selected column stays on the screen in full when the scroll bar of the
// rows comes and takes a cell from the columns. At 80x25 the 19 books have a
// row each, and Genre, the last column with room, fills the table to its
// last cell; at 80x24 they do not, and the bar of the rows is there. A
// filter that lets through fewer books takes the bar away again, and
// clearing it brings it back.
func TestLibrarySelectedColumnInFullWhenTheBarComes(t *testing.T) {
	o := manyBooks(19)
	o.cols, o.rows = 80, 25
	s := openLibrary(t, o)
	s.press("Right", "Right", "Right", "Right")
	const genre = "# Author Title Done Sequence Genre"
	if got := strings.Join(s.header(), " "); got != genre {
		t.Fatalf("with Genre selected at 80x25 the names of the columns are %q, want %q", got, genre)
	}

	// Genre in full, the table moved by one column for it, and Added cut
	const moved = "# Title Done Sequence Genre Lang Added"
	s.resize(80, 24)
	if got := strings.Join(s.header(), " "); got != moved {
		t.Errorf("with the bar of the rows at 80x24 the names of the columns are %q, want %q", got, moved)
	}

	// Tale 10 to Tale 19 have a row each at 80x24, and Genre fills the table
	// again; the filter cleared, the bar is back
	s.typeText("Tale 1")
	s.press("Home", "Right", "Right", "Right", "Right")
	if got := strings.Join(s.header(), " "); got != genre || s.display.library.books != 10 {
		t.Fatalf("filtered to %d books the names of the columns are %q, want %q", s.display.library.books, got, genre)
	}
	s.press("BSpace", "BSpace", "BSpace", "BSpace", "BSpace", "BSpace")
	if got := strings.Join(s.header(), " "); got != moved || s.display.library.books != 19 {
		t.Errorf("with the filter cleared, %d books, the names of the columns are %q, want %q", s.display.library.books, got, moved)
	}
}

// The table shows as many rows as the terminal has room for, and keeps the
// selected row on the screen when the terminal gets another size.
func TestLibraryResize(t *testing.T) {
	s := openLibrary(t, manyBooks(45))
	s.press("Right", "PageDown", "PageDown", "PageDown")
	if got := s.titles(); got != tales(28, 45) {
		t.Fatalf("at the end of the list the books are %q", got)
	}

	for i, step := range []struct {
		rows        int
		first, last int
	}{
		{34, 18, 45}, // 28 books
		{60, 1, 45},  // room for all
		{24, 28, 45}, // back: the selected row would be far below the screen
		{17, 35, 45}, // the smallest terminal: 11 books
		{24, 28, 45},
	} {
		s.resize(80, step.rows)
		s.checkFrame(80, step.rows)
		if got := s.titles(); got != tales(step.first, step.last) {
			t.Errorf("step %d, %d rows: the books are %q, want Tale %02d to %02d", i, step.rows, got, step.first, step.last)
		}
		s.wantSelected("45", tale(45), tale(45))
	}

	// too small and back: what was on the screen is there again, and keys
	// in between did nothing
	before := s.screen()
	for _, size := range [][2]int{{80, 10}, {26, 16}, {2, 2}} {
		s.resize(size[0], size[1])
		if got := strings.Join(s.screen(), " "); strings.ContainsAny(got, frameTopLeft+tableColumn) || !strings.Contains(strings.Join(strings.Fields(got), ""), "Terminaltoo"[:min(size[0]*size[1], 11)]) {
			t.Errorf("at %dx%d the screen is %q, want the notice and nothing else", size[0], size[1], got)
		}
		s.press("Up", "Escape", "DC", "Enter", "x")
		s.click(0, 1, 1)
	}
	s.resize(80, 24)
	if got := s.screen(); strings.Join(got, "\n") != strings.Join(before, "\n") {
		t.Errorf("back at 80x24 the screen is\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(before, "\n"))
	}

	// narrower: the columns are cut at the scroll bar, at any width
	for cols := 79; cols >= app.MinTerminalWidth; cols-- {
		s.resize(cols, 24)
		s.checkFrame(cols, 24)
		s.checkLaidOutFrame()
	}
}

// Ctrl+Q twice ends the program from the library as well. Escape between
// the two takes the first one back and does nothing else: the library stays
// open. Any other key does what it always does.
func TestLibraryCtrlQ(t *testing.T) {
	s := openLibrary(t, standardLibrary())

	s.press("C-q", "Escape")
	if !s.display.libraryOpen {
		t.Fatal("Escape after Ctrl+Q closed the library")
	}
	s.press("C-q", "Down")
	s.wantSelected("2", "Bronte, Charlott", "Bronte, Charlotte")
	s.press("C-q", "x")
	if got := s.title(); got != "Book list [x]" {
		t.Errorf("after Ctrl+Q, x the title is %q", got)
	}
	s.press("C-q")
	if !quits(s.send(typed(t, "\x11")...)) {
		t.Error("Ctrl+Q twice does not end the program in the library")
	}
}

// Escape and a key in one piece, which a terminal reports as the key with
// Alt, are Escape and then the key: the library closes, and the key is one
// of the reader.
func TestLibraryEscapeAndAKeyInOnePiece(t *testing.T) {
	s := openLibrary(t, standardLibrary())
	s.send(typed(t, "\x1bj")...)
	if s.display.libraryOpen {
		t.Fatal("Escape and j in one piece did not close the library")
	}
	if got, want := s.title(), "[52%] [33/63] I.Asimov - Foundation"; got != want {
		t.Errorf("the title of the reader is %q, want %q: the j after the Escape moves the text", got, want)
	}

	// If the Escape has a Ctrl+Q to take back, the library stays open, and
	// the key is typed into the filter as the character it is.
	s.press("F2", "C-q")
	s.send(typed(t, "\x1bV")...)
	if got := s.title(); got != "Book list [V]" {
		t.Errorf("after Ctrl+Q and then Escape and V in one piece the title is %q, want the library with the filter V", got)
	}
}

// Text in the library that is not written for a terminal - what a terminal
// takes for a command, characters of two cells, a tag of the old UI library -
// is in its cells as it is, cut to the cells of the column, and the frame is
// whole.
func TestLibraryTextIsShownAsItIs(t *testing.T) {
	o := bookOptions{
		first: "伟", last: "张", title: "宽字符 <c:red>tag", paragraphs: []string{"One."},
		records: []common.BookRecord{
			{FilePath: "gone.fb2", FirstName: "A\u009b31mnn", LastName: "Wide 宽字符宽字符宽字符", Title: "Emoji \U0001F600 and \U0001F468\u200d\U0001F469\u200d\U0001F467 e\u0301",
				Sequence: "<t:green>S", Genre: "<b:blue>"},
		},
	}
	for _, cols := range []int{80, 47, 30} {
		o.cols, o.rows = cols, 20
		s := openLibrary(t, o)
		for range 2 * len(libraryColumns) {
			s.checkFrame(cols, 20)
			s.checkLaidOutFrame()
			for _, r := range s.display.View().Content {
				if r != '\n' && r != '\x1b' && r < ' ' || r >= 0x7f && r < 0xa0 {
					t.Fatalf("at %d columns the screen has the control character %U", cols, r)
				}
			}
			s.press("Right")
		}
		s.press("Home")
		if cols == 80 {
			// six characters of two cells do not fit into the eleven cells
			// that are left of the column: five, and a cell stays empty
			if got := s.rows()[0]; got[1] != "Wide 宽字符宽字" || got[2] != "Emoji \U0001F600 and \U0001F468\u200d\U0001F469\u200d\U0001F467 e\u0301" {
				t.Errorf("the row of the record is %q", got)
			}
			if got := s.rows()[1]; got[1] != "张, 伟" || got[2] != "宽字符 <c:red>tag" {
				t.Errorf("the row of the open book is %q", got)
			}
		}
		if got, want := s.status(), "Wide 宽字符宽字符宽字符, A 31mnn"; cols == 80 && got != want {
			t.Errorf("the line under the table is %q, want %q", got, want)
		}
	}
}

// What is saved when the program ends from the library: the book that is
// open in the reader, where it is.
func TestRunWithTheLibrary(t *testing.T) {
	o := standardLibrary()
	conf, session, book := newSession(t, o)
	// two lines down, the library, the third book, Enter; one line down, the
	// library again, and Ctrl+Q twice, which ends the program there
	screen := withTerminal(t, "jj\x1bOQ\x1b[B\x1b[B\r"+"j\x1bOQ"+"\x11\x11", 80, 24)

	if err := Run(conf, session, book); err != nil {
		t.Fatalf("Run: %v", err)
	}
	bleak := filepath.Join(filepath.Dir(book.FileName), "bleak.fb2")
	if saved := conf.ReadLastFileInfo(); saved.File != bleak || saved.Position != 1 || saved.Length != 63 {
		t.Errorf("the last file is %+v, want %s at line 1 of 63", saved, bleak)
	}
	// The keys come all at once, so what is sure to be drawn is the screen
	// after the last one, the library opened again, and it is read from the
	// screen the terminal shows, not from what was written (see lastScreen).
	if shown, ok := lastScreen(screen.String(), 80, 24); !ok {
		t.Error("the alternate screen was not left: there is no last screen to read")
	} else if !strings.HasPrefix(shown[0], "╔Book list []") || !strings.Contains(shown[1], "│Title ") {
		t.Errorf("the last screen is not the library:\n%s", strings.Join(shown, "\n"))
	}
	if _, err := os.Stat(bleak); err != nil {
		t.Errorf("the book file is gone: %v", err)
	}
}

// F2, the key that opens the library, closes it as well, and the reader is
// where it was (#37). The filter stays, as it does for Escape.
func TestLibraryF2ClosesIt(t *testing.T) {
	s := openBook(t, bookOptions{})
	s.press("Down", "Down", "F2", "a", "b")
	s.press("F2")
	if s.display.libraryOpen {
		t.Fatalf("F2 did not close the library; the title is %q", s.title())
	}
	s.wantAt(2)

	s.press("F2")
	if got := s.title(); got != "Book list [ab]" {
		t.Errorf("the library opened again with the title %q, want the filter it was left with", got)
	}
}

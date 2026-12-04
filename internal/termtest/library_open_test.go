//go:build terminal

package termtest

import (
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/harleypig/termreader/internal/testsupport"
)

// The library dialog (F2): how it opens and looks, and opening a book from
// it. Issue #59, "Opening and layout" and "Opening a book".

// F2 opens "Book list []" over the reader; Escape closes it and the reader
// is as it was.
func TestLibraryEscapeReturnsToTheSameReader(t *testing.T) {
	lib := newLibrary(t, libraryStandardBooks()...)
	s := lib.Start("found.fb2", Options{})
	reader := s.WaitTitle(libraryFoundationTitle)

	v := s.OpenLibrary()
	if v.Title != "Book list []" {
		t.Errorf("the title of the dialog = %q, want %q", v.Title, "Book list []")
	}
	if joined := strings.Join(s.Screen(), "\n"); strings.Contains(joined, "paragraph") {
		t.Errorf("the text of the book shows through the dialog:\n%s", joined)
	}

	s.Press("Escape")
	s.WaitLibraryScreen(reader)

	// the reader still works, and nothing was changed on disk
	s.Press("Down")
	s.WaitTitle("[33/63]")
	if got := lib.Records()["found.fb2"].LineLast; got != 31 {
		t.Errorf("the saved line of the open book = %d, want 31 as before", got)
	}
	s.LibraryQuit()
}

// The columns are #, Author, Title, Done, Sequence, Genre, Added, Completed
// and FilePath; the rows are numbered from 1; every cell shows its field.
// The terminal is wide enough for all the columns.
func TestLibraryColumnsAndRows(t *testing.T) {
	lib, s := startStandardLibrary(t, Options{Cols: 200, Rows: 24})
	v := s.WaitLibrary("open", nil)

	wantHeader := []string{"#", "Author", "Title", "Done", "Sequence", "Genre", "Lang", "Added", "Completed", "FilePath"}
	if !reflect.DeepEqual(v.Header, wantHeader) {
		t.Errorf("the header = %q, want %q", v.Header, wantHeader)
	}

	// the author is cut to the 16 characters of its column; Foundation's time
	// was saved with an offset, and shows as the same time saved in UTC would.
	// Foundation is open, and its book gives it the number 1 in its series,
	// which its record gets: "Trantor #1" is whole in the 17 characters of
	// the column (#36). The language is cut to the 5 characters of its
	// column, and War and Peace, which gives none, has an empty cell (#161).
	// The path is cut where the table ends.
	screen := s.Screen()
	path := func(file string) string { return libraryPathCell(screen, libColFilePath, lib.Path(file)) }
	want := [][]string{
		{"1", "Asimov, Isaac", "Foundation", libraryDone(31, 63), "Trantor #1", "sf", "en", testsupport.ShownTime("2023-03-03T10:00:00Z"), "", path("found.fb2")},
		{"2", "Bronte, Charlott", "Villette", libraryDone(62, 63), "", "romance", "fr", testsupport.ShownTime("2020-04-04T10:00:00Z"), testsupport.ShownTime("2020-06-06T10:00:00Z"), path("zzz.fb2")},
		{"3", "Dickens, Charles", "Bleak House", libraryDone(0, 63), "Chancery", "prose", "en-GB", testsupport.ShownTime("2022-02-02T10:00:00Z"), "", path("bleak.fb2")},
		{"4", "Tolstoy, Leo", "Anna Karenina", libraryDone(16, 63), "Russia", "drama", "ru", testsupport.ShownTime("2024-01-01T10:00:00Z"), testsupport.ShownTime("2019-09-09T10:00:00Z"), path("anna.fb2")},
		{"5", "Tolstoy, Leo", "War and Peace", libraryDone(6, 63), "Epics", "history", "", testsupport.ShownTime("2021-05-05T10:00:00Z"), "", path("peace.fb2")},
	}
	if !reflect.DeepEqual(v.Rows, want) {
		t.Errorf("the rows are\n%q\nwant\n%q", v.Rows, want)
	}

	// the first cell is the selected one
	s.WaitLibrarySelected("1", "Asimov, Isaac")
}

// The Done column and the title of the reader show how much of a book is
// read; they must agree, and a book that was read to its end is 100% done.
func TestLibraryDoneAgreesWithReader(t *testing.T) {
	_, s := startStandardLibrary(t, Options{})
	v := s.WaitLibrary("open", nil)
	if got := v.Row("Foundation")[libColDone]; got != "50%" {
		t.Errorf("Done of the open book = %q, want the 50%% of the reader's title", got)
	}
	if got := v.Row("Villette")[libColDone]; got != "100%" {
		t.Errorf("Done of a book that was read to its last line = %q, want 100%%", got)
	}
	// a book at its first line is 1% in the reader ("[1%] [1/63]")
	if got := v.Row("Bleak House")[libColDone]; got != "1%" {
		t.Errorf("Done of a book at its first line = %q, want the 1%% of the reader's title", got)
	}
}

// The book that is being read is in the library from the moment it is
// opened (issue #73): on the very first run the dialog lists it, at the line
// it was opened at, and its record is on disk while the book is still open.
// Where the book is left is saved when it is closed, to the same record.
func TestLibraryListsTheOpenBookOnTheFirstRun(t *testing.T) {
	started := time.Now()
	lib := newLibrary(t)
	lib.AddFile(libraryExtraBook())
	s := lib.Start("extra.fb2", Options{})
	s.WaitTitle("[1%] [1/63] M.Shelley - Frankenstein")

	v := s.OpenLibrary()
	want := []string{"1", "Shelley, Mary", "Frankenstein", "1%", "", "horror"}
	if len(v.Rows) != 1 || !reflect.DeepEqual(v.Rows[0][:len(want)], want) {
		t.Errorf("the library of a first run = %q, want one row beginning with %q", v.Rows, want)
	}
	if got := strings.Join(v.Header, " "); got != "# Author Title Done Sequence Genre" {
		t.Errorf("the header = %q", got)
	}
	s.WaitLibrarySelected("1", "Shelley, Mary")

	// on disk while the book is still open
	if got := lib.RecordFiles(); got != "extra.fb2" {
		t.Fatalf("records while the first book is open: %q, want the book", got)
	}
	opened := lib.Records()["extra.fb2"]
	if opened.LineLast != 0 || opened.LineTotal != 63 || opened.Completed != "" {
		t.Errorf("the record of the open book: line %d of %d, Completed %q; want line 0 of 63, not completed",
			opened.LineLast, opened.LineTotal, opened.Completed)
	}
	if opened.Title != "Frankenstein" || opened.LastName != "Shelley" || opened.FilePath != lib.Path("extra.fb2") {
		t.Errorf("the record of the open book = %+v", opened)
	}
	expectRecentTime(t, "Added", opened.Added, started)

	// it is the open book, so it cannot be removed, on the first run as on
	// any other
	s.Press("DC")
	s.WaitLibraryStatus("'Frankenstein' is open in the reader and cannot be removed from the library")
	if got := lib.RecordFiles(); got != "extra.fb2" {
		t.Errorf("records after Delete on the open book: %q", got)
	}

	s.Press("Escape")
	s.WaitTitle("[1/63] M.Shelley - Frankenstein")
	s.Press("PageDown")
	s.WaitTitle("[22/63]")
	s.LibraryQuit()

	// closing the book saved where it was left, to the record it has
	if got := lib.RecordFiles(); got != "extra.fb2" {
		t.Fatalf("records after the first run: %q, want the book that was read", got)
	}
	closed := lib.Records()["extra.fb2"]
	wantClosed := opened
	wantClosed.LineLast = 21
	if closed != wantClosed {
		t.Errorf("the record after the first run =\n%+v, want the one of the open book at line 21:\n%+v", closed, wantClosed)
	}

	s = lib.Start("extra.fb2", Options{})
	s.WaitTitle("[22/63] M.Shelley - Frankenstein")
	v = s.OpenLibrary()
	want = []string{"1", "Shelley, Mary", "Frankenstein", libraryDone(21, 63), "", "horror"}
	if len(v.Rows) != 1 || !reflect.DeepEqual(v.Rows[0][:len(want)], want) {
		t.Errorf("the library of the second run = %q, want one row beginning with %q", v.Rows, want)
	}
	// opening it again is not adding it again
	if again := lib.Records()["extra.fb2"]; again != wantClosed {
		t.Errorf("the record in the second run =\n%+v, want it unchanged:\n%+v", again, wantClosed)
	}
}

// The keys of the dialog do no harm in an empty list, and Enter only closes
// it.
//
// The book that is open is in the library from the moment it is opened
// (issue #73), so the list is empty only if the library cannot be written.
// That is how the test gets its empty list, and why the program ends with an
// error.
func TestLibraryKeysInAnEmptyList(t *testing.T) {
	lib := newLibrary(t)
	book := lib.AddFile(libraryExtraBook())
	if err := os.MkdirAll(lib.recordsDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	testsupport.ReadOnlyDir(t, lib.recordsDir())

	s := lib.Start("extra.fb2", Options{})
	reader := s.WaitTitle("[1%] [1/63] M.Shelley - Frankenstein")

	v := s.OpenLibrary()
	if len(v.Rows) != 0 || v.Status != "" {
		t.Errorf("the library that cannot be written: rows %q, bottom line %q; want neither", v.Rows, v.Status)
	}
	if _, _, ok := s.LibrarySelected(); ok {
		t.Error("a cell is selected in an empty list")
	}

	s.Press("Down", "Up", "PageDown", "PageUp", "Left", "DC", "BSpace", "C-u", "Right", "F4")
	// the last key sorts by the title; that the mark is there shows that all
	// the keys were taken
	v = s.WaitLibrary("the sort mark on Title", func(v libraryView) bool {
		return len(v.Header) > libColTitle && strings.HasSuffix(v.Header[libColTitle], libMarkAscending)
	})
	if len(v.Rows) != 0 || v.Title != "Book list []" || v.Status != "" {
		t.Errorf("the empty library changed: title %q, rows %q, bottom line %q", v.Title, v.Rows, v.Status)
	}
	if joined := strings.Join(s.Screen(), "\n"); strings.Contains(joined, "Remove book") {
		t.Errorf("Delete asked for confirmation in an empty list:\n%s", joined)
	}

	s.Press("Enter")
	s.WaitLibraryScreen(reader)

	// the book that could not be added is reported, once, at exit
	if code := s.Quit(); code != 1 {
		t.Errorf("exit code = %d, want 1: the book could not be added to the library", code)
	}
	stderr := s.Stderr()
	if !strings.HasPrefix(stderr, "termreader: cannot add "+book+" to the library: ") ||
		!strings.HasSuffix(stderr, accessDenied+"\n") || strings.Count(stderr, "\n") != 1 {
		t.Errorf("standard error = %q, want one line that says that %s could not be added to the library, and why", stderr, book)
	}
	if got := lib.RecordFiles(); got != "" {
		t.Errorf("records = %q, want none: the library cannot be written", got)
	}
}

// Enter with a filter that left no book in the list only closes the dialog.
func TestLibraryEnterWithNothingListed(t *testing.T) {
	lib := newLibrary(t, libraryStandardBooks()...)
	s := lib.Start("found.fb2", Options{})
	reader := s.WaitTitle(libraryFoundationTitle)

	s.OpenLibrary()
	s.Type("qqq")
	s.WaitLibraryFilter("qqq", "")
	s.Press("Enter")
	s.WaitLibraryScreen(reader)

	if got := lib.RecordFiles(); got != libraryStandardFiles {
		t.Errorf("records = %q, want %q", got, libraryStandardFiles)
	}
	s.LibraryQuit()
}

// The bottom line shows the full text of the selected cell and follows the
// selection: the arrows move by one cell, Home and End go to the first and
// the last column, Page Down and Page Up move by a page of rows.
func TestLibraryBottomLineFollowsSelection(t *testing.T) {
	lib, s := startStandardLibrary(t, Options{})

	steps := []struct{ key, row, status string }{
		// the full name, although the column cuts it to "Bronte, Charlott"
		{"Down", "2", "Bronte, Charlotte"},
		{"Right", "2", "Villette"},
		{"Right", "2", libraryDone(62, 63)},
		{"Down", "3", libraryDone(0, 63)},
		{"Up", "2", libraryDone(62, 63)},
		{"Left", "2", "Villette"},
		// the bottom line holds 78 characters of the path
		{"End", "2", cut(lib.Path("zzz.fb2"), 78)},
		{"Home", "2", "Bronte, Charlotte"},
		{"Right", "2", "Villette"},
		// five books are less than a page: to the last and the first book
		{"PageDown", "5", "War and Peace"},
		{"PageUp", "1", "Foundation"},
		{"Left", "1", "Asimov, Isaac"},
	}
	for i, step := range steps {
		s.Press(step.key)
		s.WaitLibrary(fmt.Sprintf("step %d, %s: the bottom line %q", i, step.key, step.status), func(v libraryView) bool {
			return v.Status == step.status
		})
		if row, _, ok := s.LibrarySelected(); !ok || row != step.row {
			t.Errorf("step %d, %s: the selected row = %q (selected: %v), want %q", i, step.key, row, ok, step.row)
		}
	}

	// the keys only moved the selection
	if v := s.WaitLibrary("open", nil); v.Titles() != libraryStandardOrder || v.Title != "Book list []" {
		t.Errorf("the list changed: %q %q", v.Title, v.Titles())
	}
}

// When the dialog opens, the first cell is selected, so the bottom line
// shows its text.
func TestLibraryBottomLineWhenOpened(t *testing.T) {
	_, s := startStandardLibrary(t, Options{})
	s.WaitLibrarySelected("1", "Asimov, Isaac")
	s.WaitLibraryStatus("Asimov, Isaac")
}

// In a list that is longer than the window, Page Down and Page Up move the
// selection by a page (18 rows in a terminal of 24 lines) and the list
// scrolls with it; the row numbers get as wide as the largest one.
func TestLibraryPagesThroughALongList(t *testing.T) {
	books := make([]libBook, 45)
	for i := range books {
		n := i + 1
		books[i] = libBook{File: fmt.Sprintf("b%02d.fb2", n), First: "Ann", Last: fmt.Sprintf("Writer%02d", n),
			Title: fmt.Sprintf("Book %02d", n)}
	}
	lib := newLibrary(t, books...)
	s := lib.Start("b01.fb2", Options{})

	v := s.OpenLibrary()
	if got := v.Column(libColNumber); len(got) != 18 || got[0] != "1" || got[17] != "18" {
		t.Errorf("the rows on the first page are numbered %q, want 1 to 18", got)
	}

	steps := []struct {
		key, status, first, last string
	}{
		{"PageDown", "Writer19, Ann", "2", "19"},
		{"PageDown", "Writer37, Ann", "20", "37"},
		{"PageDown", "Writer45, Ann", "28", "45"}, // the end of the list
		{"PageUp", "Writer27, Ann", "27", "44"},
		{"PageUp", "Writer09, Ann", "9", "26"},
		{"PageUp", "Writer01, Ann", "1", "18"}, // the beginning
	}
	for i, step := range steps {
		s.Press(step.key)
		v := s.WaitLibraryStatus(step.status)
		numbers := v.Column(libColNumber)
		if len(numbers) != 18 || numbers[0] != step.first || numbers[17] != step.last {
			t.Errorf("step %d, %s: the rows on the screen are numbered %q, want %s to %s", i, step.key, numbers, step.first, step.last)
		}
		if row := v.Row("Book " + strings.TrimPrefix(strings.TrimSuffix(step.status, ", Ann"), "Writer")); row == nil {
			t.Errorf("step %d, %s: the selected book is not on the screen: %q", i, step.key, v.Titles())
		}
	}
}

// The columns that do not fit into the window are reached with the right
// arrow, and the left arrow brings the first ones back.
func TestLibraryArrowsReachHiddenColumns(t *testing.T) {
	lib, s := startStandardLibrary(t, Options{})

	v := s.WaitLibrary("open", nil)
	if got := strings.Join(v.Header, " "); got != "# Author Title Done Sequence Genre" {
		t.Fatalf("the header in 80 columns = %q", got)
	}

	// Lang is not on the screen: the table moves by a column to show it
	s.Press("Right", "Right", "Right", "Right", "Right")
	v = s.WaitLibraryStatus("en")
	if got := strings.Join(v.Header, " "); got != "# Title Done Sequence Genre Lang Added" {
		t.Errorf("the header with Lang selected = %q", got)
	}
	s.WaitLibrarySelected("1", "en")

	// a language longer than the cell is whole in the bottom line (#161),
	// and a book that gives none has an empty cell and an empty line
	s.Press("Down", "Down")
	s.WaitLibraryStatus("en-GB-oxendict")
	s.WaitLibrarySelected("3", "en-GB")
	s.Press("Down", "Down")
	s.WaitLibraryStatus("")
	s.WaitLibrarySelected("5", "")

	// Added: its full text is in the bottom line
	s.Press("Up", "Up", "Up", "Up", "Right")
	v = s.WaitLibraryStatus(testsupport.ShownTime("2023-03-03T10:00:00Z"))
	if got := strings.Join(v.Header, " "); !strings.HasPrefix(got, "# Done Sequence Genre Lang Added") {
		t.Errorf("the header with Added selected = %q", got)
	}

	// Completed: select a book that has one
	s.Press("Down", "Right")
	v = s.WaitLibraryStatus(testsupport.ShownTime("2020-06-06T10:00:00Z"))
	if got := strings.Join(v.Header, " "); !strings.Contains(got, "Completed") {
		t.Errorf("Completed is selected but not on the screen: %q", got)
	}

	s.Press("Right")
	// the bottom line holds the path, without as many of its directories
	// as it takes for 78 characters
	v = s.WaitLibraryStatus(libPathStatus(lib.Path("zzz.fb2"), 78))
	if got := strings.Join(v.Header, " "); got != "# FilePath" {
		t.Errorf("the header with the last column selected = %q, want only FilePath, which is wider than the window", got)
	}
	screen := s.Screen()
	if len(v.Rows) != 5 || v.Rows[1][1] != libraryPathCell(screen, 1, lib.Path("zzz.fb2")) ||
		v.Rows[0][1] != libraryPathCell(screen, 1, lib.Path("found.fb2")) {
		t.Errorf("the rows do not show the file paths: %q", v.Rows)
	}

	// further right there is nothing
	before := s.Screen()
	s.Press("Right")
	s.LibraryUnchanged(before)

	s.Press("Left", "Left", "Left", "Left", "Left", "Left", "Left", "Left")
	v = s.WaitLibraryStatus("Bronte, Charlotte")
	if got := strings.Join(v.Header, " "); got != "# Author Title Done Sequence Genre" {
		t.Errorf("the header after going back to the first column = %q", got)
	}
}

// Enter on a row opens that book at the position saved in its record,
// closes the dialog, and the title line of the reader changes.
func TestLibraryEnterOpensTheBookAtItsSavedPosition(t *testing.T) {
	_, s := startStandardLibrary(t, Options{})

	s.Press("Down", "Down", "Down", "Right")
	s.WaitLibraryStatus("Anna Karenina")
	s.Press("Enter")

	s.WaitTitle(libraryAnnaTitle)
	// line 17: the three lines of the title page and thirteen paragraphs are
	// above it
	text := s.Text()
	if text[0] != "  Anna Karenina, part 14." {
		t.Errorf("the first line of the reader = %q, want paragraph 14", text[0])
	}
	if joined := strings.Join(s.Screen(), "\n"); strings.Contains(joined, "Foundation") || strings.Contains(joined, "Author") {
		t.Errorf("the old book or the dialog is still on the screen:\n%s", joined)
	}

	// the reader reads the new book
	s.Press("Down")
	s.WaitTitle("[18/63] L.Tolstoy - Anna Karenina")
	s.LibraryQuit()

	if book, line, total := s.LastFile(); !strings.HasSuffix(book, "anna.fb2") || line != 17 || total != 63 {
		t.Errorf("last file = %q %d/%d, want anna.fb2 17/63", book, line, total)
	}
}

// Enter on the book that is already open only closes the dialog: the reader
// stays where it is and does not go back to the saved position.
func TestLibraryEnterOnTheOpenBookOnlyCloses(t *testing.T) {
	lib := newLibrary(t, libraryStandardBooks()...)
	s := lib.Start("found.fb2", Options{})
	s.WaitTitle(libraryFoundationTitle)
	// a page up from the saved line 31; a page down would stop at the end
	// of the book (#227)
	s.Press("PageUp")
	reader := s.WaitTitle(positionIn(10, 63, goldenRows) + " I.Asimov - Foundation")

	s.OpenLibrary()
	s.Press("Right")
	s.WaitLibraryStatus("Foundation")
	s.Press("Enter")
	s.WaitLibraryScreen(reader)

	s.LibraryQuit()
	if got := lib.Records()["found.fb2"].LineLast; got != 10 {
		t.Errorf("the saved line = %d, want 10", got)
	}
}

// When another book is opened, the progress of the book that was open is
// saved first: it is on disk at once, and the Done column shows it when the
// dialog is opened again.
func TestLibraryOpeningAnotherBookSavesTheProgress(t *testing.T) {
	lib := newLibrary(t, libraryStandardBooks()...)
	s := lib.Start("found.fb2", Options{})
	s.WaitTitle(libraryFoundationTitle)
	// a page up from the saved line 31; a page down would stop at the end
	// of the book (#227)
	s.Press("PageUp")
	s.WaitTitle("[11/63] I.Asimov - Foundation")

	v := s.OpenLibrary()
	if got := v.Row("Foundation")[libColDone]; got != libraryDoneIn(10, 63, goldenRows) {
		t.Errorf("Done of the open book before it is closed = %q, want the place of the reader %q", got, libraryDoneIn(10, 63, goldenRows))
	}
	s.Press("Down", "Down", "Right")
	s.WaitLibraryStatus("Bleak House")
	s.Press("Enter")
	s.WaitTitle(libraryBleakTitle)

	// on disk while the program is still running
	if r := lib.Records()["found.fb2"]; r.LineLast != 10 || r.LineTotal != 63 {
		t.Errorf("the record of the book that was open has line %d of %d, want 10 of 63", r.LineLast, r.LineTotal)
	}
	// and the last file names the book opened, at the line it was left at
	// (#160)
	if book, line, total := s.LastFile(); !strings.HasSuffix(book, "bleak.fb2") || line != 0 || total != 63 {
		t.Errorf("last file = %q %d/%d, want bleak.fb2 0/63", book, line, total)
	}

	v = s.OpenLibrary()
	if got := v.Row("Foundation")[libColDone]; got != libraryDoneIn(10, 63, goldenRows) {
		t.Errorf("Done of the book that was open = %q, want %q", got, libraryDoneIn(10, 63, goldenRows))
	}
	if got := v.Row("Bleak House")[libColDone]; got != "1%" {
		t.Errorf("Done of the book that is open now = %q, want the 1%% of the reader's title", got)
	}

	// and going back continues where the first book was left
	s.Press("Right")
	s.WaitLibraryStatus("Foundation")
	s.Press("Enter")
	s.WaitTitle(positionIn(10, 63, goldenRows) + " I.Asimov - Foundation")
	s.LibraryQuit()
}

// Enter on a row whose file no longer exists: the dialog stays open, the
// bottom line says why, and the reader still shows the old book.
func TestLibraryEnterOnAVanishedBook(t *testing.T) {
	books := append(libraryStandardBooks(), libBook{File: "gone.fb2", First: "Zed", Last: "Zola", Title: "Vanished", NoFile: true})
	lib := newLibrary(t, books...)
	s := lib.Start("found.fb2", Options{})
	reader := s.WaitTitle(libraryFoundationTitle)

	v := s.OpenLibrary()
	if v.Titles() != libraryStandardOrder+", Vanished" {
		t.Fatalf("the library shows %q", v.Titles())
	}
	// the row of the book is marked, and the bottom line says why (#37)
	s.Press("PageDown", "Right")
	v = s.WaitLibraryStatus(libStatusGone + "Vanished")
	if got := strings.Join(v.Column(libColNumber), " "); got != "1 2 3 4 5 "+libMarkGone+"6" {
		t.Errorf("the rows are numbered %q, want the last one marked", got)
	}

	s.Press("Enter")
	// The bottom line has 78 characters. The reason comes first and is whole,
	// also the long one of Windows; of the name of the file the directories
	// are left out as far as needed, which with the temporary directory of a
	// test is all or nearly all of them.
	const start = "cannot open book: " + noSuchFile + " ("
	v = s.WaitLibrary("the reason in the bottom line", func(v libraryView) bool {
		return strings.HasPrefix(v.Status, start) && strings.HasSuffix(v.Status, ")")
	})
	if n := utf8.RuneCountInString(v.Status); n > 78 {
		t.Errorf("the bottom line has %d characters, want at most 78: %q", n, v.Status)
	}
	// the whole name, or "..." and its end, or the name without directories
	shown := strings.TrimSuffix(strings.TrimPrefix(v.Status, start), ")")
	end := strings.TrimPrefix(shown, "...")
	if !strings.HasSuffix(end, "gone.fb2") || !strings.HasSuffix(lib.Path("gone.fb2"), end) {
		t.Errorf("the bottom line names the file as %q, want the end of %q", shown, lib.Path("gone.fb2"))
	}
	if v.Titles() != libraryStandardOrder+", Vanished" {
		t.Errorf("the list changed: %q", v.Titles())
	}
	s.WaitLibrarySelected(libMarkGone+"6", "Vanished")

	// in a window that is wide enough the whole name is there
	s.Resize(250, 24)
	s.waitFrame("Book list []", 250, 24)
	s.Press("Enter")
	s.WaitLibraryStatus(start + lib.Path("gone.fb2") + ")")
	s.Resize(80, 24)
	s.WaitLibrarySelected(libMarkGone+"6", "Vanished")

	// the dialog still works: another book can be chosen, or none
	s.Press("Escape")
	s.WaitLibraryScreen(reader)
	s.Press("Down")
	s.WaitTitle("[33/63] I.Asimov - Foundation")

	s.OpenLibrary()
	s.Press("PageDown", "Enter")
	s.WaitLibrary("the message again", func(v libraryView) bool { return strings.HasPrefix(v.Status, "cannot open book") })
	s.Press("Up", "Up", "Right")
	s.WaitLibraryStatus("Anna Karenina")
	s.Press("Enter")
	s.WaitTitle(libraryAnnaTitle)
	s.LibraryQuit()

	if _, err := os.Stat(lib.Path("gone.fb2")); err == nil {
		t.Error("the vanished book file was created")
	}
	if _, ok := lib.Records()["gone.fb2"]; !ok {
		t.Error("the record of the vanished book was removed")
	}
}

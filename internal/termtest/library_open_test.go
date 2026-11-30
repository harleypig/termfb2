//go:build terminal

package termtest

import (
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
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

	wantHeader := []string{"#", "Author", "Title", "Done", "Sequence", "Genre", "Added", "Completed", "FilePath"}
	if !reflect.DeepEqual(v.Header, wantHeader) {
		t.Errorf("the header = %q, want %q", v.Header, wantHeader)
	}

	// the author is cut to the 16 characters of its column
	want := [][]string{
		{"1", "Asimov, Isaac", "Foundation", libraryDone(31, 63), "Trantor", "sf", "2023-03-03T10:00:00Z", "", lib.Path("found.fb2")},
		{"2", "Bronte, Charlott", "Villette", libraryDone(62, 63), "", "romance", "2020-04-04T10:00:00Z", "2020-06-06T10:00:00Z", lib.Path("zzz.fb2")},
		{"3", "Dickens, Charles", "Bleak House", "0%", "Chancery", "prose", "2022-02-02T10:00:00Z", "", lib.Path("bleak.fb2")},
		{"4", "Tolstoy, Leo", "Anna Karenina", libraryDone(16, 63), "Russia", "drama", "2024-01-01T10:00:00Z", "2019-09-09T10:00:00Z", lib.Path("anna.fb2")},
		{"5", "Tolstoy, Leo", "War and Peace", libraryDone(6, 63), "Epics", "history", "2021-05-05T10:00:00Z", "", lib.Path("peace.fb2")},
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
	t.Skip("known bug: the Done column counts the line from 0 and the reader from 1, so a book left at line 32 of 63 is 50% in the reader and 49% in the library, and a finished book is 98% done")

	_, s := startStandardLibrary(t, Options{})
	v := s.WaitLibrary("open", nil)
	if got := v.Row("Foundation")[libColDone]; got != "50%" {
		t.Errorf("Done of the open book = %q, want the 50%% of the reader's title", got)
	}
	if got := v.Row("Villette")[libColDone]; got != "100%" {
		t.Errorf("Done of a book that was read to its last line = %q, want 100%%", got)
	}
}

// A new library shows only the header. The book that is being read is added
// to the library when it is closed, so it is not in the list on the first
// run, and it is on the second.
//
// This pins what the program does. Whether the open book should rather be
// listed at once is a question of issue #59; see the pull request.
func TestLibraryIsEmptyOnTheFirstRun(t *testing.T) {
	lib := newLibrary(t)
	lib.AddFile(libraryExtraBook())
	s := lib.Start("extra.fb2", Options{})
	s.WaitTitle("[1%] [1/63] M.Shelley - Frankenstein")

	v := s.OpenLibrary()
	if len(v.Rows) != 0 {
		t.Errorf("the library of a first run has rows: %q", v.Rows)
	}
	if got := strings.Join(v.Header, " "); !strings.HasPrefix(got, "# Author Title Done Sequence Genre Added") {
		t.Errorf("the header = %q", got)
	}
	if v.Status != "" {
		t.Errorf("the bottom line = %q, want it empty", v.Status)
	}
	if _, _, ok := s.LibrarySelected(); ok {
		t.Error("a cell is selected in an empty list")
	}
	if got := lib.RecordFiles(); got != "" {
		t.Errorf("records on disk while the first book is still open: %q", got)
	}

	s.Press("Escape")
	s.WaitTitle("[1/63] M.Shelley - Frankenstein")
	s.Press("PageDown")
	s.WaitTitle("[22/63]")
	s.LibraryQuit()

	// closing the book added it
	if got := lib.RecordFiles(); got != "extra.fb2" {
		t.Fatalf("records after the first run: %q, want the book that was read", got)
	}

	s = lib.Start("extra.fb2", Options{})
	s.WaitTitle("[22/63] M.Shelley - Frankenstein")
	v = s.OpenLibrary()
	want := []string{"1", "Shelley, Mary", "Frankenstein", libraryDone(21, 63), "", "horror"}
	if len(v.Rows) != 1 || !reflect.DeepEqual(v.Rows[0][:len(want)], want) {
		t.Errorf("the library of the second run = %q, want one row beginning with %q", v.Rows, want)
	}
}

// The keys of the dialog do no harm in an empty list, and Enter only closes
// it.
func TestLibraryKeysInAnEmptyList(t *testing.T) {
	lib := newLibrary(t)
	lib.AddFile(libraryExtraBook())
	s := lib.Start("extra.fb2", Options{})
	reader := s.WaitTitle("[1%] [1/63] M.Shelley - Frankenstein")

	s.OpenLibrary()
	s.Press("Down", "Up", "PageDown", "PageUp", "Left", "DC", "BSpace", "C-u", "Right", "F4")
	// the last key sorts by the title; that the mark is there shows that all
	// the keys were taken
	v := s.WaitLibrary("the sort mark on Title", func(v libraryView) bool {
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
	s.LibraryQuit()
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
		{"Down", "3", "0%"},
		{"Up", "2", libraryDone(62, 63)},
		{"Left", "2", "Villette"},
		{"End", "2", lib.Path("zzz.fb2")},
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
	t.Skip("known bug: the bottom line is empty when the library opens, although the first cell is selected; it is filled only when the selection moves")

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
			Title: fmt.Sprintf("Book %02d", n), NoFile: n > 1}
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
	if got := strings.Join(v.Header, " "); got != "# Author Title Done Sequence Genre Added" {
		t.Fatalf("the header in 80 columns = %q", got)
	}

	// Added is half visible: its full text is in the bottom line
	s.Press("Right", "Right", "Right", "Right", "Right")
	s.WaitLibraryStatus("2023-03-03T10:00:00Z")

	// Completed: select a book that has one
	s.Press("Down", "Right")
	v = s.WaitLibraryStatus("2020-06-06T10:00:00Z")
	if got := strings.Join(v.Header, " "); !strings.Contains(got, "Completed") {
		t.Errorf("Completed is selected but not on the screen: %q", got)
	}

	s.Press("Right")
	v = s.WaitLibraryStatus(lib.Path("zzz.fb2"))
	if got := strings.Join(v.Header, " "); got != "# FilePath" {
		t.Errorf("the header with the last column selected = %q, want only FilePath, which is wider than the window", got)
	}
	if len(v.Rows) != 5 || v.Rows[1][1] != lib.Path("zzz.fb2") || v.Rows[0][1] != lib.Path("found.fb2") {
		t.Errorf("the rows do not show the file paths: %q", v.Rows)
	}

	// further right there is nothing
	before := s.Screen()
	s.Press("Right")
	s.LibraryUnchanged(before)

	s.Press("Left", "Left", "Left", "Left", "Left", "Left", "Left")
	v = s.WaitLibraryStatus("Bronte, Charlotte")
	if got := strings.Join(v.Header, " "); got != "# Author Title Done Sequence Genre Added" {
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
	if text[0] != "  Anna Karenina, paragraph 14." {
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
	s.Press("PageDown")
	reader := s.WaitTitle("[84%] [53/63] I.Asimov - Foundation")

	s.OpenLibrary()
	s.Press("Right")
	s.WaitLibraryStatus("Foundation")
	s.Press("Enter")
	s.WaitLibraryScreen(reader)

	s.LibraryQuit()
	if got := lib.Records()["found.fb2"].LineLast; got != 52 {
		t.Errorf("the saved line = %d, want 52", got)
	}
}

// When another book is opened, the progress of the book that was open is
// saved first: it is on disk at once, and the Done column shows it when the
// dialog is opened again.
func TestLibraryOpeningAnotherBookSavesTheProgress(t *testing.T) {
	lib := newLibrary(t, libraryStandardBooks()...)
	s := lib.Start("found.fb2", Options{})
	s.WaitTitle(libraryFoundationTitle)
	s.Press("PageDown")
	s.WaitTitle("[53/63] I.Asimov - Foundation")

	v := s.OpenLibrary()
	if got := v.Row("Foundation")[libColDone]; got != libraryDone(31, 63) {
		t.Errorf("Done of the open book before it is closed = %q, want the saved %q", got, libraryDone(31, 63))
	}
	s.Press("Down", "Down", "Right")
	s.WaitLibraryStatus("Bleak House")
	s.Press("Enter")
	s.WaitTitle(libraryBleakTitle)

	// on disk while the program is still running
	if r := lib.Records()["found.fb2"]; r.LineLast != 52 || r.LineTotal != 63 {
		t.Errorf("the record of the book that was open has line %d of %d, want 52 of 63", r.LineLast, r.LineTotal)
	}
	if book, line, total := s.LastFile(); !strings.HasSuffix(book, "found.fb2") || line != 52 || total != 63 {
		t.Errorf("last file = %q %d/%d, want found.fb2 52/63", book, line, total)
	}

	v = s.OpenLibrary()
	if got := v.Row("Foundation")[libColDone]; got != libraryDone(52, 63) {
		t.Errorf("Done of the book that was open = %q, want %q", got, libraryDone(52, 63))
	}
	if got := v.Row("Bleak House")[libColDone]; got != "0%" {
		t.Errorf("Done of the book that is open now = %q, want 0%%", got)
	}

	// and going back continues where the first book was left
	s.Press("Right")
	s.WaitLibraryStatus("Foundation")
	s.Press("Enter")
	s.WaitTitle("[84%] [53/63] I.Asimov - Foundation")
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
	s.Press("PageDown", "Right")
	s.WaitLibraryStatus("Vanished")

	s.Press("Enter")
	// (the bottom line shows what fits into the window: the message of
	// Windows is longer than that)
	v = s.WaitLibraryStatus(cut("cannot open book "+lib.Path("gone.fb2")+": "+noSuchFile, 78))
	if v.Titles() != libraryStandardOrder+", Vanished" {
		t.Errorf("the list changed: %q", v.Titles())
	}
	s.WaitLibrarySelected("6", "Vanished")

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

//go:build terminal

package termtest

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// Removing a book from the library with Delete. Issue #59, "Deleting".
//
// The buttons of the confirmation are pressed with Space; Tab moves from one
// to the other.

// libraryBooksExist fails the test if a book file of the standard library is
// gone: removing a book from the library must never touch its file.
func libraryBooksExist(t *testing.T, lib *library) {
	t.Helper()
	for _, b := range libraryStandardBooks() {
		data, err := os.ReadFile(lib.Path(b.File))
		if err != nil {
			t.Errorf("the book file is gone: %v", err)
		} else if string(data) != libraryFB2(b) {
			t.Errorf("the book file %s was changed", b.File)
		}
	}
}

// libraryPressDelete presses Delete on a row that can be deleted and waits
// for the confirmation to be ready. It returns the confirmation as it is on
// the screen.
//
// Ready means that both buttons are drawn at rest, side by side in one row,
// and that Cancel, which has the focus, is in reverse video: a button that
// was pressed is drawn one row lower for a tenth of a second and takes no
// second press in that time. A person cannot be back at the same button that
// fast, but a test that deletes two books in a row can.
func libraryPressDelete(s *Session) confirmView {
	s.t.Helper()
	s.Press("DC")
	s.WaitFor("Remove book")
	deadline := time.Now().Add(waitTimeout)
	for {
		colours := s.Colours()
		if libraryButtonsAtRest.MatchString(colours) {
			break
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("the buttons of the confirmation are not at rest:\n%q", colours)
		}
		time.Sleep(pollInterval)
	}

	// The whole window, with its frame: a terminal may show what is drawn
	// in pieces, so a look at the screen can catch the library without all
	// of the confirmation.
	var view confirmView
	s.waitFor("the whole confirmation", func(screen []string) bool {
		v, ok := parseConfirmation(screen)
		view = v
		return ok
	})
	return view
}

// libraryButtonsAtRest matches a row of the screen, with its escape
// sequences, that has the button Remove and after it the button Cancel in
// reverse video.
var libraryButtonsAtRest = regexp.MustCompile(` Remove [^\n]*\x1b\[(?:[0-9;]*;)?7m Cancel `)

// libraryAskRemove selects the row (from 1) of a list that has the selection
// in its first row, presses Delete and waits for the confirmation, which
// must ask about the book with this title: the whole question, in lines that
// are broken between its words.
func libraryAskRemove(s *Session, row int, title string) {
	s.t.Helper()
	for i := 1; i < row; i++ {
		s.Press("Down")
	}
	view := libraryPressDelete(s)
	if got := strings.Join(view.Question, " "); got != removeQuestion(title) {
		s.t.Fatalf("the confirmation asks\n%s\nwant the words of %q", strings.Join(view.Question, "\n"), removeQuestion(title))
	}
}

// Delete asks for confirmation and names the title. Cancel is the default
// button: pressing it at once changes nothing.
func TestLibraryDeleteAsksAndCancelIsTheDefault(t *testing.T) {
	lib, s := startStandardLibrary(t, Options{})
	s.Press("Down")
	before := s.WaitLibraryStatus("Bronte, Charlotte")

	libraryAskRemove(s, 1, "Villette")
	// the list is behind the question and no longer the active window
	if screen := s.Screen(); !strings.HasPrefix(screen[0], "┌") || !strings.Contains(screen[0], "Book list []") {
		t.Errorf("the library is not shown behind the confirmation:\n%s", strings.Join(screen, "\n"))
	}
	if got := lib.RecordFiles(); got != libraryStandardFiles {
		t.Errorf("records while the question is open = %q, want %q", got, libraryStandardFiles)
	}

	s.Press("Space")
	s.WaitGone("Remove book")
	after := s.WaitLibraryStatus("Bronte, Charlotte")
	if after.Titles() != before.Titles() {
		t.Errorf("Cancel changed the list: %q", after.Titles())
	}
	s.WaitLibrarySelected("2", "Bronte, Charlott")
	if got := lib.RecordFiles(); got != libraryStandardFiles {
		t.Errorf("records after Cancel = %q, want %q", got, libraryStandardFiles)
	}

	// the library has the keyboard again
	s.Press("Right")
	s.WaitLibraryStatus("Villette")
	s.Press("Escape")
	s.WaitTitle(libraryFoundationTitle)
	s.LibraryQuit()
	libraryBooksExist(t, lib)
}

// Tab moves to Remove and a second Tab back to Cancel.
func TestLibraryDeleteTabGoesToRemoveAndBack(t *testing.T) {
	lib, s := startStandardLibrary(t, Options{})

	libraryAskRemove(s, 2, "Villette")
	s.Press("Tab", "Tab", "Space")
	s.WaitGone("Remove book")
	s.WaitLibraryTitles(libraryStandardOrder)
	if got := lib.RecordFiles(); got != libraryStandardFiles {
		t.Errorf("records after Tab, Tab, Space = %q, want %q: Cancel should have been pressed", got, libraryStandardFiles)
	}

	libraryPressDelete(s)
	s.Press("Tab", "Space")
	s.WaitGone("Remove book")
	s.WaitLibraryTitles("Foundation, Bleak House, Anna Karenina, War and Peace")
	if got := lib.RecordFiles(); got != "anna.fb2 bleak.fb2 found.fb2 peace.fb2" {
		t.Errorf("records after Tab, Space = %q: Remove should have been pressed", got)
	}
}

// Remove deletes the row and its record on disk and leaves the book file
// alone. The row below moves up and is the selected one. The book stays
// removed when the program is started again.
func TestLibraryDeleteRemovesRowAndRecord(t *testing.T) {
	lib, s := startStandardLibrary(t, Options{})
	villette := lib.Records()["zzz.fb2"]

	libraryAskRemove(s, 2, "Villette")
	s.Press("Tab", "Space")
	s.WaitGone("Remove book")
	v := s.WaitLibraryTitles("Foundation, Bleak House, Anna Karenina, War and Peace")
	if got := strings.Join(v.Column(libColNumber), " "); got != "1 2 3 4" {
		t.Errorf("the rows are numbered %q", got)
	}
	s.WaitLibrarySelected("2", "Dickens, Charles")

	if _, err := os.Stat(filepath.Join(lib.recordsDir(), villette.fileName)); !os.IsNotExist(err) {
		t.Errorf("the record file %s is still there (%v)", villette.fileName, err)
	}
	if got := lib.RecordFiles(); got != "anna.fb2 bleak.fb2 found.fb2 peace.fb2" {
		t.Errorf("records = %q", got)
	}
	libraryBooksExist(t, lib)

	// the selected row is a book of the list: Delete asks about it
	libraryAskRemove(s, 1, "Bleak House")
	s.Press("Space")
	s.WaitGone("Remove book")

	s.Press("Escape")
	s.WaitTitle(libraryFoundationTitle)
	s.LibraryQuit()
	if got := lib.RecordFiles(); got != "anna.fb2 bleak.fb2 found.fb2 peace.fb2" {
		t.Errorf("records after the program ended = %q", got)
	}

	s = lib.Start("found.fb2", Options{})
	if v := s.OpenLibrary(); v.Titles() != "Foundation, Bleak House, Anna Karenina, War and Peace" {
		t.Errorf("the library of the next run shows %q", v.Titles())
	}
	libraryBooksExist(t, lib)
}

// After the last row is deleted the selection is on the row that is the
// last one now, and so on until only the open book is left: it is in the
// library from the moment it is opened (issue #73) and cannot be deleted.
// Its author puts it into the first row, so that the last row is always
// another book.
func TestLibraryDeleteTheLastRows(t *testing.T) {
	lib := newLibrary(t, libraryStandardBooks()...)
	lib.AddFile(libBook{File: "first.fb2", First: "Edwin", Last: "Abbott", Title: "Flatland", Genre: "maths"})
	s := lib.Start("first.fb2", Options{})
	s.OpenLibrary()
	s.WaitLibraryTitles("Flatland, " + libraryStandardOrder)

	left := strings.Split(libraryStandardOrder, ", ")
	authors := []string{"Asimov, Isaac", "Bronte, Charlott", "Dickens, Charles", "Tolstoy, Leo", "Tolstoy, Leo"}
	libraryAskRemove(s, 6, "War and Peace")
	for {
		s.Press("Tab", "Space")
		s.WaitGone("Remove book")
		left = left[:len(left)-1]
		s.WaitLibraryTitles(strings.Join(append([]string{"Flatland"}, left...), ", "))
		if len(left) == 0 {
			break
		}
		// in the list, on the new last row
		s.WaitLibrarySelected(fmt.Sprint(len(left)+1), authors[len(left)-1])
		libraryAskRemove(s, 1, left[len(left)-1])
	}

	// on the only row that is left, the open book
	s.WaitLibrarySelected("1", "Abbott, Edwin")
	if got := lib.RecordFiles(); got != "first.fb2" {
		t.Errorf("records = %q, want only the open book", got)
	}
	libraryBooksExist(t, lib)

	// nothing left to delete; Enter on the open book only closes the dialog
	s.Press("DC")
	s.WaitLibraryStatus("'Flatland' is open in the reader and cannot be removed from the library")
	if joined := strings.Join(s.Screen(), "\n"); strings.Contains(joined, "Remove book") {
		t.Errorf("the confirmation is shown for the open book:\n%s", joined)
	}
	s.Press("Enter")
	s.WaitTitle("[1/63] E.Abbott - Flatland")
	s.LibraryQuit()
	if got := lib.RecordFiles(); got != "first.fb2" {
		t.Errorf("records after the run = %q, want only the open book", got)
	}
}

// Delete removes the book of the selected row also when the list is
// filtered and sorted.
func TestLibraryDeleteInAFilteredAndSortedList(t *testing.T) {
	lib, s := startStandardLibrary(t, Options{})

	s.Press("Right", "F4", "F4")
	s.WaitLibraryTitles("War and Peace, Villette, Foundation, Bleak House, Anna Karenina")
	s.Type("le")
	v := s.WaitLibraryFilter("le", "War and Peace, Villette, Bleak House, Anna Karenina")

	// row 3, unless the name of the temporary directory has "le" in it
	libraryAskRemove(s, slices.Index(v.Column(libColTitle), "Bleak House")+1, "Bleak House")
	s.Press("Tab", "Space")
	s.WaitGone("Remove book")
	s.WaitLibraryFilter("le", "War and Peace, Villette, Anna Karenina")
	if got := lib.RecordFiles(); got != "anna.fb2 found.fb2 peace.fb2 zzz.fb2" {
		t.Errorf("records = %q, want all but bleak.fb2", got)
	}

	s.Press("C-u")
	s.WaitLibraryFilter("", "War and Peace, Villette, Foundation, Anna Karenina")
	libraryBooksExist(t, lib)
}

// The book that is open in the reader cannot be deleted: there is no
// confirmation, and the bottom line says why.
func TestLibraryDeleteTheOpenBook(t *testing.T) {
	lib, s := startStandardLibrary(t, Options{})

	s.Press("DC")
	v := s.WaitLibraryStatus("'Foundation' is open in the reader and cannot be removed from the library")
	if v.Titles() != libraryStandardOrder {
		t.Errorf("the list changed: %q", v.Titles())
	}
	// no question appears later either
	s.LibraryUnchanged(s.Screen())
	if joined := strings.Join(s.Screen(), "\n"); strings.Contains(joined, "Remove book") {
		t.Errorf("the confirmation is shown for the open book:\n%s", joined)
	}
	if got := lib.RecordFiles(); got != libraryStandardFiles {
		t.Errorf("records = %q, want %q", got, libraryStandardFiles)
	}

	// the dialog goes on: the message gives way to the next selected cell,
	// and another book can be deleted
	s.Press("Down")
	s.WaitLibraryStatus("Bronte, Charlotte")
	libraryAskRemove(s, 1, "Villette")
	s.Press("Tab", "Space")
	s.WaitGone("Remove book")
	s.WaitLibraryTitles("Foundation, Bleak House, Anna Karenina, War and Peace")
}

// The book that was opened from the library is the open one then: it cannot
// be deleted, and the one that was open before can.
func TestLibraryDeleteAfterOpeningAnotherBook(t *testing.T) {
	lib, s := startStandardLibrary(t, Options{})

	s.Press("Down", "Down", "Right")
	s.WaitLibraryStatus("Bleak House")
	s.Press("Enter")
	s.WaitTitle(libraryBleakTitle)

	s.OpenLibrary()
	s.Press("Down", "Down", "DC")
	s.WaitLibraryStatus("'Bleak House' is open in the reader and cannot be removed from the library")

	s.Press("Up", "Up")
	s.WaitLibraryStatus("Asimov, Isaac")
	libraryAskRemove(s, 1, "Foundation")
	s.Press("Tab", "Space")
	s.WaitGone("Remove book")
	s.WaitLibraryTitles("Villette, Bleak House, Anna Karenina, War and Peace")
	if got := lib.RecordFiles(); got != "anna.fb2 bleak.fb2 peace.fb2 zzz.fb2" {
		t.Errorf("records = %q, want all but found.fb2", got)
	}
}

// A record that cannot be removed from disk: the row stays and the bottom
// line says why.
//
// The record file is replaced by a directory that is not empty while the
// program runs: that cannot be removed like a file, whoever runs the tests.
func TestLibraryDeleteThatFails(t *testing.T) {
	lib, s := startStandardLibrary(t, Options{})

	record := filepath.Join(lib.recordsDir(), lib.Records()["zzz.fb2"].fileName)
	if err := os.Remove(record); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(record, "in the way"), 0o755); err != nil {
		t.Fatal(err)
	}

	libraryAskRemove(s, 2, "Villette")
	s.Press("Tab", "Space")
	s.WaitGone("Remove book")
	v := s.WaitLibrary("the reason in the bottom line", func(v libraryView) bool {
		return strings.HasPrefix(v.Status, "cannot remove 'Villette' from the library: ")
	})
	if v.Titles() != libraryStandardOrder {
		t.Errorf("the list after a delete that failed = %q, want %q", v.Titles(), libraryStandardOrder)
	}
	s.WaitLibrarySelected("2", "Bronte, Charlott")
	if _, err := os.Stat(record); err != nil {
		t.Errorf("the record is gone: %v", err)
	}

	// the dialog goes on, and the book can still be opened
	s.Press("Right")
	s.WaitLibraryStatus("Villette")
	s.Press("Enter")
	s.WaitTitle("[100%] [63/63] C.Bronte - Villette")
}

// Remove removes the book the question named, also when the rows of a list
// sorted by Done have moved while the question was open (#160 - remove by
// book). Here the save at F2 fails, as a directory is in the place of the
// record of the open book, so the save while reading, whose timer runs from
// the last move in the reader, is still due and falls due while the
// question is open: the open book moves below the book that was asked
// about. The test waits for the real timer of the program.
func TestLibraryDeleteAfterTheRowsMoved(t *testing.T) {
	lib := newLibrary(t, libraryStandardBooks()...)
	s := lib.Start("found.fb2", Options{})
	s.WaitTitle(libraryFoundationTitle)
	for range 21 {
		s.Press("Up")
	}
	s.WaitTitle("[11/63] I.Asimov - Foundation")
	moved := time.Now()

	record := filepath.Join(lib.recordsDir(), lib.Records()["found.fb2"].fileName)
	if err := os.Remove(record); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(record, "in the way"), 0o755); err != nil {
		t.Fatal(err)
	}
	s.OpenLibrary()
	if err := os.RemoveAll(record); err != nil {
		t.Fatal(err)
	}
	s.Press("Right", "Right", "F4", "F4")
	s.WaitLibraryTitles("Villette, Foundation, Anna Karenina, War and Peace, Bleak House")
	libraryAskRemove(s, 3, "Anna Karenina")

	// the save is due 30 seconds after the move; a few more for a slow
	// machine
	for deadline := moved.Add(45 * time.Second); lib.Records()["found.fb2"].LineLast != 10; time.Sleep(200 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("45s after the move the record of Foundation is %+v, want it at line 11", lib.Records()["found.fb2"])
		}
	}

	s.Press("Tab", "Space")
	s.WaitGone("Remove book")
	s.WaitLibraryTitles("Villette, Foundation, War and Peace, Bleak House")
	if got := lib.RecordFiles(); got != "bleak.fb2 found.fb2 peace.fb2 zzz.fb2" {
		t.Errorf("records = %q, want all but anna.fb2", got)
	}
	libraryBooksExist(t, lib)
}

// Enter presses the button that has the focus: Cancel, the default, removes
// nothing; after Tab it is Remove.
//
// (Until issue #69 Enter did nothing in the confirmation: the buttons of the
// UI library the program had then, clui, reacted to Space only.)
func TestLibraryDeleteEnterPressesTheFocusedButton(t *testing.T) {
	lib, s := startStandardLibrary(t, Options{})

	// on Cancel, the default
	libraryAskRemove(s, 2, "Villette")
	s.Press("Enter")
	s.WaitGone("Remove book")
	s.WaitLibraryTitles(libraryStandardOrder)
	s.WaitLibrarySelected("2", "Bronte, Charlott")
	if got := lib.RecordFiles(); got != libraryStandardFiles {
		t.Errorf("records after Enter on Cancel = %q, want %q", got, libraryStandardFiles)
	}

	// the library has the keyboard again, and Enter was used up: it did
	// not open the selected book as well
	s.Press("Right")
	s.WaitLibraryStatus("Villette")
	s.Press("Left")
	s.WaitLibraryStatus("Bronte, Charlotte")

	// on Remove (the focus is shown by colour only)
	libraryAskRemove(s, 1, "Villette")
	s.Press("Tab", "Enter")
	s.WaitGone("Remove book")
	s.WaitLibraryTitles("Foundation, Bleak House, Anna Karenina, War and Peace")
	if got := lib.RecordFiles(); got != "anna.fb2 bleak.fb2 found.fb2 peace.fb2" {
		t.Errorf("records after Tab, Enter = %q, want all but zzz.fb2", got)
	}
	libraryBooksExist(t, lib)

	// Tab twice is Cancel again
	libraryAskRemove(s, 1, "Bleak House")
	s.Press("Tab", "Tab", "Enter")
	s.WaitGone("Remove book")
	s.WaitLibraryTitles("Foundation, Bleak House, Anna Karenina, War and Peace")
	if got := lib.RecordFiles(); got != "anna.fb2 bleak.fb2 found.fb2 peace.fb2" {
		t.Errorf("records after Tab, Tab, Enter = %q, want all but zzz.fb2", got)
	}
}

// Escape closes the confirmation without removing anything, like Cancel.
func TestLibraryDeleteEscapeCancels(t *testing.T) {
	lib, s := startStandardLibrary(t, Options{})

	libraryAskRemove(s, 2, "Villette")
	s.Press("Escape")
	s.WaitGone("Remove book")
	s.WaitLibraryTitles(libraryStandardOrder)
	if got := lib.RecordFiles(); got != libraryStandardFiles {
		t.Errorf("records after Escape = %q, want %q", got, libraryStandardFiles)
	}

	// also when Remove has the focus
	libraryPressDelete(s)
	s.Press("Tab", "Escape")
	s.WaitGone("Remove book")
	s.WaitLibraryTitles(libraryStandardOrder)
	if got := lib.RecordFiles(); got != libraryStandardFiles {
		t.Errorf("records after Tab, Escape = %q, want %q", got, libraryStandardFiles)
	}

	// Escape closed the confirmation only: the library is still open, has
	// the keyboard and its selection
	s.WaitLibrarySelected("2", "Bronte, Charlott")
	s.Press("Right")
	s.WaitLibraryStatus("Villette")
}

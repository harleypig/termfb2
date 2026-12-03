package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/app"
)

// failRecordWrites puts a directory that is not empty in the place of the
// record file of the open book of standardLibrary, Foundation, the second
// record, so that a save of its place fails; the function it returns puts
// it back out of the way, and the next save works.
func failRecordWrites(t *testing.T, s *shown) (restore func()) {
	t.Helper()
	record := filepath.Join(filepath.Dir(s.path), "conf", "book.db", "books", "00000000-0000-4000-8000-000000000002.json")
	if err := os.Remove(record); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(record, "in the way"), 0o755); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := os.RemoveAll(record); err != nil {
			t.Fatal(err)
		}
	}
}

// A save that falls due while the library is shown moves the open book in
// a list sorted by Done: the save at F2 failed, and the timer started by
// the move before it ends with the library open. The selection stays on
// the book the user selected, wherever its row is now, and the line under
// the table shows that book; Delete asks about it (#160 - the selection
// follows the book). Red if the selection stays on the row: the row of
// Anna Karenina is War and Peace's after the save.
func TestLibrarySaveKeepsTheSelectedBook(t *testing.T) {
	restoreSave := app.SaveAtOnce()
	t.Cleanup(restoreSave)
	s := openBook(t, standardLibrary())

	// Foundation, read half way, goes back to its first line: 0% once it
	// is saved
	s.press("Home")
	restoreRecord := failRecordWrites(t, s)
	s.press("F2")
	if !s.display.libraryOpen {
		t.Fatal("F2 did not open the library")
	}
	s.press("Right", "Right", "F4", "F4", "Left")
	if got, want := s.titles(), "Villette, Foundation, Anna Karenina, War and Peace, Bleak House"; got != want {
		t.Fatalf("sorted by Done the list is %q, want %q", got, want)
	}
	s.press("Down", "Down")
	s.wantSelected("3", "Anna Karenina", "Anna Karenina")

	restoreRecord()
	s.send(saveDue{})
	if got := s.titles(); !strings.HasPrefix(got, "Villette, Anna Karenina, War and Peace, ") {
		t.Fatalf("after the save the list is %q, want Foundation below War and Peace", got)
	}
	s.wantSelected("2", "Anna Karenina", "Anna Karenina")

	s.press("DC")
	if !s.display.asking || s.display.session.AskedTitle() != "Anna Karenina" {
		t.Errorf("Delete asks: %v, about %q; want Anna Karenina", s.display.asking, s.display.session.AskedTitle())
	}
}

// After a save at F2 that failed the place is still to be saved: a timer
// that ends while the library is shown saves nothing when the save is not
// due yet, and one is started again when the library closes.
func TestLibraryAfterAFailedSaveStartsTheTimer(t *testing.T) {
	s := openBook(t, standardLibrary())

	s.press("Down")
	restoreRecord := failRecordWrites(t, s)
	s.press("F2")
	restoreRecord()
	s.send(saveDue{})
	if len(s.waits) != 1 {
		t.Errorf("timers in the library: %v, want only the one of the move before it", s.waits)
	}

	s.press("Escape")
	if len(s.waits) != 2 {
		t.Errorf("after the library closed the timers are %v, want another one", s.waits)
	}
}

// A message in the line under the table stays when a save moves the rows;
// the selection follows its book all the same.
func TestLibrarySaveKeepsTheMessage(t *testing.T) {
	restoreSave := app.SaveAtOnce()
	t.Cleanup(restoreSave)
	s := openBook(t, standardLibrary())

	s.press("Home")
	restoreRecord := failRecordWrites(t, s)
	s.press("F2", "Right", "Right", "F4", "F4", "Left")
	// Delete on the open book says why it cannot be removed
	s.press("Down", "DC")
	message := s.status()
	if !strings.Contains(message, "cannot be removed") {
		t.Fatalf("the line under the table is %q, want why Foundation cannot be removed", message)
	}
	s.press("Down")
	s.wantSelected("3", "Anna Karenina", "Anna Karenina")
	s.press("Up", "DC")
	message = s.status()

	restoreRecord()
	s.send(saveDue{})
	if got := s.titles(); strings.HasPrefix(got, "Villette, Foundation, ") {
		t.Fatalf("the save did not move Foundation: %q", got)
	}
	rows, texts := s.reversed()
	if len(texts) != 1 || texts[0] != "Foundation" {
		t.Fatalf("in reverse video: %q in the rows %v, want Foundation", texts, rows)
	}
	if got := s.tableCells(s.text()[rows[0]-1])[0]; got == "2" {
		t.Errorf("Foundation is still selected in row 2, where the save took it from")
	}
	if got := s.status(); got != message {
		t.Errorf("the line under the table is %q, want the message %q", got, message)
	}
}

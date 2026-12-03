package tui

import (
	"testing"

	"github.com/harleypig/termreader/internal/app"
)

// When the selected cell is one the save changes, the Done of the open
// book, the line under the table shows it as the save left it, not as it
// was before: the selection follows Foundation, from 50% to 1%, and so does
// the line (#160 - the selection follows the book). The other tests of the
// save select a title, which reads the same before and after, so they stay
// green when the line is left as it was.
//
// Red if listMoved shows the cell again only when it is not told to (the
// cell argument ignored): the line then still says "50%".
func TestLibrarySaveShowsTheSelectedCellAsSaved(t *testing.T) {
	restoreSave := app.SaveAtOnce()
	t.Cleanup(restoreSave)
	s := openBook(t, standardLibrary())

	// Foundation, read half way, goes back to its first line: 1% once it
	// is saved, the share of its lines the reader shows there, and below
	// Bleak House, which nobody has opened
	s.press("Home")
	restoreRecord := failRecordWrites(t, s)
	s.press("F2", "Right", "Right", "F4", "F4")
	if got, want := s.titles(), "Villette, Foundation, Anna Karenina, War and Peace, Bleak House"; got != want {
		t.Fatalf("sorted by Done the list is %q, want %q", got, want)
	}
	s.press("Down")
	s.wantSelected("2", "50%", "50%")

	restoreRecord()
	s.send(saveDue{})
	if got, want := s.titles(), "Villette, Anna Karenina, War and Peace, Bleak House, Foundation"; got != want {
		t.Fatalf("after the save the list is %q, want %q", got, want)
	}
	s.wantSelected("5", "1%", "1%")
}

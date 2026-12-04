package app

import "testing"

// Going to the entry the reader is at already moves nothing, so nothing is
// due to be saved (#160): after the place was saved, in the same session,
// in the next one, which opens the book at the saved place, and at the last
// entry, which the display holds back to the last position (ReaderHeld).
// Goes red if GoToEntry counts a new line at the same place as a move (the
// held case), or compares the entry's place with one that carries what is
// saved beside it, the mark and the stamp of the file.
func TestGoToEntryWhereTheReaderIsSavesNothing(t *testing.T) {
	_, confDir := newTestSession(t)
	book := chaptersBook(t)
	s, _ := startAt(t, confDir, book, false, 60)

	s.GoToEntry(2)
	restore := SaveAtOnce()
	s.SaveIfDue()
	restore()
	if _, due := s.SaveWait(); due {
		t.Fatal("a save is still due after SaveIfDue")
	}

	s.GoToEntry(2)
	if _, due := s.SaveWait(); due {
		t.Error("going to the entry the reader is at made a save due")
	}

	if err := s.Finish(); err != nil {
		t.Fatal(err)
	}
	s, _ = startAt(t, confDir, book, false, 60)
	if s.CurrentEntry() != 2 {
		t.Fatalf("the next session opens in entry %d, want 2", s.CurrentEntry())
	}
	s.GoToEntry(2)
	if _, due := s.SaveWait(); due {
		t.Error("in the next session, going to the entry the reader is at made a save due")
	}

	// the last entry, which the display holds back to the last position
	last := s.length - 5
	s.GoToEntry(3)
	s.ReaderHeld(last, last)
	restore = SaveAtOnce()
	s.SaveIfDue()
	restore()
	s.GoToEntry(3)
	s.ReaderHeld(last, last)
	if _, due := s.SaveWait(); due {
		t.Error("going to the last entry again, held back, made a save due")
	}
}

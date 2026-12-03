package tui

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// The place in the book is saved while reading (issue #115): when the reader
// has moved, a timer is started for the time the session says, and its end
// has the session save. When that is due is the session's to say, and
// tested there; here it is what starts a timer and what does not.

func TestReaderStartsTheSaveTimer(t *testing.T) {
	s := openBook(t, bookOptions{})

	// nothing has moved: no timer, the help shown and closed included
	s.resize(90, 30)
	s.press("F1", "Escape")
	if len(s.waits) != 0 {
		t.Fatalf("timers were started without a move: %v", s.waits)
	}

	// The first move starts one, for the time the session says; further
	// moves start no other while it runs.
	cmd := s.send(typed(t, terminalKey(t, "Down"))...)
	if len(s.waits) != 1 || s.waits[0] <= 0 || s.waits[0] > 30*time.Second {
		t.Fatalf("after a move the timers are %v, want one of up to 30s", s.waits)
	}
	if _, ok := cmd().(saveDue); !ok {
		t.Errorf("the command of the move is not the timer")
	}
	s.press("Down", "PageDown")
	s.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	if len(s.waits) != 1 {
		t.Errorf("further moves started timers: %v", s.waits)
	}

	// The timer ends before the save is due: the session saves nothing yet,
	// and another timer is started for the rest of the time.
	s.send(saveDue{})
	if len(s.waits) != 2 || s.waits[1] > s.waits[0] {
		t.Errorf("after the timer ended early the timers are %v, want a second one, not longer", s.waits)
	}
}

// No timer is started while the library is shown. The save at F2 saved the
// place, so none is started when the library closes either: nothing is left
// to save (#160 - F2 clears the mark). After a save at F2 that failed one
// is: TestLibraryAfterAFailedSaveStartsTheTimer.
func TestLibraryStartsNoSaveTimer(t *testing.T) {
	s := openBook(t, bookOptions{conf: "useDb=1\n"})

	s.press("Down")
	s.press("F2")
	if !s.display.libraryOpen {
		t.Fatal("F2 did not open the library")
	}
	s.send(saveDue{})
	s.press("Down", "Up")
	if len(s.waits) != 1 {
		t.Errorf("timers in the library: %v, want only the one of the move before it", s.waits)
	}

	s.press("Escape")
	if s.display.libraryOpen {
		t.Fatal("Escape did not close the library")
	}
	if len(s.waits) != 1 {
		t.Errorf("after the library closed the timers are %v, want no other one", s.waits)
	}
}

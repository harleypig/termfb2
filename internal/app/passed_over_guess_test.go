package app

import (
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// Where a book opens at a guessed place (GuessNotice) and -show-passed-over
// was given (TellPassedOver), the bottom line has room for one notice, and
// the guess wins: it says where the reader is, which the list of what was
// passed over does not (#190, step 2, decision on the notice). Where the
// place is found, the passed-over notice is what is said.
//
// Falsifier: restorePlace setting the passed-over notice after the guess
// (the two assignments swapped), which makes the first case red; or not
// setting it at all, which makes the second red. Not covered: how a guessed
// place arises from a saved place of an earlier version, which
// TestGuessedPlaceIsTold pins.
func TestGuessedPlaceWinsOverPassedOver(t *testing.T) {
	cascade := testsupport.BuildKind(t, "epub-style-cascade")
	s := sessionIn(t, t.TempDir(), false)
	s.TellPassedOver()

	path := testsupport.TempFile(t, cascade.Name, cascade.Data)
	book, err := ReadBookLooks(s.ChooseBook(path), s.ReadsForm())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.Start(book, 80, 22); err != nil {
		t.Fatal(err)
	}

	// the guard against a vacuous pass: the book has something passed
	// over, so the second case can tell the two notices apart
	if s.passedOverNotice() == "" {
		t.Fatal("epub-style-cascade has nothing passed over; the test reads nothing")
	}

	s.restorePlace(nil, 0, len(s.lines), true)
	if s.placeNotice != GuessNotice {
		t.Errorf("a guessed place says %q, want the guess %q", s.placeNotice, GuessNotice)
	}

	s.restorePlace(nil, 0, len(s.lines), false)
	if want := s.passedOverNotice(); s.placeNotice != want {
		t.Errorf("a place found says %q, want %q", s.placeNotice, want)
	}
}

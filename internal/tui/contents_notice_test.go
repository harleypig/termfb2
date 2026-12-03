package tui

import (
	"strings"
	"testing"
)

// Where the notice of a book without a table of contents (issue #166)
// meets the notice of a guessed place (issue #173): both are in the bottom
// line of the reader, and the one that answers the key just pressed wins.
// t is the first key, so it clears the place notice as any key does, and
// the next key clears its own notice in turn.
//
// Red if t does not clear the place notice: it comes back after the next
// key. Putting the place notice ahead of the no-table notice in
// drawKeyHint does not turn it red on its own, because t clears the place
// notice before the line is drawn; the order matters only together with
// that.
func TestNoContentsNoticeOverThePlaceNotice(t *testing.T) {
	s := guessedBook(t, true)
	place := s.display.book.placeNotice
	if place == "" || !strings.Contains(s.bottomText(), place) {
		t.Fatalf("no place notice at the start: %q", s.bottomText())
	}

	s.press("t")
	if bottom := s.bottomText(); !strings.Contains(bottom, noContentsNotice) || strings.Contains(bottom, place) {
		t.Errorf("after t the bottom line is %q, want %q alone", bottom, noContentsNotice)
	}

	s.press("Down")
	if bottom := s.bottomText(); strings.Contains(bottom, noContentsNotice) || strings.Contains(bottom, place) {
		t.Errorf("after the next key the bottom line is %q, want neither notice", bottom)
	}
}

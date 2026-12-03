package tui

import (
	"strings"
	"testing"
)

// Where the table of contents (issue #166) meets the search (issue #175):
// the defaults taken when the two were brought together, each recorded on
// #166 with how to reverse it.

// The keys of the search do nothing in the table: /, ? and N neither open
// the entry line nor move the selection, and n with a search behind it
// does not go to the next match.
//
// Red if the table hands a key it does not know on to the reader: the entry
// line would open over the table, or n would move the text under it.
func TestContentsSearchKeysDoNothing(t *testing.T) {
	s := nestedBook(t, bookOptions{})
	s.press("/")
	s.enter("The lamp")
	top := s.display.book.top

	s.press("t")
	selected := s.session.CurrentEntry()
	s.selectedEntry(selected)
	for _, key := range []string{"/", "?", "n", "N"} {
		s.press(key)
		if s.display.search.entering || s.display.book.top != top {
			t.Fatalf("%s in the table: the entry line is open %v, the top moved from %d to %d",
				key, s.display.search.entering, top, s.display.book.top)
		}
		s.selectedEntry(selected)
	}
}

// t while the entry line of the search is open is a letter of what is
// looked for, not the key of the table.
//
// Red if the key of the table is asked for before the entry line: the
// table would open and the entry line would lose the letter.
func TestContentsKeyInTheSearchEntry(t *testing.T) {
	s := nestedBook(t, bookOptions{})
	s.press("/", "t")
	if s.display.contentsOpen || !s.display.search.entering {
		t.Fatalf("t in the entry line: the table is open %v, the entry line %v", s.display.contentsOpen, s.display.search.entering)
	}
	if bottom := s.bottomText(); !strings.Contains(bottom, "/t") {
		t.Errorf("the entry line is %q, want the t typed into it", bottom)
	}
}

// A search after going to an entry starts from the entry, the new top
// row, not from where the reader was before.
//
// Red if going to an entry leaves the search's starting point behind: the
// first match would be in Part One, the book's first lines.
func TestContentsSearchAfterGoingToAnEntry(t *testing.T) {
	s := nestedBook(t, bookOptions{})
	// Scene A is the sixth entry
	s.press("t", "Down", "Down", "Down", "Down", "Down", "Enter")
	s.wentTo(5, "Scene A")

	s.press("/")
	s.enter("The lamp")
	if got := s.session.CurrentEntry(); got != 5 {
		t.Errorf("the search went to entry %d, want 5 (Scene A); the top row is %q", got, s.text()[0])
	}
}

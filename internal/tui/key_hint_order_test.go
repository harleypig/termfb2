package tui

import (
	"testing"

	"github.com/harleypig/termreader/internal/app"
)

// The order of what the bottom line of the reader says, when two things
// that it can say are due at once (drawKeyHint, issue #160). Highest first:
// the entry line of the search, a notice of the search, the notice of a
// save from the settings screen (issue #168), the copy notice, the notice
// of a book without a table of contents, the notice of a guessed place.
//
// The states are set on the display directly, not reached through keys:
// any key takes the place notice down before the line is drawn, and each
// notice that answers a key goes with the next key, so through keys no two
// of them are ever up together and the order cannot be seen. This is what
// sees it.
//
// Every pair is set, so a swap of any two cases of drawKeyHint turns at
// least one pair red - among them a swap of the no-table case and the
// place-notice case, and the place-notice case moved above the entry line,
// which no test that presses keys can see. Not covered: the hint of the
// keys itself (TestKeyHintInTheBottomLine), and the views other than the
// reader, where none of these is drawn.
func TestKeyHintOrder(t *testing.T) {
	// highest first; set puts the state on the display, and shows is what
	// the bottom line says for it, without its corners and its line
	states := []struct {
		name  string
		set   func(d *display)
		shows string
	}{
		{"the entry line", func(d *display) {
			d.search.entering, d.search.typed = true, "abc"
		}, "/abc"},
		{"a search notice", func(d *display) {
			d.search.notice = noticeNotFound + "xyz"
		}, noticeNotFound + "xyz"},
		// the notice of a save from the settings screen (issue #168): it
		// answers a key, as the search notice and the copy notice do, and
		// sits between them
		{"the settings notice", func(d *display) {
			d.settingsNotice = pathNotice{before: "settings saved to", path: "/c/termreader.conf"}
		}, "settings saved to /c/termreader.conf"},
		{"the copy notice", func(d *display) { d.copied = true }, copiedNotice},
		{"the no-table notice", func(d *display) { d.noContents = true }, noContentsNotice},
		{"the place notice", func(d *display) {
			d.book.placeNotice = app.GuessNotice
		}, app.GuessNotice},
	}

	// each alone shows, so that the lowest one's text is checked as well:
	// in the pairs it is never the one that wins
	for _, state := range states {
		t.Run(state.name+" alone", func(t *testing.T) {
			s := openBook(t, bookOptions{})
			state.set(&s.display)
			if got := s.bottomText(); got != state.shows {
				t.Errorf("with %s alone up the bottom line is %q, want %q", state.name, got, state.shows)
			}
		})
	}

	for i, high := range states {
		for _, low := range states[i+1:] {
			t.Run(high.name+" over "+low.name, func(t *testing.T) {
				s := openBook(t, bookOptions{})
				high.set(&s.display)
				low.set(&s.display)
				if got := s.bottomText(); got != high.shows {
					t.Errorf("with %s and %s up the bottom line is %q, want %q", high.name, low.name, got, high.shows)
				}
			})
		}
	}
}

package tui

import "testing"

// Where the settings screen (issue #168) meets the place notice of a book
// opened at a guessed place (issue #173) in the bottom line of the reader.
// One order holds there: the entry line of the search while it is open;
// then the notice that answers the key just pressed - a search notice, the
// copy notice, the settings notice; the place notice only until the first
// key. Taken as a default when the two branches met; to reverse it, move
// the case of the place notice up in drawKeyHint.
//
// Goes red if the place notice outranks the settings notice, or if it stays
// after s.
func TestSettingsNoticeAndPlaceNotice(t *testing.T) {
	t.Run("s takes the place notice down", func(t *testing.T) {
		s := guessedBook(t, true)
		s.wantNotice(true, "on opening")
		s.press("s")
		if !s.display.settingsOpen {
			t.Fatal("s did not open the settings")
		}
		s.press("Escape")
		s.wantNotice(false, "after s and Escape")
	})

	t.Run("the settings notice outranks the place notice", func(t *testing.T) {
		s := guessedBook(t, true)
		s.display.settingsNotice = pathNotice{before: "settings saved to", path: "here"}
		if got := s.bottomText(); got != "settings saved to here" {
			t.Errorf("with both notices the bottom line is %q, want the settings notice", got)
		}
	})
}

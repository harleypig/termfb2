package tui

import (
	"strings"
	"testing"
)

// Where the settings screen (issue #168) meets the table of contents (issue
// #166), taken as defaults when the two branches met; each says how to
// reverse it.
//
//   - s does nothing in the table's view, and t nothing on the settings
//     screen or its question: each view keeps its own keys (to reverse, give
//     contentsPressed or settingsPressed a case for the other's key).
//   - The settings notice outranks the notice of a book without a table:
//     both answer a key, and only one can be the last (to reverse, move the
//     case of noContents above it in drawKeyHint). The entry line of the
//     search outranks both.
//   - chapter is offered among the values of readerTopLine on the screen,
//     after those of the default line (topLineOrder).
//
// Goes red if s opens the settings over the table, if t opens the table over
// the settings or their question, if the bottom line puts the notice of no
// table or the settings notice over the entry line of the search, or the
// first over the second, or if chapter has no row.
func TestSettingsMeetTheTableOfContents(t *testing.T) {
	t.Run("s in the table of contents", func(t *testing.T) {
		s := nestedBook(t, bookOptions{})
		s.press("t")
		if !s.display.contentsOpen {
			t.Fatal("t did not open the table of contents")
		}
		s.press("s")
		if s.display.settingsOpen || !s.display.contentsOpen {
			t.Errorf("s in the table: settings open %v, table open %v", s.display.settingsOpen, s.display.contentsOpen)
		}
	})

	t.Run("t on the settings screen and its question", func(t *testing.T) {
		s := nestedBook(t, bookOptions{})
		s.press("s")
		s.press("t")
		if s.display.contentsOpen || !s.display.settingsOpen {
			t.Errorf("t on the screen: table open %v, settings open %v", s.display.contentsOpen, s.display.settingsOpen)
		}
		s.selectSetting("justify", "")
		s.press("Right", "Escape")
		if !s.display.settings.leaving {
			t.Fatal("Escape after a change did not ask")
		}
		s.press("t")
		if s.display.contentsOpen || !s.display.settings.leaving {
			t.Errorf("t on the question: table open %v, still asking %v", s.display.contentsOpen, s.display.settings.leaving)
		}
	})

	t.Run("the bottom line", func(t *testing.T) {
		s := nestedBook(t, bookOptions{})
		s.display.settingsNotice = pathNotice{before: "settings saved to", path: "here"}
		s.display.noContents = true
		if got := s.bottomText(); got != "settings saved to here" {
			t.Errorf("with the settings notice and no table the bottom line is %q", got)
		}
		s.display.search.entering = true
		if got := s.bottomText(); strings.Contains(got, "settings saved") || strings.Contains(got, noContentsNotice) {
			t.Errorf("the entry line of the search gives way to %q", got)
		}
	})

	t.Run("chapter among the values of the line at the top", func(t *testing.T) {
		s := nestedBook(t, bookOptions{})
		s.press("s")
		found := false
		for _, item := range s.display.settings.items() {
			if s.display.settings.list[item.setting].Name == "readerTopLine" && item.name == "chapter" {
				found = true
			}
		}
		if !found {
			t.Error("readerTopLine has no row for chapter")
		}
	})
}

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

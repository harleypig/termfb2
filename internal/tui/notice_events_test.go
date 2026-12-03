package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// The notices that answer a key in the reader - the copy notice, the notice
// of a search, the notice of a book without a table of contents - go with
// the next key, move of the mouse or change of the terminal (update, issue
// #160). Each notice is brought up by its own key, as a reader would, and
// is seen in the bottom line before the event, so that "gone after it" is
// not a notice that was never there.
//
// Goes red if a resize, a paste, a click that turns the page (in the bottom
// band; a click between the bands keeps them, TestClickBetweenTheBandsKeeps
// TheScreen) or a turn of the wheel no longer
// takes down any one of the three: each of the twelve cases is its own
// subtest. Not covered here: a key (the tests of each notice press one),
// and the place notice, which a resize keeps
// (TestPlaceNoticeGoneAtTheFirstEvent).
func TestNoticeGoneAtTheNextEvent(t *testing.T) {
	notices := []struct {
		name  string
		bring func(s *shown)
		shows string
	}{
		{"copy", func(s *shown) { s.press("c") }, copiedNotice},
		{"search", func(s *shown) {
			s.press("/")
			s.enter("no such words")
		}, noticeNotFound + "no such words"},
		{"no table", func(s *shown) { s.press("t") }, noContentsNotice},
	}
	events := []struct {
		name string
		send func(s *shown)
	}{
		{"resize", func(s *shown) { s.resize(70, 20) }},
		{"paste", func(s *shown) { s.send(tea.PasteMsg{Content: "text"}) }},
		{"click", func(s *shown) { s.click(0, 10, 24) }},
		{"wheel", func(s *shown) { s.click(65, 10, 10) }},
	}

	for _, n := range notices {
		for _, e := range events {
			t.Run(n.name+"/"+e.name, func(t *testing.T) {
				// the book of openBook has no table of contents
				s := openBook(t, bookOptions{})
				n.bring(s)
				if got := s.bottomText(); got != n.shows {
					t.Fatalf("after its key the bottom line is %q, want %q", got, n.shows)
				}
				e.send(s)
				if got, want := s.bottomRow(), s.bottomLine(s.display.width); got != want {
					t.Errorf("after a %s the bottom line is %q, want the keys %q", e.name, got, want)
				}
			})
		}
	}
}

// A key that does nothing in the reader leaves a notice where it is (#160):
// Shift or Ctrl pressed alone, which only a terminal that reports every key
// sends, and Ctrl+L, which draws the same screen again. The three notices
// that answer a key and the guessed place are each seen before the key and
// after it; Ctrl+L still asks for the screen to be drawn again.
//
// Goes red if a lone modifier or Ctrl+L takes a notice down, as any other
// key does.
func TestNoticeStaysThroughKeysThatDoNothing(t *testing.T) {
	keys := []struct {
		name string
		key  tea.KeyPressMsg
	}{
		{"shift", tea.KeyPressMsg{Code: tea.KeyLeftShift}},
		{"ctrl", tea.KeyPressMsg{Code: tea.KeyRightCtrl}},
		{"ctrl+l", tea.KeyPressMsg{Code: 'l', Mod: tea.ModCtrl}},
	}
	notices := []struct {
		name  string
		bring func(s *shown)
		shows string
	}{
		{"copy", func(s *shown) { s.press("c") }, copiedNotice},
		{"search", func(s *shown) {
			s.press("/")
			s.enter("no such words")
		}, noticeNotFound + "no such words"},
		{"no table", func(s *shown) { s.press("t") }, noContentsNotice},
	}

	for _, k := range keys {
		for _, n := range notices {
			t.Run(n.name+"/"+k.name, func(t *testing.T) {
				s := openBook(t, bookOptions{})
				n.bring(s)
				for _, when := range []string{"before", "after"} {
					if got := s.bottomText(); got != n.shows {
						t.Fatalf("%s %s the bottom line is %q, want %q", when, k.name, got, n.shows)
					}
					cmd := s.send(k.key)
					if k.name == "ctrl+l" && !redraws(cmd) {
						t.Errorf("Ctrl+L did not draw the screen again")
					}
				}
			})
		}
		t.Run("guessed place/"+k.name, func(t *testing.T) {
			s := guessedBook(t, true)
			s.resize(70, 20)
			s.wantNotice(true, "before "+k.name)
			s.send(k.key)
			s.wantNotice(true, "after "+k.name)
		})
	}
}

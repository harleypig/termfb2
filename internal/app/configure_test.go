package app

import (
	"reflect"
	"strings"
	"testing"

	cf "github.com/harleypig/termreader/internal/config"
)

// A configuration changed while the program runs (issue #168): Configure
// gives the running program a configuration with a change in it.

// configured starts the uneven book at width, moves the reader into its
// long first paragraph, where a line begins inside the paragraph, and
// returns the session.
func configured(t *testing.T, width int) *Session {
	t.Helper()
	_, confDir := newTestSession(t)
	s, view := startAt(t, confDir, unevenBook(t), false, width)
	s.ReaderMoved(5, view.Lines)
	if s.place.Offset == 0 {
		t.Fatalf("line 5 holds %+v, want a place inside a paragraph", s.place)
	}
	// as if that move were saved: Configure must not count as one
	s.moved = false
	return s
}

// changed returns the session's configuration with changes in it, as the
// settings screen makes it.
func changed(t *testing.T, s *Session, changes ...cf.Change) *cf.Config {
	t.Helper()
	conf, err := s.Config().WithChanges(changes, false)
	if err != nil {
		t.Fatalf("WithChanges(%v): %v", changes, err)
	}
	return conf
}

// The settings that format the rows - justify, readerPages and
// readerMaxWidth - format the book again, and the same text stays at the
// top; the place is not moved, so nothing is to be saved.
//
// Goes red if Configure does not format the book again for one of them (the
// rows stay as they were: not justified, the old page width or number of
// pages), or finds the line at the top otherwise than from the place
// (checkHolds), or counts the change as a move of the reader.
func TestConfigureFormatsTheRowsAgain(t *testing.T) {
	cases := []struct {
		name   string
		change cf.Change
		width  int
		check  func(t *testing.T, s *Session, view BookView)
	}{
		{"justify", cf.Change{Name: "justify", Value: "on"}, 60, func(t *testing.T, s *Session, _ BookView) {
			if !strings.Contains(s.BookLine(s.position), "  ") {
				t.Errorf("line %q is not justified", s.BookLine(s.position))
			}
		}},
		{"two pages", cf.Change{Name: "readerPages", Value: "two"}, 100, func(t *testing.T, _ *Session, view BookView) {
			if view.Pages != 2 || view.PageWidth != 48 {
				t.Errorf("%d pages of %d, want 2 of 48", view.Pages, view.PageWidth)
			}
		}},
		{"one page", cf.Change{Name: "readerPages", Value: "one"}, 200, func(t *testing.T, _ *Session, view BookView) {
			if view.Pages != 1 || view.PageWidth != 200 {
				t.Errorf("%d pages of %d, want 1 of 200", view.Pages, view.PageWidth)
			}
		}},
		{"width", cf.Change{Name: "readerMaxWidth", Value: "40"}, 100, func(t *testing.T, s *Session, view BookView) {
			if view.PageWidth != 40 || len([]rune(s.BookLine(s.position))) > 40 {
				t.Errorf("page width %d, line %q; want 40", view.PageWidth, s.BookLine(s.position))
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := configured(t, c.width)
			place, before := s.place, s.lines

			result := s.Configure(changed(t, s, c.change), c.width)
			if len(s.lines) == len(before) && reflect.DeepEqual(s.lines[s.position], before[s.position]) && c.name != "justify" {
				t.Errorf("the rows are as they were")
			}
			c.check(t, s, result.Book)
			checkHolds(t, s, place, c.name)
			if s.place != place || s.moved {
				t.Errorf("the place moved to %+v (moved %v), want %+v", s.place, s.moved, place)
			}
			if result.Book.Position != s.position || result.Book.Lines != len(s.lines) {
				t.Errorf("the view shows line %d of %d, the session is at %d of %d",
					result.Book.Position, result.Book.Lines, s.position, len(s.lines))
			}
		})
	}
}

// The line at the top, the colours and the mouse reach the display at once.
//
// Goes red if Configure keeps the old top line in its view, or does not
// hand the display the new colours or readerMouse.
func TestConfigureTopLineColoursAndMouse(t *testing.T) {
	s := configured(t, 80)
	result := s.Configure(changed(t, s,
		cf.Change{Name: "readerTopLine", Value: "title"},
		cf.Change{Name: "textColor", Value: "yellow"},
		cf.Change{Name: "backColor", Value: "blue"},
		cf.Change{Name: "readerMouse", Value: "select"},
	), 80)

	if result.Book.Title != "Uneven" {
		t.Errorf("title %q, want only the title of the book", result.Book.Title)
	}
	if result.TextColor.Name != cf.ColourYellow || result.BackColor.Name != cf.ColourBlue {
		t.Errorf("colours %+v on %+v, want yellow on blue", result.TextColor, result.BackColor)
	}
	if !result.MouseSelects {
		t.Error("readerMouse = select did not reach the display")
	}
	if got := s.ReaderMoved(6, len(s.lines)); got != "Uneven" {
		t.Errorf("after a move the title is %q", got)
	}
}

// A change of readerSearch makes the kept search again for the new kind:
// n repeats it as a regular expression after text, and as text after a
// regular expression. Text that is no regular expression is dropped.
//
// Goes red if Configure keeps the matcher of the old kind (n finds the
// same match as before the change), or keeps a search it cannot make.
func TestConfigureMakesTheSearchAgain(t *testing.T) {
	s := configured(t, 80)

	// as text, "paragraph 1." is only "Short paragraph 1."; as a regular
	// expression it is "Short paragraph 10." as well
	first := s.Search("paragraph 1.", false, 0)
	if first.Outcome != SearchFound {
		t.Fatalf("search: %+v", first)
	}
	if again := s.SearchAgain(false, first.Line); again.Outcome != SearchWrapped || again.Line != first.Line {
		t.Fatalf("as text n found %+v, want the same line %d again", again, first.Line)
	}

	result := s.Configure(changed(t, s, cf.Change{Name: "readerSearch", Value: "regexp"}), 80)
	if result.SearchDropped {
		t.Fatal("the search was dropped")
	}
	ten := s.SearchAgain(false, first.Line)
	if ten.Outcome != SearchFound || !strings.HasPrefix(strings.TrimSpace(s.BookLine(ten.Line)), "Short paragraph 10.") {
		t.Errorf("as a regular expression n found %+v %q, want Short paragraph 10.", ten, s.BookLine(ten.Line))
	}

	s.Configure(changed(t, s, cf.Change{Name: "readerSearch", Value: "text"}), 80)
	if again := s.SearchAgain(false, first.Line); again.Line != first.Line {
		t.Errorf("as text again n found %+v %q, want line %d", again, s.BookLine(again.Line), first.Line)
	}

	s.Search("(paragraph", false, 0)
	result = s.Configure(changed(t, s, cf.Change{Name: "readerSearch", Value: "regexp"}), 80)
	if !result.SearchDropped {
		t.Error("a search that is no regular expression was kept")
	}
	if got := s.SearchAgain(false, 0); got.Outcome != SearchNone {
		t.Errorf("n after the search was dropped: %+v", got)
	}
}

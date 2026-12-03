package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/harleypig/termreader/internal/app"
	"github.com/harleypig/termreader/internal/common"
	cf "github.com/harleypig/termreader/internal/config"
	"github.com/harleypig/termreader/internal/fb2text"
)

// A book opened at a place that is a guess says so in the bottom line of the
// reader (issue #173): its place was saved by an earlier version as a line
// and a number of lines only, and its file has changed since. The notice
// stays until the first key, paste or mouse event, and through a resize.

// guessedBook opens the long book the way Run does, from a last file of an
// earlier version (three lines: the book, line 30 of 120). If changed is
// set the book file is newer than the last file, so the place is a guess;
// else it is older, and the book opens as it always did.
func guessedBook(t *testing.T, changed bool) *shown {
	t.Helper()
	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf")
	if err := os.MkdirAll(confDir, 0o755); err != nil {
		t.Fatal(err)
	}
	book := writeBook(t, dir, bookOptions{})
	last := filepath.Join(confDir, common.LASTFILE)
	if err := os.WriteFile(last, []byte(book+"\n30\n120\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	lastTime, bookTime := time.Now().Add(-time.Hour), time.Now()
	if !changed {
		bookTime = lastTime.Add(-time.Hour)
	}
	if err := os.Chtimes(last, lastTime, lastTime); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(book, bookTime, bookTime); err != nil {
		t.Fatal(err)
	}

	s := &shown{t: t}
	conf, err := cf.InitConfigIn(confDir)
	if err != nil {
		t.Fatal(err)
	}
	unspaced(conf)
	s.conf, s.session = conf, app.NewSession(conf)
	b, err := app.ReadBook(s.session.ChooseBook(book))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.session.OpenLibrary(); err != nil {
		t.Fatal(err)
	}
	s.path = b.FileName
	view, err := s.session.Start(b, textWidth(80), drawnRowsOf(80, 24))
	if err != nil {
		t.Fatal(err)
	}
	s.display = newDisplay(s.conf, s.session, view, 80, 24)
	timer := saveTimer
	t.Cleanup(func() { saveTimer = timer })
	saveTimer = func(time.Duration) tea.Cmd {
		return func() tea.Msg { return saveDue{} }
	}

	var parsed []fb2text.Line
	s.info, parsed, err = fb2text.ParseBook(s.path, true)
	if err != nil {
		t.Fatal(err)
	}
	s.lines, err = fb2text.FormatBook(parsed, textWidth(80), s.conf.Justify)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// bottomRow returns the bottom line of the screen.
func (s *shown) bottomRow() string {
	screen := s.screen()
	return screen[len(screen)-1]
}

// wantNotice fails the test unless the bottom line shows the notice, or
// unless it is the one of the keys, as want says.
func (s *shown) wantNotice(want bool, when string) {
	s.t.Helper()
	bottom := s.bottomRow()
	if has := strings.Contains(bottom, app.GuessNotice[:40]); has != want {
		s.t.Errorf("%s the bottom line is %q; the notice shown: %v, want %v", when, bottom, has, want)
	}
	if !want && bottom != s.bottomLine(s.display.width) {
		s.t.Errorf("%s the bottom line is %q, want %q", when, bottom, s.bottomLine(s.display.width))
	}
}

// Goes red if the notice is not shown for a guessed place, is shown for a
// book whose file has not changed, or opens the book somewhere other than
// the saved line.
func TestPlaceNoticeShownForAGuess(t *testing.T) {
	s := guessedBook(t, true)
	s.wantNotice(true, "on opening")
	s.wantAt(30)

	s = guessedBook(t, false)
	s.wantNotice(false, "on opening a book whose file has not changed")
	s.wantAt(30)
}

// Goes red if a key, a paste, a click that turns the page or the wheel
// leaves the notice up, or if a resize takes it down. The click is in the
// bottom band of the 20 rows (2 rows); one between the bands keeps it
// (TestClickBetweenTheBandsKeepsTheScreen).
func TestPlaceNoticeGoneAtTheFirstEvent(t *testing.T) {
	events := []struct {
		name string
		send func(s *shown)
	}{
		{"key", func(s *shown) { s.press("Down") }},
		{"paste", func(s *shown) { s.send(tea.PasteMsg{Content: "text"}) }},
		{"click", func(s *shown) { s.click(0, 10, 20) }},
		{"wheel", func(s *shown) { s.click(65, 10, 10) }},
	}
	for _, e := range events {
		t.Run(e.name, func(t *testing.T) {
			s := guessedBook(t, true)
			s.resize(70, 20)
			s.wantNotice(true, "after a resize")
			e.send(s)
			s.wantNotice(false, "after a "+e.name)
		})
	}
}

// In a terminal that is too small its own notice covers the screen, so the
// place notice cannot be seen there: a key or a click then does not take it
// down, and it is still shown when the terminal is large enough again,
// until the first key after that (issue #160).
//
// Goes red if a key or a click in a terminal that is too small takes the
// place notice down (update without its guard), or if the first key in a
// terminal that is large enough again leaves it up.
func TestPlaceNoticeKeptWhileTheTerminalIsTooSmall(t *testing.T) {
	s := guessedBook(t, true)
	s.resize(20, 10)
	if !s.display.tooSmall() {
		t.Fatal("a terminal of 20x10 is not too small; the test needs one that is")
	}
	s.press("Down")
	s.click(0, 5, 5)
	s.resize(80, 24)
	s.wantNotice(true, "after a key and a click in a terminal that is too small")

	s.press("Down")
	s.wantNotice(false, "after the first key in a terminal that is large enough")
}

// Goes red if a control character in the notice reaches the terminal: the
// bottom line shows only what can be printed.
func TestPlaceNoticeCarriesNoControlCharacter(t *testing.T) {
	s := guessedBook(t, true)
	s.display.book.placeNotice = "changed\x1b[2J\x07\r\nbook\x9b31m"

	bottom := strings.Split(s.display.View().Content, "\n")
	row := bottom[len(bottom)-1]
	for _, bad := range []string{"\x1b[2J", "\x07", "\r", "\x9b", "\u009b"} {
		if strings.Contains(row, bad) {
			t.Errorf("the bottom line carries %q to the terminal: %q", bad, row)
		}
	}
	if !strings.Contains(s.bottomRow(), "changed") || !strings.Contains(s.bottomRow(), "book") {
		t.Errorf("the bottom line is %q, want the printable text of the notice", s.bottomRow())
	}
}

// The place notice and the search share the bottom line (issues #173 and
// #175). The entry line takes all of it while it is open; else a notice
// that answers the last key shows; the place notice shows only until the
// first key, paste or mouse event, whatever that is, and not again after
// it. A resize is no key.
//
// Goes red if the place notice comes back once the first key has been
// pressed, is taken down by a resize, or if a resize closes the entry line.
// The order of the two in drawKeyHint is not seen here, since the first key
// takes the place notice down before the line is drawn: TestKeyHintOrder
// pins it.
func TestPlaceNoticeAndSearch(t *testing.T) {
	t.Run("slash first shows the entry line", func(t *testing.T) {
		s := guessedBook(t, true)
		s.wantNotice(true, "on opening")
		s.press("/")
		if got := s.bottomText(); got != "/" {
			t.Errorf("after / as the first key the bottom line is %q, want the entry line %q", got, "/")
		}
	})

	t.Run("escape from the entry shows the hint", func(t *testing.T) {
		s := guessedBook(t, true)
		s.press("/")
		s.typeText("abc")
		s.press("Escape")
		s.wantNotice(false, "after / and Escape from the entry line")
	})

	t.Run("a search first shows its notice", func(t *testing.T) {
		s := guessedBook(t, true)
		s.press("/")
		s.enter("no such words")
		if got, want := s.bottomText(), noticeNotFound+"no such words"; got != want {
			t.Errorf("after a search as the first action the bottom line is %q, want %q", got, want)
		}
		s.press("Down")
		s.wantNotice(false, "after the search and a key")
	})

	t.Run("a resize before a key keeps the notice", func(t *testing.T) {
		s := guessedBook(t, true)
		s.resize(70, 20)
		s.wantNotice(true, "after a resize before any key")
	})

	t.Run("a resize keeps the entry line", func(t *testing.T) {
		s := guessedBook(t, true)
		s.press("/")
		s.typeText("abc")
		s.resize(70, 20)
		if got := s.bottomText(); got != "/abc" {
			t.Errorf("after a resize with the entry line open the bottom line is %q, want %q", got, "/abc")
		}
	})
}

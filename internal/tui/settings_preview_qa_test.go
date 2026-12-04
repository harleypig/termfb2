package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/harleypig/termreader/internal/app"
)

// More checks of the settings screen over the whole screen and its preview
// (#231), from the testing of its pull request.

// shownRows returns what the display shows above its bottom line, colours
// and looks included: the screen as the terminal gets it, but for the line
// that differs between the preview and the reader on purpose.
func (s *shown) shownRows() string {
	lines := strings.Split(s.display.View().Content, "\n")
	return strings.Join(lines[:len(lines)-1], "\n")
}

// A click on the bottom line of the settings screen shows the preview
// exactly on the cells of the label, its two spaces included, at every
// width from the smallest terminal to well past where the long label fits:
// the cell before it and the cell after it do nothing. The label's cells
// are found from the drawn screen, by their look, so the check reads what
// is drawn rather than what settingsHint says.
//
// Goes red if the click range is one cell longer or shorter at either end
// than the label as drawn (an off-by-one in settingsClicked, or the mouse's
// columns counted from 1 there), or the label touches the frame's corner:
// a cell of the frame stays between them (#160), where at 32 and 45
// columns the label's last space stood next to the corner.
func TestSettingsPreviewLabelClickRange(t *testing.T) {
	for cols := app.MinTerminalWidth; cols <= 60; cols++ {
		s := openBook(t, bookOptions{conf: settingsConf, cols: cols, rows: app.MinTerminalHeight})
		s.press("s")
		row := s.display.height - 1
		screen := drawnScreenNow(s.display)
		first, last := -1, -1
		for x := range screen.width {
			if screen.at(x, row).look == lookSelected {
				if first < 0 {
					first = x
				}
				last = x
			}
		}
		if first < 1 || last > cols-3 {
			t.Fatalf("at %d columns the label is drawn on cells %d to %d, want it inside the frame, a cell from its corner", cols, first, last)
		}

		// the mouse counts columns from 1, the screen from 0
		for _, c := range []struct {
			x    int
			want bool
		}{{first - 1, false}, {first, true}, {last, true}, {last + 1, false}} {
			s := openBook(t, bookOptions{conf: settingsConf, cols: cols, rows: app.MinTerminalHeight})
			s.press("s")
			item := s.display.settings.item
			s.click(0, c.x+1, row+1)
			if s.display.settings.previewing != c.want {
				t.Errorf("at %d columns a click on cell %d (label %d to %d): preview %v, want %v",
					cols, c.x, first, last, s.display.settings.previewing, c.want)
			}
			if s.display.settings.item != item || len(s.display.settings.changes) != 0 {
				t.Errorf("at %d columns a click on cell %d of the bottom line selected or changed a setting", cols, c.x)
			}
		}
	}
}

// With readerMouse = select the terminal has the mouse back as soon as the
// settings screen is left, by every way of leaving it - Escape with nothing
// changed, and each answer of the question - and after a preview as well.
// The settings screen itself, and the preview, take the mouse, as the
// settings screen did before #231.
//
// Goes red if any way of leaving keeps the mouse (MouseModeCellMotion where
// the reader asks for none), or the screen leaves it.
func TestSettingsLeavingGivesTheMouseBack(t *testing.T) {
	ways := []struct {
		name string
		keys []string
	}{
		{"Escape, nothing changed", []string{"p", "x", "Escape"}},
		{"Save", []string{"p", "x", "Down", "Right", "Escape", "Enter"}},
		{"This run", []string{"p", "x", "Down", "Right", "Escape", "Right", "Enter"}},
		{"Drop", []string{"p", "x", "Down", "Right", "Escape", "Right", "Right", "Enter"}},
	}
	for _, w := range ways {
		s := openBook(t, bookOptions{conf: settingsConf + "readerMouse = select\n"})
		s.press("s")
		if s.display.View().MouseMode != tea.MouseModeCellMotion {
			t.Fatalf("%s: the settings screen leaves the mouse", w.name)
		}
		s.press(w.keys...)
		if s.display.settingsOpen {
			t.Fatalf("%s: the settings screen is still open", w.name)
		}
		if s.display.View().MouseMode != tea.MouseModeNone {
			t.Errorf("%s: the reader keeps the mouse after the settings screen", w.name)
		}
	}
}

// Opening the settings screen, looking at the preview and leaving with
// nothing changed leaves the reader as it was, from each state the reader
// can be in: in the middle of a book, held at its end, a book shorter than
// the screen, a damaged book with its notice on the screen, and search
// results marked. The preview shows the same as well. Compared with the
// colours and the looks, above the bottom line.
//
// Goes red if the settings screen or its preview moves the place, drops
// the notice or the marks, or draws the reader differently afterwards.
func TestSettingsRoundTripLeavesTheReaderAsItWas(t *testing.T) {
	states := []struct {
		name  string
		o     bookOptions
		setup func(s *shown)
	}{
		{"the middle", bookOptions{conf: settingsConf}, func(s *shown) { s.press("PageDown", "PageDown", "Down") }},
		{"the end", bookOptions{conf: settingsConf}, func(s *shown) { s.press("End") }},
		{"a short book", bookOptions{conf: settingsConf, paragraphs: []string{"One.", "Two.", "Three."}}, func(*shown) {}},
		{"a damaged book", bookOptions{conf: settingsConf, cut: true, paragraphs: []string{"One.", "Two."}},
			func(s *shown) { s.press("PageDown") }},
		{"search marks", bookOptions{conf: settingsConf}, func(s *shown) {
			s.press("/")
			s.enter("Paragraph 05")
		}},
	}
	for _, st := range states {
		s := openBook(t, st.o)
		st.setup(s)
		before, top, marks := s.shownRows(), s.display.book.top, s.markedText()
		if st.name == "search marks" && marks == "" {
			t.Fatal("search marks: nothing is marked; the check would read nothing")
		}
		if st.name == "a damaged book" && !strings.Contains(strings.Join(s.screen(), "\n"), "damaged") {
			t.Fatal("a damaged book: no notice on the screen; the check would read nothing")
		}

		s.press("s", "p")
		if got := s.shownRows(); got != before {
			t.Errorf("%s: the preview differs from the reader before the settings:\n%s\nwant\n%s",
				st.name, strings.Join(s.screen(), "\n"), before)
		}
		s.press("x", "Escape")
		if s.display.settingsOpen {
			t.Fatalf("%s: Escape with nothing changed did not leave", st.name)
		}
		if got := s.shownRows(); got != before || s.display.book.top != top || s.markedText() != marks {
			t.Errorf("%s: after the settings the reader is at line %d (was %d), marks %q (were %q), and shows\n%s",
				st.name, s.display.book.top, top, s.markedText(), marks, strings.Join(s.screen(), "\n"))
		}
	}
}

// For a change of each kind of setting the preview is the reader as it is
// after leaving with This run, colours and looks included: a colour, the
// margin, the paragraph space, the end mark and the end space (at the end
// of the book, where they show), a value of the top line, and readerMouse.
// The change is checked to show at all, so the comparison is not of two
// unchanged screens.
//
// Goes red if the preview is drawn from anything but the configuration the
// program runs with after This run, for any of these settings.
func TestSettingsPreviewIsWhatLeavingShows(t *testing.T) {
	changes := []struct {
		name, value string
		keys        []string
		atEnd       bool
	}{
		{"textColor", "", []string{"Right"}, false},
		{"readerMargin", "", []string{"Right"}, false},
		{"readerParagraphSpace", "", []string{"Right"}, false},
		{"readerEndMark", "", []string{"Right"}, true},
		// less space: the held end comes down a row (more is not seen at
		// the end, where the text at the top stays, as on leaving)
		{"readerEndSpace", "", []string{"Left", "Left", "Left", "Left", "Left", "Left"}, true},
		{"readerTopLine", "title", []string{"Right"}, false},
		{"readerMouse", "", []string{"Left"}, false},
	}
	for _, c := range changes {
		s := openBook(t, bookOptions{conf: settingsConf})
		if c.atEnd {
			s.press("End")
		} else {
			s.press("PageDown")
		}
		before := s.shownRows()
		s.press("s")
		s.selectSetting(c.name, c.value)
		s.press(c.keys...)
		if len(s.display.settings.changes) == 0 {
			t.Fatalf("%s: %v changed nothing", c.name, c.keys)
		}
		s.press("p")
		preview := s.shownRows()
		s.press("x", "Escape", "Right", "Enter")
		if s.display.settingsOpen {
			t.Fatalf("%s: This run did not leave", c.name)
		}
		if got := s.shownRows(); got != preview {
			t.Errorf("%s: after This run the reader shows\n%s\nwant the preview:\n%s", c.name, got, preview)
		}
		if c.name != "readerMouse" && preview == before {
			t.Errorf("%s: the change shows nothing in the reader; the check compares two unchanged screens", c.name)
		}
	}
}

// While a number is typed the bottom line has no label (P)review (#160):
// p types nothing and shows no preview there, and a click on the bottom
// line does nothing, so a label would offer what the screen does not do.
// The keys stay, uncut. Once the number is taken, or typing stops with
// Escape, the label is back.
//
// Goes red if the label is drawn while a number is typed, as it was.
func TestSettingsNoPreviewLabelWhileTyping(t *testing.T) {
	for _, cols := range []int{app.MinTerminalWidth, 80} {
		s := openBook(t, bookOptions{conf: settingsConf, cols: cols, rows: app.MinTerminalHeight})
		s.press("s")
		s.selectSetting("readerMaxWidth", "")
		bottom := func() (string, bool) {
			screen := drawnScreenNow(s.display)
			text, selected := "", false
			for x := range screen.width {
				cell := screen.at(x, s.display.height-1)
				text += cell.text
				selected = selected || cell.look == lookSelected
			}
			return text, selected
		}
		keys, _, _ := s.display.settingsHint()

		s.press("7")
		if !s.display.settings.typing {
			t.Fatalf("at %d columns a digit on readerMaxWidth does not type", cols)
		}
		text, selected := bottom()
		if strings.Contains(text, "(P)review") || selected {
			t.Errorf("at %d columns while typing the bottom line is %q, with the label", cols, text)
		}
		if !strings.Contains(text, keys) {
			t.Errorf("at %d columns while typing the bottom line is %q, without the keys %q", cols, text, keys)
		}

		s.press("Escape")
		if text, selected := bottom(); !strings.Contains(text, "(P)review") || !selected {
			t.Errorf("at %d columns after typing the bottom line is %q, without the label", cols, text)
		}
	}
}

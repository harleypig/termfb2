package tui

import (
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/harleypig/termreader/internal/app"
)

// The reader that leaves the mouse to the terminal, readerMouse = select,
// and the copy key (issue #147).

// selectConf is the configuration of a reader that leaves the mouse to the
// terminal.
const selectConf = "readerMouse = select\n"

// selectingAt opens the long book with readerMouse set to value, at line
// 50.
func selectingAt(t *testing.T, conf string) *shown {
	t.Helper()
	s := openBook(t, bookOptions{conf: conf})
	for range 50 {
		s.press("Down")
	}
	return s
}

// The program asks for the mouse in the reader only if it takes it; the
// library and its question take it in either case, and the help takes it
// as the view under it does.
func TestReaderMouseModeFollowsTheView(t *testing.T) {
	for _, tt := range []struct {
		conf   string
		reader tea.MouseMode
	}{
		{"", tea.MouseModeCellMotion},
		{"readerMouse = page\n", tea.MouseModeCellMotion},
		{selectConf, tea.MouseModeNone},
	} {
		o := standardLibrary()
		o.conf = tt.conf
		s := openBook(t, o)
		want := func(where string, mode tea.MouseMode) {
			t.Helper()
			if got := s.display.View().MouseMode; got != mode {
				t.Errorf("conf %q: in %s the mouse mode is %v, want %v", tt.conf, where, got, mode)
			}
		}

		want("the reader", tt.reader)
		s.press("F1")
		want("the help of the reader", tt.reader)
		s.press("Escape", "F2")
		want("the library", tea.MouseModeCellMotion)
		s.press("F1")
		want("the help of the library", tea.MouseModeCellMotion)
		s.press("Escape", "Down", "DC")
		if !s.display.asking {
			t.Fatal("Delete did not ask")
		}
		want("the question", tea.MouseModeCellMotion)
		s.press("Escape", "Escape")
		want("the reader again", tt.reader)
	}
}

// In the reader that leaves the mouse to the terminal a click turns no page
// - a terminal that still reports one is selecting - and the wheel still
// scrolls: as the wheel, where a terminal reports it all the same, and as
// the arrow keys alternate scroll sends for it.
func TestReaderMouseSelectsClickTurnsNoPage(t *testing.T) {
	s := selectingAt(t, selectConf)
	s.click(0, 40, 20)
	s.wantAt(50)
	s.click(0, 40, 3)
	s.wantAt(50)

	s.click(65, 40, 12)
	s.wantAt(50 + app.WheelLines)
	s.click(64, 40, 12)
	s.wantAt(50)

	s.press("Down", "Down", "Down")
	s.wantAt(53)
	s.press("Up")
	s.wantAt(52)
}

// With readerMouse = page the reader is as it always was: a click turns the
// page, the wheel scrolls by app.WheelLines.
func TestReaderMousePagesAsBefore(t *testing.T) {
	s := selectingAt(t, "readerMouse = page\n")
	s.click(0, 40, 20)
	s.wantAt(71)
	s.click(0, 40, 3)
	s.wantAt(50)
	s.click(65, 40, 12)
	s.wantAt(50 + app.WheelLines)
}

// The mouse in the library does the same whatever readerMouse says: a click
// selects a cell, on the name of a column it sorts.
func TestReaderMouseLeavesTheLibraryAsItIs(t *testing.T) {
	type state struct{ row, col, top int }
	clicks := [][3]int{{0, 10, 4}, {0, 40, 5}, {65, 40, 5}, {0, 30, 2}}
	after := func(conf string) state {
		o := standardLibrary()
		o.conf = conf
		s := openLibrary(t, o)
		for _, c := range clicks {
			s.click(c[0], c[1], c[2])
		}
		l := s.display.library
		return state{l.row, l.col, l.top}
	}

	pages, selects := after(""), after(selectConf)
	if pages != selects {
		t.Errorf("after the same clicks the library is at %+v with readerMouse = select, at %+v without", selects, pages)
	}
	if pages == (state{}) {
		t.Errorf("the clicks did nothing to the library: %+v", pages)
	}
}

// A reader that leaves the mouse to the terminal asks the terminal whether
// it has alternate scroll on, switches it on if the terminal says it is
// off, and leaves it alone if it is on or the terminal does not say.
func TestReaderMouseSelectsAsksForAlternateScroll(t *testing.T) {
	if cmd := openBook(t, bookOptions{}).display.Init(); cmd != nil {
		t.Error("Init of a reader that takes the mouse returns a command")
	}

	s := openBook(t, bookOptions{conf: selectConf})
	if got := rawOf(t, s.display.Init()); got != ansi.RequestMode(altScroll) {
		t.Errorf("Init writes %q, want the request of mode 1007", got)
	}

	for _, value := range []ansi.ModeSetting{ansi.ModeSet, ansi.ModePermanentlySet, ansi.ModeNotRecognized} {
		if cmd := s.send(tea.ModeReportMsg{Mode: altScroll, Value: value}); cmd != nil || s.display.altScrollSet {
			t.Errorf("mode 1007 is %v: the display does something about it", value)
		}
	}

	cmd := s.send(tea.ModeReportMsg{Mode: altScroll, Value: ansi.ModeReset})
	if got := rawOf(t, cmd); got != ansi.SetMode(altScroll) || !s.display.altScrollSet {
		t.Errorf("mode 1007 is off: the display writes %q (set: %v), want it switched on", got, s.display.altScrollSet)
	}
}

// rawOf returns what a command writes to the terminal as it is (tea.Raw).
func rawOf(t *testing.T, cmd tea.Cmd) string {
	t.Helper()
	if cmd == nil {
		t.Fatal("no command")
	}
	raw, ok := cmd().(tea.RawMsg)
	if !ok {
		t.Fatalf("the command gives a %T, want tea.RawMsg", cmd())
	}
	s, _ := raw.Msg.(string)
	return s
}

// The help of the reader that leaves the mouse to the terminal tells of a
// plain drag, and of no click and no Shift. The terminal is taller than 24
// rows: with the keys of the table of contents and of the settings the
// reader's help is longer than 24 rows holds, and scrolls there.
func TestReaderMouseSelectsHelp(t *testing.T) {
	s := openBook(t, bookOptions{conf: selectConf, cols: 80, rows: 30})
	s.press("F1")
	// what does not fit goes on in the row below
	text := strings.Join(strings.Fields(strings.Join(s.text(), " ")), " ")
	for _, line := range app.KeysOfSelectingReader() {
		if !strings.Contains(text, line.What) {
			t.Errorf("the help does not say %q:\n%s", line.What, text)
		}
	}
	for _, gone := range []string{"Shift+drag", "Click", "upper/lower half"} {
		if strings.Contains(text, gone) {
			t.Errorf("the help tells of %q:\n%s", gone, text)
		}
	}
	if !strings.Contains(text, "Drag") || !strings.Contains(text, "copy the text on the screen") {
		t.Errorf("the help does not tell of the drag and the copy key:\n%s", text)
	}
}

// clipboardOf returns the text a command sends to the clipboard
// (tea.SetClipboard), and whether it is such a command.
func clipboardOf(cmd tea.Cmd) (string, bool) {
	if cmd == nil {
		return "", false
	}
	msg := cmd()
	if reflect.TypeOf(msg) != reflect.TypeOf(tea.SetClipboard("")()) {
		return "", false
	}
	return reflect.ValueOf(msg).String(), true
}

// c copies the lines of the book on the screen, and the bottom line says
// that they were sent, until the next key. In the library c is typed into
// the filter and copies nothing.
func TestReaderCopyKey(t *testing.T) {
	for _, key := range []string{"c", "C"} {
		s := selectingAt(t, "")
		text, ok := clipboardOf(s.pressShown(key))
		if !ok {
			t.Fatalf("%s sends nothing to the clipboard", key)
		}
		if want := s.display.session.ScreenText(50, 22); text != want || text == "" {
			t.Errorf("%s copies %q, want %q", key, text, want)
		}
		if strings.ContainsAny(text, "║═╔╚│") {
			t.Errorf("%s copies the frame: %q", key, text)
		}
		if bottom := s.screen()[23]; !strings.Contains(bottom, copiedNotice) {
			t.Errorf("after %s the bottom line is %q, want the notice", key, bottom)
		}
		s.press("Down")
		s.wantAt(51)
		if bottom := s.screen()[23]; bottom != s.bottomLine(80) {
			t.Errorf("after the next key the bottom line is %q, want %q", bottom, s.bottomLine(80))
		}
	}

	s := openLibrary(t, standardLibrary())
	if _, ok := clipboardOf(s.pressShown("c")); ok {
		t.Error("c in the library sends text to the clipboard")
	}
}

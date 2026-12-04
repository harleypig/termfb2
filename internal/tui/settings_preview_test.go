package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/harleypig/termreader/internal/app"
)

// The settings screen over the whole screen, and its preview (#231).

// clickPreviewLabel clicks the middle of the label (P)review in the bottom
// line of the settings screen. The mouse counts from 1.
func (s *shown) clickPreviewLabel() {
	s.t.Helper()
	_, label, at := s.display.settingsHint()
	if label == "" {
		s.t.Fatal("the bottom line of the settings screen has no label")
	}
	s.click(0, at+len(label)/2+1, s.display.height)
}

// selectedValue returns the value of the selected setting of a display.
func selectedValue(d display) string {
	s, _ := d.settings.selected()
	return s.Value
}

// readerRows returns the rows of the screen above its bottom line: the
// reader's top line and its text, when the reader is shown.
func (s *shown) readerRows() []string {
	screen := s.screen()
	return screen[:len(screen)-1]
}

// The settings screen covers the reader: neither the reader's top line,
// with its percent and counters, nor any row of its text is on the screen
// while it is open, at the smallest terminal, at 80x24 and at a wide one.
// Its frame is the whole terminal, with the title Settings in its top
// line.
//
// Goes red if the reader is drawn under the settings screen again, or the
// window is any smaller than the terminal.
func TestSettingsCoverTheReader(t *testing.T) {
	for _, size := range gapSizes {
		cols, rows := size[0], size[1]
		s := openBook(t, bookOptions{conf: settingsConf, cols: cols, rows: rows})
		s.press("PageDown")
		reader := s.readerRows()
		s.press("s")

		screen := s.screen()
		if want := frameTopLeft + "Settings"; !strings.HasPrefix(screen[0], want) {
			t.Errorf("at %dx%d the top line is %q, want it to begin %q", cols, rows, screen[0], want)
		}
		if !strings.HasPrefix(screen[rows-1], frameBottomLeft) {
			t.Errorf("at %dx%d the last line is %q, want the bottom of the frame", cols, rows, screen[rows-1])
		}
		joined := strings.Join(screen, "\n")
		if strings.Contains(joined, "%]") {
			t.Errorf("at %dx%d the reader's top line shows under the settings:\n%s", cols, rows, joined)
		}
		for _, line := range reader[1:] {
			text := strings.Trim(line, frameVertical+" ")
			if len(text) > 8 && strings.Contains(joined, text) {
				t.Errorf("at %dx%d the reader's row %q shows under the settings:\n%s", cols, rows, text, joined)
			}
		}
	}
}

// The bottom line of the settings screen holds the keys and the label of
// the preview, in reverse video as a chosen button is: the long label where
// all of it fits beside every key, the short one otherwise, and where even
// that does not fit, the keys from the end go - Esc back - and no key's
// text is cut. The widths are the edges of each form.
//
// Goes red if the label is missing, has the wrong form for the width, is
// not drawn in reverse video, cuts a key's text, or a click on it does not
// show the preview.
func TestSettingsPreviewLabel(t *testing.T) {
	for _, c := range []struct {
		cols int
		want string
	}{
		{app.MinTerminalWidth, "F1 help   (P)review "},
		{32, "F1 help   (P)review "},
		{33, "F1 help  Esc back   (P)review "},
		{45, "F1 help  Esc back   (P)review "},
		{46, "F1 help  Esc back   (P)review your changes "},
		{80, "F1 help  Esc back   (P)review your changes "},
	} {
		s := openBook(t, bookOptions{conf: settingsConf, cols: c.cols, rows: app.MinTerminalHeight})
		s.press("s")
		line := []rune(s.screen()[app.MinTerminalHeight-1])
		got := strings.TrimRight(string(line[1:len(line)-1]), frameHorizontal)
		if got != c.want {
			t.Errorf("at %d columns the bottom line is %q, want %q", c.cols, got, c.want)
		}

		_, label, at := s.display.settingsHint()
		screen := drawnScreenNow(s.display)
		for x := at; x < at+len(label); x++ {
			if cell := screen.at(x, s.display.height-1); cell.look != lookSelected {
				t.Errorf("at %d columns the cell %d of the label is in look %d, want it selected", c.cols, x, cell.look)
				break
			}
		}
		if cell := screen.at(at-1, s.display.height-1); cell.look == lookSelected {
			t.Errorf("at %d columns the label's look reaches the column before it", c.cols)
		}

		s.clickPreviewLabel()
		if !s.display.settings.previewing {
			t.Errorf("at %d columns a click on the label did not show the preview", c.cols)
		}
	}
}

// drawnScreenNow returns the canvas of what the display shows now, the
// bottom line and the preview included.
func drawnScreenNow(d display) *canvas {
	screen := newCanvas(d.width, d.height, d.cells, d.style)
	if d.settingsOpen && !d.settings.previewing {
		d.drawSettings(screen)
	} else {
		d.drawReader(screen)
	}
	d.drawKeyHint(screen)
	return screen
}

// p, P and a click on the label each show the reader with the change made
// on the screen: what the reader shows after leaving with This run, but for
// the bottom line, which says how to come back, in reverse video; and not
// what it showed before the change, so the check can tell them apart. With
// nothing changed the preview is the reader as it was.
//
// Goes red if the preview shows the reader without the change, shows the
// settings screen, or has no line saying how to come back.
func TestSettingsPreviewShowsTheChanges(t *testing.T) {
	for _, how := range []string{"p", "P", "click"} {
		s := openBook(t, bookOptions{conf: settingsConf})
		before := s.readerRows()
		s.press("s")
		show := func() {
			if how == "click" {
				s.clickPreviewLabel()
			} else {
				s.press(how)
			}
		}

		show()
		if got := s.readerRows(); strings.Join(got, "\n") != strings.Join(before, "\n") {
			t.Errorf("%s with nothing changed shows:\n%s\nwant the reader as it was:\n%s", how, strings.Join(got, "\n"), strings.Join(before, "\n"))
		}
		s.press("x")

		s.selectSetting("readerParagraphSpace", "")
		s.press("Right")
		show()
		preview := s.readerRows()
		if got := s.bottomText(); got != previewLine {
			t.Errorf("%s: the bottom line of the preview is %q, want %q", how, got, previewLine)
		}
		if cell := drawnScreenNow(s.display).at(1, s.display.height-1); cell.look != lookSelected {
			t.Errorf("%s: the line of the preview is in look %d, want it to stand out", how, cell.look)
		}
		s.press("x")
		s.press("Escape", "Right", "Enter")
		if s.display.settingsOpen {
			t.Fatalf("%s: This run did not close the settings", how)
		}
		after := s.readerRows()
		if strings.Join(preview, "\n") != strings.Join(after, "\n") {
			t.Errorf("%s: the preview shows\n%s\nwant what the reader shows after This run:\n%s", how, strings.Join(preview, "\n"), strings.Join(after, "\n"))
		}
		if strings.Join(preview, "\n") == strings.Join(before, "\n") {
			t.Errorf("%s: the preview is the reader before the change; the change moved no row to check", how)
		}
	}
}

// In the smallest terminal the line of the preview is its short form,
// which fits whole.
//
// Goes red if the line is cut there with dots.
func TestSettingsPreviewLineInTheSmallestTerminal(t *testing.T) {
	s := openBook(t, bookOptions{conf: settingsConf, cols: app.MinTerminalWidth, rows: app.MinTerminalHeight})
	s.press("s", "p")
	if got := s.bottomText(); got != previewLineShort {
		t.Errorf("the line of the preview is %q, want %q", got, previewLineShort)
	}
}

// The key or click that comes back from the preview does nothing else: it
// does not move or page the reader, change or select a setting, quit, open
// the help, the library, the table or the search, ask about the changes or
// leave. Every one comes back to the setting that was selected, with the
// list where it was. The wheel neither comes back nor moves anything.
//
// Goes red if any of these keys or clicks does its own work as well, or
// does not come back.
func TestSettingsPreviewReturnDoesNothingElse(t *testing.T) {
	keys := []string{"x", "p", "P", "s", "q", "c", "t", "h", "F1", "F2", "/", "?", "n", "Escape", "Enter",
		"Space", "Down", "Up", "Right", "Left", "PageDown", "PageUp", "Home", "End", "5", "C-q", "C-l", "C-d"}
	clicks := []struct {
		name     string
		button   int
		col, row func(d display) int
	}{
		{"the label", 0, func(d display) int { _, l, at := d.settingsHint(); return at + len(l)/2 + 1 }, func(d display) int { return d.height }},
		{"the first row", 0, func(display) int { return 5 }, func(display) int { return 2 }},
		{"the selected row", 0, func(display) int { return 5 }, func(d display) int {
			return itemRowOf(d, d.settings.item) + 1
		}},
		{"the bottom row", 0, func(display) int { return 10 }, func(d display) int { return d.height - 1 }},
		{"with the right button", 2, func(display) int { return 10 }, func(display) int { return 10 }},
		{"with the middle button", 1, func(display) int { return 10 }, func(display) int { return 10 }},
	}

	start := func(t *testing.T) *shown {
		s := openBook(t, bookOptions{conf: settingsConf})
		for range 30 {
			s.press("Down")
		}
		s.press("s")
		s.selectSetting("justify", "")
		s.press("Right")
		s.selectSetting("textColor", "")
		s.press("p")
		if !s.display.settings.previewing {
			t.Fatal("p did not show the preview")
		}
		return s
	}
	check := func(t *testing.T, s *shown, before display, what string, cmd tea.Cmd) {
		t.Helper()
		d := s.display
		switch {
		case quits(cmd):
			t.Errorf("%s ended the program", what)
		case d.settings.previewing:
			t.Errorf("%s did not come back from the preview", what)
		// Ctrl+Q alone counts as the first of the two that quit, as from
		// every view (TestSettingsPreviewCtrlQTwiceQuits)
		case !d.settingsOpen || d.settings.leaving || d.helpOpen || d.libraryOpen || d.contentsOpen ||
			d.search.entering || d.settings.typing || d.quitting != (what == "the key C-q"):
			t.Errorf("%s did something besides coming back: open %v, leaving %v, help %v, library %v, contents %v, search %v, typing %v, quitting %v",
				what, d.settingsOpen, d.settings.leaving, d.helpOpen, d.libraryOpen, d.contentsOpen, d.search.entering, d.settings.typing, d.quitting)
		case d.settings.item != before.settings.item || d.settings.top != before.settings.top:
			t.Errorf("%s moved the selection from row %d (top %d) to %d (top %d)",
				what, before.settings.item, before.settings.top, d.settings.item, d.settings.top)
		// textColor is the selected setting. Its value before is the
		// selected setting's, not settings.list[settings.item]: the
		// selection counts rows, the list counts settings, and since the
		// groups (#231) the two orders differ - they meet at textColor by
		// chance alone
		case len(d.settings.changes) != len(before.settings.changes) || s.setting("justify").Value != "on" ||
			s.setting("textColor").Value != selectedValue(before):
			t.Errorf("%s changed a setting: %v", what, d.settings.changes)
		case d.book.top != before.book.top:
			t.Errorf("%s moved the reader from line %d to %d", what, before.book.top, d.book.top)
		}
		if _, ok := clipboardOf(cmd); ok {
			t.Errorf("%s copied", what)
		}
	}

	for _, key := range keys {
		s := start(t)
		before := s.display
		cmd := s.send(typed(t, terminalKey(t, key))...)
		check(t, s, before, "the key "+key, cmd)
	}
	for _, c := range clicks {
		s := start(t)
		before := s.display
		col, row := c.col(s.display), c.row(s.display)
		input := mouseDown(c.button, col, row) + mouseUp(c.button, col, row)
		cmd := s.send(typed(t, input)...)
		check(t, s, before, "a click on "+c.name, cmd)
	}

	// the wheel
	s := start(t)
	before := s.display
	s.click(65, 10, 10)
	s.click(64, 10, 10)
	if !s.display.settings.previewing || s.display.settings.item != before.settings.item || s.display.book.top != before.book.top {
		t.Errorf("the wheel in the preview: previewing %v, row %d, line %d; want the preview, row %d, line %d",
			s.display.settings.previewing, s.display.settings.item, s.display.book.top, before.settings.item, before.book.top)
	}
}

// A preview saves nothing and drops nothing: the change is still the
// program's and still waits for the question on leaving, and the settings
// file is as it was.
//
// Goes red if showing or leaving the preview saves the change, drops it,
// or gives the program the configuration it ran with.
func TestSettingsPreviewSavesAndDropsNothing(t *testing.T) {
	s := settingsAt(t)
	file, _ := s.settingsFile()
	s.selectSetting("justify", "")
	s.press("Right")
	s.press("p")
	s.press("Escape")
	if got, _ := s.settingsFile(); got != file {
		t.Errorf("the preview changed the settings file:\n%s", got)
	}
	if len(s.display.settings.changes) != 1 || !s.session.Config().Justify || s.display.settings.leaving {
		t.Errorf("after the preview: changes %v, justify %v, leaving %v; want the change kept and nothing asked",
			s.display.settings.changes, s.session.Config().Justify, s.display.settings.leaving)
	}
	s.press("Escape")
	if !s.display.settings.leaving {
		t.Error("Escape after the preview did not ask about the change")
	}
}

// The reader's place does not move for the settings screen, its preview, a
// resize during either and leaving it: a setting that changes no row
// (textColor) is changed, the preview shown, the terminal made larger and
// back again with the preview and then with the screen, and the change kept
// for this run. In the middle of the book the reader shows what it showed
// before; at its end, held at its last position, it shows that end too,
// in the preview as well as after leaving.
//
// Goes red if the place moves at any of these steps.
func TestSettingsPlaceThroughPreviewAndResize(t *testing.T) {
	for _, at := range []string{"middle", "end"} {
		s := openBook(t, bookOptions{conf: settingsConf})
		if at == "end" {
			s.press("End")
		} else {
			for range 40 {
				s.press("Down")
			}
		}
		before, top := s.readerRows(), s.display.book.top

		s.press("s")
		s.selectSetting("textColor", "")
		s.press("Right", "p")
		s.resize(100, 30)
		s.resize(80, 24)
		if got := s.readerRows(); strings.Join(got, "\n") != strings.Join(before, "\n") {
			t.Errorf("%s: the preview after a resize shows\n%s\nwant\n%s", at, strings.Join(got, "\n"), strings.Join(before, "\n"))
		}
		s.press("x")
		s.resize(120, 40)
		s.resize(80, 24)
		s.press("Escape", "Right", "Enter")
		if s.display.settingsOpen {
			t.Fatalf("%s: This run did not close the settings", at)
		}
		if got := s.readerRows(); strings.Join(got, "\n") != strings.Join(before, "\n") || s.display.book.top != top {
			t.Errorf("%s: after leaving the reader is at line %d and shows\n%s\nwant line %d:\n%s",
				at, s.display.book.top, strings.Join(got, "\n"), top, strings.Join(before, "\n"))
		}
	}
}

// At the end of the book, held at its last position, a change that moves
// the rows (readerParagraphSpace) shows in the preview what the reader
// shows after leaving: the text that was at the top stays there, as a
// settings change in the reader always keeps it (Configure, display.held).
//
// Goes red if the preview at the end shows another place than the reader
// after leaving.
func TestSettingsPreviewAtTheEnd(t *testing.T) {
	s := openBook(t, bookOptions{conf: settingsConf})
	s.press("End")
	before := s.readerRows()
	s.press("s")
	s.selectSetting("readerParagraphSpace", "")
	s.press("Right", "p")
	preview := s.readerRows()
	if strings.Join(preview, "\n") == strings.Join(before, "\n") {
		t.Error("the change moved no row; the check cannot tell the places apart")
	}
	s.press("x", "Escape", "Right", "Enter")
	if got := s.readerRows(); strings.Join(got, "\n") != strings.Join(preview, "\n") {
		t.Errorf("after leaving the reader shows\n%s\nwant the preview:\n%s", strings.Join(got, "\n"), strings.Join(preview, "\n"))
	}
}

// In a terminal too small the preview gives way to the notice, as every
// view does: a key there does nothing, and the preview is back when the
// terminal is large enough again; then a key comes back to the screen.
//
// Goes red if a key in the too small terminal ends the preview unseen, or
// the preview is not back after the resize.
func TestSettingsPreviewTooSmall(t *testing.T) {
	s := settingsAt(t)
	s.press("p")
	s.resize(20, 10)
	if !strings.Contains(strings.Join(s.screen(), " "), "small") {
		t.Errorf("no notice in a small terminal:\n%s", strings.Join(s.screen(), "\n"))
	}
	s.press("x")
	s.resize(80, 24)
	if !s.display.settings.previewing || s.bottomText() != previewLine {
		t.Fatalf("the preview is not back after the resize:\n%s", strings.Join(s.screen(), "\n"))
	}
	s.press("x")
	if s.display.settings.previewing || !s.display.settingsOpen {
		t.Error("a key did not come back from the preview")
	}
}

// With readerMouse = select the reader leaves the mouse to the terminal,
// but the settings screen and its preview take it: the label is clicked,
// and a click comes back. p works all the same.
//
// Goes red if the preview leaves the mouse to the terminal, where no click
// could come back, or the label cannot be clicked.
func TestSettingsPreviewWithTheMouseLeft(t *testing.T) {
	s := openBook(t, bookOptions{conf: settingsConf + "readerMouse = select\n"})
	if s.display.View().MouseMode != tea.MouseModeNone {
		t.Fatal("the reader takes the mouse with readerMouse = select")
	}
	s.press("s")
	s.clickPreviewLabel()
	if !s.display.settings.previewing || s.display.View().MouseMode != tea.MouseModeCellMotion {
		t.Fatalf("the label: previewing %v, mouse %v", s.display.settings.previewing, s.display.View().MouseMode)
	}
	s.click(0, 10, 10)
	if s.display.settings.previewing {
		t.Error("a click did not come back from the preview")
	}
	s.press("p")
	if !s.display.settings.previewing {
		t.Error("p did not show the preview")
	}
}

// The help opened over the settings screen and closed again, and the
// question on leaving, still work on the whole screen; the label is no
// part of the question, and p there does nothing.
//
// Goes red if the help or the question loses its place on the whole
// screen, or p shows the preview from the question.
func TestSettingsHelpAndQuestionOverTheWholeScreen(t *testing.T) {
	s := settingsAt(t)
	s.press("F1")
	if !s.display.helpOpen || !strings.Contains(s.screen()[0], "Keys: Settings") {
		t.Fatalf("F1 did not open the help of the settings:\n%s", strings.Join(s.screen(), "\n"))
	}
	if !strings.Contains(strings.Join(s.screen(), "\n"), "Click (P)review") {
		t.Errorf("the help does not name the label:\n%s", strings.Join(s.screen(), "\n"))
	}
	s.press("Escape")
	if s.display.helpOpen || !strings.HasPrefix(s.screen()[0], frameTopLeft+"Settings") {
		t.Fatalf("closing the help did not show the settings:\n%s", strings.Join(s.screen(), "\n"))
	}

	s.selectSetting("justify", "")
	s.press("Right", "Escape")
	if !strings.Contains(strings.Join(s.screen(), "\n"), "Settings changed") {
		t.Fatalf("no question:\n%s", strings.Join(s.screen(), "\n"))
	}
	if strings.Contains(s.screen()[s.display.height-1], "(P)review") {
		t.Errorf("the label is in the bottom line of the question: %q", s.screen()[s.display.height-1])
	}
	s.press("p")
	if s.display.settings.previewing || !s.display.settings.leaving {
		t.Error("p in the question showed the preview")
	}
}

// Ctrl+Q twice quits from any view (the help and the README say so), the
// preview included: the first Ctrl+Q there comes back to the settings
// screen, and counts as the first of the two; the second quits. Any other
// key after it takes it back as everywhere, Escape doing nothing else.
//
// Goes red if Ctrl+Q in the preview only comes back (quitting then takes
// three), or comes back without counting, or quits at once.
func TestSettingsPreviewCtrlQTwiceQuits(t *testing.T) {
	s := settingsAt(t)
	s.press("p")
	if cmd := s.send(typed(t, terminalKey(t, "C-q"))...); quits(cmd) {
		t.Fatal("one Ctrl+Q in the preview ended the program")
	}
	if s.display.settings.previewing || !s.display.settingsOpen {
		t.Fatal("Ctrl+Q did not come back from the preview")
	}
	if !quits(s.send(typed(t, terminalKey(t, "C-q"))...)) {
		t.Error("Ctrl+Q twice from the preview did not quit")
	}

	s = settingsAt(t)
	s.press("p", "C-q", "Escape")
	if s.display.quitting || s.display.settings.leaving || !s.display.settingsOpen {
		t.Errorf("Ctrl+Q in the preview, then Escape: quitting %v, leaving %v, open %v; want only the Ctrl+Q taken back",
			s.display.quitting, s.display.settings.leaving, s.display.settingsOpen)
	}
}

// A Ctrl+Q on the settings screen, then a click on the label (P)review: the
// mouse takes nothing back, so a Ctrl+Q in the preview is the second of the
// two, and quits.
//
// Goes red if the Ctrl+Q that ends the preview starts the pair again
// instead of finishing it (quitting then takes three).
func TestSettingsPreviewSecondCtrlQQuits(t *testing.T) {
	s := settingsAt(t)
	if quits(s.send(typed(t, terminalKey(t, "C-q"))...)) {
		t.Fatal("one Ctrl+Q on the settings screen ended the program")
	}
	s.clickPreviewLabel()
	if !s.display.settings.previewing || !s.display.quitting {
		t.Fatalf("the click after Ctrl+Q: preview %v, quitting %v; want both",
			s.display.settings.previewing, s.display.quitting)
	}
	if !quits(s.send(typed(t, terminalKey(t, "C-q"))...)) {
		t.Error("Ctrl+Q, a click on the label, Ctrl+Q did not quit")
	}
}

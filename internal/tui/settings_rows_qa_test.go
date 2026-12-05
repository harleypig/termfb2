package tui

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/charmbracelet/x/ansi"

	"github.com/harleypig/termreader/internal/app"
	cf "github.com/harleypig/termreader/internal/config"
)

// The settings screen has two counts since its groups (#231): the
// selection counts the rows that can be selected, and top counts the rows
// of the list on the screen, headings and all. These tests walk every key,
// every row and every click at the sizes where the list scrolls and where
// it does not, so that a mix-up of the two counts shows wherever it lands
// rather than only on the rows a hand-picked test happens to use.

// settingsSizes are the terminals the walks below run in: the smallest,
// 80x24, either side of the width from which the explanation stands beside
// the list, that width in a short terminal, and one where the whole list
// fits.
func settingsSizes() [][2]int {
	from := besideFrom()
	return [][2]int{
		{app.MinTerminalWidth, app.MinTerminalHeight}, {80, 24}, {from - 1, 24}, {from, 24},
		{from, app.MinTerminalHeight}, {200, 50},
	}
}

// checkSettingsScrolled fails the test unless the list is scrolled as the
// screen promises: the selected row is a setting and on the screen, top
// leaves no empty rows at the bottom while rows are hidden above, and the
// heading of the selected row's group is on the screen where both fit.
//
// It reads the rows of the list from layout and the rows the list has from
// settingsListArea, the same two the drawing reads, so it checks what is
// drawn and not a copy of it.
func checkSettingsScrolled(t *testing.T, d display, what string) {
	t.Helper()
	v := d.settings
	_, rows := d.settingsListArea()
	lines := v.lines()
	at, heading := v.lineOf(v.item)
	switch {
	case lines[at].heading != "" || lines[at].item != v.item:
		t.Errorf("%s: the selection stands on %+v", what, lines[at])
	case at < v.top || at >= v.top+rows:
		t.Errorf("%s: the selected row is row %d of the list, and rows %d to %d show", what, at, v.top, v.top+rows-1)
	case v.top > 0 && v.top+rows > len(lines):
		t.Errorf("%s: top %d leaves %d empty rows at the bottom while %d rows are hidden above",
			what, v.top, v.top+rows-len(lines), v.top)
	case at-heading < rows && heading < v.top:
		t.Errorf("%s: the heading of the selected row (row %d of the list) is above the screen, top %d", what, heading, v.top)
	}
}

// Every key and turn of the wheel that moves the selection, from every row,
// at every size, leaves the list scrolled as checkSettingsScrolled says.
// Home shows the list from its first heading; Page Up on the first row and
// Page Down on the last move nothing.
//
// Goes red if shown drops its clamp at the end of the list (empty rows at
// the bottom), its heading clause (a first setting without its heading),
// or computes top in rows that can be selected instead of rows of the list;
// or if a page key at an end moves.
func TestSettingsEveryMoveFromEveryRow(t *testing.T) {
	keys := []string{"Up", "Down", "PageUp", "PageDown", "Home", "End"}
	for _, size := range settingsSizes() {
		s := openBook(t, bookOptions{conf: settingsConf, cols: size[0], rows: size[1]})
		s.press("s")
		last := len(s.display.settings.items()) - 1
		from := func(item int) {
			s.press("Home")
			for range item {
				s.press("Down")
			}
			if s.display.settings.item != item {
				t.Fatalf("at %v Down from Home does not reach row %d", size, item)
			}
		}
		for item := 0; item <= last; item++ {
			for _, key := range keys {
				from(item)
				s.press(key)
				what := fmt.Sprintf("at %dx%d %s from row %d", size[0], size[1], key, item)
				checkSettingsScrolled(t, s.display, what)
				switch {
				case key == "Home" && s.display.settings.top != 0:
					t.Errorf("%s: the list shows from row %d, want its first heading", what, s.display.settings.top)
				case key == "PageUp" && item == 0 && (s.display.settings.item != 0 || s.display.settings.top != 0):
					t.Errorf("%s: row %d, top %d; want nothing moved", what, s.display.settings.item, s.display.settings.top)
				case key == "PageDown" && item == last && s.display.settings.item != last:
					t.Errorf("%s: row %d; want nothing moved", what, s.display.settings.item)
				}
			}
			// the wheel: button 65 down, 64 up
			for _, button := range []int{65, 64} {
				from(item)
				s.click(button, 10, 10)
				checkSettingsScrolled(t, s.display, fmt.Sprintf("at %dx%d the wheel (%d) from row %d", size[0], size[1], button, item))
			}
		}
	}
}

// A click on each row of the list on the screen, the list at its top and
// at its end, at every size: a heading or a row past the end of the list
// does nothing, and a row selects the setting it shows.
//
// Goes red if a click reads its row as a row that can be selected (the
// count before the groups), so that a click selects the setting some rows
// below the one under the mouse, or if a click on a heading selects,
// changes or scrolls anything.
func TestSettingsClickOnEveryRow(t *testing.T) {
	for _, size := range settingsSizes() {
		for _, atEnd := range []bool{false, true} {
			s := openBook(t, bookOptions{conf: settingsConf, cols: size[0], rows: size[1]})
			s.press("s")
			if atEnd {
				s.press("End")
			}
			first, _ := s.display.settingsListArea()
			for y := first; ; y++ {
				// the list has fewer rows where the newly selected
				// setting's explanation under it is longer: stop where
				// the list now ends
				if top, rows := s.display.settingsListArea(); y >= top+rows {
					break
				}
				before := s.display.settings
				lines := before.lines()
				line := before.top + y - first
				s.click(0, 5, y+1)
				after := s.display.settings
				what := fmt.Sprintf("at %dx%d (list at its end %v) a click on row %d of the terminal", size[0], size[1], atEnd, y)
				switch {
				case line >= len(lines) || lines[line].heading != "":
					if after.item != before.item || after.top != before.top || len(after.changes) != len(before.changes) {
						t.Errorf("%s, a heading or past the list, did something: row %d top %d to row %d top %d",
							what, before.item, before.top, after.item, after.top)
					}
				case lines[line].item != before.item && after.item != lines[line].item:
					t.Errorf("%s selected row %d, want row %d, the one it shows", what, after.item, lines[line].item)
				}
				// a click selects and changes nothing (#231); on the
				// selected row it opens the list of a setting that has one,
				// which is told from the kind of the setting (hasFixedList),
				// not from the code that decides it
				if len(after.changes) > 0 {
					t.Errorf("%s changed %v", what, after.changes)
				}
				if line < len(lines) && lines[line].heading == "" && lines[line].item == before.item {
					has := hasFixedList(s.display.settings.selected())
					if after.values.open != has {
						t.Errorf("%s, the selected row, opened its list %v, want %v", what, after.values.open, has)
					}
				} else if after.values.open {
					t.Errorf("%s opened a list", what)
				}
				if after.values.open {
					s.press("Escape")
				}
				checkSettingsScrolled(t, s.display, what)
			}
		}
	}
}

// A resize across the width from which the explanation stands beside the
// list, down to the smallest terminal and back, keeps the selection, and
// the list scrolled as checkSettingsScrolled says, with the selection at
// the top, in the middle and at the end.
//
// Goes red if resized stops calling shown, or shown leaves the selected
// row off the screen in the number of rows the new size gives.
func TestSettingsResizeWithTheSelectionAnywhere(t *testing.T) {
	from := besideFrom()
	sizes := [][2]int{
		{80, 24}, {from, 24}, {80, 24}, {app.MinTerminalWidth, app.MinTerminalHeight}, {200, 50},
		{app.MinTerminalWidth, app.MinTerminalHeight}, {from, app.MinTerminalHeight}, {from - 1, app.MinTerminalHeight}, {80, 24},
	}
	for _, at := range []string{"top", "middle", "end"} {
		s := settingsAt(t)
		switch at {
		case "middle":
			s.selectSetting("readerTopLine", topLineOrder[0])
		case "end":
			s.press("End")
		}
		item := s.display.settings.item
		for _, size := range sizes {
			s.resize(size[0], size[1])
			what := fmt.Sprintf("selection at the %s, after a resize to %dx%d", at, size[0], size[1])
			if s.display.settings.item != item {
				t.Errorf("%s: row %d, want %d", what, s.display.settings.item, item)
			}
			checkSettingsScrolled(t, s.display, what)
		}
	}
}

// Every note of where a value comes from fits in the note column of the
// list's widest row (settingsWidest), whatever the state of the setting;
// all but the one that names what the file says, which is cut by design.
//
// It walks settingSource itself over every source, every editable and
// not-editable kind, changed or not, for the next start or not, rather
// than reading settingNotes, which is a hand-made list: a note written
// into settingSource and not into that list would make a row wider than
// the width the explanation beside it is placed at, and only a walk of
// settingSource sees it.
//
// Goes red if settingSource returns a note longer than the column, for
// instance a literal "for this run only, until the program ends" in place
// of noteThisRun.
func TestSettingsEveryNoteFitsTheWidestRow(t *testing.T) {
	room := settingsWidest - settingsLabelWidth - settingsValueWidth
	sources := []cf.Source{cf.SourceDefault, cf.SourceFile, cf.SourceCommandLine, cf.SourceThisRun, cf.SourceLinked}
	seen := 0
	for _, source := range sources {
		for _, expressive := range []bool{false, true} {
			for _, nextStart := range []bool{false, true} {
				for _, changed := range []bool{false, true} {
					s := cf.Setting{Name: "x", Kind: cf.KindOnOff, Source: source, Expressive: expressive, NextStart: nextStart}
					if source == cf.SourceLinked {
						s.Follows = "readerBookStyles"
					}
					note := settingSource(s, changed, "")
					seen++
					if len(note) > room {
						t.Errorf("source %d, expressive %v, next start %v, changed %v: the note %q is %d long, the column %d",
							source, expressive, nextStart, changed, note, len(note), room)
					}
				}
			}
		}
	}
	if seen == 0 {
		t.Fatal("no state of a setting was walked")
	}
}

// At 23 and 24 columns of help, the narrowest the smallest terminal and
// one wider leave, the help as the screen draws it (helpText) is the rows
// TestHelpCutsNoWordInTheNarrowestWidths measures (keyRows) with the two
// headings and the version added, and no heading is wider than the help.
// That test reads keyRows, not helpText; this is what keeps it measuring
// what the screen shows now that helpText lays out the keys in two parts
// (#231).
//
// Goes red if helpText lays out a part in other columns than keyRows does
// - seen red with the keys that work everywhere laid out in columns of
// their own, which keyRows of those two lines alone gives - or a heading
// is wider than the help. A view's own part laid out alone happens to get
// the same columns today, so that half of the break stays green.
func TestHelpInGroupsIsTheMeasuredRows(t *testing.T) {
	for _, view := range app.KeyViews {
		lines := app.KeysOf(view)
		for _, width := range []int{app.MinTerminalWidth - 4, app.MinTerminalWidth - 3} {
			rows := helpText(app.KeyViewName(view), lines, "v", width, ansi.GraphemeWidth)
			heading, everywhere := headingRow(app.KeyViewName(view), width), headingRow(app.EverywhereName, width)
			var keys []string
			for _, row := range rows[:len(rows)-2] {
				if row == heading || row == everywhere {
					if w := cellsOf(row, ansi.GraphemeWidth); w > width {
						t.Errorf("the help of %s at %d columns has the heading %q of %d cells", app.KeyViewName(view), width, row, w)
					}
					continue
				}
				keys = append(keys, row)
			}
			if want := keyRows(lines, width, ansi.GraphemeWidth); !slices.Equal(keys, want) {
				t.Errorf("the help of %s at %d columns lays out its keys as\n%s\nwant, as measured,\n%s",
					app.KeyViewName(view), width, strings.Join(keys, "\n"), strings.Join(want, "\n"))
			}
		}
	}
}

// A control character in a setting's value never reaches the terminal from
// the settings screen (#160): an escape character in readerEndMark and in
// the text of a pattern of readerTopLine, set in the file at the start or
// written there since by another reader, is drawn as a space in the row,
// in its note of what the file says, in the explanation and in the open
// list. TestSettingsControlCharacterInAValue checks the row of a pattern
// set at the start; this checks every place the screen shows a value.
//
// Goes red if a cell of the screen holds a control character - seen red
// with plain taken out of what settingRow returns for the value, and red
// before the note of what the file says was cleaned: an escape character
// written into the file since reached the terminal through it.
func TestSettingsControlCharacterEverywhere(t *testing.T) {
	const esc = "\x1b"
	values := map[string]string{
		"readerEndMark": "end" + esc + "[31m mark",
		"readerTopLine": "%{title}" + esc + "[31m %{percent}",
	}
	controls := func(t *testing.T, d display, what string) {
		t.Helper()
		screen := drawnScreenNow(d)
		for y := range screen.height {
			for x := range screen.width {
				if text := screen.at(x, y).text; strings.ContainsFunc(text, unicode.IsControl) {
					t.Errorf("%s: cell %d,%d holds %q", what, x, y, text)
				}
			}
		}
	}

	for name, value := range values {
		for _, since := range []bool{false, true} {
			what := fmt.Sprintf("%s in the file, written since %v", name, since)
			conf := name + " = " + value + "\n"
			if since {
				conf = ""
			}
			s := openBook(t, bookOptions{conf: conf, cols: 100, rows: 40})
			if since {
				if err := os.WriteFile(s.conf.SettingsFile(), []byte(name+" = "+value+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			s.press("s")
			row := ""
			if since && name == "readerTopLine" {
				// this reader runs with the default line, a row for each value
				row = "percent"
			}
			s.selectSetting(name, row)
			if got := s.setting(name).Value; !since && !strings.Contains(got, esc) {
				t.Fatalf("%s: the setting is %q, without the escape character; the check reads nothing", what, got)
			}
			if says := s.display.settings.fileSays[name]; since && !strings.Contains(says, esc) {
				t.Fatalf("%s: the file says %q, without the escape character; the check reads nothing", what, says)
			}
			controls(t, s.display, what)
			s.press("Enter")
			controls(t, s.display, what+", Enter")
		}
	}
}

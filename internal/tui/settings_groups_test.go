package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/app"
)

// The settings screen in groups, and the explanation beside the list where
// there is room for it (#231).

// groupOrder is the decided order of the groups: the areas of the settings
// screen in docs/GOAL.md.
var groupOrder = []string{"Library", "Colours and styles", "Page", "Mouse", "Search"}

// Every setting the screen lists is in exactly one group, every name a
// group gives is a setting of the list, and the groups are in the decided
// order.
//
// Goes red if a setting is left out of the groups (it would not be on the
// screen at all), is put in two, a group names a setting that is not in
// the list, or the groups are reordered.
func TestSettingsGroupsHoldEverySettingOnce(t *testing.T) {
	s := settingsAt(t)
	var names []string
	in := map[string]int{}
	for _, group := range settingGroups {
		names = append(names, group.name)
		for _, name := range group.settings {
			in[name]++
		}
	}
	if !slices.Equal(names, groupOrder) {
		t.Errorf("the groups are %q, want %q", names, groupOrder)
	}

	listed := map[string]bool{}
	for _, setting := range s.display.settings.list {
		listed[setting.Name] = true
		if in[setting.Name] != 1 {
			t.Errorf("%s is in %d groups, want exactly one", setting.Name, in[setting.Name])
		}
	}
	for name := range in {
		if !listed[name] {
			t.Errorf("a group names %s, which the screen does not list", name)
		}
	}

	// every setting has a row, under the heading of its group, in the
	// order of the list inside the group
	items, lines := s.display.settings.layout()
	seen := map[string]bool{}
	group, last := "", -1
	for _, line := range lines {
		if line.heading != "" {
			group, last = line.heading, -1
			continue
		}
		setting := s.display.settings.list[items[line.item].setting]
		seen[setting.Name] = true
		g := slices.IndexFunc(settingGroups, func(g settingGroup) bool { return g.name == group })
		if !slices.Contains(settingGroups[g].settings, setting.Name) {
			t.Errorf("%s stands under %s", setting.Name, group)
		}
		if items[line.item].setting < last {
			t.Errorf("%s is out of the order of the list in %s", setting.Name, group)
		}
		last = items[line.item].setting
	}
	if len(seen) != len(s.display.settings.list) {
		t.Errorf("%d settings have a row, want %d", len(seen), len(s.display.settings.list))
	}
}

// The first row of the list is the heading of the first group, in the
// look of a heading: its name and a line to the end of the row, in the
// terminal's own colours.
//
// Goes red if the list begins with a setting, or a heading is drawn
// selected or in another form.
func TestSettingsHeadingsOnTheScreen(t *testing.T) {
	s := settingsAt(t)
	top, _ := s.display.settingsListArea()
	_, width := s.display.buffered()
	if got, want := s.screen()[top], frameVertical+" "+headingRow("Library", width)+" "+frameVertical; got != want {
		t.Errorf("the first row of the list is %q, want %q", got, want)
	}
	screen := drawnScreen(s.display)
	for x := 2; x < 2+width; x++ {
		if c := screen.at(x, top); c.look != lookTerminal {
			t.Fatalf("column %d of the heading is in look %d", x, c.look)
		}
	}
	if !strings.Contains(strings.Join(s.screen(), "\n"), headingRow("Colours and styles", width)) {
		t.Errorf("no heading of the second group:\n%s", strings.Join(s.screen(), "\n"))
	}
}

// selectedIsSetting fails the test unless the selected row is a setting:
// the row of the list on the screen it stands in is not a heading.
func selectedIsSetting(t *testing.T, s *shown, what string) {
	t.Helper()
	line, _ := s.display.settings.lineOf(s.display.settings.item)
	if l := s.display.settings.lines()[line]; l.heading != "" || l.item != s.display.settings.item {
		t.Errorf("%s: the selection stands on %+v", what, l)
	}
}

// Every key that moves the selection passes over the headings: Down from
// the last setting of a group selects the first of the next, Up the other
// way, Page Down and Page Up go through the whole list in steps of a page
// and stop at its ends, Home and End select the first and the last
// setting; the wheel as Down and Up. A click on a heading does nothing.
//
// Goes red if a key or the wheel stops on a heading, a page key stops
// before an end, or a click on a heading selects or changes a setting.
func TestSettingsSelectionPassesOverHeadings(t *testing.T) {
	s := settingsAt(t)
	s.press("Down")
	if got := s.display.settings.list[s.display.settings.items()[s.display.settings.item].setting].Name; got != "textColor" {
		t.Errorf("Down from useDb selects %s, want textColor, the first setting after the next heading", got)
	}
	s.press("Up")
	if s.display.settings.item != 0 {
		t.Errorf("Up from textColor selects row %d, want useDb", s.display.settings.item)
	}

	last := len(s.display.settings.items()) - 1
	for _, size := range [][2]int{{app.MinTerminalWidth, app.MinTerminalHeight}, {80, 24}, {200, 50}} {
		s.resize(size[0], size[1])
		s.press("Home")
		for steps := 0; s.display.settings.item < last; steps++ {
			if steps > last {
				t.Fatalf("at %dx%d Page Down does not reach the last setting", size[0], size[1])
			}
			s.press("PageDown")
			selectedIsSetting(t, s, "Page Down")
		}
		for steps := 0; s.display.settings.item > 0; steps++ {
			if steps > last {
				t.Fatalf("at %dx%d Page Up does not reach the first setting", size[0], size[1])
			}
			s.press("PageUp")
			selectedIsSetting(t, s, "Page Up")
		}
		s.press("End")
		if s.display.settings.item != last {
			t.Errorf("End selects row %d, want %d", s.display.settings.item, last)
		}
		s.press("Home")
		if s.display.settings.item != 0 || s.display.settings.top != 0 {
			t.Errorf("Home: row %d, top %d, want the first setting with the list from its first heading", s.display.settings.item, s.display.settings.top)
		}
	}

	s.resize(80, 24)
	for range last + 1 {
		s.click(65, 10, 10)
		selectedIsSetting(t, s, "the wheel down")
	}
	for range last + 1 {
		s.click(64, 10, 10)
		selectedIsSetting(t, s, "the wheel up")
	}

	// a click on the heading of the group of the selected setting
	textColor := s.itemOf("textColor", "")
	s.selectSetting("textColor", "")
	_, heading := s.display.settings.lineOf(textColor)
	top, _ := s.display.settingsListArea()
	value := s.setting("textColor").Value
	s.click(0, 5, top+heading-s.display.settings.top+1)
	if s.display.settings.item != textColor || s.setting("textColor").Value != value || len(s.display.settings.changes) != 0 {
		t.Errorf("a click on a heading did something: row %d, textColor %s, changes %v",
			s.display.settings.item, s.setting("textColor").Value, s.display.settings.changes)
	}
}

// The heading of the group of the selected setting is on the screen with
// it wherever both fit: going up through the list, the first setting of
// each group shows its heading, at the smallest terminal and at 80x24.
//
// Goes red if the list is scrolled to the first setting of a group and no
// further, leaving its heading above the screen.
func TestSettingsHeadingShownWithItsFirstSetting(t *testing.T) {
	for _, size := range [][2]int{{app.MinTerminalWidth, app.MinTerminalHeight}, {80, 24}} {
		s := openBook(t, bookOptions{conf: settingsConf, cols: size[0], rows: size[1]})
		s.press("s", "End")
		_, rows := s.display.settingsListArea()
		for s.display.settings.item > 0 {
			s.press("Up")
			line, heading := s.display.settings.lineOf(s.display.settings.item)
			if line-heading < rows && heading < s.display.settings.top {
				t.Errorf("at %dx%d row %d is on the screen and the heading of its group, row %d of the list, is not (top %d)",
					size[0], size[1], s.display.settings.item, heading, s.display.settings.top)
			}
		}
		if s.display.settings.top != 0 {
			t.Errorf("at %dx%d the first setting leaves the list from row %d, want the first heading at the top", size[0], size[1], s.display.settings.top)
		}
	}
}

// besideFrom is the width of the terminal from which the explanation
// stands beside the list: the frame and the empty columns, the widest row
// of the list, the separator and the fewest columns of explanation.
func besideFrom() int {
	return 4 + settingsWidest + len([]rune(settingsSeparator)) + settingsExplainMin
}

// The explanation of the selected setting stands under the list in a
// terminal narrower than besideFrom, and beside it from that width: there
// it has every row of the window, holds the first paragraph and, where
// there is room, the rest of the entry, and the list has every row of the
// window too. The widest row of the list is whole at that width.
//
// Goes red if the explanation moves at another width, the list keeps the
// rows of the explanation beside it, the rest of the entry is not shown
// beside the list or is shown under it, or the widest note of the list is
// cut at the width it was derived for.
func TestSettingsExplanationBeside(t *testing.T) {
	from := besideFrom()
	if want := settingsLabelWidth + settingsValueWidth + len(noteChangedNextStart); settingsWidest != want {
		t.Errorf("the widest row of the list is %d, want %d with its longest note", settingsWidest, want)
	}
	for _, size := range [][2]int{
		{app.MinTerminalWidth, app.MinTerminalHeight}, {80, 24}, {from - 1, 24}, {from, 24}, {from + 1, 24}, {200, 50},
	} {
		cols, rows := size[0], size[1]
		s := openBook(t, bookOptions{conf: settingsConf, cols: cols, rows: rows})
		s.press("s")
		beside := cols >= from
		if s.display.settingsBeside() != beside {
			t.Fatalf("at %dx%d beside is %v, want %v", cols, rows, s.display.settingsBeside(), beside)
		}
		s.selectSetting("readerTopLine", topLineOrder[0])
		explanation := strings.Join(s.explanationRows(), " ")
		first := strings.Join(strings.Fields(s.setting("readerTopLine").Help), " ")
		_, listed := s.display.settingsListArea()
		if beside {
			if !strings.Contains(explanation, first) {
				t.Errorf("at %dx%d the first paragraph is not whole beside the list:\n%s", cols, rows, strings.Join(s.screen(), "\n"))
			}
			if rows >= 40 && !strings.Contains(explanation, "For more, write a pattern") {
				t.Errorf("at %dx%d the rest of the entry is not beside the list:\n%s", cols, rows, strings.Join(s.screen(), "\n"))
			}
			if listed != rows-2 {
				t.Errorf("at %dx%d the list has %d rows beside the explanation, want %d", cols, rows, listed, rows-2)
			}
			sep := 2 + s.display.settingsListWidth() + 1
			for y := 1; y < rows-1; y++ {
				if c := drawnScreen(s.display).at(sep, y); c.text != "│" {
					t.Errorf("at %dx%d row %d has %q where the separator is", cols, rows, y, c.text)
				}
			}
		} else {
			if strings.Contains(explanation, "For more, write a pattern") {
				t.Errorf("at %dx%d the rest of the entry is under the list", cols, rows)
			}
			if !strings.Contains(explanation, strings.Join(strings.Fields(first)[:5], " ")) {
				t.Errorf("at %dx%d the explanation is not under the list:\n%s", cols, rows, strings.Join(s.screen(), "\n"))
			}
		}

		// the longest note, from which the width is derived, is whole
		s.selectSetting("useDb", "")
		s.press("Right")
		if beside && !strings.Contains(s.settingLine("useDb"), noteChangedNextStart+" ") {
			t.Errorf("at %dx%d the note of useDb is cut: %q", cols, rows, s.settingLine("useDb"))
		}
	}
}

// Characters two cells wide in the explanation beside the list - a path
// in a notice - and a resize while the screen is open leave the empty
// columns, the separator and the frame as they are, at odd widths too.
//
// Goes red if a character of the explanation or of the list lands on the
// separator, the column at either side of it, an empty column or the
// frame.
func TestSettingsBesideKeepsItsColumns(t *testing.T) {
	notice := pathNotice{
		before: "cannot save the settings to",
		path:   "/home/" + strings.Repeat("書庫", 40) + "/設定.toml",
		after:  ": " + strings.Repeat("拒否", 60),
	}
	s := openBook(t, bookOptions{conf: settingsConf})
	s.press("s")
	for _, size := range [][2]int{{besideFrom(), 24}, {besideFrom() + 1, 24}, {151, 31}, {80, 24}, {200, 50}} {
		cols, rows := size[0], size[1]
		s.resize(cols, rows)
		d := s.display
		d.settings.notice = notice
		screen := drawnScreen(d)
		checkGap(t, screen, 1, rows-2, false)
		if !d.settingsBeside() {
			continue
		}
		sep := 2 + d.settingsListWidth()
		for y := 1; y < rows-1; y++ {
			for i, want := range []string{" ", "│", " "} {
				if c := screen.at(sep+i, y); c.text != want || c.look != lookTerminal {
					t.Errorf("at %dx%d column %d of row %d is %q in look %d, want %q", cols, rows, sep+i, y, c.text, c.look, want)
				}
			}
		}
		if !strings.Contains(strings.Join(explanationOf(screen, sep+3, rows), ""), "書庫") {
			t.Errorf("at %dx%d the notice is not beside the list", cols, rows)
		}
	}
}

// explanationOf returns the text of the columns from x to the right gap of
// the rows inside the frame of a canvas.
func explanationOf(screen *canvas, x, rows int) []string {
	var text []string
	for y := 1; y < rows-1; y++ {
		var row strings.Builder
		for col := x; col < screen.width-2; col++ {
			row.WriteString(screen.at(col, y).text)
		}
		text = append(text, row.String())
	}
	return text
}

// A resize across besideFrom while the screen is open moves the
// explanation, and keeps the selection and its row on the screen, both
// ways.
//
// Goes red if a resize loses the selection, leaves its row off the screen,
// or leaves the explanation where it was.
func TestSettingsResizeAcrossBeside(t *testing.T) {
	s := openBook(t, bookOptions{conf: settingsConf, cols: besideFrom() - 1, rows: 24})
	s.press("s")
	s.selectSetting("readerSearch", "")
	item := s.display.settings.item
	for _, cols := range []int{besideFrom(), besideFrom() - 1, besideFrom(), 80, 200} {
		s.resize(cols, 24)
		if beside := cols >= besideFrom(); s.display.settingsBeside() != beside {
			t.Errorf("at %d columns beside is %v, want %v", cols, s.display.settingsBeside(), beside)
		}
		_, rows := s.display.settingsListArea()
		line, _ := s.display.settings.lineOf(item)
		if s.display.settings.item != item || line < s.display.settings.top || line >= s.display.settings.top+rows {
			t.Errorf("at %d columns row %d (line %d) with top %d of %d rows, want row %d on the screen",
				cols, s.display.settings.item, line, s.display.settings.top, rows, item)
		}
		if !strings.Contains(s.settingLine("readerSearch"), "text") {
			t.Errorf("at %d columns the row of readerSearch is %q", cols, s.settingLine("readerSearch"))
		}
		if !strings.Contains(strings.Join(s.explanationRows(), " "), "What a search in the reader") {
			t.Errorf("at %d columns the explanation is not where it belongs:\n%s", cols, strings.Join(s.screen(), "\n"))
		}
	}
}

// The help is in groups: the keys of its view under a heading with the
// view's name, and the keys that work everywhere under one of their own,
// each in the look of a heading of the settings screen, inside the same
// empty columns; in every view, at the smallest terminal and at 80x24.
//
// Goes red if a heading is missing, stands elsewhere, or is drawn in
// another form than the settings screen's.
func TestHelpHasGroupHeadings(t *testing.T) {
	for _, size := range [][2]int{{app.MinTerminalWidth, app.MinTerminalHeight}, {80, 24}} {
		cols := size[0]
		width := cols - 4
		for _, view := range app.KeyViews {
			lines := app.KeysOf(view)
			rows := helpText(app.KeyViewName(view), lines, "v", width, 0)
			if rows[0] != headingRow(app.KeyViewName(view), width) {
				t.Errorf("at %d columns the help of %s begins %q", cols, app.KeyViewName(view), rows[0])
			}
			everywhere := slices.Index(rows, headingRow(app.EverywhereName, width))
			if everywhere < 0 || !strings.HasPrefix(rows[everywhere+1], "Ctrl+Q") {
				t.Errorf("at %d columns the help of %s has no heading above the keys that work everywhere:\n%s",
					cols, app.KeyViewName(view), strings.Join(rows, "\n"))
			}
			if len(rows) != len(keyRows(lines, width, 0))+4 {
				t.Errorf("at %d columns the help of %s has %d rows, want the keys, two headings, an empty row and the version",
					cols, app.KeyViewName(view), len(rows))
			}
		}
	}

	// on the screen, in the empty columns, as the settings screen draws
	// its headings
	s := settingsAt(t)
	s.press("F1")
	if got, want := s.screen()[1], frameVertical+" "+headingRow("Settings", 76)+" "+frameVertical; got != want {
		t.Errorf("the first row of the help is %q, want %q", got, want)
	}
}

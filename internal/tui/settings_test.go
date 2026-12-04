package tui

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/harleypig/termreader/internal/app"
	cf "github.com/harleypig/termreader/internal/config"
)

// The settings screen (issue #168).

// settingsConf is the settings file of most tests: a comment, two options
// and a line the reader does not understand.
const settingsConf = "## my notes\ntextColor = white\njustify = 0\nsomething the reader does not know\n"

// settingsAt opens the long book with settingsConf, and the settings screen
// over it.
func settingsAt(t *testing.T) *shown {
	t.Helper()
	s := openBook(t, bookOptions{conf: settingsConf})
	s.press("s")
	if !s.display.settingsOpen {
		t.Fatal("s did not open the settings")
	}
	return s
}

// leavingAt is settingsAt with justify changed and Escape pressed: the
// question on leaving is asked.
func leavingAt(t *testing.T) *shown {
	t.Helper()
	s := settingsAt(t)
	s.selectSetting("justify", "")
	s.press("Right")
	s.press("Escape")
	if !s.display.settings.leaving {
		t.Fatal("Escape after a change did not ask")
	}
	return s
}

// selectSetting selects the row of a setting, or of a value of
// readerTopLine, with Down and Up.
func (s *shown) selectSetting(name, value string) {
	s.t.Helper()
	items := s.display.settings.items()
	for i, item := range items {
		if s.display.settings.list[item.setting].Name == name && item.name == value {
			for range len(items) {
				switch {
				case s.display.settings.item < i:
					s.press("Down")
				case s.display.settings.item > i:
					s.press("Up")
				}
			}
			if s.display.settings.item != i {
				s.t.Fatalf("Up and Down do not reach the row of %s %s", name, value)
			}
			return
		}
	}
	s.t.Fatalf("no row of %s %s", name, value)
}

// setting returns a setting as the screen lists it now.
func (s *shown) setting(name string) cf.Setting {
	s.t.Helper()
	for _, setting := range s.display.settings.list {
		if setting.Name == name {
			return setting
		}
	}
	s.t.Fatalf("the screen does not list %s", name)
	return cf.Setting{}
}

// settingLine returns the row of the screen that begins with the name of a
// setting, after the frame and the empty column inside it (frameGap).
func (s *shown) settingLine(name string) string {
	s.t.Helper()
	gap := strings.Repeat(" ", frameGap)
	for _, line := range s.screen() {
		if strings.HasPrefix(strings.TrimPrefix(line, frameVertical), gap+name+" ") {
			return line
		}
	}
	s.t.Fatalf("no row of %s on the screen:\n%s", name, strings.Join(s.screen(), "\n"))
	return ""
}

// settingsFile returns the text of the settings file, and false if there
// is none.
func (s *shown) settingsFile() (string, bool) {
	data, err := os.ReadFile(s.conf.SettingsFile())
	return string(data), err == nil
}

// itemRow returns the row of the terminal, from 0, that shows item i of the
// list: the headings of the groups are rows of the list too (#231).
func (s *shown) itemRow(i int) int {
	s.t.Helper()
	return itemRowOf(s.display, i)
}

// itemRowOf is itemRow for a display.
func itemRowOf(d display, i int) int {
	top, _ := d.settingsListArea()
	line, _ := d.settings.lineOf(i)
	return top + line - d.settings.top
}

// clickItem clicks the row of the list that shows item i.
func (s *shown) clickItem(i int) {
	s.t.Helper()
	s.click(0, 5, s.itemRow(i)+1)
}

// explanationRows returns the rows of the explanation as the screen shows
// them, without the spaces at their ends: beside the list, the columns
// right of the separator; under it, the rows below the list.
func (s *shown) explanationRows() []string {
	s.t.Helper()
	top, rows := s.display.settingsListArea()
	var shown []string
	if s.display.settingsBeside() {
		from := 2 + s.display.settingsListWidth() + len([]rune(settingsSeparator))
		for _, line := range s.screen()[top : top+rows] {
			cells := []rune(line)
			shown = append(shown, strings.TrimSpace(string(cells[from:len(cells)-1])))
		}
		return shown
	}
	for _, line := range s.screen()[top+rows : s.display.height-1] {
		shown = append(shown, strings.TrimSpace(strings.Trim(line, frameVertical)))
	}
	return shown
}

// itemOf returns the item of the list that is the row of a setting, or of
// a value of readerTopLine.
func (s *shown) itemOf(name, value string) int {
	s.t.Helper()
	for i, item := range s.display.settings.items() {
		if s.display.settings.list[item.setting].Name == name && item.name == value {
			return i
		}
	}
	s.t.Fatalf("no row of %s %s", name, value)
	return 0
}

// settingsKeyChecks are the checks of the keys of the settings screen
// (keyChecks).
func settingsKeyChecks() map[string]keyCheck {
	return map[string]keyCheck{
		"the setting above, below": func(t *testing.T, key string) {
			s := settingsAt(t)
			s.press("Down")
			s.pressShown(key)
			if want := map[string]int{"Up": 0, "Down": 2}[key]; s.display.settings.item != want {
				t.Errorf("%s from row 1 goes to row %d, want %d", key, s.display.settings.item, want)
			}
		},
		"a page of settings up, down": func(t *testing.T, key string) {
			s := settingsAt(t)
			if key == "Page Up" {
				s.press("End")
			}
			before := s.display.settings.item
			s.pressShown(key)
			moved := s.display.settings.item - before
			if key == "Page Up" {
				moved = -moved
			}
			if moved < 2 {
				t.Errorf("%s moved the selection from row %d to %d, want a page", key, before, s.display.settings.item)
			}
		},
		"the first, the last setting": func(t *testing.T, key string) {
			s := settingsAt(t)
			s.press("Down", "Down")
			s.pressShown(key)
			if want := map[string]int{"Home": 0, "End": len(s.display.settings.items()) - 1}[key]; s.display.settings.item != want {
				t.Errorf("%s: row %d, want %d", key, s.display.settings.item, want)
			}
		},
		"the next value; on and off flip": func(t *testing.T, key string) {
			s := settingsAt(t)
			s.selectSetting("justify", "")
			s.pressShown(key)
			if got := s.setting("justify").Value; got != "on" || !s.session.Config().Justify {
				t.Errorf("%s: justify %s, want on", key, got)
			}
			s.pressShown(key)
			if got := s.setting("justify").Value; got != "off" {
				t.Errorf("%s again: justify %s, want off", key, got)
			}
		},
		"the value before": func(t *testing.T, key string) {
			s := settingsAt(t)
			s.selectSetting("readerPages", "")
			s.pressShown(key)
			if got := s.setting("readerPages").Value; got != "two" {
				t.Errorf("%s from auto: %s, want two (round to the last)", key, got)
			}
		},
		"type a number, then Enter": func(t *testing.T, _ string) {
			s := settingsAt(t)
			s.selectSetting("readerMaxWidth", "")
			s.press("4", "5", "Enter")
			if got := s.setting("readerMaxWidth").Value; got != "45" || s.display.book.pageWidth != 45 {
				t.Errorf("typed 45: %s, page width %d", got, s.display.book.pageWidth)
			}
		},
		"preview the changes; any key or click comes back": func(t *testing.T, key string) {
			s := settingsAt(t)
			s.selectSetting("justify", "")
			s.press("Right")
			if key == "p" {
				s.pressShown(key)
			} else {
				s.clickPreviewLabel()
			}
			if !s.display.settings.previewing || !strings.Contains(s.screen()[0], "%]") {
				t.Fatalf("%s did not show the reader:\n%s", key, strings.Join(s.screen(), "\n"))
			}
			s.press("x")
			if s.display.settings.previewing || !s.display.settingsOpen || s.setting("justify").Value != "on" {
				t.Errorf("a key after %s did not come back to the screen with the change", key)
			}
			s.press("p")
			s.click(0, 10, 10)
			if s.display.settings.previewing {
				t.Errorf("a click did not come back from the preview")
			}
		},
		"show the keys": func(t *testing.T, key string) {
			s := settingsAt(t)
			s.pressShown(key)
			if !s.display.helpOpen || s.display.help.view != app.ViewSettings || !s.display.settingsOpen {
				t.Errorf("%s did not open the help of the settings over them", key)
			}
		},
		"leave; asks about the changes": func(t *testing.T, key string) {
			s := settingsAt(t)
			s.pressShown(key)
			if s.display.settingsOpen {
				t.Errorf("%s without a change did not close the screen", key)
			}
		},
		"the setting above or below": func(t *testing.T, _ string) {
			s := settingsAt(t)
			s.click(65, 10, 20)
			s.click(65, 10, 20)
			s.click(64, 10, 20)
			if s.display.settings.item != 1 {
				t.Errorf("down, down, up: row %d, want 1", s.display.settings.item)
			}
		},
		"open the list of values; without one: the next value": func(t *testing.T, key string) {
			s := settingsAt(t)
			for _, name := range []string{"readerPages", "readerMargin"} {
				s.selectSetting(name, "")
				s.pressShown(key)
				if !s.display.settings.values.open || len(s.display.settings.changes) > 0 {
					t.Errorf("%s on %s: list open %v, changes %v", key, name, s.display.settings.values.open, s.display.settings.changes)
				}
				s.press("Escape")
			}
			s.selectSetting("readerMaxWidth", "")
			s.pressShown(key)
			if s.display.settings.values.open || s.setting("readerMaxWidth").Value != "20" {
				t.Errorf("%s on readerMaxWidth: list open %v, value %s, want 20", key, s.display.settings.values.open, s.setting("readerMaxWidth").Value)
			}
		},
		"select a setting; on the selected one: open its list": func(t *testing.T, _ string) {
			s := settingsAt(t)
			justify := s.itemOf("justify", "")
			s.clickItem(justify)
			if s.display.settings.item != justify || s.setting("justify").Value != "off" || s.display.settings.values.open {
				t.Fatalf("a click on justify: row %d, justify %s, list open %v", s.display.settings.item, s.setting("justify").Value, s.display.settings.values.open)
			}
			s.clickItem(justify)
			if !s.display.settings.values.open || s.setting("justify").Value != "off" {
				t.Errorf("a click on the selected row: list open %v, justify %s; want the list, off", s.display.settings.values.open, s.setting("justify").Value)
			}
		},
	}
}

// valuesAt is settingsAt with the open list of readerPages open.
func valuesAt(t *testing.T) *shown {
	t.Helper()
	s := settingsAt(t)
	s.selectSetting("readerPages", "")
	s.press("Enter")
	if !s.display.settings.values.open {
		t.Fatal("Enter on readerPages did not open its list")
	}
	return s
}

// valuesKeyChecks are the checks of the keys of the open list (keyChecks).
func valuesKeyChecks() map[string]keyCheck {
	return map[string]keyCheck{
		"the value above, below": func(t *testing.T, key string) {
			s := valuesAt(t)
			s.press("Down")
			s.pressShown(key)
			if want := map[string]int{"Up": 0, "Down": 2}[key]; s.display.settings.values.at != want || len(s.display.settings.changes) > 0 {
				t.Errorf("%s from auto's next: entry %d, want %d, and no change", key, s.display.settings.values.at, want)
			}
		},
		"in the grid of the colours: the value left, right": func(t *testing.T, key string) {
			s := settingsAt(t)
			s.selectSetting("backColor", "")
			s.press("Enter", "Right")
			s.pressShown(key)
			if want := map[string]int{"Left": 0, "Right": 2}[key]; s.display.settings.values.at != want {
				t.Errorf("%s in the grid from black: entry %d, want %d", key, s.display.settings.values.at, want)
			}
		},
		"take the selected value": func(t *testing.T, key string) {
			s := valuesAt(t)
			s.press("Down")
			s.pressShown(key)
			if s.display.settings.values.open || s.setting("readerPages").Value != "one" {
				t.Errorf("%s: list open %v, readerPages %s, want one", key, s.display.settings.values.open, s.setting("readerPages").Value)
			}
		},
		"show the keys": func(t *testing.T, key string) {
			s := valuesAt(t)
			s.pressShown(key)
			if !s.display.helpOpen || s.display.help.view != app.ViewSettingValues || !s.display.settings.values.open {
				t.Errorf("%s did not open the help of the open list over it", key)
			}
		},
		"close; the setting stays as it was": func(t *testing.T, key string) {
			s := valuesAt(t)
			s.press("Down")
			s.pressShown(key)
			if s.display.settings.values.open || !s.display.settingsOpen || len(s.display.settings.changes) > 0 {
				t.Errorf("%s: list open %v, changes %v", key, s.display.settings.values.open, s.display.settings.changes)
			}
		},
		"take a value; outside the list: close it": func(t *testing.T, _ string) {
			s := valuesAt(t)
			box := s.display.valuesLayout()
			s.click(0, box.x+3, box.y+1+2+1)
			if s.display.settings.values.open || s.setting("readerPages").Value != "two" {
				t.Errorf("a click on two: list open %v, readerPages %s", s.display.settings.values.open, s.setting("readerPages").Value)
			}
			s.press("Enter")
			s.click(0, 1, 1)
			if s.display.settings.values.open || s.setting("readerPages").Value != "two" {
				t.Errorf("a click outside: list open %v, readerPages %s", s.display.settings.values.open, s.setting("readerPages").Value)
			}
		},
	}
}

// leaveKeyChecks are the checks of the keys of the question on leaving the
// settings screen (keyChecks).
func leaveKeyChecks() map[string]keyCheck {
	return map[string]keyCheck{
		"choose another answer": func(t *testing.T, key string) {
			s := leavingAt(t)
			s.pressShown(key)
			want := map[string]int{"Tab": leaveThisRun, "Right": leaveThisRun, "Shift+Tab": leaveDrop, "Left": leaveDrop}[key]
			if s.display.settings.answer != want {
				t.Errorf("%s: answer %d, want %d", key, s.display.settings.answer, want)
			}
		},
		"give the chosen answer": func(t *testing.T, key string) {
			s := leavingAt(t)
			s.press("Tab")
			s.pressShown(key)
			if s.display.settingsOpen || !s.session.Config().Justify {
				t.Errorf("%s with This run chosen: open %v, justify %v", key, s.display.settingsOpen, s.session.Config().Justify)
			}
		},
		"show the keys": func(t *testing.T, key string) {
			s := leavingAt(t)
			s.pressShown(key)
			if !s.display.helpOpen || s.display.help.view != app.ViewLeaveSettings {
				t.Errorf("%s did not open the help of the question", key)
			}
		},
		"back to the settings": func(t *testing.T, key string) {
			s := leavingAt(t)
			s.pressShown(key)
			if s.display.settings.leaving || !s.display.settingsOpen || s.setting("justify").Value != "on" {
				t.Errorf("%s did not go back to the screen with the change", key)
			}
		},
		"give the answer of a button": func(t *testing.T, _ string) {
			s := leavingAt(t)
			xs, _, row := s.display.leaveButtons()
			s.click(0, xs[leaveDrop]+2, row+1)
			if s.display.settingsOpen || s.session.Config().Justify {
				t.Error("a click on Drop did not drop the change")
			}
		},
	}
}

// The screen lists every plain setting with its value, and where the value
// comes from where that is not the default: the file, -o for this start.
//
// Goes red if a row leaves out its value or its source, or a source is
// named for a default.
func TestSettingsRowsShowValueAndSource(t *testing.T) {
	s := openBook(t, bookOptions{conf: settingsConf, cols: 100, rows: 40})
	if err := s.conf.SetOption("readerPages=one"); err != nil {
		t.Fatal(err)
	}
	s.display = s.display.configured(s.conf)
	s.press("s")

	for name, want := range map[string]string{
		"textColor":   "white from the file",
		"justify":     "off from the file",
		"readerPages": "one -o for this start",
		"useDb":       "on",
	} {
		if got := strings.Join(strings.Fields(strings.Trim(s.settingLine(name), frameVertical)), " "); got != name+" "+want {
			t.Errorf("row %q, want %q", got, name+" "+want)
		}
	}
	if len(s.display.settings.items()) != len(s.display.settings.list)+len(topLineOrder)-1 {
		t.Errorf("%d rows for %d settings", len(s.display.settings.items()), len(s.display.settings.list))
	}
	if !strings.Contains(strings.Join(s.screen(), "\n"), "[x] percent") {
		t.Errorf("the values of the line at the top are not rows:\n%s", strings.Join(s.screen(), "\n"))
	}
}

// Each kind of row changed by its keys, at its bounds.
//
// Goes red if a choice or a colour does not go round at its ends, a number
// steps past its bounds or does not reach 0 below its least value, a typed
// number out of range is taken, or a value of the line at the top is put
// out of order or the last one can be turned off.
func TestSettingsKindsAtTheirBounds(t *testing.T) {
	cases := []struct {
		name, value string
		keys        []string
		want        string
	}{
		{"justify", "", []string{"Left"}, "on"},
		{"justify", "", []string{"Right", "Right"}, "off"},
		{"readerMouse", "", []string{"Right", "Right"}, "page"},
		{"readerMouse", "", []string{"Left"}, "select"},
		{"readerClickArea", "", []string{"Right"}, "20"},
		{"readerClickArea", "", []string{"Left"}, "0"},
		{"readerClickArea", "", []string{"1", "5", "Enter", "Left"}, "10"},
		{"readerClickArea", "", []string{"1", "5", "Enter", "Right"}, "20"},
		{"readerClickArea", "", []string{"0", "Enter"}, "0"},
		{"readerClickArea", "", []string{"0", "Enter", "Left"}, "0"},
		{"readerClickArea", "", []string{"5", "0", "Enter", "Right"}, "50"},
		{"readerClickArea", "", []string{"5", "1", "Enter"}, "10"},
		{"textColor", "", []string{"Right"}, "default"},
		{"textColor", "", []string{"Left"}, "cyan"},
		{"backColor", "", []string{"Left"}, "white"},
		{"readerMaxWidth", "", []string{"Left"}, "0"},
		{"readerMaxWidth", "", []string{"Right"}, "20"},
		{"readerMaxWidth", "", []string{"Right", "Right"}, "30"},
		{"readerMaxWidth", "", []string{"Right", "Left"}, "0"},
		{"readerMaxWidth", "", []string{"2", "5", "Enter", "Left"}, "20"},
		{"readerMaxWidth", "", []string{"2", "5", "Enter", "Right"}, "30"},
		{"readerMaxWidth", "", []string{"5", "Enter"}, "0"},
		{"readerMaxWidth", "", []string{"5", "BSpace", "6", "0", "Escape"}, "0"},
		{"readerTopLine", "lines", []string{"Right"}, "percent author title"},
		{"readerTopLine", "pages", []string{"Right"}, "percent lines author title pages"},
		{"readerSearch", "", []string{"Right"}, "regexp"},
	}
	for _, c := range cases {
		t.Run(c.name+" "+strings.Join(c.keys, " "), func(t *testing.T) {
			s := settingsAt(t)
			s.selectSetting(c.name, c.value)
			s.press(c.keys...)
			if got := s.setting(c.name).Value; got != c.want {
				t.Errorf("%s after %v: %q, want %q", c.name, c.keys, got, c.want)
			}
		})
	}

	t.Run("a number out of range says so", func(t *testing.T) {
		s := settingsAt(t)
		s.selectSetting("readerMaxWidth", "")
		s.press("5", "Enter")
		if !strings.Contains(strings.Join(s.screen(), "\n"), "20 or more, or 0 for no limit") {
			t.Errorf("no notice:\n%s", strings.Join(s.screen(), "\n"))
		}
	})
	t.Run("the last value of the line at the top stays", func(t *testing.T) {
		s := openBook(t, bookOptions{conf: "readerTopLine = title\n"})
		s.press("s")
		s.selectSetting("readerTopLine", "title")
		s.press("Right")
		if got := s.setting("readerTopLine").Value; got != "title" {
			t.Errorf("readerTopLine %q, want title", got)
		}
		// nor off from the open list
		s.press("Enter", "Down", "Enter")
		if got := s.setting("readerTopLine").Value; got != "title" {
			t.Errorf("readerTopLine %q, want title", got)
		}
	})
}

// A setting in a form the screen cannot show is listed as set where it was
// set, in the file or with -o, and is not changed; so is a line at the top
// in another order.
//
// Goes red if such a setting can be changed from the screen, or its row,
// the notice or the help does not say where it was set.
func TestSettingsExpressiveNotChangeable(t *testing.T) {
	for _, c := range []struct {
		name, conf, option, where, help string
	}{
		{"textColor", "textColor = bold white\n", "", "set in the file", "Set in the file as bold white"},
		{"readerTopLine", "readerTopLine = title percent\n", "", "set in the file", "Set in the file as title percent"},
		{"textColor", "", "textColor=bold red", "set with -o", "Set with -o as bold red"},
		{"readerTopLine", "", "readerTopLine=title percent", "set with -o", "Set with -o as title percent"},
	} {
		t.Run(c.name+" "+c.where, func(t *testing.T) {
			s := openBook(t, bookOptions{conf: c.conf, cols: 80, rows: 40})
			if c.option != "" {
				if err := s.conf.SetOption(c.option); err != nil {
					t.Fatal(err)
				}
				s.display = s.display.configured(s.conf)
			}
			s.press("s")
			s.selectSetting(c.name, "")
			before := s.setting(c.name).Value
			// Enter opens textColor's list (#231), whose other values are
			// refused as Left and Right are; Escape closes it
			s.press("Right", "Enter")
			if c.name == "textColor" {
				s.press("Escape")
			}
			s.press("Left")
			if c.name == "textColor" {
				s.press("Enter", "Down", "Enter")
			}
			if got := s.setting(c.name).Value; got != before || len(s.display.settings.changes) > 0 {
				t.Errorf("%s changed to %q", c.name, got)
			}
			screen := strings.Join(s.screen(), " ")
			if !strings.Contains(screen, c.name+" is "+c.where+" in a form this screen cannot change") {
				t.Errorf("the screen does not say why %s did not change:\n%s", c.name, strings.Join(s.screen(), "\n"))
			}
			if c.name == "textColor" {
				// the refusal keeps the list open (#160)
				s.press("Escape")
				screen = strings.Join(s.screen(), " ")
			}
			if !strings.Contains(s.settingLine(c.name), c.where) {
				t.Errorf("row %q does not say %s", s.settingLine(c.name), c.where)
			}
			if !strings.Contains(screen, c.help+"; change it there.") {
				t.Errorf("the help does not say %q:\n%s", c.help, strings.Join(s.screen(), "\n"))
			}
		})
	}
}

// useDb says that it takes effect at the next start.
//
// Goes red if the row or the help of useDb does not say so.
func TestSettingsUseDbAtTheNextStart(t *testing.T) {
	s := settingsAt(t)
	s.selectSetting("useDb", "")
	if !strings.Contains(strings.Join(s.screen(), " "), "A change takes effect at the next start.") {
		t.Error("the help of useDb does not say next start")
	}
	s.press("Right")
	if !strings.Contains(s.settingLine("useDb"), "for the next start") {
		t.Errorf("row %q does not say next start", s.settingLine("useDb"))
	}
}

// Leaving asks nothing when nothing changed, a change taken back included.
//
// Goes red if Escape asks without a change.
func TestSettingsLeaveUnchangedAsksNothing(t *testing.T) {
	s := settingsAt(t)
	s.selectSetting("justify", "")
	s.press("Right", "Right", "Escape")
	if s.display.settingsOpen || s.display.settings.leaving {
		t.Error("Escape after a change taken back asked or stayed")
	}
}

// The three answers on leaving.
//
// Goes red if Save writes more than the line of the changed option or does
// not say where, if This run writes the file or does not keep the change, or
// if Drop does not give the reader back what it showed.
func TestSettingsLeaveAnswers(t *testing.T) {
	t.Run("save", func(t *testing.T) {
		s := leavingAt(t)
		s.press("Enter")
		got, _ := s.settingsFile()
		if want := strings.Replace(settingsConf, "justify = 0", "justify = 1", 1); got != want {
			t.Errorf("file\n%q, want\n%q", got, want)
		}
		if hint := s.screen()[s.display.height-1]; !strings.Contains(hint, "settings saved to") || !s.session.Config().Justify {
			t.Errorf("bottom line %q", hint)
		}
		s.press("s")
		if !strings.Contains(s.settingLine("justify"), "from the file") {
			t.Errorf("after the save: %q", s.settingLine("justify"))
		}
	})
	t.Run("this run", func(t *testing.T) {
		s := leavingAt(t)
		s.press("Right", "Enter")
		if got, _ := s.settingsFile(); got != settingsConf {
			t.Errorf("the file changed: %q", got)
		}
		if !s.session.Config().Justify {
			t.Error("the reader does not keep the change")
		}
		s.press("s")
		if !strings.Contains(s.settingLine("justify"), "for this run") {
			t.Errorf("after this run: %q", s.settingLine("justify"))
		}
	})
	t.Run("drop", func(t *testing.T) {
		s := openBook(t, bookOptions{conf: settingsConf})
		s.press("Down", "Down")
		before := s.screen()
		s.press("s")
		s.selectSetting("readerMaxWidth", "")
		s.press("Right", "Right")
		s.selectSetting("justify", "")
		s.press("Right", "Escape", "Left", "Enter")
		if got, _ := s.settingsFile(); got != settingsConf {
			t.Errorf("the file changed: %q", got)
		}
		if after := s.screen(); !slices.Equal(after, before) {
			t.Errorf("the reader is not back:\n%s\nwant\n%s", strings.Join(after, "\n"), strings.Join(before, "\n"))
		}
	})
}

// readerSearch changed to regexp with a kept search that is no regular
// expression. Drop puts the reader back: the marks are as they were and n
// repeats the search. This run and Save give the program the new kind, in
// which the search is no pattern, so it is dropped with its marks.
//
// Goes red if Drop loses the search or its marks, or if This run or Save
// keeps a search the new kind cannot make.
func TestSettingsSearchKindAndTheKeptSearch(t *testing.T) {
	var paragraphs []string
	for i := 1; i <= 60; i++ {
		paragraphs = append(paragraphs, fmt.Sprintf("Line %02d (of the book).", i))
	}
	for _, test := range []struct {
		name string
		keys []string
		kept bool
	}{
		{"drop", []string{"Left", "Enter"}, true},
		{"this run", []string{"Right", "Enter"}, false},
		{"save", []string{"Enter"}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := openBook(t, bookOptions{conf: settingsConf, paragraphs: paragraphs})
			s.press("/")
			s.enter("02 (of")
			s.press("Home")
			before := s.screen()
			if !s.display.search.marked {
				t.Fatal("the search marks nothing")
			}

			s.press("s")
			s.selectSetting("readerSearch", "")
			s.press("Right", "Escape")
			s.press(test.keys...)
			if s.display.settingsOpen {
				t.Fatal("the screen did not close")
			}
			if got := s.session.Config().SearchRegexp; got != !test.kept {
				t.Errorf("readerSearch regexp = %v, want %v", got, !test.kept)
			}
			if s.display.search.marked != test.kept {
				t.Errorf("marked = %v, want %v", s.display.search.marked, test.kept)
			}
			if test.kept {
				if after := s.screen(); !slices.Equal(after, before) {
					t.Errorf("the reader is not back:\n%s\nwant\n%s", strings.Join(after, "\n"), strings.Join(before, "\n"))
				}
			}

			s.press("n")
			if nothing := strings.Contains(s.bottomText(), "nothing searched for yet"); nothing == test.kept {
				t.Errorf("after n the bottom line is %q; search kept %v", s.bottomText(), test.kept)
			}
		})
	}
}

// Without a file a save makes it, and says so; a file that cannot be
// written is said with its path, and the changes are kept for this run.
//
// Goes red if a made file is not said, if the failure is not shown with the
// path, or the change is lost with the failure.
func TestSettingsSaveMakesTheFileOrFails(t *testing.T) {
	t.Run("made", func(t *testing.T) {
		s := openBook(t, bookOptions{})
		s.press("s")
		s.selectSetting("justify", "")
		s.press("Right", "Escape", "Enter")
		got, ok := s.settingsFile()
		if !ok || !strings.Contains(got, "\njustify = 1") {
			t.Errorf("file %v:\n%s", ok, got)
		}
		if hint := s.screen()[s.display.height-1]; !strings.Contains(hint, "settings file made:") {
			t.Errorf("bottom line %q", hint)
		}
	})
	t.Run("cannot be written", func(t *testing.T) {
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("a read-only file is written by root, and on Windows by its owner")
		}
		s := leavingAt(t)
		if err := os.Chmod(s.conf.SettingsFile(), 0o444); err != nil {
			t.Fatal(err)
		}
		s.resize(200, 30)
		s.press("Enter")
		screen := strings.Join(s.screen(), " ")
		if !s.display.settingsOpen || !strings.Contains(screen, "termreader.conf") || !strings.Contains(screen, "kept for this run") {
			t.Errorf("the failure is not said:\n%s", strings.Join(s.screen(), "\n"))
		}
		if !s.session.Config().Justify {
			t.Error("the change was lost")
		}
		s.press("Escape")
		if s.display.settingsOpen {
			t.Error("leaving after the failure asked again")
		}
	})
}

// A save refused for a reason that is not the file's - the line of a
// changed setting was put in a form the list cannot show while the screen
// was open - says, as a refused write does, that the file is not changed and
// the changes are kept for this run: they are, and the question is not
// asked again, so a notice without those words leaves a reader thinking the
// other changes of the same save were written.
//
// Goes red if the notice of such a refusal does not say that the file is
// not changed and that the changes are kept for this run, or if the file is
// written.
func TestSettingsSaveRefusedSaysTheChangesAreKept(t *testing.T) {
	s := openBook(t, bookOptions{conf: "readerTopLine = title\njustify = 0\n"})
	s.press("s")
	s.selectSetting("justify", "")
	s.press("Right")
	s.selectSetting("readerTopLine", "author")
	s.press("Right")
	s.press("Escape")
	edited := "readerTopLine = %{title} by %{author}\njustify = 0\n"
	if err := os.WriteFile(s.conf.SettingsFile(), []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	s.resize(200, 30)
	s.press("Enter")

	// at 200 columns the explanation, the notice first, stands beside the
	// list (#231), in rows of its own width
	screen := strings.Join(s.explanationRows(), " ")
	for _, want := range []string{"readerTopLine is set in a form", "the file is not changed", "the changes are kept for this run"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the notice does not say %q:\n%s", want, strings.Join(s.screen(), "\n"))
		}
	}
	if got, _ := s.settingsFile(); got != edited {
		t.Errorf("the file is %q, want it as edited, %q", got, edited)
	}
	if !s.session.Config().Justify {
		t.Error("the change of justify was not kept for this run")
	}
}

// A person's edit of the file while the screen is open is kept by a save.
//
// Goes red if the save writes the file as it was when the screen opened.
func TestSettingsSaveKeepsAnEditMeanwhile(t *testing.T) {
	s := leavingAt(t)
	if err := os.WriteFile(s.conf.SettingsFile(), []byte(settingsConf+"readerPages = one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.press("Enter")
	got, _ := s.settingsFile()
	if want := strings.Replace(settingsConf, "justify = 0", "justify = 1", 1) + "readerPages = one\n"; got != want {
		t.Errorf("file\n%q, want\n%q", got, want)
	}
}

// A control character in a value from the file does not reach the
// terminal.
//
// Goes red if the value is drawn without plain.
func TestSettingsControlCharacterInAValue(t *testing.T) {
	esc := string(rune(27))
	s := openBook(t, bookOptions{conf: "readerTopLine = %{title}" + esc + "]0;owned" + string(rune(7)) + "\n"})
	s.press("s")
	s.selectSetting("readerTopLine", "")
	content := s.display.View().Content
	if strings.Contains(content, esc+"]0;") || strings.Contains(content, string(rune(7))) {
		t.Errorf("the value reaches the terminal: %q", content)
	}
	if !strings.Contains(strings.Join(s.screen(), " "), "owned") {
		t.Error("the value is not shown")
	}
}

// A terminal too small shows the notice and keeps the screen; a resize
// keeps the selection in sight.
//
// Goes red if a resize loses the selection or leaves it off the screen.
func TestSettingsResizeAndTooSmall(t *testing.T) {
	s := settingsAt(t)
	s.selectSetting("readerSearch", "")
	item := s.display.settings.item
	s.resize(20, 10)
	if !strings.Contains(strings.Join(s.screen(), " "), "small") {
		t.Errorf("no notice in a small terminal:\n%s", strings.Join(s.screen(), "\n"))
	}
	s.press("Up")
	s.resize(app.MinTerminalWidth, app.MinTerminalHeight)
	// top counts the rows of the list on the screen, the headings of the
	// groups among them (#231)
	_, rows := s.display.settingsListArea()
	line, _ := s.display.settings.lineOf(item)
	if s.display.settings.item != item || line < s.display.settings.top || line >= s.display.settings.top+rows {
		t.Errorf("row %d (line %d), top %d of %d rows, want row %d in sight", s.display.settings.item, line, s.display.settings.top, rows, item)
	}
	// the column of the names is cut to half the width inside the empty
	// columns there: 11 cells, a name in 10 of them
	if !strings.Contains(strings.Join(s.screen(), "\n"), "readerSear text") {
		t.Errorf("the selected row is not on the screen:\n%s", strings.Join(s.screen(), "\n"))
	}
}

// The keys of the reader and of the search do nothing on the screen.
//
// Goes red if q ends the program, c copies, F2 opens the library, a search
// key opens the entry line or h opens the help there.
func TestSettingsOtherKeysDoNothing(t *testing.T) {
	s := settingsAt(t)
	for _, key := range []string{"q", "c", "F2", "/", "?", "n", "h", "t", "s", "Space"} {
		before := s.display
		cmd := s.send(typed(t, terminalKey(t, key))...)
		if quits(cmd) || s.display.libraryOpen || s.display.search.entering || s.display.helpOpen ||
			!s.display.settingsOpen || s.display.settings.item != before.settings.item || len(s.display.settings.changes) > 0 {
			t.Errorf("%s did something on the settings screen", key)
		}
		if _, ok := clipboardOf(cmd); ok {
			t.Errorf("%s copied", key)
		}
	}
}

// s in the library is typed into the filter.
//
// Goes red if s opens the settings from the library.
func TestSettingsKeyInTheLibrary(t *testing.T) {
	s := openLibrary(t, standardLibrary())
	s.press("s")
	if s.display.settingsOpen || !strings.Contains(s.title(), "s") {
		t.Errorf("s in the library: settings %v, title %q", s.display.settingsOpen, s.title())
	}
}

// The colours and the mouse change at once, and the reader the settings
// screen covers takes two pages.
//
// Goes red if the display keeps the old colours, asks the terminal for the
// mouse after readerMouse = select once the screen is left, or does not show
// two pages.
func TestSettingsColoursMouseAndPages(t *testing.T) {
	s := openBook(t, bookOptions{conf: settingsConf, cols: 170, rows: 30})
	s.press("s")
	before := s.display.style
	s.selectSetting("backColor", "")
	s.press("Right")
	if slices.Equal(s.display.style, before) {
		t.Error("the colours did not change")
	}

	s.selectSetting("readerPages", "")
	s.press("Right", "Right")
	if s.setting("readerPages").Value != "two" || s.display.book.pages != 2 {
		t.Errorf("readerPages %s: %d pages", s.setting("readerPages").Value, s.display.book.pages)
	}

	s.selectSetting("readerMouse", "")
	cmd := s.send(typed(t, terminalKey(t, "Right"))...)
	if cmd == nil {
		t.Error("readerMouse = select did not ask the terminal about alternate scroll")
	}
	if s.display.View().MouseMode != tea.MouseModeCellMotion {
		t.Error("the screen does not take the mouse")
	}
	s.press("Escape", "Right", "Enter")
	if s.display.View().MouseMode != tea.MouseModeNone {
		t.Error("the reader takes the mouse after readerMouse = select")
	}
}

package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/harleypig/termreader/internal/app"
	cf "github.com/harleypig/termreader/internal/config"
)

// The open list of the settings screen (#231, settings_values.go).

// hasFixedList tells, from the kind and the bounds of a setting alone,
// whether its row has a fixed list of values: on and off, a choice, a
// colour, a value of readerTopLine, or a number of ten values or fewer
// (numbersOf). A wider number has none, and nor does readerTopLine written
// in a form whose values are no rows.
func hasFixedList(s cf.Setting, item settingItem) bool {
	if s.Kind == cf.KindNumber {
		return s.Max > 0 && len(numbersOf(s)) <= 10
	}
	return item.name != "" || s.Kind == cf.KindOnOff || s.Kind == cf.KindChoice || s.Kind == cf.KindColour
}

// numbersOf returns every value a number setting takes, in order, read from
// its bounds: 0 where it means something below Min, then Min to Max. For no
// upper bound it returns Min to Min+10, more than any list holds.
func numbersOf(s cf.Setting) []string {
	var values []string
	if s.ZeroMeans != "" && s.Min > 0 {
		values = append(values, "0")
	}
	last := s.Max
	if last == 0 {
		last = s.Min + 10
	}
	for n := s.Min; n <= last; n++ {
		values = append(values, fmt.Sprint(n))
	}
	return values
}

// openValues opens the book with conf at a size, the settings screen, and
// the open list of a row.
func openValues(t *testing.T, conf string, cols, rows int, name, value string) *shown {
	t.Helper()
	s := openBook(t, bookOptions{conf: conf, cols: cols, rows: rows})
	s.press("s")
	s.selectSetting(name, value)
	s.press("Enter")
	if !s.display.settings.values.open {
		t.Fatalf("Enter on %s %s did not open its list", name, value)
	}
	return s
}

// screenText returns the screen as one text.
func (s *shown) screenText() string {
	return strings.Join(s.screen(), "\n")
}

// Enter opens the list on every row that has a fixed list of values, and on
// no other: the rows are every row of the screen, and which have a list is
// read from the kinds of the settings. The list offers the setting's
// values, the value the row has selected, and changes nothing until a value
// is taken; on a number Enter gives the next value, as before.
//
// Goes red if a kind of setting with a list does not open it (a case left
// out of settingValues), if a number opens one or no longer steps, if the
// list offers other values or selects another than the row's, or if opening
// or closing it changes anything.
func TestValuesEnterOpensEveryList(t *testing.T) {
	kinds := map[string]bool{}
	numbers := 0
	items := settingsAt(t).display.settings.items()
	for i := range items {
		s := settingsAt(t)
		item := s.display.settings.items()[i]
		set := s.display.settings.list[item.setting]
		what := set.Name + " " + item.name
		s.selectSetting(set.Name, item.name)
		before := rowValue(set, item)
		s.press("Enter")

		l := s.display.settings.values
		if want := hasFixedList(set, item); l.open != want {
			t.Errorf("%s: Enter opened a list %v, want %v", what, l.open, want)
			continue
		}
		if !l.open {
			numbers++
			n := 0
			if _, err := fmt.Sscan(before, &n); err != nil {
				t.Fatalf("%s has no list and is no number: %q", what, before)
			}
			if got, want := s.setting(set.Name).Value, fmt.Sprint(steppedNumber(set, n, 1)); got != want {
				t.Errorf("%s: Enter gave %s, want the next value %s", what, got, want)
			}
			continue
		}

		kinds[fmt.Sprint(set.Kind, item.name != "")] = true
		want := set.Choices
		switch {
		case item.name != "" || set.Kind == cf.KindOnOff:
			want = []string{"on", "off"}
		case set.Kind == cf.KindNumber:
			want = numbersOf(set)
		}
		if !slices.Equal(l.values, want) {
			t.Errorf("%s: the list offers %v, want %v", what, l.values, want)
		}
		if l.written != "" || l.values[l.at] != before {
			t.Errorf("%s: %q selected (written %q), want %q", what, l.values[l.at], l.written, before)
		}
		for _, value := range want {
			if !strings.Contains(s.screenText(), value) {
				t.Errorf("%s: %s is not on the screen:\n%s", what, value, s.screenText())
			}
		}
		s.press("Down", "Up", "Escape")
		if s.display.settings.values.open || len(s.display.settings.changes) > 0 || rowValue(s.setting(set.Name), item) != before {
			t.Errorf("%s: moving and Escape changed %v", what, s.display.settings.changes)
		}
	}
	// every kind with a list was met, a number with one among them, and a
	// number without: the loop read rows
	if len(kinds) != 5 || numbers == 0 {
		t.Errorf("lists of %d kinds and %d numbers without met, want 5 and some: %v", len(kinds), numbers, kinds)
	}
}

// A number setting has an open list exactly where it takes ten values or
// fewer, told from its bounds (numbersOf): the list holds every value in
// order, the current one selected. Left and Right still step it and digits
// still type it, the list closed. The wider numbers open nothing
// (TestValuesEnterOpensEveryList, TestValuesClickOnEverySelectedRow).
//
// Goes red if the limit is another than ten, a number with a list leaves out
// a value or orders them otherwise, selects another than its own, or no
// longer steps or types.
func TestValuesSmallNumbers(t *testing.T) {
	conf := settingsConf + "readerMargin = 3\n"
	with, without := 0, 0
	for _, set := range settingsAt(t).display.settings.list {
		if set.Kind != cf.KindNumber {
			continue
		}
		values, _, ok := settingValues(set, settingItem{})
		if want := hasFixedList(set, settingItem{}); ok != want {
			t.Errorf("%s, %d values: a list %v, want %v", set.Name, len(numbersOf(set)), ok, want)
			continue
		}
		if !ok {
			without++
			continue
		}
		with++
		if want := numbersOf(set); !slices.Equal(values, want) {
			t.Errorf("%s: the list offers %v, want %v", set.Name, values, want)
		}

		s := openValues(t, conf, 80, 24, set.Name, "")
		value := s.setting(set.Name).Value
		if l := s.display.settings.values; l.written != "" || l.values[l.at] != value {
			t.Errorf("%s: %q selected (written %q), want %q", set.Name, l.values[l.at], l.written, value)
		}
		s.press("Escape")
		n := 0
		if _, err := fmt.Sscan(value, &n); err != nil {
			t.Fatalf("%s is no number: %q", set.Name, value)
		}
		s.press("Right")
		if got, want := s.setting(set.Name).Value, fmt.Sprint(steppedNumber(set, n, 1)); got != want || s.display.settings.values.open {
			t.Errorf("%s: Right from %s gave %s, want %s (list open %v)", set.Name, value, got, want, s.display.settings.values.open)
		}
		s.press("Left")
		if got := s.setting(set.Name).Value; got != fmt.Sprint(steppedNumber(set, steppedNumber(set, n, 1), -1)) {
			t.Errorf("%s: Left gave %s", set.Name, got)
		}
		s.press(values[0], "Enter")
		if got := s.setting(set.Name).Value; got != values[0] || s.display.settings.values.open {
			t.Errorf("%s: typed %s, then Enter: %s (list open %v)", set.Name, values[0], got, s.display.settings.values.open)
		}
	}
	// the settings hold numbers on both sides of the limit
	if with == 0 || without == 0 {
		t.Errorf("%d numbers with a list, %d without; want some of each", with, without)
	}
}

// A value held in a form the list does not offer is the first entry of
// the open list, marked with where it was set, and selected. Escape keeps
// it, taking it changes nothing, and taking another value is refused as
// Left and Right are, with their notice.
//
// Goes red if the written value is left out of the list or not selected,
// is not marked, or if taking a value replaces it or says nothing.
func TestValuesWrittenValueSelected(t *testing.T) {
	for _, c := range []struct {
		name, conf, option, where string
	}{
		{"textColor", "textColor = bold yellow\n", "", "set in the file"},
		{"readerEndMark", "readerEndMark = * * *\n", "", "set in the file"},
		{"readerStyles", "readerStyles = italic:underline+cyan\n", "", "set in the file"},
		{"textColor", "", "textColor=bold red", "set with -o"},
	} {
		t.Run(c.name+" "+c.where, func(t *testing.T) {
			s := openBook(t, bookOptions{conf: c.conf, cols: 80, rows: 30})
			if c.option != "" {
				if err := s.conf.SetOption(c.option); err != nil {
					t.Fatal(err)
				}
				s.display = s.display.configured(s.conf)
			}
			s.press("s")
			s.selectSetting(c.name, "")
			value := s.setting(c.name).Value
			s.press("Enter")

			l := s.display.settings.values
			if !l.open || l.written != value || l.at != 0 {
				t.Fatalf("open %v, written %q, entry %d; want %q selected", l.open, l.written, l.at, value)
			}
			if !strings.Contains(s.screenText(), value+" ("+c.where+")") {
				t.Errorf("the list does not show %q marked %s:\n%s", value, c.where, s.screenText())
			}

			s.press("Escape", "Enter", "Enter")
			if s.setting(c.name).Value != value || len(s.display.settings.changes) > 0 || strings.Contains(s.screenText(), "cannot change") {
				t.Errorf("Escape, or the written value taken: %q, changes %v", s.setting(c.name).Value, s.display.settings.changes)
			}
			s.press("Enter", "Down", "Enter")
			if s.setting(c.name).Value != value || len(s.display.settings.changes) > 0 {
				t.Errorf("another value replaced %q: %q", value, s.setting(c.name).Value)
			}
			if !strings.Contains(strings.Join(s.screen(), " "), c.name+" is "+c.where+" in a form this screen cannot change") {
				t.Errorf("taking another value says nothing:\n%s", s.screenText())
			}
		})
	}
}

// takeByClick clicks the entry of the open list that offers value.
func (s *shown) takeByClick(value string) {
	s.t.Helper()
	box := s.display.valuesLayout()
	l := s.display.settings.values
	at := slices.Index(l.values, value)
	if l.written != "" {
		at++
	}
	r, c := box.place(at)
	x := box.x + 2
	if l.grid {
		x = box.left + c*box.cell + 1
	}
	s.click(0, x+1, box.y+1+r-box.top+1)
}

// takeByKeys moves to the entry of a list of one column that offers value
// and takes it with Enter.
func (s *shown) takeByKeys(value string) {
	s.t.Helper()
	for range len(s.display.settings.values.values) {
		s.press("Up")
	}
	for range len(s.display.settings.values.values) {
		if l := s.display.settings.values; l.values[l.at] == value {
			break
		}
		s.press("Down")
	}
	s.press("Enter")
}

// A value taken from the open list, by Enter or by a click, is the same
// change as stepping to it with Right: the same changes, the same reader
// in the preview, and after each answer of the question on leaving the
// same file and the same reader.
//
// Goes red if taking a value goes another way than settingSet - not counted
// as a change, not given to the reader, or saved, kept or dropped otherwise.
func TestValuesTakenIsTheSameChangeAsAStep(t *testing.T) {
	cases := []struct {
		name, value string
		byKeys      bool
	}{
		{"textColor", "", false},
		{"backColor", "", false},
		{"readerPages", "", true},
		{"readerPages", "", false},
		{"justify", "", true},
		{"readerTopLine", "pages", true},
		{"readerTopLine", "lines", false},
	}
	for _, c := range cases {
		for answer, keys := range map[string][]string{"save": {"Enter"}, "this run": {"Right", "Enter"}, "drop": {"Left", "Enter"}} {
			t.Run(fmt.Sprint(c.name, " ", c.value, " by keys ", c.byKeys, " ", answer), func(t *testing.T) {
				stepped := openBook(t, bookOptions{conf: settingsConf})
				stepped.press("PageDown", "s")
				stepped.selectSetting(c.name, c.value)
				stepped.press("Right")
				target := rowValue(stepped.setting(c.name), settingItem{name: c.value})

				taken := openBook(t, bookOptions{conf: settingsConf})
				taken.press("PageDown", "s")
				taken.selectSetting(c.name, c.value)
				taken.press("Enter")
				if c.byKeys {
					taken.takeByKeys(target)
				} else {
					taken.takeByClick(target)
				}

				if taken.display.settings.values.open || !slices.Equal(taken.display.settings.changes, stepped.display.settings.changes) ||
					len(taken.display.settings.changes) == 0 {
					t.Fatalf("taken %s: open %v, changes %v; stepped %v", target, taken.display.settings.values.open,
						taken.display.settings.changes, stepped.display.settings.changes)
				}
				if !slices.Equal(taken.display.style, stepped.display.style) {
					t.Errorf("the colours differ: %q, %q", taken.display.style, stepped.display.style)
				}
				taken.press("p")
				stepped.press("p")
				if got, want := taken.screenText(), stepped.screenText(); got != want {
					t.Errorf("the preview differs:\n%s\nwant\n%s", got, want)
				}

				for _, s := range []*shown{taken, stepped} {
					s.press("x", "Escape")
					s.press(keys...)
				}
				if taken.display.settingsOpen || stepped.display.settingsOpen {
					t.Fatal("the question did not leave")
				}
				takenFile, _ := taken.settingsFile()
				steppedFile, _ := stepped.settingsFile()
				if takenFile != steppedFile {
					t.Errorf("the file:\n%q\nwant\n%q", takenFile, steppedFile)
				}
				// the bottom line names each test's own settings file
				last := taken.display.height - 1
				if got, want := strings.Join(taken.screen()[:last], "\n"), strings.Join(stepped.screen()[:last], "\n"); got != want ||
					!slices.Equal(taken.display.style, stepped.display.style) {
					t.Errorf("the reader after leaving:\n%s\nwant\n%s", got, want)
				}
				if saved := strings.Contains(taken.screen()[last], "settings saved to"); saved != (answer == "save") {
					t.Errorf("the bottom line after %s: %q", answer, taken.screen()[last])
				}
			})
		}
	}
}

// Up and Down move in a column, and all four arrows in the grid of the
// colours, stopping at the edges, and passing from the grid to a written
// value above it and back. The grid has as many columns as the width holds:
// two in the smallest terminal, five at 80 columns (nine names do not fill
// eight: the rows are filled evenly), nine where there is room for all.
//
// Goes red if a move goes past an edge or round it, a move into a shorter
// row is lost, the written value is skipped or cannot be left, or the
// columns are fixed rather than worked out from the width.
func TestValuesMovement(t *testing.T) {
	t.Run("column", func(t *testing.T) {
		s := openValues(t, settingsConf, 80, 24, "readerPages", "")
		s.press("Up", "Left", "Right")
		if at := s.display.settings.values.at; at != 0 {
			t.Errorf("Up, Left, Right from auto: entry %d, want 0", at)
		}
		s.press("Down", "Down", "Down", "Down")
		if at := s.display.settings.values.at; at != 2 {
			t.Errorf("Down past the end: entry %d, want 2", at)
		}
	})

	for _, c := range []struct {
		cols, rows, columns int
		// moves are keys and the entry each leaves selected, from the
		// written value, entry 0; the colours are entries 1 to 9
		moves []string
		at    []int
	}{
		{app.MinTerminalWidth, app.MinTerminalHeight, 2,
			[]string{"Up", "Left", "Right", "Down", "Left", "Right", "Right", "Down", "Down", "Down", "Down", "Down", "Right", "Up", "Up", "Up", "Up", "Up", "Up"},
			[]int{0, 0, 0, 1, 1, 2, 2, 4, 6, 8, 9, 9, 9, 7, 5, 3, 1, 0, 0}},
		{80, 24, 5,
			[]string{"Down", "Right", "Right", "Right", "Right", "Right", "Down", "Down", "Left", "Up", "Up"},
			[]int{1, 2, 3, 4, 5, 5, 9, 9, 8, 3, 0}},
		{200, 50, 9,
			[]string{"Down", "Down", "Left", "Right", "Right", "Right", "Right", "Right", "Right", "Right", "Right", "Right", "Up"},
			[]int{1, 1, 1, 2, 3, 4, 5, 6, 7, 8, 9, 9, 0}},
	} {
		t.Run(fmt.Sprintf("grid at %dx%d", c.cols, c.rows), func(t *testing.T) {
			s := openValues(t, "textColor = bold yellow\n", c.cols, c.rows, "textColor", "")
			box := s.display.valuesLayout()
			if got := len(box.lines[len(box.written)]); got != c.columns {
				t.Errorf("%d columns, want %d", got, c.columns)
			}
			for i, key := range c.moves {
				s.press(key)
				if at := s.display.settings.values.at; at != c.at[i] {
					t.Fatalf("move %d, %s: entry %d, want %d", i+1, key, at, c.at[i])
				}
			}
			if len(s.display.settings.changes) > 0 {
				t.Errorf("moving changed %v", s.display.settings.changes)
			}
		})
	}
}

// checkValuesFit fails the test unless the open list stands inside the
// frame and the empty column at each side, every entry is whole on the
// screen, and the selected one among the rows shown.
func checkValuesFit(t *testing.T, s *shown, what string) {
	t.Helper()
	d := s.display
	box := d.valuesLayout()
	if box.x < 1+frameGap || box.x+box.width > d.width-1-frameGap || box.y < 1 || box.y+box.height > d.height-1 {
		t.Errorf("%s: the list at %d,%d %dx%d is outside the frame and its empty columns of %dx%d",
			what, box.x, box.y, box.width, box.height, d.width, d.height)
	}

	screen := s.screen()
	for y := box.y; y < box.y+box.height; y++ {
		// the frame of the screen is drawn behind the list, in its thin
		// lines
		cells := []rune(screen[y])
		if cells[0] != '│' || cells[len(cells)-1] != '│' || cells[1] != ' ' || cells[len(cells)-2] != ' ' {
			t.Errorf("%s: row %d covers the frame or an empty column: %q", what, y, screen[y])
		}
	}

	inside := ""
	for y := box.y + 1; y < box.y+box.height-1; y++ {
		inside += " " + string([]rune(screen[y])[box.x+1:box.x+box.width-1]) + " "
	}
	l := d.settings.values
	for _, line := range box.lines[box.top : box.top+box.rows] {
		for _, e := range line {
			i, ok := l.entryOf(e)
			if ok && !strings.Contains(inside, " "+l.values[i]+" ") && !strings.Contains(inside, "["+l.values[i]+"]") {
				t.Errorf("%s: %s is not whole in the list:\n%s", what, l.values[i], strings.Join(screen, "\n"))
			}
		}
	}
	if box.top == 0 {
		for _, word := range strings.Fields(l.written) {
			if !strings.Contains(inside, word) {
				t.Errorf("%s: %q of the written value is not in the list:\n%s", what, word, strings.Join(screen, "\n"))
			}
		}
	}
	if r, _ := box.place(l.at); r < box.top || r >= box.top+box.rows {
		t.Errorf("%s: the selected entry is in row %d, rows %d to %d shown", what, r, box.top, box.top+box.rows-1)
	}
}

// The grid of the colours, with and without a written value, the longest
// list of one column, and a long written text, at the smallest terminal,
// at 80x24 and at a wide one: inside the frame and the empty columns, every
// entry whole, the written text wrapped rather than cut. The longest list
// is found from the settings.
//
// Goes red if the list is drawn over the frame or an empty column, wider
// than the room, cuts an entry, or cuts the written value.
func TestValuesFitEveryTerminal(t *testing.T) {
	longest := ""
	for _, set := range settingsAt(t).display.settings.list {
		if set.Kind == cf.KindChoice && (longest == "" || len(set.Choices) > len(settingsAt(t).setting(longest).Choices)) {
			longest = set.Name
		}
	}
	long := strings.Repeat("the end of it all ", 4)
	for _, size := range [][2]int{{app.MinTerminalWidth, app.MinTerminalHeight}, {80, 24}, {200, 50}} {
		for _, c := range []struct{ conf, name string }{
			{settingsConf, "textColor"},
			{"textColor = bold yellow\n", "textColor"},
			{settingsConf, longest},
			{"readerEndMark = " + long + "\n", "readerEndMark"},
		} {
			what := fmt.Sprintf("%s at %dx%d with %q", c.name, size[0], size[1], c.conf)
			s := openValues(t, c.conf, size[0], size[1], c.name, "")
			if box := s.display.valuesLayout(); box.rows != len(box.lines) {
				t.Errorf("%s: %d rows of %d shown", what, box.rows, len(box.lines))
			}
			checkValuesFit(t, s, what)
			s.press("Down", "Right", "Down")
			checkValuesFit(t, s, what+" after moves")
		}
	}
}

// A list longer than the rows scrolls and keeps the selected entry on the
// screen, going down to the end and back; a resize keeps it there. No list
// the settings have is that long, so the list of readerPages is given forty
// values to show.
//
// Goes red if the list is drawn taller than the screen, or the selection
// moves off the rows shown.
func TestValuesLongListScrolls(t *testing.T) {
	s := openValues(t, settingsConf, app.MinTerminalWidth, app.MinTerminalHeight, "readerPages", "")
	var many []string
	for i := range 40 {
		many = append(many, fmt.Sprintf("v%02d", i))
	}
	s.display.settings.values.values = many
	check := func(what string) {
		t.Helper()
		checkValuesFit(t, s, what)
		if box := s.display.valuesLayout(); box.rows >= len(many) {
			t.Fatalf("%s: %d rows shown of %d: the list does not scroll", what, box.rows, len(many))
		}
	}
	for i := range len(many) + 2 {
		s.press("Down")
		check(fmt.Sprintf("after %d Down", i+1))
	}
	s.resize(80, 20)
	check("after a resize")
	for i := range len(many) + 2 {
		s.press("Up")
		check(fmt.Sprintf("after %d Up", i+1))
	}
}

// An open list that has more rows than the screen shows has a scroll bar
// inside its right frame, as the table of contents has (#160): with a
// written value of readerEndMark long enough to fill the list at 27x17,
// its arrow down marks the values hidden below it, and Down reaches them.
// A list that fits has no bar.
//
// Goes red if the list scrolls with nothing to say so - seen at 27x17 with
// a written readerEndMark of 216 characters, where off was hidden below it
// - or if a list that fits draws a bar.
func TestValuesScrollBar(t *testing.T) {
	bar := func(s *shown) string {
		t.Helper()
		box := s.display.valuesLayout()
		screen := drawnScreenNow(s.display)
		column := ""
		for y := box.y + 1; y < box.y+box.height-1; y++ {
			column += screen.at(box.x+box.width-2, y).text
		}
		return column
	}

	long := strings.TrimSpace(strings.Repeat("abcdefghijk ", 18))
	s := openValues(t, "readerEndMark = "+long+"\n", app.MinTerminalWidth, app.MinTerminalHeight, "readerEndMark", "")
	box := s.display.valuesLayout()
	if box.rows >= len(box.lines) {
		t.Fatalf("the list shows %d rows of %d: it does not scroll, and the check reads nothing", box.rows, len(box.lines))
	}
	if got := []rune(bar(s)); len(got) != box.rows || string(got[0]) != scrollUp || string(got[len(got)-1]) != scrollDown {
		t.Errorf("the right column of the list is %q, want a scroll bar of %d cells", string(got), box.rows)
	}
	for range len(box.lines) {
		s.press("Down")
	}
	if l := s.display.settings.values; l.values[l.at-1] != "off" {
		t.Errorf("Down does not reach off: entry %d", l.at)
	}

	s = openValues(t, settingsConf, 80, 24, "textColor", "")
	if got := bar(s); strings.ContainsAny(got, scrollUp+scrollDown+scrollTrack) {
		t.Errorf("a list that fits has %q in its right column", got)
	}
}

// Taking a value from the open list of a setting written in a form the
// screen cannot change is refused with its notice, and the list stays open
// at the entry taken, by Enter and by a click, so that the place in it is
// kept (#160). A click on the selected row of readerTopLine in its pattern
// form, which has no list, gives that notice too, as Enter does.
//
// The refusal is on the screen once: in the explanation where the list
// leaves it clear, and in the list's bottom frame where the list covers it.
//
// Goes red if the refusal closes the list, as it did, if the list hides
// the refusal at the smallest terminal, where it covers the explanation, if
// the refusal is said twice where the explanation shows it (under the list
// at 80x24, beside it at 120x40), or if the click on the pattern's row says
// nothing, as it did since #231.
func TestValuesRefusalKeepsTheListOpen(t *testing.T) {
	const notice = "textColor is set in the file in a form this screen cannot change"
	for _, how := range []string{"Enter", "a click"} {
		s := openValues(t, "textColor = bold yellow\n", 80, 24, "textColor", "")
		s.press("Down")
		at := s.display.settings.values.at
		if how == "Enter" {
			s.press("Enter")
		} else {
			s.takeByClick(s.display.settings.values.values[at-1])
		}
		l := s.display.settings.values
		if !l.open || l.at != at {
			t.Errorf("by %s: list open %v at entry %d, want it open at %d", how, l.open, l.at, at)
		}
		if got := s.display.settings.notice.text(); got != notice || !strings.Contains(strings.Join(s.screen(), " "), notice) {
			t.Errorf("by %s: the notice is %q, want %q on the screen:\n%s", how, got, notice, s.screenText())
		}
		if s.setting("textColor").Value != "bold yellow" || len(s.display.settings.changes) > 0 {
			t.Errorf("by %s: the value is %q, changes %v", how, s.setting("textColor").Value, s.display.settings.changes)
		}
		s.press("Escape")
		if s.display.settings.values.open {
			t.Errorf("by %s: Escape after the refusal does not close the list", how)
		}
	}

	once := func(t *testing.T, s *shown, where string) {
		t.Helper()
		if n := strings.Count(s.screenText(), "textColor is set"); n != 1 {
			t.Errorf("%s: the refusal is on the screen %d times:\n%s", where, n, s.screenText())
		}
	}
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		s := openValues(t, "textColor = bold yellow\n", size[0], size[1], "textColor", "")
		s.press("Down", "Enter")
		once(t, s, fmt.Sprintf("at %dx%d", size[0], size[1]))
	}

	// at the smallest terminal the list covers the explanation: the list's
	// bottom frame says the refusal until the next key
	s := openValues(t, "textColor = bold yellow\n", app.MinTerminalWidth, app.MinTerminalHeight, "textColor", "")
	s.press("Down", "Enter")
	box := s.display.valuesLayout()
	frame := s.screen()[box.y+box.height-1]
	if !s.display.settings.values.open || !strings.Contains(frame, "textColor is set") {
		t.Errorf("at the smallest terminal the list's bottom frame after the refusal is %q", frame)
	}
	once(t, s, "at the smallest terminal")
	s.press("Down")
	if frame := s.screen()[box.y+box.height-1]; strings.Contains(frame, "textColor is set") {
		t.Errorf("after the next key the list's bottom frame is %q, still with the refusal", frame)
	}

	s = openBook(t, bookOptions{conf: "readerTopLine = %{title} %{percent}\n", cols: 80, rows: 24})
	s.press("s")
	s.selectSetting("readerTopLine", "")
	s.clickItem(s.display.settings.item)
	want := "readerTopLine is set in the file in a form this screen cannot change"
	if got := s.display.settings.notice.text(); got != want || len(s.display.settings.changes) > 0 {
		t.Errorf("a click on the pattern's selected row: notice %q, changes %v; want %q", got, s.display.settings.changes, want)
	}
}

// While the list is open every key that is not its own does nothing: p
// shows no preview, the page keys, Home and End, a letter and a digit move
// nothing; F1 shows its keys over it; Ctrl+L draws the screen again with
// the list open; Ctrl+Q twice quits. A resize keeps it open, in place, with
// its selection, and so does the terminal becoming too small and large
// again. The wheel moves neither the list nor the settings under it, and a
// click on the label (P)review, outside the list, closes it and shows no
// preview.
//
// Goes red if any of these keys takes a value, closes the list, moves the
// selection or the settings under it, or opens the preview.
func TestValuesOtherKeysWhileOpen(t *testing.T) {
	open := func(t *testing.T) *shown {
		t.Helper()
		s := openValues(t, settingsConf, 80, 24, "readerPages", "")
		s.press("Down")
		return s
	}
	same := func(t *testing.T, s *shown, what string) {
		t.Helper()
		v := s.display.settings
		if !v.values.open || v.values.at != 1 || len(v.changes) > 0 || v.previewing || v.item != s.itemOf("readerPages", "") ||
			s.display.helpOpen {
			t.Errorf("%s: open %v, entry %d, changes %v, preview %v, row %d, help %v", what, v.values.open, v.values.at,
				v.changes, v.previewing, v.item, s.display.helpOpen)
		}
	}

	for _, key := range []string{"p", "P", "PageUp", "PageDown", "Home", "End", "x", "s", "5", "Tab", "Space"} {
		s := open(t)
		s.press(key)
		same(t, s, key)
	}

	s := open(t)
	if !redraws(s.send(typed(t, "\x0c")...)) {
		t.Error("Ctrl+L did not draw the screen again")
	}
	same(t, s, "Ctrl+L")
	s.press("F1")
	if !s.display.helpOpen || s.display.help.view != app.ViewSettingValues {
		t.Errorf("F1 did not show the keys of the list")
	}
	s.press("Escape")
	same(t, s, "F1 and Escape")
	if quits(s.send(typed(t, "\x11")...)) || !quits(s.send(typed(t, "\x11")...)) {
		t.Error("Ctrl+Q Ctrl+Q does not quit with the list open, or one does")
	}

	s = open(t)
	s.resize(120, 40)
	same(t, s, "a resize")
	checkValuesFit(t, s, "after a resize")
	s.resize(20, 10)
	s.press("Enter")
	s.resize(80, 24)
	same(t, s, "too small, Enter, and large again")

	s = open(t)
	top := s.display.settings.top
	s.click(65, 10, 10)
	s.click(65, 10, 10)
	same(t, s, "the wheel")
	if s.display.settings.top != top {
		t.Error("the wheel scrolled the settings under the list")
	}

	s = open(t)
	_, label, at := settingsHintOf(s.display)
	s.click(0, at+len(label)/2+1, s.display.height)
	if s.display.settings.values.open || s.display.settings.previewing || len(s.display.settings.changes) > 0 {
		t.Errorf("a click on the label with the list open: open %v, preview %v, changes %v",
			s.display.settings.values.open, s.display.settings.previewing, s.display.settings.changes)
	}
}

// settingsHintOf is the bottom line of the settings screen as it is
// without the open list: where the label (P)review is.
func settingsHintOf(d display) (keys, label string, at int) {
	d.settings.values = valueList{}
	return d.settingsHint()
}

// A click on a row selects it and changes nothing; a second click on a
// number does nothing either, and on a setting with a list opens it.
//
// Goes red if a click steps a value again, as it did before #231.
func TestSettingsClickSelectsOnly(t *testing.T) {
	for _, c := range []struct {
		name string
		list bool
	}{{"readerMaxWidth", false}, {"readerMouse", true}, {"textColor", true}} {
		// every row on the screen
		s := openBook(t, bookOptions{conf: settingsConf, cols: 80, rows: 40})
		s.press("s")
		before := s.setting(c.name).Value
		item := s.itemOf(c.name, "")
		s.clickItem(item)
		s.clickItem(item)
		if s.display.settings.item != item || s.setting(c.name).Value != before || len(s.display.settings.changes) > 0 ||
			s.display.settings.values.open != c.list {
			t.Errorf("two clicks on %s: row %d, value %s (was %s), list open %v, want %v", c.name,
				s.display.settings.item, s.setting(c.name).Value, before, s.display.settings.values.open, c.list)
		}
	}
}

// Each colour of the grid is drawn on its colour, its name in a colour
// that is not that one, so that the name reads whatever the terminal's
// colours are, black on a black terminal included; the selected one in
// reverse and in brackets. The terminal's own colour has no colour of its
// own.
//
// Goes red if a name is drawn in its own colour on its own colour, or on
// the terminal's colours alone, or if the selected entry is not marked.
func TestValuesColoursReadable(t *testing.T) {
	s := openValues(t, settingsConf, 200, 50, "backColor", "")
	screen := newCanvas(s.display.width, s.display.height, s.display.cells, s.display.style)
	s.display.drawSettings(screen)
	box := s.display.valuesLayout()

	for i, name := range s.display.settings.values.values {
		r, c := box.place(i)
		x, y := box.left+c*box.cell+1, box.y+1+r-box.top
		cell := screen.at(x, y)
		style := screen.styles[cell.look]
		selected := i == s.display.settings.values.at
		if got := strings.Join(cellsAt(screen, x-1, y, len(name)+1), ""); got != map[bool]string{false: " ", true: "["}[selected]+name {
			t.Errorf("%s is drawn as %q", name, got)
		}
		colour, ok := terminalColour(cf.ColourName(i))
		if !ok {
			if cell.look != lookTerminal && cell.look != lookSelected {
				t.Errorf("default is drawn in a colour: %q", style)
			}
			continue
		}
		back := ansi.Style{}.BackgroundColor(colour)[0]
		own := ansi.Style{}.ForegroundColor(colour)[0]
		if !slices.Contains(style, back) || slices.Contains(style, own) || len(style) < 2 {
			t.Errorf("%s is drawn %q: want on its colour, %q, in another", name, style, back)
		}
		if selected != slices.Contains(style, ansi.Style{}.Reverse(true)[0]) {
			t.Errorf("%s: reverse %v, selected %v", name, !selected, selected)
		}
	}
}

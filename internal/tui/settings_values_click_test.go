package tui

import (
	"fmt"
	"testing"
)

// A double click on the selected row of the settings screen (#231): the
// first click opens the open list in the middle of the screen, and the
// second lands on whatever the list shows at that cell. The first click
// after a click opened the list does nothing where it lands on the cell of
// that click; any other click, a later click at that cell, or a key in
// between, acts as usual, and a list opened by Enter has no such cell.

// doubleClickAt opens the settings at a size, selects a row, and clicks
// twice at column col of row row of the terminal, counted from 1.
func doubleClickAt(t *testing.T, cols, rows int, name, value string, col, row int) *shown {
	t.Helper()
	s := openBook(t, bookOptions{conf: settingsConf, cols: cols, rows: rows})
	s.press("s")
	s.selectSetting(name, value)
	s.click(0, col, row)
	if !s.display.settings.values.open {
		t.Fatalf("a click at %d,%d on the selected %s %s did not open its list", col, row, name, value)
	}
	s.click(0, col, row)
	return s
}

// The second click of a double click takes nothing and leaves the list
// open: the tester's reproduction (readerPages at 80x24, where it took
// one), and each row of readerTopLine at 120x40 clicked in the middle of
// the screen. A third click at the same cell then acts as a click does:
// it takes the value there.
//
// Goes red if the first click after the opening click takes the value
// under it or closes the list.
func TestValuesDoubleClickTakesNothing(t *testing.T) {
	s := doubleClickAt(t, 80, 24, "readerPages", "", 36, 12)
	if !s.display.settings.values.open || len(s.display.settings.changes) > 0 || s.setting("readerPages").Value != "auto" {
		t.Fatalf("readerPages at 80x24, a double click at 36,12: list open %v, changes %v, value %s",
			s.display.settings.values.open, s.display.settings.changes, s.setting("readerPages").Value)
	}
	s.click(0, 36, 12)
	if s.display.settings.values.open || s.setting("readerPages").Value != "one" {
		t.Errorf("a third click at 36,12: list open %v, value %s; want one taken",
			s.display.settings.values.open, s.setting("readerPages").Value)
	}

	for _, name := range topLineOrder {
		probe := openBook(t, bookOptions{conf: settingsConf, cols: 120, rows: 40})
		probe.press("s")
		probe.selectSetting("readerTopLine", name)
		row := probe.itemRow(probe.display.settings.item) + 1

		s := doubleClickAt(t, 120, 40, "readerTopLine", name, 60, row)
		what := fmt.Sprintf("readerTopLine %s at 120x40, a double click at 60,%d", name, row)
		if !s.display.settings.values.open || len(s.display.settings.changes) > 0 {
			t.Errorf("%s: list open %v, changes %v", what, s.display.settings.values.open, s.display.settings.changes)
		}
	}
}

// After a click opened the list, a click on another cell acts at once: on
// an entry it takes it, outside the list it closes it.
//
// Goes red if the guard swallows the first click wherever it lands, rather
// than only on the cell of the opening click.
func TestValuesClickElsewhereAfterOpeningActs(t *testing.T) {
	s := openBook(t, bookOptions{conf: settingsConf, cols: 80, rows: 24})
	s.press("s")
	s.selectSetting("readerPages", "")
	s.click(0, 36, 12)
	box := s.display.valuesLayout()
	r, _ := box.place(2)
	if col, row := box.x+3, box.y+1+r-box.top+1; col == 36 && row == 12 {
		t.Fatalf("the entry two is at the cell of the opening click")
	}
	s.takeByClick("two")
	if s.display.settings.values.open || s.setting("readerPages").Value != "two" {
		t.Errorf("a click on two after the opening click: list open %v, value %s", s.display.settings.values.open,
			s.setting("readerPages").Value)
	}

	s.click(0, 36, 12)
	s.click(0, 2, 2)
	if s.display.settings.values.open || s.setting("readerPages").Value != "two" {
		t.Errorf("a click outside after the opening click: list open %v, value %s", s.display.settings.values.open,
			s.setting("readerPages").Value)
	}
}

// A list opened by Enter has no cell of an opening click: the first click
// at the tester's cell takes the value there. And a key between the opening
// click and the next click ends the guard, whether the settings screen sees
// the key (a letter, which does nothing in the list) or not (F1 and the
// Escape that leaves its help).
//
// Goes red if the guard is set by Enter, or outlives a key.
func TestValuesClickGuardEnds(t *testing.T) {
	cases := []struct {
		what   string
		opened func(s *shown)
	}{
		{"opened by Enter", func(s *shown) { s.press("Enter") }},
		{"a letter between", func(s *shown) { s.click(0, 36, 12); s.press("x") }},
		{"the help between", func(s *shown) { s.click(0, 36, 12); s.press("F1", "Escape") }},
	}
	for _, c := range cases {
		s := openBook(t, bookOptions{conf: settingsConf, cols: 80, rows: 24})
		s.press("s")
		s.selectSetting("readerPages", "")
		c.opened(s)
		if !s.display.settings.values.open {
			t.Fatalf("%s: the list is not open", c.what)
		}
		s.click(0, 36, 12)
		if s.display.settings.values.open || s.setting("readerPages").Value != "one" {
			t.Errorf("%s, a click at 36,12: list open %v, value %s; want one taken", c.what,
				s.display.settings.values.open, s.setting("readerPages").Value)
		}
	}
}

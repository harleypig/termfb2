package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/app"
	cf "github.com/harleypig/termreader/internal/config"
)

// The open list of the settings screen (#231), checked by the tester beside
// settings_values_test.go: every value of every list, and the help over it.

// Every value of every row that has a list, taken by Enter and by a click,
// is the same change as stepping to it with Right (with Left, for a number
// below its value, since numbers do not go round): the same changes, the
// same screen (the row and its note, the explanation, the bottom line) and
// the same colours. Taking the value the row already has changes nothing,
// and taking the value the row had before after another one leaves nothing
// changed, so that Escape leaves without the question - as stepping there
// and back does. The rows are read from the screen, so the six of
// readerTopLine and the numbers with a list are among them.
//
// Goes red if a value is taken another way than a step to it, if taking the
// row's own value changes it (a row of readerTopLine flipped by Enter held
// down: Enter opens, Enter takes), or if the original taken back still
// counts as a change. Not covered here: what the question on leaving does
// with a change (TestValuesTakenIsTheSameChangeAsAStep), and a value written
// in a form the list does not offer (TestValuesWrittenValueSelected).
func TestValuesEveryValueIsAStep(t *testing.T) {
	base := settingsAt(t)
	items := base.display.settings.items()
	lists, rows, numbers := 0, 0, 0
	for i := range items {
		item := items[i]
		set := base.display.settings.list[item.setting]
		values, _, ok := settingValues(set, item)
		if !ok {
			continue
		}
		lists++
		if item.name != "" {
			rows++
		}
		if set.Kind == cf.KindNumber {
			numbers++
		}
		for _, value := range values {
			for _, how := range []string{"Enter", "a click"} {
				what := fmt.Sprintf("%s %s: %s by %s", set.Name, item.name, value, how)

				stepped := settingsAt(t)
				stepped.selectSetting(set.Name, item.name)
				before := rowValue(stepped.setting(set.Name), item)
				// a number does not go round at its ends: Left reaches the
				// values below it
				for _, key := range []string{"Right", "Left"} {
					for range len(values) {
						if rowValue(stepped.setting(set.Name), item) == value {
							break
						}
						stepped.press(key)
					}
				}
				if got := rowValue(stepped.setting(set.Name), item); got != value {
					t.Fatalf("%s: Right and Left do not reach it (%s)", what, got)
				}

				taken := settingsAt(t)
				taken.selectSetting(set.Name, item.name)
				taken.press("Enter")
				if how == "Enter" {
					// the moves are TestValuesMovement's; this is the take
					taken.display.settings.values.at = slices.Index(values, value)
					taken.press("Enter")
				} else {
					taken.takeByClick(value)
				}

				if taken.display.settings.values.open {
					t.Errorf("%s: the list is still open", what)
				}
				if !slices.Equal(taken.display.settings.changes, stepped.display.settings.changes) {
					t.Errorf("%s: changes %v, stepped %v", what, taken.display.settings.changes, stepped.display.settings.changes)
				}
				if value == before && len(taken.display.settings.changes) > 0 {
					t.Errorf("%s, the row's own value: changes %v, want none", what, taken.display.settings.changes)
				}
				if got, want := taken.screenText(), stepped.screenText(); got != want {
					t.Errorf("%s: the screen\n%s\nwant\n%s", what, got, want)
				}
				if !slices.Equal(taken.display.style, stepped.display.style) {
					t.Errorf("%s: the colours %q, want %q", what, taken.display.style, stepped.display.style)
				}

				taken.press("Enter")
				taken.display.settings.values.at = slices.Index(values, before)
				taken.press("Enter")
				if len(taken.display.settings.changes) > 0 {
					t.Errorf("%s, then %s again: changes %v, want none", what, before, taken.display.settings.changes)
				}
				taken.press("Escape")
				if taken.display.settingsOpen {
					t.Errorf("%s, then %s again: Escape asks about changes", what, before)
				}
			}
		}
	}
	// the loop read the rows: a colour, a choice, on and off, the six of
	// readerTopLine, and the numbers with a list (hasFixedList)
	wantNumbers := 0
	for _, set := range base.display.settings.list {
		if set.Kind == cf.KindNumber && hasFixedList(set, settingItem{}) {
			wantNumbers++
		}
	}
	if lists < 9 || rows != len(topLineOrder) || numbers != wantNumbers {
		t.Errorf("%d rows with a list met, %d of readerTopLine, %d numbers; want 9 or more, %d and %d", lists, rows,
			numbers, len(topLineOrder), wantNumbers)
	}
}

// F1 over the open list shows its keys; the help's own keys move the help
// and nothing under it, and after Escape the list is open as it was, the
// same entry selected and scrolled the same, with nothing changed.
//
// Goes red if a key pressed in the help reaches the list or the settings
// under it, or if leaving the help closes or resets the list.
func TestValuesHelpOverTheList(t *testing.T) {
	// a written text long enough that the list scrolls in the smallest
	// terminal, so that keeping the scroll is something the test can see
	long := "readerEndMark = " + strings.Repeat("the end of it all ", 12) + "\n"
	s := openValues(t, long, app.MinTerminalWidth, app.MinTerminalHeight, "readerEndMark", "")
	// down to off and up to on: the list stays scrolled as far as off took
	// it, a scroll that the selection alone would not give, so a list
	// scrolled again from its selection after the help shows otherwise
	s.press("Down", "Down", "Up")
	before := s.display.settings
	screen := s.screenText()
	if before.values.at != 1 || before.values.top != 2 {
		t.Fatalf("on selected, scrolled by off: entry %d, top %d", before.values.at, before.values.top)
	}
	s.press("F1")
	if !s.display.helpOpen || s.display.help.view != app.ViewSettingValues {
		t.Fatalf("F1: help %v, view %v", s.display.helpOpen, s.display.help.view)
	}
	s.press("Down", "PageDown", "End", "Up", "Home", "Enter", "Left", "Right")
	s.press("Escape")
	after := s.display.settings
	if s.display.helpOpen || !after.values.open || after.values.at != before.values.at || after.item != before.item ||
		len(after.changes) > 0 {
		t.Errorf("after the help: help %v, open %v, entry %d (was %d), row %d (was %d), changes %v",
			s.display.helpOpen, after.values.open, after.values.at, before.values.at, after.item, before.item, after.changes)
	}
	if got := s.screenText(); got != screen {
		t.Errorf("after the help the screen is\n%s\nwant\n%s", got, screen)
	}
}

// A click on the selected row opens its list on exactly the rows that have
// one, told from the kinds of the settings (hasFixedList), and changes
// nothing; on a number it does nothing at all. Every row of the screen is
// selected by keys and clicked, at the smallest terminal and at 80x40.
//
// Goes red if a row opens a list it should not have (a number) or does not
// open one it has, or if a click on the selected row changes a value again,
// as it did before #231. TestSettingsClickOnEveryRow clicks every row once
// and so meets the selected row only at the two ends of the list.
func TestValuesClickOnEverySelectedRow(t *testing.T) {
	for _, size := range [][2]int{{app.MinTerminalWidth, app.MinTerminalHeight}, {80, 40}} {
		count := len(settingsAt(t).display.settings.items())
		opened := 0
		for i := range count {
			s := openBook(t, bookOptions{conf: settingsConf, cols: size[0], rows: size[1]})
			s.press("s")
			item := s.display.settings.items()[i]
			set := s.display.settings.list[item.setting]
			s.selectSetting(set.Name, item.name)
			before := rowValue(set, item)
			s.clickItem(i)

			what := fmt.Sprintf("at %dx%d a click on the selected row %s %s", size[0], size[1], set.Name, item.name)
			v := s.display.settings
			if want := hasFixedList(set, item); v.values.open != want {
				t.Errorf("%s: list open %v, want %v", what, v.values.open, want)
			}
			if v.values.open {
				opened++
			}
			if v.item != i || len(v.changes) > 0 || rowValue(s.setting(set.Name), item) != before || v.notice.before != "" {
				t.Errorf("%s: row %d, changes %v, value %s (was %s), notice %q", what, v.item, v.changes,
					rowValue(s.setting(set.Name), item), before, v.notice.before)
			}
		}
		// the loop met rows with a list and rows without
		if opened == 0 || opened == count {
			t.Errorf("at %dx%d %d of %d rows opened a list", size[0], size[1], opened, count)
		}
	}
}

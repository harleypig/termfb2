package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/harleypig/termreader/internal/app"
	cf "github.com/harleypig/termreader/internal/config"
)

// The help below the list of the settings screen (#160).

// TestSettingsColourHelpNamesOnlyItsChoices checks that the help of a colour
// on the screen names no word of the file's expressive form: the screen
// offers single colours, so bold, bright, underline and reverse there would
// promise choices it does not have.
func TestSettingsColourHelpNamesOnlyItsChoices(t *testing.T) {
	s := settingsAt(t)
	colours := 0
	for _, setting := range s.display.settings.list {
		if setting.Kind != cf.KindColour {
			continue
		}
		colours++
		s.selectSetting(setting.Name, "")
		help := strings.Join(s.display.settingsHelp(78), " ")
		for _, word := range strings.FieldsFunc(help, func(r rune) bool { return !('a' <= r && r <= 'z') }) {
			if slices.Contains([]string{"bold", "bright", "underline", "reverse"}, word) {
				t.Errorf("the help of %s names %q, which is not among its choices %v:\n%s",
					setting.Name, word, setting.Choices, help)
			}
		}
	}
	if colours == 0 {
		t.Fatal("the screen lists no colour")
	}
}

// The explanation beside the list is the text under it (#231): for every
// row of the list, the words the screen shows beside the list at
// besideFrom and at 200 columns are the words it shows under the list one
// column narrower, in a window tall enough to show them all. Only the
// wrapping differs. So what keeps the file's own wording out of the form
// under the list (TestSettingsColourHelpNamesOnlyItsChoices) keeps it out
// of the form beside it.
//
// Goes red if the form beside the list shows anything the form under it
// does not - the rest of the setting's entry, say - or leaves something
// out.
func TestSettingsBesideIsTheTextUnderTheList(t *testing.T) {
	s := openBook(t, bookOptions{conf: settingsConf, cols: besideFrom() - 1, rows: 50})
	s.press("s")
	s.press("Home")
	items := s.display.settings.items()
	for i, item := range items {
		if i > 0 {
			s.press("Down")
		}
		if s.display.settings.item != i {
			t.Fatalf("Down did not reach row %d of the list", i)
		}
		name := strings.TrimSpace(s.display.settings.list[item.setting].Name + " " + item.name)

		s.resize(besideFrom()-1, 50)
		if s.display.settingsBeside() {
			t.Fatalf("at %d columns the explanation is beside the list", besideFrom()-1)
		}
		under := strings.Join(strings.Fields(strings.Join(s.explanationRows(), " ")), " ")
		if under == "" || strings.HasSuffix(under, titleEllipsis) {
			t.Fatalf("%s: the explanation under the list is empty or cut: %q", name, under)
		}

		for _, size := range [][2]int{{besideFrom(), 24}, {200, 50}} {
			s.resize(size[0], size[1])
			if !s.display.settingsBeside() {
				t.Fatalf("at %dx%d the explanation is not beside the list", size[0], size[1])
			}
			beside := strings.Join(strings.Fields(strings.Join(s.explanationRows(), " ")), " ")
			if beside != under {
				t.Errorf("%s at %dx%d: beside the list the explanation is\n%q\nunder it\n%q", name, size[0], size[1], beside, under)
			}
		}
	}
}

// The three dots of a cut explanation stand after a whole word where the
// last row has a space to go back to (#160): a row of words too full for
// the dots loses its last word, not the end of it. A row that is one word
// keeps as much of it as fits.
//
// Goes red if the row is cut where the dots fit and nowhere else, as it
// was: "aaaa bbbb c..." in place of "aaaa bbbb...".
func TestSettingsCutAtAWord(t *testing.T) {
	d := settingsAt(t).display
	d.settings.notice = pathNotice{before: "aaaa bbbb cccc dddd eeee ffff"}
	if got := d.settingsHelpShown(14, 1); len(got) != 1 || got[0] != "aaaa bbbb..." {
		t.Errorf("the cut row is %q, want %q", got, []string{"aaaa bbbb..."})
	}
	d.settings.notice = pathNotice{before: strings.Repeat("a", 20) + " bbbb"}
	if got := d.settingsHelpShown(14, 1); len(got) != 1 || got[0] != strings.Repeat("a", 11)+"..." {
		t.Errorf("the cut row of one word is %q, want %q", got, strings.Repeat("a", 11)+"...")
	}

	// The cut lands exactly at the end of a word: that word is whole, so
	// it stays. The row "aaaa bbbbbb cc" is 14 cells, too full for the
	// dots, and its first 11 cells end where bbbbbb ends. Goes red if the
	// row goes back to a space even where the cut is already at one (the
	// test of what follows the cut taken out): "aaaa..." in place of
	// "aaaa bbbbbb...".
	d.settings.notice = pathNotice{before: "aaaa bbbbbb cc dddd"}
	if got := d.settingsHelpShown(14, 1); len(got) != 1 || got[0] != "aaaa bbbbbb..." {
		t.Errorf("the row cut at the end of a word is %q, want %q", got, "aaaa bbbbbb...")
	}

	// A last row that ends a sentence takes the dots in place of its full
	// stop: three dots, never four. Goes red as the screen showed it at 46
	// to 48 columns: "start....". At 13 and 14 the row fits with the dots.
	for _, width := range []int{13, 14} {
		d.settings.notice = pathNotice{before: "aaaa bbbb. cccc dddd"}
		if got := d.settingsHelpShown(width, 1); len(got) != 1 || got[0] != "aaaa bbbb..." {
			t.Errorf("at width %d the row ending a sentence is %q, want %q", width, got, "aaaa bbbb...")
		}
	}
}

// Where the explanation does not fit its rows, the last row shown ends in
// three dots, under the list and beside it; what comes before the dots is
// the beginning of the explanation; and the marked row is never wider than
// the column, nor cut through a character two cells wide.
//
// Goes red if a cut is left unmarked (the explanation then ends in the
// middle of a sentence as though that were its end), if the dots push the
// row past its column, or if they are put where nothing was cut.
func TestSettingsCutIsMarked(t *testing.T) {
	// under the list: readerMouse under a list of 3 rows in the smallest
	// terminal
	s := openBook(t, bookOptions{conf: settingsConf, cols: app.MinTerminalWidth, rows: app.MinTerminalHeight})
	s.press("s")
	s.selectSetting("readerMouse", "")
	_, inner := s.display.buffered()
	checkMarked(t, "readerMouse at the smallest terminal", s.explanationRows(), s.display.settingsHelp(inner))

	// beside the list: every setting at besideFrom in the lowest terminal;
	// at least one of them is cut, and only those end in the dots
	s.resize(besideFrom(), app.MinTerminalHeight)
	_, inner = s.display.buffered()
	width := inner - s.display.settingsListWidth() - len([]rune(settingsSeparator))
	_, rows := s.display.settingsListArea()
	s.press("Home")
	cutOnes := 0
	for i := range s.display.settings.items() {
		if i > 0 {
			s.press("Down")
		}
		shown, whole := s.explanationRows(), s.display.settingsHelp(width)
		if len(whole) > rows {
			cutOnes++
			checkMarked(t, fmt.Sprintf("row %d beside the list", i), shown, whole)
		} else if strings.HasSuffix(strings.Join(strings.Fields(strings.Join(shown, " ")), " "), titleEllipsis) {
			t.Errorf("row %d beside the list ends in the dots and is not cut: %q", i, shown)
		}
	}
	if cutOnes == 0 {
		t.Fatalf("no explanation is cut at %dx%d; the check beside the list read nothing", besideFrom(), app.MinTerminalHeight)
	}

	// characters two cells wide at an odd and an even width: the row with
	// the dots fits its column and holds only whole characters
	d := s.display
	d.settings.notice = pathNotice{before: strings.Repeat(strings.Repeat("拒否", 7)+" ", 20)}
	for _, width := range []int{29, 30} {
		rows := d.settingsHelpShown(width, 2)
		last := rows[len(rows)-1]
		if !strings.HasSuffix(last, titleEllipsis) {
			t.Errorf("at width %d the cut row does not end in the dots: %q", width, last)
		}
		if w := cellsOf(last, d.cells); w > width {
			t.Errorf("at width %d the cut row is %d cells: %q", width, w, last)
		}
		if !utf8.ValidString(last) || strings.ContainsRune(last, utf8.RuneError) {
			t.Errorf("at width %d the cut row splits a character: %q", width, last)
		}
	}
}

// checkMarked checks that the rows the screen shows of a cut explanation
// end in the three dots, and that what is before them is the beginning of
// the whole explanation.
func checkMarked(t *testing.T, what string, shown, whole []string) {
	t.Helper()
	text := strings.Join(strings.Fields(strings.Join(shown, " ")), " ")
	all := strings.Join(strings.Fields(strings.Join(whole, " ")), " ")
	before, marked := strings.CutSuffix(text, titleEllipsis)
	if !marked {
		t.Errorf("%s: the explanation is cut and does not end in the dots: %q", what, text)
		return
	}
	if !strings.HasPrefix(all, before) || before == all {
		t.Errorf("%s: before the dots is %q, want the beginning of %q", what, before, all)
	}
}

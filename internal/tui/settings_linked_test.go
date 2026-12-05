package tui

import (
	"strings"
	"testing"

	cf "github.com/harleypig/termreader/internal/config"
)

// readerBookStyles saved from the screen over a file that writes both it
// and readerBoxes, in either order: the file says one thing, the next start
// runs with what the screen showed and reports nothing, and the screen
// opened again says the boxes come from the file, which they now do.
//
// Goes red if Save rewrites only the line of readerBookStyles: the
// readerBoxes line still says on, the next start shows boxes and reports
// the two lines disagreeing, and the row's "from the file" is false.
func TestSettingsSaveBookStylesKeepsBoxesInAgreement(t *testing.T) {
	for _, c := range []struct{ before, after string }{
		{"readerBookStyles = on\nreaderBoxes = on\n", "readerBookStyles = off\nreaderBoxes = off\n"},
		{"readerBoxes = on\nreaderBookStyles = on\n", "readerBoxes = off\nreaderBookStyles = off\n"},
	} {
		s := openBook(t, bookOptions{conf: c.before})
		s.press("s")
		s.selectSetting("readerBookStyles", "")
		s.press("Right", "Escape", "Enter")
		if got, _ := s.settingsFile(); got != c.after {
			t.Errorf("file after the save\n%q, want\n%q", got, c.after)
		}

		again, err := cf.InitConfigIn(s.conf.SettingsDir())
		if err != nil {
			t.Fatal(err)
		}
		if p := again.Problems(); len(p) != 0 {
			t.Errorf("%q: problems at the next start: %v", c.before, p)
		}
		if again.BookStyles.Boxes() || again.BookStyles.Looks() || !again.NoBoxes {
			t.Errorf("%q: the next start takes boxes %v, looks %v", c.before, again.BookStyles.Boxes(), again.BookStyles.Looks())
		}

		s.press("s")
		if got := strings.Join(strings.Fields(strings.Trim(s.settingLine("readerBoxes"), frameVertical)), " "); got != "readerBoxes off from the file" {
			t.Errorf("%q: after the save the row is %q", c.before, got)
		}
	}
}

// No settings file: one of readerBookStyles and readerBoxes changed for
// this run changes the other, whose row then says that it follows the one
// changed, and the screen says nothing of what the file says.
//
// Goes red if the row of the other reads its new value as a change made to
// the file: "the file now says on", where there is no file.
func TestSettingsLinkedRowSaysItFollows(t *testing.T) {
	for _, c := range []struct{ changed, other string }{
		{"readerBookStyles", "readerBoxes"},
		{"readerBoxes", "readerBookStyles"},
	} {
		s := openBook(t, bookOptions{})
		s.press("s")
		s.selectSetting(c.changed, "")
		s.press("Right", "Escape", "Right", "Enter")
		if _, ok := s.settingsFile(); ok {
			t.Fatal("This run wrote a file")
		}

		s.press("s")
		row := strings.Join(strings.Fields(strings.Trim(s.settingLine(c.other), frameVertical)), " ")
		if !strings.HasSuffix(row, "follows "+c.changed) || strings.Contains(row, "file") {
			t.Errorf("after %s changed for this run, the row %q", c.changed, row)
		}
		s.selectSetting(c.other, "")
		if screen := strings.Join(s.screen(), " "); strings.Contains(screen, "The settings file now says") {
			t.Errorf("the screen says what a file that is not there says:\n%s", strings.Join(s.screen(), "\n"))
		}
	}
}

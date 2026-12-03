package tui

import (
	"io/fs"
	"os"
	"strings"
	"testing"

	cf "github.com/harleypig/termreader/internal/config"
)

// A second visit to the settings screen after another running reader saved
// (#160): the rows show what this reader runs with, and say what the file
// says now where that differs.
//
// Goes red if a row shows the file's new value as this reader's, loses the
// word that the file says otherwise, gives that word to a value kept for
// this run or given with -o, or keeps it once the setting is changed here.
func TestSettingsSecondVisitAfterAnotherSave(t *testing.T) {
	s := openBook(t, bookOptions{conf: settingsConf, cols: 100, rows: 40})
	if err := s.conf.SetOption("readerPages=one"); err != nil {
		t.Fatal(err)
	}
	s.display = s.display.configured(s.conf)

	// justify kept for this run, then the file saved by another reader
	s.press("s")
	s.selectSetting("justify", "")
	s.press("Right", "Escape", "Right", "Enter")
	other := "## my notes\ntextColor = red\njustify = 0\nreaderMouse = select\nreaderPages = two\n"
	if err := os.WriteFile(s.conf.SettingsFile(), []byte(other), 0o644); err != nil {
		t.Fatal(err)
	}

	s.press("s")
	row := func(name string) string {
		return strings.Join(strings.Fields(strings.Trim(s.settingLine(name), frameVertical)), " ")
	}
	for name, want := range map[string]string{
		"textColor":   "white the file now says red",
		"readerMouse": "page the file now says select",
		"justify":     "on for this run",
		"readerPages": "one -o for this start",
		"backColor":   "default",
	} {
		if got := row(name); got != name+" "+want {
			t.Errorf("row %q, want %q", got, name+" "+want)
		}
	}

	s.selectSetting("textColor", "")
	help := strings.Join(s.display.settingsHelp(98), " ")
	if !strings.Contains(help, "The settings file now says red; this reader keeps white until its next start.") {
		t.Errorf("help of textColor:\n%s", help)
	}
	s.selectSetting("backColor", "")
	if help := strings.Join(s.display.settingsHelp(98), " "); strings.Contains(help, "now says") {
		t.Errorf("help of backColor:\n%s", help)
	}

	s.selectSetting("textColor", "")
	s.press("Right")
	if got := row("textColor"); got != "textColor default changed here" {
		t.Errorf("after a change: %q", got)
	}
	if help := strings.Join(s.display.settingsHelp(98), " "); strings.Contains(help, "now says") {
		t.Errorf("help after a change:\n%s", help)
	}
}

// A save that fails after another reader saved keeps the change for this
// run and leaves the screen open (#160): the row of the setting changed here
// then says it is for this run, and neither the row nor the help goes back
// to what the file said when the screen was opened, which the change has
// made beside the point - seen on a real screen as "the file now says
// black; this reader keeps black".
//
// Goes red if saveFailed keeps the word of the file that the screen worked
// out when it was opened for a setting it has just kept for this run, or
// drops it for a setting the screen did not change.
func TestSettingsFailedSaveAfterAnotherSave(t *testing.T) {
	s := openBook(t, bookOptions{conf: settingsConf, cols: 100, rows: 40})
	other := "## my notes\ntextColor = red\njustify = 0\nbackColor = blue\n"
	if err := os.WriteFile(s.conf.SettingsFile(), []byte(other), 0o644); err != nil {
		t.Fatal(err)
	}
	s.press("s")
	row := func(name string) string {
		return strings.Join(strings.Fields(strings.Trim(s.settingLine(name), frameVertical)), " ")
	}
	if got := row("textColor"); got != "textColor white the file now says red" {
		t.Fatalf("before the change: %q", got)
	}

	s.selectSetting("textColor", "")
	s.press("Right")
	writeErr := &cf.SettingsWriteError{Path: s.conf.SettingsFile(), Err: fs.ErrPermission}
	s.display = s.display.saveFailed(writeErr, false)

	// white is followed by default in the list of the colours
	if got := row("textColor"); got != "textColor default for this run" {
		t.Errorf("after the failed save: %q", got)
	}
	if help := strings.Join(s.display.settingsHelp(98), " "); strings.Contains(help, "now says") {
		t.Errorf("help after the failed save:\n%s", help)
	}
	if got := row("backColor"); got != "backColor default the file now says blue" {
		t.Errorf("backColor after the failed save: %q", got)
	}
}

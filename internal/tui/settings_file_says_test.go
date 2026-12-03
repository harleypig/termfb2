package tui

import (
	"os"
	"strings"
	"testing"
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

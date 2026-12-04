package tui

import (
	"io/fs"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/app"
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

// A line taken out of the settings file by hand since the start is told on
// a second visit as a line changed is (#160): the setting now has its
// default in the file, and the row and the explanation say that value.
//
// Goes red if fileSays compares only the settings the file still sets, as
// it did: the row of textColor then shows white with no note, as though
// white were the default.
func TestSettingsLineRemovedFromTheFile(t *testing.T) {
	s := openBook(t, bookOptions{conf: settingsConf, cols: 100, rows: 40})
	if err := os.WriteFile(s.conf.SettingsFile(), []byte("## my notes\njustify = 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.press("s")
	row := strings.Join(strings.Fields(strings.Trim(s.settingLine("textColor"), frameVertical)), " ")
	if row != "textColor white the file now says default" {
		t.Errorf("row %q, want it to say the file now says default", row)
	}
	s.selectSetting("textColor", "")
	help := strings.Join(s.display.settingsHelp(98), " ")
	if !strings.Contains(help, "The settings file now says default; this reader keeps white until its next start.") {
		t.Errorf("help of textColor:\n%s", help)
	}
	if row := strings.Join(strings.Fields(strings.Trim(s.settingLine("justify"), frameVertical)), " "); row != "justify off from the file" {
		t.Errorf("a line the file still has: %q", row)
	}
}

// The line is taken out in the other two ways a person does it by hand,
// and both are told as the line taken out is (#160): commented out, and
// the whole file removed - with no file the next start runs every setting
// at its default, so that is what the file says now.
//
// Goes red if fileSays compares only the settings the file still sets (as
// TestSettingsLineRemovedFromTheFile above), or if a missing file is read
// as a file that cannot be compared and so says nothing.
func TestSettingsLineRemovedEveryWay(t *testing.T) {
	for _, how := range []string{"commented out", "file removed"} {
		s := openBook(t, bookOptions{conf: settingsConf, cols: 100, rows: 40})
		var err error
		if how == "commented out" {
			err = os.WriteFile(s.conf.SettingsFile(), []byte("## my notes\n#textColor = white\njustify = 0\n"), 0o644)
		} else {
			err = os.Remove(s.conf.SettingsFile())
		}
		if err != nil {
			t.Fatal(err)
		}
		s.press("s")
		row := strings.Join(strings.Fields(strings.Trim(s.settingLine("textColor"), frameVertical)), " ")
		if row != "textColor white the file now says default" {
			t.Errorf("%s: row %q, want it to say the file now says default", how, row)
		}
	}
}

// A settings file that is there and cannot be read tells nothing about its
// lines on a second visit (#160): it still says what it said, so no row
// says "the file now says default". Two ways it cannot be read: a
// directory in its place, which no user can read as a file, and a file
// with no permissions, which the administrator and Windows can still read,
// so that case is skipped there.
//
// Goes red if an unreadable file is taken for an empty one - seen red with
// fileSays not asking whether the read failed: every row said "the file
// now says default".
func TestSettingsUnreadableFileTellsNothing(t *testing.T) {
	for _, how := range []string{"a directory", "no permissions"} {
		t.Run(how, func(t *testing.T) {
			s := openBook(t, bookOptions{conf: "textColor = white\nbackColor = black\n", cols: 80, rows: 24})
			path := s.conf.SettingsFile()
			if how == "a directory" {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(path, 0o755); err != nil {
					t.Fatal(err)
				}
			} else {
				if runtime.GOOS == "windows" || os.Geteuid() == 0 {
					t.Skip("file permissions do not stop this user reading")
				}
				if err := os.Chmod(path, 0); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { os.Chmod(path, 0o644) })
			}

			s.press("s")
			for _, name := range []string{"textColor", "backColor"} {
				if row := s.settingLine(name); strings.Contains(row, "now says") || strings.Contains(row, "file:") {
					t.Errorf("row %q tells what the file says, which could not be read", row)
				}
			}
			if len(s.display.settings.fileSays) > 0 {
				t.Errorf("the screen takes the file to say %v", s.display.settings.fileSays)
			}
		})
	}
}

// What the file says now is seen in a narrow terminal too (#160): the
// explanation says it before the setting's own help, so that it is among
// the rows shown when the help is cut, and the row says it in the short
// form "file: red" where the long one does not fit its column.
//
// Goes red if the sentence comes after the setting's help again, which at
// the smallest terminal with a notice above it cuts it off, or if the row
// cuts the long note to "the file now" where "file: red" fits.
func TestSettingsFileSaysInANarrowTerminal(t *testing.T) {
	other := "textColor = red\n"
	open := func(cols int) *shown {
		t.Helper()
		s := openBook(t, bookOptions{conf: settingsConf, cols: cols, rows: app.MinTerminalHeight})
		if err := os.WriteFile(s.conf.SettingsFile(), []byte(other), 0o644); err != nil {
			t.Fatal(err)
		}
		s.press("s")
		s.selectSetting("textColor", "")
		return s
	}

	s := open(app.MinTerminalWidth)
	s.display.settings.notice = pathNotice{before: "something went wrong with the settings, and this says so"}
	shown := strings.Join(strings.Fields(strings.Join(s.explanationRows(), " ")), " ")
	if !strings.Contains(shown, "The settings file now says red; this reader keeps white until its next start.") {
		t.Errorf("at the smallest terminal the explanation does not say what the file says:\n%s", shown)
	}

	shortFrom := 0
	for cols := app.MinTerminalWidth; cols <= 70; cols++ {
		s := open(cols)
		row := strings.Join(strings.Fields(strings.Trim(s.settingLine("textColor"), frameVertical)), " ")
		_, note, _ := strings.Cut(row, "white ")
		switch {
		case note == "the file now says red", note == "file: red":
			if shortFrom == 0 {
				shortFrom = cols
			}
		case shortFrom > 0:
			t.Errorf("at %d columns the row says %q, want what the file says whole", cols, note)
		}
	}
	if shortFrom == 0 || shortFrom > 48 {
		t.Errorf("the row says what the file says from %d columns, want 48 at most", shortFrom)
	}
}

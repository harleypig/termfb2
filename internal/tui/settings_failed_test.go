package tui

import (
	"errors"
	"io/fs"
	"strings"
	"testing"

	cf "github.com/harleypig/termreader/internal/config"
)

// The words of a save that went wrong follow what happened (#160): whether
// the file is changed, and whether the changes are kept for this run. Two of
// these paths cannot be reached through the screen today - a save that
// worked and a running program that would not take it, and changes the
// running program would not take after a write error - so the test calls
// saveFailed itself.
//
// Goes red if a notice says the file is not changed after a save that
// changed it, or says the changes are kept for this run where they are not.
func TestSettingsSaveFailedSaysWhatHappened(t *testing.T) {
	writeErr := &cf.SettingsWriteError{Path: "/conf/termreader.conf", Err: fs.ErrPermission}
	taken := []cf.Change{{Name: "justify", Value: "on"}}
	notTaken := []cf.Change{{Name: "noSuchSetting", Value: "on"}}

	for name, c := range map[string]struct {
		err     error
		saved   bool
		changes []cf.Change
		want    string
	}{
		"write error, kept": {
			writeErr, false, taken,
			"cannot save the settings to /conf/termreader.conf: permission denied; the file is not changed; the changes are kept for this run",
		},
		"write error, not kept": {
			writeErr, false, notTaken,
			"cannot save the settings to /conf/termreader.conf: permission denied; the file is not changed",
		},
		"refused before writing, kept": {
			errors.New("readerTopLine is set in a form the list cannot show"), false, taken,
			"readerTopLine is set in a form the list cannot show; the file is not changed; the changes are kept for this run",
		},
		"saved, not taken": {
			errors.New("noSuchSetting is not a setting"), true, notTaken,
			"noSuchSetting is not a setting; the file is saved",
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := settingsAt(t)
			s.display.settings.changes = c.changes
			d := s.display.saveFailed(c.err, c.saved)
			if got := d.settings.notice.text(); got != c.want {
				t.Errorf("the notice is\n%q, want\n%q", got, c.want)
			}
			if kept := len(d.settings.changes) == 0; kept != strings.HasSuffix(c.want, "for this run") {
				t.Errorf("the changes are kept: %v, but the notice is %q", kept, c.want)
			}
		})
	}
}

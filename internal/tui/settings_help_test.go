package tui

import (
	"slices"
	"strings"
	"testing"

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

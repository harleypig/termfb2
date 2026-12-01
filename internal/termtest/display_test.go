//go:build terminal

package termtest

import (
	"os"
	"testing"
)

// The program has two displays while its UI library is replaced (issue #19):
// the one it uses, drawn with clui, and the one that is written with Bubble
// Tea. The tests run against either, and are the same for both: the new
// display has to show what the old one shows.

// displayEnv chooses the display the program draws with: "tea" for the new
// one. It is the variable the program itself reads, and it is handed on to
// the program with the rest of the environment of the tests (sessionEnv):
//
//	TERMFB2_UI=tea go test -tags terminal ./internal/termtest
//	TERMFB2_UI=tea scripts/terminal-tests.sh both
const displayEnv = "TERMFB2_UI"

// onNewDisplay tells whether the tests run against the new display.
func onNewDisplay() bool {
	return os.Getenv(displayEnv) == "tea"
}

// oldDisplayOnly skips, on the new display, a test of something that only
// the old libraries do and that the new display does not copy: why says what
// the test asserts and what the new display does instead. Each of these is
// for the owner to decide when the old display is removed: whether the test
// goes, or is rewritten for what the program does then.
func oldDisplayOnly(t *testing.T, why string) {
	t.Helper()
	if onNewDisplay() {
		t.Skip("new display: " + why)
	}
}

// leftOutOnNewDisplay is oldDisplayOnly for a part of a test that is no test
// of its own: it tells whether the part is to be left out because the tests
// run against the new display, and logs that it is, and why. The rest of the
// test runs on both displays.
func leftOutOnNewDisplay(t *testing.T, part, why string) bool {
	t.Helper()
	if !onNewDisplay() {
		return false
	}
	t.Logf("new display: %q is left out: %s", part, why)
	return true
}

// noWindowCommands is why a test of the window commands of clui is not for
// the new display. clui gives every window keys of its own: Ctrl+S and
// Ctrl+P, each followed by arrows, change its size and its place, and Ctrl+W
// followed by Ctrl+C, Ctrl+H or Ctrl+M closes it, sends it behind the others
// or enlarges it. The first key of such a command waits for the next one,
// and Escape takes it back.
const noWindowCommands = "the new display has no window commands: Ctrl+S, Ctrl+P and Ctrl+W are keys without a meaning there, " +
	"nothing waits for a second key, and the Escape with which the test takes a command back closes what is on top"

// needsTextColourInBlankCells is oldDisplayOnly for the tests that read the
// text colour of the settings from every cell of the text, also from a cell
// in which no character is. The old display fills every cell it draws, so
// each has that colour. On the new display it depends on the terminal: in
// tmux such a cell has none, in the Windows console it has one, and these
// tests pass there.
func needsTextColourInBlankCells(t *testing.T) {
	t.Helper()
	if !onWindows {
		oldDisplayOnly(t, "the test asserts that the cells of the text in which no character is have the text colour of the settings. "+
			"Bubble Tea does not write spaces for a row of such cells but tells the terminal to erase them, and tmux keeps the "+
			"background colour of an erased cell and no text colour. Nothing that can be seen differs. That the display gives "+
			"every cell of the text both colours is tested without a terminal (TestReaderColours in internal/teaui)")
	}
}

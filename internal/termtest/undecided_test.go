//go:build terminal

package termtest

import "testing"

// The program was first drawn with other libraries (clui, on termbox-go),
// and these tests were written against that display. The display that took
// its place (issue #19) has to show what that one showed, and the tests
// hold it to that - but for a few that assert what only the old libraries
// did. What is to become of each of those is for the owner to decide, in
// issue #110: whether the test goes, or is written anew for what the
// program does now. Until then they stay where they are, as they were, and
// are skipped.

// undecidedIssue is the issue in which the owner decides about the tests
// that assert what only the old libraries did.
const undecidedIssue = "issue #110"

// undecided skips a test of something that only the old libraries did, which
// the display does not copy: why says what the test asserts and what the
// display does instead.
func undecided(t *testing.T, why string) {
	t.Helper()
	t.Skip(undecidedIssue + ": " + why)
}

// undecidedPart is undecided for a part of a test that is no test of its
// own: it logs that the part is left out, and why. The rest of the test
// runs.
func undecidedPart(t *testing.T, part, why string) {
	t.Helper()
	t.Logf("%s: %q is left out: %s", undecidedIssue, part, why)
}

// noWindowCommands is why a test of the window commands of clui is not for
// this display. clui gave every window keys of its own: Ctrl+S and Ctrl+P,
// each followed by arrows, changed its size and its place, and Ctrl+W
// followed by Ctrl+C, Ctrl+H or Ctrl+M closed it, sent it behind the others
// or enlarged it. The first key of such a command waited for the next one,
// and Escape took it back.
const noWindowCommands = "the display has no window commands: Ctrl+S, Ctrl+P and Ctrl+W are keys without a meaning, " +
	"nothing waits for a second key, and the Escape with which the test takes a command back closes what is on top"

// needsTextColourInBlankCells is undecided for the tests that read the text
// colour of the settings from every cell of the text, also from a cell in
// which no character is. The old display filled every cell it drew, so each
// had that colour. Now it depends on the terminal: in tmux such a cell has
// none, in the Windows console it has one, and these tests pass there.
func needsTextColourInBlankCells(t *testing.T) {
	t.Helper()
	if !onWindows {
		undecided(t, "the test asserts that the cells of the text in which no character is have the text colour of the settings. "+
			"Bubble Tea does not write spaces for a row of such cells but tells the terminal to erase them, and tmux keeps the "+
			"background colour of an erased cell and no text colour. Nothing that can be seen differs. That the display gives "+
			"every cell of the text both colours is tested without a terminal (TestReaderColours in internal/tui)")
	}
}

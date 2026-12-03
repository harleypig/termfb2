//go:build terminal

package termtest

import (
	"strings"
	"testing"
)

// A soft hyphen typed into a line the program draws (#160). The program
// counts it as no cell, as the text of a book leaves it out; tmux keeps it
// in a cell of its own, so where the program hands it to the terminal the
// row holds a stray cell and loses one of the frame's: seen on the title row
// of the library as "[Meta<soft hyphen>mor]" with one ═ fewer after it.
// Only a real terminal shows this: the program's own count of the row is
// right either way.
//
// Goes red if the filter of the library or the entry line of the search
// draws the soft hyphen (plain letting it through, as it did before #160):
// the screen tmux hands back then holds it. It does not look at which
// books the filter finds.
func TestSoftHyphenTypedLeavesNoStrayCell(t *testing.T) {
	shy := string(rune(0xad))

	// noStrayCell checks every row: no soft hyphen in it, as wide as the
	// window, and ending in the frame.
	noStrayCell := func(t *testing.T, screen []string) {
		t.Helper()
		for i, line := range screen {
			if strings.Contains(line, shy) {
				t.Errorf("row %d holds a soft hyphen in a cell: %q", i, line)
			}
			if w := cellWidth(line); w != 80 {
				t.Errorf("row %d is %d cells wide, want 80: %q", i, w, line)
			}
			if !strings.HasSuffix(line, "║") && !strings.HasSuffix(line, "╗") && !strings.HasSuffix(line, "╝") {
				t.Errorf("row %d does not end in the frame: %q", i, line)
			}
		}
	}

	t.Run("filter of the library", func(t *testing.T) {
		_, s := startStandardLibrary(t, Options{})
		s.Type("l" + shy + "e")
		noStrayCell(t, s.waitFor("the filter in the title", func(screen []string) bool {
			return strings.Contains(screen[0], "[l") && strings.Contains(screen[0], "e]")
		}))
	})

	t.Run("entry line of the search", func(t *testing.T) {
		_, s := startStandardLibrary(t, Options{})
		s.Press("Escape")
		s.WaitTitle(libraryFoundationTitle)
		s.Press("/")
		s.Type("fo" + shy + "und")
		noStrayCell(t, s.waitFor("the entry line", func(screen []string) bool {
			return strings.Contains(screen[len(screen)-1], "und")
		}))
	})
}

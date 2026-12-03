package tui

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// wrapUnits measures by cells of the terminal (#160): a row of two-cell
// characters is never wider than its width, and a word cut into pieces is
// never cut inside a character.
//
// Goes red if wrapUnits counts characters in the place of cells, or cuts a
// two-cell character in two.
func TestWrapUnitsByCells(t *testing.T) {
	for _, c := range []struct {
		units []string
		width int
		want  []string
	}{
		{[]string{"桌上的灯", "光很暗"}, 10, []string{"桌上的灯", "光很暗"}},
		{[]string{"ab", "桌上"}, 7, []string{"ab 桌上"}},
		{[]string{"桌上的灯光很暗"}, 5, []string{"桌上", "的灯", "光很", "暗"}},
		{[]string{"a桌"}, 1, []string{"a", "桌"}},
	} {
		got := wrapUnits(c.units, c.width, ansi.GraphemeWidth)
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("%q in %d cells: %q, want %q", c.units, c.width, got, c.want)
		}
		for _, row := range got {
			if !utf8.ValidString(row) {
				t.Errorf("%q in %d cells: a character is cut in %q", c.units, c.width, row)
			}
		}
	}
}

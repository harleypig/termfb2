package tui

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
	"github.com/harleypig/termreader/internal/app"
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

// The version at the end of the help, as long as a build from a clone
// makes it, in the narrowest terminal (#160): no row is wider than the
// window, every word but the long version is whole, and the version is
// broken after a hyphen, not inside a number.
//
// Goes red if helpText takes the version from anywhere but its argument,
// a row is wider than the window, or the version is cut where it has no
// hyphen.
func TestHelpWithALongVersion(t *testing.T) {
	const version = "termreader v0.9.1-0.20261203155633-9a9256455481 (9a92564, 2026-12-03, modified)"
	// the frame and the empty columns inside it take four columns
	width := app.MinTerminalWidth - 4
	rows := helpText("Reader", app.KeysOf(app.ViewReader), version, width, ansi.GraphemeWidth)
	at := slices.IndexFunc(rows, func(row string) bool { return strings.HasPrefix(row, "termreader") })
	if at < 0 {
		t.Fatalf("no row of the version:\n%s", strings.Join(rows, "\n"))
	}
	want := []string{"termreader v0.9.1-", "0.20261203155633-", "9a9256455481 (9a92564,", "2026-12-03, modified)"}
	if got := rows[at:]; !slices.Equal(got, want) {
		t.Errorf("the version in %d cells is\n%q\nwant\n%q", width, got, want)
	}
	for _, row := range rows {
		if cellsOf(row, ansi.GraphemeWidth) > width {
			t.Errorf("the row %q is wider than %d cells", row, width)
		}
	}
}

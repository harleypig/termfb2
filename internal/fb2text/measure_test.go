package fb2text

import (
	"strings"
	"testing"

	"github.com/clipperhouse/displaywidth"
)

// A character takes the cells a terminal gives it, and is never split from
// what belongs to it.
func TestCells(t *testing.T) {
	tests := []struct {
		name        string
		text        string
		size, cells int
		total       int
	}{
		{"nothing", "", 0, 0, 0},
		{"Latin", "abc", 1, 1, 3},
		{"Cyrillic, two bytes a letter", "ёжик", 2, 1, 4},
		{"Chinese, two cells a character", "中文", 3, 2, 4},
		{"a combining mark belongs to its letter", "éte", 3, 1, 3},
		{"an emoji of several characters is one", "\U0001F469\u200d\U0001F4BB!", 11, 2, 3},
		{"a flag is two characters and one emoji", "\U0001F1FA\U0001F1E6", 8, 2, 2},
		{"a control character is drawn as a space", "\x01a", 1, 1, 2},
		{"CR LF is one character of two spaces", "\r\nx", 2, 2, 3},
		{"delete is a control character", "\x7fa", 1, 1, 2},
		{"a no-break space is one cell", " a", 2, 1, 2},
		{"a colour tag is text", "<c:red>", 1, 1, 7},
		{"ASCII before a combining mark is not counted alone", "äb", 3, 1, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			size, cells := TerminalCells(tt.text)
			if size != tt.size || cells != tt.cells {
				t.Errorf("TerminalCells(%q) = %d bytes, %d cells; want %d, %d", tt.text, size, cells, tt.size, tt.cells)
			}
			if got := cellsOf(tt.text, TerminalCells); got != tt.total {
				t.Errorf("cellsOf(%q) = %d, want %d", tt.text, got, tt.total)
			}
		})
	}
}

// RUNEWIDTH_EASTASIAN is read as the display's library reads it.
func TestAmbiguousIsWide(t *testing.T) {
	for value, want := range map[string]bool{
		"1": true, "t": true, "T": true, "true": true, "TRUE": true, "True": true,
		"": false, "0": false, "false": false, "yes": false, "2": false, " 1": false,
	} {
		if got := ambiguousIsWide(value); got != want {
			t.Errorf("ambiguousIsWide(%q) = %v, want %v", value, got, want)
		}
	}
}

// Where RUNEWIDTH_EASTASIAN is on, a character of ambiguous width takes two
// cells, and nothing else changes.
func TestCellsOfAmbiguousCharacters(t *testing.T) {
	wide := displaywidth.Options{EastAsianWidth: true}
	tests := []struct {
		text    string
		off, on int
	}{
		{"abc", 3, 3},
		{"ёжик", 4, 8},
		{"±°", 2, 4},
		{"中文", 4, 4},
		{"\x01a", 2, 2},
		{"e\u0301", 1, 1},
	}
	for _, tt := range tests {
		for _, c := range []struct {
			options displaywidth.Options
			want    int
		}{{displaywidth.Options{}, tt.off}, {wide, tt.on}} {
			got := cellsOf(tt.text, func(text string) (int, int) { return measureWith(c.options, text) })
			if got != c.want {
				t.Errorf("%q with EastAsianWidth %v: %d cells, want %d", tt.text, c.options.EastAsianWidth, got, c.want)
			}
		}
	}
}

// The formatter counts with the same widths: where a Cyrillic letter takes
// two cells, no row is wider than the width in those cells either.
func TestFormatBookWithAmbiguousCharactersWide(t *testing.T) {
	saved := cellOptions
	cellOptions = displaywidth.Options{EastAsianWidth: true}
	t.Cleanup(func() { cellOptions = saved })

	text := strings.Repeat("Мой дядя самых честных правил, когда не в шутку занемог. ", 4)
	for _, justify := range []bool{false, true} {
		rows, err := FormatBook([]Line{{Kind: Paragraph, Text: text}}, 40, justify)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			if w := cellOptions.String(row); w > 40 {
				t.Errorf("justify %v: the row %q is %d cells, wider than 40", justify, row, w)
			}
		}
	}
}

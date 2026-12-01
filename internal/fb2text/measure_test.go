package fb2text

import "testing"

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
			size, cells := terminalCells(tt.text)
			if size != tt.size || cells != tt.cells {
				t.Errorf("terminalCells(%q) = %d bytes, %d cells; want %d, %d", tt.text, size, cells, tt.size, tt.cells)
			}
			if got := cellsOf(tt.text, terminalCells); got != tt.total {
				t.Errorf("cellsOf(%q) = %d, want %d", tt.text, got, tt.total)
			}
		})
	}
}

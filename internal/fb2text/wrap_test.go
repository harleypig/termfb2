package fb2text

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

// wrapped returns the rows wrap makes of text, as text.
func wrapped(text string, first, rest int) []string {
	var out []string
	for _, sp := range wrap(text, first, rest, terminalCells) {
		out = append(out, text[sp.Start:sp.End])
	}
	return out
}

func TestWrap(t *testing.T) {
	tests := []struct {
		name        string
		text        string
		first, rest int
		want        []string
	}{
		{"fits", "a b c", 5, 5, []string{"a b c"}},
		{"the space that joins a word counts", "abcd efgh", 9, 9, []string{"abcd efgh"}},
		{"one cell short for the joining space", "abcd efgh", 8, 8, []string{"abcd", "efgh"}},
		{"a row uses its last cell", "ab cd ef", 5, 5, []string{"ab cd", "ef"}},
		{"a narrower first row", "ab cd ef gh", 3, 5, []string{"ab", "cd ef", "gh"}},
		{"a long first word is cut in the first row", "abcdefgh ij", 3, 5, []string{"abc", "defgh", "ij"}},
		{"a long word begins a row of its own", "ab cdefghijk", 5, 5, []string{"ab", "cdefg", "hijk"}},
		{"the rest of a cut word takes the next word", "abcdefg h", 5, 5, []string{"abcde", "fg h"}},
		{"spaces at the ends are in no row", "  ab  cd  ", 3, 3, []string{"ab", "cd"}},
		{"spaces inside a row stay as they are", "ab  cd", 6, 6, []string{"ab  cd"}},
		{"nothing", "", 5, 5, nil},
		{"only spaces", "   ", 5, 5, nil},
		{"wide characters take two cells", "中文 中文", 4, 4, []string{"中文", "中文"}},
		{"text without spaces is cut where the row is full", "中文中文中文", 4, 4, []string{"中文", "中文", "中文"}},
		{"a wide character does not go into the last cell", "a中文中", 4, 4, []string{"a中", "文中"}},
		{"a combining mark stays with its letter", "ééé", 2, 2, []string{"éé", "é"}},
		{"a no-break space is no place to break", "ab cd ef", 5, 5, []string{"ab cd", "ef"}},
		{"a character wider than the room has a row of its own", "中a", 1, 1, []string{"中", "a"}},
		{"a word that is one wide character wider than the room", "ab 中", 2, 1, []string{"ab", "中"}},
		{"a word of one character wider than the room alone", "中", 1, 1, []string{"中"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := wrapped(tt.text, tt.first, tt.rest)
			if strings.Join(got, "|") != strings.Join(tt.want, "|") || len(got) != len(tt.want) {
				t.Errorf("wrap(%q, %d, %d) = %q, want %q", tt.text, tt.first, tt.rest, got, tt.want)
			}
		})
	}
}

// For any text and room, wrap gives rows that are in the text in its order,
// with nothing but spaces between them and nothing but spaces before and
// after them; no row is empty or wider than its room or begins or ends with
// a space; and a row ends between two characters, never inside one.
func TestWrapProperties(t *testing.T) {
	pieces := []string{"a", "bc", "я", "中", "é", "\U0001F469\u200d\U0001F4BB", " ", " ", "  ", " ", "\x01", "<c:red>"}
	rng := rand.New(rand.NewPCG(49, 118))

	for run := 0; run < 3000; run++ {
		var b strings.Builder
		for n := rng.IntN(40); n > 0; n-- {
			b.WriteString(pieces[rng.IntN(len(pieces))])
		}
		text := b.String()
		first, rest := 2+rng.IntN(15), 2+rng.IntN(15)

		t.Run(fmt.Sprintf("%d", run), func(t *testing.T) {
			checkWrap(t, text, first, rest, wrap(text, first, rest, terminalCells))
		})
	}
}

func checkWrap(t *testing.T, text string, first, rest int, spans []Span) {
	t.Helper()
	at := 0
	for k, sp := range spans {
		room := rest
		if k == 0 {
			room = first
		}
		row := text[sp.Start:sp.End]
		if sp.Start < at || sp.End <= sp.Start {
			t.Fatalf("wrap(%q, %d, %d): row %d is %v after %d", text, first, rest, k, sp, at)
		}
		if strings.Trim(text[at:sp.Start], " ") != "" {
			t.Fatalf("wrap(%q, %d, %d): %q is left out before row %d", text, first, rest, text[at:sp.Start], k)
		}
		if strings.HasPrefix(row, " ") || strings.HasSuffix(row, " ") {
			t.Fatalf("wrap(%q, %d, %d): row %d is %q", text, first, rest, k, row)
		}
		if w := cellsOf(row, terminalCells); w > room {
			t.Fatalf("wrap(%q, %d, %d): row %d %q takes %d cells, room %d", text, first, rest, k, row, w, room)
		}
		// the row ends where a character of its word ends
		wordStart := strings.LastIndexByte(text[:sp.End], ' ') + 1
		end := wordStart
		for end < sp.End {
			size, _ := terminalCells(text[end : strings.IndexByte(text[end:]+" ", ' ')+end])
			end += size
		}
		if end != sp.End {
			t.Fatalf("wrap(%q, %d, %d): row %d %q ends inside a character", text, first, rest, k, row)
		}
		at = sp.End
	}
	if strings.Trim(text[at:], " ") != "" {
		t.Fatalf("wrap(%q, %d, %d): %q at the end is left out", text, first, rest, text[at:])
	}
}

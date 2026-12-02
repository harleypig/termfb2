//go:build terminal

package termtest

import (
	"fmt"
	"strings"
	"testing"
)

// The greatest width of a page (readerMaxWidth, issue #163).
//
// What the tests found: with the setting at 80 a 200-column terminal shows
// one page of 80 columns in the middle of the window, or two pages of 80
// centred together with four columns between them; a resize to 100 columns
// and back keeps the same text at the top.

// capRows returns what the rows of the text must be where the pages begin
// in text columns lefts (from 0) and lines are the lines of the book from
// line top, each page taking rows of them.
func capRows(lines []string, top, rows int, lefts ...int) []string {
	want := make([]string, rows)
	for i := range rows {
		var row strings.Builder
		for page, left := range lefts {
			line := top + page*rows + i
			if line >= len(lines) {
				continue
			}
			text := strings.TrimRight(lines[line], " ")
			if text == "" {
				continue
			}
			row.WriteString(strings.Repeat(" ", left-len([]rune(row.String()))))
			row.WriteString(text)
		}
		want[i] = row.String()
	}
	return want
}

// The issue's done-condition, through the program in a terminal: the long
// sample at 200x24 with readerMaxWidth=80, with one page (text columns
// 59-138 of 198) and with two (17-96 and 101-180); a resize to 100 shows
// one page of 80 in 98 (from column 9) with the same line at the top, and
// back at 200 the two pages again. The place is saved as the line at the
// top of the book formatted for 80.
//
// Goes red if the setting is not read from -o, if the pages are not centred
// or not 80 wide, or if a resize moves the text.
func TestReaderMaxWidth(t *testing.T) {
	dir := t.TempDir()
	book := Book(t, dir, "reader-long.fb2")
	_, lines := readerFormat(t, book, 80, false)

	check := func(s *Session, cols, top, rows int, lefts ...int) {
		t.Helper()
		screen := s.waitFrame(fmt.Sprintf("[%d/%d]", top+1, len(lines)), cols, 24)
		got, want := textOf(screen), capRows(lines, top, rows, lefts...)
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("at %d columns, line %d: row %d = %q, want %q", cols, top, i, got[i], want[i])
			}
		}
	}

	s := Start(t, Options{Cols: 200, Rows: 24, Dir: dir}, "-o", "readerPages=one", "-o", "readerMaxWidth=80", book)
	check(s, 200, 0, 22, 59)
	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}

	s = Start(t, Options{Cols: 200, Rows: 24, Dir: dir}, "-o", "readerMaxWidth=80", book)
	check(s, 200, 0, 22, 17, 101)
	s.Press("PageDown")
	check(s, 200, 43, 22, 17, 101)

	s.Resize(100, 24)
	check(s, 100, 43, 22, 9)
	s.Resize(200, 24)
	check(s, 200, 43, 22, 17, 101)

	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if gotBook, line, total := s.LastFile(); gotBook != book || line != 43 || total != len(lines) {
		t.Errorf("last file = %q %d/%d, want %q 43/%d", gotBook, line, total, book, len(lines))
	}
}

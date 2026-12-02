//go:build terminal

package termtest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/app"
	"github.com/harleypig/termreader/internal/fb2text"
)

// Two pages side by side in a wide terminal (issue #121).
//
// What the tests found: from a text of 160 columns on the reader shows two
// pages, the text running down the left one and on at the top of the right
// one, with four empty columns between them; a page key moves by both
// pages, and a resize across the width changes one page to two and back
// with the same text at the top of the left page.

// pagesAt returns the rows of the two pages of a terminal cols wide, from
// its text rows: the columns of each page, without spaces at the end.
func pagesAt(text []string, cols int) (left, right []string) {
	pageWidth := (cols - 2 - app.PageGap) / 2
	for _, row := range text {
		runes := []rune(row)
		part := func(from int) string {
			from, to := min(from, len(runes)), min(from+pageWidth, len(runes))
			return strings.TrimRight(string(runes[from:to]), " ")
		}
		left = append(left, part(0))
		right = append(right, part(pageWidth+app.PageGap))
	}
	return left, right
}

// The long sample at 200x24: two pages of 22 rows, the right going on from
// the left; Page Down moves by 43 lines; a resize to 100 columns shows one
// page with the same line at the top, and back at 200 two again.
func TestReaderTwoPages(t *testing.T) {
	dir := t.TempDir()
	book := Book(t, dir, "reader-long.fb2")
	_, lines := readerFormat(t, book, (200-2-app.PageGap)/2, false)
	s := Start(t, Options{Cols: 200, Rows: 24, Dir: dir}, book)

	check := func(top int) {
		t.Helper()
		screen := s.waitFrame(fmt.Sprintf("[%d/%d]", top+1, len(lines)), 200, 24)
		left, right := pagesAt(textOf(screen), 200)
		for i := range left {
			if want := strings.TrimRight(lines[top+i], " "); left[i] != want {
				t.Errorf("at line %d: row %d of the left page = %q, want %q", top, i, left[i], want)
			}
			if want := strings.TrimRight(lines[top+22+i], " "); right[i] != want {
				t.Errorf("at line %d: row %d of the right page = %q, want %q", top, i, right[i], want)
			}
		}
	}
	check(0)

	s.Press("PageDown")
	check(43)
	s.Press("Down")
	check(44)

	s.Resize(100, 24)
	screen := s.waitFrame(fmt.Sprintf("[%d/%d]", 45, longSampleLines), 100, 24)
	if got, want := textOf(screen)[0], strings.TrimRight(lines[44], " "); got != want {
		t.Errorf("at 100 columns the first row is %q, want %q", got, want)
	}

	s.Resize(200, 24)
	check(44)

	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if gotBook, line, total := s.LastFile(); gotBook != book || line != 44 || total != longSampleLines {
		t.Errorf("last file = %q %d/%d, want %q 44/%d", gotBook, line, total, book, longSampleLines)
	}
}

// A book read with two pages opens at the same text with one, a line in the
// middle of a paragraph as well (#118).
func TestReaderTwoPagesThenOne(t *testing.T) {
	dir := t.TempDir()
	book := Book(t, dir, "english.fb2")
	_, parsed, err := fb2text.ParseBook(book, true)
	if err != nil {
		t.Fatal(err)
	}
	wide, err := fb2text.FormatRows(parsed, (200-2-app.PageGap)/2, false)
	if err != nil {
		t.Fatal(err)
	}
	line := 0
	for i := 5; i < len(wide); i++ {
		if wide[i].Offset > 0 {
			line = i
			break
		}
	}
	if line == 0 {
		t.Fatal("the sample book has no line in the middle of a paragraph")
	}

	s := Start(t, Options{Cols: 200, Rows: 24, Dir: dir}, book)
	s.waitFrame(fmt.Sprintf("[1/%d]", len(wide)), 200, 24)
	for range line {
		s.Press("Down")
	}
	s.waitFrame(fmt.Sprintf("[%d/%d]", line+1, len(wide)), 200, 24)
	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}

	narrow, err := fb2text.FormatRows(parsed, 78, false)
	if err != nil {
		t.Fatal(err)
	}
	top := fb2text.RowOf(narrow, wide[line].Line, wide[line].Offset)
	again := Start(t, Options{Dir: s.Dir, ConfDir: s.ConfDir}, book)
	screen := again.waitFrame(fmt.Sprintf("[%d/%d]", top+1, len(narrow)), 80, 24)
	if got, want := textOf(screen)[0], cut(narrow[top].Text, 78); got != want {
		t.Errorf("with one page the first row is %q, want %q", got, want)
	}
	if code := again.Quit(); code != 0 {
		t.Errorf("exit code of the second run = %d, want 0", code)
	}
}

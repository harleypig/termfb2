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
// middle of a paragraph as well (#118). The terminal is as low as the
// program runs in, 17 rows, so that the sample scrolls on two pages: at 24
// rows it fits them and does not scroll at all (#227).
func TestReaderTwoPagesThenOne(t *testing.T) {
	const rows = app.MinTerminalHeight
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
	if last := lastPosition(len(wide), rows-2, 2, defaultEndSpace); line > last {
		t.Fatalf("the first line in the middle of a paragraph is %d, past the last position %d", line, last)
	}

	s := Start(t, Options{Cols: 200, Rows: rows, Dir: dir}, book)
	s.waitFrame(fmt.Sprintf("[1/%d]", len(wide)), 200, rows)
	for range line {
		s.Press("Down")
	}
	s.waitFrame(fmt.Sprintf("[%d/%d]", line+1, len(wide)), 200, rows)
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

// A very large terminal with the default setting: 300x80 shows two pages
// of 147 columns and 78 rows. TestVeryLargeTerminal starts with
// readerPages=one, as its subject is the text of one page across the whole
// width; this one keeps for the default what that test checks beside it:
// nothing of the title line is cut, the whole of a short book is on the
// screen (100% from the start, and a page key does not scroll it, #227),
// the library over the reader reaches the last column, and the reader is
// two pages again after it.
//
// Goes red if the default in a terminal this large is one page (the book
// is then 26 lines formatted for 298, not 27 for 147), or if the library or
// the frame does not fit the terminal over two pages. The sample fits one
// page of 78 rows, so the title would say 100% with one page counted as
// well: TestReaderTwoPages and the unit tests pin the rows of both.
func TestVeryLargeTerminalTwoPages(t *testing.T) {
	const cols, rows = 300, 80
	const pageWidth, pageRows = (cols - 2 - app.PageGap) / 2, rows - 2
	dir := t.TempDir()
	book := Book(t, dir, "english.fb2")
	_, lines := readerFormat(t, book, pageWidth, false)
	if len(lines) > 2*pageRows {
		t.Fatalf("the sample has %d lines at %d, more than two pages of %d", len(lines), pageWidth, pageRows)
	}
	s := Start(t, Options{Dir: dir, Cols: cols, Rows: rows}, book)

	screen := s.waitFrame(positionIn(0, len(lines), 2*pageRows)+" J.Doe - The Golden Sample", cols, rows)
	left, right := pagesAt(textOf(screen), cols)
	for i := range pageRows {
		want := ""
		if i < len(lines) {
			want = strings.TrimRight(lines[i], " ")
		}
		if left[i] != want && !strings.Contains(left[i], endMarker) {
			t.Errorf("row %d of the left page = %q, want %q", i, left[i], want)
		}
		want = ""
		if pageRows+i < len(lines) {
			want = strings.TrimRight(lines[pageRows+i], " ")
		}
		if right[i] != want && !strings.Contains(right[i], endMarker) {
			t.Errorf("row %d of the right page = %q, want %q", i, right[i], want)
		}
	}

	// The library is opened after the page key: once it is on the screen,
	// the page key was handled, and moved nothing.
	s.Press("PageDown", "F2")
	screen = s.waitFrame("Book list []", cols, rows)
	if !strings.Contains(screen[1], "│FilePath") {
		t.Errorf("the last column of the library is not on the screen: %q", strings.TrimRight(screen[1], " ║▲"))
	}
	s.Press("Escape")
	screen = s.waitFrame(fmt.Sprintf("[100%%] [1/%d]", len(lines)), cols, rows)
	if left, _ := pagesAt(textOf(screen), cols); left[0] != strings.TrimRight(lines[0], " ") {
		t.Errorf("after the library the left page begins with %q, want the first line %q", left[0], lines[0])
	}

	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if _, line, total := s.LastFile(); line != 0 || total != len(lines) {
		t.Errorf("last file = line %d of %d, want 0 of %d", line, total, len(lines))
	}
}

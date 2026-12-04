package tui

import (
	"fmt"
	"strings"
	"testing"
)

// Where the marker of the end goes with two pages (issue #121), at the
// boundaries of the two rules markerRow adds to the one-page rule: a book
// that ends on the left page keeps the marker on that page, in its last row
// where five empty rows do not fit below the last line; and a left page
// whose last row is the end of the book leaves the marker to the right one.
//
// These pin the rows TestTwoPagesEndOnTheLeftPage does not reach: it ends
// the book in rows 10 and 18 of the left page only, so a clamp that starts
// one row early or late (`< pageRows-2`, `<= pageRows-1`) still passes it.

// markerAt returns the page and the row of it that show the marker of the
// end, or -1, -1 where neither does; it fails the test if there are two.
func (s *shown) markerAt() (page, row int) {
	s.t.Helper()
	page, row = -1, -1
	for p := range 2 {
		for r, text := range s.pageText(p) {
			if !strings.Contains(text, endMarker) {
				continue
			}
			if page >= 0 {
				s.t.Fatalf("the marker of the end is shown twice: page %d row %d and page %d row %d", page, row, p, r)
			}
			page, row = p, r
		}
	}
	return page, row
}

// shortParagraphs returns n paragraphs of one line each at any width, for
// a book that ends where a test needs it to from its first line.
func shortParagraphs(n int) []string {
	var paragraphs []string
	for i := range n {
		paragraphs = append(paragraphs, fmt.Sprintf("Paragraph %02d of the short book.", i+1))
	}
	return paragraphs
}

// The last line of a book in each of the last rows of the left page:
// rowsLeft empty rows below it on that page. Six fit the five empty rows and
// the marker; five, four and one do not, and the marker is clamped to the
// left page's last row; with none left the marker goes on the right page,
// endMarkerGap empty rows down, as the one-page rule would put it. The books
// are as long as that, from the top: a long book stops at its last position
// (issue #227) before its end reaches the left page.
//
// Goes red if the clamp is dropped (5 and 4 put the marker on the right
// page), starts a row late (`< pageRows-2`: 1 puts it in row 4 of the right
// page), or reaches the left page's last row (`<= pageRows-1`: 0 shows no
// marker anywhere, since that row is a line of the book).
func TestTwoPagesMarkerNearTheBottomOfTheLeftPage(t *testing.T) {
	last := wideRowsOfText - 1
	tests := []struct {
		rowsLeft  int
		page, row int
	}{
		{6, 0, last},
		{5, 0, last},
		{4, 0, last},
		{1, 0, last},
		{0, 1, endMarkerGap},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%d rows left", tt.rowsLeft), func(t *testing.T) {
			lastRow := last - tt.rowsLeft
			s := openBook(t, bookOptions{cols: wideCols, rows: wideRows, paragraphs: shortParagraphs(lastRow + 1)})
			s.wantPages(0)

			if got, want := s.pageText(0)[lastRow], strings.TrimRight(s.session.BookLine(lastRow), " "); got != want {
				t.Fatalf("row %d of the left page = %q, want the last line %q", lastRow, got, want)
			}
			if page, row := s.markerAt(); page != tt.page || row != tt.row {
				t.Errorf("the marker is in page %d row %d, want page %d row %d", page, row, tt.page, tt.row)
			}
			if tt.page == 0 {
				if got := strings.Join(s.pageText(1), ""); got != "" {
					t.Errorf("the right page shows %q, want nothing", got)
				}
			}
			if !strings.HasPrefix(s.title(), "[100%]") {
				t.Errorf("title = %q, want 100%%", s.title())
			}
		})
	}
}

// Books no longer than the two pages, opened at their first line: one that
// ends on the left page, one that ends in its last row, and one that ends in
// the last row of the right page. Each is all on the screen, so the title
// says 100% from the start; the marker follows the rules above, and for the
// book that fills both pages it is below the screen until End, which moves
// the text up to show it on the right page, readerEndSpace (10%, two rows)
// above its last row (issue #227).
//
// Goes red if a short book's marker leaves the left page, if a book ending
// in the left page's last row loses its marker, or if End with two pages
// works out the last screen from one page's rows (lastPageTop with
// textRows: End would move to line 28, and the marker would be off).
func TestTwoPagesShortBooks(t *testing.T) {
	space := spaceRows(wideRowsOfText, 10)
	last := wideRowsOfText - 1 - space
	tests := []struct {
		name      string
		lines     int
		page, row int
		endTop    int
	}{
		{"shorter than a page", 5, 0, 4 + endMarkerGap + 1, 0},
		{"ends in the last row of the left page", wideRowsOfText, 1, endMarkerGap, 0},
		{"ends in the last row of the right page", 2 * wideRowsOfText, -1, -1, endMarkerGap + 1 + space},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := openBook(t, bookOptions{cols: wideCols, rows: wideRows, paragraphs: shortParagraphs(tt.lines)})
			if s.display.book.lines != tt.lines {
				t.Fatalf("the book has %d lines, want %d", s.display.book.lines, tt.lines)
			}
			s.wantPages(0)
			if page, row := s.markerAt(); page != tt.page || row != tt.row {
				t.Errorf("the marker is in page %d row %d, want page %d row %d", page, row, tt.page, tt.row)
			}
			if !strings.HasPrefix(s.title(), "[100%]") {
				t.Errorf("title = %q, want 100%%", s.title())
			}

			s.press("End")
			s.wantPages(tt.endTop)
			if tt.endTop > 0 {
				if page, row := s.markerAt(); page != 1 || row != last {
					t.Errorf("after End the marker is in page %d row %d, want page 1 row %d", page, row, last)
				}
			}
		})
	}
}

// An odd width of text: 199 characters in a terminal of 201 columns. The
// pages are 97 wide each with the four columns of the gap between them, and
// the one column left over is right of the right page, so the gap is four
// columns at every width (issue #121). The text at 199 is the same however
// that width was reached: opened there, resized to it from a wider terminal
// (where the book is formatted again, 197 to 97: one line a paragraph to
// two), and from a narrower one (where both are 97 and it is not). The book
// is formatted at 197 first so that a place worked out by proportion rather
// than from the paragraph and offset goes red; at 98 the line count is the
// same as at 97 and would not tell.
//
// The columns are counted here rather than read from pageLeft, as the
// helpers of reader_pages_test.go do, so a layout that gives the spare
// column to the gap, or puts it left of the left page, goes red. Justified
// text fills each page to its last column, which is what makes the spare
// column visible at all.
func TestTwoPagesOddWidth(t *testing.T) {
	const cols = 201
	paragraph := "The quick brown fox jumps over the lazy dog, and then keeps running through the forest until the paragraph is long enough to need wrapping at any sensible terminal width, wide or narrow."
	var paragraphs []string
	for range 40 {
		paragraphs = append(paragraphs, paragraph)
	}
	s := openBook(t, bookOptions{cols: cols, rows: wideRows, conf: "justify = 1\n", paragraphs: paragraphs})
	if s.display.book.pages != 2 || s.display.book.pageWidth != 97 {
		t.Fatalf("at %d columns: %d pages of %d, want 2 of 97", cols, s.display.book.pages, s.display.book.pageWidth)
	}
	s.checkFrame(cols, wideRows)

	// columns of the text, from 0: left page 0-96, gap 97-100, right page
	// 101-197, spare 198
	leftEnd, rightBegin, rightEnd := false, false, false
	for i, row := range s.text() {
		runes := []rune(row)
		if len(runes) > 198 {
			t.Errorf("row %d has text in the spare column 198: %q", i, row)
		}
		if len(runes) > 97 && strings.TrimSpace(string(runes[97:min(101, len(runes))])) != "" {
			t.Errorf("row %d has text in the gap, columns 97-100: %q", i, row)
		}
		leftEnd = leftEnd || len(runes) > 96 && runes[96] != ' '
		rightBegin = rightBegin || len(runes) > 101 && runes[101] != ' '
		rightEnd = rightEnd || len(runes) > 197 && runes[197] != ' '
	}
	if !leftEnd || !rightBegin || !rightEnd {
		t.Errorf("no row reaches column 96 (%v), begins the right page in 101 (%v) or reaches 197 (%v)", leftEnd, rightBegin, rightEnd)
	}

	s.press("Down", "Down", "Down", "Down", "Down")
	want := s.text()
	for _, other := range []int{cols + 200, cols - 1} {
		s.resize(other, wideRows)
		s.resize(cols, wideRows)
		if got := s.text(); strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("at %d columns again after %d the text is not what it was:\n%s\nwant:\n%s", cols, other, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}

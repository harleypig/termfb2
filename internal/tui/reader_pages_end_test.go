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

// scrollTo presses Down until the left page begins with line top.
func (s *shown) scrollTo(top int) {
	s.t.Helper()
	for s.display.book.top < top {
		s.press("Down")
	}
	if s.display.book.top != top {
		s.t.Fatalf("the reader is at line %d, want %d", s.display.book.top, top)
	}
}

// The last line of the long book in each of the last rows of the left page:
// rowsLeft empty rows below it on that page. Six fit the five empty rows and
// the marker; five, four and one do not, and the marker is clamped to the
// left page's last row; with none left the marker goes on the right page,
// endMarkerGap empty rows down, as the one-page rule would put it.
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
			s := openWide(t, "")
			lastRow := last - tt.rowsLeft
			s.scrollTo(longBookLines - 1 - lastRow)
			s.wantPages(s.display.book.top)

			if got, want := s.pageText(0)[lastRow], strings.TrimRight(s.session.BookLine(longBookLines-1), " "); got != want {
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
// the text up to show it in the last row of the right page.
//
// Goes red if a short book's marker leaves the left page, if a book ending
// in the left page's last row loses its marker, or if End with two pages
// works out the last screen from one page's rows (lastPageTop with
// textRows: End would move to line 28, and the marker would be off).
func TestTwoPagesShortBooks(t *testing.T) {
	last := wideRowsOfText - 1
	tests := []struct {
		name      string
		lines     int
		page, row int
		endTop    int
	}{
		{"shorter than a page", 5, 0, 4 + endMarkerGap + 1, 0},
		{"ends in the last row of the left page", wideRowsOfText, 1, endMarkerGap, 0},
		{"ends in the last row of the right page", 2 * wideRowsOfText, -1, -1, endMarkerGap + 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var paragraphs []string
			for i := range tt.lines {
				paragraphs = append(paragraphs, fmt.Sprintf("Paragraph %02d of the short book.", i+1))
			}
			s := openBook(t, bookOptions{cols: wideCols, rows: wideRows, paragraphs: paragraphs})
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
					t.Errorf("after End the marker is in page %d row %d, want the last row of the right page", page, row)
				}
			}
		})
	}
}

package tui

import (
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/app"
	"github.com/harleypig/termreader/internal/testsupport"
)

// Two pages side by side in a wide terminal (issue #121).

// At 200x24 the text is 198 characters wide: two pages of 97 with four
// columns between them, and 22 rows each.
const (
	wideCols, wideRows = 200, 24
	widePage           = (wideCols - 2 - app.PageGap) / 2
	wideRowsOfText     = wideRows - 2
)

// openWide opens the long book at 200x24 with these settings.
func openWide(t *testing.T, conf string) *shown {
	t.Helper()
	return openBook(t, bookOptions{cols: wideCols, rows: wideRows, conf: conf})
}

// pageText returns what a page shows in each row: the text of the screen
// in its columns, without spaces at the end.
func (s *shown) pageText(page int) []string {
	s.t.Helper()
	left := s.display.pageLeft(page) - 1
	var rows []string
	for _, row := range s.text() {
		runes := []rune(row)
		from, to := min(left, len(runes)), min(left+s.display.book.pageWidth, len(runes))
		rows = append(rows, strings.TrimRight(string(runes[from:to]), " "))
	}
	return rows
}

// wantPages fails the test unless the reader shows two pages from a line:
// the left page from it, the right page from the line after the last one of
// the left, and nothing between them; the title counts the lines of both.
func (s *shown) wantPages(top int) {
	s.t.Helper()
	if s.display.book.pages != 2 || s.display.book.top != top {
		s.t.Fatalf("the reader shows %d pages from line %d, want 2 from %d", s.display.book.pages, s.display.book.top, top)
	}
	rows := s.display.textRows()
	for page := range 2 {
		for i, got := range s.pageText(page) {
			want := ""
			if line := top + page*rows + i; line < s.display.book.lines {
				want = strings.TrimRight(s.session.BookLine(line), " ")
			}
			if got != want && !strings.Contains(got, endMarker) {
				s.t.Errorf("page %d row %d = %q, want %q", page, i, got, want)
			}
		}
	}
	for i, row := range s.text() {
		runes := []rune(row)
		gap := s.display.pageLeft(1) - 1
		if len(runes) > gap && strings.TrimSpace(string(runes[gap-app.PageGap:gap])) != "" {
			s.t.Errorf("row %d has something between the pages: %q", i, row)
		}
	}
	title := testsupport.ReaderTitle(top, s.display.book.lines, 2*rows, s.info.FirstName, s.info.LastName, s.info.Title)
	if got, want := s.title(), shortTitle(title, s.display.width-2); got != want {
		s.t.Errorf("title = %q, want %q", got, want)
	}
}

// From a text of 160 characters on, readerPages = auto shows two pages, and
// below it one; one keeps one page however wide the terminal is, and two
// shows two wherever both fit.
func TestTwoPagesFromTheWidthOn(t *testing.T) {
	tests := []struct {
		conf      string
		cols      int
		pages     int
		pageWidth int
		name      string
	}{
		{"", 162, 2, 78, "auto at the threshold"},
		{"", 161, 1, 159, "auto one column below it"},
		{"readerPages = auto\n", 200, 2, widePage, "auto, written"},
		{"readerPages = one\n", 300, 1, 298, "one"},
		{"readerPages = two\n", 80, 2, 37, "two at 80"},
		{"readerPages = two\n", 56, 2, 25, "two where both just fit"},
		{"readerPages = two\n", 55, 1, 53, "two where they do not"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := openBook(t, bookOptions{cols: tt.cols, rows: wideRows, conf: tt.conf})
			if s.display.book.pages != tt.pages || s.display.book.pageWidth != tt.pageWidth {
				t.Fatalf("at %d columns: %d pages of %d, want %d of %d", tt.cols, s.display.book.pages, s.display.book.pageWidth, tt.pages, tt.pageWidth)
			}
			s.checkFrame(tt.cols, wideRows)
			if tt.pages == 2 {
				s.wantPages(0)
			} else {
				s.wantAt(0)
			}
		})
	}
}

// The right page goes on where the left page ends, with no line lost or
// repeated, wherever the reader is.
func TestTwoPagesRightPageContinuesTheLeft(t *testing.T) {
	s := openWide(t, "")
	s.wantPages(0)
	for _, key := range []string{"Down", "PageDown", "Down", "Down", "PageDown"} {
		s.press(key)
		s.wantPages(s.display.book.top)
	}
	if left, right := s.pageText(0), s.pageText(1); left[len(left)-1] == right[0] {
		t.Errorf("the last row of the left page is repeated at the top of the right: %q", right[0])
	}
}

// A page key moves by both pages less one line: the last line of the right
// page is the first of the left one then. A line key moves the whole text by
// a line, and half a page is half of both pages.
//
// Each key that moves back starts from further on than it moves, so it
// cannot stop at the first line by running into it: an Up that moved two
// lines, or a page key back that moved by one page, ends somewhere else
// than the line wanted, and goes red.
func TestTwoPagesKeys(t *testing.T) {
	s := openWide(t, "")
	both := 2 * wideRowsOfText
	lastRight := s.pageText(1)[wideRowsOfText-1]

	s.press("PageDown")
	s.wantPages(both - 1)
	if got := s.pageText(0)[0]; got != lastRight {
		t.Errorf("after a page down the left page begins with %q, want the last line of the right page, %q", got, lastRight)
	}
	s.press("Down", "Down", "Down")
	s.wantPages(both + 2)
	s.press("PageUp")
	s.wantPages(3)

	s.press("Up")
	s.wantPages(2)
	s.press("Up")
	s.wantPages(1)
	s.press("Up")
	s.wantPages(0)

	s.press("d", "d")
	s.wantPages(both)
	s.press("u")
	s.wantPages(wideRowsOfText)
	s.press("u")
	s.wantPages(0)
	s.press("C-d", "C-d")
	s.wantPages(both)
	s.press("C-u")
	s.wantPages(wideRowsOfText)
	s.press("C-u")
	s.wantPages(0)
}

// Two pages use the same bands as one (issue #225): a click in the top band
// turns back and one in the bottom band on, on the left page and on the
// right one alike, in the gap and on the frame too; a click in the middle
// of either page does nothing.
//
// Goes red if the left-page/right-page click comes back: a click in the
// middle of the left page turning back, or of the right page turning on.
func TestTwoPagesClick(t *testing.T) {
	s := openWide(t, "")
	page := 2*wideRowsOfText - 1
	leftCol := s.display.pageLeft(0) + 1  // a terminal column, from 1
	rightCol := s.display.pageLeft(1) + 1 // the first column of the right page
	gapCol := rightCol - 1

	s.click(0, leftCol, wideRows-1)
	s.wantPages(page)
	// the second page on stops at the last position (issue #227)
	last := s.display.lastPageTop()
	s.click(0, rightCol+widePage-1, wideRows)
	s.wantPages(min(2*page, last))
	s.click(0, rightCol, 2)
	s.wantPages(min(2*page, last) - page)
	s.click(0, leftCol+widePage-1, 1)
	s.wantPages(0)

	s.press("PageDown")
	for _, col := range []int{leftCol + widePage/2, rightCol + widePage/2, gapCol, 1, wideCols} {
		s.click(0, col, wideRows/2)
		s.wantPages(page)
	}
	s.click(0, gapCol, wideRows)
	s.wantPages(min(2*page, last))
	s.click(0, wideCols, 1)
	s.wantPages(min(2*page, last) - page)

	// readerMouse = select: a click does nothing
	s = openWide(t, "readerMouse = select\n")
	s.click(0, rightCol, 10)
	s.wantPages(0)
}

// A book that ends on the left page shows the marker of the end on that page
// and nothing on the right one; the title says 100%. A long book stops at
// its last position before its end reaches the left page (issue #227):
// there End shows the marker on the right page, readerEndSpace above its
// last row.
func TestTwoPagesEndOnTheLeftPage(t *testing.T) {
	// the last line in row 10 of the left page
	s := openBook(t, bookOptions{cols: wideCols, rows: wideRows, paragraphs: shortParagraphs(11)})
	s.wantPages(0)

	left, right := s.pageText(0), s.pageText(1)
	if want := strings.TrimRight(s.session.BookLine(10), " "); left[10] != want {
		t.Fatalf("row 10 of the left page = %q, want the last line %q", left[10], want)
	}
	if marker := 10 + endMarkerGap + 1; !strings.Contains(left[marker], endMarker) {
		t.Errorf("row %d of the left page = %q, want the marker of the end", marker, left[marker])
	}
	if got := strings.Join(right, ""); got != "" {
		t.Errorf("the right page shows %q, want nothing", got)
	}
	if !strings.HasPrefix(s.title(), "[100%]") {
		t.Errorf("title = %q, want 100%%", s.title())
	}

	// near the bottom of the left page the marker moves up to its last row
	s = openBook(t, bookOptions{cols: wideCols, rows: wideRows, paragraphs: shortParagraphs(19)})
	left, right = s.pageText(0), s.pageText(1)
	if !strings.Contains(left[wideRowsOfText-1], endMarker) || strings.Join(right, "") != "" {
		t.Errorf("the last line in row 18: left page ends with %q, right page %q; want the marker and nothing", left[wideRowsOfText-1], strings.Join(right, ""))
	}

	s = openWide(t, "")
	s.press("End")
	row := wideRowsOfText - 1 - spaceRows(wideRowsOfText, 10)
	if right := s.pageText(1); !strings.Contains(right[row], endMarker) {
		t.Errorf("after End row %d of the right page is %q, want the marker", row, right[row])
	}
}

// A resize across the threshold changes one page to two and two to one, and
// the same text stays at the top of the left page.
func TestTwoPagesResize(t *testing.T) {
	paragraph := "The quick brown fox jumps over the lazy dog, and then keeps running through the forest until the paragraph is long enough to need wrapping at any sensible terminal width, wide or narrow."
	var paragraphs []string
	for range 40 {
		paragraphs = append(paragraphs, paragraph)
	}
	s := openBook(t, bookOptions{cols: 120, rows: wideRows, paragraphs: paragraphs})
	s.press("Down", "Down", "Down", "Down", "Down")
	before := s.text()[0]

	s.resize(wideCols, wideRows)
	if s.display.book.pages != 2 {
		t.Fatalf("at %d columns %d pages, want 2", wideCols, s.display.book.pages)
	}
	s.wantPages(s.display.book.top)
	// The line at the top holds the place: where the line that was at the
	// top began, with its first words, is in it.
	words := strings.Join(strings.Fields(before)[:3], " ")
	if got := strings.Join(strings.Fields(s.pageText(0)[0]), " "); !strings.Contains(got, words) {
		t.Errorf("one page to two: the left page begins with %q, without %q, where the line at the top began", got, words)
	}

	s.resize(120, wideRows)
	if s.display.book.pages != 1 {
		t.Fatalf("back at 120 columns %d pages, want 1", s.display.book.pages)
	}
	if got := s.text()[0]; got != before {
		t.Errorf("two pages to one: the top line is %q, want %q", got, before)
	}

	// between the pages, a resize that keeps two keeps the text as well
	s.resize(wideCols, wideRows)
	s.resize(wideCols+40, wideRows)
	s.resize(120, wideRows)
	if got := s.text()[0]; got != before {
		t.Errorf("after two widths of two pages the top line is %q, want %q", got, before)
	}
}

// c copies the text of both pages, in the order it is read.
func TestTwoPagesCopy(t *testing.T) {
	s := openWide(t, "")
	s.press("Down", "Down", "Down")
	text, ok := clipboardOf(s.pressShown("c"))
	if !ok {
		t.Fatal("c sends nothing to the clipboard")
	}
	want := s.session.ScreenText(3, 2*wideRowsOfText)
	if text != want {
		t.Errorf("c copies %q, want %q", text, want)
	}
	lines := strings.Split(text, "\n")
	left, right := s.pageText(0), s.pageText(1)
	if len(lines) != 2*wideRowsOfText || lines[0] != strings.TrimSpace(left[0]) ||
		lines[wideRowsOfText] != strings.TrimSpace(right[0]) || lines[len(lines)-1] != strings.TrimSpace(right[wideRowsOfText-1]) {
		t.Errorf("c copies %d lines from %q, with %q after the left page and %q last; want both pages in order",
			len(lines), lines[0], lines[min(wideRowsOfText, len(lines)-1)], lines[len(lines)-1])
	}
}

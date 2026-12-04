package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/app"
)

// The greatest width of a page (readerMaxWidth, issue #163): a page that is
// narrower than the text of the reader is centred in it.

// capBook opens a book of long justified paragraphs, which fill each page to
// its last column, so that where a page begins and ends is on the screen.
func capBook(t *testing.T, cols int, conf string) *shown {
	t.Helper()
	paragraph := "The quick brown fox jumps over the lazy dog, and then keeps running through the forest until the paragraph is long enough to need wrapping at any sensible terminal width, wide or narrow."
	var paragraphs []string
	for range 40 {
		paragraphs = append(paragraphs, paragraph)
	}
	return openBook(t, bookOptions{cols: cols, rows: wideRows, conf: "justify = 1\n" + conf, paragraphs: paragraphs})
}

// textColumns returns the first and the last column of the text, from 0,
// that hold something in any row, and whether a column between from and to
// holds something in any row.
func (s *shown) textColumns(from, to int) (first, last int, between bool) {
	s.t.Helper()
	first, last = -1, -1
	for _, row := range s.text() {
		for i, r := range []rune(row) {
			if r == ' ' {
				continue
			}
			if first < 0 || i < first {
				first = i
			}
			last = max(last, i)
			between = between || i >= from && i <= to
		}
	}
	return first, last, between
}

// The columns the pages take, counted on the screen rather than read from
// pageLeft: one page or two of 80 in the middle of the text, at an even
// room left over and at an odd one, where the spare column is right of the
// last page; the gap between two pages stays four columns.
//
// Goes red if the pages are drawn from the left edge, if the spare column
// goes left of the first page or into the gap, or if the gap changes.
func TestMaxWidthCentresThePages(t *testing.T) {
	tests := []struct {
		name        string
		cols        int
		conf        string
		pages       int
		first, last int
		gap         [2]int
	}{
		// 198 of text: 118 left over, 59 at each side
		{"one page, even", 200, "readerPages = one\n", 1, 59, 138, [2]int{-1, -1}},
		// 199 of text: 119 left over, 59 left and 60 right
		{"one page, odd", 201, "readerPages = one\n", 1, 59, 138, [2]int{-1, -1}},
		// 198 of text: 80 + 4 + 80 = 164, 34 left over, 17 at each side
		{"two pages, even", 200, "", 2, 17, 180, [2]int{97, 100}},
		// 199 of text: 35 left over, 17 left and 18 right
		{"two pages, odd", 201, "", 2, 17, 180, [2]int{97, 100}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := capBook(t, tt.cols, tt.conf+"readerMaxWidth = 80\n")
			if s.display.book.pages != tt.pages || s.display.book.pageWidth != 80 {
				t.Fatalf("at %d columns: %d pages of %d, want %d of 80", tt.cols, s.display.book.pages, s.display.book.pageWidth, tt.pages)
			}
			s.checkFrame(tt.cols, wideRows)
			first, last, inGap := s.textColumns(tt.gap[0], tt.gap[1])
			if first != tt.first || last != tt.last {
				t.Errorf("the text takes columns %d-%d, want %d-%d", first, last, tt.first, tt.last)
			}
			if tt.pages == 2 && inGap {
				t.Errorf("something is shown in the gap, columns %d-%d", tt.gap[0], tt.gap[1])
			}
			if tt.pages == 2 {
				if left, right := s.pageText(0), s.pageText(1); left[0] == "" || right[0] == "" {
					t.Errorf("a page is empty in its first row: left %q, right %q", left[0], right[0])
				}
			}
		})
	}
}

// No setting, a setting of 0 and a cap wider than the room draw every
// screen as it was: the pages are as wide as the room allows and begin at
// the left edge of the text.
//
// Goes red if a margin is added without a cap, or if 0 is read as a width.
func TestMaxWidthOffChangesNothing(t *testing.T) {
	for _, cols := range []int{80, 161, 162, 200, 201} {
		for _, pages := range []string{"", "readerPages = one\n", "readerPages = two\n"} {
			want := capBook(t, cols, pages).screen()
			for _, conf := range []string{"readerMaxWidth = 0\n", "readerMaxWidth =\n", "readerMaxWidth = 500\n"} {
				got := capBook(t, cols, pages+conf).screen()
				if strings.Join(got, "\n") != strings.Join(want, "\n") {
					t.Errorf("at %d columns with %q%q the screen is not what it is without the setting", cols, pages, conf)
				}
			}
		}
	}
}

// readerPages = auto counts the room and not the cap: two pages from 160
// characters of text, each no wider than the cap, and one page below.
func TestMaxWidthAutoCountsTheRoom(t *testing.T) {
	for _, tt := range []struct{ cols, pages int }{{161, 1}, {162, 2}} {
		s := capBook(t, tt.cols, "readerMaxWidth = 40\n")
		if s.display.book.pages != tt.pages || s.display.book.pageWidth != 40 {
			t.Errorf("at %d columns with the cap at 40: %d pages of %d, want %d of 40", tt.cols, s.display.book.pages, s.display.book.pageWidth, tt.pages)
		}
	}
}

// A resize from where the cap bites to where it does not and back keeps the
// same text at the top, with one page and with two.
func TestMaxWidthResizeKeepsTheText(t *testing.T) {
	for _, conf := range []string{"readerPages = one\n", ""} {
		s := capBook(t, 200, conf+"readerMaxWidth = 80\n")
		s.press("Down", "Down", "Down", "Down", "Down")
		want := s.text()
		s.resize(70, wideRows)
		if s.display.book.pages != 1 || s.display.book.pageWidth != 68 {
			t.Fatalf("%q at 70: %d pages of %d, want 1 of 68", conf, s.display.book.pages, s.display.book.pageWidth)
		}
		s.resize(200, wideRows)
		if got := s.text(); strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("%q back at 200 the text is not what it was:\n%s\nwant:\n%s", conf, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}

// c copies the lines on the capped pages, as they are shown.
func TestMaxWidthCopy(t *testing.T) {
	s := openBook(t, bookOptions{cols: wideCols, rows: wideRows, conf: "readerMaxWidth = 80\n"})
	s.press("Down", "Down", "Down")
	text, ok := clipboardOf(s.pressShown("c"))
	if !ok {
		t.Fatal("c sends nothing to the clipboard")
	}
	var want []string
	for page := range 2 {
		for _, row := range s.pageText(page) {
			want = append(want, strings.TrimSpace(row))
		}
	}
	if got := strings.Split(text, "\n"); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("c copies:\n%s\nwant the rows of both pages:\n%s", text, strings.Join(want, "\n"))
	}
}

// At the end of the book the marker is in the middle of the capped right
// page, readerEndSpace (10%, two rows) above its last row, and the title
// says 100%.
func TestMaxWidthEnd(t *testing.T) {
	s := openBook(t, bookOptions{cols: wideCols, rows: wideRows, conf: "readerMaxWidth = 80\n"})
	s.press("End")
	marker := wideRowsOfText - 1 - spaceRows(wideRowsOfText, 10)
	if page, row := s.markerAt(); page != 1 || row != marker {
		t.Fatalf("after End the marker is in page %d row %d, want row %d of the right page", page, row, marker)
	}
	// right page from text column 101; the marker centred in its 80
	want := strings.Repeat(" ", (80-len(endMarker))/2) + endMarker
	if row := []rune(s.text()[marker]); len(row) < 101 || string(row[101:]) != want {
		t.Errorf("row %d is %q, want %q from column 101", marker, string(row), want)
	}
	if title := s.title(); !strings.HasPrefix(title, "[100%]") {
		t.Errorf("title = %q, want 100%%", title)
	}
}

// clickResult says what a click in row y of the terminal did: -1 turned
// back, +1 turned on, 0 did nothing.
//
// — agent-authored
func clickResult(d display, y int) int {
	switch top := d.readerClicked(y).book.top; {
	case top < d.book.top:
		return -1
	case top > d.book.top:
		return 1
	}
	return 0
}

// Every cell of the terminal with the cap, one page and two, at an even and
// an odd width, through the program's mouse input: since issue #225 the
// column plays no part. The two rows at the top of 24 turn back and the two
// at the bottom turn on, in the margins, the gap and the frame as on the
// pages; every row between does nothing. With readerMouse = select no cell
// does anything.
//
// Goes red if a margin, the gap or the frame keeps a click rule of its own
// (the old left-page/right-page click back), or if a band changes its rows.
//
// — agent-authored
func TestMaxWidthEveryCell(t *testing.T) {
	for _, tt := range []struct {
		cols  int
		conf  string
		pages int
	}{
		{200, "readerPages = one\n", 1},
		{201, "readerPages = one\n", 1},
		{200, "", 2},
		{201, "", 2},
	} {
		s := openBook(t, bookOptions{cols: tt.cols, rows: wideRows, conf: tt.conf + "readerMaxWidth = 80\n"})
		s.press("PageDown")
		d := s.display
		if d.book.pages != tt.pages || d.book.pageWidth != 80 {
			t.Fatalf("at %d %q: %d pages of %d, want %d of 80", tt.cols, tt.conf, d.book.pages, d.book.pageWidth, tt.pages)
		}
		page := d.page()

		for x := range tt.cols {
			for y := range wideRows {
				want := 0
				switch {
				case y < 2:
					want = -1
				case y >= wideRows-2:
					want = 1
				}
				s.click(0, x+1, y+1) // the mouse counts from 1
				// a page on can reach the last position (issue #227)
				moves := app.ScrollTarget(d.book.top, want*page, d.lastPageTop()) - d.book.top
				if got := s.display.book.top - d.book.top; got != moves || want != 0 && moves == 0 {
					t.Errorf("at %d %q cell %d,%d: the click moves the text %d lines, want %d", tt.cols, tt.conf, x, y, got, moves)
				}
				s.display = d
			}
		}

		sel := openBook(t, bookOptions{cols: tt.cols, rows: wideRows, conf: tt.conf + "readerMaxWidth = 80\nreaderMouse = select\n"})
		sel.press("PageDown")
		for x := range tt.cols {
			for _, y := range []int{0, 10, wideRows - 1} {
				if got := clickResult(sel.display, y); got != 0 {
					t.Errorf("readerMouse = select at %d %q: cell %d,%d gives %d", tt.cols, tt.conf, x, y, got)
				}
			}
		}
	}
}

// TestMaxWidthResizeKeepsTheTextUneven is TestMaxWidthResizeKeepsTheText
// with a book that can tell a kept place from a guessed one. That test's
// paragraphs are all one length, so a resize that places the text by the
// proportion of lines lands on the same row as one that keeps the place,
// and the test stays green under that break. Here the paragraphs run from
// 3 to 51 words, and every word names its paragraph and its number in it
// (p07w12), so the top row says where the reader is at any width. The
// reader is moved into a paragraph (its top row does not begin with the
// paragraph's first word), then resized across the cap and back:
//   - 200 to 70: the cap no longer bites (the page is 68), so the book is
//     formatted for another width; the top row still holds the word that
//     began it;
//   - 200 to 100, with auto: one page of 80 in 98, the cap still biting;
//   - back at 200 the top row begins with that word again.
//
// Goes red if a resize places the text by the proportion of lines rather
// than by the place, or if the cap or its removal moves the place.
//
// — agent-authored
func TestMaxWidthResizeKeepsTheTextUneven(t *testing.T) {
	var paragraphs []string
	for p := range 40 {
		var words []string
		for w := range p%5*12 + 3 {
			words = append(words, fmt.Sprintf("p%02dw%02d", p, w))
		}
		paragraphs = append(paragraphs, strings.Join(words, " "))
	}
	firstWord := func(s *shown) string {
		fields := strings.Fields(s.text()[0])
		if len(fields) == 0 {
			return ""
		}
		return fields[0]
	}

	for _, tt := range []struct {
		conf  string
		other int
	}{
		{"readerPages = one\n", 70},
		{"", 70},
		{"", 100},
	} {
		s := openBook(t, bookOptions{cols: 200, rows: wideRows, conf: tt.conf + "readerMaxWidth = 80\n", paragraphs: paragraphs})
		// a row inside a paragraph, past the first few rows of the book
		s.press("Down", "Down", "Down", "Down", "Down", "Down", "Down")
		for range 40 {
			if !strings.HasSuffix(firstWord(s), "w00") {
				break
			}
			s.press("Down")
		}
		word := firstWord(s)
		if word == "" || strings.HasSuffix(word, "w00") {
			t.Fatalf("%q: no top row inside a paragraph (%q)", tt.conf, word)
		}

		s.resize(tt.other, wideRows)
		if !slices.Contains(strings.Fields(s.text()[0]), word) {
			t.Errorf("%q at %d: the top row is %q, which does not hold %s, the word at the top at 200", tt.conf, tt.other, s.text()[0], word)
		}
		s.resize(200, wideRows)
		if got := firstWord(s); got != word {
			t.Errorf("%q back at 200 from %d: the top row begins with %s, want %s", tt.conf, tt.other, got, word)
		}
	}
}

// The cap at its edges, counted on the screen from justified text (which
// fills a page to its last column) rather than read from pageLeft. Text
// columns are counted from 0 inside the frame; inner is the terminal's
// width less the frame.
//   - One page, cap 80: inner 79 (one less than the cap: a page of 79 from
//     0), 80 (equal: 80 from 0), 81 (one more: 80 from 0, the spare column
//     right of it), 82 (80 from 1).
//   - readerPages = two, cap 80: the room for each page is (inner-4)/2, so
//     inner 163, 164, 165 and 166 give a room of 79, 80, 80 and 81: pages
//     of 79 and 80 from 0, then 80 from 0 with the spare column at the
//     right, then 80 from 1.
//   - Cap 20, the smallest, in the smallest terminal, 27x17: inner 25, one
//     page of 20 in columns 2-21 (two at the left, three at the right).
//   - readerPages = two, cap 20: inner 54 gives a room of 25, so two pages
//     of 20 and 44 columns in all, from 5; inner 53 a room of 24, so one
//     page, of 20, from 16. The cap does not make room for a second page:
//     how many there are is counted from the room alone.
//
// Goes red if the cap is applied one column early or late, if a page that
// fills the room gains a margin, if the spare column goes left, or if a cap
// narrow enough for two pages to fit in the room turns one page into two.
//
// — agent-authored
func TestMaxWidthBoundaries(t *testing.T) {
	paragraph := "The quick brown fox jumps over the lazy dog, and then keeps running through the forest until the paragraph is long enough to need wrapping at any sensible terminal width, wide or narrow."
	var paragraphs []string
	for range 40 {
		paragraphs = append(paragraphs, paragraph)
	}
	tests := []struct {
		cols, rows   int
		conf         string
		pages, width int
		first, last  int
	}{
		{81, 24, "readerPages = one\nreaderMaxWidth = 80\n", 1, 79, 0, 78},
		{82, 24, "readerPages = one\nreaderMaxWidth = 80\n", 1, 80, 0, 79},
		{83, 24, "readerPages = one\nreaderMaxWidth = 80\n", 1, 80, 0, 79},
		{84, 24, "readerPages = one\nreaderMaxWidth = 80\n", 1, 80, 1, 80},
		{165, 24, "readerPages = two\nreaderMaxWidth = 80\n", 2, 79, 0, 161},
		{166, 24, "readerPages = two\nreaderMaxWidth = 80\n", 2, 80, 0, 163},
		{167, 24, "readerPages = two\nreaderMaxWidth = 80\n", 2, 80, 0, 163},
		{168, 24, "readerPages = two\nreaderMaxWidth = 80\n", 2, 80, 1, 164},
		{27, 17, "readerMaxWidth = 20\n", 1, 20, 2, 21},
		{56, 24, "readerPages = two\nreaderMaxWidth = 20\n", 2, 20, 5, 48},
		{55, 24, "readerPages = two\nreaderMaxWidth = 20\n", 1, 20, 16, 35},
	}
	for _, tt := range tests {
		s := openBook(t, bookOptions{cols: tt.cols, rows: tt.rows, conf: "justify = 1\n" + tt.conf, paragraphs: paragraphs})
		if s.display.book.pages != tt.pages || s.display.book.pageWidth != tt.width {
			t.Errorf("%dx%d %q: %d pages of %d, want %d of %d", tt.cols, tt.rows, tt.conf, s.display.book.pages, s.display.book.pageWidth, tt.pages, tt.width)
			continue
		}
		s.checkFrame(tt.cols, tt.rows)
		if first, last, _ := s.textColumns(0, 0); first != tt.first || last != tt.last {
			t.Errorf("%dx%d %q: the text takes columns %d-%d, want %d-%d", tt.cols, tt.rows, tt.conf, first, last, tt.first, tt.last)
		}
	}
}

// A terminal too small to draw in shows the same with a cap as without one:
// one too narrow (26x17, the cap at 20) and one too low for two pages that
// would reach the end (200x16, the cap at 80). In the second the title
// counts no line as shown, as it does without the cap (reader_pages_small).
// The first stays at the top of the book: with the cap at 20 the book is
// formatted for 20 at 80 columns too, so line 96 would be another place in
// the two sessions and their titles would differ for that reason alone.
//
// Goes red if the cap draws something in a terminal that is too small, or
// if it changes what counts as shown there.
//
// — agent-authored
func TestMaxWidthTooSmall(t *testing.T) {
	for _, tt := range []struct {
		cols, rows int
		conf       string
		top        int
	}{
		{26, 17, "readerMaxWidth = 20\n", 0},
		{wideCols, 16, "readerMaxWidth = 80\n", 96},
	} {
		without := openBook(t, bookOptions{cols: 80, rows: 24})
		with := openBook(t, bookOptions{cols: 80, rows: 24, conf: tt.conf})
		for _, s := range []*shown{without, with} {
			for s.display.book.top < tt.top {
				s.press("Down")
			}
			s.resize(tt.cols, tt.rows)
		}
		if !with.display.tooSmall() {
			t.Fatalf("%dx%d is not too small", tt.cols, tt.rows)
		}
		if got, want := strings.Join(with.screen(), "\n"), strings.Join(without.screen(), "\n"); got != want {
			t.Errorf("%dx%d with %q:\n%s\nwant what it shows without:\n%s", tt.cols, tt.rows, tt.conf, got, want)
		}
		if got, want := with.display.book.title, without.display.book.title; got != want {
			t.Errorf("%dx%d with %q: title %q, without %q", tt.cols, tt.rows, tt.conf, got, want)
		}
	}
}

// A book that ends on the left page of two capped pages: the marker of the
// end is on the left page, in the middle of its 80 columns, which begin at
// text column 17 in 198; the right page is empty and the title says 100%.
// A long book never stops with its end on the left page (its last position,
// issue #227), so the book is one of eleven lines, which fits the left page.
//
// Goes red if the marker is centred in the room rather than in the page,
// if it is placed from the left edge of the text, or if the right page
// shows anything.
//
// — agent-authored
func TestMaxWidthEndOnTheLeftPage(t *testing.T) {
	s := openBook(t, bookOptions{cols: wideCols, rows: wideRows, conf: "readerMaxWidth = 80\n", paragraphs: shortParagraphs(11)})
	marker := 10 + endMarkerGap + 1
	want := strings.Repeat(" ", 17+(80-len(endMarker))/2) + endMarker
	if got := strings.TrimRight(s.text()[marker], " "); got != want {
		t.Errorf("row %d = %q, want %q", marker, got, want)
	}
	for row, text := range s.text() {
		if runes := []rune(text); len(runes) > 101 && strings.TrimSpace(string(runes[101:])) != "" {
			t.Errorf("row %d shows %q on the right page", row, string(runes[101:]))
		}
	}
	if !strings.HasPrefix(s.title(), "[100%]") {
		t.Errorf("title = %q, want 100%%", s.title())
	}
}

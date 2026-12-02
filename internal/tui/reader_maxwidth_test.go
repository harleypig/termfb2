package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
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

// A click in a margin is a click on the page next to it: with one page
// above the middle row it turns back and below it on, as anywhere on the
// page; with two the left margin turns back and the right one on, and the
// gap still does nothing. With readerMouse = select no click does anything.
//
// Goes red if a margin does nothing, or belongs to the other page.
func TestMaxWidthClickInAMargin(t *testing.T) {
	// one page of 80 in 198 of text: text columns 59-138, terminal columns
	// 61-140, and the margins 2-60 and 141-199
	s := openBook(t, bookOptions{cols: wideCols, rows: wideRows, conf: "readerPages = one\nreaderMaxWidth = 80\n"})
	page := wideRowsOfText - 1
	for _, col := range []int{2, 60, 141, wideCols - 1} {
		s.click(0, col, wideRows-1)
		s.wantTop(t, page, "one page, lower half, column", col)
		s.click(0, col, 2)
		s.wantTop(t, 0, "one page, upper half, column", col)
	}

	// two pages of 80 in text columns from 0: left 17-96, gap 97-100, right
	// 101-180. Terminal columns, from 1, are two more: the gap 99-102, and
	// the margins 2-18 and 183-199
	s = openBook(t, bookOptions{cols: wideCols, rows: wideRows, conf: "readerMaxWidth = 80\n"})
	page = 2*wideRowsOfText - 1
	for _, col := range []int{183, wideCols - 1} {
		s.click(0, col, 10)
		s.wantTop(t, page, "right margin, column", col)
		s.click(0, 2, 10)
		s.wantTop(t, 0, "left margin after column", col)
	}
	s.press("PageDown")
	for _, col := range []int{18, 2} {
		s.click(0, col, 10)
		s.wantTop(t, 0, "left margin, column", col)
		s.press("PageDown")
	}
	for _, col := range []int{99, 102, 1, wideCols} {
		s.click(0, col, 10)
		s.wantTop(t, page, "gap or frame, column", col)
	}

	s = openBook(t, bookOptions{cols: wideCols, rows: wideRows, conf: "readerMaxWidth = 80\nreaderMouse = select\n"})
	for _, col := range []int{2, 183} {
		s.click(0, col, 10)
		s.wantTop(t, 0, "readerMouse = select, column", col)
	}
}

// wantTop fails the test unless the reader is at line top.
func (s *shown) wantTop(t *testing.T, top int, what string, col int) {
	t.Helper()
	if s.display.book.top != top {
		t.Errorf("%s %d: the reader is at line %d, want %d", what, col, s.display.book.top, top)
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
// page, in its last row, and the title says 100%.
func TestMaxWidthEnd(t *testing.T) {
	s := openBook(t, bookOptions{cols: wideCols, rows: wideRows, conf: "readerMaxWidth = 80\n"})
	s.press("End")
	if page, row := s.markerAt(); page != 1 || row != wideRowsOfText-1 {
		t.Fatalf("after End the marker is in page %d row %d, want the last row of the right page", page, row)
	}
	// right page from text column 101; the marker centred in its 80
	want := strings.Repeat(" ", (80-len(endMarker))/2) + endMarker
	if row := []rune(s.text()[wideRowsOfText-1]); len(row) < 101 || string(row[101:]) != want {
		t.Errorf("the last row is %q, want %q from column 101", string(row), want)
	}
	if title := s.title(); !strings.HasPrefix(title, "[100%]") {
		t.Errorf("title = %q, want 100%%", title)
	}
}

// clickResult says what a click did: -1 turned back, +1 turned on, 0 did
// nothing.
//
// — agent-authored
func clickResult(d display, x, y int) int {
	switch top := d.readerClicked(x, y).book.top; {
	case top < d.book.top:
		return -1
	case top > d.book.top:
		return 1
	}
	return 0
}

// Every column of the terminal, frame included, clicked from the same place
// in the book, with two pages and no setting: the result is the click as it
// was before issue #163 — written out here from the old pageAt, not read
// from pageLeft — except at one column. At an odd width the spare column
// right of the right page used to do nothing and now turns on, and that is
// the only column that changed; at an even width none did. Then the same
// for a terminal through the program's mouse input at that column, so the
// change is seen through the entry point and not only through the method.
//
// Goes red if the spare column does nothing again (the change undone), if
// it turns back, or if any other column — the frame, the gap, either edge
// of either page — changed what it does.
//
// — agent-authored
func TestTwoPagesEveryColumnWithoutACap(t *testing.T) {
	for _, cols := range []int{162, 163, 200, 201} {
		s := openBook(t, bookOptions{cols: cols, rows: wideRows})
		s.press("PageDown")
		d := s.display
		pageWidth := (cols - 2 - 4) / 2
		if d.book.pages != 2 || d.book.pageWidth != pageWidth {
			t.Fatalf("at %d: %d pages of %d, want 2 of %d", cols, d.book.pages, d.book.pageWidth, pageWidth)
		}

		// the old rule: page p from terminal column 1+p*(pageWidth+4),
		// pageWidth wide; anything else inside the frame did nothing
		old := func(x int) int {
			for p, turn := range []int{-1, 1} {
				if left := 1 + p*(pageWidth+4); x >= left && x < left+pageWidth {
					return turn
				}
			}
			return 0
		}
		spare := -1
		if (cols-2-4)%2 == 1 {
			spare = cols - 2
		}

		var changed []int
		for x := range cols {
			got, want := clickResult(d, x, 10), old(x)
			if got != want {
				changed = append(changed, x)
			}
			if x == spare && got != 1 {
				t.Errorf("at %d the spare column %d gives %d, want 1 (on)", cols, x, got)
			}
		}
		wantChanged := []int{}
		if spare >= 0 {
			wantChanged = []int{spare}
		}
		if fmt.Sprint(changed) != fmt.Sprint(wantChanged) {
			t.Errorf("at %d the columns whose click changed are %v, want %v", cols, changed, wantChanged)
		}

		if spare >= 0 {
			top := s.display.book.top
			s.click(0, spare+1, 10) // the mouse counts columns from 1
			if s.display.book.top <= top {
				t.Errorf("at %d a click in the spare column through the mouse input left the reader at %d, from %d", cols, s.display.book.top, top)
			}
		}
	}
}

// Every column of the terminal with the cap: one page and two, at an even
// and an odd width, at a cap that leaves margins. The expectation is
// counted here from the widths, not read from pageLeft: the frame does
// nothing; with one page every column inside it turns, back above the
// middle row and on below; with two, everything left of the gap turns back
// (the left margin and the left page), the four gap columns do nothing,
// and everything right of it turns on (the right page, the right margin,
// the spare column). With readerMouse = select no column does anything.
//
// Goes red if a margin column does nothing or belongs to the other page,
// if the gap moves or widens with the centring, or if the frame turns.
//
// — agent-authored
func TestMaxWidthEveryColumn(t *testing.T) {
	const pageCap = 80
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
		if d.book.pages != tt.pages || d.book.pageWidth != pageCap {
			t.Fatalf("at %d %q: %d pages of %d, want %d of %d", tt.cols, tt.conf, d.book.pages, d.book.pageWidth, tt.pages, pageCap)
		}
		inner := tt.cols - 2
		margin := (inner - (tt.pages*pageCap + (tt.pages-1)*4)) / 2
		gapFrom := 1 + margin + pageCap // terminal column, from 0

		for x := range tt.cols {
			for _, y := range []int{2, 10, wideRows - 2} {
				want := 0
				switch {
				case x == 0 || x == tt.cols-1:
				case tt.pages == 1 && y-1 < wideRowsOfText/2:
					want = -1
				case tt.pages == 1:
					want = 1
				case x < gapFrom:
					want = -1
				case x >= gapFrom+4:
					want = 1
				}
				if got := clickResult(d, x, y); got != want {
					t.Errorf("at %d %q column %d row %d: the click gives %d, want %d", tt.cols, tt.conf, x, y, got, want)
				}
			}
		}

		sel := openBook(t, bookOptions{cols: tt.cols, rows: wideRows, conf: tt.conf + "readerMaxWidth = 80\nreaderMouse = select\n"})
		sel.press("PageDown")
		for x := range tt.cols {
			if got := clickResult(sel.display, x, 10); got != 0 {
				t.Errorf("readerMouse = select at %d %q: column %d gives %d", tt.cols, tt.conf, x, got)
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

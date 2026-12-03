package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/app"
)

// Where a click turns the page in the reader (issue #225): the bands at the
// top and the bottom of the terminal, readerClickArea percent of its height
// each.

// The bands at 0, 1, 10 and 50 percent, at 24 rows, in the smallest terminal
// the reader draws in, at 25 rows (where 10 percent is half a row over two),
// at 50 rows and in a tall one. Every row of the terminal is clicked, through
// the program's mouse input, from a place in the middle of the book: a row
// in the top band turns one page back, one in the bottom band one page on,
// and every other row leaves the text where it was. The band heights are
// written out here, not computed by the formula under test.
//
// Goes red if a band is a row higher or lower than the issue's rule (the
// nearest row, halves up, one row at least above 0), if a row between the
// bands turns the page, or if 0 lets any click through.
func TestClickBands(t *testing.T) {
	for _, tt := range []struct {
		cols, rows, percent, band int
	}{
		{80, 24, 0, 0}, {80, 24, 1, 1}, {80, 24, 10, 2}, {80, 24, 50, 12},
		{app.MinTerminalWidth, app.MinTerminalHeight, 0, 0},
		{app.MinTerminalWidth, app.MinTerminalHeight, 1, 1},
		{app.MinTerminalWidth, app.MinTerminalHeight, 10, 2},
		{app.MinTerminalWidth, app.MinTerminalHeight, 50, 9},
		{80, 25, 10, 3},
		{80, 50, 10, 5},
		{80, 90, 0, 0}, {80, 90, 1, 1}, {80, 90, 10, 9}, {80, 90, 50, 45},
	} {
		t.Run(fmt.Sprintf("%dx%d at %d", tt.cols, tt.rows, tt.percent), func(t *testing.T) {
			// long enough for two pages of the tallest terminal and one more
			s := openBook(t, bookOptions{cols: tt.cols, rows: tt.rows, conf: fmt.Sprintf("readerClickArea = %d\n", tt.percent),
				paragraphs: boxParagraphs("Paragraph", 400)})
			s.press("PageDown", "PageDown")
			start := s.display
			page := start.page()

			for y := range tt.rows {
				// in a tall terminal a page on reaches the end of the book,
				// where the text stops (app.ScrollTarget)
				want := 0
				switch {
				case y < tt.band:
					want = app.ScrollTarget(start.book.top, -page, start.book.lines) - start.book.top
				case y >= tt.rows-tt.band:
					want = app.ScrollTarget(start.book.top, page, start.book.lines) - start.book.top
				}
				if y == tt.rows-1 && tt.band > 0 && want <= 0 {
					t.Fatalf("a page on from line %d of %d moves nothing; the book is too short", start.book.top, start.book.lines)
				}
				s.click(0, tt.cols/2, y+1) // the mouse counts rows from 1
				if got := s.display.book.top - start.book.top; got != want {
					t.Errorf("row %d: the click moves the text %d lines, want %d", y, got, want)
				}
				s.display = start
			}
		})
	}
}

// Two pages side by side use the same bands, at every value: a click in the
// middle row of the left page and of the right page does nothing at 10 (the
// left-page/right-page click of 0.10.0 is gone), turns the page in the
// bands on either page, and at 50 every row of either page turns it, the
// upper half back and the lower half on; at 0 nothing does.
//
// Goes red if the column decides what a click does with two pages.
func TestClickBandsTwoPages(t *testing.T) {
	for _, tt := range []struct {
		percent int
		// what a click does in rows 1, 3, 12, 22 and 24 (from 1), on
		// either page: -1 back, 1 on
		does [5]int
	}{
		{0, [5]int{0, 0, 0, 0, 0}},
		{10, [5]int{-1, 0, 0, 0, 1}},
		{50, [5]int{-1, -1, -1, 1, 1}},
	} {
		s := openWide(t, fmt.Sprintf("readerClickArea = %d\n", tt.percent))
		s.press("PageDown")
		start := s.display
		if start.book.pages != 2 {
			t.Fatalf("%d pages, want 2", start.book.pages)
		}
		page := start.page()
		middle := map[string]int{
			"left page":  start.pageLeft(0) + widePage/2 + 1,
			"right page": start.pageLeft(1) + widePage/2 + 1,
		}
		for name, col := range middle {
			for i, row := range []int{1, 3, 12, 22, 24} {
				s.click(0, col, row)
				if got, want := s.display.book.top-start.book.top, tt.does[i]*page; got != want {
					t.Errorf("readerClickArea = %d, %s, row %d: the click moves the text %d lines, want %d",
						tt.percent, name, row, got, want)
				}
				s.display = start
			}
		}
	}
}

// A click between the bands changes nothing on the screen (issue #225):
// with each notice of the bottom line up - the copy notice, the notice of a
// search, the notice of a book without a table of contents, and the
// guessed place - a click of each button in the middle row leaves the
// whole screen as it was, the place, the top line and the notice included.
// A click in a band still turns the page and takes the notice down
// (TestNoticeGoneAtTheNextEvent).
//
// Goes red if a click that turns no page takes a notice down, as it did in
// 0.10.0, or moves anything else on the screen.
func TestClickBetweenTheBandsKeepsTheScreen(t *testing.T) {
	notices := []struct {
		name string
		open func(t *testing.T) *shown
	}{
		{"copy", func(t *testing.T) *shown {
			s := openBook(t, bookOptions{})
			s.press("PageDown", "c")
			return s
		}},
		{"search", func(t *testing.T) *shown {
			s := openBook(t, bookOptions{})
			s.press("PageDown", "/")
			s.enter("no such words")
			return s
		}},
		{"no table", func(t *testing.T) *shown {
			s := openBook(t, bookOptions{})
			s.press("PageDown", "t")
			return s
		}},
		{"guessed place", func(t *testing.T) *shown { return guessedBook(t, true) }},
	}
	for _, n := range notices {
		for _, button := range []int{0, 1, 2} {
			t.Run(fmt.Sprintf("%s/button %d", n.name, button), func(t *testing.T) {
				s := n.open(t)
				before := s.display.View().Content
				top, notice := s.display.book.top, s.bottomRow()
				if notice == s.bottomLine(s.display.width) {
					t.Fatalf("no notice in the bottom line: %q", notice)
				}

				s.click(button, 40, 12)
				if s.display.book.top != top {
					t.Errorf("the click moved the text from line %d to %d", top, s.display.book.top)
				}
				if got := s.bottomRow(); got != notice {
					t.Errorf("after the click the bottom line is %q, want the notice %q", got, notice)
				}
				if after := s.display.View().Content; after != before {
					t.Errorf("the screen changed:\n%s\nwant\n%s", after, before)
				}
			})
		}
	}
}

// The setting changed on the settings screen is the one a click obeys at
// once: at 50 a click in the middle row turns the page, at 0 one in the top
// row does not.
//
// Goes red if the reader keeps the bands of the start after a change.
func TestClickBandsFollowTheSettingsScreen(t *testing.T) {
	for _, tt := range []struct {
		typed string
		row   int
		moves bool
	}{
		{"50", 12, true},
		{"0", 1, false},
	} {
		s := openBook(t, bookOptions{})
		s.press("PageDown", "PageDown")
		top := s.display.book.top
		s.press("s")
		s.selectSetting("readerClickArea", "")
		s.press(append(strings.Split(tt.typed, ""), "Enter", "Escape", "Tab", "Enter")...)
		if s.display.settingsOpen || s.session.Config().ClickArea != map[string]int{"50": 50, "0": 0}[tt.typed] {
			t.Fatalf("readerClickArea %s: the screen open %v, the setting %d", tt.typed, s.display.settingsOpen, s.session.Config().ClickArea)
		}
		s.click(0, 40, tt.row)
		if moved := s.display.book.top != top; moved != tt.moves {
			t.Errorf("readerClickArea %s: a click in row %d moves the text %v, want %v", tt.typed, tt.row, moved, tt.moves)
		}
	}
}

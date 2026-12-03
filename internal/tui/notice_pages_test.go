package tui

import (
	"fmt"
	"strings"
	"testing"
)

// The notice of a damaged book with two pages side by side (issue #117 with
// #121): it is wrapped to the width of one page, not of the whole text, and
// it follows the last line of the book in the order the pages are read, on
// the left page or at the top of the right one.
//
// At 120 columns with readerPages = two and both readerParagraphSpace and
// readerMargin at 0 a page is 57 characters wide, so the notice (over 90
// characters with its marks) takes two rows; across the whole text of 118
// it would take one. With the defaults, one empty row between paragraphs and
// a margin of one column (#187), a page is 55 wide and the book's rows are
// its paragraphs with the rows of space between them. Each case pins both
// pages row by row, so a notice wrapped to the whole text, drawn over a
// margin, on the wrong page or on both, or a marker of the end moved off the
// page the notice ends on, goes red.

const (
	noticeCols, noticeRows = 120, 24
	noticePageRows         = noticeRows - 2
	// unspacedConf and spacedConf are the settings of the cases: both at 0,
	// and the defaults written out, which openBook keeps.
	unspacedConf = "readerPages = two\n"
	spacedConf   = "readerPages = two\nreaderParagraphSpace = 1\nreaderMargin = 1\n"
)

// paragraphsOf returns n paragraphs, each one short line.
func paragraphsOf(n int) []string {
	paragraphs := make([]string, n)
	for i := range paragraphs {
		paragraphs[i] = fmt.Sprintf("Paragraph %d.", i+1)
	}
	return paragraphs
}

// greedyWrap wraps text of single-cell characters to rows of at most width,
// at the spaces between words, each row as long as it can be. It is the
// test's own wrap, so that the display's is checked against something it
// does not share.
func greedyWrap(text string, width int) []string {
	var rows []string
	row := ""
	for _, word := range strings.Fields(text) {
		switch {
		case row == "":
			row = word
		case len(row)+1+len(word) <= width:
			row += " " + word
		default:
			rows = append(rows, row)
			row = word
		}
	}
	return append(rows, row)
}

func TestTwoPagesNoticeOfADamagedBook(t *testing.T) {
	tests := []struct {
		name       string
		conf       string
		paragraphs int
		// pageWidth is the width of a page, and rows the rows of the book:
		// its paragraphs, and the rows of space between them.
		pageWidth, rows int
		// left is the column each page's text begins in, counted from 0
		// after the frame: after the page's margin, and for the right page
		// after the left one and the gap of 4.
		left [2]int
	}{
		// The book ends high on the left page: the notice and the marker
		// stay on it, and the right page is empty.
		{"the book ends on the left page", unspacedConf, 3, 57, 3, [2]int{0, 61}},
		// The last line of the book is in the last row of the left page:
		// the empty row, the notice and the marker go on at the top of the
		// right page.
		{"the book ends in the last row of the left page", unspacedConf, noticePageRows, 57, noticePageRows, [2]int{0, 61}},
		{"the defaults: the book ends on the left page", spacedConf, 3, 55, 5, [2]int{1, 62}},
		// 21 rows: the empty row before the notice is the last row of the
		// left page, and the notice opens the right one.
		{"the defaults: the book ends a row above the last of the left page", spacedConf, 11, 55, 21, [2]int{1, 62}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := openBook(t, bookOptions{
				cols: noticeCols, rows: noticeRows, conf: tt.conf,
				cut: true, paragraphs: paragraphsOf(tt.paragraphs),
			})
			if s.display.book.pages != 2 || s.display.book.pageWidth != tt.pageWidth {
				t.Fatalf("%d pages of %d, want 2 of %d", s.display.book.pages, s.display.book.pageWidth, tt.pageWidth)
			}
			if s.display.book.lines != tt.rows {
				t.Fatalf("the book has %d rows, the test wants %d for its %d paragraphs", s.display.book.lines, tt.rows, tt.paragraphs)
			}
			notice := s.display.book.notice
			if !strings.HasPrefix(notice, "The book is damaged") {
				t.Fatalf("the notice is %q, want that of a damaged book", notice)
			}
			noticeRows := greedyWrap(noticeMark+" "+notice+" "+noticeMark, tt.pageWidth)
			if len(noticeRows) != 2 {
				t.Fatalf("the notice takes %d rows of a page, the test is made for 2: %q", len(noticeRows), noticeRows)
			}

			// After the last line: one empty row, the notice, and the
			// marker endMarkerGap rows below the notice, in the middle of
			// the page; all of it read on from the left page to the right.
			var all []string
			for i := range s.display.book.lines {
				all = append(all, strings.TrimRight(s.session.BookLine(i), " "))
			}
			all = append(all, "")
			all = append(all, noticeRows...)
			all = append(all, make([]string, endMarkerGap-1)...)
			all = append(all, strings.Repeat(" ", (tt.pageWidth-len(endMarker))/2)+endMarker)
			split := min(len(all), noticePageRows)
			want := [2][]string{all[:split], all[split:]}
			for page := range 2 {
				last := len(want[page])
				for last > 0 && want[page][last-1] == "" {
					last--
				}
				want[page] = want[page][:last]
			}

			for page := range 2 {
				// the page read off the screen at the test's own columns,
				// not at the display's pageLeft, so a page drawn over its
				// margin goes red
				var got []string
				for _, row := range s.text() {
					runes := []rune(row)
					from, to := min(tt.left[page], len(runes)), min(tt.left[page]+tt.pageWidth, len(runes))
					got = append(got, strings.TrimRight(string(runes[from:to]), " "))
				}
				last := len(got)
				for last > 0 && got[last-1] == "" {
					last--
				}
				if strings.Join(got[:last], "\n") != strings.Join(want[page], "\n") {
					t.Errorf("page %d shows\n%s\nwant\n%s\nthe whole screen:\n%s",
						page, strings.Join(got[:last], "\n"), strings.Join(want[page], "\n"), strings.Join(s.text(), "\n"))
				}
			}
		})
	}
}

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
// At 120 columns with readerPages = two a page is 57 characters wide, so the
// notice (over 90 characters with its marks) takes two rows; across the
// whole text of 118 it would take one. Each case pins both pages row by
// row, so a notice wrapped to the whole text, drawn on the wrong page or on
// both, or a marker of the end moved off the page the notice ends on, goes
// red.

const (
	noticeCols, noticeRows = 120, 24
	noticePageWidth        = 57
	noticePageRows         = noticeRows - 2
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
		paragraphs int
		// onRight is set where the notice and the marker of the end are on
		// the right page.
		onRight bool
	}{
		// The book ends high on the left page: the notice and the marker
		// stay on it, and the right page is empty.
		{"the book ends on the left page", 3, false},
		// The last line of the book is in the last row of the left page:
		// the empty row, the notice and the marker go on at the top of the
		// right page.
		{"the book ends in the last row of the left page", noticePageRows, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := openBook(t, bookOptions{
				cols: noticeCols, rows: noticeRows, conf: "readerPages = two\n",
				cut: true, paragraphs: paragraphsOf(tt.paragraphs),
			})
			if s.display.book.pages != 2 || s.display.book.pageWidth != noticePageWidth {
				t.Fatalf("%d pages of %d, want 2 of %d", s.display.book.pages, s.display.book.pageWidth, noticePageWidth)
			}
			if len(s.lines) != tt.paragraphs {
				t.Fatalf("the book has %d lines, the test wants one for each of its %d paragraphs", len(s.lines), tt.paragraphs)
			}
			notice := s.display.book.notice
			if !strings.HasPrefix(notice, "The book is damaged") {
				t.Fatalf("the notice is %q, want that of a damaged book", notice)
			}
			noticeRows := greedyWrap(noticeMark+" "+notice+" "+noticeMark, noticePageWidth)
			if len(noticeRows) != 2 {
				t.Fatalf("the notice takes %d rows of a page, the test is made for 2: %q", len(noticeRows), noticeRows)
			}

			// After the last line: one empty row, the notice, and the
			// marker endMarkerGap rows below the notice, in the middle of
			// the page.
			end := append([]string{""}, noticeRows...)
			end = append(end, make([]string, endMarkerGap-1)...)
			end = append(end, strings.Repeat(" ", (noticePageWidth-len(endMarker))/2)+endMarker)

			var want [2][]string
			for i := range min(len(s.lines), noticePageRows) {
				want[0] = append(want[0], strings.TrimRight(s.lines[i], " "))
			}
			if tt.onRight {
				want[1] = end
			} else {
				want[0] = append(want[0], end...)
			}

			for page := range 2 {
				got := s.pageText(page)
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

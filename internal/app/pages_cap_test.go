package app

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/harleypig/termreader/internal/common"
	cf "github.com/harleypig/termreader/internal/config"
)

// The greatest width of a page (readerMaxWidth, issue #163).

// The cap narrows a page wherever the room is wider, with one page and with
// two, and leaves it where the room is narrower; how many pages there are
// is counted from the room, so auto still shows two from TwoPagesWidth on.
// Without a cap (0) TestPageLayout holds.
func TestPageLayoutMaxWidth(t *testing.T) {
	tests := []struct {
		name             string
		mode             cf.Pages
		width, maxWidth  int
		pages, pageWidth int
	}{
		{"one page, the cap bites", cf.PagesOne, 198, 80, 1, 80},
		{"one page, narrower than the cap", cf.PagesOne, 70, 80, 1, 70},
		{"one page, as wide as the cap", cf.PagesOne, 80, 80, 1, 80},
		{"two pages, the cap bites", cf.PagesAuto, 198, 80, 2, 80},
		{"two pages, narrower than the cap", cf.PagesAuto, 198, 120, 2, 97},
		{"auto below the room for two", cf.PagesAuto, TwoPagesWidth - 1, 40, 1, 40},
		{"auto at the room for two", cf.PagesAuto, TwoPagesWidth, 40, 2, 40},
		{"two pages wherever both fit", cf.PagesTwo, 78, 30, 2, 30},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if pages, pageWidth, _ := PageLayout(tt.mode, tt.width, tt.maxWidth, 0); pages != tt.pages || pageWidth != tt.pageWidth {
				t.Errorf("PageLayout(%v, %d, %d) = %d, %d, want %d, %d", tt.mode, tt.width, tt.maxWidth, pages, pageWidth, tt.pages, tt.pageWidth)
			}
		})
	}
}

// writeSettings writes the settings file of confDir.
func writeSettings(t *testing.T, confDir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(confDir, common.CONFIGFILE), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The book is formatted for the capped page, a resize across the width
// where the cap starts to bite keeps the same text at the top, and a place
// saved with the cap opens at the same text without it, inside a wrapped
// paragraph as well.
//
// Goes red if the session formats for the room rather than the page (the
// width is then 198, not 80), or if the cap or its removal moves the place.
func TestMaxWidthKeepsThePlace(t *testing.T) {
	for _, useDb := range []bool{true, false} {
		t.Run(fmt.Sprintf("library %v", useDb), func(t *testing.T) {
			_, confDir := newTestSession(t)
			writeSettings(t, confDir, "readerPages = one\nreaderMaxWidth = 80\n")
			book := unevenBook(t)

			s, view := startAt(t, confDir, book, useDb, 198)
			if view.Pages != 1 || view.PageWidth != 80 || s.width != 80 {
				t.Fatalf("at 198 with the cap at 80: %d pages of %d, formatted for %d; want 1 of 80", view.Pages, view.PageWidth, s.width)
			}

			// line 10 is in the long first paragraph at 80 and at 60
			const line = 10
			s.ReaderMoved(line, view.Lines)
			place := s.rowPlace(line)
			if place.Offset == 0 || s.lines[line-1].Line != place.Paragraph {
				t.Fatalf("line %d holds %+v, want a place inside a wrapped paragraph", line, place)
			}

			if resized := s.ReaderResized(60, 20); resized.PageWidth != 60 {
				t.Errorf("at 60, narrower than the cap, the page is %d wide", resized.PageWidth)
			}
			checkHolds(t, s, place, "resized below the cap")
			if resized := s.ReaderResized(198, 20); resized.PageWidth != 80 {
				t.Errorf("back at 198 the page is %d wide, want 80", resized.PageWidth)
			}
			if s.position != line {
				t.Errorf("back at 198 the reader is at line %d, want %d", s.position, line)
			}

			if err := s.Finish(); err != nil {
				t.Fatalf("Finish: %v", err)
			}
			writeSettings(t, confDir, "readerPages = one\n")
			again, view := startAt(t, confDir, "", useDb, 198)
			if view.PageWidth != 198 {
				t.Fatalf("without the cap the page is %d wide, want 198", view.PageWidth)
			}
			checkHolds(t, again, place, "saved with the cap, opened without")
		})
	}
}

// oldPageLayout is PageLayout as it was before the cap (issue #163), the
// switch written out again here rather than called, so that the rewrite of
// PageLayout is compared with the rule it replaced and not with itself.
//
// — agent-authored
func oldPageLayout(mode cf.Pages, width int) (pages, pageWidth int) {
	two := (width - PageGap) / 2
	if two < MinTerminalWidth-2 {
		return 1, width
	}

	switch mode {
	case cf.PagesTwo:
		return 2, two
	case cf.PagesAuto:
		if width >= TwoPagesWidth {
			return 2, two
		}
	}
	return 1, width
}

// Without a cap PageLayout is the old rule, for every mode and every width
// from below anything a terminal can have to far past TwoPagesWidth; with a
// cap it is the old rule with the page narrowed to the cap and the number
// of pages unchanged. This is the whole contract of the rewrite, so it is
// checked width by width rather than at a few chosen points: the reader
// calls PageLayout on every start and every resize, setting or not.
//
// Goes red if the rewrite loses the guard for two pages that do not fit
// (one-off at 2*(MinTerminalWidth-2)+PageGap), lets auto show two below
// TwoPagesWidth (the && and || of its condition grouped the other way), or
// if the cap changes the count of pages or narrows a page it should leave.
// Not covered: what the display does with the width (reader_maxwidth_test).
//
// — agent-authored
func TestPageLayoutMatchesTheOldRule(t *testing.T) {
	for _, mode := range []cf.Pages{cf.PagesAuto, cf.PagesOne, cf.PagesTwo} {
		for width := -10; width <= 600; width++ {
			wantPages, wantWidth := oldPageLayout(mode, width)
			if pages, pageWidth, _ := PageLayout(mode, width, 0, 0); pages != wantPages || pageWidth != wantWidth {
				t.Errorf("PageLayout(%v, %d, 0) = %d, %d, the old rule gives %d, %d", mode, width, pages, pageWidth, wantPages, wantWidth)
			}

			for _, maxWidth := range []int{20, 21, 25, 53, 80, 97, 98, 600} {
				capped := min(wantWidth, maxWidth)
				if pages, pageWidth, _ := PageLayout(mode, width, maxWidth, 0); pages != wantPages || pageWidth != capped {
					t.Errorf("PageLayout(%v, %d, %d) = %d, %d, want %d, %d", mode, width, maxWidth, pages, pageWidth, wantPages, capped)
				}
			}
		}
	}
}

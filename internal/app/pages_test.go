package app

import (
	"fmt"
	"testing"

	cf "github.com/harleypig/termreader/internal/config"
)

// Two pages side by side in a wide terminal (issue #121).

// The pages for each setting: auto from TwoPagesWidth on, two wherever both
// pages are as wide as the text of the narrowest terminal, one always.
func TestPageLayout(t *testing.T) {
	tests := []struct {
		mode             cf.Pages
		width            int
		pages, pageWidth int
	}{
		{cf.PagesAuto, TwoPagesWidth - 1, 1, TwoPagesWidth - 1},
		{cf.PagesAuto, TwoPagesWidth, 2, (TwoPagesWidth - PageGap) / 2},
		{cf.PagesAuto, 199, 2, 97},
		{cf.PagesAuto, MinTerminalWidth - 2, 1, MinTerminalWidth - 2},
		{cf.PagesOne, 400, 1, 400},
		{cf.PagesTwo, 78, 2, 37},
		{cf.PagesTwo, 2*(MinTerminalWidth-2) + PageGap, 2, MinTerminalWidth - 2},
		{cf.PagesTwo, 2*(MinTerminalWidth-2) + PageGap - 1, 1, 2*(MinTerminalWidth-2) + PageGap - 1},
	}
	for _, tt := range tests {
		if pages, pageWidth, _ := PageLayout(tt.mode, tt.width, 0, 0); pages != tt.pages || pageWidth != tt.pageWidth {
			t.Errorf("PageLayout(%v, %d, 0) = %d, %d, want %d, %d", tt.mode, tt.width, pages, pageWidth, tt.pages, tt.pageWidth)
		}
	}
}

// With two pages the book is formatted for the width of one, and the last
// line counts as shown when it is on either page: the title says 100% and
// the book is completed then, and not before.
func TestTwoPagesLastLineOnTheRightPage(t *testing.T) {
	_, confDir := newTestSession(t)
	s, view := startAt(t, confDir, unevenBook(t), true, 200)
	if view.Pages != 2 || view.PageWidth != 98 || s.width != 98 {
		t.Fatalf("at 200 characters the reader shows %d pages of %d, formatted for %d; want 2 of 98", view.Pages, view.PageWidth, s.width)
	}

	// 20 rows on each page: 40 lines on the screen
	if title := s.ReaderMoved(view.Lines-41, view.Lines); title[:6] == "[100%]" || s.completed() {
		t.Errorf("41 lines before the end: title %q, completed %v; want neither", title, s.completed())
	}
	if title := s.ReaderMoved(view.Lines-40, view.Lines); title[:6] != "[100%]" || !s.completed() {
		t.Errorf("the last line in the last row of the right page: title %q, completed %v; want 100%% and completed", title, s.completed())
	}
}

// A resize across the threshold makes one page two and two pages one, and
// the line at the top holds the same place; a book closed with two pages
// opens at the same text with one, and the other way round.
func TestTwoPagesKeepThePlace(t *testing.T) {
	for _, w := range [][2]int{{200, 100}, {100, 200}} {
		t.Run(fmt.Sprintf("width %d then %d", w[0], w[1]), func(t *testing.T) {
			_, confDir := newTestSession(t)
			book := unevenBook(t)

			s, view := startAt(t, confDir, book, false, w[0])
			line := view.Lines / 3
			s.ReaderMoved(line, view.Lines)
			place := s.rowPlace(line)

			resized := s.ReaderResized(w[1], 20)
			if pages, _, _ := PageLayout(cf.PagesAuto, w[1], 0, 0); resized.Pages != pages {
				t.Errorf("resized to %d: %d pages, want %d", w[1], resized.Pages, pages)
			}
			checkHolds(t, s, place, "resized")
			s.ReaderResized(w[0], 20)
			checkHolds(t, s, place, "resized back")

			if err := s.Finish(); err != nil {
				t.Fatalf("Finish: %v", err)
			}
			again, _ := startAt(t, confDir, "", false, w[1])
			checkHolds(t, again, place, "opened again")
		})
	}
}

// A book opened from the library with two pages is formatted for the width
// of one.
func TestTwoPagesLibraryBook(t *testing.T) {
	confDir := t.TempDir()
	first, second := twoBooks(t)
	// the second book is in the library from an earlier start
	earlier, _ := startAt(t, confDir, second, true, 80)
	if err := earlier.Finish(); err != nil {
		t.Fatal(err)
	}
	s, _ := startAt(t, confDir, first, true, 200)

	got := s.LibraryKey(KeyEnter, 0, rowOf(t, s, second), 200)
	if got.Book == nil {
		t.Fatalf("Enter on another book: %+v, want a book to show", got)
	}
	if got.Book.Pages != 2 || got.Book.PageWidth != 98 || s.width != 98 {
		t.Errorf("the book from the library shows %d pages of %d, formatted for %d; want 2 of 98", got.Book.Pages, got.Book.PageWidth, s.width)
	}
}

package app

import (
	"fmt"
	"strings"
	"testing"

	cf "github.com/harleypig/termreader/internal/config"
	fbutils "github.com/harleypig/termreader/internal/fb2text"
)

// The space between paragraphs and the margin of a page (#187), as the
// session lays a book out and counts its rows.

// The margin narrows each page by itself on both sides; with two pages
// each has its own, and the gap stays; readerMaxWidth counts the text; in
// a room too narrow for the margin and a page of fbutils.MinWidth the
// margin gives way, and the text keeps that width.
//
// Goes red if the margin is taken once for two pages, if the cap counts
// the margins, or if the margin does not give way (the page would be
// narrower than the book can be formatted for).
func TestPageLayoutMargin(t *testing.T) {
	tests := []struct {
		name                     string
		mode                     cf.Pages
		width, maxWidth, margin  int
		pages, pageWidth, pageAt int
	}{
		{"one page", cf.PagesAuto, 78, 0, 1, 1, 76, 1},
		{"a wider margin", cf.PagesAuto, 78, 0, 4, 1, 70, 4},
		{"two pages", cf.PagesAuto, 200, 0, 1, 2, 96, 1},
		{"the cap counts the text", cf.PagesOne, 198, 80, 1, 1, 80, 1},
		{"the cap above the room", cf.PagesOne, 60, 80, 2, 1, 56, 2},
		{"the narrowest terminal", cf.PagesAuto, MinTerminalWidth - 2, 0, 1, 1, MinTerminalWidth - 4, 1},
		{"gives way", cf.PagesAuto, MinTerminalWidth - 2, 0, 4, 1, fbutils.MinWidth + 1, 2},
		{"gives way on two pages", cf.PagesTwo, 2*(MinTerminalWidth-2) + PageGap, 0, 4, 2, fbutils.MinWidth + 1, 2},
		{"none", cf.PagesAuto, 78, 0, 0, 1, 78, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pages, pageWidth, margin := PageLayout(tt.mode, tt.width, tt.maxWidth, tt.margin)
			if pages != tt.pages || pageWidth != tt.pageWidth || margin != tt.pageAt {
				t.Errorf("PageLayout(%v, %d, %d, %d) = %d, %d, %d, want %d, %d, %d", tt.mode, tt.width, tt.maxWidth, tt.margin,
					pages, pageWidth, margin, tt.pages, tt.pageWidth, tt.pageAt)
			}
			if pageWidth < fbutils.MinWidth {
				t.Errorf("a page of %d, narrower than a book can be formatted for", pageWidth)
			}
		})
	}
}

// spacedSession starts the uneven book at width with the settings given,
// and returns the session.
func spacedSession(t *testing.T, confDir, book, settings string, width int) (*Session, BookView) {
	t.Helper()
	writeSettings(t, confDir, "readerPages = one\n"+settings)
	return startAt(t, confDir, book, true, width)
}

// spaceRow returns the first row of space of the session after row from.
func spaceRow(t *testing.T, s *Session, from int) int {
	t.Helper()
	for i := from; i < len(s.lines); i++ {
		if s.lines[i].Frame == fbutils.Space {
			return i
		}
	}
	t.Fatalf("no row of space after row %d", from)
	return -1
}

// With the defaults the book has an empty row between its paragraphs and a
// margin of a column, and the counters of the top line count the rows as
// shown.
func TestSpacingDefaults(t *testing.T) {
	_, confDir := newTestSession(t)
	s, view := spacedSession(t, confDir, unevenBook(t), "readerParagraphSpace = 1\nreaderMargin = 1\n", 80)
	if view.PageWidth != 80-2 || view.PageMargin != 1 {
		t.Errorf("page of %d with a margin of %d, want 78 and 1", view.PageWidth, view.PageMargin)
	}

	plain, err := fbutils.FormatRows(s.book.parsed, view.PageWidth, false)
	if err != nil {
		t.Fatal(err)
	}
	// 62 paragraphs: 61 rows of space between them
	if spaces := view.Lines - len(plain); spaces != 61 {
		t.Errorf("%d rows, %d more than without space; want 61 more", view.Lines, spaces)
	}
	if title := s.ReaderMoved(view.Lines-20, view.Lines); !strings.Contains(title, fmt.Sprintf("/%d]", view.Lines)) {
		t.Errorf("title %q does not count the %d rows as shown", title, view.Lines)
	}
}

// A row of space at the top holds the place of the paragraph below it; the
// place stays when either setting changes in the running program, and a
// book left with one setting opens at the same text with the other.
//
// Goes red if a row of space gets a place of its own (the one above it),
// if Configure does not format the book again for either setting, or if
// a setting moves the place.
func TestSpacingKeepsThePlace(t *testing.T) {
	for _, first := range []string{"readerParagraphSpace = 1\nreaderMargin = 1\n", "readerParagraphSpace = 0\nreaderMargin = 0\n"} {
		t.Run(strings.ReplaceAll(first, "\n", " "), func(t *testing.T) {
			_, confDir := newTestSession(t)
			book := unevenBook(t)
			s, view := spacedSession(t, confDir, book, first, 80)

			// a row inside the long first paragraph, and a short paragraph
			s.ReaderMoved(5, view.Lines)
			inside := s.rowPlace(5)
			if inside.Offset == 0 {
				t.Fatalf("row 5 holds %+v, want a place inside a paragraph", inside)
			}
			// as if that move were saved: Configure must not count as one
			s.moved = false
			for _, change := range []cf.Change{{Name: "readerParagraphSpace", Value: "2"}, {Name: "readerMargin", Value: "3"},
				{Name: "readerParagraphSpace", Value: "0"}, {Name: "readerMargin", Value: "0"}} {
				before := len(s.lines)
				result := s.Configure(changed(t, s, change), 78)
				if change.Name == "readerParagraphSpace" && len(s.lines) == before {
					t.Errorf("%v: the rows were not formatted again", change)
				}
				if change.Name == "readerMargin" && result.Book.PageMargin != 3 && change.Value == "3" {
					t.Errorf("%v: margin %d in the view", change, result.Book.PageMargin)
				}
				checkHolds(t, s, inside, fmt.Sprintf("%v", change))
				if s.place != inside || s.moved {
					t.Errorf("%v: the place moved to %+v", change, s.place)
				}
			}
			s.Configure(changed(t, s, cf.Change{Name: "readerParagraphSpace", Value: "1"}), 78)

			top := spaceRow(t, s, 40)
			s.ReaderMoved(top, len(s.lines))
			below := s.lines[top+1]
			if p := s.currentPlace(); p.Paragraph != below.Line || p.Offset != 0 {
				t.Fatalf("a row of space at the top holds %+v, want %d:0, the paragraph below", p, below.Line)
			}
			place := s.currentPlace()
			if err := s.Finish(); err != nil {
				t.Fatal(err)
			}

			second := "readerParagraphSpace = 0\nreaderMargin = 0\n"
			if strings.Contains(first, "= 0") {
				second = "readerParagraphSpace = 1\nreaderMargin = 1\n"
			}
			again, view := spacedSession(t, confDir, "", second, 80)
			checkHolds(t, again, place, "opened with the other setting")
			if again.lines[again.position].Frame.IsRule() || view.PlaceNotice != "" {
				t.Errorf("opened on row %+v, notice %q", again.lines[again.position], view.PlaceNotice)
			}
		})
	}
}

// The copy key copies the same text with space and without: a row of space
// is no line of what is copied.
//
// Goes red if a row of space is copied as an empty line, or ends the
// paragraph it stands in front of before its text.
func TestSpacingScreenText(t *testing.T) {
	_, confDir := newTestSession(t)
	book := unevenBook(t)
	spaced, _ := spacedSession(t, confDir, book, "readerParagraphSpace = 2\nreaderMargin = 0\n", 80)
	plain, _ := spacedSession(t, t.TempDir(), book, "readerParagraphSpace = 0\nreaderMargin = 0\n", 80)

	// from a row of the long paragraph to the end of the book
	got, want := spaced.ScreenText(3, len(spaced.lines)), plain.ScreenText(3, len(plain.lines))
	if got != want {
		t.Errorf("copied with space:\n%q\nwithout:\n%q", got, want)
	}
	if strings.Contains(got, "\n\n") {
		t.Error("an empty line in what is copied")
	}

	// a screen that begins on a row of space
	top := spaceRow(t, spaced, 30)
	if text := spaced.ScreenText(top, 3); strings.HasPrefix(text, "\n") || text == "" {
		t.Errorf("a screen from a row of space copies %q", text)
	}
}

// A search never stops on a row of space and marks nothing in one; going on
// from a screen whose top or second row is a row of space finds the match
// in the paragraph below it.
//
// Goes red if a match is put on a row of space, or a search that goes on
// skips the paragraph after a row of space.
func TestSpacingSearch(t *testing.T) {
	lines := []fbutils.Line{
		{Text: "One paragraph with zebra in it."},
		{Text: "Another with a zebra too."},
		{Text: "And a third, with zebra."},
	}
	rows, err := fbutils.FormatLayout(lines, fbutils.Layout{Width: 40, Space: 1})
	if err != nil {
		t.Fatal(err)
	}
	s := &Session{book: Book{parsed: lines}, lines: rows}
	if got := s.Search("zebra", false, 0); got.Outcome != SearchFound || got.Line != 2 {
		t.Fatalf("searched from the top: %+v, want found on row 2, the second paragraph", got)
	}
	for row, r := range rows {
		if r.Frame.IsRule() {
			continue
		}
		if got := s.SearchAgain(false, row); got.Line < len(rows) && rows[got.Line].Frame.IsRule() {
			t.Errorf("from row %d: found on row %d, a row of space", row, got.Line)
		}
	}
	// from the row of space above the third paragraph, backwards
	if got := s.SearchAgain(true, 3); got.Outcome != SearchFound || got.Line != 2 {
		t.Errorf("backwards from the row of space at 3: %+v, want row 2", got)
	}
	for i, m := range s.SearchMarks(0, len(rows)) {
		if rows[i].Frame.IsRule() && m != nil {
			t.Errorf("row of space %d has marks %v", i, m)
		}
		if !rows[i].Frame.IsRule() && m == nil {
			t.Errorf("row %d of a paragraph with a match has no marks", i)
		}
	}
}

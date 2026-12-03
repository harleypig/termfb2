package app

import (
	"fmt"
	"testing"
)

// The place in a book across one page and two (issue #121), where the line
// at the top begins inside a wrapped paragraph: a place with an offset that
// is not 0. TestTwoPagesKeepThePlace reads a third of the way into the
// uneven book, which is one of its short paragraphs at both widths, so its
// place has offset 0 and a line found from the paragraph alone passes it.
//
// Goes red if a resize finds the line from the paragraph without the offset,
// or by proportion of the lines (both land on another line of the long
// paragraph, and checkHolds says so), and if the place saved at Finish or
// read back at the next start is not the paragraph and offset (the next
// start then opens at the paragraph's first line, or elsewhere).
func TestTwoPagesKeepAPlaceInsideAParagraph(t *testing.T) {
	for _, useDb := range []bool{true, false} {
		for _, w := range [][2]int{{200, 100}, {100, 200}} {
			t.Run(fmt.Sprintf("library %v, width %d then %d", useDb, w[0], w[1]), func(t *testing.T) {
				_, confDir := newTestSession(t)
				book := unevenBook(t)

				s, view := startAt(t, confDir, book, useDb, w[0])
				if pages, _, _ := PageLayout(s.conf.Pages, w[0], s.conf.MaxPageWidth, s.conf.Margin); view.Pages != pages {
					t.Fatalf("at %d: %d pages, want %d", w[0], view.Pages, pages)
				}
				// line 10 is in the long first paragraph at 98 and at 100
				const line = 10
				s.ReaderMoved(line, view.Lines)
				place := s.rowPlace(line)
				if place.Offset == 0 || s.lines[line-1].Line != place.Paragraph {
					t.Fatalf("line %d holds %+v, want a place inside a wrapped paragraph", line, place)
				}

				s.ReaderResized(w[1], 20)
				checkHolds(t, s, place, "resized")
				s.ReaderResized(w[0], 20)
				if s.position != line {
					t.Errorf("back at %d the reader is at line %d, want %d", w[0], s.position, line)
				}
				s.ReaderResized(w[1], 20)

				if err := s.Finish(); err != nil {
					t.Fatalf("Finish: %v", err)
				}
				again, _ := startAt(t, confDir, "", useDb, w[0])
				checkHolds(t, again, place, "closed at the other width, opened at the first")
				if again.position != line {
					t.Errorf("opened again at %d the reader is at line %d, want %d", w[0], again.position, line)
				}
			})
		}
	}
}

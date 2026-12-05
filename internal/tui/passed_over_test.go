package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/harleypig/termreader/internal/app"
	"github.com/harleypig/termreader/internal/common"
	"github.com/harleypig/termreader/internal/testsupport"
)

// The notice of -show-passed-over in the reader (#190, decision 5): a book
// that opens says on the bottom line what of its styles was passed over,
// cut to the width, until the next key; the first book and one opened from
// the library alike. Without the option nothing is said.

// cascadeOpening is how the notice of epub-style-cascade begins: the count
// of what was passed over, and the first of it.
const cascadeOpening = "styles: 2 passed over, first: OEBPS/cascade.css: 2 selectors"

// openPassedOver opens epub-style-cascade, which has a missing stylesheet
// and selectors not read yet, at cols x rows, the session told to say what
// was passed over where tell is set (as -show-passed-over tells it). The
// library holds records, whose books are others.
func openPassedOver(t *testing.T, cols, rows int, conf string, tell bool, records []common.BookRecord, others []bookOptions) *shown {
	t.Helper()
	o := bookOptions{cols: cols, rows: rows, conf: conf, file: "book.epub",
		fb2: testsupport.BuildKind(t, "epub-style-cascade").Data, records: records, others: others}
	s := &shown{t: t}
	var book *app.Book
	s.conf, s.session, book = newSession(t, o)
	if tell {
		s.session.TellPassedOver()
	}
	// read again as the program reads it once told
	book, err := app.ReadBookLooks(book.FileName, s.session.ReadsForm())
	if err != nil {
		t.Fatal(err)
	}
	s.path = book.FileName
	if s.display, err = startDisplay(s.conf, s.session, book, cols, rows); err != nil {
		t.Fatal(err)
	}
	timer := saveTimer
	t.Cleanup(func() { saveTimer = timer })
	saveTimer = func(time.Duration) tea.Cmd { return nil }
	return s
}

// The notice at the start, at two widths: the count and the first part
// kept, the rest cut with dots to the width; gone with the next key. With
// the looks part off it is said too (the form is read for it). Without the
// option, nothing.
//
// Falsifier: the session not told (main not calling TellPassedOver is the
// program's, pinned in cmd/termreader), the notice not in the first view
// (restorePlace), the count after the reason where a narrow line loses
// it, the notice kept after a key.
func TestPassedOverNoticeAtTheStart(t *testing.T) {
	for _, c := range []struct {
		cols, rows int
		conf       string
	}{{80, 24, ""}, {27, 17, ""}, {80, 24, "readerBookStyles = off\n"}} {
		s := openPassedOver(t, c.cols, c.rows, c.conf, true, nil, nil)
		got := s.bottomText()
		room := c.cols - 2
		want, _ := cut(cascadeOpening, room-len(titleEllipsis), s.display.cells)
		if !strings.HasPrefix(got, want) || !strings.HasSuffix(got, titleEllipsis) || len([]rune(got)) > room {
			t.Errorf("%dx%d %q: the bottom line is %q, want %q cut to %d with dots", c.cols, c.rows, c.conf, got, cascadeOpening, room)
		}
		if c.cols >= 27 && !strings.HasPrefix(got, "styles: 2 passed over") {
			t.Errorf("%dx%d: the count is cut off: %q", c.cols, c.rows, got)
		}
		s.press("Down")
		if after := s.bottomText(); strings.Contains(after, "passed over") {
			t.Errorf("%dx%d: after a key the bottom line still says %q", c.cols, c.rows, after)
		}
	}

	s := openPassedOver(t, 80, 24, "", false, nil, nil)
	if got := s.bottomText(); strings.Contains(got, "passed over") {
		t.Errorf("without the option the bottom line says %q", got)
	}
}

// A book opened from the library says it as well, when the option was
// given; the first book says nothing here, having nothing passed over.
//
// Falsifier: the library's open not reading the form (openBook without
// ReadsForm) or dropping the notice it tells (as the guessed place,
// TestPlaceNoticeForABookFromTheLibrary).
func TestPassedOverNoticeFromTheLibrary(t *testing.T) {
	records := []common.BookRecord{{FilePath: "cascade.epub", FirstName: "Ann", LastName: "Cascade", Title: "Cascading",
		Added: "2021-05-05T10:00:00Z"}}
	others := []bookOptions{{file: "cascade.epub", fb2: testsupport.BuildKind(t, "epub-style-cascade").Data}}
	for _, conf := range []string{"", "readerBookStyles = off\n"} {
		s := openPassedOver(t, 80, 24, conf, true, records, others)
		s.press("Down")
		s.press("F2")
		if !s.display.libraryOpen {
			t.Fatal("F2 did not open the library")
		}
		row := -1
		for i, r := range s.rows() {
			if strings.Contains(strings.Join(r, " "), "Cascading") {
				row = i
			}
		}
		if row < 0 {
			t.Fatalf("no row of Cascading: %q", s.rows())
		}
		for range row {
			s.press("Down")
		}
		s.press("Enter")
		if s.display.libraryOpen {
			t.Fatal("Enter did not open the book")
		}
		if got := s.bottomText(); !strings.HasPrefix(got, cascadeOpening) {
			t.Errorf("%q: the bottom line of the book from the library is %q, want %q first", conf, got, cascadeOpening)
		}
	}
}

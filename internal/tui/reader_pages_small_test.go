package tui

import (
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/app"
	"github.com/harleypig/termreader/internal/common"
	"github.com/harleypig/termreader/internal/db"
)

// In a terminal that is too small the reader draws a notice and none of the
// book, so no line of it counts as shown: not for the percentage of the
// title, and not for whether the book is at its end or completed when its
// place is saved. Once the terminal is large enough again what counts is
// what is drawn then. Two pages made this reach the end of a book from a
// place one page does not (issue #121); one page counted the rows it did
// not draw as well.

// savedRecord ends the session and returns the record the library has of
// the book of the test.
func (s *shown) savedRecord() common.BookRecord {
	s.t.Helper()
	if err := s.session.Finish(); err != nil {
		s.t.Fatal(err)
	}
	library, err := db.InitDb(s.conf.Dir())
	if err != nil {
		s.t.Fatal(err)
	}
	b, found := library.BookByFilePath(s.path)
	if !found {
		s.t.Fatalf("the book %s is not in the library", s.path)
	}
	return b
}

// wantNotAtEnd fails the test if a record is at the end of its book or
// completed, or is not at line.
func (s *shown) wantNotAtEnd(b common.BookRecord, line int) {
	s.t.Helper()
	if b.LineLast != line || b.AtEnd || b.Completed != "" || b.Percent() == 100 {
		s.t.Errorf("record at line %d, at the end %v, completed %q, %d%%; want line %d, not at the end", b.LineLast, b.AtEnd, b.Completed, b.Percent(), line)
	}
}

// The long book read at line 96 of 120 at 80x24, and the terminal made
// 200x16: two pages of 14 rows would reach the end from there, but the
// terminal is too small and shows none of them. Made 80x24 again, the
// reader is where it was, at the same percentage.
//
// Goes red if the session is told the rows of a terminal that is too small:
// the title says 100% and the record is completed at line 96.
func TestTooSmallTwoPagesShowNothingOfTheBook(t *testing.T) {
	s := openBook(t, bookOptions{conf: "useDb=1\n"})
	for s.display.book.top < 96 {
		s.press("Down")
	}
	if got := s.display.book.title; !strings.HasPrefix(got, "[80%] ") {
		t.Fatalf("title at line 96 = %q, want 80%%", got)
	}

	s.resize(wideCols, 16)
	if !s.display.tooSmall() || s.display.book.pages != 2 {
		t.Fatalf("at %dx16 too small %v, %d pages; want too small, 2 pages", wideCols, s.display.tooSmall(), s.display.book.pages)
	}
	if got := s.display.book.title; !strings.HasPrefix(got, "[80%] [97/120] ") {
		t.Errorf("title in a terminal that is too small = %q, want 80%% at line 97", got)
	}

	s.resize(80, 24)
	s.wantAt(96)
	if got := s.display.book.title; !strings.HasPrefix(got, "[80%] ") {
		t.Errorf("title made large enough again = %q, want 80%%", got)
	}

	s.resize(wideCols, 16)
	s.wantNotAtEnd(s.savedRecord(), 96)
}

// A book that is opened in a terminal that is already too small, near its
// end, and closed there is not completed, and its place does not move: with
// two pages and with one.
//
// Goes red if the session is told the rows of a terminal that is too small:
// the record is completed and at the end.
func TestTooSmallFromTheStartIsNotRead(t *testing.T) {
	for _, tt := range []struct {
		name       string
		cols, rows int
		line       int
	}{
		{"two pages", wideCols, 16, 100},
		{"one page", 80, 16, 110},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := openBook(t, bookOptions{
				cols: tt.cols, rows: tt.rows, conf: "useDb=1\n",
				records: []common.BookRecord{{FilePath: "book.fb2", LineLast: tt.line, LineTotal: longBookLines}},
			})
			if !s.display.tooSmall() || s.display.book.top != tt.line {
				t.Fatalf("at %dx%d too small %v at line %d; want too small at line %d", tt.cols, tt.rows, s.display.tooSmall(), s.display.book.top, tt.line)
			}
			if strings.HasPrefix(s.display.book.title, "[100%] ") {
				t.Errorf("title opened too small = %q, want less than 100%%", s.display.book.title)
			}
			s.wantNotAtEnd(s.savedRecord(), tt.line)
		})
	}
}

// The save while reading that falls due while the terminal is too small,
// at line 96 in 200x16, where two pages would reach the end: the place is
// saved, and not at the end, as the save at the end does there (#160, the
// session's half is app.TestSaveWhileReadingShowingNothing).
//
// Goes red if the display tells the session the rows of a terminal that is
// too small (drawnRowsOf), or if the timer's end saves nothing while the
// notice is shown.
func TestTooSmallSaveWhileReading(t *testing.T) {
	t.Cleanup(app.SaveAtOnce())
	s := openBook(t, bookOptions{conf: "useDb=1\n"})
	for s.display.book.top < 96 {
		s.press("Down")
	}
	s.resize(wideCols, 16)
	if !s.display.tooSmall() || s.display.book.pages != 2 {
		t.Fatalf("at %dx16 too small %v, %d pages; want too small, 2 pages", wideCols, s.display.tooSmall(), s.display.book.pages)
	}

	s.send(saveDue{})
	library, err := db.InitDb(s.conf.Dir())
	if err != nil {
		t.Fatal(err)
	}
	b, found := library.BookByFilePath(s.path)
	if !found {
		t.Fatalf("the book %s is not in the library", s.path)
	}
	s.wantNotAtEnd(b, 96)
	if _, due := s.session.SaveWait(); due {
		t.Error("after the timer ended a save is still due")
	}
}

package tui

import (
	"slices"
	"strings"
	"testing"

	cf "github.com/harleypig/termreader/internal/config"
	"github.com/harleypig/termreader/internal/db"
)

// End shows the last page (issue #112), and the last line on the screen is
// the end of the book: the title shows 100%, the book is completed when its
// place is saved, and the library shows it done. The line in the title and
// the place saved are the line at the top.

func TestEndAloneReadsTheBookToItsEnd(t *testing.T) {
	s := openBook(t, bookOptions{conf: "useDb=1\n"})
	s.press("End")

	top := longBookLines + endMarkerGap + 1 - s.display.textRows() + spaceRows(s.display.textRows(), cf.DefaultEndSpace)
	if got := s.title(); !strings.HasPrefix(got, "[100%] ") {
		t.Errorf("title after End = %q, want 100%%", got)
	}
	s.wantAt(top)

	// F2 saves the place before the library opens
	s.press("F2")
	if !s.display.libraryOpen {
		t.Fatal("F2 did not open the library")
	}
	done := slices.Index(s.header(), "Done")
	if done < 0 {
		t.Fatalf("the library has no Done column: %q", s.header())
	}
	if got := s.column(done); got != "100%" {
		t.Errorf("Done = %q, want 100%%", got)
	}
}

// beforeTheEnd returns the line at the top of the reader when the last line
// of the book is one row below its last row.
func (s *shown) beforeTheEnd() int {
	return longBookLines - s.display.textRows() - 1
}

// Above the place where the last line comes onto the screen the book is not
// at its end; one line down it is.
func TestLineBeforeTheEnd(t *testing.T) {
	s := openBook(t, bookOptions{})
	s.press("End")
	for s.display.book.top > s.beforeTheEnd() {
		s.press("Up")
	}
	if got := s.title(); strings.HasPrefix(got, "[100%] ") {
		t.Errorf("title with the last line below the screen = %q, want less than 100%%", got)
	}
	s.wantAt(s.beforeTheEnd())

	s.press("Down")
	if got := s.title(); !strings.HasPrefix(got, "[100%] ") {
		t.Errorf("title with the last line in the last row = %q, want 100%%", got)
	}
}

// Making the window higher can bring the last line onto the screen, and
// lower take it off again: the title follows.
func TestResizeBringsTheEndOnScreen(t *testing.T) {
	s := openBook(t, bookOptions{})
	s.press("End")
	for s.display.book.top > s.beforeTheEnd() {
		s.press("Up")
	}
	if strings.HasPrefix(s.title(), "[100%] ") {
		t.Fatalf("title with the last line below the screen = %q", s.title())
	}
	s.resize(80, 40)
	if got := s.title(); !strings.HasPrefix(got, "[100%] ") {
		t.Errorf("title in a higher window = %q, want 100%%", got)
	}
	s.resize(80, 24)
	if got := s.title(); strings.HasPrefix(got, "[100%] ") {
		t.Errorf("title in the window as it was = %q, want less than 100%%", got)
	}
}

// A book that fits the window shows 100% as soon as it is open, and its
// record is at 100% too. A key that tries to move in it, End or Down at the
// end, has it completed when the place is saved; opening it and leaving does
// not.
func TestBookThatFitsTheWindowIsCompletedByAKey(t *testing.T) {
	short := []string{"One.", "Two."}
	tests := []struct {
		name      string
		keys      []string
		completed bool
	}{
		{"opened and left", nil, false},
		{"End", []string{"End"}, true},
		{"Up at the first line", []string{"Up"}, true},
		{"the help", []string{"F1", "Escape"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := openBook(t, bookOptions{conf: "useDb=1\n", paragraphs: short})
			if got := s.title(); !strings.HasPrefix(got, "[100%] [1/2] ") {
				t.Errorf("title of a book that fits = %q, want 100%% at line 1", got)
			}
			s.press(tt.keys...)
			if err := s.session.Finish(); err != nil {
				t.Fatal(err)
			}

			library, err := db.InitDb(s.conf.Dir())
			if err != nil {
				t.Fatal(err)
			}
			b, found := library.BookByFilePath(s.path)
			if !found {
				t.Fatalf("the book %s is not in the library", s.path)
			}
			if got := b.Completed != ""; got != tt.completed || b.LineLast != 0 || b.Percent() != 100 {
				t.Errorf("record = %+v, want line 0 at 100%% and completed %v", b, tt.completed)
			}
		})
	}
}

package tui

import (
	"fmt"
	"strings"
	"testing"
	"unicode"

	"github.com/charmbracelet/x/ansi"
	"github.com/harleypig/termreader/internal/app"
	cf "github.com/harleypig/termreader/internal/config"
	"github.com/harleypig/termreader/internal/fb2text"
)

// The line at the top of the reader as the setting has it (readerTopLine,
// issue #165), drawn in the frame.

// A line of several parts that is too long for the window is cut at its
// right end, as the default line is: the last part gives way first.
func TestTopLineCutToTheWindow(t *testing.T) {
	s := openBook(t, bookOptions{
		cols: 30, rows: 17, first: "Ann", last: "Bee", title: "A Title Long Enough",
		paragraphs: []string{"One.", "Two."},
		conf:       "readerTopLine = %{title} | %{percent}%% | %{author}\n",
	})
	if got, want := s.screen()[0], "╔A Title Long Enough | 100...╗"; got != want {
		t.Errorf("the top line is %q, want %q", got, want)
	}

	s = openBook(t, bookOptions{
		cols: 30, rows: 17, first: "Ann", last: "Bee", title: "A Title Long Enough",
		paragraphs: []string{"One.", "Two."},
		conf:       "readerTopLine = pages percent author title\n",
	})
	if got, want := s.screen()[0], "╔[1/1] [100%] A.Bee - A Ti...╗"; got != want {
		t.Errorf("the top line is %q, want %q", got, want)
	}
}

// A control character in a book's title or author does not reach the
// terminal through a pattern: the line is made plain as the default is. The
// book's description is given as it is, since the reader of an FB2 file
// already leaves most such characters out, and so would hide the check.
func TestTopLinePatternKeepsControlCharacters(t *testing.T) {
	conf := &cf.Config{}
	if err := conf.SetOption("readerTopLine=<%{title}> %(by %{author}%)"); err != nil {
		t.Fatal(err)
	}
	info := fb2text.BookInfo{FirstName: "Ann", LastName: "B\x1b[31mee", Title: "C\x07\u009b2J\tx"}
	title := app.ReaderTopLine(conf.TopLine, 0, 10, 20, info)
	if !strings.Contains(title, "\x1b") {
		t.Fatalf("the line %q lost the escape before it was drawn; the test checks nothing", title)
	}

	screen := newCanvas(60, 3, ansi.WcWidth, nil)
	screen.window(0, 0, 60, 3, title, frameOnTop, false)
	top, _, _ := strings.Cut(screen.String(), "\n")
	if strings.ContainsFunc(top, unicode.IsControl) {
		t.Errorf("a control character of the book reaches the terminal: %q", top)
	}
	if want := "╔<C  2J x> by A.B [31mee"; !strings.HasPrefix(top, want) {
		t.Errorf("the top line is %q, want it to begin %q", top, want)
	}
}

// pageCount reads the line "%{pages}|%{percent}" off the top of the screen:
// the screen the counter shows, out of how many, and the percent.
//
// — agent-authored
func pageCount(t *testing.T, s *shown) (at, of, percent int) {
	t.Helper()
	if _, err := fmt.Sscanf(s.title(), "%d/%d|%d", &at, &of, &percent); err != nil {
		t.Fatalf("the top line %q is not pages|percent: %v", s.title(), err)
	}
	return at, of, percent
}

// bookOfLines opens a book of exactly lines one-line paragraphs at 80 by
// rows, with conf.
//
// — agent-authored
func bookOfLines(t *testing.T, lines, rows int, conf string) *shown {
	t.Helper()
	paragraphs := make([]string, lines)
	for i := range paragraphs {
		paragraphs[i] = fmt.Sprintf("Line %03d.", i+1)
	}
	s := openBook(t, bookOptions{cols: 80, rows: rows, conf: conf, paragraphs: paragraphs})
	if len(s.lines) != lines {
		t.Fatalf("the book has %d lines, want %d", len(s.lines), lines)
	}
	return s
}

// pressToTheEnd presses PageDown until the text stops at the last position
// of the book and checks the claim the counter makes to a user at every
// press: one press moves it on by one, it shows its last screen exactly at
// the last position (and not a press before or after, #227), the percent is
// 100 there, and how many it says are left is how many presses it takes. It
// returns how many presses that was.
//
// — agent-authored
func pressToTheEnd(t *testing.T, s *shown) int {
	t.Helper()
	at, of, _ := pageCount(t, s)
	last := s.display.lastPageTop()
	presses := 0
	for s.display.book.top < last {
		if at == of {
			t.Fatalf("after %d presses the counter shows %d/%d at line %d: last screen before the last position %d",
				presses, at, of, s.display.book.top, last)
		}
		s.press("PageDown")
		presses++
		nextAt, nextOf, _ := pageCount(t, s)
		if nextOf != of || nextAt != at+1 {
			t.Fatalf("press %d took the counter from %d/%d to %d/%d", presses, at, of, nextAt, nextOf)
		}
		at = nextAt
		if presses > 1000 {
			t.Fatal("the end is never reached")
		}
	}
	if _, _, percent := pageCount(t, s); at != of || percent != 100 {
		t.Fatalf("at the last position after %d presses the counter shows %d/%d at %d%%", presses, at, of, percent)
	}
	return presses
}

// The page counter against the real page key, not its arithmetic: pressed
// from the first screen to the last it counts the presses, with one page and
// with two, for a book whose last position is exactly where a press lands
// and one whose last position is a line past it (one press more). 80x24
// shows 22 rows: one page moves 21, two pages show 44 and move 43. The last
// position is the last line, five empty rows, the marker and two rows of
// readerEndSpace (#227), so a book of rows-8 lines stops at its first line.
// Goes red if a press is not one screen of the counter, if the counter
// reaches its last screen before or after the last position, or if the
// count is off by one at a boundary.
//
// — agent-authored
func TestTopLinePageCounterCountsThePresses(t *testing.T) {
	const conf = "readerTopLine = %{pages}|%{percent}\n"
	const below = endMarkerGap + 1 + 2
	tests := []struct {
		name         string
		pages        string
		lines, total int
	}{
		{"one page, ends where a press lands", "readerPages = one\n", 22 - below + 3*21, 4},
		{"one page, a line past it", "readerPages = one\n", 22 - below + 3*21 + 1, 5},
		{"two pages, ends where a press lands", "readerPages = two\n", 44 - below + 2*43, 3},
		{"two pages, a line past it", "readerPages = two\n", 44 - below + 2*43 + 1, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := bookOfLines(t, tt.lines, 24, tt.pages+conf)
			if at, of, _ := pageCount(t, s); at != 1 || of != tt.total {
				t.Fatalf("at the start the counter shows %d/%d, want 1/%d", at, of, tt.total)
			}
			if presses := pressToTheEnd(t, s); presses != tt.total-1 {
				t.Errorf("%d presses reached the end, want %d", presses, tt.total-1)
			}
		})
	}
}

// After a resize in the middle of the book the counter still counts the
// presses that are left: whatever screen it says it is on, the presses to
// the end are how many it says are left. Goes red if the counter is worked
// out for the old size, or for a top line a press from the new size cannot
// reach.
//
// — agent-authored
func TestTopLinePageCounterAfterResize(t *testing.T) {
	for _, pages := range []string{"readerPages = one\n", "readerPages = two\n"} {
		t.Run(strings.TrimSpace(pages), func(t *testing.T) {
			s := bookOfLines(t, 200, 24, pages+"readerTopLine = %{pages}|%{percent}\n")
			s.press("PageDown", "PageDown")
			s.resize(80, 31)
			at, of, _ := pageCount(t, s)
			if presses := pressToTheEnd(t, s); presses != of-at {
				t.Errorf("after the resize the counter showed %d/%d and %d presses reached the end", at, of, presses)
			}
		})
	}
}

// A pattern whose line is too long for the window, with wide characters
// where it is cut: the line keeps the width of the window, no wide character
// is cut in half, and the cell a wide character could not fill is frame.
// At 30 columns the title has 28 cells, 25 before the dots: "ab" and eleven
// two-cell characters are 24, and a twelfth would be 26. Goes red if the cut
// counts characters instead of cells, or lets the line run past the frame.
//
// — agent-authored
func TestTopLineCutAtWideCharacters(t *testing.T) {
	s := openBook(t, bookOptions{
		cols: 30, rows: 17, title: strings.Repeat("書", 20),
		paragraphs: []string{"One.", "Two."},
		conf:       "readerTopLine = ab%{title}\n",
	})
	top := s.screen()[0]
	if want := "╔ab" + strings.Repeat("書", 11) + "...═╗"; top != want {
		t.Errorf("the top line is %q, want %q", top, want)
	}
	if width := ansi.StringWidth(top); width != 30 {
		t.Errorf("the top line is %d cells wide, want 30", width)
	}
}

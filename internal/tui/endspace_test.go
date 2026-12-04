package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/app"
	cf "github.com/harleypig/termreader/internal/config"
	"github.com/harleypig/termreader/internal/db"
)

// The end of a book is one place (readerEndSpace, issue #227): no key, page
// key, turn of the wheel, click, search, entry of the table of contents,
// saved place or resize puts a line at the top past the last position, and
// End goes exactly there. At that position the end line stands
// readerEndSpace percent of a page's rows of text above the bottom of its
// page.

// longBookEnd is the last position of the long book at 80x24 with
// readerEndSpace at its default: the last line, five empty rows and the
// marker in the 22 rows of text, two rows (10% of 22) above the bottom.
const longBookEnd = longBookLines + endMarkerGap + 1 - 22 + 2

// endSpaces are the values the tests try: none, the default and the most.
var endSpaces = []int{0, 10, 50}

// endSizes are the terminals the tests try: the usual one, the smallest
// one, two pages, and two pages in the lowest terminal.
var endSizes = []struct {
	name       string
	cols, rows int
	conf       string
	pages      int
}{
	{"80x24", 80, 24, "", 1},
	{"smallest", app.MinTerminalWidth, app.MinTerminalHeight, "", 1},
	{"two pages", wideCols, wideRows, "", 2},
	{"two pages, low", 60, app.MinTerminalHeight, "readerPages = two\n", 2},
}

// spaceRows is the number of empty rows readerEndSpace = percent leaves
// below the end line on a page of rows rows, worked out here from the
// issue's words: the share rounded to the nearest row, halves up, and one
// row at least above 0.
func spaceRows(rows, percent int) int {
	if percent == 0 {
		return 0
	}
	return max((rows*percent+50)/100, 1)
}

// endLineRow returns the page and the row on it that show the end line
// (the default text), or -1 and -1 where none does.
func (s *shown) endLineRow() (page, row int) {
	s.t.Helper()
	for p := range s.display.book.pages {
		for r, text := range s.pageText(p) {
			if strings.TrimSpace(text) == endMarker {
				return p, r
			}
		}
	}
	return -1, -1
}

// untilStill presses a key, or does what move does, until the line at the
// top stops moving, and returns that line. It fails the test if the line
// passes last on the way.
func (s *shown) untilStill(name string, last int, move func()) int {
	s.t.Helper()
	for range 2 * longBookLines {
		before := s.display.book.top
		move()
		if s.display.book.top > last {
			s.t.Fatalf("%s: the line at the top is %d, past the last position %d", name, s.display.book.top, last)
		}
		if s.display.book.top == before {
			return before
		}
	}
	s.t.Fatalf("%s: the text never stops moving", name)
	return -1
}

// endConf returns the settings file of a size and readerEndSpace = percent.
func endConf(size string, percent int) string {
	return size + fmt.Sprintf("readerEndSpace = %d\n", percent)
}

// Every way of moving on stops at one last position, End goes there, and
// the end line stands readerEndSpace of a page's rows above the bottom
// there: at 80x24, in the smallest terminal and on two pages, at 0, 10 and
// 50.
//
// The last position and the space are worked out with spaceRows, the
// program's own sum written again, so what this test alone pins is that
// every way of moving stops where End goes; TestEndSpaceRowsByHand holds
// the sum itself, by hand.
//
// Goes red if a page key, the arrow keys, half a page, the wheel or a click
// still scroll on to the last line of the book, if End goes elsewhere than
// they stop, or if the space below the end line is not the share of a
// page's rows.
func TestEndSpaceOneLastPosition(t *testing.T) {
	ways := []struct {
		name string
		move func(s *shown)
	}{
		{"Page Down", func(s *shown) { s.press("PageDown") }},
		{"Space", func(s *shown) { s.press("Space") }},
		{"f", func(s *shown) { s.press("f") }},
		{"a held Down", func(s *shown) { s.press("Down") }},
		{"j", func(s *shown) { s.press("j") }},
		{"half a page", func(s *shown) { s.press("C-d") }},
		{"d", func(s *shown) { s.press("d") }},
		{"the wheel", func(s *shown) { s.click(65, 10, 5) }},
		{"a click at the bottom", func(s *shown) { s.click(0, 10, s.display.height) }},
		{"G", func(s *shown) { s.press("G") }},
	}
	for _, size := range endSizes {
		for _, percent := range endSpaces {
			t.Run(fmt.Sprintf("%s %d%%", size.name, percent), func(t *testing.T) {
				s := openBook(t, bookOptions{cols: size.cols, rows: size.rows, conf: endConf(size.conf, percent)})
				if s.display.book.pages != size.pages {
					t.Fatalf("%d pages, want %d", s.display.book.pages, size.pages)
				}
				rows := s.display.textRows()
				space := spaceRows(rows, percent)

				s.press("End")
				last := s.display.book.top
				if want := s.display.book.lines + endMarkerGap + 1 - size.pages*rows + space; last != want {
					t.Errorf("End puts line %d at the top, want %d", last, want)
				}
				page, row := s.endLineRow()
				if page != size.pages-1 || rows-1-row != space {
					t.Errorf("after End the end line is in row %d of page %d, %d rows above the bottom; want page %d and %d rows",
						row, page, rows-1-row, size.pages-1, space)
				}

				for _, way := range ways {
					s.press("Home")
					if got := s.untilStill(way.name, last, func() { way.move(s) }); got != last {
						t.Errorf("%s stops at line %d, End at %d", way.name, got, last)
					}
					s.press("End")
					if s.display.book.top != last {
						t.Errorf("End after %s moves the text to %d, want it to stay at %d", way.name, s.display.book.top, last)
					}
				}
			})
		}
	}
}

// The rows left empty below the end line at the last position, written out
// by hand from the issue's words for terminals whose share falls on the
// edges of the rounding: a page of rows-2 rows of text, the share rounded
// to the nearest row with halves up, at least one row above 0%. The other
// tests take the share from spaceRows, which is the program's own sum
// written again; this one is where a misreading shared by both shows.
//
// Goes red if the share is rounded down (17 rows at 10% leaves 1, not 2;
// 17 at 50% leaves 7, not 8), rounded up (24 at 10% leaves 3), counted over
// the terminal rather than the text (24 at 50% leaves 12), or if a share
// below one row is dropped (24 at 1% leaves 0).
func TestEndSpaceRowsByHand(t *testing.T) {
	cases := []struct {
		rows, percent, empty int
	}{
		{24, 0, 0},
		{24, 1, 1},  // 0.22 of a row: one at least
		{24, 10, 2}, // the issue's own example: 2.2
		{24, 50, 11},
		{17, 10, 2}, // 1.5: halves up
		{17, 50, 8}, // 7.5: halves up
		{18, 10, 2}, // 1.6
		{18, 30, 5}, // 4.8
	}
	for _, c := range cases {
		s := openBook(t, bookOptions{cols: 80, rows: c.rows, conf: endConf("", c.percent)})
		s.press("End")
		page, row := s.endLineRow()
		if page < 0 {
			t.Errorf("%d rows, %d%%: no end line after End", c.rows, c.percent)
			continue
		}
		if got := s.display.textRows() - 1 - row; got != c.empty {
			t.Errorf("%d rows, %d%%: %d empty rows below the end line, want %d", c.rows, c.percent, got, c.empty)
		}
	}
}

// A book that fits the screen with its end line does not scroll, whatever
// readerEndSpace says: End, Page Down, Down and the wheel leave its first
// line at the top.
//
// Goes red if the space is added to a book that has no last screen to
// leave.
func TestEndSpaceShortBookDoesNotScroll(t *testing.T) {
	for _, percent := range endSpaces {
		for _, size := range endSizes {
			s := openBook(t, bookOptions{cols: size.cols, rows: size.rows, paragraphs: []string{"One.", "Two."},
				conf: endConf(size.conf, percent)})
			for _, key := range []string{"End", "PageDown", "Down", "C-d"} {
				s.press(key)
				if s.display.book.top != 0 {
					t.Errorf("%s %d%%: %s moves a short book to line %d", size.name, percent, key, s.display.book.top)
				}
			}
			s.click(65, 10, 5)
			if s.display.book.top != 0 {
				t.Errorf("%s %d%%: the wheel moves a short book to line %d", size.name, percent, s.display.book.top)
			}
		}
	}
}

// A damaged book's notice stands between its last line and the end line,
// and the last position counts its rows: the end line stands the share of
// the rows above the bottom, and Page Down stops where End goes.
//
// Goes red if the notice's rows are left out of the last position.
func TestEndSpaceDamagedBook(t *testing.T) {
	for _, size := range endSizes {
		for _, percent := range endSpaces {
			s := openBook(t, bookOptions{cols: size.cols, rows: size.rows, cut: true, conf: endConf(size.conf, percent)})
			rows := s.display.textRows()
			notice := len(s.display.noticeRows())
			if notice == 0 {
				t.Fatalf("%s: the damaged book has no notice", size.name)
			}
			s.press("End")
			last := s.display.book.top
			// the space is cut where it would take the book's last line off
			// the screen: TestEndSpaceKeepsTheLastLineOnTheScreen
			want := s.display.book.lines + notice + endMarkerGap + 1 - size.pages*rows + spaceRows(rows, percent)
			cut := want > s.display.book.lines-1
			if cut {
				want = s.display.book.lines - 1
			}
			if last != want {
				t.Errorf("%s %d%%: End puts line %d at the top, want %d", size.name, percent, last, want)
			}
			// on the last page, the share of the rows above its bottom: in
			// the lowest terminal with two pages and 50% too, where the last
			// row of the notice is still on the right page (row 1 of 15)
			if page, row := s.endLineRow(); !cut && (page != size.pages-1 || rows-1-row != spaceRows(rows, percent)) {
				t.Errorf("%s %d%%: the end line is in row %d of page %d, want %d rows above the bottom of page %d",
					size.name, percent, row, page, spaceRows(rows, percent), size.pages-1)
			}
			s.press("Home")
			if got := s.untilStill("Page Down", last, func() { s.press("PageDown") }); got != last {
				t.Errorf("%s %d%%: Page Down stops at %d, End at %d", size.name, percent, got, last)
			}
		}
	}
}

// In the smallest terminal at 50% a damaged book's notice and the gap take
// so many rows that the whole space would put the book's last line above
// the top at the last position (#160). The space is cut so that the last
// line stays in the top row there, End from the top goes to it, and the
// book is read to its end: 100% in the title and completed when saved.
//
// Goes red if the space is added in full, which leaves the reader at the
// last position with none of the book's lines on the screen.
func TestEndSpaceKeepsTheLastLineOnTheScreen(t *testing.T) {
	cols, rows := app.MinTerminalWidth, app.MinTerminalHeight
	s := openBook(t, bookOptions{cols: cols, rows: rows, cut: true, conf: endConf("useDb = 1\n", 50)})
	notice := len(s.display.noticeRows())
	full := s.display.book.lines + notice + endMarkerGap + 1 - s.display.shownRows() + spaceRows(s.display.textRows(), 50)
	if full <= s.display.book.lines-1 {
		t.Fatalf("with %d rows of notice the full space keeps the last line on the screen; the test needs a longer notice", notice)
	}

	s.press("End")
	if got, want := s.display.book.top, s.display.book.lines-1; got != want {
		t.Errorf("End puts line %d at the top, want the last line of the book, %d", got, want)
	}
	s.press("Home")
	if got := s.untilStill("Page Down", s.display.book.lines-1, func() { s.press("PageDown") }); got != s.display.book.lines-1 {
		t.Errorf("Page Down stops at line %d, want %d", got, s.display.book.lines-1)
	}
	if !strings.HasPrefix(s.title(), "[100%]") {
		t.Errorf("at the last position the title is %q, want the book at 100%%", s.title())
	}
	// Finish tells that the book is damaged; the place is saved all the same
	_ = s.session.Finish()
	library, err := db.InitDb(s.conf.Dir())
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := library.BookByFilePath(s.path); b.Percent() != 100 || b.Completed == "" {
		t.Errorf("saved at the last position the record is at %d%%, completed %q; want 100%% and completed", b.Percent(), b.Completed)
	}

	// Opened again, the book is where it was left: its last line in the
	// top row. The program is started as reopen does, but without its
	// Finish, which reports the damaged book a second time.
	//
	// Goes red if the place saved at the book's last line is no place in
	// the book (seen red with the session's place of a line taking the last
	// line for one outside the book): the book opens at its first line. That
	// is what a place saved past the last line did by hand before this cut
	// (#160): Completed, and opened again at 0%.
	c, err := cf.InitConfigIn(s.conf.Dir())
	if err != nil {
		t.Fatal(err)
	}
	unspaced(c)
	session := app.NewSession(c)
	book, err := app.ReadBook(session.ChooseBook(s.path))
	if err != nil {
		t.Fatal(err)
	}
	if err := session.OpenLibrary(); err != nil {
		t.Fatal(err)
	}
	again, err := startDisplay(c, session, book, cols, rows)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := again.book.top, again.book.lines-1; got != want {
		t.Errorf("opened again the book is at line %d, want where it was left, its last line %d", got, want)
	}
}

// The page counter reaches its total exactly at the last position, and not
// one line before it; the percent is 100 once the last line of the book is
// on the screen, as it was (the issue's third comment).
//
// Goes red if the counter's last screen is still the one that brings the
// last line onto the screen, or if the percent waits for the last position.
func TestEndSpacePageCounter(t *testing.T) {
	for _, size := range endSizes {
		for _, percent := range endSpaces {
			s := openBook(t, bookOptions{cols: size.cols, rows: size.rows,
				conf: endConf(size.conf, percent) + "readerTopLine = <%{pages}> %{percent}%%\n"})
			s.press("End")
			last := s.display.book.top
			total := strings.SplitN(strings.Trim(strings.Fields(s.title())[0], "<>"), "/", 2)
			if len(total) != 2 || total[0] != total[1] {
				t.Errorf("%s %d%%: at the last position the title is %q, want the counter at its total", size.name, percent, s.title())
			}
			s.press("Up")
			if counter := strings.Fields(s.title())[0]; strings.Trim(counter, "<>") == total[0]+"/"+total[1] {
				t.Errorf("%s %d%%: one line above the last position the counter is %s already", size.name, percent, counter)
			}
			// the first line at the top that shows the last line of the book
			shown := s.display.shownRows()
			s.press("Home")
			for s.display.book.top+shown < s.display.book.lines {
				s.press("Down")
			}
			if s.display.book.top < last && !strings.HasSuffix(s.title(), " 100%") {
				t.Errorf("%s %d%%: with the last line on the screen the title is %q, want 100%%", size.name, percent, s.title())
			}
		}
	}
}

// A search stops at the last position: a match in the last screen is shown
// on it, not at the top, and n goes on from that match, through every match
// after it, and round to the first, as it does elsewhere; N goes back
// through them.
//
// Goes red if a match brings its line to the top past the last position,
// or if n, searching on from the line at the top, finds the same match
// again and again in the last screen.
func TestEndSpaceSearch(t *testing.T) {
	for _, percent := range endSpaces {
		s := openBook(t, bookOptions{conf: endConf("", percent)})
		s.press("End")
		last := s.display.book.top
		s.press("Home")

		// Paragraph 110 to 119, the lines 109 to 118: all of them in the
		// last screen
		first := min(109, last)
		s.press("/")
		s.enter("Paragraph 11")
		if s.display.book.top != first {
			t.Errorf("%d%%: the first match puts line %d at the top, want %d", percent, s.display.book.top, first)
		}
		for n := 2; n <= 10; n++ {
			s.press("n")
			if s.display.book.top > last || s.display.search.notice != "" {
				t.Fatalf("%d%%: match %d: line %d at the top, the bottom line %q", percent, n, s.display.book.top, s.display.search.notice)
			}
		}
		s.press("n")
		if s.display.search.notice != noticeWrappedForward || s.display.book.top != first {
			t.Errorf("%d%%: the eleventh n: line %d at the top, the bottom line %q; want the first match again and %q",
				percent, s.display.book.top, s.display.search.notice, noticeWrappedForward)
		}

		// back from the last match: N goes through the nine before it
		s.press("N")
		if s.display.search.notice != noticeWrappedBackward {
			t.Errorf("%d%%: N from the first match: the bottom line %q, want %q", percent, s.display.search.notice, noticeWrappedBackward)
		}
		for n := 9; n >= 1; n-- {
			s.press("N")
			if s.display.search.notice != "" {
				t.Fatalf("%d%%: N to match %d: the bottom line %q", percent, n, s.display.search.notice)
			}
		}
		if s.display.book.top != first {
			t.Errorf("%d%%: N back to the first match: line %d at the top, want %d", percent, s.display.book.top, first)
		}
	}
}

// The edges of a search into the last screen, at 80x24 with the default
// share (the last position is line 106; line n-1 reads "Paragraph 0nn",
// so "Paragraph 11" matches the lines 109 to 118 only, all in the last
// screen): a backward search from the top that wraps round to the very
// last line; N from the top going back into the last screen, through it,
// and round again from its first match; a new
// search while the match gone to is remembered, which goes on from that
// match; and the same search after the text has moved, which goes on from
// the line at the top again.
//
// Goes red if a wrapped search brings the last line to the top, if N in
// the last screen finds the same match again rather than the one before
// it, if a new search starts from the line at the top while the reader
// still shows the match it went to, or if the match is still remembered
// after the text moved.
func TestEndSpaceSearchEdges(t *testing.T) {
	s := openBook(t, bookOptions{})
	s.press("End")
	last := s.display.book.top
	if last != longBookEnd {
		t.Fatalf("the last position is %d, want %d", last, longBookEnd)
	}

	// the very last line, found backward from the top by going round
	s.press("Home", "?")
	s.enter("Paragraph 120")
	if s.display.book.top != last || s.display.search.notice != noticeWrappedBackward || s.display.search.match != 119 {
		t.Errorf("? from the top to the last line: line %d at the top, match %d, bottom line %q; want %d, 119 and %q",
			s.display.book.top, s.display.search.match, s.display.search.notice, last, noticeWrappedBackward)
	}
	// n goes on backward, as ? did, round to the same match
	s.press("n")
	if s.display.book.top != last || s.display.search.match != 119 || s.display.search.notice != noticeWrappedBackward {
		t.Errorf("n on the only match: line %d at the top, match %d, bottom line %q; want %d, 119 and %q",
			s.display.book.top, s.display.search.match, s.display.search.notice, last, noticeWrappedBackward)
	}

	// N from the top goes round into the last screen, then back through it
	s.press("/")
	s.enter("Paragraph 11")
	s.press("Home", "N")
	if s.display.search.match != 118 || s.display.book.top != last || s.display.search.notice != noticeWrappedBackward {
		t.Errorf("N from the top: match %d, line %d at the top, bottom line %q; want 118, %d and %q",
			s.display.search.match, s.display.book.top, s.display.search.notice, last, noticeWrappedBackward)
	}
	for want := 117; want >= 109; want-- {
		s.press("N")
		if s.display.search.match != want || s.display.search.notice != "" {
			t.Fatalf("N in the last screen: match %d, bottom line %q; want %d and none", s.display.search.match, s.display.search.notice, want)
		}
	}
	// nothing before the first of them: N goes round again, from inside
	// the last screen to inside it
	s.press("N")
	if s.display.search.match != 118 || s.display.book.top != last || s.display.search.notice != noticeWrappedBackward {
		t.Errorf("N from the first match: match %d, line %d at the top, bottom line %q; want 118, %d and %q",
			s.display.search.match, s.display.book.top, s.display.search.notice, last, noticeWrappedBackward)
	}

	// a new search while a match in the last screen is remembered goes on
	// from that match, not from the line at the top
	s.press("/")
	s.enter("Paragraph 115")
	s.press("/")
	s.enter("Paragraph 11")
	if s.display.search.match != 115 || s.display.book.top != last {
		t.Errorf("a new search from the match on line 114: match %d, line %d at the top; want 115 and %d",
			s.display.search.match, s.display.book.top, last)
	}

	// once the text has moved, the search goes on from the line at the top
	s.press("Up")
	if s.display.search.atMatch {
		t.Error("the text moved and the match is still remembered")
	}
	s.press("/")
	s.enter("Paragraph 11")
	if s.display.search.match != 109 || s.display.book.top != last {
		t.Errorf("a search after a move from line %d: match %d, line %d at the top; want 109 and %d",
			last-1, s.display.search.match, s.display.book.top, last)
	}
}

// The table of contents goes to an entry in the last screen by showing that
// screen: the line at the top is the last position, not the entry's.
//
// Goes red if an entry brings its line to the top past the last position.
func TestEndSpaceContents(t *testing.T) {
	for _, percent := range endSpaces {
		s := manyChapters(t, 40, bookOptions{conf: endConf("", percent)})
		s.press("End")
		last := s.display.book.top
		s.press("Home", "t", "End", "Enter")
		if s.display.contentsOpen {
			t.Fatal("the table is still open")
		}
		if s.display.book.top != last {
			t.Errorf("%d%%: the last entry puts line %d at the top, want the last position %d", percent, s.display.book.top, last)
		}
		if !strings.Contains(strings.Join(s.text(), "\n"), "Chapter 40") {
			t.Errorf("%d%%: the last entry is not on the screen", percent)
		}
	}
}

// An entry gone to in the last screen is the entry the reader is in, though
// its line is not at the top: the title names it, and the table opens with
// it selected, until the text moves. Then the entry is the one of the line
// at the top again, as everywhere else.
//
// Goes red if the reader names the chapter of the line at the top (the one
// before) right after going to the last entry, or if it keeps naming the
// entry gone to after the text has moved.
func TestEndSpaceContentsNamesTheEntryGoneTo(t *testing.T) {
	for _, percent := range endSpaces {
		s := manyChapters(t, 40, bookOptions{conf: endConf("readerTopLine = chapter\n", percent)})
		s.press("t", "End", "Enter")
		if got := s.session.CurrentEntry(); got != 39 {
			t.Errorf("%d%%: after the last entry the reader is in entry %d, want 39", percent, got)
		}
		if got := s.title(); got != "Chapter 40" {
			t.Errorf("%d%%: after the last entry the title is %q, want %q", percent, got, "Chapter 40")
		}
		s.press("t")
		s.selectedEntry(39)
		s.press("Escape")

		// a key that cannot move the text keeps it
		s.press("End")
		if got := s.session.CurrentEntry(); got != 39 {
			t.Errorf("%d%%: after End at the last position the reader is in entry %d, want 39", percent, got)
		}

		s.press("Up", "Down")
		if got := s.session.CurrentEntry(); got == 39 {
			t.Errorf("%d%%: after the text moved the reader is still in the entry gone to", percent)
		}
	}
}

// Two entries both in the last screen: going to one, then to the other,
// names each in turn, and the table opens on the one gone to last; after
// the text has moved the table opens on the entry of the line at the top.
//
// Goes red if the second entry gone to is not remembered over the first
// (the text does not move between them, so nothing else tells them apart),
// or if the table opens on a remembered entry after the text moved.
func TestEndSpaceContentsTwoEntriesInTheLastScreen(t *testing.T) {
	s := manyChapters(t, 40, bookOptions{conf: "readerTopLine = chapter\n"})
	s.press("End")
	last := s.display.book.top
	s.press("Home", "t", "End", "Up", "Enter")
	if s.display.book.top != last || s.title() != "Chapter 39" {
		t.Fatalf("entry 39: line %d at the top, title %q; want the last position %d and Chapter 39 (is it in the last screen?)",
			s.display.book.top, s.title(), last)
	}
	s.press("t", "End", "Enter")
	if s.display.book.top != last || s.title() != "Chapter 40" {
		t.Errorf("then entry 40: line %d at the top, title %q; want %d and Chapter 40", s.display.book.top, s.title(), last)
	}
	s.press("t")
	s.selectedEntry(39)
	s.press("Escape", "Up", "t")
	if top := s.session.CurrentEntry(); top >= 38 {
		t.Errorf("after a line up the reader is in entry %d, want the one of the line at the top", top)
	}
	s.selectedEntry(s.session.CurrentEntry())
}

// A size at which the book fits the screen holds it at its first line, and
// going back to the size before brings back the place it was at: holding
// the text back does not move the place (the Windows console hands on
// every size of a quick series of resizes, TestResizeManyTimesAtOnce).
//
// Goes red if the hold at the large size moves the place to the first line.
func TestEndSpaceResizeKeepsThePlace(t *testing.T) {
	s := manyChapters(t, 10, bookOptions{})
	s.press("Down", "Down", "Down")
	if s.display.book.top != 3 {
		t.Fatalf("three lines down the line at the top is %d", s.display.book.top)
	}
	s.resize(80, 200)
	if s.display.book.top != 0 {
		t.Fatalf("at 200 rows the book does not fit: line %d at the top", s.display.book.top)
	}
	s.resize(80, 24)
	if s.display.book.top != 3 {
		t.Errorf("back at 80x24 the line at the top is %d, want 3", s.display.book.top)
	}
}

// reopen starts the program again on the book of s, with its settings
// directory and the settings file conf, as Run does.
func reopen(t *testing.T, s *shown, cols, rows int, conf string) *shown {
	t.Helper()
	if err := s.session.Finish(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.conf.Dir(), "termreader.conf"), []byte(conf), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := cf.InitConfigIn(s.conf.Dir())
	if err != nil {
		t.Fatal(err)
	}
	unspaced(c)
	session := app.NewSession(c)
	book, err := app.ReadBook(session.ChooseBook(s.path))
	if err != nil {
		t.Fatal(err)
	}
	if err := session.OpenLibrary(); err != nil {
		t.Fatal(err)
	}
	d, err := startDisplay(c, session, book, cols, rows)
	if err != nil {
		t.Fatal(err)
	}
	return &shown{t: t, display: d, session: session, conf: c, path: s.path}
}

// A book saved at a line past the last position opens at the last
// position, and that does not count as a move: nothing falls due to be
// saved, and the book is read to its end as it was when it was saved.
//
// Goes red if the saved line is put at the top as it is, or if holding it
// back starts the save timer.
func TestEndSpaceSavedPlacePastTheEnd(t *testing.T) {
	s := openBook(t, bookOptions{conf: "useDb = 1\nreaderEndSpace = 50\n"})
	s.press("End")
	saved := s.display.book.top

	again := reopen(t, s, 80, 24, "useDb = 1\nreaderEndSpace = 0\n")
	last := again.display.lastPageTop()
	if last >= saved {
		t.Fatalf("the last position at 0%% is %d, not before the saved line %d", last, saved)
	}
	if again.display.book.top != last {
		t.Errorf("the book opens at line %d, want the last position %d", again.display.book.top, last)
	}
	if _, due := again.session.SaveWait(); due {
		t.Error("opening the book counts as a move: a save is due")
	}
	if !strings.HasPrefix(again.title(), "[100%]") {
		t.Errorf("the title is %q, want the book at 100%%", again.title())
	}

	// Left without a key, the place saved at the end of the program is the
	// one it was opened at, not the line held at: back at 50% it opens
	// where it was left. (The program saves at its end whether or not the
	// reader moved, so a hold that wrote the line held at would lose the
	// place to one run at a smaller share or in a taller terminal.)
	third := reopen(t, again, 80, 24, "useDb = 1\nreaderEndSpace = 50\n")
	if third.display.book.top != saved {
		t.Errorf("left without a key and opened at 50%% again, the book is at line %d, want %d where it was left", third.display.book.top, saved)
	}

	again.press("Down")
	if again.display.book.top != last {
		t.Errorf("Down moves the book to %d, past the last position %d", again.display.book.top, last)
	}
}

// A terminal made taller pulls the line at the top back to the new last
// position; made lower again it shows the place the reader was at, here
// the end of the book as before: the hold does not move the place
// (TestResizeManyTimesAtOnce, where the Windows console hands on every size
// of a series). Neither counts as a move.
//
// Goes red if a resize leaves the line at the top past the last position,
// or if the taller terminal loses the place.
func TestEndSpaceResize(t *testing.T) {
	for _, percent := range endSpaces {
		s := openBook(t, bookOptions{conf: endConf("", percent)})
		s.press("End")
		low := s.display.book.top

		s.resize(80, 40)
		high := s.display.lastPageTop()
		if s.display.book.top != high || high >= low {
			t.Errorf("%d%%: at 80x40 line %d is at the top, want the last position %d (before %d)", percent, s.display.book.top, high, low)
		}
		if page, row := s.endLineRow(); page != 0 || s.display.textRows()-1-row != spaceRows(s.display.textRows(), percent) {
			t.Errorf("%d%%: at 80x40 the end line is in row %d", percent, row)
		}
		s.resize(80, 24)
		if s.display.book.top != low {
			t.Errorf("%d%%: back at 80x24 line %d is at the top, want %d where it was", percent, s.display.book.top, low)
		}
	}
}

// The settings screen lists readerEndSpace after readerEndMark, and a
// change there moves the last position at once: a larger share lets the
// book scroll further, a smaller one pulls it back.
//
// Goes red if the row is missing or out of place, or if the reader keeps
// the old last position.
func TestEndSpaceOnTheSettingsScreen(t *testing.T) {
	s := openBook(t, bookOptions{})
	s.press("End")
	before := s.display.book.top
	s.press("s")
	list := s.display.settings.list
	if n := len(list); n < 2 || list[n-1].Name != "readerEndSpace" || list[n-2].Name != "readerEndMark" {
		t.Fatalf("the last two settings are not readerEndMark and readerEndSpace: %+v", list[max(len(list)-2, 0):])
	}
	s.selectSetting("readerEndSpace", "")
	s.press("0", "Enter")
	if got := s.setting("readerEndSpace").Value; got != "0" {
		t.Fatalf("readerEndSpace is %q, want 0", got)
	}
	if want := before - spaceRows(s.display.textRows(), 10); s.display.book.top != want || s.display.lastPageTop() != want {
		t.Errorf("at 0%% line %d is at the top and the last position is %d, want both %d", s.display.book.top, s.display.lastPageTop(), want)
	}

	// Holding the text back does not move the place: a larger share again
	// shows the line the reader was at, as a resize does.
	for _, percent := range []string{"50", "10"} {
		s.selectSetting("readerEndSpace", "")
		s.press(percent[:1], percent[1:], "Enter")
		if got := s.setting("readerEndSpace").Value; got != percent {
			t.Fatalf("readerEndSpace is %q, want %s", got, percent)
		}
		if s.display.book.top != before {
			t.Errorf("at %s%% line %d is at the top, want %d where it was", percent, s.display.book.top, before)
		}
	}
}

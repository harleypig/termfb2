package app

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/harleypig/termreader/internal/common"
	cf "github.com/harleypig/termreader/internal/config"
	fbutils "github.com/harleypig/termreader/internal/fb2text"
	"github.com/harleypig/termreader/internal/testsupport"
)

// What the line at the top of the reader shows (readerTopLine, issue #165).

// topLineFor is the line at the top for the setting line with the page
// counter counting to the last line (lastLineTop), as for a reader that
// draws nothing below the book, and no chapter. The program has no such
// function: the session counts to the last position the display gives it
// (#160).
//
// — agent-authored
func topLineFor(line cf.TopLine, topLine, totalLines, rows int, info fbutils.BookInfo) string {
	return readerTopLine(line, topLine, totalLines, lastLineTop(totalLines, rows), rows, info, "")
}

// titleFor is the default line at the top of a reader that shows no rows.
//
// — agent-authored
func titleFor(topLine, totalLines int, info fbutils.BookInfo) string {
	return topLineFor(cf.TopLine{}, topLine, totalLines, 0, info)
}

// oldReaderPageTitle is the default line as it was before the setting, written
// out again here rather than called, so that the default of the setting is
// compared with the line it replaced and not with itself.
//
// — agent-authored
func oldReaderPageTitle(topLine, totalLines, rows int, info fbutils.BookInfo) string {
	if totalLines <= 0 {
		return fmt.Sprintf("[0%%] [0/0] %s", oldTitleForBook(info))
	}

	percent := common.PercentRead(topLine, totalLines)
	if common.LastLineShown(topLine, totalLines, rows) {
		percent = 100
	}

	return fmt.Sprintf("[%v%%] [%v/%v] %s", percent, topLine+1, totalLines, oldTitleForBook(info))
}

// oldTitleForBook is the book's part of oldReaderPageTitle, as the program
// wrote it before the setting: the initial and the last name, a dash and
// the title, the dash also where the author or the title is missing. The
// program no longer has it (#160); it is the old line's reference only.
//
// — agent-authored
func oldTitleForBook(info fbutils.BookInfo) string {
	author := info.LastName
	if info.FirstName != "" {
		r, _ := utf8.DecodeRuneInString(info.FirstName)
		author = string(r) + "." + info.LastName
	}
	return author + " - " + info.Title
}

func TestOldTitleForBook(t *testing.T) {
	tests := []struct {
		name string
		info fbutils.BookInfo
		want string
	}{
		{"full name", fbutils.BookInfo{FirstName: "Jane", LastName: "Doe", Title: "Sample"}, "J.Doe - Sample"},
		{"no first name", fbutils.BookInfo{LastName: "Doe", Title: "Sample"}, "Doe - Sample"},
		{"non-ASCII initial", fbutils.BookInfo{FirstName: "Лев", LastName: "Толстой", Title: "Война и мир"}, "Л.Толстой - Война и мир"},
		{"no author", fbutils.BookInfo{Title: "Sample"}, " - Sample"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := oldTitleForBook(tt.info); got != tt.want {
				t.Errorf("oldTitleForBook() = %q, want %q", got, tt.want)
			}
		})
	}
}

// defaultLine is oldReaderPageTitle without the dash where the book lacks
// the author or the title: the default line since #160, which shows no
// stray " - ". The author is taken from the old line, so the two can only
// differ by the dash.
//
// — agent-authored
func defaultLine(topLine, totalLines, rows int, info fbutils.BookInfo) string {
	old := oldReaderPageTitle(topLine, totalLines, rows, info)
	position := strings.TrimSuffix(old, " "+oldTitleForBook(info))
	author, _ := strings.CutSuffix(oldTitleForBook(info), " - "+info.Title)

	var shown []string
	for _, part := range []string{author, info.Title} {
		if part != "" {
			shown = append(shown, part)
		}
	}
	if len(shown) == 0 {
		return position
	}
	return position + " " + strings.Join(shown, " - ")
}

// topLineOf reads value as the setting.
func topLineOf(t *testing.T, value string) cf.TopLine {
	t.Helper()
	conf := &cf.Config{}
	if err := conf.SetOption("readerTopLine=" + value); err != nil {
		t.Fatal(err)
	}
	return conf.TopLine
}

// The default, and the plain list written for it, are the line the reader
// always had, byte for byte, except that a book without an author (or a
// title) has no stray dash; the pattern written for the old line is that
// line, dash and all: with and without an author, with only a first or a
// last name, a long title, at the start, the middle and the end of the
// book, a book that fits the window, and no book.
func TestReaderTopLineDefaultIsTheOldLine(t *testing.T) {
	infos := []fbutils.BookInfo{
		{FirstName: "Jane", LastName: "Doe", Title: "Sample"},
		{LastName: "Doe", Title: "Sample"},
		{FirstName: "Jane", Title: "Sample"},
		{Title: "Sample"},
		{FirstName: "Жанна", LastName: "Доу", Title: "Образец"},
		{FirstName: "Jane", LastName: "Doe", Title: "A Very Long Title That Is Much Wider Than Any Window Could Be, And Then Some"},
		{},
	}
	cases := []struct{ top, total, rows int }{
		{0, 200, 0}, {0, 200, 20}, {1, 200, 20}, {99, 200, 20}, {179, 200, 20},
		{180, 200, 20}, {198, 200, 0}, {199, 200, 0}, {199, 200, 20},
		{0, 1, 0}, {0, 10, 20}, {0, 0, 20}, {5, 0, 0}, {-1, 0, 0},
	}
	// the reader is in a chapter, which the old line never showed: so the
	// test goes red if chapter is added to the default
	for _, s := range defaultSettings(t) {
		for _, info := range infos {
			for _, c := range cases {
				want := s.want(c.top, c.total, c.rows, info)
				if got := readerTopLine(s.setting, c.top, c.total, lastLineTop(c.total, c.rows), c.rows, info, "Chapter Three"); got != want {
					t.Errorf("%s, %+v at %d of %d, %d rows: %q, want %q", s.name, info, c.top, c.total, c.rows, got, want)
				}
			}
		}
	}
}

// The tests of the display and the terminal tests take the default line
// from testsupport.ReaderTitle, which is written out apart from the
// program; it is the program's default line for every book and place here.
// Goes red if either of the two changes without the other.
func TestTestsupportReaderTitleIsTheDefault(t *testing.T) {
	infos := []fbutils.BookInfo{
		{FirstName: "Jane", LastName: "Doe", Title: "Sample"},
		{LastName: "Doe", Title: "Sample"},
		{FirstName: "Jane", Title: "Sample"},
		{Title: "Sample"},
		{FirstName: "Jane", LastName: "Doe"},
		{FirstName: "Жанна", LastName: "Доу", Title: "Образец"},
		{},
	}
	cases := []struct{ top, total, rows int }{
		{0, 200, 0}, {0, 200, 20}, {1, 200, 20}, {99, 200, 20}, {179, 200, 20},
		{180, 200, 20}, {199, 200, 0}, {0, 1, 0}, {0, 10, 20}, {0, 0, 20}, {5, 0, 0},
	}
	for _, info := range infos {
		for _, c := range cases {
			want := topLineFor(cf.TopLine{}, c.top, c.total, c.rows, info)
			if got := testsupport.ReaderTitle(c.top, c.total, c.rows, info.FirstName, info.LastName, info.Title); got != want {
				t.Errorf("%+v at %d of %d, %d rows: testsupport.ReaderTitle = %q, the program's line %q", info, c.top, c.total, c.rows, got, want)
			}
		}
	}
}

// defaultSettings are the default, the plain list written for it, and the
// pattern written for the old line, each with the line it gives.
func defaultSettings(t *testing.T) []struct {
	name    string
	setting cf.TopLine
	want    func(topLine, totalLines, rows int, info fbutils.BookInfo) string
} {
	return []struct {
		name    string
		setting cf.TopLine
		want    func(topLine, totalLines, rows int, info fbutils.BookInfo) string
	}{
		{"no setting", cf.TopLine{}, defaultLine},
		{"the list", topLineOf(t, "percent lines author title"), defaultLine},
		{"the pattern", topLineOf(t, "[%{percent}%%] [%{lines}] %{author} - %{title}"), oldReaderPageTitle},
	}
}

// The page counter: a screen is one press of a page key, all the rows shown
// less one, and the last screen is the one that shows the last line.
func TestPageCounter(t *testing.T) {
	tests := []struct {
		name             string
		top, total, rows int
		want             string
	}{
		// 100 lines, 20 rows: a press moves 19, and 5 presses from the top
		// reach line 95, the first top that shows line 100
		{"one page, the first screen", 0, 100, 20, "1/6"},
		{"one page, the second screen", 19, 100, 20, "2/6"},
		{"one page, a middle screen", 57, 100, 20, "4/6"},
		{"one page, moved by lines", 10, 100, 20, "2/6"},
		{"one page, before the last", 76, 100, 20, "5/6"},
		{"one page, the last line just shown", 80, 100, 20, "6/6"},
		{"one page, the last screen", 95, 100, 20, "6/6"},
		{"one page, the last line at the top", 99, 100, 20, "6/6"},
		// two pages of 20 rows show 40: a press moves 39
		{"two pages, the first screen", 0, 100, 40, "1/3"},
		{"two pages, a middle screen", 39, 100, 40, "2/3"},
		{"two pages, the last screen", 78, 100, 40, "3/3"},
		// 120 lines: 80 to go at 39 a press is 3 presses, at 40 it would be 2
		{"two pages, a press keeps a line", 0, 120, 40, "1/4"},
		{"two pages, before the last", 78, 120, 40, "3/4"},
		{"two pages, the last line just shown", 80, 120, 40, "4/4"},
		{"a book that fits", 0, 10, 20, "1/1"},
		{"one row", 3, 5, 1, "4/5"},
		{"no book", 0, 0, 20, "0/0"},
		{"too small to draw", 0, 100, 0, ""},
		{"too small, no book", 0, 0, 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pageCounter(tt.top, tt.total, lastLineTop(tt.total, tt.rows), tt.rows); got != tt.want {
				t.Errorf("pageCounter(%d, %d, %d) = %q, want %q", tt.top, tt.total, tt.rows, got, tt.want)
			}
		})
	}

	// without a last position from the display the counter is on the last
	// screen exactly when the percent is 100
	for top := range 100 {
		last := pageCounter(top, 100, lastLineTop(100, 20), 20) == "6/6"
		if last != common.LastLineShown(top, 100, 20) {
			t.Errorf("at line %d the counter is %q and the last line shown is %v", top, pageCounter(top, 100, lastLineTop(100, 20), 20), !last)
		}
	}
}

// With a last position past the first line that shows the last line (the
// end line and readerEndSpace below the book, issue #227), the counter
// reaches its total exactly there and not before; the screens are still
// one press of a page key each.
//
// Goes red if the counter counts to the last line rather than to the last
// position.
func TestPageCounterToTheLastPosition(t *testing.T) {
	// 100 lines on 20 rows, the end line six rows below and two rows under
	// it: the last position is 100+6-20+2 = 88, five presses of 19 from the
	// top
	for _, tt := range []struct {
		top  int
		want string
	}{
		{0, "1/6"}, {80, "5/6"}, {87, "5/6"}, {88, "6/6"},
	} {
		if got := pageCounter(tt.top, 100, 88, 20); got != tt.want {
			t.Errorf("pageCounter(%d, 100, 88, 20) = %q, want %q", tt.top, got, tt.want)
		}
	}
	// a book that fits: one screen
	if got := pageCounter(0, 10, 0, 20); got != "1/1" {
		t.Errorf("a book that fits: %q, want 1/1", got)
	}
}

// Every name of the setting has a value.
func TestTopLineValuesHasEveryName(t *testing.T) {
	values := topLineValues(0, 10, 0, 20, fbutils.BookInfo{}, "")
	for _, name := range cf.TopLineNames() {
		if _, ok := values[name]; !ok {
			t.Errorf("%s has no value", name)
		}
	}
	if len(values) != len(cf.TopLineNames()) {
		t.Errorf("values %v for names %v", values, cf.TopLineNames())
	}
}

// The setting in a session, with one page and with two: the title the view
// and a move give, and the page counter while the terminal is too small.
func TestSessionTopLine(t *testing.T) {
	for _, tt := range []struct {
		name     string
		settings string
		width    int
		shown    int
	}{
		{"one page", "readerPages = one\n", 100, 20},
		{"two pages", "readerPages = two\n", 198, 40},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, confDir := newTestSession(t)
			writeSettings(t, confDir, tt.settings+"readerTopLine = %{title} <%{pages}> %{percent}%%\n")
			s, view := startAt(t, confDir, unevenBook(t), false, tt.width)
			if view.Pages*20 != tt.shown {
				t.Fatalf("%d pages, want %d rows shown", view.Pages, tt.shown)
			}

			title := s.book.Info.Title
			pages := pageCounter(0, view.Lines, lastLineTop(view.Lines, tt.shown), tt.shown)
			if want := fmt.Sprintf("%s <%s> %d%%", title, pages, common.PercentRead(0, view.Lines)); view.Title != want {
				t.Errorf("the view's title is %q, want %q", view.Title, want)
			}
			if pages == "1/1" {
				t.Fatalf("the book fits the reader (%d lines); the test needs one longer", view.Lines)
			}

			moved := s.ReaderMoved(tt.shown-1, view.Lines)
			if want := fmt.Sprintf("<2/%s>", pages[2:]); !strings.Contains(moved, want) {
				t.Errorf("after one page the title is %q, want %s in it", moved, want)
			}

			small := s.ReaderResized(tt.width, 0)
			if want := fmt.Sprintf("%s <> %d%%", title, common.PercentRead(tt.shown-1, small.Lines)); small.Title != want {
				t.Errorf("too small to draw, the title is %q, want %q", small.Title, want)
			}
		})
	}
}

// The default is the old line (without its stray dash, defaultLine) also
// for descriptions the table above does not hold: text that looks like the pattern's own notation (a percent sign,
// %{...}, %( and %), braces), a " - " inside a name, wide and combining
// characters, a first name that is not valid UTF-8, a title that is empty
// while the author is not, and a title longer than any window. Goes red if
// the default reads a book's value as pattern, drops or adds a dash, or
// treats the first letter of a first name differently from the old line.
//
// — agent-authored
func TestReaderTopLineDefaultIsTheOldLineForOddBooks(t *testing.T) {
	infos := []fbutils.BookInfo{
		{FirstName: "Jane", LastName: "Doe", Title: "100% %{author} %("},
		{FirstName: "%(", LastName: "%{title}%)", Title: "50%"},
		{LastName: "Doe - Smith", Title: "Part - One"},
		{FirstName: "{Jane}", LastName: "{Doe}", Title: "{}"},
		{FirstName: "Jane", LastName: "Doe"},
		{LastName: "Doe"},
		{FirstName: "Jane"},
		{FirstName: "李", LastName: "小龍", Title: "書名 の 本"},
		{FirstName: "émile", LastName: "Zolá", Title: "Gérminal"},
		{FirstName: "\xff\xfeJane", LastName: "Doe", Title: "Bad bytes"},
		{FirstName: "Jane", LastName: "Doe", Title: strings.Repeat("Long title ", 60)},
	}
	for _, s := range defaultSettings(t) {
		for _, info := range infos {
			for _, c := range []struct{ top, total, rows int }{{0, 200, 20}, {180, 200, 20}, {0, 0, 20}} {
				want := s.want(c.top, c.total, c.rows, info)
				if got := topLineFor(s.setting, c.top, c.total, c.rows, info); got != want {
					t.Errorf("%s, %+v at %d of %d: %q, want %q", s.name, info, c.top, c.total, got, want)
				}
			}
		}
	}
}

// A book's own title and author are data, never pattern, through the
// function the reader calls: a title "100% %{author} %(" under %{title}
// shows that text and nothing more, and in a group it neither closes nor
// opens one. Goes red if a value is parsed again after it is put in.
//
// — agent-authored
func TestReaderTopLineBookValuesAreNotPattern(t *testing.T) {
	info := fbutils.BookInfo{FirstName: "Ann", LastName: "%)Bee%(", Title: "100% %{author} %("}
	tests := []struct{ setting, want string }{
		{"%{title}", "100% %{author} %("},
		{"%(by %{author}: %)%{title}", "by A.%)Bee%(: 100% %{author} %("},
		{"title", "100% %{author} %("},
		{"author title", "A.%)Bee%( - 100% %{author} %("},
	}
	for _, tt := range tests {
		if got := topLineFor(topLineOf(t, tt.setting), 0, 10, 20, info); got != tt.want {
			t.Errorf("readerTopLine = %q shows %q, want %q", tt.setting, got, tt.want)
		}
	}
}

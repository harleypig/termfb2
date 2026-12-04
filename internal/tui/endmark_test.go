package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/harleypig/termreader/internal/db"
)

// The line below the last line of a book (readerEndMark, issue #227): the
// default text, nothing, or a text of the user's, in the same row, in the
// middle of the page as the terminal counts cells. Its row is there
// whatever it says, so the rows of a book, the last place in it and what
// the session says of it do not depend on the setting.

// endMarkValues are the three kinds of value: the default, off and a text.
var endMarkValues = []struct{ name, conf, text string }{
	{"on", "", endMarker},
	{"off", "readerEndMark = off\n", ""},
	{"a text", "readerEndMark = * * *\n", "* * *"},
}

// endState is what the reader and the session say at the end of a book.
type endState struct {
	top, lastTop     int
	title            string
	saved, length    int
	percent          int
	completed        bool
	markerRowOnPage  int
	textRowsAndPages [2]int
}

// endOf opens a book with conf, presses End and returns what is shown and
// saved, the record of the library included.
func endOf(t *testing.T, o bookOptions) (*shown, endState) {
	t.Helper()
	o.conf = "useDb=1\n" + o.conf
	s := openBook(t, o)
	s.press("End")
	st := endState{
		top: s.display.book.top, lastTop: s.display.lastPageTop(), title: s.title(),
		markerRowOnPage:  s.display.markerRow(s.display.noticeRows()),
		textRowsAndPages: [2]int{s.display.textRows(), s.display.book.pages},
	}
	last := s.session.LastFileInfo()
	st.saved, st.length = last.Position, last.Length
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
	st.percent, st.completed = b.Percent(), b.Completed != ""
	return s, st
}

// The done-condition of #227: at the end of a short book (the line on the
// first page), of a long one, and of a long one on two pages, the last
// place, the line at the top (counters and percent), the place saved, the
// record's percent and "read to the end" are the same with the line on,
// off and with a text, and the row of the line is the same.
//
// The same holds at every readerEndSpace (the issue's second comment): the
// last place depends on that setting, and on the line not at all.
//
// Goes red if off drops the row of the line (the last place moves up by
// endMarkerGap+1 or the book reads differently), if a text of another
// length moves anything, or if readerEndSpace and readerEndMark together
// place the end differently from readerEndSpace alone.
func TestEndMarkChangesNothingButItsRow(t *testing.T) {
	short := []string{"One.", "Two."}
	for _, book := range []struct {
		name string
		o    bookOptions
	}{
		{"short", bookOptions{paragraphs: short}},
		{"long", bookOptions{}},
		{"long on two pages", bookOptions{cols: wideCols, rows: wideRows}},
	} {
		for _, percent := range endSpaces {
			t.Run(fmt.Sprintf("%s %d%%", book.name, percent), func(t *testing.T) {
				endMarkSame(t, book.o, fmt.Sprintf("readerEndSpace = %d\n", percent))
			})
		}
	}
}

// endMarkSame fails the test unless the end of the book of o, with the
// settings space, is the same with every value of readerEndMark.
func endMarkSame(t *testing.T, book bookOptions, space string) {
	t.Helper()
	var first endState
	for i, v := range endMarkValues {
		o := book
		o.conf = space + v.conf
		_, got := endOf(t, o)
		if !got.completed || got.percent != 100 {
			t.Errorf("%s: after End the book is at %d%%, completed %v; want 100%% and completed", v.name, got.percent, got.completed)
		}
		if got.top != got.lastTop {
			t.Errorf("%s: End puts line %d at the top, the last position is %d", v.name, got.top, got.lastTop)
		}
		if i == 0 {
			first = got
			continue
		}
		if got != first {
			t.Errorf("readerEndMark %s: %+v\nwant what on gives: %+v", v.name, got, first)
		}
	}
}

// What the row of the line shows: the default, nothing, or the text as it
// is written, in the middle of the page, at the end of a short book, of a
// long one and on two pages.
//
// Goes red if off still draws a text, if dashes are added to a text, or if
// the text is not in the middle of its row.
func TestEndMarkShowsItsText(t *testing.T) {
	for _, v := range endMarkValues {
		for _, book := range []struct {
			name string
			o    bookOptions
		}{
			{"short", bookOptions{paragraphs: []string{"One."}}},
			{"long", bookOptions{}},
			{"two pages", bookOptions{cols: wideCols, rows: wideRows}},
		} {
			t.Run(v.name+" "+book.name, func(t *testing.T) {
				o := book.o
				o.conf = v.conf
				s := openBook(t, o)
				s.press("End")
				page := s.display.book.pages - 1
				rows := s.pageText(page)
				row := s.display.markerRow(nil) - page*s.display.textRows()
				if row < 0 || row >= len(rows) {
					t.Fatalf("the row of the line, %d, is not on page %d", row, page)
				}
				want := ""
				if v.text != "" {
					want = strings.Repeat(" ", (s.display.book.pageWidth-len(v.text))/2) + v.text
				}
				if rows[row] != want {
					t.Errorf("row %d of page %d = %q, want %q", row, page, rows[row], want)
				}
				for i, text := range rows {
					if i != row && i > row-endMarkerGap && i < row && text != "" {
						t.Errorf("row %d above the line = %q, want it empty", i, text)
					}
				}
			})
		}
	}
}

// markRow opens the one-line book at cols x 24 with readerEndMark = value
// and returns the row of the line as the screen shows it, without the
// frame and without spaces at its end.
func markRow(t *testing.T, cols int, value string) (*shown, string) {
	t.Helper()
	s := openBook(t, bookOptions{cols: cols, rows: 24, paragraphs: []string{"One."}, conf: "readerEndMark = " + value + "\n"})
	return s, s.text()[1+endMarkerGap]
}

// Wide characters and a combining mark are centred by the cells they take,
// not by their bytes: "終わり" is nine bytes and six cells, "fin" with a
// combining acute is five bytes and three cells.
//
// Goes red if the text is centred by len or by runes.
func TestEndMarkCentredByCells(t *testing.T) {
	for _, tt := range []struct{ value, text string }{
		{"終わり", "終わり"},
		{"fín", "fín"},
		{"\"  fin  \"", "  fin  "},
	} {
		for _, cols := range []int{27, 30, 80, 81} {
			s, row := markRow(t, cols, tt.value)
			width := ansi.StringWidth(tt.text)
			want := strings.TrimRight(strings.Repeat(" ", (s.display.book.pageWidth-width)/2)+tt.text, " ")
			if row != want {
				t.Errorf("%q at %d columns: %q, want %q", tt.value, cols, row, want)
			}
		}
	}
}

// A text wider than the page is cut to it with three dots, as a title too
// wide is, in its one row: the row below it stays empty and the last place
// does not move.
//
// Goes red if the text runs into the frame, wraps into a second row, or
// changes how far the book scrolls.
func TestEndMarkWiderThanThePage(t *testing.T) {
	long := strings.Repeat("The end of it all, ", 8)
	for _, cols := range []int{27, 80} {
		s, row := markRow(t, cols, long)
		width := s.display.book.pageWidth
		if got := ansi.StringWidth(row); got != width || !strings.HasSuffix(row, titleEllipsis) {
			t.Errorf("at %d columns the line is %q, %d cells; want %d cells ending in %q", cols, row, got, width, titleEllipsis)
		}
		if below := s.text()[2+endMarkerGap]; below != "" {
			t.Errorf("at %d columns the row below the line is %q, want it empty", cols, below)
		}
		plain, _ := markRow(t, cols, "x")
		if s.display.lastPageTop() != plain.display.lastPageTop() {
			t.Errorf("at %d columns the last place is %d with the long text, %d with x", cols, s.display.lastPageTop(), plain.display.lastPageTop())
		}
	}
}

// A control character or an escape sequence in the text never reaches the
// terminal: each character a terminal takes for a command is a space, as
// in the title (plain).
//
// Goes red if the text is drawn as it is written.
func TestEndMarkControlCharacters(t *testing.T) {
	s, row := markRow(t, 80, "a\x1b[31mb\x07c\td")
	want := "a [31mb c d"
	if strings.TrimSpace(row) != want {
		t.Errorf("the line is %q, want %q in the middle", row, want)
	}
	if content := s.display.View().Content; strings.Contains(content, "\x1b[31m") || strings.Contains(content, "\x07") {
		t.Errorf("the escape sequence or the bell of the text reaches the terminal: %q", content)
	}
}

// The line is no part of the book: a search does not find its text, and c
// does not copy it.
//
// Goes red if the line is put into the lines of the book.
func TestEndMarkNotSearchedNorCopied(t *testing.T) {
	s := openBook(t, bookOptions{paragraphs: []string{"One.", "Two."}, conf: "readerEndMark = zebra crossing\n"})
	if !strings.Contains(strings.Join(s.text(), "\n"), "zebra crossing") {
		t.Fatal("the line is not on the screen")
	}
	if strings.Contains(s.display.screenText(), "zebra") {
		t.Errorf("c copies the line: %q", s.display.screenText())
	}
	s.press("/")
	s.enter("zebra")
	if got, want := s.bottomText(), noticeNotFound+"zebra"; got != want {
		t.Errorf("a search for the line's text: the bottom line is %q, want %q", got, want)
	}
}

// The settings screen lists readerEndMark after readerStyles: on and off
// are switched there and the reader follows at once; a text is shown as it
// is written and is left to the file.
//
// Goes red if the row is missing or out of place, if the switch does not
// reach the reader, or if a text is shown as on or changed by the screen.
func TestEndMarkOnTheSettingsScreen(t *testing.T) {
	s := settingsAt(t)
	list := s.display.settings.list
	if n := len(list); n < 3 || list[n-2].Name != "readerEndMark" || list[n-3].Name != "readerStyles" {
		t.Fatalf("readerEndMark is not after readerStyles, last but one: %+v", list[max(len(list)-3, 0):])
	}
	s.selectSetting("readerEndMark", "")
	if got := s.setting("readerEndMark").Value; got != "on" {
		t.Errorf("readerEndMark is listed as %q, want on", got)
	}
	// Enter opens the list of on and off (#231), on selected
	s.press("Enter", "Down", "Enter")
	if got := s.setting("readerEndMark").Value; got != "off" || s.display.book.endMark != "" {
		t.Errorf("after off from the list readerEndMark is %q and the reader shows %q; want off and nothing", got, s.display.book.endMark)
	}
	s.press("Enter", "Up", "Enter")
	if s.display.book.endMark != endMarker {
		t.Errorf("after on from the list the reader shows %q, want %q", s.display.book.endMark, endMarker)
	}

	s = openBook(t, bookOptions{conf: "readerEndMark = * * *\n"})
	s.press("s")
	s.selectSetting("readerEndMark", "")
	if !strings.Contains(strings.Join(s.screen(), "\n"), "* * *") {
		t.Errorf("the text is not on the screen:\n%s", strings.Join(s.screen(), "\n"))
	}
	// the open list shows the text as a row of its own, selected; taking
	// on is refused as Left and Right are (#231)
	s.press("Enter")
	if !strings.Contains(strings.Join(s.screen(), "\n"), "* * * (set in the file)") {
		t.Errorf("the open list does not show the text:\n%s", strings.Join(s.screen(), "\n"))
	}
	s.press("Down", "Enter")
	if got := s.setting("readerEndMark").Value; got != "* * *" || s.display.book.endMark != "* * *" {
		t.Errorf("on taken for a text: listed %q, shown %q; want the text left as it is", got, s.display.book.endMark)
	}
	if !strings.Contains(strings.Join(s.screen(), "\n"), "cannot change") {
		t.Errorf("on taken for a text says nothing:\n%s", strings.Join(s.screen(), "\n"))
	}
}

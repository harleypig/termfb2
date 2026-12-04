package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/harleypig/termreader/internal/app"
	cf "github.com/harleypig/termreader/internal/config"
)

// The styles of the text in the reader (#191): each stretch the session
// gives (app.Session.TextStyles) drawn in its look, under a search's mark,
// on one page and two, in a box, and as the setting says.

// stylesBody is a document with a paragraph for every kind of text, each
// "<what> <kind words> end." and so one row at 80 columns.
const stylesBody = "<p>Plain and <em>slanted thought</em> end.</p>" +
	"<p>Plain and <b>loud voice</b> end.</p>" +
	"<p>Plain and <b><em>loud thought</em></b> end.</p>" +
	"<p>Plain and <u>lined words</u> end.</p>" +
	"<p>Plain and <s>struck words</s> end.</p>" +
	"<p>Plain and <code>fixed words</code> end.</p>"

// longItalic is a paragraph with a stretch of italic long enough to wrap
// at any width, between plain words.
const longItalic = "<p>A long paragraph, set to fill its rows: <em>a stretch of slanted words that runs on over the end of a row and into the next one</em> and plain at its end.</p>"

// styledRuns returns every run of cells of a canvas drawn in the look of a
// style, in the order of the rows and the columns: "row:column:text|look",
// the look as the setting writes it.
func styledRuns(c *canvas) []string {
	looks := map[look]cf.Look{}
	for style, l := range c.textLooks {
		looks[l] = style
	}

	var runs []string
	for y := range c.height {
		var run strings.Builder
		start, current := 0, lookTerminal
		flush := func() {
			if current != lookTerminal {
				runs = append(runs, fmt.Sprintf("%d:%d:%s|%s", y, start, run.String(), looks[current]))
			}
			run.Reset()
			current = lookTerminal
		}
		for x := range c.width {
			cell := c.at(x, y)
			l := cell.look
			if _, ok := looks[l]; !ok {
				l = lookTerminal
			}
			if l != current {
				flush()
				start, current = x, l
			}
			run.WriteString(cell.text)
		}
		flush()
	}
	return runs
}

// columnOf returns the column of the screen text begins in on row y, every
// character before it one cell wide, and fails the test where it is not.
func columnOf(s *shown, y int, text string) int {
	s.t.Helper()
	row := s.screen()[y]
	at := strings.Index(row, text)
	if at < 0 {
		s.t.Fatalf("%q is not on row %d: %q", text, y, row)
	}
	return len([]rune(row[:at]))
}

// runTexts returns the texts and looks of runs, without their places.
func runTexts(runs []string) []string {
	out := make([]string, len(runs))
	for i, r := range runs {
		_, rest, _ := strings.Cut(r, ":")
		_, out[i], _ = strings.Cut(rest, ":")
	}
	return out
}

// Every kind in its default look, on its own words and in its cells: the
// words after "Plain and ", from the page's left plus that, and nothing
// else on the screen in a style. A look is the text's colours with its
// attributes: with textColor yellow, italic text is yellow and italic.
//
// Goes red if a stretch is not drawn, drawn in the wrong look or a cell
// off, or if a look drops the colours of the text.
func TestReaderStylesEveryLook(t *testing.T) {
	s := openBoxBook(t, bookOptions{conf: "textColor = yellow\n"}, stylesBody)
	c := s.drawn()
	left := columnOf(s, 1, "slanted thought")
	want := []string{
		fmt.Sprintf("1:%d:slanted thought|italic", left),
		fmt.Sprintf("2:%d:loud voice|bold", left),
		fmt.Sprintf("3:%d:loud thought|bold+italic", left),
		fmt.Sprintf("4:%d:lined words|underline", left),
		fmt.Sprintf("5:%d:struck words|strike", left),
		fmt.Sprintf("6:%d:fixed words|dim", left),
	}
	if got := styledRuns(c); !slices.Equal(got, want) {
		t.Errorf("the styled runs are\n%q\nwant\n%q", got, want)
	}

	italic := c.styles[c.at(left, 1).look].String()
	if wantStyle := (ansi.Style{}).ForegroundColor(ansi.Yellow).Italic(true).String(); italic != wantStyle {
		t.Errorf("italic text is drawn with %q, want %q", italic, wantStyle)
	}
	if text := c.styles[lookText].String(); text != (ansi.Style{}).ForegroundColor(ansi.Yellow).String() {
		t.Errorf("the look of a style changed the look of the text to %q", text)
	}
}

// A stretch that wraps over justified rows: on each row its cells run
// unbroken from its first character to its last, the gaps justification
// widened inside it included, and its words are the stretch's. At the
// smallest terminal, with space between paragraphs and a margin.
//
// Goes red if a widened gap inside a stretch is plain, if a stretch is
// drawn from the wrong cell on a row after the first, or if the margin or
// the indent shifts the looks off their characters.
func TestReaderStylesWrapAndJustify(t *testing.T) {
	conf := "justify = 1\nreaderParagraphSpace = 1\nreaderMargin = 2\n"
	for _, size := range [][2]int{{80, 24}, {app.MinTerminalWidth, app.MinTerminalHeight}} {
		s := openBoxBook(t, bookOptions{cols: size[0], rows: size[1], conf: conf}, longItalic)
		c := s.drawn()
		var words []string
		for _, r := range runTexts(styledRuns(c)) {
			text, look, _ := strings.Cut(r, "|")
			if look != "italic" {
				t.Errorf("%dx%d: a run %q in %s", size[0], size[1], text, look)
			}
			if strings.HasPrefix(text, " ") || strings.HasSuffix(text, " ") {
				t.Errorf("%dx%d: the run %q has a space of a stretch's edge in it", size[0], size[1], text)
			}
			words = append(words, strings.Fields(text)...)
		}
		want := "a stretch of slanted words that runs on over the end of a row and into the next one"
		if got := strings.Join(words, " "); got != want {
			t.Errorf("%dx%d: the italic words are\n%q\nwant\n%q", size[0], size[1], got, want)
		}
	}
}

// Inside a box the looks are drawn as outside it, on the characters the box
// moves in by its indent; the frame carries none.
//
// Goes red if the looks inside a box are not moved with its text, or if a
// side of the frame takes a look.
func TestReaderStylesInABox(t *testing.T) {
	s := openBoxBook(t, bookOptions{}, "<p>Before.</p>"+boxNote("A note with <em>slanted words</em> in it."))
	c := s.drawn()
	row := 3 // the top line of the box is row 2, under "Before."
	left := columnOf(s, row, "slanted words")
	want := []string{fmt.Sprintf("%d:%d:slanted words|italic", row, left)}
	if got := styledRuns(c); !slices.Equal(got, want) {
		t.Errorf("the styled runs are %q, want %q\n%s", got, want, strings.Join(s.screen(), "\n"))
	}
}

// With two pages the right page's rows carry their own looks: the book's
// rows go on there, and so do their styles.
//
// Goes red if the styles are taken by the row of the page rather than by
// the row of the book (the right page shows the left page's looks).
func TestReaderStylesTwoPages(t *testing.T) {
	var body strings.Builder
	for i := range 30 {
		fmt.Fprintf(&body, "<p>Row %02d plain.</p>", i)
	}
	body.WriteString("<p>Row 30 has <em>slanted words</em> here.</p>")
	s := openBoxBook(t, bookOptions{cols: 120, rows: 24, conf: "readerPages = two\n"}, body.String())
	c := s.drawn()
	got := styledRuns(c)
	// row 30 of the book is row 8 of the right page: 22 rows on a page
	row := 1 + 30 - s.display.textRows()
	left := columnOf(s, row, "slanted words")
	if left < s.display.pageLeft(1) {
		t.Fatalf("row 30 of the book is not on the right page")
	}
	want := []string{fmt.Sprintf("%d:%d:slanted words|italic", row, left)}
	if !slices.Equal(got, want) {
		t.Errorf("the styled runs are %q, want %q\n%s", got, want, strings.Join(s.screen(), "\n"))
	}
}

// A search's mark over a style: the cells of the match are in reverse video
// alone, and the rest of the stretch keeps its look.
//
// Goes red if the styles are drawn after the marks, or the mark does not
// cover a styled cell.
func TestReaderStylesUnderASearchMark(t *testing.T) {
	s := openBoxBook(t, bookOptions{}, stylesBody)
	s.press("/")
	s.enter("thought end")
	c := s.drawn()
	// the search goes on from the row after the top, so the match is "loud
	// thought end", line 2; the book fits the screen and does not scroll
	// (issue #227), so its row is the third
	y := 1 + 2 - s.display.book.top
	left := columnOf(s, y, "thought end")
	for x := left; x < left+len("thought end"); x++ {
		if l := c.at(x, y).look; l != lookMatch {
			t.Errorf("column %d of the match is in look %d, want the match's", x, l)
		}
	}
	var onRow []string
	for _, run := range styledRuns(c) {
		if strings.HasPrefix(run, fmt.Sprintf("%d:", y)) {
			onRow = append(onRow, run)
		}
	}
	if got := runTexts(onRow); len(got) == 0 || got[0] != "loud |bold+italic" {
		t.Errorf("the styled runs of row %d are %q, want \"loud |bold+italic\" first", y, got)
	}
}

// A match that covers a letter and the combining mark after it, inside a
// stretch: the cell of the two is the match's, and the stretch goes on in
// its look after the match. The book writes "é" as e and a combining acute
// accent, the search types it as one character (#160).
//
// Goes red if the styles are drawn after the marks, or if a style takes a
// cell by a character the mark does not look at (the combining mark).
func TestReaderStylesUnderAMarkOnACombiningMark(t *testing.T) {
	acute := string(rune(0x301))
	s := openBoxBook(t, bookOptions{}, "<p>Plain and <em>cafe"+acute+" noir</em> end.</p>")
	s.press("/")
	s.enter("caf" + string(rune(0xE9)))
	c := s.drawn()
	left := columnOf(s, 1, "caf")
	for x := left; x < left+4; x++ {
		if l := c.at(x, 1).look; l != lookMatch {
			t.Errorf("column %d (%q) of the match is in look %d, want the match's", x, c.at(x, 1).text, l)
		}
	}
	if got := runTexts(styledRuns(c)); !slices.Equal(got, []string{" noir|italic"}) {
		t.Errorf("the styled runs are %q, want \" noir|italic\"", got)
	}
}

// readerStyles off draws every character plain; the expressive form gives
// a kind the look it says, a colour included, and the plain look takes a
// kind's look away.
//
// Goes red if the display draws styles the session does not give, or turns
// a look into the wrong attributes or colour.
func TestReaderStylesSetting(t *testing.T) {
	for _, tt := range []struct {
		conf string
		want []string
	}{
		{"readerStyles = off\n", nil},
		{"readerStyles = italic:underline+cyan, bold:plain fixed:yellow\n", []string{
			"slanted thought|underline+cyan", "loud thought|underline+cyan", "lined words|underline",
			"struck words|strike", "fixed words|yellow",
		}},
	} {
		s := openBoxBook(t, bookOptions{conf: tt.conf}, stylesBody)
		c := s.drawn()
		if got := runTexts(styledRuns(c)); !slices.Equal(got, tt.want) {
			t.Errorf("%s: the styled runs are\n%q\nwant\n%q", strings.TrimSpace(tt.conf), got, tt.want)
		}
		if tt.want == nil {
			continue
		}
		cyan := c.styles[c.at(columnOf(s, 1, "slanted"), 1).look].String()
		if want := (ansi.Style{}).Underline(true).ForegroundColor(ansi.Cyan).String(); cyan != want {
			t.Errorf("underline+cyan is drawn with %q, want %q", cyan, want)
		}
	}
}

// The row of readerStyles on the settings screen switches the styles of the
// reader the screen covers at once (drawn here without the screen).
//
// Goes red if a change of readerStyles is not shown until the screen is
// closed, or not at all.
func TestReaderStylesSettingsScreen(t *testing.T) {
	s := openBoxBook(t, bookOptions{}, stylesBody)
	if len(styledRuns(s.drawn())) == 0 {
		t.Fatal("no styles at the start")
	}
	s.press("s")
	s.selectSetting("readerStyles", "")
	s.press("Right")
	if got := styledRuns(s.drawn()); got != nil {
		t.Errorf("after switching readerStyles the reader shows %q, want nothing styled", got)
	}
	s.press("Left")
	if len(styledRuns(s.drawn())) == 0 {
		t.Error("after switching readerStyles back the reader shows no styles")
	}
}

// The top line, the bottom line and the table of contents show no styles,
// although the title of the book and its chapters are styled in the book.
//
// Goes red if a style reaches a view other than the text of the reader.
func TestReaderStylesOnlyInTheText(t *testing.T) {
	s := openBoxBook(t, bookOptions{}, "<h1>A <em>slanted</em> chapter</h1>"+stylesBody)
	c := s.drawn()
	for _, r := range styledRuns(c) {
		if strings.HasPrefix(r, "0:") || strings.HasPrefix(r, fmt.Sprintf("%d:", s.display.height-1)) {
			t.Errorf("a styled run %q in the frame", r)
		}
	}
	s.press("t")
	screen := newCanvas(s.display.width, s.display.height, s.display.cells, s.display.style)
	s.display.drawContents(screen)
	if got := styledRuns(screen); got != nil {
		t.Errorf("the table of contents shows styled runs %q", got)
	}
}

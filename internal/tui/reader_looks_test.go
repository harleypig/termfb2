package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/harleypig/termreader/internal/app"
	"github.com/harleypig/termreader/internal/testsupport"
)

// The looks of a book's styles in the reader (#190, step 2): with the looks
// part of readerBookStyles on, an EPUB book's stretches are drawn in the
// looks its stylesheet and style attributes give, small capitals and
// changed letters drawn letter for letter; with it off, in the looks of
// its tags.

// looksCSS is the stylesheet of the looks book: the test book of the looks
// (testsupport.StyleLooksCSS), and the letter of the worked example of
// #190, whose rule for <b> is Standard Ebooks' (CC0).
const looksCSS = testsupport.StyleLooksCSS + `blockquote.letter { font-style: italic; }
blockquote.letter i { font-style: normal; }
b, strong { font-variant: small-caps; font-weight: normal; }  /* Standard Ebooks, CC0 */
`

// looksHTML is the body of the looks book.
const looksHTML = testsupport.StyleLooksHTML + `<blockquote class="letter">
  <p>Dear Mina, the <i>Demeter</i> came in <b>last night</b>.</p>
  <p>J. H.</p>
</blockquote>
`

// looksEPUB returns an EPUB of one document of body, which links the
// stylesheet css.
func looksEPUB(t *testing.T, css, body string) []byte {
	t.Helper()
	opf := testsupport.PackageFile(
		testsupport.OPFMetadata(testsupport.Book{Title: "Looks", Authors: []testsupport.Author{{First: "Jane", Last: "Doe"}}}),
		`    <item id="d1" href="doc1.xhtml" media-type="application/xhtml+xml"/>`+"\n"+
			`    <item id="c1" href="looks.css" media-type="text/css"/>`+"\n",
		"", `    <itemref idref="d1"/>`+"\n")
	return testsupport.OEBPS(t, opf,
		testsupport.Text("doc1.xhtml", testsupport.Stylesheet(testsupport.XHTML("Doc", body), "looks.css")),
		testsupport.Text("looks.css", css))
}

// openLooksBook opens the looks book in a display with the configuration
// file conf, at 80x24.
func openLooksBook(t *testing.T, conf string) *shown {
	t.Helper()
	return openLooksBookForm(t, conf, false)
}

// openLooksBookForm is openLooksBook, and with form reads the book with the
// form of its styles whatever the setting says, as -show-passed-over reads
// it (app.Session.ReadsForm).
func openLooksBookForm(t *testing.T, conf string, form bool) *shown {
	t.Helper()
	o := bookOptions{cols: 80, rows: 24, conf: conf, file: "book.epub", fb2: looksEPUB(t, looksCSS, looksHTML)}
	s := &shown{t: t}
	var book *app.Book
	s.conf, s.session, book = newSession(t, o)
	s.path = book.FileName
	var err error
	if form {
		if book, err = app.ReadBookLooks(s.path, true); err != nil {
			t.Fatal(err)
		}
	}
	if s.display, err = startDisplay(s.conf, s.session, book, o.cols, o.rows); err != nil {
		t.Fatal(err)
	}
	timer := saveTimer
	t.Cleanup(func() { saveTimer = timer })
	saveTimer = func(time.Duration) tea.Cmd { return nil }
	return s
}

// looksOn are the styled runs of the looks book with the looks part on:
// each from the book's styles, the upright word and the small capitals'
// boldness taken away, the letters changed on the screen (looksOnText).
var looksOn = []string{
	"marked|underline", "gone|strike",
	"All |strike", "both|underline+strike", " here.|strike",
	"Slanted |italic", " again.|italic",
	"fixed|dim",
	"Dear Mina, the |italic", " came in LAST NIGHT.|italic",
	"J. H.|italic",
}

// looksOnText are rows of the screen with the looks part on.
var looksOnText = []string{"LOUD STRAßE, quiet, Two Words, fixed.", "Dear Mina, the Demeter came in LAST NIGHT."}

// The looks of a stylesheet and of style attributes: an underline and a
// line-through from a style attribute; an underline inside a line-through
// as both; upright inside a class made italic as plain; small capitals at
// normal weight on <b> drawn in capitals and not bold; uppercase,
// lowercase and capitalize drawn so, with ß drawn as it is; a face named
// "Courier New" before monospace in the look of fixed.
//
// Falsifier: the session opening the book without its styles (the tags'
// looks: "last night" bold, "upright" italic); weight read as bold below
// 600; upright not cancelling italic; the lines of an outer element lost
// inside an inner one; small capitals drawn as written; ß drawn as SS.
func TestReaderLooksFromStyles(t *testing.T) {
	s := openLooksBook(t, "")
	if got := runTexts(styledRuns(s.drawn())); !slices.Equal(got, looksOn) {
		t.Errorf("the styled runs are\n%q\nwant\n%q", got, looksOn)
	}
	screen := strings.Join(s.screen(), "\n")
	for _, want := range looksOnText {
		if !strings.Contains(screen, want) {
			t.Errorf("the screen does not show %q:\n%s", want, screen)
		}
	}
}

// With the looks part off, the same book is drawn in the looks of its tags
// and its letters as written, as before step 2; readerBookStyles = boxes
// takes the boxes alone and so is the same. So is a book read with the
// form of its styles while the part is off, as -show-passed-over reads it.
//
// Falsifier: TextStyles or the reading of the book ignoring the setting;
// the lines with the form's marks drawn whenever the book has them
// (shownLines without its test of the setting), which only the book read
// with its form shows.
func TestReaderLooksOff(t *testing.T) {
	want := []string{"upright|italic", "Demeter|italic", "last night|bold"}
	for _, c := range []struct {
		conf string
		form bool
	}{{"readerBookStyles = off\n", false}, {"readerBookStyles = boxes\n", false}, {"readerBookStyles = off\n", true}} {
		conf := c.conf
		if c.form {
			conf += " (read with its form)"
		}
		s := openLooksBookForm(t, c.conf, c.form)
		if got := runTexts(styledRuns(s.drawn())); !slices.Equal(got, want) {
			t.Errorf("%q: the styled runs are\n%q\nwant\n%q", conf, got, want)
		}
		screen := strings.Join(s.screen(), "\n")
		if !strings.Contains(screen, "loud straße, QUIET, two words, fixed.") || !strings.Contains(screen, "came in last night.") {
			t.Errorf("%q: the letters are not drawn as written:\n%s", conf, screen)
		}
	}
}

// readerStyles off draws every stretch plain, and the letters as the book
// writes them: changed letters are a look like the others, so they go too.
//
// Falsifier: the letters of a stretch drawn changed while readerStyles is
// off (TextStyles giving the stretches whose letters change).
func TestReaderStylesOffDrawsNoCapitals(t *testing.T) {
	s := openLooksBook(t, "readerStyles = off\n")
	if got := runTexts(styledRuns(s.drawn())); len(got) != 0 {
		t.Errorf("the styled runs are %q, want none", got)
	}
	screen := strings.Join(s.screen(), "\n")
	if !strings.Contains(screen, "loud straße, QUIET, two words, fixed.") || !strings.Contains(screen, "came in last night.") {
		t.Errorf("the letters are not drawn as written:\n%s", screen)
	}
}

// The looks part changed on the settings screen formats the book again in
// the looks it now says, with the place held: off then on again, a book
// opened with the part off is read for its styles when it is turned on.
//
// Falsifier: Configure not formatting again when the looks part changes,
// or not reading the styles of a book opened without them.
func TestReaderLooksSettingChanged(t *testing.T) {
	s := openLooksBook(t, "readerBookStyles = off\n")
	place := s.session.BookLine(0)

	on := *s.conf
	if err := on.SetOption("readerBookStyles = on"); err != nil {
		t.Fatal(err)
	}
	s.session.Configure(&on, textWidth(s.display.width))
	if got := runTexts(styledRuns(s.drawn())); !slices.Equal(got, looksOn) {
		t.Errorf("turned on: the styled runs are\n%q\nwant\n%q", got, looksOn)
	}

	off := on
	if err := off.SetOption("readerBookStyles = boxes"); err != nil {
		t.Fatal(err)
	}
	s.session.Configure(&off, textWidth(s.display.width))
	if got, want := runTexts(styledRuns(s.drawn())), []string{"upright|italic", "Demeter|italic", "last night|bold"}; !slices.Equal(got, want) {
		t.Errorf("turned off: the styled runs are\n%q\nwant\n%q", got, want)
	}
	if got := s.session.BookLine(0); got != place {
		t.Errorf("the top row is %q, was %q", got, place)
	}
}

// drawnLetters changes only what is drawn, and only where the changed
// letter is one character as wide: ß and the ligature ﬁ stay, a wide
// letter is changed only to one as wide, and the characters outside a
// stretch keep their case. Capitalize starts a word after a space or a
// mark that is no letter, not after an apostrophe.
//
// Falsifier: strings.ToUpper over the stretch (ß becomes SS and the cells
// move), capitalize after an apostrophe ("Don'T").
func TestDrawnLetters(t *testing.T) {
	for _, c := range []struct {
		text    string
		letters app.Letters
		want    string
	}{
		{"straße ﬁne", app.LettersUpper, "STRAßE ﬁNE"},
		{"QUIET Ünd", app.LettersLower, "quiet ünd"},
		{"don't (stop) now", app.LettersTitle, "Don't (Stop) Now"},
		{"ｗide", app.LettersUpper, "ＷIDE"},
	} {
		styles := []app.Styled{{Start: 0, End: len([]rune(c.text)), Letters: c.letters}}
		if got := drawnLetters(c.text, styles, ansi.GraphemeWidth); got != c.want {
			t.Errorf("%q in %d: %q, want %q", c.text, c.letters, got, c.want)
		}
	}

	part := []app.Styled{{Start: 4, End: 7, Letters: app.LettersUpper}}
	if got := drawnLetters("one two six", part, ansi.GraphemeWidth); got != "one TWO six" {
		t.Errorf("a stretch of a row: %q", got)
	}
	if got := fmt.Sprint(drawnLetters("same", nil, ansi.GraphemeWidth)); got != "same" {
		t.Errorf("no stretch: %q", got)
	}
}

//go:build terminal

package termtest

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// The space between paragraphs and the margin at the frame (#187) in a real
// terminal: the smallest terminal the program accepts, two pages side by
// side, and an author's note in its box, each with the settings on and off.
// These start the program with Spaced, so the settings file is the test's
// own; where a test writes none the program runs on its defaults, which is
// what a new reader sees.

// spacingEPUB writes the book of these tests in dir and returns its path:
// one chapter, which opens with an author's note of two paragraphs, then
// three paragraphs, the second of them longer than a row, and 30 paragraphs
// of one row, so that the text runs over two pages of 22 rows.
func spacingEPUB(t *testing.T, dir string) string {
	t.Helper()
	body := "<h1>Spaced</h1>\n" +
		framedNote("Note one.", "Note two.") +
		"<p>First paragraph.</p>\n" +
		"<p>The second paragraph is longer than a row.</p>\n" +
		"<p>Third.</p>\n" +
		framedParagraphs("Line", 30)
	files := []testsupport.File{
		{Name: "mimetype", Content: []byte("application/epub+zip"), Stored: true},
		{Name: "META-INF/container.xml", Content: []byte(testsupport.Container("OEBPS/content.opf"))},
		{Name: "OEBPS/ch1.xhtml", Content: []byte(testsupport.XHTML("Spaced", body))},
		{Name: "OEBPS/content.opf", Content: []byte(testsupport.PackageFile(
			testsupport.OPFMetadata(testsupport.Book{Title: "Spaced", Authors: []testsupport.Author{{First: "Jane", Last: "Doe"}}}),
			`    <item id="c1" href="ch1.xhtml" media-type="application/xhtml+xml"/>`+"\n", "",
			`    <itemref idref="c1"/>`+"\n"))},
	}
	return testsupport.WriteFile(t, filepath.Join(dir, "spaced.epub"), testsupport.ZipFiles(t, files))
}

// spacedCase is one screen of these tests: the settings file (none if
// empty), and the rows of text the reader must show, inside the window's
// frame, without trailing spaces.
type spacedCase struct {
	name string
	conf string
	want []string
}

// spacedScreen starts the program with the book of these tests in a
// terminal of cols x rows and the settings file conf (none if empty), and
// returns the rows of text when the book is open.
func spacedScreen(t *testing.T, cols, rows int, conf string) []string {
	t.Helper()
	dir := t.TempDir()
	if conf != "" {
		readerConf(t, dir, conf)
	}
	s := Start(t, Options{Cols: cols, Rows: rows, Dir: dir, Spaced: true}, spacingEPUB(t, dir))
	// the title is cut short at 27 columns: "J.Doe - Sp..."
	screen := s.waitFor("the book", func(screen []string) bool {
		return strings.Contains(titleOf(screen), "J.Doe") && strings.Contains(strings.Join(screen, "\n"), "Line 01.")
	})
	for _, line := range screen[1 : len(screen)-1] {
		if !strings.HasPrefix(line, "║") {
			t.Fatalf("a row of the screen is not inside the frame:\n%s", strings.Join(screen, "\n"))
		}
	}
	return textOf(screen)
}

// checkSpaced compares the rows of text with the case's, and logs the whole
// screen if one differs.
func checkSpaced(t *testing.T, got []string, c spacedCase) {
	t.Helper()
	bad := len(c.want) == 0 || len(got) < len(c.want)
	for i := 0; !bad && i < len(c.want); i++ {
		bad = got[i] != c.want[i]
	}
	if bad {
		var b strings.Builder
		for i, row := range got {
			fmt.Fprintf(&b, "%2d %q\n", i, row)
		}
		t.Errorf("%s: the rows are\n%s want them to begin\n%s", c.name, b.String(), strings.Join(c.want, "\n"))
	}
}

// In the smallest terminal, 27x17: with no settings file an empty row
// between two paragraphs and in the note between its two, none after the
// title or around the note, and an empty column between the frame and the
// text on each side, where a page of 23 columns is too narrow for the
// note's sides: the lines above and below stand in for them. Each setting
// does its own part alone, and with both at 0 the screen is the one before
// #187 (the released 0.9.0 shows it byte for byte).
//
// Goes red if a default changes, if the space falls after a title or next
// to a box, if the margin is missing on either side or a continued row
// does not start at it, or if 0 and 0 differ from the old screen.
func TestReaderSpacingAtTheSmallestSize(t *testing.T) {
	for _, c := range []spacedCase{
		{name: "no settings file: the defaults", conf: "", want: []string{
			"         Spaced",
			" ───────────────────────",
			"   Note one.",
			"",
			"   Note two.",
			" ───────────────────────",
			"   First paragraph.",
			"",
			"   The second paragraph",
			" is longer than a row.",
			"",
			"   Third.",
			"",
			"   Line 01.",
			"",
		}},
		{name: "both 0: the screen before #187", conf: "readerParagraphSpace = 0\nreaderMargin = 0\n", want: []string{
			"         Spaced",
			"┌───────────────────────┐",
			"│   Note one.           │",
			"│   Note two.           │",
			"└───────────────────────┘",
			"  First paragraph.",
			"  The second paragraph is",
			"longer than a row.",
			"  Third.",
			"  Line 01.",
			"  Line 02.",
			"  Line 03.",
			"  Line 04.",
			"  Line 05.",
			"  Line 06.",
		}},
		{name: "the space alone", conf: "readerParagraphSpace = 1\nreaderMargin = 0\n", want: []string{
			"         Spaced",
			"┌───────────────────────┐",
			"│   Note one.           │",
			"│                       │",
			"│   Note two.           │",
			"└───────────────────────┘",
			"  First paragraph.",
			"",
			"  The second paragraph is",
			"longer than a row.",
			"",
			"  Third.",
			"",
			"  Line 01.",
			"",
		}},
		{name: "the margin alone", conf: "readerParagraphSpace = 0\nreaderMargin = 1\n", want: []string{
			"         Spaced",
			" ───────────────────────",
			"   Note one.",
			"   Note two.",
			" ───────────────────────",
			"   First paragraph.",
			"   The second paragraph",
			" is longer than a row.",
			"   Third.",
			"   Line 01.",
			"   Line 02.",
			"   Line 03.",
			"   Line 04.",
			"   Line 05.",
			"   Line 06.",
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			checkSpaced(t, spacedScreen(t, 27, 17, c.conf), c)
		})
	}
}

// Two pages side by side at 80x24: each page has its own margin on both
// sides, the gap of 4 between the pages stays, so the second page's text
// starts at column 43 (6 columns after the first page's last), and the note
// is drawn inside the first page's margins. The space row before "Line 06."
// carries that line's place, so it opens the second page. With both at 0
// the pages are as before #187: 37 columns each, the second at column 42.
//
// Goes red if the margin is shared between the pages or missing at either
// side of one, if the gap changes, if the box is drawn over a margin, or if
// the second page does not go on from the row after the first page's last.
func TestReaderSpacingTwoPages(t *testing.T) {
	for _, c := range []spacedCase{
		{name: "the defaults", conf: "readerPages = two\n", want: []string{
			"               Spaced",
			" ┌─────────────────────────────────┐        Line 06.",
			" │   Note one.                     │",
			" │                                 │        Line 07.",
			" │   Note two.                     │",
			" └─────────────────────────────────┘        Line 08.",
			"   First paragraph.",
			"                                            Line 09.",
			"   The second paragraph is longer",
			" than a row.                                Line 10.",
			"",
			"   Third.                                   Line 11.",
			"",
			"   Line 01.                                 Line 12.",
			"",
			"   Line 02.                                 Line 13.",
			"",
			"   Line 03.                                 Line 14.",
			"",
			"   Line 04.                                 Line 15.",
			"",
			"   Line 05.                                 Line 16.",
		}},
		{name: "both 0", conf: "readerPages = two\nreaderParagraphSpace = 0\nreaderMargin = 0\n", want: []string{
			"               Spaced                      Line 14.",
			"┌───────────────────────────────────┐      Line 15.",
			"│   Note one.                       │      Line 16.",
			"│   Note two.                       │      Line 17.",
			"└───────────────────────────────────┘      Line 18.",
			"  First paragraph.                         Line 19.",
			"  The second paragraph is longer than      Line 20.",
			"a row.                                     Line 21.",
			"  Third.                                   Line 22.",
			"  Line 01.                                 Line 23.",
			"  Line 02.                                 Line 24.",
			"  Line 03.                                 Line 25.",
			"  Line 04.                                 Line 26.",
			"  Line 05.                                 Line 27.",
			"  Line 06.                                 Line 28.",
			"  Line 07.                                 Line 29.",
			"  Line 08.                                 Line 30.",
			"  Line 09.",
			"  Line 10.",
			"  Line 11.",
			"  Line 12.",
			"  Line 13.",
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			checkSpaced(t, spacedScreen(t, 80, 24, c.conf), c)
		})
	}
}

// An author's note in its box at 40x17, a page wide enough for its sides:
// with the defaults the box stands one column in from the window's frame,
// its text one column in from its sides (then the paragraph's indent of 2),
// and an empty row inside it between its two paragraphs. A margin of 3 is
// 3 at the frame and 3 inside the box. With both at 0 the box is as before
// #187: against the frame, and its one space inside the sides kept.
//
// Goes red if the box's inner margin does not follow the setting, if the
// box is drawn over the window's margin, if the space between the note's
// paragraphs is missing, or if a margin of 0 puts the text against a side.
func TestReaderSpacingInABox(t *testing.T) {
	for _, c := range []spacedCase{
		{name: "the defaults", conf: "readerPages = one\n", want: []string{
			"                Spaced",
			" ┌──────────────────────────────────┐",
			" │   Note one.                      │",
			" │                                  │",
			" │   Note two.                      │",
			" └──────────────────────────────────┘",
			"   First paragraph.",
			"",
			"   The second paragraph is longer",
			" than a row.",
			"",
			"   Third.",
			"",
			"   Line 01.",
			"",
		}},
		{name: "both 0", conf: "readerParagraphSpace = 0\nreaderMargin = 0\n", want: []string{
			"                Spaced",
			"┌────────────────────────────────────┐",
			"│   Note one.                        │",
			"│   Note two.                        │",
			"└────────────────────────────────────┘",
			"  First paragraph.",
			"  The second paragraph is longer than",
			"a row.",
			"  Third.",
		}},
		{name: "a margin of 3", conf: "readerParagraphSpace = 0\nreaderMargin = 3\n", want: []string{
			"                Spaced",
			"   ┌──────────────────────────────┐",
			"   │     Note one.                │",
			"   │     Note two.                │",
			"   └──────────────────────────────┘",
			"     First paragraph.",
			"     The second paragraph is longer",
			"   than a row.",
			"     Third.",
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			checkSpaced(t, spacedScreen(t, 40, 17, c.conf), c)
		})
	}
}

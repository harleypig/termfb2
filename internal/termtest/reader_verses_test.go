//go:build terminal

package termtest

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/fb2text"
	"github.com/harleypig/termreader/internal/testsupport"
)

// Where the space between paragraphs (#187) is left out, in a real
// terminal on the program's defaults: between a poem's verses, next to a
// subtitle, and between the parts of an EPUB paragraph that <br/> split.
// The place, a search and the counters of the top line follow the rows as
// shown.

// versesFB2 writes an FB2 book of a subtitle and a poem of two stanzas in
// dir, and 30 paragraphs after them, and returns its path.
func versesFB2(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<FictionBook xmlns="http://www.gribuser.ru/xml/fictionbook/2.0"><description><title-info>` +
		`<author><first-name>Jane</first-name><last-name>Doe</last-name></author><book-title>Verses</book-title>` +
		`</title-info></description>
<body><section><title><p>One</p></title>
<p>Before the subtitle.</p>
<subtitle>A subtitle</subtitle>
<p>After the subtitle.</p>
<poem><title><p>The poem</p></title>
<stanza><v>Verse one,</v><v>verse two.</v></stanza>
<stanza><v>Verse three,</v><v>verse four.</v></stanza>
<text-author>A poet</text-author></poem>
<p>After the poem.</p>
`)
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&b, "<p>Line %02d.</p>\n", i)
	}
	b.WriteString("</section></body></FictionBook>\n")
	return testsupport.WriteFile(t, filepath.Join(dir, "verses.fb2"), []byte(b.String()))
}

// brokenEPUB writes an EPUB book of one chapter whose second paragraph
// <br/> splits in three, and returns its path.
func brokenEPUB(t *testing.T, dir string) string {
	t.Helper()
	body := "<h1>Broken</h1>\n" +
		"<p>First.</p>\n" +
		"<p>Broken here<br/>and here<br/>and ended.</p>\n" +
		"<p>Last.</p>\n"
	files := []testsupport.File{
		{Name: "mimetype", Content: []byte("application/epub+zip"), Stored: true},
		{Name: "META-INF/container.xml", Content: []byte(testsupport.Container("OEBPS/content.opf"))},
		{Name: "OEBPS/ch1.xhtml", Content: []byte(testsupport.XHTML("Broken", body))},
		{Name: "OEBPS/content.opf", Content: []byte(testsupport.PackageFile(
			testsupport.OPFMetadata(testsupport.Book{Title: "Broken", Authors: []testsupport.Author{{First: "Jane", Last: "Doe"}}}),
			`    <item id="c1" href="ch1.xhtml" media-type="application/xhtml+xml"/>`+"\n", "",
			`    <itemref idref="c1"/>`+"\n"))},
	}
	return testsupport.WriteFile(t, filepath.Join(dir, "broken.epub"), testsupport.ZipFiles(t, files))
}

// The poem and the subtitle at 40x24 with no settings file: no row between
// the verses, through the stanzas too, none before or after the subtitle,
// none before the poem's author or after it, and a row of space between the
// other paragraphs. A search for the third
// verse puts it at the top, the top line counts the rows as the formatter
// makes them, and the place saved is the verse's whatever the space.
//
// Goes red if a row of space falls between two verses, next to the
// subtitle, on either side of the poem's author, or is missing between two plain paragraphs; if a search lands
// on another row; if the count of rows on the top line is not the
// formatter's; or if the place saved with the space differs from that
// without.
func TestReaderSpacingPoem(t *testing.T) {
	want := []string{
		"                 One",
		"   Before the subtitle.",
		"   A subtitle",
		"   After the subtitle.",
		"               The poem",
		"   Verse one,",
		"   verse two.",
		"   Verse three,",
		"   verse four.",
		"   A poet",
		"   After the poem.",
		"",
		"   Line 01.",
	}
	var places []string
	for _, conf := range []string{"readerTopLine = percent lines\n", "readerTopLine = percent lines\nreaderParagraphSpace = 0\n"} {
		dir := t.TempDir()
		readerConf(t, dir, conf)
		book := versesFB2(t, dir)
		s := Start(t, Options{Cols: 40, Rows: 24, Dir: dir, Spaced: true}, book)
		screen := s.waitFor("the book", func(screen []string) bool {
			return strings.Contains(strings.Join(screen, "\n"), "Line 01.")
		})

		_, parsed, err := fb2text.ParseBook(book, true)
		if err != nil {
			t.Fatal(err)
		}
		space := 1
		if strings.Contains(conf, "readerParagraphSpace = 0") {
			space = 0
		}
		rows, err := fb2text.FormatLayout(parsed, fb2text.Layout{Width: 36, Space: space, BoxMargin: 1})
		if err != nil {
			t.Fatal(err)
		}
		if space == 1 {
			checkSpaced(t, textOf(screen), spacedCase{name: "the poem", want: want})
		}
		if title, total := titleOf(screen), fmt.Sprintf("/%d]", len(rows)); !strings.Contains(title, total) {
			t.Errorf("space %d: the top line %q does not count the formatter's %d rows", space, title, len(rows))
		}

		s.Press("/")
		s.Type("verse three")
		s.Press("Enter")
		s.waitFor("the third verse at the top", func(screen []string) bool {
			text := textOf(screen)
			return len(text) > 0 && text[0] == "   Verse three,"
		})
		if code := s.Quit(); code != 0 {
			t.Errorf("exit code = %d, want 0", code)
		}
		// the place, a line of the book and an offset in it, is the 4th and
		// 5th line of the last file
		data, err := os.ReadFile(filepath.Join(s.ConfDir, "last"))
		if err != nil {
			t.Fatal(err)
		}
		fields := strings.Split(string(data), "\n")
		if len(fields) < 5 {
			t.Fatalf("the last file has no place:\n%s", data)
		}
		places = append(places, fields[3]+":"+fields[4])
		verse := slices.IndexFunc(parsed, func(l fb2text.Line) bool { return l.Text == "Verse three," })
		if want := fmt.Sprintf("%d:0", verse); places[len(places)-1] != want {
			t.Errorf("space %d: the place saved after the search is %s, want the third verse's %s", space, places[len(places)-1], want)
		}
	}
	if len(places) != 2 || places[0] != places[1] {
		t.Errorf("the places saved after the search differ with the space and without: %v", places)
	}
}

// An EPUB paragraph that <br/> splits at 40x24 with no settings file: its
// three parts follow each other with no row between them, and a row of
// space stands before and after the paragraph.
//
// Goes red if a row of space falls between the parts of the paragraph, or
// is missing before or after it.
func TestReaderSpacingLineBreak(t *testing.T) {
	dir := t.TempDir()
	s := Start(t, Options{Cols: 40, Rows: 24, Dir: dir, Spaced: true}, brokenEPUB(t, dir))
	screen := s.waitFor("the book", func(screen []string) bool {
		return strings.Contains(strings.Join(screen, "\n"), "Last.")
	})
	checkSpaced(t, textOf(screen), spacedCase{name: "a line break", want: []string{
		"                Broken",
		"   First.",
		"",
		"   Broken here",
		"   and here",
		"   and ended.",
		"",
		"   Last.",
	}})
}

package epub

import (
	"fmt"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/fb2text"
)

// Tables that do not match the text they are the table of (issue #166):
// what the table becomes of each. TestContentsEPUB holds the order of the
// table, two entries at one place, a file that is not there and a title of
// one space; these are the rest of the ways a table lies.

// lyingBook returns an EPUB of tocDocs in the spine, an extra document in
// the manifest and the archive that is not in the spine (extra.xhtml), and
// the navigation document, which is in the spine when navInSpine.
func lyingBook(t *testing.T, nav, ncx string, navInSpine bool) []byte {
	t.Helper()
	var manifest, spine strings.Builder
	for i, d := range tocDocs {
		fmt.Fprintf(&manifest, `<item id="d%d" href="%s" media-type="application/xhtml+xml"/>`+"\n", i, d.name)
		fmt.Fprintf(&spine, `<itemref idref="d%d"/>`+"\n", i)
	}
	files := append([]entry(nil), tocDocs...)
	files = append(files, entry{"extra.xhtml", page(`<h1>Extra</h1><p>Not in the spine.</p>`)})
	manifest.WriteString(`<item id="extra" href="extra.xhtml" media-type="application/xhtml+xml"/>` + "\n")
	spineAttr := ""
	if nav != "" {
		manifest.WriteString(`<item id="nav" href="nav/toc.xhtml" media-type="application/xhtml+xml" properties="nav"/>` + "\n")
		files = append(files, entry{"nav/toc.xhtml", nav})
		if navInSpine {
			spine.WriteString(`<itemref idref="nav"/>` + "\n")
		}
	}
	if ncx != "" {
		manifest.WriteString(`<item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>` + "\n")
		files = append(files, entry{"toc.ncx", ncx})
		spineAttr = ` toc="ncx"`
	}
	opf := `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="id">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">` + plainMetadata + `</metadata>
  <manifest>
` + manifest.String() + `  </manifest>
  <spine` + spineAttr + `>
` + spine.String() + `  </spine>
</package>`
	return epubOf(t, opf, files...)
}

func TestContentsEPUBThatLies(t *testing.T) {
	long := strings.Repeat("Long title ", 50)[:500]
	tests := []struct {
		name       string
		nav, ncx   string
		navInSpine bool
		want       string
	}{
		// a document in the manifest but not in the spine is not read, so
		// its entry points nowhere and is left out
		{"an entry for a document not in the spine", "",
			ncxOf(point("Extra", "extra.xhtml", "") + point("Two", "ch2.xhtml", "")), false,
			"1 Two -> Two"},
		// with no entry found the headings are the table; those of the
		// navigation document read as text are the table's own heading
		// ("Contents") and not among them (#160)
		{"a navigation document in the spine, its entries found nowhere",
			navOf(`<nav epub:type="toc"><h1>Contents</h1><ol><li><a href="../gone.xhtml">Gone</a></li></ol></nav>`), "", true,
			headingsTOC},
		// with an entry found, the navigation document is the table, in the
		// spine or not
		{"a navigation document in the spine, its entries found",
			navOf(`<nav epub:type="toc"><h1>Contents</h1><ol><li><a href="../ch2.xhtml">Two</a></li></ol></nav>`), "", true,
			"1 Two -> Two"},
		// the order of the navigation points is the order of the table;
		// playOrder is not read
		{"an NCX whose playOrder is out of order", "",
			ncxOf(`<navPoint playOrder="2"><navLabel><text>One</text></navLabel><content src="ch1.xhtml"/></navPoint>` +
				`<navPoint playOrder="1"><navLabel><text>Two</text></navLabel><content src="ch2.xhtml"/></navPoint>`), false,
			"1 One -> One\n1 Two -> Two"},
		// an empty title and a title of white space alone are no entries; a
		// title of 500 characters is kept whole
		{"titles empty, white space, 500 characters", "",
			ncxOf(point("", "ch1.xhtml", "") + point(" \t\n ", "ch1.xhtml#mid", "") + point(long, "ch2.xhtml", "")), false,
			"1 " + strings.TrimSpace(long) + " -> Two"},
		// a title of characters the text leaves out, and nothing else, is
		// empty once they are left out, and so no entry
		{"a title of a soft hyphen and a byte order mark only",
			navOf(`<nav epub:type="toc"><ol><li><a href="../ch1.xhtml">` + string(rune(0xad)) + string(rune(0xfeff)) +
				`</a></li><li><a href="../ch2.xhtml">Two</a></li></ol></nav>`), "", false,
			"1 Two -> Two"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines, toc := contentsOf(t, lyingBook(t, tt.nav, tt.ncx, tt.navInSpine))
			if got := tocText(t, lines, toc); got != tt.want {
				t.Errorf("table:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

// A title of a table file holding the characters the text of a book leaves
// out (fb2text.Invisible) - a soft hyphen, a zero-width space, a byte
// order mark, a C1 control - is shown without them, as a heading with the
// same text is, in a navigation document and in an NCX file alike. A line
// break or a tab inside it is a space; NEL (U+0085), which Go counts as
// white space, is a C1 control and is left out, as the text leaves it out.
//
// Red if a table title skips the filter the text has: the soft hyphen
// would reach the list and the top line, where a terminal may show it, and
// the C1 control would be drawn as a space in the middle of a word. Red
// also if white space is told by unicode.IsSpace rather than the
// converter's isSpace: NEL would split "xy" into "x y".
func TestContentsEPUBTitleInvisibles(t *testing.T) {
	odd := "Soft" + string(rune(0xad)) + "hy" + string(rune(0x200b)) + "phen" + string(rune(0xfeff)) +
		"\tC1" + string(rune(0x9b)) + "x" + string(rune(0x85)) + "y"
	const want = "1 Softhyphen C1xy -> Two"
	for _, c := range []struct{ name, nav, ncx string }{
		{"navigation document", navOf(`<nav epub:type="toc"><ol><li><a href="../ch2.xhtml">` + odd + `</a></li></ol></nav>`), ""},
		{"NCX file", "", ncxOf(point(odd, "ch2.xhtml", ""))},
	} {
		t.Run(c.name, func(t *testing.T) {
			lines, toc := contentsOf(t, lyingBook(t, c.nav, c.ncx, false))
			if got := tocText(t, lines, toc); got != want {
				t.Errorf("table:\n%q\nwant:\n%q", got, want)
			}
		})
	}
}

// Hundreds of entries at one depth and one at depth 12: every entry is
// kept, and the deep one has its depth; the view, not the table, limits
// the indent.
func TestContentsEPUBWideAndDeep(t *testing.T) {
	var flat strings.Builder
	for i := range 300 {
		flat.WriteString(point(fmt.Sprintf("Entry %d", i+1), "ch2.xhtml", ""))
	}
	deep := point("Deep", "ch1.xhtml#mid", "")
	for d := 11; d >= 1; d-- {
		deep = point(fmt.Sprintf("Level %d", d), "ch1.xhtml", deep)
	}
	lines, toc := contentsOf(t, lyingBook(t, "", ncxOf(deep+flat.String()), false))
	if len(toc) != 12+300 {
		t.Fatalf("%d entries, want %d:\n%s", len(toc), 12+300, tocText(t, lines, toc))
	}
	if e := toc[11]; e.Title != "Deep" || e.Depth != 12 || !strings.HasPrefix(lines[e.Line].Text[e.Offset:], "middle") {
		t.Errorf("the deepest entry is %+v", e)
	}
	for i, e := range toc[12:] {
		if want := (fb2text.ContentsEntry{Title: fmt.Sprintf("Entry %d", i+1), Depth: 1, Line: toc[12].Line}); e != want {
			t.Fatalf("entry %d is %+v, want %+v", 12+i, e, want)
		}
	}
}

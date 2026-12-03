package epub

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/fb2text"
)

// The documents of the books of these tests. ch1 has an element with an id
// in the middle of a paragraph and one on a heading; cover has no text.
var tocDocs = []entry{
	{"ch1.xhtml", page(`<h1>One</h1><p>First.</p><p>Second <span id="mid">middle</span> end.</p><h2 id="part 2">Part Two</h2><p>Text.</p>`)},
	{"ch2.xhtml", page(`<h1>Two</h1><p>X.</p><div><h2>Two A</h2><p>a</p><h3>Two A i</h3><p>i</p></div>`)},
	{"cover.xhtml", page(`<img src="c.png" alt=""/>`)},
}

// tocBook returns an EPUB of tocDocs, in that order, with a navigation
// document and an NCX file if they are not empty; neither is in the spine.
func tocBook(t *testing.T, nav, ncx string) []byte {
	t.Helper()
	return tocBookOf(t, nav, ncx, true)
}

// tocBookOf is tocBook; without withTables the package names the table
// files, and the archive does not have them.
func tocBookOf(t *testing.T, nav, ncx string, withTables bool) []byte {
	t.Helper()
	var manifest, spine strings.Builder
	for i, d := range tocDocs {
		fmt.Fprintf(&manifest, `<item id="d%d" href="%s" media-type="application/xhtml+xml"/>`+"\n", i, d.name)
		fmt.Fprintf(&spine, `<itemref idref="d%d"/>`+"\n", i)
	}
	files := append([]entry(nil), tocDocs...)
	spineAttr := ""
	if nav != "" {
		manifest.WriteString(`<item id="nav" href="nav/toc.xhtml" media-type="application/xhtml+xml" properties="nav"/>` + "\n")
		if withTables {
			files = append(files, entry{"nav/toc.xhtml", nav})
		}
	}
	if ncx != "" {
		manifest.WriteString(`<item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>` + "\n")
		if withTables {
			files = append(files, entry{"toc.ncx", ncx})
		}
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

// navOf returns a navigation document, in nav/, with the given lists.
func navOf(navs string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops">
<head><title>Contents</title></head><body>` + navs + `</body></html>`
}

// The table of three levels, a page list and landmarks before it, and an
// entry that points at a file that is not there, with an entry inside it.
var nestedNav = navOf(`
<nav epub:type="page-list"><ol><li><a href="../ch1.xhtml">1</a></li></ol></nav>
<nav epub:type="landmarks"><ol><li><a href="../ch2.xhtml">Start</a></li></ol></nav>
<nav epub:type="toc"><h1>Contents</h1><ol>
  <li><a href="../ch1.xhtml">One</a><ol>
    <li><a href="../ch1.xhtml#part%202"><span>Part</span>
      Two</a><ol>
      <li><a href="../ch1.xhtml#mid">Middle</a></li></ol></li></ol></li>
  <li><a href="../gone.xhtml">Gone</a><ol><li><a href="../ch2.xhtml#nowhere">Two</a></li></ol></li>
  <li><a href="../cover.xhtml">Cover</a></li>
  <li><a href="../ch2.xhtml"> </a></li>
  <li><span>Heading</span><ol><li><a href="../ch2.xhtml">Two again</a></li></ol></li>
</ol></nav>`)

// ncxOf returns an NCX file with the given navigation points.
func ncxOf(points string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1">
<head/><docTitle><text>A Book</text></docTitle>
<navMap>` + points + `</navMap>
<pageList><pageTarget><navLabel><text>1</text></navLabel><content src="ch2.xhtml"/></pageTarget></pageList>
</ncx>`
}

func point(label, src, inner string) string {
	return `<navPoint><navLabel><text>` + label + `</text></navLabel><content src="` + src + `"/>` + inner + `</navPoint>`
}

var nestedNCX = ncxOf(
	point("One", "ch1.xhtml", point("Part Two", "ch1.xhtml#part%202", point("Middle", "ch1.xhtml#mid", ""))) +
		point("Gone", "gone.xhtml", point("Two", "ch2.xhtml#nowhere", "")) +
		point("Cover", "cover.xhtml", ""))

// tocText is a table as lines of the depth, the title and the text it
// points at.
func tocText(t *testing.T, lines []fb2text.Line, toc []fb2text.ContentsEntry) string {
	t.Helper()
	var out []string
	for _, e := range toc {
		at := "outside the book"
		if e.Line >= 0 && e.Line < len(lines) {
			text := []rune(lines[e.Line].Text)
			at = string(text[min(e.Offset, len(text)):])
		}
		out = append(out, fmt.Sprintf("%s%d %s -> %s", strings.Repeat("  ", e.Depth-1), e.Depth, e.Title, at))
	}
	return strings.Join(out, "\n")
}

func contentsOf(t *testing.T, data []byte) ([]fb2text.Line, []fb2text.ContentsEntry) {
	t.Helper()
	_, lines, toc, err := ParseContents(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("ParseContents: %v", err)
	}
	return lines, toc
}

const headingsTOC = `1 One -> One
  2 Part Two -> Part Two
1 Two -> Two
  2 Two A -> Two A
    3 Two A i -> Two A i`

func TestContentsEPUB(t *testing.T) {
	const fromTable = `1 One -> One
  2 Part Two -> Part Two
    3 Middle -> middle end.
1 Two -> Two`
	tests := []struct {
		name     string
		nav, ncx string
		want     string
	}{
		{"navigation document", nestedNav, "", fromTable + "\n1 Two again -> Two"},
		{"NCX file", "", nestedNCX, fromTable},
		{"both: the navigation document", navOf(`<nav epub:type="toc"><ol><li><a href="../ch2.xhtml">From nav</a></li></ol></nav>`), nestedNCX,
			"1 From nav -> Two"},
		{"neither: the headings", "", "", headingsTOC},
		{"a nav without a type, after a page list and landmarks", navOf(`<nav epub:type="page-list"><ol><li><a href="../ch1.xhtml">1</a></li></ol></nav>
<nav epub:type="landmarks"><ol><li><a href="../ch1.xhtml">Start</a></li></ol></nav>
<nav><ol><li><a href="../ch2.xhtml">Untyped</a></li></ol></nav>`), "", "1 Untyped -> Two"},
		{"in the order of the table", navOf(`<nav epub:type="toc"><ol><li><a href="../ch2.xhtml">B</a></li><li><a href="../ch1.xhtml">A</a></li></ol></nav>`), "",
			"1 B -> Two\n1 A -> One"},
		{"two at one place", navOf(`<nav epub:type="toc"><ol><li><a href="../ch1.xhtml">A</a><ol><li><a href="../ch1.xhtml">A1</a></li></ol></li></ol></nav>`), "",
			"1 A -> One\n  2 A1 -> One"},
		{"no entry found: the NCX", navOf(`<nav epub:type="toc"><ol><li><a href="../gone.xhtml">Gone</a></li></ol></nav>`), nestedNCX, fromTable},
		{"no entry found in either: the headings", navOf(`<nav epub:type="toc"><ol><li><a href="../cover.xhtml">Cover</a></li></ol></nav>`),
			ncxOf(point("Gone", "gone.xhtml", "")), headingsTOC},
		{"a damaged navigation document", "\x00\x01 not a document <<<", "", headingsTOC},
		{"a damaged NCX file", "", `<ncx><navMap><navPoint><navLabel><text>X</text></navLabel><content src="ch1.xhtml"/></navPoint></navMap></ncx`, headingsTOC},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines, toc := contentsOf(t, tocBook(t, tt.nav, tt.ncx))
			if got := tocText(t, lines, toc); got != tt.want {
				t.Errorf("table:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

// A table file the package names that is not in the archive gives no
// entries.
func TestContentsEPUBMissingTable(t *testing.T) {
	lines, toc := contentsOf(t, tocBookOf(t, nestedNav, nestedNCX, false))
	if got := tocText(t, lines, toc); got != headingsTOC {
		t.Errorf("table:\n%s\nwant:\n%s", got, headingsTOC)
	}
}

// A book without a table and without headings has no table; its lines are
// those of Parse.
func TestContentsEPUBNone(t *testing.T) {
	data := bookOf(t, "<p>One.</p>", "<p>Two.</p>")
	lines, toc := contentsOf(t, data)
	if len(toc) != 0 {
		t.Errorf("table = %v, want none", toc)
	}
	_, plain := mustParse(t, data)
	if fmt.Sprint(plain) != fmt.Sprint(lines) {
		t.Errorf("lines %v, Parse gives %v", lines, plain)
	}
}

// An entry that points at a document points at its first line, which is
// the line after the start of its section.
func TestContentsEPUBDocumentStart(t *testing.T) {
	lines, toc := contentsOf(t, tocBook(t, navOf(`<nav epub:type="toc"><ol><li><a href="../ch2.xhtml">Two</a></li></ol></nav>`), ""))
	if len(toc) != 1 {
		t.Fatalf("table = %v", toc)
	}
	if l := toc[0].Line; l < 1 || lines[l-1].Kind != fb2text.SectionStart || lines[l].Text != "Two" || toc[0].Offset != 0 {
		t.Errorf("entry %+v points at %v", toc[0], lines[l])
	}
}

// The ids of the table are found only where they are wanted, and an id is
// at its first element.
func TestConvertDocumentIDs(t *testing.T) {
	d := convertDocument([]byte(page(`<p id="a">One <b id="b">two</b></p><hr id="c"/><p>Three <a name="d">x</a></p><p id="a">Again</p>`)),
		map[string]bool{"a": true, "b": true, "c": true, "d": true, "e": true}, nil)
	want := map[string]textPlace{"a": {0, 0}, "b": {0, 4}, "c": {2, 0}, "d": {2, 6}}
	if fmt.Sprint(d.ids) != fmt.Sprint(want) {
		t.Errorf("ids = %v, want %v (lines %v)", d.ids, want, d.lines)
	}
	if plain := convertDocument([]byte(page(`<p id="a">One</p>`)), nil, nil); plain.ids != nil {
		t.Errorf("ids without wanted ones: %v", plain.ids)
	}
}

package epub

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/fb2text"
	"github.com/harleypig/termreader/internal/testsupport"
)

var update = flag.Bool("update", false, "rewrite the golden files with the current output")

// goldenBook is an EPUB 3 book with a bit of everything the parser knows:
// a cover page, a title page, a navigation document in the reading order,
// chapters in files of their own and two in one file, an epigraph, emphasis,
// notes, lists, a table, preformatted text, a quotation, sloppy HTML, text
// in another language, and a document outside the reading order.
func goldenBook(t testing.TB) []byte {
	head := `<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops" lang="en">
<head><meta charset="utf-8"/><title>Not shown</title><link rel="stylesheet" href="../style.css"/>
<style>p { text-indent: 1em }</style></head>
`
	return zipOf(t,
		entry{"mimetype", mimetype},
		entry{"META-INF/container.xml", containerFor("EPUB/package.opf")},
		entry{"EPUB/package.opf", `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="uid">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="uid">urn:uuid:00000000-0000-4000-8000-000000000084</dc:identifier>
    <dc:title id="sub">A book for the tests</dc:title>
    <meta refines="#sub" property="title-type">subtitle</meta>
    <dc:title id="main">The Golden EPUB</dc:title>
    <meta refines="#main" property="title-type">main</meta>
    <dc:creator id="ill">Ivy Illustrator</dc:creator>
    <meta refines="#ill" property="role" scheme="marc:relators">ill</meta>
    <dc:creator id="aut">Jane Q. Doe</dc:creator>
    <meta refines="#aut" property="role" scheme="marc:relators">aut</meta>
    <meta refines="#aut" property="file-as">Doe, Jane Q.</meta>
    <dc:language>en</dc:language>
    <dc:subject>Samples</dc:subject>
    <dc:subject>Tests</dc:subject>
    <meta property="belongs-to-collection" id="series">Golden Files</meta>
    <meta refines="#series" property="collection-type">series</meta>
    <meta refines="#series" property="group-position">2</meta>
    <meta property="dcterms:modified">2026-11-30T00:00:00Z</meta>
  </metadata>
  <manifest>
    <item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>
    <item id="css" href="style.css" media-type="text/css"/>
    <item id="cover-image" href="images/cover.png" media-type="image/png" properties="cover-image"/>
    <item id="cover" href="text/cover.xhtml" media-type="application/xhtml+xml"/>
    <item id="titlepage" href="text/title.xhtml" media-type="application/xhtml+xml"/>
    <item id="c1" href="text/chapter%201.xhtml" media-type="application/xhtml+xml"/>
    <item id="c23" href="text/chapters-2-3.xhtml" media-type="application/xhtml+xml"/>
    <item id="c4" href="text/chapter-4.html" media-type="text/html"/>
    <item id="notes" href="text/notes.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine>
    <itemref idref="cover"/>
    <itemref idref="titlepage"/>
    <itemref idref="nav"/>
    <itemref idref="c1"/>
    <itemref idref="c23"/>
    <itemref idref="c4"/>
    <itemref idref="notes" linear="no"/>
  </spine>
</package>`},
		entry{"EPUB/style.css", "p { margin: 0 }\n"},
		entry{"EPUB/images/cover.png", "\x89PNG not a picture"},
		entry{"EPUB/nav.xhtml", head + `<body>
<nav epub:type="toc" id="toc">
  <h1>Contents</h1>
  <ol>
    <li><a href="text/chapter%201.xhtml">Chapter One</a></li>
    <li><a href="text/chapters-2-3.xhtml">Chapters Two and Three</a>
      <ol>
        <li><a href="text/chapters-2-3.xhtml#c2">Chapter Two</a></li>
        <li><a href="text/chapters-2-3.xhtml#c3">Chapter Three</a></li>
      </ol>
    </li>
    <li><a href="text/chapter-4.html">Глава четвёртая</a></li>
  </ol>
</nav>
<nav epub:type="page-list" hidden="">
  <ol><li><a href="text/chapter%201.xhtml#page1">1</a></li><li><a href="text/chapters-2-3.xhtml#page2">2</a></li></ol>
</nav>
<nav epub:type="landmarks">
  <ol><li><a epub:type="cover" href="text/cover.xhtml">Cover</a></li></ol>
</nav>
</body></html>`},
		entry{"EPUB/text/cover.xhtml", head + `<body>
<div class="cover"><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 600 800"><title>Cover</title>
<image width="600" height="800" href="../images/cover.png"/></svg></div>
</body></html>`},
		entry{"EPUB/text/title.xhtml", head + `<body>
<section epub:type="titlepage">
  <h1>Jane Q. Doe</h1>
  <h1>The Golden EPUB: a title that is rather longer than a narrow terminal is wide</h1>
  <p class="epigraph">A short epigraph.</p>
  <p class="epigraph-attribution">Its Author</p>
</section>
</body></html>`},
		entry{"EPUB/text/chapter 1.xhtml", head + `<body>
<section epub:type="chapter">
  <h2>Chapter One</h2>
  <blockquote epub:type="epigraph">
    <p>An epigraph that is so long that it cannot fit into a single line of a narrow terminal
       and therefore has to be wrapped onto several lines.</p>
    <footer>A Very Talkative Author</footer>
  </blockquote>
  <p><span epub:type="pagebreak" id="page1" title="1"/>The quick brown fox jumps over the lazy dog, and then keeps
     running through the forest until the paragraph is long enough to need wrapping at any sensible
     terminal width.</p>
  <p>A second paragraph with <em>emphasised</em> and <strong>strong</strong> words, <i>two</i> <b>neighbours</b>,
     a link<a epub:type="noteref" href="notes.xhtml#n1"><sup>[1]</sup></a> to a note, a non-breaking&nbsp;space,
     entities &mdash; &ldquo;like these&rdquo; &amp; caf&eacute;, and a line<br/>break.</p>
  <p>&nbsp;</p>
  <p>Short.</p>
  <p>Averyveryveryverylongwordwithoutanyspacesatallthatiswiderthananynarrowterminalcouldeverbe and then some
     more words after it.</p>
  <hr/>
  <div class="poem">
    <div>First line of a poem,</div>
    <div>second line of a poem.</div>
  </div>
  <blockquote><p>A quotation inside the text, which is an ordinary paragraph.</p><p>Quoted Person</p></blockquote>
  <p>He said <q>quoted words</q> and left.</p>
</section>
</body></html>`},
		entry{"EPUB/text/chapters-2-3.xhtml", head + `<body>
<h2 id="c2">Chapter Two</h2>
<h3>Lists and a Table</h3>
<p><span epub:type="pagebreak" id="page2">2</span>Things to take:</p>
<ul>
  <li>a book</li>
  <li>a <em>good</em> terminal
    <ol start="3">
      <li>with colours</li>
      <li>with at least twenty columns, since anything narrower than that cannot show a book at all</li>
    </ol>
  </li>
  <li><p>patience</p><p>and more patience</p></li>
</ul>
<table>
  <caption>What is read</caption>
  <thead><tr><th>Format</th><th>Since</th></tr></thead>
  <tbody>
    <tr><td>FB2</td><td>the beginning</td></tr>
    <tr><td>EPUB</td><td>issue 84</td></tr>
  </tbody>
</table>
<dl><dt>Spine</dt><dd>The reading order of a book.</dd></dl>
<pre>
func main() {
	fmt.Println("kept  as  it  is")

}
</pre>
<h2 id="c3">Chapter Three</h2>
<p>Sloppy HTML: a paragraph that is not closed
<p>another one, with <b>bold that is not closed
<div>and a block right in it.</div>
Text without a paragraph around it.
<img src="../images/cover.png" alt="not shown">
<script>document.write("not shown");</script>
<p hidden="hidden">Not shown.</p>
</body></html>`},
		entry{"EPUB/text/chapter-4.html", `<html><head><meta http-equiv="Content-Type" content="text/html; charset=windows-1251"></head>
<body><h2>` + string(testsupport.Windows1251(t, "Глава четвёртая")) + `</h2>
<p>` + string(testsupport.Windows1251(t, "Съешь же ещё этих мягких французских булок, да выпей чаю — в другой кодировке, чем остальные главы.")) + `</p>
<p>The last paragraph of the book.</p>
</body></html>`},
		entry{"EPUB/text/notes.xhtml", head + `<body>
<aside epub:type="footnote" id="n1"><p>A note outside the reading order: not read.</p></aside>
</body></html>`},
	)
}

// rowCells returns the number of cells a row of the book takes on a
// terminal, counted as the formatter counts them.
func rowCells(row string) int {
	cells := 0
	for row != "" {
		size, w := fb2text.TerminalCells(row)
		cells += w
		row = row[size:]
	}
	return cells
}

// The golden file holds everything that comes out of an EPUB: the
// description, the parsed lines, and the text fb2text.FormatBook makes of
// them for the widths and both ways of justification the golden files of the
// FB2 parser use. It makes any change of the output visible, and no row may
// be wider than its width in cells (#49).
//
// To accept a change on purpose: go test ./internal/epub -update
func TestGolden(t *testing.T) {
	book := goldenBook(t)
	info, parsed, err := parse(book)
	if err != nil {
		t.Fatal(err)
	}

	var out strings.Builder
	fmt.Fprintf(&out, "== info\n%+v\n", info)
	out.WriteString("== parsed\n")
	out.WriteString(show(parsed))
	for _, width := range []int{30, 33, 80, 20, 25} {
		for _, justify := range []bool{false, true} {
			fmt.Fprintf(&out, "== width %d justify %v\n", width, justify)
			lines, err := fb2text.FormatBook(parsed, width, justify)
			if err != nil {
				t.Fatal(err)
			}
			for i, line := range lines {
				if cells := rowCells(line); cells > width {
					t.Errorf("width %d, justify %v: row %d %q takes %d cells", width, justify, i+1, line, cells)
				}
			}
			out.WriteString(showText(lines))
		}
	}
	got := out.String()

	goldenPath := filepath.Join("testdata", "sample.golden")
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(goldenPath, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}

	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatal(err)
	}
	wantLines := strings.Split(string(want), "\n")
	gotLines := strings.Split(got, "\n")
	for i := 0; i < len(gotLines) || i < len(wantLines); i++ {
		var g, w string
		if i < len(gotLines) {
			g = gotLines[i]
		}
		if i < len(wantLines) {
			w = wantLines[i]
		}
		if g != w {
			t.Fatalf("output differs from %s at line %d:\n got  %q\n want %q", goldenPath, i+1, g, w)
		}
	}
}

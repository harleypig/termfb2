package epub

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/fb2text"
	"github.com/harleypig/termreader/internal/testsupport"
)

// A link lands on the character its target begins at, counted in runes as
// Row counts them (#195): a target in the same line after two-cell
// characters and a combining one, a second target later in that line, a
// target in an earlier document, a fragment that is in no element (the
// document's first line, as the package documentation says), a document
// that is not in the book, and an id given twice in one line and twice in
// the document, which lands on its first element.
//
// Goes red if the offset is counted in bytes (the link "jump" would land
// at 16, not 11), if the white space squeezed between two tags is counted
// as written, if the count of a line is carried into the next, if a later
// element with the same id wins, or if a link to a document that is not
// read says it lands.
func TestLinksLandOnTheirCharacter(t *testing.T) {
	// built from its number: an escape typed into the source is easily
	// turned into the invisible character itself
	acute := string(rune(0x301))
	data := zipOf(t,
		entry{"mimetype", mimetype},
		entry{"META-INF/container.xml", containerFor("OEBPS/content.opf")},
		entry{"OEBPS/content.opf", packageOf(`<dc:title>Land</dc:title>`, "one.xhtml", "two.xhtml")},
		entry{"OEBPS/one.xhtml", page(`<p id="top">Top.</p>`)},
		entry{"OEBPS/two.xhtml", page(`<p>漢字 e` + acute + ` <a href="#here">jump</a>  <b id="here">x</b> 字<i id="two">y</i> ` +
			`<a href="one.xhtml#top">up</a> <a href="#two">two</a> <a href="#none">no</a> <a href="three.xhtml">gone</a> <code id="two">z</code></p>` +
			`<p id="here">Again.</p><p>Then <b id="three">w</b> <a href="#three">three</a>.</p>`)},
	)
	_, lines, err := Parse(bytes.NewReader(data), int64(len(data)), true)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := lines[3].Text, "漢字 e"+acute+" jump x 字y up two no gone z"; got != want {
		t.Fatalf("text %q, want %q\n%v", got, want, lines)
	}
	want := "jump>#here@3:11 up>one.xhtml#top@1:0 two>#two@3:14 no>#none@3:0? gone>three.xhtml"
	if got := epubLinks(lines[3]); got != want {
		t.Errorf("links\n%s\nwant\n%s", got, want)
	}
	// a target in a later line, shorter than the first, is counted from
	// the beginning of its own line
	if got := epubLinks(lines[5]); got != "three>#three@5:5" {
		t.Errorf("links of %v: %s", lines[5], got)
	}
	// the character a link lands on is the first of its target's text
	for _, l := range lines[3].Links {
		if !l.Lands {
			continue
		}
		target := []rune(lines[l.Target.Line].Text)
		first := map[string]rune{"#here": 'x', "one.xhtml#top": 'T', "#two": 'y', "#none": '漢'}[l.Href]
		if l.Target.Offset >= len(target) || target[l.Target.Offset] != first {
			t.Errorf("%s lands at %+v, want on %q", l.Href, l.Target, first)
		}
	}
}

// An element with an id and no text at the end of a paragraph lands on the
// paragraph's last character (#160), as in an FB2 book: the line it ends,
// and inside its text. Red if the place counts the space trimmed from the
// end of the line, or the character after the last.
func TestEmptyElementAtTheEndLandsOnTheLastCharacter(t *testing.T) {
	for _, end := range []string{`Text <a id="e"></a>`, `Text<span id="e"></span>`, `Text <b id="e"> </b>`} {
		_, lines := mustParse(t, bookOf(t, `<p>`+end+`</p><p>Next.</p><p><a href="#e">go</a></p>`))
		if got, want := epubLinks(lines[3]), "go>#e@1:3"; got != want {
			t.Errorf("%s: %s, want %s\n%v", end, got, want, lines)
		}
	}
}

// The last character an element without text at the end of a paragraph
// lands on is counted in runes, as Row counts them, whatever the line ends
// in: two-cell characters, a combining character (the place is the
// combining character, in the row of the letter it is on), one character
// only. Several such elements all land there, an element at the very
// beginning, or with text of its own, keeps its place, and so does one at
// the end of a line a <br> ends or of a heading.
//
// Red if the last character is counted in bytes: "漢字" is six bytes, and
// the clamp at five lets the place through at 3, past the line's end. Red
// as well if only the first of several elements is clamped, or the clamp
// reaches an element whose place was inside the line.
func TestEmptyElementsAtTheEndCountCharacters(t *testing.T) {
	acute := string(rune(0x301))
	for _, tt := range []struct{ para, want string }{
		{`<p>漢字 <a id="e"></a></p>`, "go>#e@1:1 f>#f@1:0? g>#g@1:0?"},
		{`<p>Texte` + acute + ` <a id="e"></a></p>`, "go>#e@1:5 f>#f@1:0? g>#g@1:0?"},
		{`<p>X <a id="e"></a></p>`, "go>#e@1:0 f>#f@1:0? g>#g@1:0?"},
		{`<p>Text <a id="e"></a><a id="f"></a> <span id="g"></span></p>`, "go>#e@1:3 f>#f@1:3 g>#g@1:3"},
		{`<p><a id="e"></a>Text <a id="f"></a></p>`, "go>#e@1:0 f>#f@1:3 g>#g@1:0?"},
		{`<p>Text <b id="g">here</b> <a id="e"></a></p>`, "go>#e@1:8 f>#f@1:0? g>#g@1:5"},
		{`<p>Text <a id="e"></a><br/>More</p>`, "go>#e@1:3 f>#f@1:0? g>#g@1:0?"},
		{`<h2>Title <a id="e"></a></h2>`, "go>#e@1:4 f>#f@1:0? g>#g@1:0?"},
	} {
		_, lines := mustParse(t, bookOf(t, tt.para+`<p>Next.</p>`+
			`<p><a href="#e">go</a> <a href="#f">f</a> <a href="#g">g</a></p>`))
		if got := epubLinks(lines[len(lines)-1]); got != tt.want {
			t.Errorf("%s: %s, want %s\n%v", tt.para, got, tt.want, lines)
		}
	}
}

// Finding where the elements with an id are costs what the paragraph is
// long, however many elements it holds (#195). One paragraph of 100,000
// elements, each with an id, took about 37 seconds when the text of the
// line was counted again for each id and each id was looked for among the
// ones waiting for the line; it takes a tenth of a second now.
//
// Goes red if either comes back: four times the ids would take about
// sixteen times as long, past testsupport.LinearBound. The ratio is read
// rather than a time, as the race detector makes the linear work forty
// times slower. The offsets read here go red if the count that replaced
// the old one is wrong.
func TestIDsOfOneLongParagraphCostItsLength(t *testing.T) {
	// a book of one paragraph of n elements with an id each, and three
	// links to them: the first, the second and the last
	book := func(n int) []byte {
		var body strings.Builder
		body.WriteString(`<p>`)
		for k := range n {
			fmt.Fprintf(&body, `<span id="i%d">漢%d</span> `, k, k)
		}
		fmt.Fprintf(&body, `<a href="#i0">a</a> <a href="#i1">b</a> <a href="#i%d">c</a></p>`, n-1)
		return zipOf(t,
			entry{"mimetype", mimetype},
			entry{"META-INF/container.xml", containerFor("OEBPS/content.opf")},
			entry{"OEBPS/content.opf", packageOf(`<dc:title>Ids</dc:title>`, "one.xhtml")},
			entry{"OEBPS/one.xhtml", page(body.String())},
		)
	}

	data := book(20_000)
	_, lines, err := Parse(bytes.NewReader(data), int64(len(data)), true)
	if err != nil {
		t.Fatal(err)
	}
	// element k is "漢", k's digits and a space; the last begins after the
	// 19,999 before it, of 1 to 5 digits
	offset := 3*10 + 4*90 + 5*900 + 6*9000 + 7*9999
	want := fmt.Sprintf("a>#i0@1:0 b>#i1@1:3 c>#i19999@1:%d", offset)
	if got := epubLinks(lines[1]); got != want {
		t.Errorf("links %s, want %s", got, want)
	}

	growth := testsupport.Growth(t, 10_000, func(n int) func() {
		data := book(n)
		return func() { _, _, _ = Parse(bytes.NewReader(data), int64(len(data)), true) }
	})
	if growth > testsupport.LinearBound {
		t.Errorf("four times the ids took %.1f times as long, want at most %d", growth, testsupport.LinearBound)
	}
}

// Marks and links nested deeper than maxOpen are not handed on, and their
// text stays (#195). A mark open over a line break is noted again in each
// line, so 2,000 marks nested around 2,000 line breaks were four million
// marks, a quarter of a gigabyte, from a document of 30 KB; 4,000 took a
// gigabyte.
//
// Goes red if the bound goes (every line would carry 2,000 marks), if it
// drops the text of what it does not hand on, if it is taken from the
// emphasis (Emphasis is unchanged: one part per line), or if the marks and
// links it keeps are not the outermost ones.
func TestDeepMarksAndLinksBounded(t *testing.T) {
	const n = 2000
	html := "<div>" + strings.Repeat(`<b><a href="#x">`, n) + strings.Repeat("l<br/>", n) +
		strings.Repeat("</a></b>", n) + "</div>"
	lines := convertHTML([]byte(html))
	if len(lines) != n {
		t.Fatalf("%d lines, want %d", len(lines), n)
	}
	for i, l := range lines {
		if l.Text != "l" || len(l.Emphasis) != 1 || len(l.Marks) != maxOpen || len(l.Links) != maxOpen {
			t.Fatalf("line %d: text %q, %d emphasised parts, %d marks, %d links; want \"l\", 1, %d, %d",
				i, l.Text, len(l.Emphasis), len(l.Marks), len(l.Links), maxOpen, maxOpen)
		}
	}
	// a mark the bound leaves out is still emphasis, and still text
	lines = convertHTML([]byte("<p>" + strings.Repeat("<b>", maxOpen) + "a <b>deep</b> z" + strings.Repeat("</b>", maxOpen) + "</p>"))
	if len(lines) != 1 || lines[0].Text != "a deep z" || len(lines[0].Marks) != maxOpen ||
		lines[0].String() != `paragraph |a deep z| [0:8 "a deep z"]` {
		t.Errorf("lines %v, marks %v", lines, lines[0].Marks)
	}
	// past the bound a mark of a kind not open is handed on, so no kind on
	// the text is lost, and the marks open stay under the bound and the
	// kinds: n marks of every kind in turn around n line breaks
	kinds := []string{"em", "i", "strong", "b", "u", "s", "del", "ins", "code", "sub", "sup", "cite", "small", "mark"}
	var open, shut strings.Builder
	for i := range n {
		k := kinds[i%len(kinds)]
		open.WriteString("<" + k + ">")
		shut.WriteString("</" + kinds[(n-1-i)%len(kinds)] + ">")
	}
	lines = convertHTML([]byte("<div>" + open.String() + strings.Repeat("l<br/>", n) + shut.String() + "</div>"))
	for i, l := range lines {
		if len(l.Marks) > maxOpen+len(kinds) {
			t.Fatalf("line %d: %d marks, more than %d", i, len(l.Marks), maxOpen+len(kinds))
		}
	}
	lines = convertHTML([]byte("<p>" + strings.Repeat("<u>", maxOpen) + "a <b>deep</b> z" + strings.Repeat("</u>", maxOpen) + "</p>"))
	if len(lines) != 1 || len(lines[0].Marks) != maxOpen+1 || lines[0].Marks[maxOpen].Kind != fb2text.Bold ||
		epubMarks(lines[0])[len(epubMarks(lines[0]))-len("bold:deep"):] != "bold:deep" {
		t.Errorf("a bold part inside %d underlines: marks %v", maxOpen, lines[0].Marks)
	}
}

// The kind of block of a line costs nothing per open element (#195). A
// line under 100,000 open elements searched all of them for a block, so
// 100,000 lines under 100,000 spans were ten billion steps; it takes a
// fraction of a second now. Goes red if the search comes back: four times
// the lines and spans would take sixteen times as long, past
// testsupport.LinearBound.
func TestBlockOfDeepLinesCostsNothingPerElement(t *testing.T) {
	// n lines under n spans in a block quote
	html := func(n int) []byte {
		return []byte("<blockquote>" + strings.Repeat("<span>", n) + strings.Repeat("l<br/>", n) + "</blockquote>")
	}

	const n = 10_000
	lines := convertHTML(html(n))
	if len(lines) != n || lines[0].Block != fb2text.QuoteBlock || lines[n-1].Block != fb2text.QuoteBlock {
		t.Errorf("%d lines; first %v block %d", len(lines), lines[0], lines[0].Block)
	}

	growth := testsupport.Growth(t, n, func(n int) func() {
		data := html(n)
		return func() { convertHTML(data) }
	})
	if growth > testsupport.LinearBound {
		t.Errorf("four times the lines took %.1f times as long, want at most %d", growth, testsupport.LinearBound)
	}
}

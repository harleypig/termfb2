package epub

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/fb2text"
)

// The parser hands on what the book says beside the text of a line (#195):
// the tests here read it back in a short form and leave the text itself to
// the tests that always read it.

// epubMarks writes the marks of the line with text as "kind:text", in their
// order.
func epubMarks(l fb2text.Line) string {
	var out []string
	for _, m := range l.Marks {
		out = append(out, fmt.Sprintf("%s:%s", m.Kind, l.Text[m.Start:m.End]))
	}
	return strings.Join(out, " ")
}

// textLines returns the lines with text of an HTML document.
func textLines(body string) []fb2text.Line {
	var found []fb2text.Line
	for _, l := range convertHTML([]byte(body)) {
		if l.Text != "" {
			found = append(found, l)
		}
	}
	return found
}

func TestMarksCarryTheirKind(t *testing.T) {
	for _, c := range []struct{ body, want string }{
		{"<p>a <em>b</em> <i>c</i> <strong>d</strong> <b>e</b></p>", "emphasised:b italic:c strong:d bold:e"},
		{"<p><u>u</u> <s>s</s> <strike>k</strike> <del>d</del> <ins>i</ins></p>",
			"underlined:u struck:s struck:k deleted:d inserted:i"},
		{"<p><code>c</code> <tt>t</tt> <kbd>k</kbd> <samp>s</samp></p>", "code:c code:t code:k code:s"},
		{"<p>H<sub>2</sub>O x<sup>2</sup> <cite>Book</cite> <small>fine</small> <mark>hi</mark></p>",
			"subscript:2 superscript:2 cited:Book small:fine highlighted:hi"},
		// nested and overlapping: the outer first
		{"<p><i>one <b>two</b> <i>three</i></i></p>", "italic:one two three bold:two italic:three"},
		// white space around a mark is no part of it
		{"<p>a<em> b </em>c</p>", "emphasised:b"},
		{"<p>a<code> </code>b</p>", ""},
	} {
		lines := textLines(c.body)
		if len(lines) != 1 {
			t.Fatalf("%s: %d lines", c.body, len(lines))
		}
		if got := epubMarks(lines[0]); got != c.want {
			t.Errorf("%s: marks %q, want %q", c.body, got, c.want)
		}
	}
}

// A mark that goes on over a line break is noted in each line.
func TestMarksOverLineBreak(t *testing.T) {
	lines := textLines("<p><i>one<br/>two</i> three</p>")
	if len(lines) != 2 || epubMarks(lines[0]) != "italic:one" || epubMarks(lines[1]) != "italic:two" {
		t.Errorf("lines %v", lines)
	}
}

// Emphasis means what it meant before marks were carried: em, i, strong
// and b, merged.
func TestEmphasisUnchangedBesideMarks(t *testing.T) {
	lines := textLines("<p><i>one <b>two</b></i> <code>three</code></p>")
	if len(lines) != 1 || lines[0].String() != `paragraph |one two three| [0:7 "one two"]` {
		t.Errorf("lines %v", lines)
	}
}

// epubLinks writes the links of a line as "text>address", with "!" for a
// link to a note and "@line:offset" for where one lands.
func epubLinks(l fb2text.Line) string {
	var out []string
	for _, k := range l.Links {
		s := l.Text[k.Start:k.End] + ">" + k.Href
		if k.Note {
			s += "!"
		}
		if k.Lands {
			s += fmt.Sprintf("@%d:%d", k.Target.Line, k.Target.Offset)
		}
		if k.Fallback {
			s += "?"
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

// Every link reaches the caller with its address as the book gives it, one
// inside the book with where it lands, in its own document or another,
// before or after it.
func TestLinksCarryTheirAddress(t *testing.T) {
	data := zipOf(t,
		entry{"mimetype", mimetype},
		entry{"META-INF/container.xml", containerFor("OEBPS/content.opf")},
		entry{"OEBPS/content.opf", packageOf(`<dc:title>Links</dc:title>`, "text/one.xhtml", "text/two.xhtml")},
		entry{"OEBPS/text/one.xhtml", page(`<p id="top">See <a epub:type="noteref" href="two.xhtml#n1">1</a>, <a href="https://example.org">the site</a>, ` +
			`<a href="#later">later</a>, <a href="two.xhtml">two</a>, <a href="missing.xhtml#x">gone</a> and <a role="doc-noteref" href="#nowhere">here</a>.</p>` +
			`<p>Then <b id="later">this</b>.</p>`)},
		entry{"OEBPS/text/two.xhtml", page(`<p>Back <a href="one.xhtml#top">up</a>.</p><aside id="n1"><p>The note.</p></aside>`)},
	)
	_, lines, err := Parse(bytes.NewReader(data), int64(len(data)), true)
	if err != nil {
		t.Fatal(err)
	}
	want := "1>two.xhtml#n1!@5:0 the site>https://example.org later>#later@2:5 two>two.xhtml@4:0 gone>missing.xhtml#x here>#nowhere!@1:0?"
	if got := epubLinks(lines[1]); got != want {
		t.Errorf("links\n%s\nwant\n%s\n(lines %v)", got, want, lines)
	}
	if got := epubLinks(lines[4]); got != "up>one.xhtml#top@1:0" {
		t.Errorf("links of %v: %s", lines[4], got)
	}
}

// A link without text of its own stands where it is in its line, and a
// link over a line break is noted in each line.
func TestLinksWithoutTextAndOverBreaks(t *testing.T) {
	lines := textLines(`<p>A <a href="x"><img src="p.png"/></a> b <a href="y">one<br/>two</a></p>`)
	if len(lines) != 2 || epubLinks(lines[0]) != ">x one>y" || lines[0].Links[0].Start != 1 || epubLinks(lines[1]) != "two>y" {
		t.Errorf("lines %v", lines)
	}
}

package epub

import (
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

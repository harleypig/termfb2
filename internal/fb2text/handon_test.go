package fb2text

import (
	"fmt"
	"strings"
	"testing"
)

// The parser hands on what the book says beside the text of a line (#195):
// the tests here read it back in a short form, one line of the book a
// string, and leave the text itself to the tests that always read it.

// marksOf writes the marks of the line with text as "kind:text", in their
// order, a Styled mark as "styled(name):text".
func marksOf(l Line) string {
	var out []string
	for _, m := range l.Marks {
		kind := m.Kind.String()
		if m.Name != "" {
			kind += "(" + m.Name + ")"
		}
		out = append(out, fmt.Sprintf("%s:%s", kind, l.Text[m.Start:m.End]))
	}
	return strings.Join(out, " ")
}

// textLine returns the only line with text of a body, failing the test if
// there is not exactly one.
func textLine(t *testing.T, body string) Line {
	t.Helper()
	var found []Line
	for _, l := range parseBody(t, body) {
		if l.Text != "" {
			found = append(found, l)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%s: %d lines with text, want 1:\n%s", body, len(found), show(found))
	}
	return found[0]
}

func TestMarksCarryTheirKind(t *testing.T) {
	for _, c := range []struct{ body, want string }{
		{"<p>a <emphasis>b</emphasis> <strong>c</strong></p>", "emphasised:b strong:c"},
		{"<p>H<sub>2</sub>O and x<sup>2</sup></p>", "subscript:2 superscript:2"},
		{"<p><strikethrough>gone</strikethrough> <code>x = 1</code></p>", "struck:gone code:x = 1"},
		{`<p>a <style name="radio">over the air</style> b</p>`, "styled(radio):over the air"},
		// nested and of one kind: two marks, the outer first
		{"<p><emphasis>one <strong>two</strong> <emphasis>three</emphasis></emphasis></p>",
			"emphasised:one two three strong:two emphasised:three"},
		// the spaces at the ends of a mark are no part of it
		{"<p>a<emphasis> b </emphasis>c</p>", "emphasised:b"},
		// a mark on nothing but a space marks nothing
		{"<p>a<code> </code>b</p>", ""},
	} {
		if got := marksOf(textLine(t, "<section>"+c.body+"</section>")); got != c.want {
			t.Errorf("%s: marks %q, want %q", c.body, got, c.want)
		}
	}
}

// Emphasis means what it meant before marks were carried: the emphasised
// and the strong parts, merged, for the callers that read it.
func TestEmphasisUnchangedBesideMarks(t *testing.T) {
	l := textLine(t, "<section><p><emphasis>one <strong>two</strong></emphasis> <code>three</code></p></section>")
	if got := l.String(); got != `paragraph |one two three| [0:7 "one two"]` {
		t.Errorf("line %s", got)
	}
}

// linksOf writes the links of a line as "text>address", with "!" for a
// link to a note and "@line:offset" for where one lands.
func linksOf(l Line) string {
	var out []string
	for _, k := range l.Links {
		s := l.Text[k.Start:k.End] + ">" + k.Href
		if k.Note {
			s += "!"
		}
		if k.Lands {
			s += fmt.Sprintf("@%d:%d", k.Target.Line, k.Target.Offset)
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

// Every link reaches the caller with its address as the book gives it, one
// inside the book with where it lands; no kind of link is left out.
func TestLinksCarryTheirAddress(t *testing.T) {
	lines := parseBody(t, `<section><p>See <a l:href="#n1" type="note">[1]</a>, <a l:href="https://example.org/a b">the site</a>, `+
		`<a l:href="#nowhere">gone</a>, <a l:href="#p2">here <emphasis>x</emphasis></a> and <a l:href="#n1"><image l:href="#pic"/></a>.</p>`+
		`<p>Two <strong id="p2">words</strong>.</p></section></body><body name="notes">`+
		`<section id="n1"><title><p>1</p></title><p>The note.</p></section>`)
	if got, want := lines[1].Text, "See [1], the site, gone, here x and ."; got != want {
		t.Fatalf("text %q, want %q", got, want)
	}
	want := "[1]>#n1!@4:0 the site>https://example.org/a b gone>#nowhere here x>#p2@2:4 >#n1@4:0"
	if got := linksOf(lines[1]); got != want {
		t.Errorf("links\n%s\nwant\n%s\n(lines\n%s)", got, want, show(lines))
	}
	if lines[1].Links[4].Start != len("See [1], the site, gone, here x and ") {
		t.Errorf("the link without text stands at %d", lines[1].Links[4].Start)
	}
}

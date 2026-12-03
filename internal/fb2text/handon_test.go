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

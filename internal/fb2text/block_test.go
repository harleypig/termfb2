package fb2text

import "testing"

// A line says what kind of block it came from where the book says more
// than its Kind does (#195, for the space between paragraphs of #187).
func TestLineSaysItsBlock(t *testing.T) {
	lines := parseBody(t, `<section><subtitle>Sub</subtitle><p>Plain.</p>`+
		`<poem><stanza><v>One,</v><v>two.</v></stanza><text-author>Poet</text-author></poem>`+
		`<cite><p>Said.</p><text-author>Who</text-author></cite>`+
		`<table><tr><td>Cell</td><th>Head</th></tr></table>`+
		`<epigraph><p>Epi.</p><text-author>Them</text-author></epigraph></section>`)
	want := map[string]Block{
		"Sub": SubtitleBlock, "Plain.": PlainBlock, "One,": VerseBlock, "two.": VerseBlock,
		"Poet": AuthorBlock, "Said.": CiteBlock, "Who": AuthorBlock, "Cell": TableBlock,
		"Head": TableBlock, "Epi.": PlainBlock, "Them": PlainBlock,
	}
	for _, l := range lines {
		if l.Text == "" {
			continue
		}
		if b, ok := want[l.Text]; !ok || l.Block != b || l.Break {
			t.Errorf("%v: block %d, break %v; want %d", l, l.Block, l.Break, b)
		}
	}
}

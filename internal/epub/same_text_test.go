package epub

import (
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/fb2text"
)

// What a line carries beside its text changes neither the text nor which
// line holds it (#195): a document with marks, links, blocks and notes
// gives the lines of the same document without them, so the places in the
// book and their fingerprints, made from the line numbers and texts, stay
// as they were. The rows shown are the same too.
func TestMoreBesideTheTextChangesNoText(t *testing.T) {
	const rich = `<p>See <a epub:type="noteref" href="#n1">[1]</a>, <a href="https://example.org">a <code>site</code></a>.</p>` +
		`<blockquote><p>One <u>line</u><br/>two <del>lines</del></p></blockquote>` +
		`<aside epub:type="footnote" id="n1"><p>The <sup>note</sup>.</p></aside>`
	plain := rich
	for _, tag := range []string{`<a epub:type="noteref" href="#n1">`, `<a href="https://example.org">`, "</a>",
		"<code>", "</code>", "<u>", "</u>", "<del>", "</del>", "<sup>", "</sup>", ` epub:type="footnote" id="n1"`} {
		plain = strings.ReplaceAll(plain, tag, "")
	}
	plain = strings.NewReplacer("<blockquote>", "<div>", "</blockquote>", "</div>").Replace(plain)

	got, want := convertHTML([]byte(rich)), convertHTML([]byte(plain))
	if len(got) != len(want) {
		t.Fatalf("lines %v, want %v", got, want)
	}
	for i := range got {
		if got[i].String() != want[i].String() {
			t.Errorf("line %d: %v, want %v", i, got[i], want[i])
		}
	}
	for _, width := range []int{20, 33, 80} {
		for _, justify := range []bool{false, true} {
			a, _ := fb2text.FormatBook(got, width, justify)
			b, _ := fb2text.FormatBook(want, width, justify)
			if strings.Join(a, "\n") != strings.Join(b, "\n") {
				t.Errorf("width %d, justify %v: rows differ", width, justify)
			}
		}
	}
	if len(got[0].Links) != 2 || got[1].Block != fb2text.QuoteBlock || !got[1].Break || got[3].Note != "n1" {
		t.Errorf("the rich document carries nothing more: %v", got)
	}
}

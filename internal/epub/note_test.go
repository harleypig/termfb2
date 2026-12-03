package epub

import "testing"

// A line of a note says so, with the id a link reaches it by: an element
// whose epub:type or role names it a note (#195).
func TestNoteLinesSaySo(t *testing.T) {
	lines := textLines(`<p>Text.</p>` +
		`<aside epub:type="footnote" id="f1"><p>Foot.</p><p>More.</p></aside>` +
		`<section epub:type="endnotes"><ol><li epub:type="endnote" id="e1"><p>End.</p></li>` +
		`<li role="doc-endnote" id="e2">Role.</li></ol></section>` +
		`<div role="doc-footnote">No id.</div><p>After.</p>`)
	want := map[string]string{"Text.": "", "Foot.": "f1", "More.": "f1", "1. End.": "e1", "2. Role.": "e2", "No id.": "", "After.": ""}
	if len(lines) != len(want) {
		t.Fatalf("lines %v", lines)
	}
	for _, l := range lines {
		if w, ok := want[l.Text]; !ok || l.Note != w {
			t.Errorf("%v: note %q, want %q", l, l.Note, w)
		}
	}
}

package fb2text

import "testing"

// A line of a note says so, with the id a link reaches it by: the
// outermost section with an id in a body of notes (#195).
func TestNoteLinesSaySo(t *testing.T) {
	lines := parseBody(t, `<section><p>Text <a l:href="#n1" type="note">1</a>.</p></section></body>`+
		`<body name="notes"><title><p>Notes</p></title>`+
		`<section id="n1"><title><p>1</p></title><p>First.</p><empty-line/><section id="inner"><p>Inside.</p></section></section>`+
		`<section><p>No id.</p></section></body><body><section><p>After.</p></section>`)
	want := map[string]string{"Text 1.": "", "Notes": "", "1": "n1", "First.": "n1", "Inside.": "n1", "No id.": "", "After.": ""}
	for i, l := range lines {
		switch {
		case l.Kind == EmptyLine:
			if l.Note != "n1" {
				t.Errorf("line %d %v: note %q", i, l, l.Note)
			}
		case l.Text != "":
			if w, ok := want[l.Text]; !ok || l.Note != w {
				t.Errorf("line %d %v: note %q, want %q", i, l, l.Note, w)
			}
		}
	}
}

package epub

import (
	"testing"

	"github.com/harleypig/termreader/internal/fb2text"
)

// blockLooks returns the look of the block of each line of a book of the
// stylesheet css and the body, by the line's text.
func blockLooks(t *testing.T, css, body string) map[string]fb2text.Style {
	t.Helper()
	lines, table := styledForm(t, styledBook(t, css, body))
	checkForm(t, "book", lines, table)
	out := map[string]fb2text.Style{}
	for i, l := range lines {
		out[l.Text] = table.Table[table.Lines[i].Style]
	}
	return out
}

// lookOf returns the look of the line whose text is text, failing t when
// there is none.
func lookOf(t *testing.T, looks map[string]fb2text.Style, text string) fb2text.Style {
	t.Helper()
	s, ok := looks[text]
	if !ok {
		t.Fatalf("no line %q in %v", text, looks)
	}
	return s
}

// A class is matched in its letter case in the form, as CSS has it, and
// an element name in any case; the box reader is left case-insensitive.
// Falsifiers: the form reading the lowercased class (".Foo" then matches
// class="foo" and "FOO", and ".foo" matches class="Foo"); the selector's
// element lowercased with its classes (P.Foo matching nothing).
func TestFormClassCase(t *testing.T) {
	css := `.Foo { color: red } .foo { font-style: italic } P.Foo { text-align: center }`
	looks := blockLooks(t, css, `<p class="Foo">Upper.</p><p class="foo">Lower.</p><p class="FOO">Shout.</p>`)

	if s := lookOf(t, looks, "Upper."); s.Color != "#ff0000" || s.Slant != "" || s.Align != "center" {
		t.Errorf(`class="Foo": %q, want red, upright and centred`, s.Describe())
	}
	if s := lookOf(t, looks, "Lower."); s.Color != "" || s.Slant != "italic" || s.Align != "" {
		t.Errorf(`class="foo": %q, want italic only`, s.Describe())
	}
	if s := lookOf(t, looks, "Shout."); s.Color != "" || s.Slant != "" || s.Align != "" {
		t.Errorf(`class="FOO": %q, want nothing of the rules`, s.Describe())
	}
}

// A face named in a style attribute keeps its letter case, and one family
// spelled quoted, unquoted, with single or double quotes is one look.
// Falsifiers: the form reading the lowercased style attribute ("iowan old
// style"); the quotes kept as part of the face (four looks, not one).
func TestFormFaceAsWritten(t *testing.T) {
	looks := blockLooks(t, `.s { font-family: 'Iowan Old Style', Serif }`, `<p style="font-family: 'Iowan Old Style', serif">A.</p>`+
		`<p style='font-family: "Iowan Old Style", serif'>B.</p>`+
		`<p style="font-family: Iowan   Old Style, SERIF">C.</p>`+
		`<p class="s">D.</p>`)
	want := "Iowan Old Style, serif"
	for _, text := range []string{"A.", "B.", "C.", "D."} {
		if s := lookOf(t, looks, text); s.Face != want {
			t.Errorf("%s face %q, want %q", text, s.Face, want)
		}
	}
	if looks["A."] != looks["B."] || looks["A."] != looks["C."] || looks["A."] != looks["D."] {
		t.Errorf("the spellings give different looks: %v", looks)
	}
}

package epub

import (
	"fmt"
	"strings"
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

// The rows of the tester's table of CSS cases that the form read wrong.
// Each is a case of its own and was seen red before its fix.
func TestFormCSSCases(t *testing.T) {
	cases := []struct {
		name, css, body string
		line            string
		check           func(fb2text.Style) bool
	}{
		// Falsifier: "!important" matched only without a space after "!"
		// (the style attribute's red wins).
		{"important with a space", `.c { color: blue ! important }`, `<p class="c" style="color: red">X.</p>`,
			"X.", func(s fb2text.Style) bool { return s.Color == "#0000ff" }},
		{"important in capitals", `.c { color: blue !IMPORTANT }`, `<p class="c" style="color: red">X.</p>`,
			"X.", func(s fb2text.Style) bool { return s.Color == "#0000ff" }},
		// Falsifier: hsl() and hsla() not read (no colour, or the earlier
		// one stands).
		{"hsl", `p { color: hsl(120, 100%, 50%) }`, `<p>X.</p>`,
			"X.", func(s fb2text.Style) bool { return s.Color == "#00ff00" }},
		{"hsla drops its alpha", `p { color: hsla(240deg, 100%, 50%, 0.5) }`, `<p>X.</p>`,
			"X.", func(s fb2text.Style) bool { return s.Color == "#0000ff" }},
		{"hsl with spaces and a slash", `p { color: hsl(0 100% 25% / 50%) }`, `<p>X.</p>`,
			"X.", func(s fb2text.Style) bool { return s.Color == "#800000" }},
		{"hsl in turns", `p { color: hsl(0.5turn, 100%, 50%) }`, `<p>X.</p>`,
			"X.", func(s fb2text.Style) bool { return s.Color == "#00ffff" }},
		// Falsifier: any word taken as a colour (notacolour replaces red).
		{"invalid colour word", `p { color: red } p { color: notacolour }`, `<p>X.</p>`,
			"X.", func(s fb2text.Style) bool { return s.Color == "#ff0000" }},
		{"invalid colour in the attribute", `p { color: red }`, `<p style="color: notacolour">X.</p>`,
			"X.", func(s fb2text.Style) bool { return s.Color == "#ff0000" }},
		{"a named colour is kept", `p { color: RebeccaPurple }`, `<p>X.</p>`,
			"X.", func(s fb2text.Style) bool { return s.Color == "rebeccapurple" }},
		{"transparent and currentColor are colours", `p { color: red; background-color: transparent; color: currentColor }`, `<p>X.</p>`,
			"X.", func(s fb2text.Style) bool { return s.Color == "currentcolor" && s.Background == "transparent" }},
		// Falsifier: the shorthand's line height dropped, or kept other
		// than line-height on its own is.
		{"font line height", `p { font: italic bold 12px/30px Georgia, serif }`, `<p>X.</p>`,
			"X.", func(s fb2text.Style) bool { return s.Other == "line-height: 30px" && s.Face == "Georgia, serif" }},
		{"font line height spaced", `p { font: 12px / 1.5 serif }`, `<p>X.</p>`,
			"X.", func(s fb2text.Style) bool { return s.Other == "line-height: 1.5" && s.Size.String() == "12px" }},
		{"line height on its own", `p { line-height: 30px }`, `<p>X.</p>`,
			"X.", func(s fb2text.Style) bool { return s.Other == "line-height: 30px" }},
		{"upper-case class", `.Foo { color: red }`, `<p class="foo">X.</p>`,
			"X.", func(s fb2text.Style) bool { return s.Color == "" }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			looks := blockLooks(t, c.css, c.body)
			if s := lookOf(t, looks, c.line); !c.check(s) {
				t.Errorf("%q", s.Describe())
			}
		})
	}
}

// A stylesheet in UTF-16 with a byte order mark is read, in either byte
// order; one in UTF-16 without one is passed over as not UTF-8 and never
// read as garbage. Falsifier: the byte order mark of UTF-16 not looked for
// (the rule is lost, and with UTF-16 bytes read as UTF-8 the NUL bytes
// make the selectors unreadable).
func TestFormUTF16Sheet(t *testing.T) {
	const css = `.a { color: red }`
	utf16 := func(bigEndian, bom bool) string {
		var b []byte
		if bom {
			if bigEndian {
				b = append(b, 0xfe, 0xff)
			} else {
				b = append(b, 0xff, 0xfe)
			}
		}
		for _, r := range css {
			if bigEndian {
				b = append(b, 0, byte(r))
			} else {
				b = append(b, byte(r), 0)
			}
		}
		return string(b)
	}
	for _, c := range []struct {
		name          string
		sheet         string
		red           bool
		passedContain string
	}{
		{"little-endian", utf16(false, true), true, ""},
		{"big-endian", utf16(true, true), true, ""},
		{"no byte order mark", utf16(false, false), false, "style.css not UTF-8"},
	} {
		t.Run(c.name, func(t *testing.T) {
			lines, table := styledForm(t, styledBook(t, c.sheet, `<p class="a">X.</p>`))
			got := describeForm(lines, table)
			red := len(got) == 1 && strings.Contains(got[0], "colour #ff0000")
			if red != c.red {
				t.Errorf("form %q, want red %v", got, c.red)
			}
			passed := fmt.Sprint(table.PassedOver)
			if c.passedContain == "" && len(table.PassedOver) > 0 || !strings.Contains(passed, c.passedContain) {
				t.Errorf("passed over %s, want %q", passed, c.passedContain)
			}
		})
	}
}

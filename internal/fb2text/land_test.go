package fb2text

import (
	"fmt"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// A link lands on the character its target begins at, counted in runes as
// Row counts them (#195): a target in the same line after two-cell
// characters and a combining one, a second target later in that line, a
// target in an earlier line, an id that is in no element, and an id given
// twice in one line and twice in the book, which lands on its first
// element.
//
// Goes red if the offset is counted in bytes (the link "jump" would land
// at 16, not 11), if the spaces squeezed between two tags are counted as written, if
// the count of a line is carried into the next, if a later element with
// the same id wins, or if a link to no element says it lands.
func TestLinksLandOnTheirCharacter(t *testing.T) {
	// built from its number: an escape typed into the source is easily
	// turned into the invisible character itself
	acute := string(rune(0x301))
	lines := parseBody(t, `<section><p id="top">Top.</p>`+
		`<p>漢字 e`+acute+` <a l:href="#here">jump</a>  <strong id="here">x</strong> 字<emphasis id="two">y</emphasis> `+
		`<a l:href="#top">up</a> <a l:href="#two">two</a> <a l:href="#none">no</a> <code id="two">z</code></p>`+
		`<p id="here">Again.</p></section>`)
	if got, want := lines[2].Text, "漢字 e"+acute+" jump x 字y up two no z"; got != want {
		t.Fatalf("text %q, want %q\n%s", got, want, show(lines))
	}
	if got, want := linksOf(lines[2]), "jump>#here@2:11 up>#top@1:0 two>#two@2:14 no>#none"; got != want {
		t.Errorf("links\n%s\nwant\n%s", got, want)
	}
	// the character a link lands on is the first of its target's text
	for _, l := range lines[2].Links {
		if !l.Lands {
			continue
		}
		target := []rune(lines[l.Target.Line].Text)
		if l.Target.Offset >= len(target) {
			t.Errorf("%s lands past its line: %+v", l.Href, l.Target)
			continue
		}
		first := map[string]rune{"#here": 'x', "#top": 'T', "#two": 'y'}[l.Href]
		if target[l.Target.Offset] != first {
			t.Errorf("%s lands on %q, want %q", l.Href, target[l.Target.Offset], first)
		}
	}
}

// An element with an id and no text at the end of a paragraph lands on the
// paragraph's last character (#160), whether a space stands before it or
// not, and whether it is empty or holds only a space: the line it ends,
// not the next one, and inside its text. Red if the place counts the space
// that is trimmed from the end of the line, or the character after the
// last: the link would land one or two characters past the line's end.
func TestEmptyElementAtTheEndLandsOnTheLastCharacter(t *testing.T) {
	for _, end := range []string{`Text <a id="e"/>`, `Text<a id="e"/>`, `Text <strong id="e"> </strong>`} {
		lines := parseBody(t, `<section><p>`+end+`</p><p>Next.</p><p><a l:href="#e">go</a></p></section>`)
		if got, want := linksOf(lines[3]), "go>#e@1:3"; got != want {
			t.Errorf("%s: %s, want %s\n%s", end, got, want, show(lines))
		}
	}
}

// The last character an element without text at the end of a paragraph
// lands on is counted in runes, as Row counts them, whatever the line ends
// in: two-cell characters, a combining character (the place is the
// combining character, in the row of the letter it is on), one character
// only. Several such elements all land there, and an element at the very
// beginning, or with text of its own, keeps its place.
//
// Red if the last character is counted in bytes: "漢字" is six bytes, and
// the clamp at five lets the place through at 3, past the line's end. Red
// as well if only the first of several elements is clamped, or the clamp
// reaches an element whose place was inside the line.
func TestEmptyElementsAtTheEndCountCharacters(t *testing.T) {
	acute := string(rune(0x301))
	for _, tt := range []struct{ para, want string }{
		{`漢字 <a id="e"/>`, "go>#e@1:1 f>#f g>#g"},
		{`Texte` + acute + ` <a id="e"/>`, "go>#e@1:5 f>#f g>#g"},
		{`X <a id="e"/>`, "go>#e@1:0 f>#f g>#g"},
		{`Text <a id="e"/><a id="f"/> <a id="g"/>`, "go>#e@1:3 f>#f@1:3 g>#g@1:3"},
		{`<a id="e"/>Text <a id="f"/>`, "go>#e@1:0 f>#f@1:3 g>#g"},
		{`Text <strong id="g">here</strong> <a id="e"/>`, "go>#e@1:8 f>#f g>#g@1:5"},
	} {
		lines := parseBody(t, `<section><p>`+tt.para+`</p><p>Next.</p>`+
			`<p><a l:href="#e">go</a> <a l:href="#f">f</a> <a l:href="#g">g</a></p></section>`)
		if got := linksOf(lines[3]); got != tt.want {
			t.Errorf("%s: %s, want %s\n%s", tt.para, got, tt.want, show(lines))
		}
	}
}

// Finding where the elements with an id are costs what the paragraph is
// long, however many elements it holds (#195). One paragraph of 100,000
// elements, each with an id, took about 37 seconds when the text of the
// line was counted again for each element and each id was looked for
// among the ones waiting for the line; it takes a tenth of a second now.
//
// Goes red if either comes back: four times the elements would take about
// sixteen times as long, past testsupport.LinearBound. The ratio is read
// rather than a time, as the race detector makes the linear work forty
// times slower. The offsets read here go red if the count that replaced
// the old one is wrong.
func TestIDsOfOneLongParagraphCostItsLength(t *testing.T) {
	// one paragraph of n elements with an id each, and three links to
	// them: the first, the second and the last
	paragraph := func(n int) string {
		var body strings.Builder
		body.WriteString(`<section><p>`)
		for k := range n {
			fmt.Fprintf(&body, `<emphasis id="i%d">漢%d</emphasis> `, k, k)
		}
		fmt.Fprintf(&body, `<a l:href="#i0">a</a> <a l:href="#i1">b</a> <a l:href="#i%d">c</a></p></section>`, n-1)
		return body.String()
	}

	lines := parseBody(t, paragraph(20_000))
	// element k is "漢", k's digits and a space; the last begins after the
	// 19,999 before it, of 1 to 5 digits
	offset := 3*10 + 4*90 + 5*900 + 6*9000 + 7*9999
	want := fmt.Sprintf("a>#i0@1:0 b>#i1@1:3 c>#i19999@1:%d", offset)
	if got := linksOf(lines[1]); got != want {
		t.Errorf("links %s, want %s", got, want)
	}

	growth := testsupport.Growth(t, 10_000, func(n int) func() {
		body := paragraph(n)
		return func() { parseBody(t, body) }
	})
	if growth > testsupport.LinearBound {
		t.Errorf("four times the ids took %.1f times as long, want at most %d", growth, testsupport.LinearBound)
	}
}

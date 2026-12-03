package fb2text

import (
	"fmt"
	"strings"
	"testing"
	"time"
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

// Finding where the elements with an id are costs what the paragraph is
// long, however many elements it holds (#195). One paragraph of 100,000
// elements, each with an id, took about 37 seconds when the text of the
// line was counted again for each element and each id was looked for
// among the ones waiting for the line; it takes a tenth of a second now.
//
// Goes red, past the bound, if either comes back; the offsets read here
// go red if the count that replaced them is wrong. The bound leaves room
// for a runner many times slower than this machine.
func TestIDsOfOneLongParagraphCostItsLength(t *testing.T) {
	const n = 100_000
	var body strings.Builder
	body.WriteString(`<section><p>`)
	for k := range n {
		fmt.Fprintf(&body, `<emphasis id="i%d">漢%d</emphasis> `, k, k)
	}
	body.WriteString(`<a l:href="#i0">a</a> <a l:href="#i1">b</a> <a l:href="#i99999">c</a></p></section>`)

	start := time.Now()
	lines := parseBody(t, body.String())
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("one paragraph of %d ids took %v", n, took)
	}
	// element k is "漢", k's digits and a space; the last begins after the
	// 99,999 before it, of 1 to 5 digits
	offset := 3*10 + 4*90 + 5*900 + 6*9000 + 7*89999
	want := fmt.Sprintf("a>#i0@1:0 b>#i1@1:3 c>#i99999@1:%d", offset)
	if got := linksOf(lines[1]); got != want {
		t.Errorf("links %s, want %s", got, want)
	}
}

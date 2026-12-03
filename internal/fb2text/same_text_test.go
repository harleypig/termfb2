package fb2text

import (
	"regexp"
	"strings"
	"testing"
)

// What a line carries beside its text changes neither the text nor which
// line holds it (#195): a book with marks, links, blocks, notes and
// pictures gives the lines of the same book without them, so the places in
// the book and their fingerprints, made from the line numbers and texts,
// stay as they were. The rows shown are the same too.
func TestMoreBesideTheTextChangesNoText(t *testing.T) {
	const rich = `<image l:href="#first"/><section id="s1"><subtitle>A <image l:href="#in"/><sub>sub</sub> title</subtitle>` +
		`<image l:href="#between"/><p>See <a l:href="#n1" type="note">[1]</a>, <a l:href="https://example.org">a <code>site</code></a>.</p>` +
		`<p><a l:href="#n1"><image l:href="#alone"/></a></p>` +
		`<poem><stanza><v>One <strikethrough>verse</strikethrough>,</v><v>two <style name="x">verses</style>.</v></stanza></poem>` +
		`</section></body><body name="notes"><section id="n1"><p>The <sup>note</sup>.</p></section><image l:href="#last"/>`
	plain := regexp.MustCompile(`<image [^>]*/>`).ReplaceAllString(rich, "")
	for _, tag := range []string{`<a l:href="#n1" type="note">`, `<a l:href="https://example.org">`, `<a l:href="#n1">`, "</a>",
		"<sub>", "</sub>", "<sup>", "</sup>", "<code>", "</code>", "<strikethrough>", "</strikethrough>",
		`<style name="x">`, "</style>", ` id="s1"`, ` id="n1"`, ` name="notes"`} {
		plain = strings.ReplaceAll(plain, tag, "")
	}
	plain = strings.NewReplacer("<subtitle>", "<p>", "</subtitle>", "</p>", "<v>", "<p>", "</v>", "</p>").Replace(plain)

	got, want := parseBody(t, rich), parseBody(t, plain)
	sameLines(t, got, want)
	for _, width := range []int{20, 33, 80} {
		for _, justify := range []bool{false, true} {
			a, _ := FormatBook(got, width, justify)
			b, _ := FormatBook(want, width, justify)
			if strings.Join(a, "\n") != strings.Join(b, "\n") {
				t.Errorf("width %d, justify %v: rows differ:\n%s\nwant\n%s", width, justify, strings.Join(a, "\n"), strings.Join(b, "\n"))
			}
		}
	}
	if len(got[2].Links) == 0 || got[2].Block != PlainBlock || got[1].Block != SubtitleBlock {
		t.Errorf("the rich book carries nothing more:\n%v\n%v", got[1], got[2])
	}
	const pictures = "0 before #first; 1 in@2 #in; 2 before #between; 3 before #alone >#n1@6:0; 6 after #last"
	if got := picturesIn(got); got != pictures {
		t.Errorf("the rich book carries the pictures\n%s\nwant\n%s", got, pictures)
	}
}

package epub

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/fb2text"
)

// What a line carries beside its text changes neither the text nor which
// line holds it (#195): a document with marks, links, blocks, notes and
// pictures gives the lines of the same document without them, so the places
// in the book and their fingerprints, made from the line numbers and texts,
// stay as they were. The rows shown are the same too.
func TestMoreBesideTheTextChangesNoText(t *testing.T) {
	const rich = `<svg><image href="cover.png"/></svg>` +
		`<p>See <a epub:type="noteref" href="#n1">[1]</a>, <a href="https://example.org">a <code>site</code><img src="i.png"/></a>.</p>` +
		`<p><a href="#n1"><img src="alone.png"/></a></p>` +
		`<blockquote><p>One <u>line</u><br/>two <del>lines</del></p></blockquote><p>&#160;<img src="empty.png"/></p>` +
		`<aside epub:type="footnote" id="n1"><p>The <sup>note</sup>.</p></aside><img src="last.png"/>`
	plain := regexp.MustCompile(`<svg>.*?</svg>|<img [^>]*/>`).ReplaceAllString(rich, "")
	for _, tag := range []string{`<a epub:type="noteref" href="#n1">`, `<a href="https://example.org">`, `<a href="#n1">`, "</a>",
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
	if len(got[0].Links) != 2 || got[1].Block != fb2text.QuoteBlock || !got[1].Break || got[4].Note != "n1" {
		t.Errorf("the rich document carries nothing more: %v", got)
	}
	// the last picture stands after the document, where a book carries it
	// on (TestPicturesOfABook)
	const pictures = "0 before cover.png; 0 in@15 i.png >https://example.org; 1 before alone.png >#n1; 3 before empty.png"
	if got := epubPictures(got); got != pictures {
		t.Errorf("the rich document carries the pictures\n%s\nwant\n%s", got, pictures)
	}
}

// The book of the golden file, whose golden file is the same as before
// pictures were carried, carries its two: the cover in an svg, a document
// without lines, on the start of the next document, and an img after the
// text of a line, at its end.
func TestGoldenBookCarriesItsPictures(t *testing.T) {
	lines := parseData(t, goldenBook(t))
	var got []string
	for _, l := range lines {
		for _, p := range l.Pictures {
			got = append(got, fmt.Sprintf("%v / %d@%d %s %q", l, p.Place, p.At, p.Ref, p.Alt))
		}
	}
	want := []string{
		`section / 1@0 EPUB/images/cover.png ""`,
		`paragraph |Text without a paragraph around it.| / 0@35 EPUB/images/cover.png "not shown"`,
	}
	if lines[0].Kind != fb2text.SectionStart || len(lines[0].Pictures) != 1 {
		t.Errorf("the cover is not on the first line: %v", lines[0])
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("pictures:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

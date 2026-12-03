package epub

import (
	"fmt"
	"strings"
	"testing"
)

// What matching a stylesheet to the blocks of a book costs is bounded for
// the book (maxStyleWork, #172). A stylesheet made of as many rules as fit
// in its size, each matching every paragraph, or of one selector as long as
// the size allows, against thousands of paragraphs, would otherwise cost
// minutes: measured at about 1.5 ms a paragraph, so a document of 200,000
// paragraphs is five minutes. Past the bound the stylesheets are not read
// any more, so the later paragraphs are no boxes; this goes red if the
// bound is taken away (every paragraph a box) or made so small that the
// first paragraphs lose theirs. A book with an ordinary stylesheet, even a
// large one, never comes near the bound: every paragraph of it is a box,
// which goes red if the bound is made too small for real books.
func TestBoxStylesheetWorkBounded(t *testing.T) {
	const paragraphs = 20000
	body := strings.Repeat(`<p class="a">x</p>`, paragraphs)
	countBoxes := func(data []byte) int {
		_, lines := mustParse(t, data)
		n := 0
		for _, l := range lines {
			if l.Box != 0 {
				n++
			}
		}
		return n
	}
	hostile := map[string]string{
		"rules":    strings.Repeat(`.a{border:1px solid}`, maxStyleSize/20),
		"selector": "." + strings.Repeat("a.", maxStyleSize/2-20) + "a{border:1px solid}",
	}
	for name, css := range hostile {
		if n := countBoxes(styledBook(t, css, body)); n == 0 || n >= paragraphs {
			t.Errorf("%s: %d of %d paragraphs are boxes; want some, and the bound to stop the rest", name, n, paragraphs)
		}
	}

	// an ordinary stylesheet of a converted book: 300 rules on classes the
	// paragraphs have, among them the border. Each speaks of a border, as a
	// rule that does not is not kept (parseStyleSheet) and would cost
	// nothing to match
	var css strings.Builder
	for i := range 300 {
		fmt.Fprintf(&css, ".calibre%d { margin: 0 0 0 %dpx; border-top: 0 }\n", i, i)
	}
	css.WriteString(".a { border: 1px solid }\n")
	if n := countBoxes(styledBook(t, css.String(), strings.Repeat(`<p class="calibre7 a">x</p>`, paragraphs))); n != paragraphs {
		t.Errorf("an ordinary stylesheet: %d of %d paragraphs are boxes", n, paragraphs)
	}
}

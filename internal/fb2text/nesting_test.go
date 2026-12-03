package fb2text

import (
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// What a paragraph is in (an epigraph, a title, a cite) is known when its
// tag opens, whatever runs of emphasis it is nested in: the parser does not
// walk back over the open tags at every paragraph (#160 - FB2's isInside).
// A hostile book of n emphasis tags with n paragraphs inside them would cost
// n times n then. Red if each paragraph walks back over the open tags.
func TestDeepEmphasisCostsItsLength(t *testing.T) {
	book := func(n int, paragraph string) string {
		return `<section><epigraph><p>` + strings.Repeat(`<emphasis>`, n) +
			strings.Repeat(paragraph, n) + strings.Repeat(`</emphasis>`, n) + `</p></epigraph></section>`
	}

	// what the paragraphs are, at a depth that is cheap either way
	lines := parseBody(t, book(3, `<p>x</p>`))
	epigraphs := 0
	for _, line := range lines {
		if line.Kind == Epigraph {
			epigraphs++
		}
	}
	if epigraphs != 3 {
		t.Fatalf("%d of the paragraphs inside the emphasis of an epigraph are epigraph lines, want 3:\n%s", epigraphs, show(lines))
	}

	const head = `<?xml version="1.0" encoding="UTF-8"?>
<FictionBook><description><title-info><book-title>Deep</book-title></title-info></description><body>`
	// Empty paragraphs make no lines, so the time is that of the tags: the
	// walk back, if there is one, is most of it.
	growth := testsupport.Growth(t, 8000, func(n int) func() {
		path := testsupport.TempFile(t, "deep.fb2", []byte(head+book(n, `<p/>`)+`</body></FictionBook>`))
		return func() {
			if _, _, err := ParseBook(path, true); err != nil {
				t.Fatal(err)
			}
		}
	})
	if growth > testsupport.LinearBound {
		t.Errorf("four times the depth and the paragraphs took %.1f times as long, want at most %d", growth, testsupport.LinearBound)
	}
}

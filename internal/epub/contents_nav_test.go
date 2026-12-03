package epub

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// A navigation document in the spine of thousands of entries that are
// found nowhere, flat or nested, each with a heading of its own: the table
// is the headings of the other documents, none of the navigation
// document's (#160), and reading it costs what the book is long.
func TestContentsEPUBNavInSpineOfThousands(t *testing.T) {
	books := map[string]func(n int) []byte{
		"flat": func(n int) []byte {
			var b strings.Builder
			for k := range n {
				fmt.Fprintf(&b, `<li><h2>Heading %d</h2><a href="../gone.xhtml#x%d">Gone %d</a></li>`, k, k, k)
			}
			return lyingBook(t, navOf(`<nav epub:type="toc"><h1>Contents</h1><ol>`+b.String()+`</ol></nav>`), "", true)
		},
		"nested": func(n int) []byte {
			var b strings.Builder
			for k := range n {
				fmt.Fprintf(&b, `<li><h2>Heading %d</h2><a href="../gone.xhtml#x%d">Gone %d</a><ol>`, k, k, k)
			}
			b.WriteString(strings.Repeat("</ol></li>", n))
			return lyingBook(t, navOf(`<nav epub:type="toc"><h1>Contents</h1><ol>`+b.String()+`</ol></nav>`), "", true)
		},
	}
	for name, book := range books {
		t.Run(name, func(t *testing.T) {
			const n = 2000
			lines, toc := contentsOf(t, book(n))
			if got := tocText(t, lines, toc); got != headingsTOC {
				t.Fatalf("table:\n%.400s\nwant:\n%s", got, headingsTOC)
			}
			growth := testsupport.Growth(t, n, func(n int) func() {
				data := book(n)
				return func() { _, _, _, _ = ParseContents(bytes.NewReader(data), int64(len(data))) }
			})
			if growth > testsupport.LinearBound {
				t.Errorf("four times the entries took %.1f times as long, want at most %d", growth, testsupport.LinearBound)
			}
		})
	}
}

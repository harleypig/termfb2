package epub

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// A reference with a query ("style.css?v=2") names the file without it
// (#160): for a document of the spine, a stylesheet, a link, a picture and
// an entry of the table of contents alike. A file whose name holds the "?"
// is still found by it.
func TestReferenceWithAQuery(t *testing.T) {
	opf := `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0" unique-identifier="id">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">` + plainMetadata + `</metadata>
  <manifest>
    <item id="d1" href="ch1.xhtml?v=1" media-type="application/xhtml+xml"/>
    <item id="d2" href="ch2.xhtml" media-type="application/xhtml+xml"/>
    <item id="ncx" href="toc.ncx?v=3" media-type="application/x-dtbncx+xml"/>
  </manifest>
  <spine toc="ncx"><itemref idref="d1"/><itemref idref="d2"/></spine>
</package>`
	ch1 := `<?xml version="1.0" encoding="UTF-8"?>
<html xmlns="http://www.w3.org/1999/xhtml">
<head><title>A page</title><link rel="stylesheet" href="style.css?v=2"/></head>
<body><div class="n"><p>One <a href="ch2.xhtml?x=1#t">on</a>.</p><p>Two.</p></div>` +
		`<p>P <img src="images/p.png?v=2"/><img src="images/odd?name.png"/><img src="images/missing.png?v=2"/>.</p></body></html>`
	data := epubOf(t, opf,
		entry{"ch1.xhtml", ch1},
		entry{"ch2.xhtml", page(`<p>X.</p><p id="t">T</p>`)},
		entry{"style.css", `.n { border: 1px solid }`},
		entry{"images/p.png", "\x89PNG not a picture"},
		entry{"images/odd?name.png", "\x89PNG not a picture"},
		entry{"toc.ncx", ncxOf(point("Two", "ch2.xhtml?v=3#t", ""))},
	)

	lines, toc := contentsOf(t, data)
	if got := show(lines[:3]); !strings.Contains(got, "{box start}") || !strings.Contains(got, "{box end}") {
		t.Errorf("the stylesheet with a query gave no box:\n%s", got)
	}
	if link := lines[1].Links[0]; !link.Lands || link.Fallback || lines[link.Target.Line].Text != "T" {
		t.Errorf("link: %s, want it to land on T", epubLinks(lines[1]))
	}
	// a picture whose file is not there keeps its reference as the book
	// gives it, query and all
	const wantPictures = "3 in@2 OEBPS/images/p.png; 3 in@2 OEBPS/images/odd?name.png; 3 in@2 images/missing.png?v=2"
	if got := epubPictures(lines); got != wantPictures {
		t.Errorf("pictures:\n%s\nwant:\n%s", got, wantPictures)
	}
	if got, want := tocText(t, lines, toc), "1 Two -> T"; got != want {
		t.Errorf("table:\n%s\nwant:\n%s", got, want)
	}
}

// A book of many references with queries, to as many files, costs what it
// is long: the query adds one lookup to a reference that is not found
// whole, never a search of the archive.
func TestReferencesWithQueriesBounded(t *testing.T) {
	book := func(n int) []byte {
		var head, body strings.Builder
		files := []entry{{"ch2.xhtml", page(`<p id="t">T</p>`)}, {"style.css", `.n { border: 1px solid }`}}
		for k := range n {
			fmt.Fprintf(&head, `<link rel="stylesheet" href="style.css?k=%d"/>`, k)
			fmt.Fprintf(&body, `<p class="n"><a href="ch2.xhtml?k=%d#t">l</a><img src="p%d.png?k=%d"/><img src="gone.png?k=%d"/></p>`, k, k, k, k)
			files = append(files, entry{fmt.Sprintf("p%d.png", k), "\x89PNG"})
		}
		ch1 := `<html><head>` + head.String() + `</head><body>` + body.String() + `</body></html>`
		return epubOf(t, packageOf(plainMetadata, "ch1.xhtml", "ch2.xhtml"), append(files, entry{"ch1.xhtml", ch1})...)
	}

	const n = 1000
	lines := parseData(t, book(n))
	var landed, found int
	for _, l := range lines {
		for _, link := range l.Links {
			if link.Lands && lines[link.Target.Line].Text == "T" {
				landed++
			}
		}
		for _, p := range l.Pictures {
			if strings.HasPrefix(p.Ref, "OEBPS/p") {
				found++
			}
		}
	}
	if landed != n || found != n {
		t.Fatalf("%d links landed and %d pictures found, want %d of each", landed, found, n)
	}

	growth := testsupport.Growth(t, n, func(n int) func() {
		data := book(n)
		return func() { _, _, _ = Parse(bytes.NewReader(data), int64(len(data)), true) }
	})
	if growth > testsupport.LinearBound {
		t.Errorf("four times the references took %.1f times as long, want at most %d", growth, testsupport.LinearBound)
	}
}

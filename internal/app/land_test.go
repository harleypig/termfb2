package app

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/harleypig/termreader/internal/common"
)

// endTargetEPUB writes an EPUB whose table of contents has an entry for a
// fragment, "e", that is an element with no text at the end of a long
// paragraph, the first paragraph of the book, which ends in the two-cell
// character 字.
func endTargetEPUB(t *testing.T) string {
	t.Helper()
	long := strings.Repeat("A paragraph of the story that wraps into rows. ", 6) + "字"
	more := strings.Repeat("<p>"+strings.Repeat("More of the story after it. ", 4)+"</p>", 30)
	opf := `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>End</dc:title><dc:creator>Jane Doe</dc:creator></metadata>
  <manifest>
    <item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>
    <item id="ch1" href="ch1.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine toc="ncx"><itemref idref="ch1"/></spine>
</package>`
	ncx := `<?xml version="1.0" encoding="UTF-8"?>
<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1"><navMap>
<navPoint id="n1"><navLabel><text>Chapter One</text></navLabel><content src="ch1.xhtml"/></navPoint>
<navPoint id="n2"><navLabel><text>The end of it</text></navLabel><content src="ch1.xhtml#e"/></navPoint>
</navMap></ncx>`
	return writeArchive(t, "end.epub",
		"mimetype", "application/epub+zip",
		"META-INF/container.xml", epubContainer,
		"OEBPS/content.opf", opf,
		"OEBPS/toc.ncx", ncx,
		"OEBPS/ch1.xhtml", epubPage(`<h1>Chapter One</h1><p>`+long+` <a id="e"></a></p>`+more))
}

// lastRowOf returns the last row of the session that holds text of line,
// a line of the book.
func lastRowOf(t *testing.T, s *Session, line int) int {
	t.Helper()
	last := -1
	for i, r := range s.lines {
		if r.Line == line && !r.Frame.IsRule() {
			last = i
		}
	}
	if last < 0 {
		t.Fatalf("no row holds line %d", line)
	}
	return last
}

// firstRowOf returns the first row of the session that holds line, a line
// of the book; -1 if none does.
func firstRowOf(s *Session, line int) int {
	for i, r := range s.lines {
		if r.Line == line {
			return i
		}
	}
	return -1
}

// An entry of the table of contents whose fragment is an element with no
// text at the end of a paragraph (#160) takes the reader to the last row of
// that paragraph, at every width, and its place is a character of the
// book: the one the place is kept at, which is saved and found again
// exactly. Red if the parser places it past the end of the line, as it did:
// the place is not in the book (inBook), so a saved one is not found again
// as itself but as the beginning of a row.
//
// What it does not cover: the parsers' tests pin the offset itself; this
// pins what the program does with it through GoToEntry, the contents
// screen's own entry point. The program follows no link inside the text.
func TestContentsEntryAtAnEmptyEndElement(t *testing.T) {
	_, confDir := newTestSession(t)
	writeSettings(t, confDir, "readerPages = one\n")
	s, _ := startAt(t, confDir, endTargetEPUB(t), true, 30)

	toc := s.Contents()
	if len(toc) != 2 {
		t.Fatalf("%d entries, want 2: %+v", len(toc), toc)
	}
	place := toc[1].place
	text := s.book.parsed[place.Paragraph].Text
	if !strings.HasSuffix(text, "字") {
		t.Fatalf("the entry is at line %d, %q: want the long paragraph", place.Paragraph, text)
	}
	if want := utf8.RuneCountInString(text) - 1; place.Offset != want {
		t.Errorf("the entry is at character %d, want the last, %d", place.Offset, want)
	}
	if !s.inBook(place) {
		t.Errorf("the entry's place %+v is not in the book", place)
	}

	for _, width := range []int{30, 45, 70} {
		s.ReaderResized(width, 20)
		view := s.GoToEntry(1)
		if first := firstRowOf(s, place.Paragraph); first == lastRowOf(t, s, place.Paragraph) {
			t.Fatalf("width %d: the paragraph is one row; the test needs it to wrap", width)
		}
		if want := lastRowOf(t, s, place.Paragraph); view.Position != want {
			t.Errorf("width %d: at row %d, want %d, the paragraph's last", width, view.Position, want)
		}
		saved := s.currentPlace()
		if _, found := s.findPlace(&common.Place{Paragraph: saved.Paragraph, Offset: saved.Offset}, 0, 0); found != saved {
			t.Errorf("width %d: the place saved, %+v, is found again as %+v", width, saved, found)
		}
	}
}

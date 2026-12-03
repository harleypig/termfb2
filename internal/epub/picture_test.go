package epub

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/fb2text"
	"github.com/harleypig/termreader/internal/testsupport"
)

// epubPictures writes the pictures of lines in a short form, one picture a
// part, in the order of the lines: "line place ref", with "@at" after an
// InLine place, the alt and the title after the reference where the book
// gives them, and the link the picture stands in as a link of epubLinks.
func epubPictures(lines []fb2text.Line) string {
	places := map[fb2text.PicturePlace]string{fb2text.InLine: "in", fb2text.BeforeLine: "before", fb2text.AfterLine: "after"}
	var out []string
	for i, l := range lines {
		for _, p := range l.Pictures {
			s := fmt.Sprintf("%d %s", i, places[p.Place])
			if p.Place == fb2text.InLine {
				s += fmt.Sprintf("@%d", p.At)
			} else if p.At != 0 {
				s += fmt.Sprintf("@%d?", p.At)
			}
			s += " " + p.Ref
			if p.Alt != "" || p.Title != "" {
				s += fmt.Sprintf(" %q %q", p.Alt, p.Title)
			}
			if p.Href != "" {
				s += " >" + p.Href
				if p.Note {
					s += "!"
				}
				if p.Lands {
					s += fmt.Sprintf("@%d:%d", p.Target.Line, p.Target.Offset)
				}
				if p.Fallback {
					s += "?"
				}
			}
			out = append(out, s)
		}
	}
	return strings.Join(out, "; ")
}

// A picture leaves a trace in the lines of a document (#195): on the line
// it stands in, at the character it stands before, or carried to the next
// line when no text of a line stands before it, also past a line that is
// dropped. The text of the lines is that of the document without pictures.
func TestPicturesAreCarried(t *testing.T) {
	for _, c := range []struct{ name, body, text, want string }{
		{"inside a paragraph", `<p>Before <img src="a.png" alt="A" title="T"/>after.</p>`,
			"Before after.", `0 in@7 a.png "A" "T"`},
		// counted in runes, as a Place is: in bytes it would be 7
		{"after letters of two bytes", `<p>Жар <img src="r.png">птица</p>`, "Жар птица", "0 in@4 r.png"},
		{"after a list marker", `<ul><li>One <img src="l.png"/>two</li></ul>`, "- One two", "0 in@6 l.png"},
		{"at the end of a paragraph", `<p>The end <img src="e.png"/></p>`, "The end", "0 in@7 e.png"},
		{"between paragraphs", `<p>One.</p><img src="b.png"/><p>Two.</p>`, "One.|Two.", "1 before b.png"},
		{"before the text of its paragraph", `<p>One.</p><p><img src="b.png"/> Two.</p>`, "One.|Two.", "1 before b.png"},
		{"two in a row", `<p>One.</p><img src="c.png"/><img src="d.png"/><p>Two <img src="x.png"/><img src="y.png"/>words.</p>`,
			"One.|Two words.", "1 before c.png; 1 before d.png; 1 in@4 x.png; 1 in@4 y.png"},
		{"in a figure, before its caption", `<figure><img src="f.png" alt="F"/><figcaption>Caption</figcaption></figure>`,
			"Caption", `0 before f.png "F" ""`},
		{"with no src", `<p><img alt="nothing"/>Text.</p>`, "Text.", `0 before  "nothing" ""`},
		{"in a line break of no line", `<p>One.<br/><img src="b.png"/><br/>Two.</p>`, "One.||Two.", "1 before b.png"},
		// the empty line at the start of a document is dropped
		{"on an empty line that is dropped", `<p>&#160;</p><p><img src="d.png"/>&#160;</p><p>Text.</p>`, "Text.", "0 before d.png"},
		// an empty line before a heading is removed, and its picture goes
		// on with the start of the section
		{"on an empty line that is removed", `<p>One.</p><p>&#160;<img src="e.png"/></p><h2>Head</h2><p>Two.</p>`,
			"One.|Head|Two.", "1 before e.png"},
		{"hidden", `<p>One <img src="h.png" hidden=""/>two <img src="n.png" style="display: none"/>three.</p>`,
			"One two three.", ""},
		{"in hidden content", `<div hidden=""><img src="h.png"/><svg><image href="s.png"/></svg></div><p>Text.</p>`, "Text.", ""},
		{"in an svg", `<div><svg viewBox="0 0 6 8"><title>Cover</title><image width="6" height="8" xlink:href="c.png"/></svg></div><p>Text.</p>`,
			"Text.", "0 before c.png"},
	} {
		t.Run(c.name, func(t *testing.T) {
			lines := convertHTML([]byte(c.body))
			var texts []string
			for _, l := range lines {
				if l.Kind != fb2text.SectionStart {
					texts = append(texts, l.Text)
				}
			}
			if got := strings.Join(texts, "|"); got != c.text {
				t.Errorf("text %q, want %q", got, c.text)
			}
			if got := epubPictures(lines); got != c.want {
				t.Errorf("pictures %q, want %q\n%v", got, c.want, lines)
			}
		})
	}
}

// A picture in a box is on a line of the box, which is marked as it was.
func TestPictureInABox(t *testing.T) {
	lines := convertDocument([]byte(`<p>Before.</p><div style="border: 1px solid"><img src="b.png"/><p>In <img src="i.png"/>it.</p></div><p>After.</p>`),
		false, &boxFinder{}).lines
	if got := epubPictures(lines); got != "1 before b.png; 1 in@3 i.png" {
		t.Errorf("pictures %q\n%v", got, lines)
	}
	if lines[1].Box != fb2text.InBox|fb2text.BoxStart|fb2text.BoxEnd {
		t.Errorf("box of %v: %d", lines[1], lines[1].Box)
	}
}

// pictureBook returns an EPUB of the given documents, in that order, each
// a pair of its name under OEBPS/text/ and the content of its body, with
// two pictures in OEBPS/images/.
func pictureBook(t *testing.T, docs ...string) []byte {
	t.Helper()
	entries := []entry{
		{"mimetype", mimetype},
		{"META-INF/container.xml", containerFor("OEBPS/content.opf")},
		{"OEBPS/images/cover.png", "\x89PNG not a picture"},
		{"OEBPS/images/Pic One.png", "\x89PNG not a picture"},
	}
	var names []string
	for i := 0; i < len(docs); i += 2 {
		names = append(names, "text/"+docs[i])
		entries = append(entries, entry{"OEBPS/text/" + docs[i], page(docs[i+1])})
	}
	entries = append(entries, entry{"OEBPS/content.opf", packageOf(`<dc:title>Pictures</dc:title>`, names...)})
	return zipOf(t, entries...)
}

func parseData(t *testing.T, data []byte) []fb2text.Line {
	t.Helper()
	_, lines, err := Parse(bytes.NewReader(data), int64(len(data)), true)
	if err != nil {
		t.Fatal(err)
	}
	return lines
}

// In a book, a picture's reference is the name of its file in the archive,
// found as a link's document is; a picture in a document without text (a
// cover) goes on with the start of the next document; one after the last
// line of the book stands after it; and the link a picture stands in lands
// where it leads, also when the picture is carried to another document.
func TestPicturesOfABook(t *testing.T) {
	lines := parseData(t, pictureBook(t,
		"cover.xhtml", `<div><a href="one.xhtml#top"><svg><image href="../images/cover.png"/></svg></a></div>`,
		"one.xhtml", `<p id="top">One <img src="../images/Pic%20One.png"/>two <img src="https://example.org/p.png"/>`+
			`<img src="data:image/png;base64,iVBORw0KGgo="/><img src="../images/missing.png"/>.</p>`+
			`<p><a href="#top" epub:type="noteref"><img src="../IMAGES/cover.png"/></a></p>`,
		"blank.xhtml", `<p><img src="../images/cover.png" alt="alone"/></p>`,
		"two.xhtml", `<p>Last <a href="one.xhtml#gone"><img src="../images/cover.png"/></a>.</p><img src="/OEBPS/images/cover.png"/>`,
	))
	// a link to a fragment that is in no element falls back to its
	// document's first line, and says so ("?")
	want := "0 before OEBPS/images/cover.png >one.xhtml#top@1:0; " +
		"1 in@4 OEBPS/images/Pic One.png; 1 in@8 https://example.org/p.png; 1 in@8 data:image/png;base64,iVBORw0KGgo=; 1 in@8 ../images/missing.png; " +
		"2 before OEBPS/images/cover.png >#top!@1:0; " +
		`2 before OEBPS/images/cover.png "alone" ""; ` +
		"3 in@5 OEBPS/images/cover.png >one.xhtml#gone@1:0?; " +
		"3 after OEBPS/images/cover.png"
	if got := epubPictures(lines); got != want {
		t.Errorf("pictures\n%s\nwant\n%s\n%v", strings.ReplaceAll(got, "; ", "\n"), strings.ReplaceAll(want, "; ", "\n"), lines)
	}
}

// Pictures cost what the book is long (#195): thousands of pictures in one
// paragraph, thousands waiting for a line across documents without lines,
// and thousands of pictures in an svg under thousands of open elements,
// each in a link that lands. Four times the pictures may take at most
// testsupport.LinearBound times as long; counting the line again for each
// picture, carrying a waiting picture by copying the others, or searching
// the open elements for each svg picture would take about sixteen.
func TestPicturesCostTheirLength(t *testing.T) {
	// n is where the square of the work shows past the linear part: a
	// document per picture costs more than a picture, so fewer are needed
	books := map[string]struct {
		n    int
		book func(n int) []byte
	}{
		"in one paragraph": {10_000, func(n int) []byte {
			var p strings.Builder
			p.WriteString(`<p>`)
			for k := range n {
				fmt.Fprintf(&p, `漢%d <a href="#t"><img src="p.png"/></a>`, k)
			}
			p.WriteString(`.</p><p id="t">T</p>`)
			return pictureBook(t, "one.xhtml", p.String())
		}},
		"across documents without lines": {1000, func(n int) []byte {
			var docs []string
			for k := range n {
				docs = append(docs, fmt.Sprintf("p%d.xhtml", k), `<a href="last.xhtml#t"><img src="p.png"/></a>`)
			}
			return pictureBook(t, append(docs, "last.xhtml", `<p id="t">T</p>`)...)
		}},
		"in an svg under open elements": {20_000, func(n int) []byte {
			return pictureBook(t, "one.xhtml", strings.Repeat("<div>", n)+`<a href="#t"><svg>`+
				strings.Repeat(`<image href="p.png"/>`, n)+`</svg></a><p id="t">T</p>`+strings.Repeat("</div>", n))
		}},
	}
	for name, c := range books {
		t.Run(name, func(t *testing.T) {
			n, book := c.n, c.book
			lines := parseData(t, book(n))
			var count, landed int
			for _, l := range lines {
				for _, p := range l.Pictures {
					count++
					if p.Lands && lines[p.Target.Line].Text == "T" {
						landed++
					}
				}
			}
			if count != n || landed != n {
				t.Fatalf("%d pictures, %d landing on T; want %d", count, landed, n)
			}
			growth := testsupport.Growth(t, n, func(n int) func() {
				data := book(n)
				return func() { _, _, _ = Parse(bytes.NewReader(data), int64(len(data)), true) }
			})
			if growth > testsupport.LinearBound {
				t.Errorf("four times the pictures took %.1f times as long, want at most %d", growth, testsupport.LinearBound)
			}
		})
	}
}

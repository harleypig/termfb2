package epub

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/fb2text"
	"github.com/harleypig/termreader/internal/testsupport"
)

// Which blocks get a box (#172), read from the book's stylesheet and from
// the classes the common tools give an author's note.

// styledBook returns an EPUB of one document with the given body; its page
// links style.css, which holds css, or is not there if css is empty.
func styledBook(t testing.TB, css, body string) []byte {
	t.Helper()
	files := []entry{{"ch1.xhtml", page(body)}}
	if css != "" {
		files = append(files, entry{"style.css", css})
	}
	return epubOf(t, packageOf(plainMetadata, "ch1.xhtml"), files...)
}

// boxLines returns the lines of a book as one string, a line each.
func boxLines(t *testing.T, data []byte) string {
	t.Helper()
	_, lines := mustParse(t, data)
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = l.String()
	}
	return strings.Join(out, "\n")
}

const twoParagraphs = `<div class="n"><p>One.</p><p>Two.</p></div><p>After.</p>`

// boxedTwo and plainTwo are the lines of twoParagraphs with and without a
// box.
var (
	boxedTwo = "section\nparagraph |One.| {box start}\nparagraph |Two.| {box end}\nparagraph |After.|"
	plainTwo = "section\nparagraph |One.|\nparagraph |Two.|\nparagraph |After.|"
)

func TestBoxFromStylesheet(t *testing.T) {
	tests := []struct {
		name, css, body, want string
	}{
		{"a rule on the class", `.n { border: 1px solid black; padding: 0.5em }`, twoParagraphs, boxedTwo},
		{"a rule on the element and class", `div.n{border:thin dashed red}`, twoParagraphs, boxedTwo},
		{"the four sides", `.n { border-top: 1px solid; border-right: 2px dotted; border-bottom: medium double; border-left: 1px groove }`, twoParagraphs, boxedTwo},
		{"a colour of zeros is no width", `.n { border: 1px solid rgb(0 0 0) }`, twoParagraphs, boxedTwo},
		{"a rule among others, and comments", "/* x { */ body { margin: 0 }\n.a, .n , .b { color: red; border : 1PX SOLID #000 }", twoParagraphs, boxedTwo},
		{"two classes", `div.n.m { border: 1px solid }`, `<div class="m n"><p>One.</p><p>Two.</p></div><p>After.</p>`, boxedTwo},
		{"a paragraph", `p.n { border: 1px solid }`, `<p class="n">One.</p><p>Two.</p>`, "section\nparagraph |One.| {box start end}\nparagraph |Two.|"},
		{"three sides", `.n { border: 1px solid; border-left: none }`, twoParagraphs, plainTwo},
		{"three side properties", `.n { border-top: 1px solid; border-right: 1px solid; border-bottom: 1px solid }`, twoParagraphs, plainTwo},
		{"border none", `.n { border: none }`, twoParagraphs, plainTwo},
		{"border hidden", `.n { border: 1px hidden }`, twoParagraphs, plainTwo},
		{"no style is no border", `.n { border: 1px black }`, twoParagraphs, plainTwo},
		{"a width of 0", `.n { border: 0 solid }`, twoParagraphs, plainTwo},
		{"a later rule takes it away", `.n { border: 1px solid } .n { border: 0 }`, twoParagraphs, plainTwo},
		{"a more specific rule takes it away", `.n { border: 1px solid } div.n { border-top: none }`, twoParagraphs, plainTwo},
		{"a less specific rule does not", `div.n { border: 1px solid } .n { border: none }`, twoParagraphs, boxedTwo},
		{"important is not read", `.n { border: 1px solid !important }`, twoParagraphs, plainTwo},
		{"an id is not read", `#x { border: 1px solid }`, `<div id="x" class="n"><p>One.</p><p>Two.</p></div><p>After.</p>`, plainTwo},
		{"a descendant is not read", `body .n { border: 1px solid }`, twoParagraphs, plainTwo},
		{"a rule in an at-rule is not read", `@media print { .n { border: 1px solid } } @import "x.css";`, twoParagraphs, plainTwo},
		{"an element alone is not read", `div { border: 1px solid }`, twoParagraphs, plainTwo},
		{"a table and its cells", `table.n, td.n, th.n, tr.n { border: 1px solid black }`,
			`<table class="n"><tr class="n"><td class="n">A</td><th class="n">B</th></tr></table>`, "section\nparagraph |A | B|"},
		{"a list", `ul.n, li.n { border: 1px solid }`, `<ul class="n"><li class="n">A</li></ul>`, "section\nparagraph |- A|"},
		{"a style attribute", ``, `<div style="border: 1px solid"><p>One.</p><p>Two.</p></div><p>After.</p>`, boxedTwo},
		{"a style attribute takes it away", `.n { border: 1px solid }`, `<div class="n" style="border-bottom: 0"><p>One.</p><p>Two.</p></div><p>After.</p>`, plainTwo},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := boxLines(t, styledBook(t, tt.css, tt.body)); got != tt.want {
				t.Errorf("lines:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

// Without a stylesheet, or with one that says nothing about a note's
// border, the classes of the common tools make a box.
func TestBoxFromNoteClass(t *testing.T) {
	for _, class := range []string{"webToEpub-author-note", "author-note", "x Author-Note y"} {
		body := `<div class="` + class + `"><p>One.</p><p>Two.</p></div><p>After.</p>`
		for _, css := range []string{"", `p { color: red }`} {
			if got := boxLines(t, styledBook(t, css, body)); got != boxedTwo {
				t.Errorf("class %q, stylesheet %q:\n%s\nwant:\n%s", class, css, got, boxedTwo)
			}
		}
	}
	// a stylesheet that does speak of its border decides
	body := `<div class="author-note"><p>One.</p><p>Two.</p></div><p>After.</p>`
	if got := boxLines(t, styledBook(t, `.author-note { border: none }`, body)); got != plainTwo {
		t.Errorf("a note class whose border the stylesheet takes away:\n%s", got)
	}
}

// A stylesheet that is not there, cannot be read or is not linked changes
// nothing.
func TestBoxStylesheetNotRead(t *testing.T) {
	rule := `.n { border: 1px solid }`
	notLinked := strings.Replace(page(twoParagraphs), `<link rel="stylesheet" href="style.css"/>`, "", 1)
	tooLarge := rule + strings.Repeat(" ", maxStyleSize)
	books := map[string][]byte{
		"missing":    styledBook(t, "", twoParagraphs),
		"damaged":    styledBook(t, "\x00\xff\xfe{{{;;}}}\x01 border", twoParagraphs),
		"too large":  styledBook(t, tooLarge, twoParagraphs),
		"not linked": epubOf(t, packageOf(plainMetadata, "ch1.xhtml"), entry{"ch1.xhtml", notLinked}, entry{"style.css", rule}),
		"not a stylesheet link": epubOf(t, packageOf(plainMetadata, "ch1.xhtml"),
			entry{"ch1.xhtml", strings.Replace(page(twoParagraphs), `rel="stylesheet"`, `rel="icon"`, 1)}, entry{"style.css", rule}),
	}
	for name, data := range books {
		if got := boxLines(t, data); got != plainTwo {
			t.Errorf("%s:\n%s\nwant:\n%s", name, got, plainTwo)
		}
	}
	// the same rule in a stylesheet that is read makes the box
	if got := boxLines(t, styledBook(t, rule, twoParagraphs)); got != boxedTwo {
		t.Errorf("read:\n%s", got)
	}
}

// A <style> element in the document is not read: only linked stylesheets
// are. A border given there alone makes no box, and the classes of a note
// still make one, as with no stylesheet at all.
func TestBoxStyleElementNotRead(t *testing.T) {
	inHead := func(css, body string) []byte {
		doc := strings.Replace(page(body), `</head>`, `<style type="text/css">`+css+`</style></head>`, 1)
		return epubOf(t, packageOf(plainMetadata, "ch1.xhtml"), entry{"ch1.xhtml", doc})
	}
	if got := boxLines(t, inHead(`.n { border: 1px solid }`, twoParagraphs)); got != plainTwo {
		t.Errorf("a border in a <style> element:\n%s\nwant:\n%s", got, plainTwo)
	}
	// a <style> in the body is passed over the same way
	inBody := `<style>.n { border: 1px solid }</style>` + twoParagraphs
	if got := boxLines(t, styledBook(t, "", inBody)); got != plainTwo {
		t.Errorf("a border in a <style> element in the body:\n%s\nwant:\n%s", got, plainTwo)
	}
	// nor does one take a note's box away
	note := `<div class="author-note"><p>One.</p><p>Two.</p></div><p>After.</p>`
	if got := boxLines(t, inHead(`.author-note { border: none }`, note)); got != boxedTwo {
		t.Errorf("a note whose border a <style> element takes away:\n%s\nwant:\n%s", got, boxedTwo)
	}
	// the same rule linked makes the box: the check above reads boxes
	if got := boxLines(t, styledBook(t, `.n { border: 1px solid }`, twoParagraphs)); got != boxedTwo {
		t.Errorf("the same rule linked:\n%s", got)
	}
}

// A note inside a table cell. A block in a cell ends the line of the table
// before it, as it does without boxes, so the note is a line of its own and
// the box is that line alone; what follows it in the table is a line in no
// box. The lines are those of the same table without the note's class.
func TestBoxInATableCell(t *testing.T) {
	tests := []struct {
		name, body, want string
	}{
		{"the first cell", `<p>Before.</p><table><tr><td><div class="author-note"><p>A note.</p></div></td><td>B</td></tr></table><p>After.</p>`,
			"section\nparagraph |Before.|\nparagraph |A note.| {box start end}\nparagraph || B|\nparagraph |After.|"},
		{"text around it in the cell", `<table><tr><td>A <div class="author-note">note</div> C</td><td>B</td></tr></table>`,
			"section\nparagraph |A|\nparagraph |note| {box start end}\nparagraph |C | B|"},
		{"the last cell of a row", `<table><tr><td>A</td><td><div class="author-note">note</div></td></tr><tr><td>B</td></tr></table>`,
			"section\nparagraph |A|\nparagraph || note| {box start end}\nparagraph |B|"},
		{"a paragraph and an empty note", `<table><tr><td>A</td><td><p class="author-note">note</p><div class="author-note"></div></td></tr></table>`,
			"section\nparagraph |A|\nparagraph || note| {box start end}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := styledBook(t, "", tt.body)
			if got := boxLines(t, data); got != tt.want {
				t.Errorf("lines:\n%s\nwant:\n%s", got, tt.want)
			}
			_, on := mustParse(t, data)
			_, plain := mustParse(t, styledBook(t, "", strings.ReplaceAll(tt.body, "author-note", "x")))
			if !reflect.DeepEqual(fb2text.WithoutBoxes(on), plain) {
				t.Errorf("the lines differ from those without the note's class:\n%#v\n%#v", on, plain)
			}
		})
	}
}

// webToEpubCSS is what the stylesheet of a book of WebToEpub holds that
// matters here.
const webToEpubCSS = `.webToEpub-author-note { border: 1px solid black; padding: 0.5em }
table, th, td { border: 1px solid black }`

// webToEpubNote is an author's note as WebToEpub writes it: the outer block
// and the inner one both have a class of the list, and the note holds a
// table.
const webToEpubNote = `<div class="author-note-card webToEpub-author-note"><div class="author-note-header">A note</div>` +
	`<div class="author-note"><p>Thanks for reading.</p><table><tr><td>Day</td><td>Time</td></tr></table></div></div>`

func TestBoxWhereTheNoteIs(t *testing.T) {
	note := "paragraph |A note| {box start}\nparagraph |Thanks for reading.| {box}\nparagraph |Day | Time| {box end}"
	tests := []struct {
		name, body, want string
	}{
		{"after the heading, before the text", `<h1>Chapter</h1>` + webToEpubNote + `<p>Text.</p>`,
			"section\ntitle |Chapter|\n" + note + "\nparagraph |Text.|"},
		{"after the text", `<h1>Chapter</h1><p>Text.</p>` + webToEpubNote,
			"section\ntitle |Chapter|\nparagraph |Text.|\n" + note},
		{"between paragraphs", `<p>One.</p>` + webToEpubNote + `<p>Two.</p>`,
			"section\nparagraph |One.|\n" + note + "\nparagraph |Two.|"},
		{"the whole document", webToEpubNote, "section\n" + note},
		{"a heading first in the note", `<p>One.</p><div class="author-note"><h2>Note</h2><p>Words.</p></div>`,
			"section\nparagraph |One.|\nsection\ntitle |Note| {box start}\nparagraph |Words.| {box end}"},
		{"a heading in the middle of a note", `<div class="author-note"><p>Words.</p><h2>Note</h2><p>More.</p></div>`,
			"section\nparagraph |Words.| {box start}\nsection {box}\ntitle |Note| {box}\nparagraph |More.| {box end}"},
		{"an empty note", `<p>One.</p><div class="author-note"></div><div class="author-note"><p> </p></div><p>Two.</p>`,
			"section\nparagraph |One.|\nparagraph |Two.|"},
		{"empty lines at the edges stay out", `<p>One.</p><div class="author-note"><br/><p>Words.</p><br/><br/></div><p>Two.</p>`,
			"section\nparagraph |One.|\nempty line\nparagraph |Words.| {box start end}\nempty line\nparagraph |Two.|"},
		{"two notes in a row", `<div class="author-note"><p>A.</p></div><div class="author-note"><p>B.</p></div>`,
			"section\nparagraph |A.| {box start end}\nparagraph |B.| {box start end}"},
		{"a note not closed", `<p>One.</p><div class="author-note"><p>Words.</p>`,
			"section\nparagraph |One.|\nparagraph |Words.| {box start end}"},
		{"a hidden note", `<div class="author-note" hidden=""><p>Words.</p></div><p>One.</p>`, "section\nparagraph |One.|"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := boxLines(t, styledBook(t, webToEpubCSS, tt.body)); got != tt.want {
				t.Errorf("lines:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

// The stylesheet is found relative to the document, and read once for
// many documents.
func TestBoxStylesheetPath(t *testing.T) {
	doc := strings.Replace(page(twoParagraphs), `href="style.css"`, `href="../Styles/my%20style.css"`, 1)
	data := epubOf(t, packageOf(plainMetadata, "Text/a.xhtml", "Text/b.xhtml"),
		entry{"Text/a.xhtml", doc}, entry{"Text/b.xhtml", doc}, entry{"Styles/my style.css", `.n{border:1px solid}`})
	want := boxedTwo + "\n" + boxedTwo
	if got := boxLines(t, data); got != want {
		t.Errorf("lines:\n%s\nwant:\n%s", got, want)
	}
}

// boxesOff parses an EPUB without looking for boxes.
func boxesOff(t *testing.T, data []byte) []fb2text.Line {
	t.Helper()
	_, lines, _ := readBook(bytes.NewReader(data), int64(len(data)), true, nil, false)
	return lines
}

// The boxes change nothing but the marks: a book parsed with them and
// without has the same lines with the same text, so that a place in the book
// is the same either way. For every EPUB the builder makes and for the
// boxed books here.
func TestBoxSameLines(t *testing.T) {
	books := map[string][]byte{
		"webToEpub":   styledBook(t, webToEpubCSS, `<h1>C</h1>`+webToEpubNote+`<p>Text.</p>`+webToEpubNote),
		"stylesheet":  styledBook(t, `.n { border: 1px solid }`, twoParagraphs),
		"not closed":  styledBook(t, "", `<p>One.</p><div class="author-note"><br/><p>Words.</p><br/><h1>T</h1>`),
		"heading in":  styledBook(t, "", `<div class="author-note"><p>Words.</p><br/><h2>Note</h2><p>More.</p><br/></div><br/><p>x</p>`),
		"empty notes": styledBook(t, "", `<p>One.</p><div class="author-note"><br/></div><p>Two.</p>`),
		// an empty line that ends a note, with no other empty line after it
		// to stand in for it if it were lost
		"empty at the end": styledBook(t, "", `<div class="author-note"><p>Words.</p><br/></div><p>x</p>`),
	}
	for _, k := range testsupport.Kinds {
		// a kind that is not read in tests is left out (testsupport.NotRead)
		if _, skip := testsupport.NotRead[k.Name]; !skip && k.Format == testsupport.EPUBFormat {
			books[k.Name] = testsupport.BuildKind(t, k.Name).Data
		}
	}
	boxed := 0
	for name, data := range books {
		_, on, _ := Parse(bytes.NewReader(data), int64(len(data)), true)
		off := boxesOff(t, data)
		if !reflect.DeepEqual(fb2text.WithoutBoxes(on), off) {
			t.Errorf("%s: the lines differ with boxes and without:\n%#v\n%#v", name, on, off)
		}
		for _, l := range off {
			if l.Box != 0 {
				t.Errorf("%s: a line has a box without boxes: %v", name, l)
			}
		}
		if len(fb2text.WithoutBoxes(on)) > 0 && &fb2text.WithoutBoxes(on)[0] != &on[0] {
			boxed++
		}
	}
	// the check above reads boxes: five of the books have one, and the
	// worked example of the normal form of styles (epub-style-example)
	if boxed != 6 {
		t.Errorf("%d books have a box, want 6", boxed)
	}
}

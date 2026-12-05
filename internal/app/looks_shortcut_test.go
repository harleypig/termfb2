package app

import (
	"reflect"
	"slices"
	"testing"

	cf "github.com/harleypig/termreader/internal/config"
	"github.com/harleypig/termreader/internal/epub"
	fbutils "github.com/harleypig/termreader/internal/fb2text"
	"github.com/harleypig/termreader/internal/testsupport"
)

// The two shortcuts the reader takes to keep one copy of a book's marks -
// a document that never writes the word "style" read without the form
// (epub's saysStyle), and a line keeping the marks of its tags where the
// form's marks would draw it the same (sameLooks) - change nothing that is
// drawn. The oracle is the book drawn the long way: read with the form of
// every document (epub.ParseBookStyles, not lean), every line's tag marks
// taken away and the marks of its form put in their place (formMarks). A
// book drawn the short way must give the same rows and the same stretches,
// row by row.
//
// What it does not cover: a document that links its stylesheet with the
// word spelled by character references (TestLooksEntityLinkKeepsTagLooks
// pins that one apart), and FB2 books, which have no form.

// formEverywhere returns the book at path as it is drawn without either
// shortcut, beside book as ReadBookLooks read it.
func formEverywhere(t *testing.T, path string, book *Book) *Book {
	t.Helper()
	_, lines, form, err := epub.ParseBookStyles(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != len(book.parsed) {
		t.Fatalf("%d lines read with the whole form, %d without", len(lines), len(book.parsed))
	}
	bare := slices.Clone(lines)
	for i := range bare {
		bare[i].Marks = nil
	}
	long := *book
	long.parsed, long.shownAs = bare, formLooks(form)
	long.looked = formMarks(bare, form, long.shownAs)
	return &long
}

// formMarks gives every line of lines the marks of its form, built as the
// package notes in looks.go say - one for each stretch, and one for each
// part of the text in no stretch where its block's look shows - and on
// purpose not through lookedMarks, so that a fault in sameLooks cannot
// reach the oracle too.
func formMarks(lines []fbutils.Line, form *fbutils.Styles, looks []formLook) [][]fbutils.Mark {
	shows := func(n int) bool { return n > 0 && n < len(looks) && looks[n] != formLook{} }
	out := make([][]fbutils.Mark, len(lines))
	for i, l := range lines {
		if i >= len(form.Lines) || l.Text == "" {
			continue
		}
		ll := form.Lines[i]
		marks, at := []fbutils.Mark{}, 0
		gap := func(end int) {
			if shows(ll.Style) && at < end {
				marks = append(marks, fbutils.Mark{Span: fbutils.Span{Start: at, End: end}, Look: int32(ll.Style)})
			}
		}
		for _, st := range ll.Styles {
			if st.Start < at || st.End > len(l.Text) || st.Start >= st.End {
				continue
			}
			gap(st.Start)
			marks = append(marks, fbutils.Mark{Span: st.Span, Look: int32(st.Style)})
			at = st.End
		}
		gap(len(l.Text))
		out[i] = marks
	}
	return out
}

// sameDrawn fails where book and the long way of it are drawn differently
// at width, naming the first row that differs.
func sameDrawn(t *testing.T, name string, book, long *Book, width int) {
	t.Helper()
	var on cf.Config
	rows, styles := shownBook(t, on, book, width)
	wantRows, wantStyles := shownBook(t, on, long, width)
	if len(rows) != len(wantRows) {
		t.Errorf("%s at %d: %d rows, %d the long way", name, width, len(rows), len(wantRows))
		return
	}
	for i := range rows {
		if rows[i].Text != wantRows[i].Text {
			t.Errorf("%s at %d: row %d is %q, %q the long way", name, width, i, rows[i].Text, wantRows[i].Text)
			return
		}
		if !reflect.DeepEqual(styles[i], wantStyles[i]) {
			t.Errorf("%s at %d: row %d %q drawn %+v, %+v the long way", name, width, i, rows[i].Text, styles[i], wantStyles[i])
			return
		}
	}
}

// shortcutDoc is an XHTML document with the given head and body.
func shortcutDoc(head, body string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>` + "\n" +
		`<html xmlns="http://www.w3.org/1999/xhtml"><head><title>t</title>` + head + `</head><body>` + body + `</body></html>`
}

// shortcutBook writes an EPUB of the documents docs, in that order, and the
// stylesheet css as s.css, and returns its path.
func shortcutBook(t *testing.T, css string, docs ...string) string {
	t.Helper()
	names := make([]string, len(docs))
	var parts []testsupport.File
	for i, d := range docs {
		names[i] = "c" + string(rune('0'+i)) + ".xhtml"
		parts = append(parts, testsupport.Text(names[i], d))
	}
	parts = append(parts, testsupport.Text("s.css", css))
	opf := testsupport.PackageOf(testsupport.OPFMetadata(testsupport.SampleBook(t, testsupport.Latin)), names...)
	return testsupport.TempFile(t, "shortcut.epub", testsupport.OEBPS(t, opf, parts...))
}

const shortcutLink = `<link rel="stylesheet" type="text/css" href="s.css"/>`

// Each line below differs from the look of its tags in one way only, the
// case a check of "the same look" is likeliest to miss: small capitals, a
// transform, upright inside italic, bold taken off <b>, a fixed-width
// face, one space, one character at either end of the line, a look in the
// second row of a wrapped line only, and capitalize. Beside them, documents
// with and without a link, in turns, so that a document read without the
// form sits before, between and after those read with it, and the link
// spelled as an older or a careless tool writes it.
//
// Falsifier: sameLooks calling any of these lines the same (it ignoring
// the letters, or comparing the kinds of the whole line rather than of
// each part), the form of a document after one read without it put one
// line off (the padding in epub.readBookForm), or saysStyle missing the
// word in another letter case or the link's attribute split over lines.
func TestLooksShortcutsDrawWhatTheFormSays(t *testing.T) {
	const css = `.x { font-style: italic } .y { font-weight: bold }
.sc { font-variant: small-caps } .up { text-transform: uppercase }
.cap { text-transform: capitalize } .norm { font-style: normal }
.nb { font-weight: normal } .mono { font-family: monospace }
.ul { text-decoration: underline } .b { font-weight: bold }`
	same := `<p>1 small: <i class="sc">Small Caps</i> end.</p>` +
		`<p>2 upper: <span class="up">shout this</span> end.</p>` +
		`<p>3 italic block: <i>slant <span class="norm">upright</span> slant</i>.</p>` +
		`<p>4 bold normal: <b class="nb">not bold</b> end.</p>` +
		`<p>5 fixed: <span class="mono">mono</span> end.</p>` +
		`<p>6 space:<span class="ul"> </span>here.</p>` +
		`<p><span class="b">7</span> first char bold.</p>` +
		`<p>8 last char bold <span class="b">Z</span></p>` +
		`<p>9 wrap: filler filler filler filler filler filler <span class="b">rowtwo</span> end.</p>` +
		`<p>10 capitalize: <span class="cap">two words</span> end.</p>` +
		`<p>11 sc on b: <b class="sc">Bold Small</b> end.</p>` +
		`<p>12 tags kept: <i>an</i> <b>unchanged</b> <u>line</u> <code>here</code>.</p>`
	books := map[string]string{
		"one way only": shortcutBook(t, css, shortcutDoc(shortcutLink, same)),
		"mixed": shortcutBook(t, css,
			shortcutDoc("", `<h1>Zero</h1><p class="x">Zero: no link, <b>bold tag</b>.</p>`),
			shortcutDoc(shortcutLink, `<h1>One</h1><p class="x">One: linked.</p><p>One: <span class="y">class y</span>.</p>`),
			shortcutDoc("", `<h1>Two</h1><p class="x">Two: no link, <i>italic tag</i>.</p>`),
			shortcutDoc(shortcutLink, `<h1>Three</h1><p class="y">Three: linked.</p>`),
			shortcutDoc("", `<h1>Four</h1><p class="y">Four: no link, <u>under tag</u>.</p>`)),
		"upper case": shortcutBook(t, css, shortcutDoc(`<link REL="StyleSheet" HREF="s.css" TYPE="text/css"/>`,
			`<p>Plain.</p><p class="x">Slanted by the sheet.</p>`)),
		"split": shortcutBook(t, css, shortcutDoc("<link\n  rel\n=\n\"stylesheet\"\n  href=\"s.css\"\n/>",
			`<p>Plain.</p><p class="x">Slanted by the sheet.</p>`)),
		"word in the text": shortcutBook(t, css, shortcutDoc("",
			`<p>Her style was plain.</p><p>An <i>italic</i> and a <b>bold</b> word.</p>`)),
		"tags and one class": shortcutBook(t, ".calm { font-style: normal }", shortcutDoc(shortcutLink,
			`<p>An <i>italic</i>, a <b>bold</b>, an <i class="calm">upright</i>, a <u>line</u>.</p>`)),
	}
	for name, path := range books {
		book, err := ReadBookLooks(path, true)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		long := formEverywhere(t, path, book)
		for _, width := range []int{fbutils.MinWidth, 60} {
			sameDrawn(t, name, book, long, width)
		}
	}
}

// Every EPUB test book that reads is drawn the short way as the long way.
// Falsifier: as TestLooksShortcutsDrawWhatTheFormSays, on the books the
// other tests are about.
func TestLooksShortcutsOnEveryTestBook(t *testing.T) {
	for _, kind := range testsupport.Kinds {
		if kind.Outcome == testsupport.Refused || kind.Name[:4] != "epub" {
			continue
		}
		built := testsupport.BuildKind(t, kind.Name)
		path := testsupport.TempFile(t, built.Name, built.Data)
		book, err := ReadBookLooks(path, true)
		if err != nil {
			t.Fatalf("%s: %v", kind.Name, err)
		}
		if _, _, _, err := epub.ParseBookStyles(path); err != nil {
			continue // damaged in part: the long way reads it otherwise
		}
		long := formEverywhere(t, path, book)
		for _, width := range []int{fbutils.MinWidth, 60} {
			sameDrawn(t, kind.Name, book, long, width)
		}
	}
}

// A stylesheet linked with the word spelled by a character reference
// (rel="&#115;tylesheet") is not seen by saysStyle, so its document keeps
// the looks of its tags: drawn as a book read without its styles is, never
// worse. -styles, which reads every document, does take the stylesheet.
// Falsifier: the document drawn with marks the book's tags do not give,
// or the line's form lost from ParseBookStyles.
func TestLooksEntityLinkKeepsTagLooks(t *testing.T) {
	path := shortcutBook(t, ".x { font-style: italic }", shortcutDoc(`<link rel="&#115;tylesheet" href="s.css"/>`,
		`<p>An <b>bold</b> word.</p><p class="x">Slanted by the sheet.</p>`))
	looked, err := ReadBookLooks(path, true)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := ReadBook(path)
	if err != nil {
		t.Fatal(err)
	}
	var on cf.Config
	_, got := shownBook(t, on, looked, 60)
	_, want := shownBook(t, on, plain, 60)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("drawn %+v, %+v without the styles", got, want)
	}
	_, _, form, err := epub.ParseBookStyles(path)
	if err != nil {
		t.Fatal(err)
	}
	italic := false
	for _, l := range form.Lines {
		if l.Style > 0 && form.Table[l.Style].Describe() == "italic" {
			italic = true
		}
	}
	if !italic {
		t.Error("the whole form has no italic line: the stylesheet was not read")
	}
}

package epub

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/fb2text"
	"github.com/harleypig/termreader/internal/testsupport"
)

// memoBooks are the books the memo of looks is checked on: every EPUB kind,
// and one whose elements share a chain of names and classes but differ in
// their style attributes, in the elements around them, and in the
// stylesheets in force where they stand.
func memoBooks(t *testing.T) map[string][]byte {
	books := map[string][]byte{
		"chains": styledBook(t, testsupport.StyleExampleCSS+`.a i { font-weight: bold } div .a { color: red }`,
			`<p class="a" style="color: blue">One <i>two</i>.</p><p class="a" style="color: green">One <i>two</i>.</p>`+
				`<div><p class="a">One <i>two</i>.</p></div><p class="a">One <i>two</i>.</p>`+
				`<style>.a { font-style: italic }</style><p class="a">One <i>two</i>.</p>`+
				`<blockquote class="letter"><p>Dear <i>Mina</i>, <b>last</b>.</p></blockquote><p>Dear <i>Mina</i>.</p>`),
		"golden": goldenBook(t),
	}
	for _, k := range testsupport.Kinds {
		if _, skip := testsupport.NotRead[k.Name]; !skip && k.Format == testsupport.EPUBFormat {
			books[k.Name] = testsupport.BuildKind(t, k.Name).Data
		}
	}
	return books
}

// The memo of looks (formMemo) changes nothing of the form: every book has
// the same looks, lines and passed over with it as without it. Falsifier:
// a key that leaves out what a look depends on (the style attribute, the
// element around), or a memo kept across a change of stylesheets.
func TestFormMemoSameForm(t *testing.T) {
	for name, data := range memoBooks(t) {
		// a book that cannot be read is compared as far as it is read
		_, lines, with, _ := ParseStyles(bytes.NewReader(data), int64(len(data)))
		old := maxFormMemo
		maxFormMemo = 0
		_, _, without, _ := ParseStyles(bytes.NewReader(data), int64(len(data)))
		maxFormMemo = old
		if got, want := describeForm(lines, with), describeForm(lines, without); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: with the memo:\n%s\nwithout:\n%s", name, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if !reflect.DeepEqual(with.PassedOver, without.PassedOver) {
			t.Errorf("%s: passed over %v with the memo, %v without", name, with.PassedOver, without.PassedOver)
		}
	}
}

// A space is in a stretch where the element of the stretch is open on both
// sides of it, as a mark covers it: between two underlined elements it is
// in neither, inside one it is in it, and after italic text that goes on
// in bold italic it is italic. So the looks on screen can follow the form
// character for character. Falsifier: the space taking the look of the
// element after it (two stretches of one look made one across it).
func TestFormSpaceBetweenElements(t *testing.T) {
	data := styledBook(t, ".u { text-decoration: underline }",
		`<p><u>one</u> <u>two</u> <span class="u">three four</span> <span class="u">five</span>, <i>a <b>b</b></i>.</p>`)
	lines, table := styledForm(t, data)
	got := describeForm(lines, table)
	want := []string{`"one two three four five, a b." block:  ` +
		`| "one": underline | "two": underline | "three four": underline | "five": underline | "a ": italic | "b": italic, bold`}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// The looks a book's elements and lines share are bounded: past the bound a
// new one says nothing, it is said under what was passed over, and the text
// is what it is without the form. Falsifier: the bound not checked, so a
// book whose every paragraph has a style of its own keeps a look for each.
func TestFormSharedLooksBound(t *testing.T) {
	old := maxFormLooks
	maxFormLooks = 6
	defer func() { maxFormLooks = old }()
	var body strings.Builder
	for i := range 40 {
		fmt.Fprintf(&body, `<p style="color: #0000%02x">Text <span style="color: #00%02x00">%d</span>.</p>`, i, i, i)
	}
	doc := []byte(`<html><body>` + body.String() + `</body></html>`)
	form := &formBook{table: fb2text.NewStyles(), sheets: func(string, string) []*cssSheet { return nil }}
	got := convertDocumentForm(doc, true, &boxFinder{}, form)
	if form.nLooks > maxFormLooks {
		t.Errorf("%d shared looks, want at most %d", form.nLooks, maxFormLooks)
	}
	if !strings.Contains(fmt.Sprint(form.table.PassedOver), "elements and lines") {
		t.Errorf("passed over %v, want the shared looks", form.table.PassedOver)
	}
	plain := convertDocument(doc, true, &boxFinder{})
	if !reflect.DeepEqual(got.lines, plain.lines) {
		t.Errorf("the lines differ past the bound")
	}
}

// The stretches one line holds are bounded: past the bound the text of the
// line takes the look of its line, the stretches found so far are kept,
// what was passed over says so once, and the text is what it is without the
// form. Falsifier: the bound not checked, so a line whose every word has a
// look of its own keeps a stretch for each.
func TestFormLineStretchesBound(t *testing.T) {
	old := maxLineStretches
	maxLineStretches = 4
	defer func() { maxLineStretches = old }()
	var body strings.Builder
	for range 2 {
		body.WriteString(`<p>`)
		for i := range 10 {
			fmt.Fprintf(&body, `<u>w%d</u> and `, i)
		}
		body.WriteString(`end.</p>`)
	}
	data := styledBook(t, "", body.String())
	lines, table := styledForm(t, data)
	paragraphs := 0
	for i, l := range table.Lines {
		if lines[i].Text == "" {
			continue
		}
		paragraphs++
		if len(l.Styles) != maxLineStretches {
			t.Errorf("line %d has %d stretches, want %d", i, len(l.Styles), maxLineStretches)
		}
		if n := len(l.Styles); n > 0 && lines[i].Text[l.Styles[n-1].Start:l.Styles[n-1].End] != "w3" {
			t.Errorf("line %d: the last stretch kept is %q, want w3", i, lines[i].Text[l.Styles[n-1].Start:l.Styles[n-1].End])
		}
	}
	if paragraphs != 2 {
		t.Fatalf("%d lines with text, want 2", paragraphs)
	}
	said := 0
	for _, p := range table.PassedOver {
		if strings.Contains(p.Why, "stretches") {
			said++
		}
	}
	if said != 1 {
		t.Errorf("passed over %v, want the stretches said once", table.PassedOver)
	}
	_, plain := mustParse(t, data)
	if !reflect.DeepEqual(lines, plain) {
		t.Errorf("the lines differ past the bound")
	}
}

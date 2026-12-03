package epub

import (
	"bytes"
	"runtime"
	"strings"
	"testing"
)

// What a stylesheet can be, and what a book can make of one (#172): the
// forms a real stylesheet is written in, the ways a link names it, and a
// stylesheet made to cost the reader time.

// linkedBook returns an EPUB of one document whose head holds links, with
// the given files beside the document.
func linkedBook(t testing.TB, links string, files ...entry) []byte {
	t.Helper()
	doc := strings.Replace(page(twoParagraphs), `<link rel="stylesheet" href="style.css"/>`, links, 1)
	return epubOf(t, packageOf(plainMetadata, "ch1.xhtml"), append([]entry{{"ch1.xhtml", doc}}, files...)...)
}

// The forms a stylesheet is written in. Each case says whether .n is a box
// and why; a case that wants no box is paired with one that does in
// TestBoxFromStylesheet, so the check reads boxes either way.
func TestBoxStylesheetForms(t *testing.T) {
	rule := `.n{border:1px solid}`
	tests := []struct {
		name, css string
		box       bool
	}{
		// a byte order mark is not part of the first selector
		{"a byte order mark", string(rune(0xfeff)) + rule, true},
		{"minified, no spaces", `p{margin:0}.n{border:1px solid #000;padding:1em}h1{x:y}`, true},
		{"a list of selectors", `.a , div.n,.b{border:1px solid}`, true},
		{"capitals in the property and value", `.N{BORDER:1PX SOLID}`, true},
		// the later rule at the same specificity wins
		{"repeated later with border none", rule + `.n{border:none}`, false},
		// at-rules are not read, before or after, and a rule outside them
		// still is
		{"@media before", `@media print{.x{color:red}}` + rule, true},
		{"@media after, taking it away inside", rule + `@media screen{.n{border:none}}`, true},
		{"@import before", `@import url("x.css");` + rule, true},
		{"@import after", rule + `@import "y.css";`, true},
		{"@font-face before", `@font-face{font-family:x;src:url(a.ttf)}` + rule, true},
		{"a commented-out rule and a comment not closed", `/* .n{border:none} */` + rule + `/* trailing`, true},
		{"a brace in a string", `p::before{content:"}"}` + rule, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := plainTwo
			if tt.box {
				want = boxedTwo
			}
			if got := boxLines(t, styledBook(t, tt.css, twoParagraphs)); got != want {
				t.Errorf("lines:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// The ways a link names its stylesheet, and the links that name none.
func TestBoxStylesheetLinks(t *testing.T) {
	rule := `.n{border:1px solid}`
	tests := []struct {
		name, links string
		files       []entry
		box         bool
	}{
		// ../Styles/ from a document in Text/ is TestBoxStylesheetPath
		{"up and back down", `<link rel="stylesheet" href="../OEBPS/Styles/main.css"/>`, []entry{{"Styles/main.css", rule}}, true},
		{"a fragment", `<link rel="stylesheet" href="style.css#x"/>`, []entry{{"style.css", rule}}, true},
		{"other capitals than the file", `<link rel="stylesheet" href="STYLE.CSS"/>`, []entry{{"style.css", rule}}, true},
		{"percent-encoded", `<link rel="stylesheet" href="st%79le.css"/>`, []entry{{"style.css", rule}}, true},
		{"from the root of the archive", `<link rel="stylesheet" href="/OEBPS/style.css"/>`, []entry{{"style.css", rule}}, true},
		{"the rel in capitals", `<link rel="StyleSheet" href="style.css"/>`, []entry{{"style.css", rule}}, true},
		// no file of the archive has that name: the query is taken off, as
		// for every other reference of the book (#160)
		{"a query", `<link rel="stylesheet" href="style.css?v=2"/>`, []entry{{"style.css", rule}}, true},
		// a name outside the archive finds nothing in it
		{"outside the archive", `<link rel="stylesheet" href="../../../../etc/passwd"/>`, []entry{{"style.css", rule}}, false},
		// the document read as a stylesheet holds no rule for .n
		{"the document itself", `<link rel="stylesheet" href="ch1.xhtml"/>`, []entry{{"style.css", rule}}, false},
		// an alternate stylesheet is one the reader of a browser picks; it
		// is not in force until then
		{"an alternate stylesheet", `<link rel="alternate stylesheet" href="style.css"/>`, []entry{{"style.css", rule}}, false},
		{"alternate after stylesheet", `<link rel="stylesheet alternate" href="style.css"/>`, []entry{{"style.css", rule}}, false},
		// preload is a hint to fetch early; the stylesheet is in force
		{"preload and stylesheet", `<link rel="preload stylesheet" href="style.css"/>`, []entry{{"style.css", rule}}, true},
		{"an empty rel", `<link rel="" href="style.css"/>`, []entry{{"style.css", rule}}, false},
		{"two, the second takes it away", `<link rel="stylesheet" href="a.css"/><link rel="stylesheet" href="b.css"/>`,
			[]entry{{"a.css", rule}, {"b.css", `.n{border:none}`}}, false},
		{"two, the second gives it", `<link rel="stylesheet" href="a.css"/><link rel="stylesheet" href="b.css"/>`,
			[]entry{{"a.css", `p{color:red}`}, {"b.css", rule}}, true},
		{"two, the second silent", `<link rel="stylesheet" href="a.css"/><link rel="stylesheet" href="b.css"/>`,
			[]entry{{"a.css", rule}, {"b.css", `p{color:red}`}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := plainTwo
			if tt.box {
				want = boxedTwo
			}
			if got := boxLines(t, linkedBook(t, tt.links, tt.files...)); got != want {
				t.Errorf("lines:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// A stylesheet is content from anywhere. A stylesheet of the largest size
// that is read is read, and one byte more is not; a stylesheet that is a
// small entry unpacking to far more than the limit is not read past it.
//
// Red if the limit moves by a byte either way, or is taken away (the one
// over the limit is a box), and if the stylesheet is unpacked whole before
// its size is looked at: the bomb is refused either way, so what tells is
// the bytes allocated, a few MiB within the limit and more than the bomb's
// 64 MiB without it. A bomb of a gigabyte, as this test once read, took a
// minute under the race detector and turned nothing red that this does
// not (#160).
func TestBoxStylesheetSizeLimit(t *testing.T) {
	exact := `.n{border:1px solid}` + strings.Repeat(" ", maxStyleSize-20)
	if len(exact) != maxStyleSize {
		t.Fatalf("the stylesheet is %d bytes, want %d", len(exact), maxStyleSize)
	}
	if got := boxLines(t, styledBook(t, exact, twoParagraphs)); got != boxedTwo {
		t.Errorf("a stylesheet of exactly the limit:\n%s\nwant:\n%s", got, boxedTwo)
	}
	if got := boxLines(t, styledBook(t, exact+" ", twoParagraphs)); got != plainTwo {
		t.Errorf("a stylesheet one byte over the limit:\n%s\nwant:\n%s", got, plainTwo)
	}

	const bombSize = 64 << 20
	data := styledBook(t, `.n{border:1px solid}`+strings.Repeat(" ", bombSize), twoParagraphs)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	_, lines, err := Parse(bytes.NewReader(data), int64(len(data)), true)
	runtime.ReadMemStats(&after)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSuffix(show(lines), "\n"); got != plainTwo {
		t.Errorf("a stylesheet of %d MiB:\n%s\nwant:\n%s", bombSize>>20, got, plainTwo)
	}
	if got := after.TotalAlloc - before.TotalAlloc; got > bombSize/4 {
		t.Errorf("reading a stylesheet of %d MiB allocated %d MiB, want it read no further than the limit", bombSize>>20, got>>20)
	}
}

package epub

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/harleypig/termreader/internal/testsupport"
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

// The bound holds inside one block, not only between blocks: a selector of
// 20,000 classes against an element of 20,000 classes was 400,020,002
// comparisons for one block, and a selector and a class attribute of a MiB
// each about ten minutes. An element's classes are taken once each, so
// "b b b ... a" costs what "b a" costs, and a rule that would take the work
// past the bound is not tried. This goes red if the bound is checked only
// before a block, or the classes are compared one by one again.
func TestBoxStylesheetBlockWorkBounded(t *testing.T) {
	const n = 20000
	sheet := parseStyleSheet(strings.Repeat(".a", n) + "{border:1px solid}")
	attrs := map[string]string{"class": strings.Repeat("b ", n) + "a"}
	w := 0
	f := &boxFinder{work: &w}
	start := time.Now()
	f.isBox("p", attrs, []*styleSheet{sheet})
	// room for a runner many times slower than this machine; the counter
	// is what the test pins
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("one block took %v", elapsed)
	}
	if w > maxStyleWork+n+2 {
		t.Errorf("one block did %d units of work, want at most %d", w, maxStyleWork+n+2)
	}
}

// Matching a block keeps nothing for each rule that matches, and a
// document's links to one stylesheet count once. One block of a document
// with 100 links to a stylesheet of 52,428 matching rules allocated 206 MiB
// and did the work of 100 stylesheets. This goes red if the matching rules
// are collected again, or each link to the same stylesheet read again.
func TestBoxStylesheetBlockMemory(t *testing.T) {
	const rule = `.a{border:1px solid}`
	sheet := parseStyleSheet(strings.Repeat(rule, maxStyleSize/len(rule)))
	links := strings.Repeat(`<link rel="stylesheet" href="style.css"/>`, 100)
	doc := []byte(strings.Replace(testsupport.XHTML("", `<p class="a">x</p>`), "</head>", links+"</head>", 1))

	w := 0
	f := &boxFinder{styles: func(string) *styleSheet { return sheet }, work: &w}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	text := convertDocument(doc, false, f)
	runtime.ReadMemStats(&after)

	if len(text.lines) != 1 || text.lines[0].Box == 0 {
		t.Fatalf("lines = %v, want one in a box", text.lines)
	}
	if n := after.TotalAlloc - before.TotalAlloc; n > 1<<20 {
		t.Errorf("one block allocated %d bytes, want at most 1 MiB", n)
	}
	// the rules of one stylesheet, and finding them by the class
	if one := len(sheet.rules)*2 + 1; w > one {
		t.Errorf("one block did %d units of work, more than the %d of one stylesheet", w, one)
	}
}

// An honest large book never comes near the bound: a block is matched only
// to the rules that name one of its classes. A stylesheet of 2,000 rules
// on distinct classes, each giving a border, and 60,000 paragraphs of two
// classes each, cost close to the whole bound when every rule was tried
// for every block. This goes red if every rule is tried again (the work),
// or the rules found by class miss one (the boxes).
func TestBoxStylesheetHonestBook(t *testing.T) {
	const rules, paragraphs = 2000, 60000
	var css, body strings.Builder
	for i := range rules {
		fmt.Fprintf(&css, ".c%d { border: 1px solid }\n", i)
	}
	body.WriteString(`<html><head><link rel="stylesheet" href="style.css"/></head><body>`)
	for i := range paragraphs {
		fmt.Fprintf(&body, `<p class="x c%d">x</p>`, i%rules)
	}
	sheet := parseStyleSheet(css.String())

	w := 0
	f := &boxFinder{styles: func(string) *styleSheet { return sheet }, work: &w}
	text := convertDocument([]byte(body.String()), false, f)

	boxes := 0
	for _, l := range text.lines {
		if l.Box != 0 {
			boxes++
		}
	}
	if boxes != paragraphs {
		t.Errorf("%d of %d paragraphs are boxes", boxes, paragraphs)
	}
	if w > maxStyleWork/100 {
		t.Errorf("the book did %d units of work, more than a hundredth of the bound %d", w, maxStyleWork)
	}
}

// Rules found by the element's classes come in the order of its classes,
// not the order written; of two at one specificity, the one written later
// still wins. This goes red if the order they are found in decides.
func TestBoxStylesheetOrderAcrossClasses(t *testing.T) {
	body := `<div class="a b"><p>One.</p><p>Two.</p></div><p>After.</p>`
	tests := []struct {
		name, css, want string
	}{
		{"the later rule, on the second class, gives it", `.a{border:none} .b{border:1px solid}`, boxedTwo},
		{"the later rule, on the first class, takes it away", `.b{border:1px solid} .a{border:none}`, plainTwo},
		{"the later rule, on the second class, takes it away", `.a{border:1px solid} .b{border:none}`, plainTwo},
		{"the later rule, on the first class, gives it", `.b{border:none} .a{border:1px solid}`, boxedTwo},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := boxLines(t, styledBook(t, tt.css, body)); got != tt.want {
				t.Errorf("lines:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

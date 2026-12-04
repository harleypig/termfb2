package epub

import (
	"bytes"
	"fmt"
	"runtime"
	"strings"
	"testing"
)

// setStyleTotal makes the bound on all the stylesheets of a book small for
// a test.
func setStyleTotal(t *testing.T, total int64) {
	t.Helper()
	old := maxStyleTotal
	maxStyleTotal = total
	t.Cleanup(func() { maxStyleTotal = old })
}

// sheetsBook returns an EPUB of one document that links n stylesheets,
// s0.css to s<n-1>.css, each of size bytes giving the class c<i> a border,
// and holds one paragraph of each class, in that order.
func sheetsBook(t testing.TB, n, size int) []byte {
	t.Helper()
	var links, body strings.Builder
	var files []entry
	for i := range n {
		fmt.Fprintf(&links, `<link rel="stylesheet" href="s%d.css"/>`, i)
		fmt.Fprintf(&body, `<p class="c%d">x</p>`, i)
		rule := fmt.Sprintf(".c%d{border:1px solid}", i)
		files = append(files, entry{fmt.Sprintf("s%d.css", i), rule + strings.Repeat(" ", size-len(rule))})
	}
	doc := `<html><head>` + links.String() + `</head><body>` + body.String() + `</body></html>`
	return epubOf(t, packageOf(plainMetadata, "ch1.xhtml"), append(files, entry{"ch1.xhtml", doc})...)
}

// boxed returns which paragraphs of a book are in a box, as a string of
// one character a paragraph: "b" in a box, "." not.
func boxed(t *testing.T, data []byte) string {
	t.Helper()
	_, lines := mustParse(t, data)
	var out strings.Builder
	for _, l := range lines {
		if l.Kind != 0 || l.Text == "" {
			continue
		}
		if l.Box != 0 {
			out.WriteByte('b')
		} else {
			out.WriteByte('.')
		}
	}
	return out.String()
}

// The stylesheets of one book are read up to maxStyleTotal, all together
// (#160): those that fit are read, to the byte, and the one that would
// take the sum past the bound, and every one after it, is passed over, so
// its paragraphs are no boxes. A stylesheet linked again costs nothing
// more. Red if the bound is not kept (every paragraph a box), if it is
// counted one byte short (the third paragraph loses its box), or if a
// stylesheet linked twice is counted twice.
func TestBoxStylesheetTotalBounded(t *testing.T) {
	const size = 1000
	setStyleTotal(t, 3*size)
	if got, want := boxed(t, sheetsBook(t, 5, size)), "bbb.."; got != want {
		t.Errorf("five stylesheets, three fit: %s, want %s", got, want)
	}

	// The third stylesheet fits in part, which is not at all: what is left
	// of the bound (500 bytes) is all that is read of it, and a stylesheet
	// read in part makes no box, though its rule is in that part. Red if
	// the stylesheet that crosses the bound is read whole, which lets a
	// book unpack up to maxStyleSize past the bound.
	setStyleTotal(t, 2*size+size/2)
	if got, want := boxed(t, sheetsBook(t, 5, size)), "bb..."; got != want {
		t.Errorf("five stylesheets, the third crossing the bound: %s, want %s", got, want)
	}
	setStyleTotal(t, 3*size)

	// one stylesheet linked by every paragraph's document, five times
	doc := `<html><head>` + strings.Repeat(`<link rel="stylesheet" href="s.css"/>`, 5) + `</head><body><p class="n">x</p></body></html>`
	sheet := `.n{border:1px solid}` + strings.Repeat(" ", 2*size)
	data := epubOf(t, packageOf(plainMetadata, "ch1.xhtml", "ch2.xhtml"),
		entry{"ch1.xhtml", doc}, entry{"ch2.xhtml", doc}, entry{"s.css", sheet})
	if got, want := boxed(t, data), "bb"; got != want {
		t.Errorf("one stylesheet linked ten times: %s, want %s", got, want)
	}
}

// A stylesheet larger than maxStyleSize is passed over without taking
// anything from the bound (#160), so the stylesheets after it that fit are
// read. Red if the large one is read and counted: it takes the whole
// bound, and no paragraph after it is in a box.
func TestBoxStylesheetTooLargeCostsNothing(t *testing.T) {
	const size = 1000
	setStyleTotal(t, 3*size)
	var links, body strings.Builder
	var files []entry
	for i := range 4 {
		fmt.Fprintf(&links, `<link rel="stylesheet" href="s%d.css"/>`, i)
		fmt.Fprintf(&body, `<p class="c%d">x</p>`, i)
		rule := fmt.Sprintf(".c%d{border:1px solid}", i)
		n := size
		if i == 0 {
			n = maxStyleSize + 1
		}
		files = append(files, entry{fmt.Sprintf("s%d.css", i), rule + strings.Repeat(" ", n-len(rule))})
	}
	doc := `<html><head>` + links.String() + `</head><body>` + body.String() + `</body></html>`
	data := epubOf(t, packageOf(plainMetadata, "ch1.xhtml"), append(files, entry{"ch1.xhtml", doc})...)
	if got, want := boxed(t, data), ".bbb"; got != want {
		t.Errorf("a stylesheet too large, then three that fit: %s, want %s", got, want)
	}
}

// A book that links a thousand stylesheets of 64 KiB each, 64 MiB in all,
// unpacks no more of them than the bound (16 MiB, 256 of them). Red if the
// bound is taken away: every stylesheet is read, and the bytes allocated,
// about five times what is read (85 MiB within the bound), are about 340
// MiB.
func TestBoxStylesheetsOfABookAllocateTheBound(t *testing.T) {
	const n, size = 1024, 64 << 10
	data := sheetsBook(t, n, size)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	_, lines, err := Parse(bytes.NewReader(data), int64(len(data)), true)
	runtime.ReadMemStats(&after)
	if err != nil {
		t.Fatal(err)
	}
	boxes := 0
	for _, l := range lines {
		if l.Box != 0 {
			boxes++
		}
	}
	if want := int(maxStyleTotal / size); boxes != want {
		t.Errorf("%d paragraphs in a box, want the %d whose stylesheets fit", boxes, want)
	}
	// io.ReadAll grows its buffer as it reads, and the text is copied
	// twice on its way to parseStyleSheet: about five bytes allocated for
	// each one read, so twice the bound holds the book within it and four
	// times the bound read never fits
	if got, bound := after.TotalAlloc-before.TotalAlloc, uint64(8*maxStyleTotal); got > bound {
		t.Errorf("reading the book allocated %d MiB, want at most %d MiB", got>>20, bound>>20)
	}
}

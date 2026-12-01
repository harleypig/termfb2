package fb2text

import (
	"archive/zip"
	"bytes"
	"errors"
	"reflect"
	"testing"
)

func TestOpenBookZipMemberCannotBeOpened(t *testing.T) {
	// The book in the archive is packed with a method that cannot be
	// unpacked. ParseBook says why, and reads nothing. Goes red if the
	// error of opening the member is dropped, or a reader is returned for
	// a member that could not be opened.
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	// 99 is no compression method the zip package knows.
	w, err := zw.CreateRaw(&zip.FileHeader{Name: "book.fb2", Method: 99})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(book)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	info, lines, err := ParseBook(writeFile(t, "book.zip", buf.Bytes()), true)
	if !errors.Is(err, zip.ErrAlgorithm) {
		t.Errorf("error = %v, want %v", err, zip.ErrAlgorithm)
	}
	if info != (BookInfo{}) || len(lines) != 0 {
		t.Errorf("info %+v and %d lines, want nothing", info, len(lines))
	}
}

func TestLineBuilderEmphasis(t *testing.T) {
	// What lineBuilder does with emphasis that is not opened and closed in
	// the plain way.

	t.Run("closed when it was not open", func(t *testing.T) {
		// An emphasis tag that holds a paragraph closes after that
		// paragraph has ended the line and a new one has begun: there is
		// no emphasis open then. The emphasis after it is still marked.
		// Goes red if the needless close counts, and the next emphasis is
		// lost.
		const fb2 = `<FictionBook><body><section>` +
			`<p>a <emphasis><p>x</p></emphasis> b <emphasis>c</emphasis></p>` +
			`</section></body></FictionBook>`
		_, lines, err := ParseBook(writeFile(t, "book.fb2", []byte(fb2)), true)
		if err != nil {
			t.Fatal(err)
		}
		want := []Line{
			{Kind: SectionStart},
			{Kind: Paragraph, Text: "x"},
			{Kind: Paragraph, Text: "b c", Emphasis: []Span{{Start: 2, End: 3}}},
		}
		if !reflect.DeepEqual(lines, want) {
			t.Errorf("lines = %+v, want %+v", lines, want)
		}
	})

	t.Run("still open at the end of the line", func(t *testing.T) {
		// The XML decoder makes every emphasis end before the paragraph
		// around it, so ParseBook cannot get here. The line keeps what was
		// emphasised all the same. Goes red if the open emphasis is
		// dropped.
		var b lineBuilder
		b.reset(Paragraph)
		b.add("a ")
		b.emphasisOn()
		b.add("b ")

		want := Line{Kind: Paragraph, Text: "a b", Emphasis: []Span{{Start: 2, End: 3}}}
		if got := b.line(); !reflect.DeepEqual(got, want) {
			t.Errorf("line() = %+v, want %+v", got, want)
		}
	})
}

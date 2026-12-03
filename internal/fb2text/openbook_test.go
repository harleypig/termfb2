package fb2text

import (
	"archive/zip"
	"bytes"
	"errors"
	"reflect"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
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

	info, lines, err := ParseBook(testsupport.TempFile(t, "book.zip", buf.Bytes()), true)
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
		_, lines, err := ParseBook(testsupport.TempFile(t, "book.fb2", []byte(fb2)), true)
		if err != nil {
			t.Fatal(err)
		}
		want := []Line{
			{Kind: SectionStart},
			{Kind: Paragraph, Text: "x"},
			{Kind: Paragraph, Text: "b c", Emphasis: []Span{{Start: 2, End: 3}},
				Marks: []Mark{{Span: Span{Start: 2, End: 3}, Kind: Emphasised}}},
		}
		if !reflect.DeepEqual(lines, want) {
			t.Errorf("lines = %+v, want %+v", lines, want)
		}
	})

	t.Run("still open at the end of the line", func(t *testing.T) {
		// An end tag that ends a line while emphasis is open: <sequence/>
		// starts no line, so the emphasis around it was opened after the
		// line began, and its end tag ends the line. The line keeps what
		// was emphasised. Goes red if the open emphasis is dropped.
		const fb2 = `<FictionBook><body><section>` +
			`<p>a <emphasis>b<sequence/>c</emphasis> d</p>` +
			`</section></body></FictionBook>`
		_, lines, err := ParseBook(testsupport.TempFile(t, "book.fb2", []byte(fb2)), true)
		if err != nil {
			t.Fatal(err)
		}
		want := []Line{
			{Kind: SectionStart},
			{Kind: Paragraph, Text: "a b", Emphasis: []Span{{Start: 2, End: 3}},
				Marks: []Mark{{Span: Span{Start: 2, End: 3}, Kind: Emphasised}}},
			{Kind: Paragraph, Text: "c d"},
		}
		if !reflect.DeepEqual(lines, want) {
			t.Errorf("lines = %+v, want %+v", lines, want)
		}
	})
}

// A path is inside a section when the section is the tag around it, or
// around the paragraphs and emphasis it is in. A tag at the root of the
// file has an empty path, and is inside nothing.
func TestIsInside(t *testing.T) {
	tests := []struct {
		path []string
		want bool
	}{
		{nil, false},
		{[]string{}, false},
		{[]string{"epigraph"}, true},
		{[]string{"epigraph", "p", "emphasis"}, true},
		{[]string{"epigraph", "cite"}, false},
		{[]string{"section"}, false},
	}
	for _, tt := range tests {
		// the holders of the tags of the path, as the parser keeps them
		var holders []string
		for _, name := range tt.path {
			holders = append(holders, holderOf(name, holders))
		}
		if got := isInside(holders, "epigraph"); got != tt.want {
			t.Errorf("isInside(%q, \"epigraph\") = %v, want %v", tt.path, got, tt.want)
		}
	}

	// ParseBook asks it with an empty path for a tag at the root.
	for _, fb2 := range []string{`<p>x</p>`, `<text-author>x</text-author>`} {
		_, lines, err := ParseBook(testsupport.TempFile(t, "book.fb2", []byte(fb2)), true)
		if err != nil || len(lines) != 0 {
			t.Errorf("%s: lines %+v, error %v; want none", fb2, lines, err)
		}
	}
}

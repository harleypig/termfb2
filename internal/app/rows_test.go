package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	cf "github.com/harleypig/termreader/internal/config"
	fbutils "github.com/harleypig/termreader/internal/fb2text"
	"github.com/harleypig/termreader/internal/testsupport"
)

// hasRows (#160) answers what formatting answers, without formatting: for
// lines made by hand that put a section start, an empty line and a box at
// the start, alone and together, and for every book of testsupport.Kinds
// that reads, the cut book with an empty section and an EPUB of boxes;
// with boxes on and off, at the narrowest width and a common one. Goes red
// if fbutils.FormatLayout makes a row from a line hasRows says gives none,
// or the other way round.
func TestHasRowsAsFormatted(t *testing.T) {
	section := fbutils.Line{Kind: fbutils.SectionStart}
	boxed := fbutils.Line{Kind: fbutils.SectionStart, Box: fbutils.InBox | fbutils.BoxStart}
	books := map[string][]fbutils.Line{
		"one section start":   {section},
		"two section starts":  {section, section},
		"an empty line":       {{Kind: fbutils.EmptyLine}},
		"a section, an empty": {section, {Kind: fbutils.EmptyLine}},
		"a boxed section":     {boxed},
		"a section, a boxed":  {section, boxed},
		"an empty paragraph":  {section, {Kind: fbutils.Paragraph}},
		"a title":             {section, {Kind: fbutils.Title, Text: "One"}},
	}

	read := func(name, path string) {
		book, err := ReadBook(path)
		if err == nil {
			books[name] = book.parsed
		}
	}
	for _, kind := range testsupport.Kinds {
		built := testsupport.BuildKind(t, kind.Name)
		read(kind.Name, testsupport.TempFile(t, built.Name, built.Data))
	}
	read("cut section", testsupport.TempFile(t, "cut.fb2", []byte(cutSectionBook)))
	read("boxes", boxedEPUB(t))
	if _, ok := books["cut section"]; !ok {
		t.Fatal("the cut book does not read; this test needs it")
	}

	for name, lines := range books {
		for _, noBoxes := range []bool{false, true} {
			for _, width := range []int{fbutils.MinWidth, 60} {
				t.Run(fmt.Sprintf("%s/noBoxes=%v/%d", name, noBoxes, width), func(t *testing.T) {
					s := &Session{conf: cf.Config{NoBoxes: noBoxes}}
					rows, err := s.formatRows(&Book{parsed: lines}, width)
					if err != nil {
						t.Fatal(err)
					}
					if got, want := s.hasRows(lines), len(rows) > 0; got != want {
						t.Errorf("hasRows = %v, but formatting makes %d rows", got, len(rows))
					}
				})
			}
		}
	}
}

// A book that formats to no rows is named by its format in the message, as
// ReadBook names a book with no text (#160), both from CheckRows and from
// Start: the cut FB2 book says FB2. The EPUB parser refuses an EPUB of no
// text itself, so the EPUB is a book of one section start made by hand, as
// ReadBook would make it. Goes red if the message says FB2 for an EPUB.
func TestNoRowsNamesTheFormat(t *testing.T) {
	cut, err := ReadBook(testsupport.TempFile(t, "cut.fb2", []byte(cutSectionBook)))
	if err != nil {
		t.Fatalf("ReadBook: %v; this test needs a book that reads", err)
	}
	epub := &Book{FileName: filepath.Join(t.TempDir(), "empty.epub"), format: "EPUB",
		parsed: []fbutils.Line{{Kind: fbutils.SectionStart}}}
	cases := map[string]struct {
		book *Book
		want string
	}{
		"FB2":  {cut, ": no FB2 text found"},
		"EPUB": {epub, ": no EPUB text found"},
	}
	for name, tt := range cases {
		t.Run(name, func(t *testing.T) {
			s := sessionIn(t, t.TempDir(), false)
			book := tt.book
			if err := s.CheckRows(book); err == nil || !strings.HasSuffix(err.Error(), tt.want) {
				t.Errorf("CheckRows: %v, want %q", err, tt.want)
			}
			if _, err := s.Start(book, 60, 20); err == nil || !strings.HasSuffix(err.Error(), tt.want) {
				t.Errorf("Start: %v, want %q", err, tt.want)
			}
		})
	}
}

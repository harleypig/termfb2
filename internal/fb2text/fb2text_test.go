package fb2text

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

// These tests describe what the package does today. The reader's own tests
// in internal/app cover it through OpenBook as well.

const book = `<?xml version="1.0" encoding="UTF-8"?>
<FictionBook>
  <description>
    <title-info>
      <genre>sf</genre>
      <author><first-name>Jane</first-name><last-name>Doe</last-name></author>
      <book-title>Sample Book</book-title>
      <lang>en</lang>
      <sequence name="Samples" number="3"/>
    </title-info>
  </description>
  <body>
    <section>
      <title><p>Chapter One</p></title>
      <epigraph><p>Short epigraph.</p><text-author>Somebody</text-author></epigraph>
      <p>The quick brown fox jumps over the lazy dog and keeps running until this paragraph needs wrapping.</p>
      <p>With <emphasis>emphasis</emphasis> and <strong>strong</strong> words.</p>
      <empty-line/>
      <p>Last paragraph of the first body.</p>
    </section>
  </body>
  <body name="notes">
    <section><p>A footnote in the second body.</p></section>
  </body>
</FictionBook>
`

func writeBook(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestJustify(t *testing.T) {
	tests := []struct {
		s     string
		width int
		want  string
	}{
		// the examples of the function's own description; the second one
		// is described there as "a b  c d", but the extra space goes to the
		// last gap
		{"a b c", 7, "a  b  c"},
		{"a b c d", 8, "a b c  d"},
		{"abcde", 10, "abcde"},
		// nothing to do
		{"a b c", 5, "a b c"},
		{"a b c", 3, "a b c"},
		{"", 5, ""},
	}
	for _, tt := range tests {
		if got := Justify(tt.s, tt.width); got != tt.want {
			t.Errorf("Justify(%q, %d) = %q, want %q", tt.s, tt.width, got, tt.want)
		}
	}

	// A justified line is exactly as wide as asked and keeps its words.
	line := "the quick brown fox jumps"
	got := Justify(line, 40)
	if utf8.RuneCountInString(got) != 40 {
		t.Errorf("Justify to 40 gives %d characters: %q", utf8.RuneCountInString(got), got)
	}
	if strings.Join(strings.Fields(got), " ") != line {
		t.Errorf("Justify changed the words: %q", got)
	}
}

func TestIsZipFile(t *testing.T) {
	plain := writeBook(t, "book.fb2", book)
	if IsZipFile(plain) {
		t.Error("a plain FB2 file is reported as a zip archive")
	}

	zipPath := filepath.Join(t.TempDir(), "book.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("book.fb2")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(book)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if !IsZipFile(zipPath) {
		t.Error("a zip archive is not recognised")
	}

	if IsZipFile(filepath.Join(t.TempDir(), "missing.fb2")) {
		t.Error("a missing file is reported as a zip archive")
	}
	if IsZipFile(writeBook(t, "empty.fb2", "")) {
		t.Error("an empty file is reported as a zip archive")
	}

	// The archive is read like the plain file.
	info, lines := ParseBook(zipPath, true)
	plainInfo, plainLines := ParseBook(plain, true)
	if info != plainInfo || strings.Join(lines, "\n") != strings.Join(plainLines, "\n") {
		t.Error("the zipped book is parsed differently from the plain one")
	}
}

func TestParseBook(t *testing.T) {
	path := writeBook(t, "book.fb2", book)

	info, lines := ParseBook(path, true)
	want := BookInfo{
		FirstName: "Jane", LastName: "Doe", Title: "Sample Book",
		Sequence: "Samples", Language: "en", Genre: "sf",
	}
	if info != want {
		t.Errorf("info = %+v, want %+v", info, want)
	}

	text := strings.Join(lines, "\n")
	for _, marker := range []string{
		"{{section}}", "{{title}}Chapter One", "{{epi}}Short epigraph.", "{{epiauth}}Somebody",
		"{{emon}}emphasis{{emoff}}", "{{emon}}strong{{emoff}}",
	} {
		if !strings.Contains(text, marker) {
			t.Errorf("parsed lines do not contain %q:\n%s", marker, text)
		}
	}
	// The README says reading stops at the end of the first body. It does
	// not: the text of a second body, usually the notes, follows the book as
	// ordinary paragraphs.
	if !strings.Contains(text, "A footnote in the second body.") {
		t.Error("the second body is no longer read; update the README and this test")
	}

	// Without the body only the description is read.
	info, lines = ParseBook(path, false)
	if info != want || len(lines) != 0 {
		t.Errorf("parseBody=false: info %+v and %d lines, want the description and no lines", info, len(lines))
	}

	// A file that cannot be read gives nothing, and no error.
	info, lines = ParseBook(filepath.Join(t.TempDir(), "missing.fb2"), true)
	if info != (BookInfo{}) || len(lines) != 0 {
		t.Errorf("missing file: info %+v and %d lines, want nothing", info, len(lines))
	}
}

func TestFormatBook(t *testing.T) {
	_, parsed := ParseBook(writeBook(t, "book.fb2", book), true)

	for _, justify := range []bool{false, true} {
		for _, width := range []int{20, 30, 60, 100} {
			lines := FormatBook(parsed, width, justify)
			if len(lines) == 0 {
				t.Fatalf("width %d: no lines", width)
			}
			for i, line := range lines {
				if n := utf8.RuneCountInString(line); n > width {
					t.Errorf("width %d justify %v: line %d has %d characters: %q", width, justify, i, n, line)
				}
				if strings.Contains(line, "{{") {
					t.Errorf("width %d justify %v: line %d keeps a marker: %q", width, justify, i, line)
				}
			}
			text := strings.Join(lines, "\n")
			for _, want := range []string{"Chapter One", "Short epigraph.", "Somebody", "emphasis", "lazy", "Last paragraph"} {
				if !strings.Contains(text, want) {
					t.Errorf("width %d justify %v: %q is missing", width, justify, want)
				}
			}
		}
	}

	// A title that fits is centred.
	lines := FormatBook([]string{"{{title}}Title"}, 21, false)
	if len(lines) != 1 || lines[0] != "        Title        " {
		t.Errorf("centred title = %q", lines)
	}

	// An epigraph is pushed to the right edge.
	lines = FormatBook([]string{"{{epi}}Epigraph"}, 20, false)
	if len(lines) != 1 || strings.TrimLeft(lines[0], " ") != "Epigraph" || utf8.RuneCountInString(lines[0]) != 20 {
		t.Errorf("epigraph = %q, want it right-aligned in 20 characters", lines)
	}

	// Justified text fills the width on every line of a paragraph but the last.
	long := strings.Repeat("word ", 30)
	lines = FormatBook([]string{long}, 40, true)
	for i, line := range lines[:len(lines)-1] {
		if n := utf8.RuneCountInString(line); n != 40 {
			t.Errorf("justified line %d has %d characters, want 40: %q", i, n, line)
		}
	}

	if got := FormatBook(nil, 40, false); len(got) != 0 {
		t.Errorf("no input gives %d lines", len(got))
	}
}

// Known ways the parser fails. The reader recovers from them (see
// internal/app/open.go); they are recorded here so that fixing them is a
// visible change.
func TestKnownPanics(t *testing.T) {
	mustPanic := func(name string, f func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Errorf("%s: no panic; the parser was fixed, update this test and the reader", name)
			}
		}()
		f()
	}

	mustPanic("text narrower than 20 columns", func() {
		FormatBook([]string{"some text to format"}, 19, false)
	})

	zipPath := filepath.Join(t.TempDir(), "no-book.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("readme.txt")
	if err != nil {
		t.Fatal(err)
	}
	w.Write([]byte("not a book"))
	zw.Close()
	f.Close()

	mustPanic("zip archive without an .fb2 file", func() {
		ParseBook(zipPath, true)
	})
}

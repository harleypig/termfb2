package fb2text

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

// The output for whole books is checked against golden files in
// golden_test.go. The tests here cover the single functions, the ways a book
// can be packed, and the errors.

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

var bookInfo = BookInfo{
	FirstName: "Jane", LastName: "Doe", Title: "Sample Book",
	Sequence: "Samples", Language: "en", Genre: "sf",
}

func writeFile(t *testing.T, name string, content []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, content, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// zipOf returns a zip archive with the given files, in the given order.
func zipOf(t *testing.T, files ...[2]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range files {
		w, err := zw.Create(f[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(f[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func gzipOf(t *testing.T, content string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestJustify(t *testing.T) {
	tests := []struct {
		s     string
		width int
		want  string
	}{
		{"a b c", 7, "a  b  c"},
		{"a b c d", 8, "a b c  d"},
		{"abcde", 10, "abcde"},
		// nothing to do
		{"a b c", 5, "a b c"},
		{"a b c", 3, "a b c"},
		{"", 5, ""},
		// width is counted in characters, not bytes
		{"я ты он", 9, "я  ты  он"},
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

func TestSqueezeSpaces(t *testing.T) {
	tests := []struct{ in, want string }{
		{"plain text", "plain text"},
		{"two  spaces   here", "two spaces here"},
		{"line\nbreak", "line break"},
		{"windows\r\nbreak", "windows break"},
		{"  around  ", " around "},
		{"\n\n indented\n  text \n", " indented text "},
		{"tab\tstays", "tab\tstays"},
		{"кириллица  и\nпробелы", "кириллица и пробелы"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := squeezeSpaces(tt.in); got != tt.want {
			t.Errorf("squeezeSpaces(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestCenter(t *testing.T) {
	tests := []struct {
		s     string
		width int
		want  string
	}{
		{"Title", 21, "        Title        "},
		{"Title", 10, "  Title   "}, // the odd space goes to the right
		{"Title", 5, "Title"},
		{"Title", 3, "Title"},
		{"Глава", 9, "  Глава  "},
		{"", 4, "    "},
	}
	for _, tt := range tests {
		if got := center(tt.s, tt.width); got != tt.want {
			t.Errorf("center(%q, %d) = %q, want %q", tt.s, tt.width, got, tt.want)
		}
	}
}

func TestParseBook(t *testing.T) {
	path := writeFile(t, "book.fb2", []byte(book))

	info, lines, err := ParseBook(path, true)
	if err != nil {
		t.Fatal(err)
	}
	if info != bookInfo {
		t.Errorf("info = %+v, want %+v", info, bookInfo)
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
	// Every body is read: the notes follow the book as ordinary paragraphs.
	if !strings.Contains(text, "A footnote in the second body.") {
		t.Error("the second body was not read")
	}

	// Without the body only the description is read.
	info, lines, err = ParseBook(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if info != bookInfo || len(lines) != 0 {
		t.Errorf("parseBody=false: info %+v and %d lines, want the description and no lines", info, len(lines))
	}
}

func TestParseBookPacked(t *testing.T) {
	_, plain, err := ParseBook(writeFile(t, "book.fb2", []byte(book)), true)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join(plain, "\n")

	tests := []struct {
		name    string
		file    string
		content []byte
	}{
		{"zip", "book.zip", zipOf(t, [2]string{"book.fb2", book})},
		{"zip named .fb2", "book.fb2", zipOf(t, [2]string{"book.fb2", book})},
		{"zip with other files first", "book.zip", zipOf(t,
			[2]string{"readme.txt", "not the book"}, [2]string{"cover.jpg", "\xff\xd8"}, [2]string{"dir/book.fb2", book})},
		{"zip with an upper-case extension", "book.zip", zipOf(t, [2]string{"BOOK.FB2", book})},
		{"gzip", "book.fb2.gz", gzipOf(t, book)},
		{"gzip named .fb2", "book.fb2", gzipOf(t, book)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info, lines, err := ParseBook(writeFile(t, tt.file, tt.content), true)
			if err != nil {
				t.Fatal(err)
			}
			if info != bookInfo {
				t.Errorf("info = %+v, want %+v", info, bookInfo)
			}
			if got := strings.Join(lines, "\n"); got != want {
				t.Errorf("the packed book is parsed differently from the plain one:\n%s", got)
			}
		})
	}

	// Of several books in an archive the first one is read.
	other := strings.Replace(book, "Sample Book", "Second Book", 1)
	info, _, err := ParseBook(writeFile(t, "two.zip", zipOf(t, [2]string{"a.fb2", book}, [2]string{"b.fb2", other})), true)
	if err != nil || info.Title != "Sample Book" {
		t.Errorf("two books in an archive: title %q, error %v; want the first book", info.Title, err)
	}
}

func TestParseBookEncoding(t *testing.T) {
	// "Привет" in windows-1251
	word := []byte{0xCF, 0xF0, 0xE8, 0xE2, 0xE5, 0xF2}
	var content []byte
	content = append(content, `<?xml version="1.0" encoding="windows-1251"?><FictionBook><description><title-info><book-title>`...)
	content = append(content, word...)
	content = append(content, `</book-title></title-info></description><body><section><p>`...)
	content = append(content, word...)
	content = append(content, `</p></section></body></FictionBook>`...)

	info, lines, err := ParseBook(writeFile(t, "cp1251.fb2", content), true)
	if err != nil {
		t.Fatal(err)
	}
	if info.Title != "Привет" || !strings.Contains(strings.Join(lines, "\n"), "Привет") {
		t.Errorf("title %q, lines %q; want the text decoded", info.Title, lines)
	}
}

func TestParseBookErrors(t *testing.T) {
	t.Run("missing file", func(t *testing.T) {
		info, lines, err := ParseBook(filepath.Join(t.TempDir(), "missing.fb2"), true)
		if !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("error = %v, want a not-exist error", err)
		}
		if info != (BookInfo{}) || len(lines) != 0 {
			t.Errorf("info %+v and %d lines, want nothing", info, len(lines))
		}
	})

	t.Run("directory", func(t *testing.T) {
		if _, _, err := ParseBook(t.TempDir(), true); err == nil {
			t.Error("no error for a directory")
		}
	})

	t.Run("zip without a book", func(t *testing.T) {
		path := writeFile(t, "notes.zip", zipOf(t, [2]string{"readme.txt", "no book"}, [2]string{"fb2", "nor this"}))
		if _, _, err := ParseBook(path, true); !errors.Is(err, ErrNoBookInArchive) {
			t.Errorf("error = %v, want ErrNoBookInArchive", err)
		}
	})

	t.Run("broken zip", func(t *testing.T) {
		path := writeFile(t, "broken.zip", []byte("PK\x03\x04 this is not an archive"))
		if _, _, err := ParseBook(path, true); err == nil {
			t.Error("no error for a broken zip archive")
		}
	})

	t.Run("broken gzip", func(t *testing.T) {
		path := writeFile(t, "broken.fb2.gz", []byte{0x1f, 0x8b, 0x08, 0xff, 0xff})
		if _, _, err := ParseBook(path, true); err == nil {
			t.Error("no error for a broken gzip file")
		}
	})

	t.Run("gzip cut short", func(t *testing.T) {
		packed := gzipOf(t, book)
		path := writeFile(t, "cut.fb2.gz", packed[:len(packed)/2])
		var damaged *DamagedError
		if _, _, err := ParseBook(path, true); !errors.As(err, &damaged) {
			t.Errorf("error = %v, want a DamagedError", err)
		}
	})

	// Damaged XML: what was read before the damage comes back with the error.
	damagedBooks := []struct {
		name      string
		content   string
		wantTitle string
		wantText  string
	}{
		{"cut in the text", book[:strings.Index(book, "Last paragraph")], "Sample Book", "The quick brown fox"},
		{"cut in the description", book[:strings.Index(book, "<lang>")], "Sample Book", ""},
		{"wrong end tag", strings.Replace(book, "</emphasis>", "</strong>", 1), "Sample Book", "The quick brown fox"},
		{"unknown encoding", `<?xml version="1.0" encoding="no-such-encoding"?><FictionBook/>`, "", ""},
		{"garbage after the start", "<FictionBook><body><section><p>Text.</p>\x00\x01<<<", "", "Text."},
	}
	for _, tt := range damagedBooks {
		t.Run(tt.name, func(t *testing.T) {
			info, lines, err := ParseBook(writeFile(t, "damaged.fb2", []byte(tt.content)), true)

			var damaged *DamagedError
			if !errors.As(err, &damaged) {
				t.Fatalf("error = %v, want a DamagedError", err)
			}
			if !strings.HasPrefix(err.Error(), "the book is damaged: ") || damaged.Unwrap() == nil {
				t.Errorf("error text %q, wrapped %v", err, damaged.Unwrap())
			}
			if info.Title != tt.wantTitle {
				t.Errorf("title = %q, want %q", info.Title, tt.wantTitle)
			}
			if text := strings.Join(lines, "\n"); !strings.Contains(text, tt.wantText) {
				t.Errorf("lines %q do not contain %q", text, tt.wantText)
			}
		})
	}

	// Well-formed, but not a book: nothing is found, and that is not an error.
	notBooks := map[string]string{
		"empty file": "",
		"plain text": "Just some notes.\nNot a book.\n",
		"other XML":  "<html><body><p>Not a book</p></body></html>",
	}
	for name, content := range notBooks {
		t.Run(name, func(t *testing.T) {
			info, lines, err := ParseBook(writeFile(t, "other.fb2", []byte(content)), true)
			if err != nil || info != (BookInfo{}) || len(lines) != 0 {
				t.Errorf("info %+v, %d lines, error %v; want nothing and no error", info, len(lines), err)
			}
		})
	}
}

func TestFormatBook(t *testing.T) {
	_, parsed, err := ParseBook(writeFile(t, "book.fb2", []byte(book)), true)
	if err != nil {
		t.Fatal(err)
	}

	for _, justify := range []bool{false, true} {
		for _, width := range []int{MinWidth, 30, 60, 100} {
			lines, err := FormatBook(parsed, width, justify)
			if err != nil {
				t.Fatalf("width %d: %v", width, err)
			}
			if len(lines) == 0 {
				t.Fatalf("width %d: no lines", width)
			}
			for i, line := range lines {
				if strings.Contains(line, "{{") {
					t.Errorf("width %d justify %v: line %d keeps a tag: %q", width, justify, i, line)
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

	format := func(width int, justify bool, lines ...string) []string {
		t.Helper()
		out, err := FormatBook(lines, width, justify)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	// A title that fits is centred.
	if got := format(21, false, "{{title}}Title"); len(got) != 1 || got[0] != "        Title        " {
		t.Errorf("centred title = %q", got)
	}

	// An epigraph is pushed to the right edge.
	got := format(20, false, "{{epi}}Epigraph")
	if len(got) != 1 || strings.TrimLeft(got[0], " ") != "Epigraph" || utf8.RuneCountInString(got[0]) != 20 {
		t.Errorf("epigraph = %q, want it right-aligned in 20 characters", got)
	}

	// A section starts with an empty line; a paragraph is indented.
	if got := format(40, false, "{{section}}", "A paragraph."); len(got) != 2 || got[0] != "" || got[1] != "  A paragraph." {
		t.Errorf("section and paragraph = %q", got)
	}

	// Justified text fills the width on every line of a paragraph but the last.
	got = format(40, true, strings.Repeat("word ", 30))
	for i, line := range got[:len(got)-1] {
		if n := utf8.RuneCountInString(line); n != 40 {
			t.Errorf("justified line %d has %d characters, want 40: %q", i, n, line)
		}
	}

	if got := format(40, false); len(got) != 0 {
		t.Errorf("no input gives %d lines", len(got))
	}
}

func TestFormatBookWidth(t *testing.T) {
	lines := []string{"some text to format"}

	for _, width := range []int{MinWidth - 1, 1, 0, -5} {
		if got, err := FormatBook(lines, width, false); !errors.Is(err, ErrTooNarrow) || got != nil {
			t.Errorf("width %d: lines %q, error %v; want ErrTooNarrow", width, got, err)
		}
	}
	// The limit does not depend on the text.
	if _, err := FormatBook(nil, MinWidth-1, false); !errors.Is(err, ErrTooNarrow) {
		t.Errorf("no text, width %d: error %v, want ErrTooNarrow", MinWidth-1, err)
	}
	if _, err := FormatBook(lines, MinWidth, false); err != nil {
		t.Errorf("width %d: %v", MinWidth, err)
	}

	// An epigraph too long for one line is formatted in two thirds of the
	// width. That used to fail for every width below 30.
	long := "{{epi}}" + strings.Repeat("epigraph ", 12)
	for width := MinWidth; width < 32; width++ {
		got, err := FormatBook([]string{long}, width, false)
		if err != nil || len(got) < 2 {
			t.Errorf("long epigraph at width %d: %d lines, error %v", width, len(got), err)
		}
	}
}

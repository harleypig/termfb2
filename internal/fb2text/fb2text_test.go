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

// The tests write a line as one string, for the sake of reading them:
// "{{section}}" is the start of a section and "" an empty line; "{{title}}",
// "{{epi}}" or "{{epiauth}}" before the text make it a line of a title, of an
// epigraph or the author of one; "{{emon}}" and "{{emoff}}" are around
// emphasised text. This is the form the parsers once handed their lines to
// the formatter in (#89). A test about text that holds such brackets itself
// writes its lines as they are, as Line values.
func ln(s string) Line {
	switch s {
	case "":
		return Line{Kind: EmptyLine}
	case "{{section}}":
		return Line{Kind: SectionStart}
	}

	var line Line
	for prefix, kind := range map[string]LineKind{"{{title}}": Title, "{{epi}}": Epigraph, "{{epiauth}}": EpigraphAuthor} {
		if rest, ok := strings.CutPrefix(s, prefix); ok {
			line.Kind, s = kind, rest
			break
		}
	}
	for {
		before, rest, ok := strings.Cut(s, "{{emon}}")
		line.Text += before
		if !ok {
			return line
		}
		inside, after, _ := strings.Cut(rest, "{{emoff}}")
		if inside != "" {
			line.Emphasis = append(line.Emphasis, Span{Start: len(line.Text), End: len(line.Text) + len(inside)})
		}
		line.Text += inside
		s = after
	}
}

func lns(ss ...string) []Line {
	lines := make([]Line, 0, len(ss))
	for _, s := range ss {
		lines = append(lines, ln(s))
	}
	return lines
}

// show prints lines one below the other, as the golden files do.
func show(lines []Line) string {
	var out strings.Builder
	for _, line := range lines {
		out.WriteString(line.String() + "\n")
	}
	return out.String()
}

// checkParsed compares lines with the lines that are expected, which are
// written as ln reads them.
func checkParsed(t *testing.T, got []Line, want ...string) {
	t.Helper()
	sameLines(t, got, lns(want...))
}

func sameLines(t *testing.T, got, want []Line) {
	t.Helper()
	if show(got) != show(want) {
		t.Errorf("lines:\n%swant:\n%s", show(got), show(want))
	}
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

	// Every body is read: the notes follow the book as ordinary paragraphs.
	checkParsed(t, lines,
		"{{section}}", "{{title}}Chapter One", "{{epi}}Short epigraph.", "{{epiauth}}Somebody",
		"The quick brown fox jumps over the lazy dog and keeps running until this paragraph needs wrapping.",
		"With {{emon}}emphasis{{emoff}} and {{emon}}strong{{emoff}} words.", "", "Last paragraph of the first body.",
		"{{section}}", "A footnote in the second body.")

	// Without the body only the description is read.
	info, lines, err = ParseBook(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if info != bookInfo || len(lines) != 0 {
		t.Errorf("parseBody=false: info %+v and %d lines, want the description and no lines", info, len(lines))
	}
}

// parseBody parses a book whose only body holds the given XML.
func parseBody(t *testing.T, body string) []Line {
	t.Helper()
	const head = `<?xml version="1.0" encoding="UTF-8"?>
<FictionBook xmlns:l="http://www.w3.org/1999/xlink"><description><title-info>` +
		`<book-title>Inline</book-title></title-info></description><body>`

	_, lines, err := ParseBook(writeFile(t, "book.fb2", []byte(head+body+`</body></FictionBook>`)), true)
	if err != nil {
		t.Fatalf("%s: %v", body, err)
	}
	return lines
}

func checkLines(t *testing.T, body string, want ...string) {
	t.Helper()
	got := parseBody(t, body)
	if show(got) != show(lns(want...)) {
		t.Errorf("%s\nlines:\n%swant:\n%s", body, show(got), show(lns(want...)))
	}
}

// A tag inside a line of text does not break the paragraph it is in: the
// text before it stays, its own text is in its place, the text after it
// follows (#61).
func TestParseBookInlineTags(t *testing.T) {
	for _, tag := range []string{"a", "sub", "sup", "strikethrough", "code", "style"} {
		open, end := "<"+tag+">", "</"+tag+">"
		if tag == "a" {
			open = `<a l:href="#n1" type="note">`
		}
		in := open + "[1]" + end

		checkLines(t, "<section><p>"+in+" at the start.</p></section>", "{{section}}", "[1] at the start.")
		checkLines(t, "<section><p>Before"+in+" and after.</p></section>", "{{section}}", "Before[1] and after.")
		checkLines(t, "<section><p>At the end"+in+"</p></section>", "{{section}}", "At the end[1]")
		checkLines(t, "<section><p>"+in+"</p></section>", "{{section}}", "[1]")
		checkLines(t, "<section><p>One"+in+", two"+in+" and the rest.</p><p>Next.</p></section>",
			"{{section}}", "One[1], two[1] and the rest.", "Next.")
		checkLines(t, "<section><p>In <emphasis>emphasis"+in+" here</emphasis> and after.</p></section>",
			"{{section}}", "In {{emon}}emphasis[1] here{{emoff}} and after.")
		checkLines(t, "<section><p>Around "+open+"some <strong>strong</strong> words"+end+" and after.</p></section>",
			"{{section}}", "Around some {{emon}}strong{{emoff}} words and after.")

		// in the other blocks of text
		checkLines(t, "<title><p>A title"+in+"</p><p>"+in+" second line</p></title>",
			"{{title}}A title[1]", "{{title}}[1] second line")
		checkLines(t, "<epigraph><p>An epigraph"+in+" goes on.</p><text-author>Author"+in+"</text-author></epigraph>",
			"{{epi}}An epigraph[1] goes on.", "{{epiauth}}Author[1]")
		checkLines(t, "<section><subtitle>Sub"+in+" title</subtitle><poem><stanza><v>Verse"+in+",</v><v>verse.</v></stanza></poem>"+
			"<cite><p>Cite"+in+".</p><text-author>Who"+in+"</text-author></cite></section>",
			"{{section}}", "Sub[1] title", "Verse[1],", "verse.", "Cite[1].", "Who[1]")
	}
}

// An image has no text: inside a paragraph it leaves no trace, and between
// paragraphs it is skipped as before.
func TestParseBookImage(t *testing.T) {
	const image = `<image l:href="#picture.png"/>`

	checkLines(t, "<section><p>"+image+"At the start.</p></section>", "{{section}}", "At the start.")
	checkLines(t, "<section><p>Before"+image+", and after.</p></section>", "{{section}}", "Before, and after.")
	checkLines(t, "<section><p>Before "+image+" and after.</p></section>", "{{section}}", "Before and after.")
	checkLines(t, "<section><p>At the end."+image+"</p></section>", "{{section}}", "At the end.")
	checkLines(t, "<section><p>"+image+"</p></section>", "{{section}}")
	checkLines(t, "<section><p>One.</p>"+image+"<p>Two.</p></section>", "{{section}}", "One.", "Two.")
	checkLines(t, image+"<section>"+image+"<title><p>Title</p></title>"+image+"<p>Text.</p>"+image+"</section>",
		"{{section}}", "{{title}}Title", "Text.")
}

// White space that is all there is between two tags inside a line is one
// space (#76): it used to be dropped, and the words on its two sides ran
// together. At the beginning and at the end of a line, and between
// paragraphs, it is nothing.
func TestParseBookSpaceBetweenTags(t *testing.T) {
	p := func(content string) string { return "<section><p>" + content + "</p></section>" }
	const note1, note2 = `<a l:href="#n1" type="note">[1]</a>`, `<a l:href="#n2" type="note">[2]</a>`

	checkLines(t, p("<emphasis>a</emphasis> <strong>b</strong>"), "{{section}}", "{{emon}}a{{emoff}} {{emon}}b{{emoff}}")
	checkLines(t, p(note1+" "+note2), "{{section}}", "[1] [2]")
	checkLines(t, p("See"+note1+" "+note2+" and <emphasis>more</emphasis> <strong>words</strong> here."),
		"{{section}}", "See[1] [2] and {{emon}}more{{emoff}} {{emon}}words{{emoff}} here.")
	for _, tag := range []string{"a", "sub", "sup", "strikethrough", "code", "style", "emphasis", "strong"} {
		open, end := "<"+tag+">", "</"+tag+">"
		got := parseBody(t, p(open+"a"+end+" "+open+"b"+end+" <sub>c</sub> "+open+"d"+end))
		if len(got) != 2 || got[1].Text != "a b c d" {
			t.Errorf("%s: lines:\n%swant the text |a b c d|", tag, show(got))
		}
	}

	// any white space, and any amount of it, is one space
	checkLines(t, p("<sub>a</sub>\n<sup>b</sup>   <sub>c</sub>\r\n      <sup>d</sup>"), "{{section}}", "a b c d")
	// and none where the text has a space of its own
	checkLines(t, p("<sub>a </sub> <sup>b</sup>"), "{{section}}", "a b")
	checkLines(t, p("<sub>a</sub> <sup> b</sup>"), "{{section}}", "a b")
	checkLines(t, p("a <sub> </sub> <sup> </sup> b"), "{{section}}", "a b")

	// nothing at the beginning and at the end of a line
	checkLines(t, p(" <emphasis>a</emphasis> "), "{{section}}", "{{emon}}a{{emoff}}")
	checkLines(t, p("\n  <sub>a</sub> <sup>b</sup>\n"), "{{section}}", "a b")
	checkLines(t, p("<sub>a</sub> <sup> </sup> <code></code> "), "{{section}}", "a")
	checkLines(t, p(" <sub> </sub> "), "{{section}}")

	// inside emphasis, and at its borders: emphasis does not end with the
	// space, and does not begin with one that stands before it
	checkLines(t, p("<emphasis><sub>a</sub> <sup>b</sup></emphasis> c"), "{{section}}", "{{emon}}a b{{emoff}} c")
	checkLines(t, p("x<emphasis><sub>a</sub> </emphasis><sup>b</sup>"), "{{section}}", "x{{emon}}a{{emoff}} b")
	checkLines(t, p("<sub>a</sub> <emphasis><sup>b</sup></emphasis>"), "{{section}}", "a {{emon}}b{{emoff}}")
	checkLines(t, p("<sub>a</sub><emphasis> </emphasis><sup>b</sup>"), "{{section}}", "a b")
	checkLines(t, p("<sub>a</sub> <emphasis> </emphasis>"), "{{section}}", "a")

	// around an image, which leaves nothing itself
	const image = `<image l:href="#picture.png"/>`
	checkLines(t, p("<emphasis>a</emphasis> "+image+" <strong>b</strong>"), "{{section}}", "{{emon}}a{{emoff}} {{emon}}b{{emoff}}")
	checkLines(t, p(image+" <emphasis>a</emphasis> "+image), "{{section}}", "{{emon}}a{{emoff}}")

	// in the other kinds of lines
	checkLines(t, "<title><p><emphasis>A</emphasis> <strong>title</strong></p></title>"+
		"<epigraph><p><sub>An</sub> <sup>epigraph</sup></p><text-author><emphasis>Its</emphasis> <strong>author</strong></text-author></epigraph>"+
		"<section><subtitle><sub>A</sub> <sup>subtitle</sup></subtitle><poem><stanza><v><sub>A</sub> <sup>verse</sup></v></stanza></poem></section>",
		"{{title}}{{emon}}A{{emoff}} {{emon}}title{{emoff}}", "{{epi}}An epigraph", "{{epiauth}}{{emon}}Its{{emoff}} {{emon}}author{{emoff}}",
		"{{section}}", "A subtitle", "A verse")

	// White space between paragraphs and the other blocks is nothing, as
	// before.
	checkLines(t, "\n <title> <p>A</p> <p>B</p> </title> <epigraph> <p>C</p> <text-author>D</text-author> </epigraph>\n"+
		" <section> <p>a</p> \n <p>b</p>\n <empty-line/> <poem> <stanza> <v>c</v> <v>d</v> </stanza> </poem> <cite> <p>e</p> </cite> </section> ",
		"{{title}}A", "{{title}}B", "{{epi}}C", "{{epiauth}}D", "{{section}}", "a", "b", "", "c", "d", "e")

	// One space where emphasis begins or ends between two spaces. There
	// were two as long as a mark of the emphasis stood between them (#89).
	checkLines(t, p("a <emphasis> b </emphasis> c"), "{{section}}", "a {{emon}}b {{emoff}}c")
	checkLines(t, p("a <strong> <emphasis> b</emphasis></strong>"), "{{section}}", "a {{emon}}b{{emoff}}")
}

// In the description as well.
func TestParseBookSpaceBetweenTagsInDescription(t *testing.T) {
	const doc = `<?xml version="1.0" encoding="UTF-8"?>
<FictionBook><description><title-info>
  <genre> <sub>s</sub><sup>f</sup> </genre>
  <author> <first-name><emphasis>Mary</emphasis> <strong>Jane</strong> </first-name> <last-name>Doe</last-name> </author>
  <book-title><emphasis>A</emphasis> <strong>Sample</strong> <sub>Book</sub></book-title>
  <lang>en</lang>
</title-info></description><body><section><p>Text.</p></section></body></FictionBook>`

	info, lines, err := ParseBook(writeFile(t, "book.fb2", []byte(doc)), true)
	if err != nil {
		t.Fatal(err)
	}
	if want := (BookInfo{FirstName: "Mary Jane", LastName: "Doe", Title: "A Sample Book", Language: "en", Genre: "sf"}); info != want {
		t.Errorf("info = %+v, want %+v", info, want)
	}
	checkParsed(t, lines, "{{section}}", "Text.")
}

// The tags that make a paragraph of their own still do.
func TestParseBookBlocks(t *testing.T) {
	checkLines(t, `<title><p>Book</p><p>Title</p></title>
<epigraph><p>Epigraph.</p><text-author>Author</text-author></epigraph>
<section>
  <title><p>Chapter</p></title>
  <p>One.</p>
  <empty-line/>
  <p>Two <emphasis>and</emphasis> a half.</p>
  <subtitle>* * *</subtitle>
  <poem><title><p>Poem</p></title><stanza><v>Verse one,</v><v>verse two.</v></stanza><text-author>Poet</text-author></poem>
  <cite><p>Cite.</p><subtitle>Sub</subtitle><text-author>Somebody</text-author></cite>
  <table><tr><th>Head</th><td>Cell</td></tr></table>
  <section><p>Inner.</p></section>
</section>`,
		"{{title}}Book", "{{title}}Title",
		"{{epi}}Epigraph.", "{{epiauth}}Author",
		"{{section}}", "{{title}}Chapter",
		"One.", "", "Two {{emon}}and{{emoff}} a half.", "* * *",
		"{{title}}Poem", "Verse one,", "verse two.", "Poet",
		"Cite.", "Sub", "Somebody",
		"Head", "Cell",
		"{{section}}", "Inner.")
}

// Inline tags in the description do not spoil its fields or leak into the
// text.
func TestParseBookInlineInDescription(t *testing.T) {
	const withLinks = `<?xml version="1.0" encoding="UTF-8"?>
<FictionBook xmlns:l="http://www.w3.org/1999/xlink">
  <description>
    <title-info>
      <genre>sf</genre>
      <author><first-name>Jane</first-name><last-name>Doe</last-name></author>
      <book-title>Sample Book</book-title>
      <annotation><p>See <a l:href="http://example.com/">the site</a> and x<sup>2</sup></p></annotation>
      <coverpage><image l:href="#cover.png"/></coverpage>
      <lang>en</lang>
      <sequence name="Samples" number="3"/>
    </title-info>
    <document-info><history><p>Made <code>by hand</code></p></history></document-info>
  </description>
  <body><section><p>Text.</p></section></body>
  <binary id="cover.png" content-type="image/png">iVBORw0KGgo=</binary>
</FictionBook>
`
	info, lines, err := ParseBook(writeFile(t, "book.fb2", []byte(withLinks)), true)
	if err != nil {
		t.Fatal(err)
	}
	if info != bookInfo {
		t.Errorf("info = %+v, want %+v", info, bookInfo)
	}
	checkParsed(t, lines, "{{section}}", "Text.")
}

func TestParseBookPacked(t *testing.T) {
	_, plain, err := ParseBook(writeFile(t, "book.fb2", []byte(book)), true)
	if err != nil {
		t.Fatal(err)
	}
	want := show(plain)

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
			if got := show(lines); got != want {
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
	if info.Title != "Привет" {
		t.Errorf("title %q, want it decoded", info.Title)
	}
	checkParsed(t, lines, "{{section}}", "Привет")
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
			if text := show(lines); !strings.Contains(text, tt.wantText) {
				t.Errorf("lines do not contain %q:\n%s", tt.wantText, text)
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
		out, err := FormatBook(lns(lines...), width, justify)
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
	lines := lns("some text to format")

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
	long := lns("{{epi}}" + strings.Repeat("epigraph ", 12))
	for width := MinWidth; width < 32; width++ {
		got, err := FormatBook(long, width, false)
		if err != nil || len(got) < 2 {
			t.Errorf("long epigraph at width %d: %d lines, error %v", width, len(got), err)
		}
	}
}

package epub

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/fb2text"

	"github.com/harleypig/termreader/internal/testsupport"
)

// The books of the tests are built here, in the code: what is in a test book
// is then to be read next to what is expected of it.

// entry is a file of an archive.
type entry struct {
	name, content string
}

// zipOf returns a zip archive with the given files, in the given order.
func zipOf(t testing.TB, entries ...entry) []byte {
	t.Helper()
	return testsupport.Zip(t, pairs(entries)...)
}

// pairs returns the names and contents of entries in turn, as testsupport
// takes them.
func pairs(entries []entry) []string {
	var files []string
	for _, e := range entries {
		files = append(files, e.name, e.content)
	}
	return files
}

const mimetype = "application/epub+zip"

// containerFor returns a container.xml that names the package file.
func containerFor(opfPath string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="` + opfPath + `" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`
}

// packageOf returns an EPUB 2 package file with the given metadata, whose
// manifest and spine are the given documents: file names relative to the
// package file.
func packageOf(metadata string, docs ...string) string {
	var manifest, spine strings.Builder
	for i, doc := range docs {
		fmt.Fprintf(&manifest, `    <item id="doc%d" href="%s" media-type="application/xhtml+xml"/>`+"\n", i, doc)
		fmt.Fprintf(&spine, `    <itemref idref="doc%d"/>`+"\n", i)
	}
	return `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0" unique-identifier="id">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:opf="http://www.idpf.org/2007/opf">
` + metadata + `
  </metadata>
  <manifest>
` + manifest.String() + `  </manifest>
  <spine>
` + spine.String() + `  </spine>
</package>`
}

// page returns an XHTML document with the given content of its body.
func page(body string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.1//EN" "http://www.w3.org/TR/xhtml11/DTD/xhtml11.dtd">
<html xmlns="http://www.w3.org/1999/xhtml">
<head><title>A page</title><link rel="stylesheet" href="style.css"/></head>
<body>
` + body + `
</body>
</html>`
}

// epubOf returns an EPUB of the usual layout: the package file is
// OEBPS/content.opf and the other files are in OEBPS.
func epubOf(t testing.TB, opf string, files ...entry) []byte {
	t.Helper()
	entries := []entry{
		{"mimetype", mimetype},
		{"META-INF/container.xml", containerFor("OEBPS/content.opf")},
		{"OEBPS/content.opf", opf},
	}
	for _, f := range files {
		entries = append(entries, entry{"OEBPS/" + f.name, f.content})
	}
	return zipOf(t, entries...)
}

const plainMetadata = `    <dc:title>A Book</dc:title>
    <dc:creator>Jane Doe</dc:creator>
    <dc:language>en</dc:language>`

// bookOf returns an EPUB whose documents have the given bodies.
func bookOf(t testing.TB, bodies ...string) []byte {
	t.Helper()
	var names []string
	var files []entry
	for i, body := range bodies {
		name := fmt.Sprintf("ch%d.xhtml", i+1)
		names = append(names, name)
		files = append(files, entry{name, page(body)})
	}
	return epubOf(t, packageOf(plainMetadata, names...), files...)
}

func parse(data []byte) (fb2text.BookInfo, []fb2text.Line, error) {
	return Parse(bytes.NewReader(data), int64(len(data)), true)
}

// mustParse parses a book that has nothing wrong with it.
func mustParse(t *testing.T, data []byte) (fb2text.BookInfo, []fb2text.Line) {
	t.Helper()
	info, lines, err := parse(data)
	if err != nil {
		t.Fatalf("error = %v, want none", err)
	}
	return info, lines
}

// The tests write a line as one string, for the sake of reading them:
// "{{section}}" is the start of a section and "" an empty line; "{{title}}",
// "{{epi}}" or "{{epiauth}}" before the text make it a line of a title, of an
// epigraph or the author of one; "{{emon}}" and "{{emoff}}" are around
// emphasised text. This is the form the parsers once handed their lines to
// the formatter in (#89). A test about text that holds such brackets itself
// writes its lines as they are, as fb2text.Line values.
func ln(s string) fb2text.Line {
	switch s {
	case "":
		return fb2text.Line{Kind: fb2text.EmptyLine}
	case "{{section}}":
		return fb2text.Line{Kind: fb2text.SectionStart}
	}

	var line fb2text.Line
	for prefix, kind := range map[string]fb2text.LineKind{
		"{{title}}": fb2text.Title, "{{epi}}": fb2text.Epigraph, "{{epiauth}}": fb2text.EpigraphAuthor,
	} {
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
			line.Emphasis = append(line.Emphasis, fb2text.Span{Start: len(line.Text), End: len(line.Text) + len(inside)})
		}
		line.Text += inside
		s = after
	}
}

func lns(ss ...string) []fb2text.Line {
	lines := make([]fb2text.Line, 0, len(ss))
	for _, s := range ss {
		lines = append(lines, ln(s))
	}
	return lines
}

// show prints lines one below the other, as the golden files do.
func show(lines []fb2text.Line) string {
	var out strings.Builder
	for _, line := range lines {
		out.WriteString(line.String() + "\n")
	}
	return out.String()
}

// showText prints formatted text, as the golden files do.
func showText(lines []string) string {
	var out strings.Builder
	for _, line := range lines {
		out.WriteString("|" + line + "|\n")
	}
	return out.String()
}

// checkLines compares lines with the lines that are expected, which are
// written as ln reads them.
func checkLines(t *testing.T, got []fb2text.Line, want ...string) {
	t.Helper()
	sameLines(t, got, lns(want...))
}

func sameLines(t *testing.T, got, want []fb2text.Line) {
	t.Helper()
	if show(got) != show(want) {
		t.Errorf("lines:\n%swant:\n%s", show(got), show(want))
	}
}

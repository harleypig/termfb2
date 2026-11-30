package epub

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/harleypig/termfb2/internal/fb2text"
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
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		w, err := zw.Create(e.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(e.content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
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

func parse(data []byte) (fb2text.BookInfo, []string, error) {
	return Parse(bytes.NewReader(data), int64(len(data)), true)
}

// mustParse parses a book that has nothing wrong with it.
func mustParse(t *testing.T, data []byte) (fb2text.BookInfo, []string) {
	t.Helper()
	info, lines, err := parse(data)
	if err != nil {
		t.Fatalf("error = %v, want none", err)
	}
	return info, lines
}

// show prints lines one below the other, as the golden files do.
func show(lines []string) string {
	var out strings.Builder
	for _, line := range lines {
		out.WriteString("|" + line + "|\n")
	}
	return out.String()
}

func checkLines(t *testing.T, got []string, want ...string) {
	t.Helper()
	if show(got) != show(want) {
		t.Errorf("lines:\n%swant:\n%s", show(got), show(want))
	}
}

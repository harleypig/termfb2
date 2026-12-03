package epub

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/harleypig/termreader/internal/fb2text"

	"github.com/harleypig/termreader/internal/testsupport"
)

var plainInfo = fb2text.BookInfo{FirstName: "Jane", LastName: "Doe", Title: "A Book", Language: "en"}

func TestParseEPUB2(t *testing.T) {
	book := testsupport.OEBPS(t, `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0" unique-identifier="BookId">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:opf="http://www.idpf.org/2007/opf">
    <dc:identifier id="BookId" opf:scheme="UUID">urn:uuid:0</dc:identifier>
    <dc:title>An Old Book</dc:title>
    <dc:creator opf:role="aut" opf:file-as="Doe, Jane">Jane Doe</dc:creator>
    <dc:language>en</dc:language>
    <dc:subject>Fiction</dc:subject>
    <meta name="calibre:series" content="Old Books"/>
    <meta name="cover" content="cover-image"/>
  </metadata>
  <manifest>
    <item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>
    <item id="cover-image" href="images/cover.jpg" media-type="image/jpeg"/>
    <item id="css" href="style.css" media-type="text/css"/>
    <item id="cover" href="cover.xhtml" media-type="application/xhtml+xml"/>
    <item id="ch1" href="text/ch1.xhtml" media-type="application/xhtml+xml"/>
    <item id="ch2" href="text/ch2.xhtml" media-type="application/xhtml+xml"/>
    <item id="notes" href="text/notes.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine toc="ncx">
    <itemref idref="cover"/>
    <itemref idref="ch1"/>
    <itemref idref="ch2"/>
    <itemref idref="notes" linear="no"/>
  </spine>
  <guide>
    <reference type="cover" title="Cover" href="cover.xhtml"/>
  </guide>
</package>`,
		testsupport.Text("toc.ncx", `<ncx><navMap><navPoint><navLabel><text>Not read</text></navLabel></navPoint></navMap></ncx>`),
		testsupport.Text("images/cover.jpg", "\xff\xd8\xff not a picture"),
		testsupport.Text("style.css", "p { margin: 0 }"),
		testsupport.Text("cover.xhtml", testsupport.XHTML("", `<div><img src="images/cover.jpg" alt="Cover"/></div>`)),
		testsupport.Text("text/ch1.xhtml", testsupport.XHTML("", `<h1>Chapter One</h1><p>The first <i>paragraph</i>.</p><p>The second.</p>`)),
		testsupport.Text("text/ch2.xhtml", testsupport.XHTML("", `<h1>Chapter Two</h1><p>The last one.<a href="notes.xhtml#n1">[1]</a></p>`)),
		testsupport.Text("text/notes.xhtml", testsupport.XHTML("", `<p id="n1">A note that is not in the reading order.</p>`)),
		testsupport.Text("text/unused.xhtml", testsupport.XHTML("", `<p>Not in the manifest.</p>`)),
	)

	info, lines := mustParse(t, book)
	want := fb2text.BookInfo{FirstName: "Jane", LastName: "Doe", Title: "An Old Book", Sequence: "Old Books", Language: "en", Genre: "Fiction"}
	if info != want {
		t.Errorf("info = %+v\nwant   %+v", info, want)
	}
	checkLines(t, lines,
		"{{section}}", "{{title}}Chapter One", "The first {{emon}}paragraph{{emoff}}.", "The second.",
		"{{section}}", "{{title}}Chapter Two", "The last one.[1]")

	// The description alone.
	info, lines, err := Parse(bytes.NewReader(book), int64(len(book)), false)
	if err != nil || info != want || len(lines) != 0 {
		t.Errorf("without the text: info = %+v, lines = %q, error = %v", info, lines, err)
	}
}

func TestParseEPUB3(t *testing.T) {
	book := testsupport.ZipFiles(t, []testsupport.File{
		testsupport.Text("mimetype", mimetype),
		testsupport.Text("META-INF/container.xml", testsupport.Container("EPUB/package.opf")),
		testsupport.Text("EPUB/package.opf", `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="uid" xml:lang="en">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="uid">urn:uuid:3</dc:identifier>
    <dc:title id="title">A New Book</dc:title>
    <meta refines="#title" property="title-type">main</meta>
    <dc:creator id="creator">Ursula K. Le Guin</dc:creator>
    <meta refines="#creator" property="file-as">Le Guin, Ursula K.</meta>
    <meta refines="#creator" property="role" scheme="marc:relators">aut</meta>
    <dc:language>en-US</dc:language>
    <dc:subject>Fantasy</dc:subject>
    <meta property="belongs-to-collection" id="series">New Books</meta>
    <meta refines="#series" property="collection-type">series</meta>
    <meta property="dcterms:modified">2024-01-01T00:00:00Z</meta>
  </metadata>
  <manifest>
    <item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>
    <item id="cover" href="cover.xhtml" media-type="application/xhtml+xml" properties="svg"/>
    <item id="c1" href="xhtml/c1.xhtml" media-type="application/xhtml+xml"/>
    <item id="img" href="img/cover.svg" media-type="image/svg+xml" properties="cover-image"/>
  </manifest>
  <spine>
    <itemref idref="cover"/>
    <itemref idref="nav"/>
    <itemref idref="c1"/>
    <itemref idref="img"/>
  </spine>
</package>`),
		testsupport.Text("EPUB/cover.xhtml", `<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml"><head><meta charset="utf-8"/><title>Cover</title></head>
<body><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"><title>Cover</title><image href="img/cover.svg"/></svg></body></html>`),
		testsupport.Text("EPUB/nav.xhtml", `<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"><head><title>Contents</title></head>
<body>
<nav epub:type="toc" id="toc"><h1>Contents</h1><ol><li><a href="xhtml/c1.xhtml">The Only Chapter</a></li></ol></nav>
<nav epub:type="page-list"><ol><li><a href="xhtml/c1.xhtml#p1">1</a></li></ol></nav>
<nav epub:type="landmarks" hidden=""><ol><li><a epub:type="bodymatter" href="xhtml/c1.xhtml">Start</a></li></ol></nav>
</body></html>`),
		testsupport.Text("EPUB/xhtml/c1.xhtml", `<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"><head><title>One</title></head>
<body><section epub:type="chapter"><h1>The Only Chapter</h1>
<blockquote epub:type="epigraph"><p>Words.</p><footer>Somebody</footer></blockquote>
<p>Text<span epub:type="pagebreak" id="p1" title="1"/> with a note<a epub:type="noteref" href="#n1">1</a>.</p>
<aside epub:type="footnote" id="n1"><p>The note.</p></aside>
</section></body></html>`),
		testsupport.Text("EPUB/img/cover.svg", `<svg xmlns="http://www.w3.org/2000/svg"><text>Not text of the book</text></svg>`),
	})

	info, lines := mustParse(t, book)
	want := fb2text.BookInfo{FirstName: "Ursula K.", LastName: "Le Guin", Title: "A New Book", Sequence: "New Books", Language: "en-US", Genre: "Fantasy"}
	if info != want {
		t.Errorf("info = %+v\nwant   %+v", info, want)
	}
	checkLines(t, lines,
		"{{section}}", "{{title}}Contents", "1. The Only Chapter",
		"{{section}}", "{{title}}The Only Chapter", "{{epi}}Words.", "{{epiauth}}Somebody",
		"Text with a note1.", "The note.")
}

// The reading order: what is skipped and what is read all the same.
func TestSpine(t *testing.T) {
	files := []testsupport.File{
		testsupport.Text("a.xhtml", testsupport.XHTML("", "<p>a</p>")),
		testsupport.Text("b.xhtml", testsupport.XHTML("", "<p>b</p>")),
		testsupport.Text("c.xhtml", testsupport.XHTML("", "<p>c</p>")),
		testsupport.Text("pic.png", "<p>a picture, whatever is in it</p>"),
	}
	manifest := `<manifest>
		<item id="a" href="a.xhtml" media-type="application/xhtml+xml"/>
		<item id="b" href="b.xhtml" media-type=" Text/HTML "/>
		<item id="c" href="c.xhtml"/>
		<item id="pic" href="pic.png" media-type="image/png"/>
	</manifest>`

	tests := []struct {
		name  string
		spine string
		want  []string
	}{
		{"in the order of the spine", `<itemref idref="c"/><itemref idref="a"/><itemref idref="b"/>`,
			[]string{"{{section}}", "c", "{{section}}", "a", "{{section}}", "b"}},
		{"not linear", `<itemref idref="a" linear="no"/><itemref idref="b" linear="yes"/><itemref idref="c" linear="NO"/>`,
			[]string{"{{section}}", "b"}},
		{"nothing is linear", `<itemref idref="a" linear="no"/><itemref idref="c" linear="no"/>`,
			[]string{"{{section}}", "a", "{{section}}", "c"}},
		{"named twice", `<itemref idref="a"/><itemref idref="b"/><itemref idref="a"/><itemref idref="a"/>`,
			[]string{"{{section}}", "a", "{{section}}", "b"}},
		{"not in the manifest", `<itemref idref="zzz"/><itemref idref="a"/><itemref/>`, []string{"{{section}}", "a"}},
		{"pictures", `<itemref idref="pic"/><itemref idref="a"/>`, []string{"{{section}}", "a"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opf := `<package><metadata/>` + manifest + `<spine>` + tt.spine + `</spine></package>`
			_, lines := mustParse(t, testsupport.OEBPS(t, opf, files...))
			checkLines(t, lines, tt.want...)
		})
	}

	for name, spine := range map[string]string{
		"no spine":       ``,
		"empty spine":    `<spine/>`,
		"only pictures":  `<spine><itemref idref="pic"/></spine>`,
		"only strangers": `<spine><itemref idref="zzz"/><itemref idref="pic" linear="no"/></spine>`,
	} {
		t.Run(name, func(t *testing.T) {
			opf := `<package><metadata><dc:title>T</dc:title></metadata>` + manifest + spine + `</package>`
			info, lines, err := parse(testsupport.OEBPS(t, opf, files...))
			if !errors.Is(err, ErrNoSpine) || len(lines) != 0 || info.Title != "T" {
				t.Errorf("info = %+v, lines = %q, error = %v; want the title, no lines and ErrNoSpine", info, lines, err)
			}
		})
	}
}

// A document without text leaves nothing, not even a section.
func TestDocumentsWithoutText(t *testing.T) {
	_, lines := mustParse(t, testsupport.Bodies(t, plainMetadata,
		`<div class="cover"><img src="cover.jpg" alt="The cover"/></div>`,
		`<p>First.</p>`,
		``,
		`<p>&nbsp;</p><hr/><br/>`,
		`<p>Second.</p>`,
	))
	checkLines(t, lines, "{{section}}", "First.", "{{section}}", "Second.")

	// A book of such documents only has no text, and that is no error here.
	info, lines, err := parse(testsupport.Bodies(t, plainMetadata, `<img src="a.png"/>`, ``))
	if err != nil || len(lines) != 0 || info != plainInfo {
		t.Errorf("info = %+v, lines = %q, error = %v; want the description, no lines, no error", info, lines, err)
	}
}

// How files are named in books that were not made with care.
func TestFileNames(t *testing.T) {
	doc := testsupport.XHTML("", "<p>Found.</p>")
	found := []string{"{{section}}", "Found."}

	// opf is the name of the package file in the archive; fullPath is what
	// container.xml calls it; href is what the manifest calls the document
	// that is in the archive as file.
	tests := []struct {
		name                      string
		opf, fullPath, href, file string
	}{
		{"usual", "OEBPS/content.opf", "OEBPS/content.opf", "ch1.xhtml", "OEBPS/ch1.xhtml"},
		{"package file at the root", "book.opf", "book.opf", "text/ch1.xhtml", "text/ch1.xhtml"},
		{"deep", "a/b/c/book.opf", "a/b/c/book.opf", "d/e/ch1.xhtml", "a/b/c/d/e/ch1.xhtml"},
		{"up and down", "OPS/pkg/book.opf", "OPS/pkg/book.opf", "../text/./x/../ch1.xhtml", "OPS/text/ch1.xhtml"},
		{"above the root", "book.opf", "book.opf", "../../ch1.xhtml", "ch1.xhtml"},
		{"fragment", "OEBPS/content.opf", "OEBPS/content.opf", "ch1.xhtml#start", "OEBPS/ch1.xhtml"},
		{"percent-encoded", "OEBPS/content.opf", "OEBPS/content.opf", "chapter%20one%2B.xhtml", "OEBPS/chapter one+.xhtml"},
		{"not percent-encoded", "OEBPS/content.opf", "OEBPS/content.opf", "chapter one.xhtml", "OEBPS/chapter one.xhtml"},
		{"percent sign in a name", "OEBPS/content.opf", "OEBPS/content.opf", "100%.xhtml", "OEBPS/100%.xhtml"},
		{"name that looks percent-encoded", "OEBPS/content.opf", "OEBPS/content.opf", "a%20b.xhtml", "OEBPS/a%20b.xhtml"},
		{"cyrillic", "OEBPS/content.opf", "OEBPS/content.opf", "%D0%B3%D0%BB%D0%B0%D0%B2%D0%B0.xhtml", "OEBPS/глава.xhtml"},
		{"other case in the manifest", "OEBPS/content.opf", "OEBPS/content.opf", "Text/Chapter1.XHTML", "OEBPS/text/chapter1.xhtml"},
		{"other case in the container", "OEBPS/Content.opf", "oebps/content.OPF", "ch1.xhtml", "OEBPS/ch1.xhtml"},
		{"absolute in the manifest", "OEBPS/content.opf", "OEBPS/content.opf", "/OEBPS/ch1.xhtml", "OEBPS/ch1.xhtml"},
		{"from the root in the manifest", "OEBPS/content.opf", "OEBPS/content.opf", "OEBPS/ch1.xhtml", "OEBPS/ch1.xhtml"},
		{"absolute in the container", "OEBPS/content.opf", "/OEBPS/content.opf", "ch1.xhtml", "OEBPS/ch1.xhtml"},
		{"dot slash", "OEBPS/content.opf", "./OEBPS/content.opf", "./ch1.xhtml", "OEBPS/ch1.xhtml"},
		{"percent-encoded in the container", "My Book/content.opf", "My%20Book/content.opf", "ch1.xhtml", "My Book/ch1.xhtml"},
		{"backslashes in the archive", `OEBPS\content.opf`, "OEBPS/content.opf", "text/ch1.xhtml", `OEBPS\text\ch1.xhtml`},
		{"backslashes in the manifest", "OEBPS/content.opf", `OEBPS\content.opf`, `text\ch1.xhtml`, "OEBPS/text/ch1.xhtml"},
		{"dot slash in the archive", "./OEBPS/content.opf", "OEBPS/content.opf", "ch1.xhtml", "./OEBPS/ch1.xhtml"},
		{"white space around the name", "OEBPS/content.opf", "OEBPS/content.opf", " ch1.xhtml ", "OEBPS/ch1.xhtml"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, lines := mustParse(t, testsupport.ZipFiles(t, []testsupport.File{
				testsupport.Text("mimetype", mimetype),
				testsupport.Text("META-INF/container.xml", testsupport.Container(tt.fullPath)),
				testsupport.Text(tt.opf, testsupport.PackageOf(plainMetadata, tt.href)),
				testsupport.Text(tt.file, doc),
			}))
			checkLines(t, lines, found...)
		})
	}

	// Of two files that differ in case only, the one named exactly is read.
	t.Run("exact name first", func(t *testing.T) {
		_, lines := mustParse(t, testsupport.OEBPS(t, testsupport.PackageOf(plainMetadata, "Ch1.xhtml"),
			testsupport.Text("ch1.xhtml", testsupport.XHTML("", "<p>Other.</p>")), testsupport.Text("Ch1.xhtml", doc),
			testsupport.Text("CH1.xhtml", testsupport.XHTML("", "<p>Other.</p>"))))
		checkLines(t, lines, found...)
	})

	// The same file twice in an archive: the first one.
	t.Run("twice in the archive", func(t *testing.T) {
		_, lines := mustParse(t, testsupport.OEBPS(t, testsupport.PackageOf(plainMetadata, "ch1.xhtml"),
			testsupport.Text("ch1.xhtml", doc), testsupport.Text("ch1.xhtml", testsupport.XHTML("", "<p>Other.</p>"))))
		checkLines(t, lines, found...)
	})

	// Directories are entries of an archive as well.
	t.Run("directory entries", func(t *testing.T) {
		_, lines := mustParse(t, testsupport.ZipFiles(t, []testsupport.File{
			testsupport.Text("META-INF/", ""),
			testsupport.Text("META-INF/container.xml", testsupport.Container("OEBPS/content.opf")),
			testsupport.Text("OEBPS/", ""),
			testsupport.Text("OEBPS/content.opf", testsupport.PackageOf(plainMetadata, "ch1.xhtml")),
			testsupport.Text("OEBPS/ch1.xhtml/", ""),
			testsupport.Text("OEBPS/ch1.xhtml", doc),
		}))
		checkLines(t, lines, found...)
	})
}

// What makes a zip archive an EPUB, and where its package file is found.
func TestContainer(t *testing.T) {
	type files = []testsupport.File
	text := testsupport.Text
	containerXML := testsupport.Container("OEBPS/content.opf")
	opfXML := testsupport.PackageOf(plainMetadata, "ch1.xhtml")
	opf := text("OEBPS/content.opf", opfXML)
	doc := text("OEBPS/ch1.xhtml", testsupport.XHTML("", "<p>Text.</p>"))
	container := text("META-INF/container.xml", containerXML)
	lines := []string{"{{section}}", "Text."}

	read := []struct {
		name  string
		files files
	}{
		{"no mimetype", files{container, opf, doc}},
		{"wrong mimetype", files{text("mimetype", "text/plain"), container, opf, doc}},
		{"mimetype is not first", files{container, text("mimetype", mimetype), opf, doc}},
		{"container in other case", files{text("meta-inf/Container.XML", containerXML), opf, doc}},
		{"no container", files{text("mimetype", mimetype), opf, doc}},
		{"no container, mimetype with a line break", files{text("mimetype", mimetype+"\r\n"), opf, doc}},
		{"no container, mimetype with a byte order mark", files{text("mimetype", "\xef\xbb\xbf"+mimetype), opf, doc}},
		{"no container, package file in upper case", files{text("mimetype", mimetype), text("OEBPS/CONTENT.OPF", opfXML), doc}},
		{"container that names nothing", files{text("META-INF/container.xml", `<container><rootfiles/></container>`), opf, doc}},
		{"container that names a missing file", files{text("META-INF/container.xml", testsupport.Container("OPS/missing.opf")), opf, doc}},
		{"container that is not XML", files{text("META-INF/container.xml", "\x00\x01 <<< not XML"), opf, doc}},
		{"empty container", files{text("META-INF/container.xml", ""), opf, doc}},
		{"container that is cut off", files{text("META-INF/container.xml", containerXML[:strings.Index(containerXML, "media-type")]), opf, doc}},
		{"container with a byte order mark", files{text("META-INF/container.xml", "\xef\xbb\xbf"+containerXML), opf, doc}},
		{"container without a media type", files{text("META-INF/container.xml", `<container><rootfiles><rootfile full-path="OEBPS/content.opf"/></rootfiles></container>`), opf, doc}},
		{"container with another rendition first", files{text("META-INF/container.xml", `<container><rootfiles>
			<rootfile full-path="book.pdf" media-type="application/pdf"/>
			<rootfile/>
			<rootfile full-path="OEBPS/content.opf" media-type=" Application/OEBPS-Package+XML "/>
			</rootfiles></container>`), text("book.pdf", "%PDF-1.4"), opf, doc}},
		{"container in upper case", files{text("META-INF/container.xml", `<CONTAINER><ROOTFILES><ROOTFILE FULL-PATH="OEBPS/content.opf"/></ROOTFILES></CONTAINER>`), opf, doc}},
	}
	for _, tt := range read {
		t.Run(tt.name, func(t *testing.T) {
			info, got := mustParse(t, testsupport.ZipFiles(t, tt.files))
			if info != plainInfo {
				t.Errorf("info = %+v, want %+v", info, plainInfo)
			}
			checkLines(t, got, lines...)
		})
	}

	// Only the package file of the right media type is not a must: without
	// one, the first file that is there is taken.
	t.Run("container with other media types only", func(t *testing.T) {
		_, got := mustParse(t, testsupport.ZipFiles(t, files{
			text("META-INF/container.xml", `<container><rootfiles>
				<rootfile full-path="missing.opf" media-type="text/xml"/>
				<rootfile full-path="OEBPS/content.opf" media-type="text/xml"/>
				<rootfile full-path="other.opf" media-type="text/xml"/>
				</rootfiles></container>`),
			text("other.opf", testsupport.PackageOf(plainMetadata, "other.xhtml")), opf, doc}))
		checkLines(t, got, lines...)
	})

	failures := []struct {
		name  string
		files files
		want  error
	}{
		{"empty archive", nil, ErrNotEPUB},
		{"archive of something else", files{text("readme.txt", "Nothing to read."), text("book.fb2", "<FictionBook/>")}, ErrNotEPUB},
		{"mimetype is not first, no container", files{opf, text("mimetype", mimetype), doc}, ErrNotEPUB},
		{"mimetype of something else", files{text("mimetype", "application/vnd.oasis.opendocument.text"), text("content.xml", "<x/>")}, ErrNotEPUB},
		{"mimetype in a directory", files{text("x/mimetype", mimetype), opf, doc}, ErrNotEPUB},
		{"mimetype only", files{text("mimetype", mimetype)}, ErrNoPackage},
		{"no package file", files{container, doc}, ErrNoPackage},
		{"no package file and a damaged container", files{text("META-INF/container.xml", "<container"), doc}, ErrNoPackage},
		{"no package file, no container", files{text("mimetype", mimetype), doc}, ErrNoPackage},
	}
	for _, tt := range failures {
		t.Run(tt.name, func(t *testing.T) {
			info, got, err := parse(testsupport.ZipFiles(t, tt.files))
			if !errors.Is(err, tt.want) || len(got) != 0 || info != (fb2text.BookInfo{}) {
				t.Errorf("info = %+v, lines = %q, error = %v; want nothing and %v", info, got, err, tt.want)
			}
		})
	}
}

func TestNotAZipArchive(t *testing.T) {
	for name, data := range map[string]string{
		"empty":          "",
		"text":           "Just some notes.\n",
		"FB2":            `<?xml version="1.0"?><FictionBook><body><section><p>Text.</p></section></body></FictionBook>`,
		"zip header":     "PK\x03\x04 this is not an archive",
		"cut off":        string(testsupport.Bodies(t, plainMetadata, "<p>Text.</p>")[:300]),
		"only the magic": "PK\x03\x04",
	} {
		t.Run(name, func(t *testing.T) {
			if _, lines, err := parse([]byte(data)); !errors.Is(err, ErrNotEPUB) || len(lines) != 0 {
				t.Errorf("lines = %q, error = %v; want ErrNotEPUB", lines, err)
			}
		})
	}
}

func TestParseBookFile(t *testing.T) {
	dir := t.TempDir()

	// The name does not matter.
	path := filepath.Join(dir, "book.zip")
	if err := os.WriteFile(path, testsupport.Bodies(t, plainMetadata, "<p>Text.</p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	info, lines, err := ParseBook(path, true)
	if err != nil || info != plainInfo {
		t.Errorf("info = %+v, error = %v", info, err)
	}
	checkLines(t, lines, "{{section}}", "Text.")

	info, lines, err = ParseBook(path, false)
	if err != nil || info != plainInfo || len(lines) != 0 {
		t.Errorf("without the text: info = %+v, lines = %q, error = %v", info, lines, err)
	}

	if _, _, err := ParseBook(filepath.Join(dir, "missing.epub"), true); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing file: error = %v, want a not-exist error", err)
	}
	if _, _, err := ParseBook(dir, true); err == nil {
		t.Error("no error for a directory")
	}
}

func TestErrorMessages(t *testing.T) {
	for want, err := range map[string]error{
		"the file is not an EPUB book":                          ErrNotEPUB,
		"the EPUB has no package file":                          ErrNoPackage,
		"the EPUB names no documents to read":                   ErrNoSpine,
		"the EPUB is protected with DRM and cannot be read":     ErrDRM,
		"the EPUB lacks the document text/ch2.xhtml":            &MissingFileError{Name: "text/ch2.xhtml"},
		"the book is damaged: OEBPS/ch1.xhtml: it is too large": damaged("OEBPS/ch1.xhtml", fb2text.ErrTooLarge),
	} {
		if err.Error() != want {
			t.Errorf("message %q, want %q", err, want)
		}
	}
}

// A document that is named but not there: the others are read, and the
// error says which one is missing.
func TestMissingDocument(t *testing.T) {
	book := testsupport.OEBPS(t, testsupport.PackageOf(plainMetadata, "ch1.xhtml", "text/ch2.xhtml#top", "ch3.xhtml", "gone.xhtml", "http://example.com/ch5.xhtml"),
		testsupport.Text("ch1.xhtml", testsupport.XHTML("", "<p>One.</p>")), testsupport.Text("ch3.xhtml", testsupport.XHTML("", "<p>Three.</p>")))

	info, lines, err := parse(book)
	var damage *fb2text.DamagedError
	var missing *MissingFileError
	if !errors.As(err, &damage) || !errors.As(err, &missing) {
		t.Fatalf("error = %v, want a DamagedError with a MissingFileError", err)
	}
	if missing.Name != "text/ch2.xhtml#top" || err.Error() != "the book is damaged: the EPUB lacks the document text/ch2.xhtml#top" {
		t.Errorf("error = %q, missing = %q", err, missing.Name)
	}
	if info != plainInfo {
		t.Errorf("info = %+v, want %+v", info, plainInfo)
	}
	checkLines(t, lines, "{{section}}", "One.", "{{section}}", "Three.")

	// Nothing is there.
	info, lines, err = parse(testsupport.OEBPS(t, testsupport.PackageOf(plainMetadata, "ch1.xhtml", "ch2.xhtml")))
	if !errors.As(err, &missing) || missing.Name != "ch1.xhtml" || len(lines) != 0 || info != plainInfo {
		t.Errorf("info = %+v, lines = %q, error = %v; want the description, no lines and a MissingFileError for ch1.xhtml", info, lines, err)
	}

	// An item without a file name.
	_, _, err = parse(testsupport.OEBPS(t, `<package><manifest><item id="a"/></manifest><spine><itemref idref="a"/></spine></package>`))
	if !errors.As(err, &missing) || missing.Name != "" {
		t.Errorf("error = %v, want a MissingFileError", err)
	}
}

// storedZip packs files without compressing any, so that a test can find
// and change their content in the archive. It stays here rather than in
// internal/testsupport: only these tests damage an EPUB byte by byte.
func storedZip(t testing.TB, files []testsupport.File) []byte {
	t.Helper()
	for i := range files {
		files[i].Stored = true
	}
	return testsupport.ZipFiles(t, files)
}

// damage changes text in an archive made by storedZip, which then fails the
// checksum of the file the text is in.
func damage(t *testing.T, archive []byte, text string) []byte {
	t.Helper()
	i := bytes.Index(archive, []byte(text))
	if i < 0 {
		t.Fatalf("no %q in the archive", text)
	}
	damaged := bytes.Clone(archive)
	damaged[i] ^= 0x20
	return damaged
}

// A document that cannot be unpacked: the others are read.
func TestDamagedDocument(t *testing.T) {
	whole := storedZip(t, testsupport.BodiesFiles(plainMetadata, "<p>One.</p>", "<p>Two, damaged.</p>", "<p>Three.</p>", "<p>Four, damaged too.</p>"))
	book := damage(t, damage(t, whole, "Two, damaged"), "Four, damaged")

	info, lines, err := parse(book)
	var damage *fb2text.DamagedError
	if !errors.As(err, &damage) || !errors.Is(err, zip.ErrChecksum) {
		t.Fatalf("error = %v, want a DamagedError with a checksum error", err)
	}
	if err.Error() != "the book is damaged: OEBPS/ch2.xhtml: zip: checksum error" {
		t.Errorf("error = %q", err)
	}
	if info != plainInfo {
		t.Errorf("info = %+v, want %+v", info, plainInfo)
	}
	checkLines(t, lines, "{{section}}", "One.", "{{section}}", "Three.")
}

func TestDamagedPackageFile(t *testing.T) {
	book := damage(t, storedZip(t, testsupport.BodiesFiles(plainMetadata, "<p>One.</p>")), "<dc:title>")

	info, lines, err := parse(book)
	var damage *fb2text.DamagedError
	if !errors.As(err, &damage) || len(lines) != 0 || info != (fb2text.BookInfo{}) {
		t.Errorf("info = %+v, lines = %q, error = %v; want nothing and a DamagedError", info, lines, err)
	}
	if err == nil || err.Error() != "the book is damaged: OEBPS/content.opf: zip: checksum error" {
		t.Errorf("error = %v", err)
	}
}

// A file packed in a way the zip package does not know.
func TestUnknownCompression(t *testing.T) {
	book := storedZip(t, testsupport.BodiesFiles(plainMetadata, "<p>One.</p>", "<p>Two.</p>"))

	// The method is in the local header and in the directory at the end;
	// the second is the one that counts.
	name := []byte("OEBPS/ch1.xhtml")
	i := bytes.LastIndex(book, name)
	header := i - 46
	if i < 0 || binary.LittleEndian.Uint32(book[header:]) != 0x02014b50 {
		t.Fatal("the directory entry of the document was not found")
	}
	binary.LittleEndian.PutUint16(book[header+10:], 99)

	_, lines, err := parse(book)
	if !errors.Is(err, zip.ErrAlgorithm) {
		t.Errorf("error = %v, want a DamagedError with zip.ErrAlgorithm", err)
	}
	checkLines(t, lines, "{{section}}", "Two.")
}

// setLimits makes the limits small for a test.
func setLimits(t *testing.T, pkg, doc, book int64) {
	t.Helper()
	oldPkg, oldDoc, oldBook := maxPackageSize, maxDocumentSize, maxBookSize
	maxPackageSize, maxDocumentSize, maxBookSize = pkg, doc, book
	t.Cleanup(func() { maxPackageSize, maxDocumentSize, maxBookSize = oldPkg, oldDoc, oldBook })
}

func TestLimits(t *testing.T) {
	small := testsupport.XHTML("", "<p>Small.</p>")
	large := testsupport.XHTML("", "<p>Large."+strings.Repeat(" More and more.", 100)+"</p>")
	book := testsupport.OEBPS(t, testsupport.PackageOf(plainMetadata, "a.xhtml", "b.xhtml", "c.xhtml", "d.xhtml"),
		testsupport.Text("a.xhtml", small), testsupport.Text("b.xhtml", large), testsupport.Text("c.xhtml", small), testsupport.Text("d.xhtml", small))

	t.Run("document", func(t *testing.T) {
		setLimits(t, 1<<20, int64(len(small)), 1<<20)
		info, lines, err := parse(book)
		if !errors.Is(err, fb2text.ErrTooLarge) || err.Error() != "the book is damaged: OEBPS/b.xhtml: it is too large" {
			t.Errorf("error = %v", err)
		}
		if info != plainInfo {
			t.Errorf("info = %+v", info)
		}
		checkLines(t, lines, "{{section}}", "Small.", "{{section}}", "Small.", "{{section}}", "Small.")
	})

	t.Run("book", func(t *testing.T) {
		// room for two small documents and a bit, but not for three
		setLimits(t, 1<<20, 1<<20, int64(2*len(small)+10))
		_, lines, err := parse(book)
		if !errors.Is(err, fb2text.ErrTooLarge) || err.Error() != "the book is damaged: OEBPS/b.xhtml: it is too large" {
			t.Errorf("error = %v", err)
		}
		checkLines(t, lines, "{{section}}", "Small.", "{{section}}", "Small.")
	})

	t.Run("book, exactly full", func(t *testing.T) {
		setLimits(t, 1<<20, 1<<20, int64(len(small)))
		_, lines, err := parse(testsupport.OEBPS(t, testsupport.PackageOf(plainMetadata, "a.xhtml", "c.xhtml"),
			testsupport.Text("a.xhtml", small), testsupport.Text("c.xhtml", small)))
		if !errors.Is(err, fb2text.ErrTooLarge) || err.Error() != "the book is damaged: OEBPS/c.xhtml: it is too large" {
			t.Errorf("error = %v", err)
		}
		checkLines(t, lines, "{{section}}", "Small.")
	})

	t.Run("package file", func(t *testing.T) {
		setLimits(t, 100, 1<<20, 1<<20)
		info, lines, err := parse(book)
		if !errors.Is(err, fb2text.ErrTooLarge) || err.Error() != "the book is damaged: OEBPS/content.opf: it is too large" {
			t.Errorf("error = %v", err)
		}
		if len(lines) != 0 || info != (fb2text.BookInfo{}) {
			t.Errorf("info = %+v, lines = %q; want nothing", info, lines)
		}
	})

	t.Run("container", func(t *testing.T) {
		// a container that is too large is as good as none
		files := testsupport.BodiesFiles(plainMetadata, "<p>One.</p>")
		files[1].Content = append(files[1].Content, strings.Repeat(" ", 5000)...)
		setLimits(t, 4000, 1<<20, 1<<20)
		_, lines := mustParse(t, testsupport.ZipFiles(t, files))
		checkLines(t, lines, "{{section}}", "One.")
	})
}

func encryptionOf(items ...[2]string) string {
	var out strings.Builder
	out.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<encryption xmlns="urn:oasis:names:tc:opendocument:xmlns:container" xmlns:enc="http://www.w3.org/2001/04/xmlenc#" xmlns:ds="http://www.w3.org/2000/09/xmldsig#">
  <enc:EncryptedKey Id="EK">
    <enc:EncryptionMethod Algorithm="http://www.w3.org/2001/04/xmlenc#rsa-1_5"/>
    <enc:CipherData><enc:CipherValue>AAAA</enc:CipherValue></enc:CipherData>
  </enc:EncryptedKey>
`)
	for _, item := range items {
		out.WriteString(`  <enc:EncryptedData>
    <enc:EncryptionMethod Algorithm="` + item[0] + `"/>
    <ds:KeyInfo><ds:RetrievalMethod URI="#EK" Type="http://www.w3.org/2001/04/xmlenc#EncryptedKey"/></ds:KeyInfo>
    <enc:CipherData><enc:CipherReference URI="` + item[1] + `"/></enc:CipherData>
  </enc:EncryptedData>
`)
	}
	out.WriteString(`</encryption>`)
	return out.String()
}

func TestDRM(t *testing.T) {
	const (
		aes   = "http://www.w3.org/2001/04/xmlenc#aes128-cbc"
		idpf  = "http://www.idpf.org/2008/embedding"
		adobe = "http://ns.adobe.com/pdf/enc#RC"
	)
	withEncryption := func(encryption string) []byte {
		return testsupport.ZipFiles(t, append(testsupport.BodiesFiles(plainMetadata, "<p>One.</p>", "<p>Two.</p>"),
			testsupport.Text("META-INF/encryption.xml", encryption),
			testsupport.Text("OEBPS/fonts/a.otf", "font"), testsupport.Text("OEBPS/cover.jpg", "picture")))
	}

	protected := map[string]string{
		"all documents":        encryptionOf([2]string{aes, "OEBPS/ch1.xhtml"}, [2]string{aes, "OEBPS/ch2.xhtml"}, [2]string{aes, "OEBPS/cover.jpg"}),
		"one document":         encryptionOf([2]string{idpf, "OEBPS/fonts/a.otf"}, [2]string{aes, "OEBPS/ch2.xhtml"}),
		"other algorithm":      encryptionOf([2]string{"http://www.w3.org/2001/04/xmlenc#aes256-cbc", "OEBPS/ch1.xhtml"}),
		"no algorithm":         `<encryption><EncryptedData><CipherData><CipherReference URI="OEBPS/ch1.xhtml"/></CipherData></EncryptedData></encryption>`,
		"name in another form": encryptionOf([2]string{aes, "/oebps/CH1.xhtml"}),
		"percent-encoded name": encryptionOf([2]string{aes, "OEBPS/%63h1.xhtml"}),
		"list that is cut off": encryptionOf([2]string{aes, "OEBPS/ch1.xhtml"}, [2]string{aes, "OEBPS/ch2.xhtml"})[:1000],
		"algorithm of a key inside": `<encryption><EncryptedData><EncryptionMethod Algorithm="` + aes + `"/>
			<KeyInfo><EncryptedKey><EncryptionMethod Algorithm="` + idpf + `"/><CipherData><CipherReference URI="key"/></CipherData></EncryptedKey></KeyInfo>
			<CipherData><CipherReference URI="OEBPS/ch1.xhtml"/></CipherData></EncryptedData></encryption>`,
	}
	for name, encryption := range protected {
		t.Run(name, func(t *testing.T) {
			info, lines, err := parse(withEncryption(encryption))
			if !errors.Is(err, ErrDRM) || len(lines) != 0 {
				t.Errorf("lines = %q, error = %v; want no lines and ErrDRM", lines, err)
			}
			// the description is not encrypted
			if info != plainInfo {
				t.Errorf("info = %+v, want %+v", info, plainInfo)
			}
		})
	}

	readable := map[string]string{
		"obfuscated fonts":           encryptionOf([2]string{idpf, "OEBPS/fonts/a.otf"}, [2]string{adobe, "OEBPS/fonts/b.otf"}),
		"encrypted pictures":         encryptionOf([2]string{aes, "OEBPS/cover.jpg"}, [2]string{aes, "OEBPS/missing.jpg"}),
		"document said obfuscated":   encryptionOf([2]string{idpf, "OEBPS/ch1.xhtml"}),
		"document outside the spine": encryptionOf([2]string{aes, "OEBPS/content.opf"}),
		"nothing listed":             encryptionOf(),
		"empty":                      "",
		"not XML":                    "\x00\x01\x02 not XML <<<",
		"no reference":               `<encryption><EncryptedData><EncryptionMethod Algorithm="` + aes + `"/></EncryptedData></encryption>`,
		"reference outside encrypted data": `<encryption><EncryptionMethod Algorithm="` + aes + `"/><CipherReference URI="OEBPS/ch1.xhtml"/>` +
			`<EncryptedKey><CipherReference URI="OEBPS/ch2.xhtml"/></EncryptedKey></encryption>`,
	}
	for name, encryption := range readable {
		t.Run(name, func(t *testing.T) {
			_, lines := mustParse(t, withEncryption(encryption))
			checkLines(t, lines, "{{section}}", "One.", "{{section}}", "Two.")
		})
	}

	// Without the text nothing has to be decrypted.
	book := withEncryption(protected["all documents"])
	if info, _, err := Parse(bytes.NewReader(book), int64(len(book)), false); err != nil || info != plainInfo {
		t.Errorf("the description of a protected book: %+v, error = %v", info, err)
	}
}

func utf16Of(s string, order binary.AppendByteOrder, bom bool) string {
	var out []byte
	if bom {
		out = order.AppendUint16(out, 0xfeff)
	}
	for _, u := range utf16.Encode([]rune(s)) {
		out = order.AppendUint16(out, u)
	}
	return string(out)
}

func TestEncodings(t *testing.T) {
	const (
		russian = "Привет, «мир» — ещё раз."
		body    = "<body><p>" + russian + "</p></body></html>"
	)
	bom := "\xef\xbb\xbf"

	tests := []struct {
		name string
		doc  string
		want string
	}{
		{"UTF-8", `<?xml version="1.0" encoding="UTF-8"?><html>` + body, russian},
		{"UTF-8, nothing declared", `<html>` + body, russian},
		{"UTF-8 with a byte order mark", bom + `<?xml version="1.0" encoding="utf-8"?><html>` + body, russian},
		{"UTF-8 with a byte order mark, nothing declared", bom + `<html>` + body, russian},
		{"UTF-8 with a byte order mark and a wrong declaration", bom + `<?xml version="1.0" encoding="windows-1251"?><html>` + body, russian},
		{"windows-1251 in the XML declaration", string(testsupport.Windows1251(t, `<?xml version="1.0" encoding="windows-1251"?><html>`+body)), russian},
		{"windows-1251 in the XML declaration, other form", string(testsupport.Windows1251(t, "\n <?xml version='1.0' standalone='yes' encoding = 'CP1251' ?><html>"+body)), russian},
		{"windows-1251 in a meta tag", string(testsupport.Windows1251(t, `<html><head><meta charset="windows-1251"/></head>`+body)), russian},
		{"windows-1251 in an old meta tag", string(testsupport.Windows1251(t, `<html><head><meta http-equiv="Content-Type" content="text/html; charset=windows-1251"/></head>`+body)), russian},
		{"the XML declaration before the meta tag", string(testsupport.Windows1251(t, `<?xml version="1.0" encoding="windows-1251"?><html><head><meta charset="koi8-r"/></head>`+body)), russian},
		{"KOI8-R", "<?xml version=\"1.0\" encoding=\"koi8-r\"?><p>\xf0\xd2\xc9\xd7\xc5\xd4</p>", "Привет"},
		{"UTF-16, little endian", utf16Of(`<?xml version="1.0" encoding="UTF-16"?><html>`+body, binary.LittleEndian, true), russian},
		{"UTF-16, big endian", utf16Of(`<html>`+body, binary.BigEndian, true), russian},
		{"unknown encoding in the XML declaration", `<?xml version="1.0" encoding="x-no-such-thing"?><html>` + body, russian},
		{"nothing declared and not UTF-8: windows-1252", "<p>caf\xe9 \x93quoted\x94</p>", "café “quoted”"},
		{"declared UTF-8 and not UTF-8", "<?xml version=\"1.0\" encoding=\"UTF-8\"?><p>caf\xe9</p>", "caf\ufffd"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, lines := mustParse(t, testsupport.OEBPS(t, testsupport.PackageOf(plainMetadata, "ch1.xhtml"), testsupport.Text("ch1.xhtml", tt.doc)))
			checkLines(t, lines, "{{section}}", tt.want)
		})
	}

	// The package file and the container have encodings as well.
	t.Run("package file in windows-1251", func(t *testing.T) {
		opf := string(testsupport.Windows1251(t, strings.Replace(testsupport.PackageOf(`<dc:title>Война и мир</dc:title><dc:creator>Лев Толстой</dc:creator>`, "ch1.xhtml"),
			`encoding="UTF-8"`, `encoding="windows-1251"`, 1)))
		info, _ := mustParse(t, testsupport.OEBPS(t, opf, testsupport.Text("ch1.xhtml", testsupport.XHTML("", "<p>Text.</p>"))))
		if want := (fb2text.BookInfo{FirstName: "Лев", LastName: "Толстой", Title: "Война и мир"}); info != want {
			t.Errorf("info = %+v, want %+v", info, want)
		}
	})
	t.Run("package file and container in UTF-16 and with byte order marks", func(t *testing.T) {
		info, lines := mustParse(t, testsupport.ZipFiles(t, []testsupport.File{
			testsupport.Text("META-INF/container.xml", utf16Of(strings.Replace(testsupport.Container("книга/content.opf"), "UTF-8", "UTF-16", 1), binary.LittleEndian, true)),
			testsupport.Text("книга/content.opf", bom+testsupport.PackageOf(`<dc:title>Война и мир</dc:title>`, "глава.xhtml")),
			testsupport.Text("книга/глава.xhtml", bom+testsupport.XHTML("", "<p>"+russian+"</p>")),
		}))
		if info.Title != "Война и мир" {
			t.Errorf("title = %q", info.Title)
		}
		checkLines(t, lines, "{{section}}", russian)
	})
}

// Names that would be unsafe to unpack to are of no concern: nothing is
// unpacked to disk.
func TestUnsafeNamesInTheArchive(t *testing.T) {
	_, lines := mustParse(t, testsupport.ZipFiles(t, append(testsupport.BodiesFiles(plainMetadata, "<p>One.</p>"),
		testsupport.Text("../../outside.txt", "x"), testsupport.Text("/etc/passwd", "x"), testsupport.Text(`C:\Windows\x`, "x"))))
	checkLines(t, lines, "{{section}}", "One.")
}

// Whatever is in a file, reading it ends, and without a panic.
func FuzzParse(f *testing.F) {
	f.Add(goldenBook(f))
	f.Add(testsupport.Bodies(f, plainMetadata, "<p>One.</p>", "<h1>Two</h1>"))
	f.Add(storedZip(f, testsupport.BodiesFiles(plainMetadata, "<p>One.</p>")))
	f.Add([]byte("PK\x03\x04"))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, lines, err := parse(data)
		var damage *fb2text.DamagedError
		if err != nil && len(lines) > 0 && !errors.As(err, &damage) {
			t.Fatalf("lines together with the error %v", err)
		}
	})
}

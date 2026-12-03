package testsupport

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
)

// The books of the tests are built from parts when a test runs (#129): a
// test says in a line or two what its book is about, and the book follows
// from that. A Book is one description of a book; FB2 and EPUB make a file
// of it in either format, and Info and Lines say what a reader is to give
// of it. kinds.go lists the kinds of book the tests need and builds each.

// Book describes a test book, in no format yet.
type Book struct {
	Title    string
	Authors  []Author
	Sequence string
	// SequenceNumber is written only with a Sequence.
	SequenceNumber string
	Language       string
	Genre          string
	// Annotation is the paragraphs of the description of the book, which
	// are no text of it (#96).
	Annotation []string
	Sections   []Section
	// Notes are the sections of the notes: a second <body> of an FB2 book,
	// the last document of an EPUB.
	Notes []Section
	// TOC gives an EPUB a table of contents of its own: a navigation
	// document and an NCX, neither of which is read as text. An FB2 book
	// has none; its sections are its contents.
	TOC bool
}

// Author is an author of a Book. A book can have several.
type Author struct {
	First, Last string
	// Nickname alone, without First and Last, is an author a reader skips
	// for the next one (#100).
	Nickname string
}

// Section is a section of a Book: a title, which may be empty, paragraphs,
// and sections inside it after them.
type Section struct {
	Title      string
	Paragraphs []string
	Sections   []Section
}

// Marks that stand in a paragraph for what is not text, made of characters
// of the private use area, which no test text uses: a builder turns each
// into the element of its format. Em and Ref put them in.
const (
	emOn   = "\uE000"
	emOff  = "\uE001"
	refOn  = "\uE002"
	refOff = "\uE003"
	// Picture is a picture in a paragraph: an <image> in FB2, an <img> in
	// EPUB. A book that shows one carries the picture file. It leaves no
	// text, so the spaces on either side of it are one.
	Picture = "\uE004"
)

// Em marks text of a paragraph as emphasised: <emphasis> in FB2, <em> in
// EPUB.
func Em(text string) string { return emOn + text + emOff }

// Ref makes text of a paragraph a link to the notes, as a footnote mark
// is: an <a> in either format, whose text stays in its place (#61).
func Ref(text string) string { return refOn + text + refOff }

// Script is the writing of a test paragraph.
type Script string

// The scripts a paragraph can be written in. Each is a sentence written for
// the tests: no text of a real book is kept here, as the repository is
// public (#129).
const (
	Latin    Script = "latin"
	Cyrillic Script = "cyrillic"
	// Wide is Chinese: every character takes two cells (#72).
	Wide Script = "wide"
	// Emoji takes two cells each, and lies outside the BMP (#72).
	Emoji Script = "emoji"
	// Combining has marks that take no cell of their own (#72).
	Combining Script = "combining"
	// RightToLeft is Hebrew, written from right to left.
	RightToLeft Script = "rtl"
)

var scriptTexts = map[Script]string{
	Latin:       "The lamp on the table burned low while the rain went on outside.",
	Cyrillic:    "Лампа на столе горела тихо, а дождь всё шёл и шёл.",
	Wide:        "桌上的灯光很暗，外面的雨一直在下。",
	Emoji:       "The rain 🌧 fell on the roof 🏠 all night 🌙 long.",
	Combining:   "Cafe\u0301 au lait, nai\u0308ve and Zoe\u0308 at the window.",
	RightToLeft: "המנורה על השולחן דלקה חלש והגשם ירד בחוץ.",
}

// Paragraph returns paragraph n written in script s: a sentence of that
// script after the number, so that the paragraphs of a book differ.
func Paragraph(tb testing.TB, s Script, n int) string {
	tb.Helper()
	text, ok := scriptTexts[s]
	if !ok {
		tb.Fatalf("Paragraph: no script %q", s)
	}
	return fmt.Sprintf("%d. %s", n, text)
}

// SampleBook returns a book in script s with what most books have: a title,
// an author, a series with a number, a language and a genre, and two
// sections with a title and two paragraphs each, one word of the first
// paragraph emphasised. A test changes what it is about.
func SampleBook(tb testing.TB, s Script) Book {
	tb.Helper()
	return Book{
		Title:          "A Test Book",
		Authors:        []Author{{First: "Jane", Last: "Doe"}},
		Sequence:       "Test Series",
		SequenceNumber: "2",
		Language:       "en",
		Genre:          "prose_contemporary",
		Sections: []Section{
			{Title: "Chapter One", Paragraphs: []string{Em("First") + " " + Paragraph(tb, s, 1), Paragraph(tb, s, 2)}},
			{Title: "Chapter Two", Paragraphs: []string{Paragraph(tb, s, 3), Paragraph(tb, s, 4)}},
		},
	}
}

// ---------------------------------------------------------------------------
// What a reader is to give

// Info is the description a reader is to give of a book: the fields of
// fb2text.BookInfo, which this package cannot import (the tests of fb2text
// import this package).
type Info struct {
	FirstName, LastName, Title, Sequence, SequenceNumber, Language, Genre string
}

// Info returns the description a reader gives of b: its first author that
// has a first or a last name.
func (b Book) Info() Info {
	info := Info{Title: b.Title, Language: b.Language, Genre: b.Genre}
	if b.Sequence != "" {
		info.Sequence, info.SequenceNumber = b.Sequence, b.SequenceNumber
	}
	for _, a := range b.Authors {
		if a.First != "" || a.Last != "" {
			info.FirstName, info.LastName = a.First, a.Last
			break
		}
	}
	return info
}

// LineKind is the kind of a Line, by the name of the fb2text.LineKind it
// stands for.
type LineKind string

// The kinds of line a test book gives.
const (
	SectionStart  LineKind = "section"
	TitleLine     LineKind = "title"
	ParagraphLine LineKind = "paragraph"
	EmptyLine     LineKind = "empty"
)

// Line is a line a reader is to give: fb2text.Line with each emphasised
// part as its text.
type Line struct {
	Kind       LineKind
	Text       string
	Emphasised []string
}

func (l Line) String() string {
	s := string(l.Kind)
	if l.Text != "" {
		s += " " + fmt.Sprintf("%q", l.Text)
	}
	if len(l.Emphasised) > 0 {
		s += fmt.Sprintf(" em%q", l.Emphasised)
	}
	return s
}

// Format is the format of a book file.
type Format string

// The formats of the reader.
const (
	FB2Format  Format = "FB2"
	EPUBFormat Format = "EPUB"
)

// Lines returns the lines a reader is to give of b in format f: a section
// start for each section, its title, its paragraphs, then its sections, and
// the notes after the book in the same way.
//
// An EPUB starts a section with every document and with every heading that
// is not at the beginning of its document, so a section inside another one
// without a title of its own starts no section there, and one whose title
// follows the title of the section around it directly continues that title.
func (b Book) Lines(f Format) []Line {
	var lines []Line
	var add func(s Section, depth int)
	add = func(s Section, depth int) {
		switch {
		case f == FB2Format || depth == 0:
			lines = append(lines, Line{Kind: SectionStart})
		case s.Title != "" && (len(lines) == 0 || lines[len(lines)-1].Kind != TitleLine):
			lines = append(lines, Line{Kind: SectionStart})
		}
		if s.Title != "" {
			lines = append(lines, Line{Kind: TitleLine, Text: s.Title})
		}
		for _, p := range s.Paragraphs {
			lines = append(lines, paragraphLine(p))
		}
		for _, inner := range s.Sections {
			add(inner, depth+1)
		}
	}
	for _, s := range b.Sections {
		add(s, 0)
	}
	if f == EPUBFormat && len(b.Notes) > 0 {
		// one document of notes: each note is a heading of it
		lines = append(lines, Line{Kind: SectionStart})
		for i, n := range b.Notes {
			if i > 0 {
				lines = append(lines, Line{Kind: SectionStart})
			}
			lines = append(lines, Line{Kind: TitleLine, Text: n.Title})
			for _, p := range n.Paragraphs {
				lines = append(lines, paragraphLine(p))
			}
		}
	} else {
		for _, n := range b.Notes {
			add(n, 0)
		}
	}
	return lines
}

// paragraphLine returns the line of a paragraph: its text without the
// marks, its runs of spaces one space, and its emphasised parts.
func paragraphLine(p string) Line {
	line := Line{Kind: ParagraphLine}
	var text, em strings.Builder
	inEm := false
	for _, r := range p {
		switch string(r) {
		case emOn:
			inEm = true
		case emOff:
			inEm = false
			line.Emphasised = append(line.Emphasised, em.String())
			em.Reset()
		case refOn, refOff, Picture:
		default:
			text.WriteRune(r)
			if inEm {
				em.WriteRune(r)
			}
		}
	}
	line.Text = strings.Join(strings.Fields(text.String()), " ")
	return line
}

// ---------------------------------------------------------------------------
// FB2

var xmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")

// FB2 returns b as an FB2 book in UTF-8.
func FB2(tb testing.TB, b Book) []byte {
	tb.Helper()
	return []byte(FB2Text(b, "UTF-8"))
}

// FB2In returns b as an FB2 book in encoding, which its first line
// declares: "UTF-8" or "windows-1251" (Windows1251 says which characters
// that can hold).
func FB2In(tb testing.TB, b Book, encoding string) []byte {
	tb.Helper()
	switch encoding {
	case "UTF-8":
		return FB2(tb, b)
	case "windows-1251":
		return Windows1251(tb, FB2Text(b, encoding))
	}
	tb.Fatalf("FB2In: no encoding %q in this helper", encoding)
	return nil
}

// FB2Text returns b as the text of an FB2 book whose first line declares
// encoding. Nothing is encoded: FB2In does that.
func FB2Text(b Book, encoding string) string {
	var w strings.Builder
	w.WriteString(`<?xml version="1.0" encoding="` + encoding + `"?>` + "\n")
	w.WriteString(`<FictionBook xmlns="http://www.gribuser.ru/xml/fictionbook/2.0" xmlns:l="http://www.w3.org/1999/xlink">` + "\n")
	w.WriteString("<description>\n<title-info>\n")
	if b.Genre != "" {
		w.WriteString("<genre>" + xmlEscaper.Replace(b.Genre) + "</genre>\n")
	}
	for _, a := range b.Authors {
		w.WriteString("<author>")
		if a.First != "" {
			w.WriteString("<first-name>" + xmlEscaper.Replace(a.First) + "</first-name>")
		}
		if a.Last != "" {
			w.WriteString("<last-name>" + xmlEscaper.Replace(a.Last) + "</last-name>")
		}
		if a.Nickname != "" {
			w.WriteString("<nickname>" + xmlEscaper.Replace(a.Nickname) + "</nickname>")
		}
		w.WriteString("</author>\n")
	}
	w.WriteString("<book-title>" + xmlEscaper.Replace(b.Title) + "</book-title>\n")
	if len(b.Annotation) > 0 {
		w.WriteString("<annotation>")
		for _, p := range b.Annotation {
			w.WriteString("<p>" + fb2Inline(p) + "</p>")
		}
		w.WriteString("</annotation>\n")
	}
	if b.Language != "" {
		w.WriteString("<lang>" + xmlEscaper.Replace(b.Language) + "</lang>\n")
	}
	if b.Sequence != "" {
		w.WriteString(`<sequence name="` + xmlEscaper.Replace(b.Sequence) + `"`)
		if b.SequenceNumber != "" {
			w.WriteString(` number="` + xmlEscaper.Replace(b.SequenceNumber) + `"`)
		}
		w.WriteString("/>\n")
	}
	w.WriteString("</title-info>\n</description>\n<body>\n")
	for _, s := range b.Sections {
		fb2Section(&w, s)
	}
	w.WriteString("</body>\n")
	if len(b.Notes) > 0 {
		w.WriteString(`<body name="notes">` + "\n")
		for i, s := range b.Notes {
			fmt.Fprintf(&w, `<section id="n%d">`, i+1)
			fb2SectionContent(&w, s)
			w.WriteString("</section>\n")
		}
		w.WriteString("</body>\n")
	}
	if b.showsPicture() {
		w.WriteString(`<binary id="pic.png" content-type="image/png">` + pictureBase64 + "</binary>\n")
	}
	w.WriteString("</FictionBook>\n")
	return w.String()
}

func fb2Section(w *strings.Builder, s Section) {
	w.WriteString("<section>")
	fb2SectionContent(w, s)
	w.WriteString("</section>\n")
}

func fb2SectionContent(w *strings.Builder, s Section) {
	if s.Title != "" {
		w.WriteString("<title><p>" + xmlEscaper.Replace(s.Title) + "</p></title>\n")
	}
	for _, p := range s.Paragraphs {
		w.WriteString("<p>" + fb2Inline(p) + "</p>\n")
	}
	for _, inner := range s.Sections {
		fb2Section(w, inner)
	}
}

var fb2Marks = strings.NewReplacer(
	emOn, "<emphasis>", emOff, "</emphasis>",
	refOn, `<a l:href="#n1" type="note">`, refOff, "</a>",
	Picture, `<image l:href="#pic.png"/>`,
)

func fb2Inline(p string) string { return fb2Marks.Replace(xmlEscaper.Replace(p)) }

// showsPicture tells whether a paragraph of b shows the picture.
func (b Book) showsPicture() bool {
	var shows func([]Section) bool
	shows = func(ss []Section) bool {
		for _, s := range ss {
			for _, p := range s.Paragraphs {
				if strings.Contains(p, Picture) {
					return true
				}
			}
			if shows(s.Sections) {
				return true
			}
		}
		return false
	}
	return shows(b.Sections) || shows(b.Notes)
}

// A picture of one pixel, as FB2 holds it in base64 and as the file of an
// EPUB.
const pictureBase64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR4nGP4DwAAAQEABRjYTgAAAABJRU5ErkJggg=="

var picturePNG, _ = base64.StdEncoding.DecodeString(pictureBase64)

// ---------------------------------------------------------------------------
// Packing

// Packing is how an FB2 book is packed in its file.
type Packing string

// The ways an FB2 book is packed that the reader reads. An EPUB is packed
// in its own zip archive: see EPUBFiles.
const (
	Plain   Packing = "plain"
	Zipped  Packing = "zip"
	Gzipped Packing = "gzip"
)

// Pack packs the FB2 book fb2 in p, and returns the file and a name for it:
// book.fb2, book.fb2.zip (holding book.fb2) or book.fb2.gz.
func Pack(tb testing.TB, fb2 []byte, p Packing) (data []byte, name string) {
	tb.Helper()
	switch p {
	case Plain:
		return fb2, "book.fb2"
	case Zipped:
		return ZipFiles(tb, []File{{Name: "book.fb2", Content: fb2}}), "book.fb2.zip"
	case Gzipped:
		return Gzip(tb, fb2), "book.fb2.gz"
	}
	tb.Fatalf("Pack: no packing %q", p)
	return nil, ""
}

// File is a file of a zip archive.
type File struct {
	Name    string
	Content []byte
	// Stored is a file that is not compressed: the mimetype of an EPUB, or
	// a file whose bytes a test changes in the archive.
	Stored bool
}

// ZipFiles returns a zip archive of files, in their order.
func ZipFiles(tb testing.TB, files []File) []byte {
	tb.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range files {
		method := zip.Deflate
		if f.Stored {
			method = zip.Store
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: f.Name, Method: method})
		if err != nil {
			tb.Fatal(err)
		}
		if _, err := w.Write(f.Content); err != nil {
			tb.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		tb.Fatal(err)
	}
	return buf.Bytes()
}

// ---------------------------------------------------------------------------
// EPUB

// EPUB returns b as an EPUB 2 book packed as the standard asks: EPUBFiles in
// a zip archive.
func EPUB(tb testing.TB, b Book) []byte {
	tb.Helper()
	return ZipFiles(tb, EPUBFiles(tb, b))
}

// EPUBFiles returns the files of b as an EPUB 2 book, in the order of its
// archive: mimetype first and stored, META-INF/container.xml, the package
// file OEBPS/content.opf, a document per section of the book
// (OEBPS/ch1.xhtml and on), one of the notes (OEBPS/notes.xhtml), the
// picture (OEBPS/pic.png) and the table of contents (OEBPS/nav.xhtml,
// OEBPS/toc.ncx). A test that wants an EPUB packed otherwise changes them
// and packs them with ZipFiles.
func EPUBFiles(tb testing.TB, b Book) []File {
	tb.Helper()
	files := []File{
		{Name: "mimetype", Content: []byte("application/epub+zip"), Stored: true},
		{Name: "META-INF/container.xml", Content: []byte(Container("OEBPS/content.opf"))},
		{Name: "OEBPS/content.opf"},
	}

	var manifest, spine strings.Builder
	item := func(id, href, mediaType, properties string, inSpine bool) {
		fmt.Fprintf(&manifest, `    <item id="%s" href="%s" media-type="%s"%s/>`+"\n", id, href, mediaType, properties)
		if inSpine {
			fmt.Fprintf(&spine, `    <itemref idref="%s"/>`+"\n", id)
		}
	}

	for i, s := range b.Sections {
		name := fmt.Sprintf("ch%d.xhtml", i+1)
		var body strings.Builder
		id := ""
		if b.TOC {
			id = fmt.Sprintf("s%d", i+1)
		}
		epubSection(&body, s, 1, id)
		files = append(files, File{Name: "OEBPS/" + name, Content: []byte(XHTML(s.Title, body.String()))})
		item(fmt.Sprintf("ch%d", i+1), name, "application/xhtml+xml", "", true)
	}
	if len(b.Notes) > 0 {
		var body strings.Builder
		for i, n := range b.Notes {
			fmt.Fprintf(&body, `<h2 id="n%d">%s</h2>`+"\n", i+1, xmlEscaper.Replace(n.Title))
			for _, p := range n.Paragraphs {
				body.WriteString("<p>" + epubInline(p) + "</p>\n")
			}
		}
		files = append(files, File{Name: "OEBPS/notes.xhtml", Content: []byte(XHTML("Notes", body.String()))})
		item("notes", "notes.xhtml", "application/xhtml+xml", "", true)
	}
	if b.showsPicture() {
		files = append(files, File{Name: "OEBPS/pic.png", Content: picturePNG})
		item("pic", "pic.png", "image/png", "", false)
	}
	tocAttr := ""
	if b.TOC {
		files = append(files,
			File{Name: "OEBPS/nav.xhtml", Content: []byte(navDocument(b))},
			File{Name: "OEBPS/toc.ncx", Content: []byte(ncx(b))})
		item("nav", "nav.xhtml", "application/xhtml+xml", ` properties="nav"`, false)
		item("ncx", "toc.ncx", "application/x-dtbncx+xml", "", false)
		tocAttr = ` toc="ncx"`
	}

	files[2].Content = []byte(PackageFile(OPFMetadata(b), manifest.String(), tocAttr, spine.String()))
	return files
}

// Container returns META-INF/container.xml naming the package file opf.
func Container(opf string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="` + opf + `" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>
`
}

// OPFMetadata returns the metadata of b as an EPUB 2 package file holds it:
// each author as a dc:creator with the sort name "Last, First", the series
// as calibre writes it.
func OPFMetadata(b Book) string {
	var m strings.Builder
	m.WriteString("    <dc:title>" + xmlEscaper.Replace(b.Title) + "</dc:title>\n")
	for _, a := range b.Authors {
		name := strings.TrimSpace(a.First + " " + a.Last)
		if name == "" {
			name = a.Nickname
		}
		fileAs := ""
		if a.First != "" && a.Last != "" {
			fileAs = ` opf:file-as="` + xmlEscaper.Replace(a.Last+", "+a.First) + `"`
		}
		m.WriteString(`    <dc:creator opf:role="aut"` + fileAs + ">" + xmlEscaper.Replace(name) + "</dc:creator>\n")
	}
	if b.Language != "" {
		m.WriteString("    <dc:language>" + xmlEscaper.Replace(b.Language) + "</dc:language>\n")
	}
	if b.Genre != "" {
		m.WriteString("    <dc:subject>" + xmlEscaper.Replace(b.Genre) + "</dc:subject>\n")
	}
	if b.Sequence != "" {
		m.WriteString(`    <meta name="calibre:series" content="` + xmlEscaper.Replace(b.Sequence) + `"/>` + "\n")
		if b.SequenceNumber != "" {
			m.WriteString(`    <meta name="calibre:series_index" content="` + xmlEscaper.Replace(b.SequenceNumber) + `"/>` + "\n")
		}
	}
	m.WriteString(`    <dc:identifier id="id">urn:uuid:00000000-0000-4000-8000-000000000129</dc:identifier>` + "\n")
	return m.String()
}

// PackageFile returns an EPUB 2 package file of the given metadata,
// manifest items and spine itemrefs; spineAttr is put into the spine
// element as it is (` toc="ncx"`).
func PackageFile(metadata, manifest, spineAttr, spine string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0" unique-identifier="id">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:opf="http://www.idpf.org/2007/opf">
` + metadata + `  </metadata>
  <manifest>
` + manifest + `  </manifest>
  <spine` + spineAttr + `>
` + spine + `  </spine>
</package>
`
}

// XHTML returns an XHTML document with the title and the content of its
// body.
func XHTML(title, body string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.1//EN" "http://www.w3.org/TR/xhtml11/DTD/xhtml11.dtd">
<html xmlns="http://www.w3.org/1999/xhtml">
<head><title>` + xmlEscaper.Replace(title) + `</title></head>
<body>
` + body + `</body>
</html>
`
}

// The parts below build an EPUB the way a test about the EPUB reader writes
// it by hand: documents whose bodies the test gives as HTML, in an archive
// whose files the test may reorder, rename, drop or damage. Book builds a
// book from what it says; these build one from the bytes a test is about.

// Text returns a compressed file of the archive with content as its bytes.
func Text(name, content string) File {
	return File{Name: name, Content: []byte(content)}
}

// PackageOf returns an EPUB 2 package file of the given metadata whose
// manifest holds the documents docs, XHTML files named relative to the
// package file, and whose spine reads them in that order. Their ids are
// doc0, doc1 and on.
func PackageOf(metadata string, docs ...string) string {
	var manifest, spine strings.Builder
	for i, doc := range docs {
		fmt.Fprintf(&manifest, `    <item id="doc%d" href="%s" media-type="application/xhtml+xml"/>`+"\n", i, doc)
		fmt.Fprintf(&spine, `    <itemref idref="doc%d"/>`+"\n", i)
	}
	return PackageFile(metadata+"\n", manifest.String(), "", spine.String())
}

// OEBPSFiles returns the files of an EPUB of the usual layout, in the order
// of its archive: mimetype first and stored, META-INF/container.xml naming
// OEBPS/content.opf, the package file opf as OEBPS/content.opf, then files,
// each moved into OEBPS.
func OEBPSFiles(opf string, files ...File) []File {
	all := []File{
		{Name: "mimetype", Content: []byte("application/epub+zip"), Stored: true},
		Text("META-INF/container.xml", Container("OEBPS/content.opf")),
		Text("OEBPS/content.opf", opf),
	}
	for _, f := range files {
		f.Name = "OEBPS/" + f.Name
		all = append(all, f)
	}
	return all
}

// OEBPS returns an EPUB of the usual layout: OEBPSFiles in a zip archive.
func OEBPS(tb testing.TB, opf string, files ...File) []byte {
	tb.Helper()
	return ZipFiles(tb, OEBPSFiles(opf, files...))
}

// Bodies returns an EPUB of the given metadata whose documents have the
// given bodies: BodiesFiles in a zip archive.
func Bodies(tb testing.TB, metadata string, bodies ...string) []byte {
	tb.Helper()
	return ZipFiles(tb, BodiesFiles(metadata, bodies...))
}

// BodiesFiles returns the files of an EPUB of the usual layout (OEBPSFiles)
// with the given metadata, whose documents ch1.xhtml, ch2.xhtml and on have
// the given bodies, in reading order.
func BodiesFiles(metadata string, bodies ...string) []File {
	names := make([]string, len(bodies))
	docs := make([]File, len(bodies))
	for i, body := range bodies {
		names[i] = fmt.Sprintf("ch%d.xhtml", i+1)
		docs[i] = Text(names[i], XHTML("", body))
	}
	return OEBPSFiles(PackageOf(metadata, names...), docs...)
}

// Stylesheet returns the XHTML document doc with a link to the stylesheet
// href at the end of its head.
func Stylesheet(doc, href string) string {
	return strings.Replace(doc, "</head>", `<link rel="stylesheet" href="`+href+`"/></head>`, 1)
}

// epubSection writes s at the given depth; with an id, each section inside
// it is a div with the id sectionID(id, k), for a table of contents to
// point at.
func epubSection(w *strings.Builder, s Section, depth int, id string) {
	if s.Title != "" {
		fmt.Fprintf(w, "<h%d>%s</h%d>\n", min(depth, 6), xmlEscaper.Replace(s.Title), min(depth, 6))
	}
	for _, p := range s.Paragraphs {
		w.WriteString("<p>" + epubInline(p) + "</p>\n")
	}
	for k, inner := range s.Sections {
		innerID := ""
		if id != "" {
			innerID = sectionID(id, k)
			fmt.Fprintf(w, "<div id=\"%s\">\n", innerID)
		} else {
			w.WriteString("<div>\n")
		}
		epubSection(w, inner, depth+1, innerID)
		w.WriteString("</div>\n")
	}
}

// sectionID is the id of the k-th section (from 0) inside the section
// with the id id: "s1-2" is the second inside the first chapter.
func sectionID(id string, k int) string { return fmt.Sprintf("%s-%d", id, k+1) }

var epubMarks = strings.NewReplacer(
	emOn, "<em>", emOff, "</em>",
	refOn, `<a href="notes.xhtml#n1">`, refOff, "</a>",
	Picture, `<img src="pic.png" alt=""/>`,
)

func epubInline(p string) string { return epubMarks.Replace(xmlEscaper.Replace(p)) }

// tocEntry is an entry of the table of contents of a book: its title,
// where it points, and the entries inside it.
type tocEntry struct {
	title, href string
	inner       []tocEntry
}

// tocEntries returns the table of contents of b: each chapter at its file,
// and each section inside one at the id epubSection gives it.
func tocEntries(b Book) []tocEntry {
	var entries func(ss []Section, file, id string) []tocEntry
	entries = func(ss []Section, file, id string) []tocEntry {
		var out []tocEntry
		for k, s := range ss {
			f, sid, href := file, "", ""
			if id == "" {
				f, sid = fmt.Sprintf("ch%d.xhtml", k+1), fmt.Sprintf("s%d", k+1)
				href = f
			} else {
				sid = sectionID(id, k)
				href = f + "#" + sid
			}
			out = append(out, tocEntry{title: s.Title, href: href, inner: entries(s.Sections, f, sid)})
		}
		return out
	}
	return entries(b.Sections, "", "")
}

// navDocument returns an EPUB 3 navigation document of the sections of b
// and the sections inside them.
func navDocument(b Book) string {
	var w strings.Builder
	var list func(es []tocEntry)
	list = func(es []tocEntry) {
		w.WriteString("<ol>\n")
		for _, e := range es {
			w.WriteString(`<li><a href="` + e.href + `">` + xmlEscaper.Replace(e.title) + "</a>")
			if len(e.inner) > 0 {
				list(e.inner)
			}
			w.WriteString("</li>\n")
		}
		w.WriteString("</ol>\n")
	}
	list(tocEntries(b))
	return strings.Replace(XHTML("Contents", `<nav epub:type="toc">`+"\n"+w.String()+"</nav>\n"),
		`<html xmlns="http://www.w3.org/1999/xhtml">`,
		`<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops">`, 1)
}

// ncx returns the NCX table of contents of an EPUB 2 book: the sections of
// b and the sections inside them, as the navigation document has them.
func ncx(b Book) string {
	var points strings.Builder
	order := 0
	var write func(es []tocEntry, indent string)
	write = func(es []tocEntry, indent string) {
		for _, e := range es {
			order++
			fmt.Fprintf(&points, `%s<navPoint id="p%d" playOrder="%d"><navLabel><text>%s</text></navLabel><content src="%s"/>`,
				indent, order, order, xmlEscaper.Replace(e.title), e.href)
			if len(e.inner) > 0 {
				points.WriteString("\n")
				write(e.inner, indent+"  ")
				points.WriteString(indent)
			}
			points.WriteString("</navPoint>\n")
		}
	}
	write(tocEntries(b), "    ")
	return `<?xml version="1.0" encoding="UTF-8"?>
<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1">
  <head><meta name="dtb:uid" content="urn:uuid:00000000-0000-4000-8000-000000000129"/></head>
  <docTitle><text>` + xmlEscaper.Replace(b.Title) + `</text></docTitle>
  <navMap>
` + points.String() + `  </navMap>
</ncx>
`
}

// ---------------------------------------------------------------------------
// Damage

// Replace returns data with the first old replaced by new, and fails the
// test if data holds no old: a book that is to be damaged in a place must
// have that place.
func Replace(tb testing.TB, data []byte, old, new string) []byte {
	tb.Helper()
	if !bytes.Contains(data, []byte(old)) {
		tb.Fatalf("Replace: no %q in the book", old)
	}
	return bytes.Replace(data, []byte(old), []byte(new), 1)
}

// CutAfter returns data up to and including the first marker, as a book
// cut off there; it fails the test if data holds no marker.
func CutAfter(tb testing.TB, data []byte, marker string) []byte {
	tb.Helper()
	i := bytes.Index(data, []byte(marker))
	if i < 0 {
		tb.Fatalf("CutAfter: no %q in the book", marker)
	}
	return data[:i+len(marker)]
}

// ---------------------------------------------------------------------------
// Size

// LargeBook is SampleBook with 1,000 sections of 100 paragraphs, about
// 8 MiB of text, emphasis, a link to the notes and a picture now and then,
// and one note: the cost of what a line carries is measured on it (#195).
func LargeBook(tb testing.TB) Book {
	tb.Helper()
	b := SampleBook(tb, Latin)
	b.Sections = nil
	for s := range 1000 {
		sec := Section{Title: fmt.Sprintf("Chapter %d", s+1)}
		for p := range 100 {
			text := Paragraph(tb, Latin, p)
			switch p % 10 {
			case 1:
				text = Em("Some") + " " + text
			case 2:
				text += " " + Ref("[1]")
			case 3:
				text += " " + Picture + " after."
			}
			sec.Paragraphs = append(sec.Paragraphs, text)
		}
		b.Sections = append(b.Sections, sec)
	}
	b.Notes = []Section{{Title: "1", Paragraphs: []string{"The note."}}}
	return b
}

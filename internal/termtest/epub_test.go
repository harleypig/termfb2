//go:build terminal

package termtest

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// EPUB books in the real program (issue #84). How an EPUB becomes text is
// tested in internal/epub; here it is opened, read and left like any book.

// epubParagraphs is the number of paragraphs of each of the two chapters of
// the generated book, and epubLines the number of lines the reader shows for
// it in a terminal of 80 columns: for each chapter the empty line of its
// section, its title, and every paragraph on a line of its own. The first
// chapter has no empty line, as nothing is before it.
const (
	epubParagraphs = 30
	epubLines      = 2*(2+epubParagraphs) - 1
)

// epubFiles returns the files of a small EPUB 2 book, name and content in
// turn: a cover page without text, two chapters, and notes outside the
// reading order.
func epubFiles() []string {
	chapter := func(title string) string {
		var sb strings.Builder
		sb.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<html xmlns="http://www.w3.org/1999/xhtml"><head><title>Not shown</title></head>
<body>
<h1>` + title + `</h1>
`)
		for i := 1; i <= epubParagraphs; i++ {
			fmt.Fprintf(&sb, "<p>%s, <em>paragraph</em> %d.</p>\n", title, i)
		}
		sb.WriteString("</body></html>\n")
		return sb.String()
	}

	return []string{
		"mimetype", "application/epub+zip",
		"META-INF/container.xml", `<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`,
		"OEBPS/content.opf", `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0" unique-identifier="id">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:opf="http://www.idpf.org/2007/opf">
    <dc:identifier id="id">urn:uuid:00000000-0000-4000-8000-000000000084</dc:identifier>
    <dc:title>The Terminal EPUB</dc:title>
    <dc:creator opf:role="aut" opf:file-as="Doe, Jane">Jane Doe</dc:creator>
    <dc:language>en</dc:language>
    <dc:subject>Samples</dc:subject>
    <meta name="calibre:series" content="Terminal Tests"/>
  </metadata>
  <manifest>
    <item id="cover" href="cover.xhtml" media-type="application/xhtml+xml"/>
    <item id="ch1" href="text/ch1.xhtml" media-type="application/xhtml+xml"/>
    <item id="ch2" href="text/ch2.xhtml" media-type="application/xhtml+xml"/>
    <item id="notes" href="text/notes.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine>
    <itemref idref="cover"/>
    <itemref idref="ch1"/>
    <itemref idref="ch2"/>
    <itemref idref="notes" linear="no"/>
  </spine>
</package>`,
		"OEBPS/cover.xhtml", `<html xmlns="http://www.w3.org/1999/xhtml"><head><title>Cover</title></head>
<body><div><img src="cover.jpg" alt="Not shown"/></div></body></html>`,
		"OEBPS/text/ch1.xhtml", chapter("Chapter One"),
		"OEBPS/text/ch2.xhtml", chapter("Chapter Two"),
		"OEBPS/text/notes.xhtml", `<html xmlns="http://www.w3.org/1999/xhtml"><body><p>Not in the reading order.</p></body></html>`,
	}
}

// epubWrite writes a zip archive with the given files, name and content in
// turn, into the directory and returns its path.
func epubWrite(t *testing.T, dir, name string, files ...string) string {
	t.Helper()
	var packed bytes.Buffer
	w := zip.NewWriter(&packed)
	for i := 0; i+1 < len(files); i += 2 {
		f, err := w.Create(files[i])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(files[i+1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, packed.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// epubRecord is what a record of the library says about a book.
type epubRecord struct {
	FilePath, FirstName, LastName, Title, Sequence, Language, Genre string
	LineLast, LineTotal                                             int
}

// epubOnlyRecord reads the only record of the library of a session.
func epubOnlyRecord(t *testing.T, s *Session) epubRecord {
	t.Helper()
	names := s.LibraryRecords()
	if len(names) != 1 {
		t.Fatalf("library records = %v, want one", names)
	}
	data, err := os.ReadFile(filepath.Join(s.ConfDir, "book.db", "books", names[0]))
	if err != nil {
		t.Fatal(err)
	}
	var record epubRecord
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatalf("record %s: %v\n%s", names[0], err, data)
	}
	return record
}

func TestEPUBOpenPageAndQuit(t *testing.T) {
	dir := t.TempDir()
	// The name says nothing about the format; this one says the wrong thing.
	book := epubWrite(t, dir, "terminal.zip", epubFiles()...)
	s := Start(t, Options{Dir: dir}, book)

	// The title line: percent read, line of total, author and title.
	s.WaitTitle(fmt.Sprintf("[1%%] [1/%d] J.Doe - The Terminal EPUB", epubLines))
	text := s.Text()
	if len(text) < 4 {
		t.Fatalf("the window has %d lines of text:\n%s", len(text), strings.Join(text, "\n"))
	}
	// The cover page left nothing: the book begins with the first chapter,
	// its title in the middle of the first line, with no empty line before.
	if got, want := text[0], strings.Repeat(" ", (78-len("Chapter One"))/2)+"Chapter One"; got != want {
		t.Errorf("first line of text = %q, want the centred title %q", got, want)
	}
	for i, want := range []string{"  Chapter One, paragraph 1.", "  Chapter One, paragraph 2."} {
		if got := text[1+i]; got != want {
			t.Errorf("line %d of text = %q, want %q", 2+i, got, want)
		}
	}
	if joined := strings.Join(text, "\n"); strings.ContainsAny(joined, "{}<>") || strings.Contains(joined, "Not shown") {
		t.Errorf("tags or text of the head are on the screen:\n%s", joined)
	}

	// One page down: the last visible line becomes the first.
	page := len(text) - 1
	lastVisible := text[len(text)-1]
	s.Press("PageDown")
	s.WaitTitle(fmt.Sprintf("[%d/%d]", 1+page, epubLines))
	text = s.Text()
	if got := text[0]; got != lastVisible {
		t.Errorf("after a page down the first line is %q, want the line that was last: %q", got, lastVisible)
	}
	// The second chapter, which was another file of the book, follows the
	// first like a section of an FB2 book: an empty line and its title.
	border := strings.Join([]string{
		"  Chapter One, paragraph 30.",
		"",
		strings.Repeat(" ", (78-len("Chapter Two"))/2) + "Chapter Two",
		"  Chapter Two, paragraph 1.",
	}, "\n")
	if joined := strings.Join(text, "\n"); !strings.Contains(joined, border) {
		t.Errorf("the end of the first chapter and the beginning of the second are not on the screen:\n%s", joined)
	}

	// To the end of the book and a page back.
	s.Press("PageDown")
	s.WaitTitle(fmt.Sprintf("[%d/%d]", 1+2*page, epubLines))
	// the last line of the book, epubLines-1, is on the row of its own
	// distance from the top line
	if text = s.Text(); text[epubLines-1-2*page] != "  Chapter Two, paragraph 30." {
		t.Errorf("row %d of the text is %q, want the last paragraph of the book", epubLines-2*page, text[epubLines-1-2*page])
	}
	s.Press("PageUp")
	s.WaitTitle(fmt.Sprintf("[%d/%d]", 1+page, epubLines))

	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stderr := s.Stderr(); stderr != "" {
		t.Errorf("standard error is not empty:\n%s", stderr)
	}
	if screen := strings.Join(s.Screen(), "\n"); strings.ContainsAny(screen, "╔║╚") {
		t.Errorf("the frame is still on the screen after the program ended:\n%s", screen)
	}

	// What was read is saved, and the library knows the book by what its
	// package file says.
	gotBook, line, total := s.LastFile()
	if gotBook != book || line != page || total != epubLines {
		t.Errorf("last file = %q %d/%d, want %q %d/%d", gotBook, line, total, book, page, epubLines)
	}
	record := epubOnlyRecord(t, s)
	want := epubRecord{
		FilePath: book, FirstName: "Jane", LastName: "Doe", Title: "The Terminal EPUB",
		Sequence: "Terminal Tests", Language: "en", Genre: "Samples",
		LineLast: page, LineTotal: epubLines,
	}
	if record != want {
		t.Errorf("library record = %+v\nwant             %+v", record, want)
	}

	// Started again without a book, the reader goes on where it was.
	again := Start(t, Options{Dir: dir, ConfDir: s.ConfDir})
	again.WaitTitle(fmt.Sprintf("[%d/%d] J.Doe - The Terminal EPUB", 1+page, epubLines))
	if got := again.Text()[0]; got != lastVisible {
		t.Errorf("after a restart the first line is %q, want %q", got, lastVisible)
	}
	if code := again.Quit(); code != 0 {
		t.Errorf("exit code of the second run = %d, want 0", code)
	}
}

// The library dialog shows an EPUB with its author, title and series, and
// opens it.
func TestEPUBInTheLibrary(t *testing.T) {
	dir := t.TempDir()
	epub := epubWrite(t, dir, "terminal.epub", epubFiles()...)

	// The EPUB is opened once, so that the library has it.
	first := Start(t, Options{Dir: dir}, epub)
	first.WaitTitle("The Terminal EPUB")
	if code := first.Quit(); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}

	// Then an FB2 book is read, and the EPUB opened from the library. The
	// terminal is wide enough for all the columns.
	s := Start(t, Options{Cols: 200, Rows: 24, Dir: dir, ConfDir: first.ConfDir}, Book(t, dir, "english.fb2"))
	s.WaitTitle("The Golden Sample")
	s.Press("F2")
	s.WaitTitle("Book list")
	screen := strings.Join(s.WaitFor("The Terminal EPUB"), "\n")
	for _, want := range []string{"Doe, Jane", "The Terminal EPUB", "│Terminal", "The Golden Sample"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the library does not show %q:\n%s", want, screen)
		}
	}

	// The filter leaves the EPUB as the only book, and so the selected one.
	s.Type("terminal")
	screen = strings.Join(s.WaitTitle("[terminal]"), "\n")
	if strings.Contains(screen, "The Golden Sample") || !strings.Contains(screen, "The Terminal EPUB") {
		t.Errorf("the filter did not leave the EPUB alone:\n%s", screen)
	}
	s.Press("Enter")
	s.WaitTitle(fmt.Sprintf("[1/%d] J.Doe - The Terminal EPUB", epubLines))

	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if gotBook, _, total := s.LastFile(); gotBook != epub || total != epubLines {
		t.Errorf("last file = %q with %d lines, want %q with %d", gotBook, total, epub, epubLines)
	}
}

// An EPUB that cannot be read, and files of formats the reader does not
// know, are reported before the terminal UI starts.
func TestEPUBAndOtherFormatsThatCannotBeRead(t *testing.T) {
	const encryption = `<?xml version="1.0"?>
<encryption xmlns="urn:oasis:names:tc:opendocument:xmlns:container" xmlns:enc="http://www.w3.org/2001/04/xmlenc#">
  <enc:EncryptedData>
    <enc:EncryptionMethod Algorithm="http://www.w3.org/2001/04/xmlenc#aes128-cbc"/>
    <enc:CipherData><enc:CipherReference URI="OEBPS/text/ch1.xhtml"/></enc:CipherData>
  </enc:EncryptedData>
</encryption>`

	write := func(name string, content []byte) func(t *testing.T, dir string) string {
		return func(t *testing.T, dir string) string {
			path := filepath.Join(dir, name)
			if err := os.WriteFile(path, content, 0o644); err != nil {
				t.Fatal(err)
			}
			return path
		}
	}

	tests := []struct {
		name   string
		make   func(t *testing.T, dir string) string
		reason string
	}{
		{
			name: "EPUB with DRM",
			make: func(t *testing.T, dir string) string {
				return epubWrite(t, dir, "bought.epub", append(epubFiles(), "META-INF/encryption.xml", encryption)...)
			},
			reason: "the EPUB is protected with DRM and cannot be read",
		},
		{
			name: "EPUB without a package file",
			make: func(t *testing.T, dir string) string {
				return epubWrite(t, dir, "hollow.epub", epubFiles()[:4]...)
			},
			reason: "the EPUB has no package file",
		},
		{
			name: "EPUB without text",
			make: func(t *testing.T, dir string) string {
				files := epubFiles()
				for i := 0; i < len(files); i += 2 {
					if strings.HasSuffix(files[i], ".xhtml") {
						files[i+1] = `<html><body><img src="page.png"/></body></html>`
					}
				}
				return epubWrite(t, dir, "pictures.epub", files...)
			},
			reason: "no EPUB text found",
		},
		{
			name: "archive that is neither",
			make: func(t *testing.T, dir string) string {
				return epubWrite(t, dir, "papers.zip", "readme.txt", "Nothing to read.\n")
			},
			reason: "the archive holds no .fb2 file and is not an EPUB book",
		},
		{
			name:   "PDF",
			make:   write("paper.pdf", []byte("%PDF-1.7\n1 0 obj\n<< /Type /Catalog >>\nendobj\n")),
			reason: "it is a PDF document; termfb2 reads FB2 and EPUB books",
		},
		{
			name:   "DjVu",
			make:   write("scan.djvu", []byte("AT&TFORM\x00\x00\x00\x20DJVUINFO")),
			reason: "it is a DjVu document; termfb2 reads FB2 and EPUB books",
		},
		{
			name:   "Kindle",
			make:   write("book.azw3", append(bytes.Repeat([]byte{0}, 60), "BOOKMOBI\x00\x00\x00\x00"...)),
			reason: "it is a Kindle book (MOBI or AZW); termfb2 reads FB2 and EPUB books",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			path := test.make(t, dir)
			s := Start(t, Options{Dir: dir}, path)

			if code := s.WaitExit(); code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			if got, want := s.Stderr(), "termfb2: cannot open book "+path+": "+test.reason+"\n"; got != want {
				t.Errorf("standard error = %q, want %q", got, want)
			}
			if screen := strings.Join(s.Screen(), "\n"); strings.ContainsAny(screen, "╔║╚") {
				t.Errorf("the UI was drawn:\n%s", screen)
			}
			if records := s.LibraryRecords(); len(records) != 0 {
				t.Errorf("library records = %v, want none", records)
			}
		})
	}
}

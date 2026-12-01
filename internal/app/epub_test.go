package app

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	cf "github.com/harleypig/termfb2/internal/config"
	"github.com/harleypig/termfb2/internal/epub"
	fbutils "github.com/harleypig/termfb2/internal/fb2text"
)

// Which parser reads a file is decided by what is in the file, in ReadBook.

const epubContainer = `<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`

const epubPackage = `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:opf="http://www.idpf.org/2007/opf">
    <dc:title>An EPUB Sample</dc:title>
    <dc:creator opf:file-as="Roe, Richard">Richard Roe</dc:creator>
    <dc:language>en</dc:language>
    <dc:subject>Samples</dc:subject>
    <meta name="calibre:series" content="EPUB Samples"/>
  </metadata>
  <manifest>
    <item id="ch1" href="ch1.xhtml" media-type="application/xhtml+xml"/>
    <item id="ch2" href="ch2.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine><itemref idref="ch1"/><itemref idref="ch2"/></spine>
</package>`

var epubInfo = fbutils.BookInfo{
	FirstName: "Richard", LastName: "Roe", Title: "An EPUB Sample",
	Sequence: "EPUB Samples", Language: "en", Genre: "Samples",
}

func epubPage(body string) string {
	return `<?xml version="1.0" encoding="UTF-8"?><html xmlns="http://www.w3.org/1999/xhtml"><head><title>x</title></head><body>` +
		body + `</body></html>`
}

// writeArchive creates a zip archive with the given files, name and content
// in turn, and returns its path.
func writeArchive(t *testing.T, name string, files ...string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i := 0; i+1 < len(files); i += 2 {
		w, err := zw.Create(files[i])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(files[i+1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return writeFile(t, name, buf.Bytes())
}

// writeEPUB creates an EPUB with the two chapters given as the content of
// their bodies, and more files if wanted.
func writeEPUB(t *testing.T, name, chapter1, chapter2 string, more ...string) string {
	t.Helper()
	files := []string{
		"mimetype", "application/epub+zip",
		"META-INF/container.xml", epubContainer,
		"OEBPS/content.opf", epubPackage,
		"OEBPS/ch1.xhtml", epubPage(chapter1),
		"OEBPS/ch2.xhtml", epubPage(chapter2),
	}
	return writeArchive(t, name, append(files, more...)...)
}

const (
	epubChapter1 = `<h1>Chapter One</h1><p>The first paragraph of an EPUB, which is long enough to be wrapped in a narrow window.</p>`
	epubChapter2 = `<h1>Chapter Two</h1><p>The <em>last</em> paragraph.</p>`
)

func TestReadEPUB(t *testing.T) {
	// The name of the file says nothing: an EPUB is one by its content.
	for _, name := range []string{"book.epub", "book.zip", "book.fb2", "book", "book.EPUB.bak"} {
		t.Run(name, func(t *testing.T) {
			path := writeEPUB(t, name, epubChapter1, epubChapter2)
			book, err := ReadBook(path)
			if err != nil {
				t.Fatal(err)
			}
			if book.FileName != path || book.Info != epubInfo {
				t.Errorf("file %q, info %+v; want %q, %+v", book.FileName, book.Info, path, epubInfo)
			}

			s := &Session{}
			if err := s.setBook(book, 40); err != nil {
				t.Fatal(err)
			}
			want := []string{
				"",
				"              Chapter One               ",
				"  The first paragraph of an EPUB, which",
				"is long enough to be wrapped in a",
				"narrow window.",
				"",
				"              Chapter Two               ",
				"  The last paragraph.",
			}
			if !reflect.DeepEqual(s.lines, want) {
				t.Errorf("lines:\n%q\nwant:\n%q", s.lines, want)
			}
			if s.book.Info != epubInfo {
				t.Errorf("info = %+v, want %+v", s.book.Info, epubInfo)
			}

			// In one step it is the same.
			opened := &Session{conf: cf.Config{Justify: true}}
			if err := opened.openBook(path, 40); err != nil {
				t.Fatal(err)
			}
			if len(opened.lines) != len(want) || opened.book.Info != epubInfo {
				t.Errorf("openBook: %d lines, info %+v", len(opened.lines), opened.book.Info)
			}
		})
	}
}

// A zip archive is an EPUB or a packed FB2 book, and each goes to its parser.
func TestZipIsEPUBOrFB2(t *testing.T) {
	sample, err := os.ReadFile(sampleBook)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("zipped FB2", func(t *testing.T) {
		book, err := ReadBook(writeArchive(t, "book.zip", "readme.txt", "x", "sample.fb2", string(sample)))
		if err != nil {
			t.Fatal(err)
		}
		checkSampleInfo(t, book.Info)
	})

	t.Run("zipped FB2 called .epub", func(t *testing.T) {
		book, err := ReadBook(writeArchive(t, "book.epub", "sample.fb2", string(sample)))
		if err != nil {
			t.Fatal(err)
		}
		checkSampleInfo(t, book.Info)
	})

	t.Run("EPUB that holds an FB2 file", func(t *testing.T) {
		book, err := ReadBook(writeEPUB(t, "both.zip", epubChapter1, epubChapter2, "extra/sample.fb2", string(sample)))
		if err != nil {
			t.Fatal(err)
		}
		if book.Info != epubInfo {
			t.Errorf("info = %+v, want the one of the EPUB", book.Info)
		}
	})

	t.Run("neither", func(t *testing.T) {
		path := writeArchive(t, "papers.zip", "readme.txt", "Nothing to read.", "content.opf.txt", "x")
		_, err := ReadBook(path)
		if want := "cannot open book " + path + ": the archive holds no .fb2 file and is not an EPUB book"; err == nil || err.Error() != want {
			t.Errorf("error = %v, want %q", err, want)
		}
		if !errors.Is(err, fbutils.ErrNoBookInArchive) {
			t.Errorf("error %v is not ErrNoBookInArchive", err)
		}
	})

	t.Run("gzipped FB2", func(t *testing.T) {
		book, err := ReadBook(writeGzip(t, "sample.fb2.gz", sample))
		if err != nil {
			t.Fatal(err)
		}
		checkSampleInfo(t, book.Info)
	})
}

func TestReadEPUBErrors(t *testing.T) {
	encryption := `<encryption xmlns="urn:oasis:names:tc:opendocument:xmlns:container" xmlns:enc="http://www.w3.org/2001/04/xmlenc#">
		<enc:EncryptedData><enc:EncryptionMethod Algorithm="http://www.w3.org/2001/04/xmlenc#aes128-cbc"/>
		<enc:CipherData><enc:CipherReference URI="OEBPS/ch1.xhtml"/></enc:CipherData></enc:EncryptedData></encryption>`

	tests := []struct {
		name string
		path string
		want string
		is   error
	}{
		{"no text", writeEPUB(t, "pictures.epub", `<img src="a.png"/>`, ``), ": no EPUB text found", nil},
		{"DRM", writeEPUB(t, "bought.epub", "\x8f\x02\x91", "\x00\x13", "META-INF/encryption.xml", encryption),
			": the EPUB is protected with DRM and cannot be read", epub.ErrDRM},
		{"no package file", writeArchive(t, "empty.epub", "mimetype", "application/epub+zip", "META-INF/container.xml", epubContainer),
			": the EPUB has no package file", epub.ErrNoPackage},
		{"nothing to read", writeArchive(t, "nospine.epub", "META-INF/container.xml", epubContainer,
			"OEBPS/content.opf", `<package><metadata/><manifest/><spine/></package>`),
			": the EPUB names no documents to read", epub.ErrNoSpine},
		{"all documents are missing", writeArchive(t, "hollow.epub", "META-INF/container.xml", epubContainer, "OEBPS/content.opf", epubPackage),
			": the book is damaged: the EPUB lacks the document ch1.xhtml", nil},
		{"damaged package file", writeArchive(t, "cut.epub", "META-INF/container.xml", epubContainer,
			"OEBPS/content.opf", epubPackage[:strings.Index(epubPackage, "</manifest>")], "OEBPS/ch1.xhtml", epubPage(epubChapter1)),
			"", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			book, err := ReadBook(tt.path)
			if err == nil || book != nil {
				t.Fatalf("book %v, error %v; want no book and an error", book, err)
			}
			if !strings.HasPrefix(err.Error(), "cannot open book "+tt.path+": ") {
				t.Errorf("error %q does not name the file", err)
			}
			if !strings.HasSuffix(err.Error(), tt.want) {
				t.Errorf("error %q, want it to end with %q", err, tt.want)
			}
			if tt.is != nil && !errors.Is(err, tt.is) {
				t.Errorf("error %v is not %v", err, tt.is)
			}

			// The book that is open stays.
			s := &Session{book: Book{Info: fbutils.BookInfo{Title: "Current"}}, lines: []string{"first"}}
			if err := s.openBook(tt.path, 40); err == nil {
				t.Error("openBook: no error")
			}
			if s.book.Info.Title != "Current" || len(s.lines) != 1 {
				t.Errorf("the current book was changed: %+v, %q", s.book.Info, s.lines)
			}
		})
	}

	// A damaged EPUB with some text is read with what there is, like a
	// damaged FB2 book.
	t.Run("a document is missing", func(t *testing.T) {
		path := writeArchive(t, "holed.epub", "META-INF/container.xml", epubContainer,
			"OEBPS/content.opf", epubPackage, "OEBPS/ch2.xhtml", epubPage(epubChapter2))
		book, err := ReadBook(path)
		if err != nil {
			t.Fatalf("a damaged book with text was refused: %v", err)
		}
		if book.Info != epubInfo {
			t.Errorf("info = %+v, want %+v", book.Info, epubInfo)
		}
		s := &Session{}
		if err := s.setBook(book, 40); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(s.lines, "\n"); !strings.Contains(got, "Chapter Two") || strings.Contains(got, "Chapter One") {
			t.Errorf("lines:\n%s", got)
		}
	})
}

// Files of other book formats are named as what they are.
func TestReadBookOtherFormats(t *testing.T) {
	mobi := append(bytes.Repeat([]byte{0}, 60), "BOOKMOBI and the rest of the book"...)
	copy(mobi, "A_Book_Title")

	tests := []struct {
		name    string
		path    string
		format  string
		message string
	}{
		{"PDF", writeFile(t, "paper.pdf", []byte("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n1 0 obj\n")), "a PDF document",
			": it is a PDF document; termfb2 reads FB2 and EPUB books"},
		{"PDF called .fb2", writeFile(t, "paper.fb2", []byte("%PDF-1.4")), "a PDF document", ""},
		{"DjVu", writeFile(t, "scan.djvu", []byte("AT&TFORM\x00\x00\x10\x00DJVMDIRM")), "a DjVu document",
			": it is a DjVu document; termfb2 reads FB2 and EPUB books"},
		{"MOBI", writeFile(t, "book.mobi", mobi), "a Kindle book (MOBI or AZW)",
			": it is a Kindle book (MOBI or AZW); termfb2 reads FB2 and EPUB books"},
		{"AZW3 called .epub", writeFile(t, "book.epub", mobi), "a Kindle book (MOBI or AZW)", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			book, err := ReadBook(tt.path)
			var unsupported *UnsupportedFormatError
			if book != nil || !errors.As(err, &unsupported) {
				t.Fatalf("book %v, error %v; want no book and an UnsupportedFormatError", book, err)
			}
			if unsupported.Format != tt.format {
				t.Errorf("format = %q, want %q", unsupported.Format, tt.format)
			}
			if !strings.HasPrefix(err.Error(), "cannot open book "+tt.path+": ") || !strings.HasSuffix(err.Error(), tt.message) {
				t.Errorf("error %q, want the file and %q", err, tt.message)
			}
		})
	}

	// What only looks like one of them at a glance stays what it was.
	for name, content := range map[string]string{
		"PDF not at the beginning": " %PDF-1.4",
		"short":                    "%PDF",
		"MOBI at another place":    strings.Repeat("x", 59) + "BOOKMOBI",
		"MOBI cut off":             strings.Repeat("x", 60) + "BOOKMOB",
		"DjVu misspelt":            "AT_TFORM",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ReadBook(writeFile(t, "file.bin", []byte(content)))
			if err == nil || !strings.HasSuffix(err.Error(), ": no FB2 text found") {
				t.Errorf("error = %v, want no FB2 text found", err)
			}
		})
	}
}

func TestSniff(t *testing.T) {
	if isZip, other := sniff(writeFile(t, "a.zip", []byte("PK\x03\x04"))); !isZip || other != "" {
		t.Errorf("zip: %v, %q", isZip, other)
	}
	if isZip, other := sniff(writeFile(t, "empty", nil)); isZip || other != "" {
		t.Errorf("empty file: %v, %q", isZip, other)
	}
	// A file that cannot be opened is nothing in particular: the parser
	// reports it.
	if isZip, other := sniff(t.TempDir() + "/missing"); isZip || other != "" {
		t.Errorf("missing file: %v, %q", isZip, other)
	}
}

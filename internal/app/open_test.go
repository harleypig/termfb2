package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"

	cf "github.com/harleypig/termreader/internal/config"
	fbutils "github.com/harleypig/termreader/internal/fb2text"
	"github.com/harleypig/termreader/internal/testsupport"
)

// writeZip creates a zip archive with one member and returns its path.
func writeZip(t *testing.T, name, member string, content []byte) string {
	t.Helper()
	return testsupport.TempFile(t, name, testsupport.Zip(t, member, string(content)))
}

func TestCheckBookFile(t *testing.T) {
	if err := CheckBookFile(""); !errors.Is(err, ErrNoBook) {
		t.Errorf("empty name: error = %v, want ErrNoBook", err)
	}

	if err := CheckBookFile(sampleBook); err != nil {
		t.Errorf("sample book: error = %v, want none", err)
	}

	// The content is not checked: any readable file passes.
	if err := CheckBookFile(testsupport.TempFile(t, "notes.txt", []byte("text"))); err != nil {
		t.Errorf("text file: error = %v, want none", err)
	}

	missing := filepath.Join(t.TempDir(), "missing.fb2")
	err := CheckBookFile(missing)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing file: error = %v, want one that reports a missing file", err)
	}
	if errors.Is(err, ErrNoBook) {
		t.Error("missing file: error is ErrNoBook, want a file error")
	}
	if msg := err.Error(); !strings.HasPrefix(msg, "cannot open book "+missing+": ") {
		t.Errorf("missing file: message %q does not name the book", msg)
	}

	dir := t.TempDir()
	err = CheckBookFile(dir)
	if err == nil {
		t.Fatal("directory: no error")
	}
	if want := "cannot open book " + dir + ": it is a directory"; err.Error() != want {
		t.Errorf("directory: message %q, want %q", err.Error(), want)
	}
}

func TestCheckBookFileUnreadable(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file permission bits do not make a file unreadable on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root can read any file")
	}

	p := testsupport.TempFile(t, "secret.fb2", []byte("<FictionBook/>"))
	if err := os.Chmod(p, 0); err != nil {
		t.Fatal(err)
	}
	if err := CheckBookFile(p); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("error = %v, want a permission error", err)
	}
}

func TestOpenBookErrors(t *testing.T) {
	sample, err := os.ReadFile(sampleBook)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name  string
		path  string
		width int
		// text the error message must end with; empty if it depends on the
		// operating system
		want string
	}{
		{"no file name", "", 40, ""},
		{"missing file", filepath.Join(t.TempDir(), "missing.fb2"), 40, ""},
		{"directory", t.TempDir(), 40, ": it is a directory"},
		{"empty file", testsupport.TempFile(t, "empty.fb2", nil), 40, ": no FB2 text found"},
		{"plain text", testsupport.TempFile(t, "notes.txt", []byte("Just some notes.\nNot a book.\n")), 40, ": no FB2 text found"},
		{"binary data", testsupport.TempFile(t, "data.fb2", []byte{0x00, 0xff, 0x10, 0x80, 0x00, 0x7f}), 40, ""},
		{"other XML", testsupport.TempFile(t, "page.fb2", []byte(`<html><p>Not a book</p></html>`)), 40, ": no FB2 text found"},
		{"FB2 without text", testsupport.TempFile(t, "blank.fb2", []byte(
			`<FictionBook><description><title-info><book-title>Blank</book-title></title-info></description><body></body></FictionBook>`)),
			40, ": no FB2 text found"},
		{"gzip without content", testsupport.TempFile(t, "book.fb2.gz", []byte{0x1f, 0x8b, 0x08, 0, 0, 0, 0, 0, 0, 0xff}), 40, ""},
		{"gzip of something else", writeGzip(t, "notes.gz", []byte("no book here")), 40, ": no FB2 text found"},
		{"broken zip", testsupport.TempFile(t, "broken.zip", []byte("PK\x03\x04 this is not an archive")), 40, ": zip: not a valid zip file"},
		{"zip without an .fb2", writeZip(t, "notes.zip", "notes.txt", []byte("no book here")), 40, ": the archive holds no .fb2 file and is not an EPUB book"},
		{"reader too narrow", sampleBook, 10, ": the text width is less than 20 characters"},
		{"zipped book, reader too narrow", writeZip(t, "sample.zip", "sample.fb2", sample), 10, ": the text width is less than 20 characters"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// A book is open already: a failure must leave it alone.
			s := &Session{
				book:  Book{Info: fbutils.BookInfo{Title: "Current"}},
				lines: rowsOf("first", "second"),
			}

			err := s.openBook(tt.path, tt.width)
			if err == nil {
				t.Fatal("openBook returned no error")
			}
			if tt.want != "" && !strings.HasSuffix(err.Error(), tt.want) {
				t.Errorf("error = %q, want it to end with %q", err, tt.want)
			}
			if tt.path != "" && !strings.Contains(err.Error(), tt.path) {
				t.Errorf("error = %q, want it to name the file %q", err, tt.path)
			}
			if s.book.Info.Title != "Current" || !reflect.DeepEqual(texts(s.lines), []string{"first", "second"}) {
				t.Errorf("the current book was changed: info %+v, lines %q", s.book.Info, texts(s.lines))
			}
		})
	}
}

// Damaged FB2 must never take the application down: the result is either an
// error or the text that could be read.
func TestOpenBookMalformed(t *testing.T) {
	const head = `<?xml version="1.0" encoding="utf-8"?><FictionBook><description><title-info>` +
		`<book-title>Broken</book-title></title-info></description><body><section>`

	tests := []struct {
		name    string
		content string
	}{
		{"truncated", head + `<p>The text stops in the mid`},
		{"wrong end tag", head + `<p>Some text</section></body></FictionBook>`},
		{"end tag without start", `</p></section>` + head + `<p>Some text</p></section></body></FictionBook>`},
		{"only end tags", `</FictionBook></body></p>`},
		{"unclosed emphasis", head + `<p>Some <emphasis>text</p></section></body></FictionBook>`},
		{"unknown encoding", `<?xml version="1.0" encoding="no-such-charset"?><FictionBook><body><section><p>Text</p></section></body></FictionBook>`},
		{"broken attribute", head + `<p id=>Some text</p></section></body></FictionBook>`},
		{"epigraph only", `<FictionBook><body><epigraph><p>Epigraph</p><text-author>Somebody</text-author></epigraph></body></FictionBook>`},
		{"title only", `<FictionBook><body><title><p>Title</p></title></body></FictionBook>`},
		{"nested bodies", `<FictionBook><body><body><section><p>Text</p></section></body></body></FictionBook>`},
	}

	for _, tt := range tests {
		for _, width := range []int{20, 40} {
			t.Run(tt.name, func(t *testing.T) {
				s := &Session{}
				err := s.openBook(testsupport.TempFile(t, "broken.fb2", []byte(tt.content)), width)
				if err != nil {
					if len(s.lines) != 0 {
						t.Errorf("error %q, but %d lines were loaded", err, len(s.lines))
					}
					return
				}
				if len(s.lines) == 0 {
					t.Error("no error and no lines: an empty book was loaded")
				}
			})
		}
	}
}

func writeGzip(t *testing.T, name string, content []byte) string {
	t.Helper()
	return testsupport.TempFile(t, name, testsupport.Gzip(t, content))
}

// A book can be packed with zip or gzip, whatever the file is called.
func TestOpenBookPacked(t *testing.T) {
	sample, err := os.ReadFile(sampleBook)
	if err != nil {
		t.Fatal(err)
	}
	plain := &Session{}
	if err := plain.openBook(sampleBook, 40); err != nil {
		t.Fatal(err)
	}

	for name, path := range map[string]string{
		"zip":  writeZip(t, "sample.zip", "sample.fb2", sample),
		"gzip": writeGzip(t, "sample.fb2.gz", sample),
	} {
		t.Run(name, func(t *testing.T) {
			s := &Session{}
			if err := s.openBook(path, 40); err != nil {
				t.Fatal(err)
			}
			checkSampleInfo(t, s.book.Info)
			if !reflect.DeepEqual(s.lines, plain.lines) {
				t.Errorf("the packed book has %d lines, the plain one %d, or they differ", len(s.lines), len(plain.lines))
			}
		})
	}
}

// A damaged book is opened with the text that could be read; without any
// text the damage is reported.
func TestOpenBookDamaged(t *testing.T) {
	const head = `<FictionBook><description><title-info><book-title>Broken</book-title></title-info></description><body><section>`

	s := &Session{}
	err := s.openBook(testsupport.TempFile(t, "cut.fb2", []byte(head+`<p>First paragraph.</p><p>The text stops in the mid`)), 40)
	if err != nil {
		t.Fatalf("a book with readable text was refused: %v", err)
	}
	if s.book.Info.Title != "Broken" || !strings.Contains(strings.Join(texts(s.lines), " "), "First paragraph.") {
		t.Errorf("title %q, lines %q; want what was read before the damage", s.book.Info.Title, texts(s.lines))
	}

	path := testsupport.TempFile(t, "cut-early.fb2", []byte(`<FictionBook><description><title-info><book-title>Brok`))
	err = s.openBook(path, 40)
	if err == nil {
		t.Fatal("a damaged book without text was opened")
	}
	if !strings.Contains(err.Error(), "the book is damaged") || !strings.Contains(err.Error(), path) {
		t.Errorf("error = %q, want it to name the file and say that the book is damaged", err)
	}
}

func TestBookLine(t *testing.T) {
	s := &Session{lines: rowsOf("first", "second")}
	tests := []struct {
		ind  int
		want string
	}{
		{0, "first"},
		{1, "second"},
		{2, ""},
		{100, ""},
		{-1, ""},
	}
	for _, tt := range tests {
		if got := s.BookLine(tt.ind); got != tt.want {
			t.Errorf("BookLine(%d) = %q, want %q", tt.ind, got, tt.want)
		}
	}

	// No book at all.
	if got := (&Session{}).BookLine(0); got != "" {
		t.Errorf("BookLine without a book = %q, want empty", got)
	}
}

func TestOpenBook(t *testing.T) {
	s := &Session{}
	if err := s.openBook(sampleBook, 40); err != nil {
		t.Fatalf("openBook: %v", err)
	}
	checkSampleInfo(t, s.book.Info)
	if len(s.lines) == 0 {
		t.Fatal("openBook produced no lines")
	}
	for i, line := range s.lines {
		if n := utf8.RuneCountInString(line.Text); n > 40 {
			t.Errorf("line %d is %d runes wide, want at most 40", i, n)
		}
	}
	plain := s.lines

	// The justify option is passed on to the formatter.
	s = &Session{conf: cf.Config{Justify: true}}
	if err := s.openBook(sampleBook, 40); err != nil {
		t.Fatalf("openBook: %v", err)
	}
	if reflect.DeepEqual(s.lines, plain) {
		t.Error("justified text is identical to plain text")
	}

	// A narrower reader needs more lines.
	s = &Session{}
	if err := s.openBook(sampleBook, 25); err != nil {
		t.Fatalf("openBook: %v", err)
	}
	if len(s.lines) <= len(plain) {
		t.Errorf("width 25 gives %d lines, width 40 gives %d; want more for the narrower width",
			len(s.lines), len(plain))
	}

	// A book that cannot be read is an error and the previous book stays.
	narrow := s.lines
	if err := s.openBook(filepath.Join(t.TempDir(), "missing.fb2"), 40); err == nil {
		t.Error("openBook of a missing book returned no error")
	}
	if !reflect.DeepEqual(s.lines, narrow) {
		t.Errorf("missing book changed the lines of the current book")
	}
	checkSampleInfo(t, s.book.Info)
}

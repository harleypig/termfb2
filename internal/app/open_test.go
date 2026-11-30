package app

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	cf "github.com/harleypig/termfb2/internal/config"
	fbutils "github.com/harleypig/termfb2/internal/fb2text"
)

// writeFile creates a file with the given content in a temporary directory
// and returns its path.
func writeFile(t *testing.T, name string, content []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, content, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// writeZip creates a zip archive with one member and returns its path.
func writeZip(t *testing.T, name, member string, content []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create(member)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCheckBookFile(t *testing.T) {
	if err := CheckBookFile(""); !errors.Is(err, ErrNoBook) {
		t.Errorf("empty name: error = %v, want ErrNoBook", err)
	}

	if err := CheckBookFile(sampleBook); err != nil {
		t.Errorf("sample book: error = %v, want none", err)
	}

	// The content is not checked: any readable file passes.
	if err := CheckBookFile(writeFile(t, "notes.txt", []byte("text"))); err != nil {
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

	p := writeFile(t, "secret.fb2", []byte("<FictionBook/>"))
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
		{"empty file", writeFile(t, "empty.fb2", nil), 40, ": no FB2 text found"},
		{"plain text", writeFile(t, "notes.txt", []byte("Just some notes.\nNot a book.\n")), 40, ": no FB2 text found"},
		{"binary data", writeFile(t, "data.fb2", []byte{0x00, 0xff, 0x10, 0x80, 0x00, 0x7f}), 40, ""},
		{"other XML", writeFile(t, "page.fb2", []byte(`<html><p>Not a book</p></html>`)), 40, ": no FB2 text found"},
		{"FB2 without text", writeFile(t, "blank.fb2", []byte(
			`<FictionBook><description><title-info><book-title>Blank</book-title></title-info></description><body></body></FictionBook>`)),
			40, ": no FB2 text found"},
		{"gzip without content", writeFile(t, "book.fb2.gz", []byte{0x1f, 0x8b, 0x08, 0, 0, 0, 0, 0, 0, 0xff}), 40, ""},
		{"gzip of something else", writeGzip(t, "notes.gz", []byte("no book here")), 40, ": no FB2 text found"},
		{"broken zip", writeFile(t, "broken.zip", []byte("PK\x03\x04 this is not an archive")), 40, ": zip: not a valid zip file"},
		{"zip without an .fb2", writeZip(t, "notes.zip", "notes.txt", []byte("no book here")), 40, ": the archive holds no .fb2 file and is not an EPUB book"},
		{"reader too narrow", sampleBook, 10, ": the text width is less than 20 characters"},
		{"zipped book, reader too narrow", writeZip(t, "sample.zip", "sample.fb2", sample), 10, ": the text width is less than 20 characters"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// A book is open already: a failure must leave it alone.
			conf := &cf.Config{
				Info:  fbutils.BookInfo{Title: "Current"},
				Lines: []string{"first", "second"},
			}

			err := OpenBook(conf, tt.path, tt.width)
			if err == nil {
				t.Fatal("OpenBook returned no error")
			}
			if tt.want != "" && !strings.HasSuffix(err.Error(), tt.want) {
				t.Errorf("error = %q, want it to end with %q", err, tt.want)
			}
			if tt.path != "" && !strings.Contains(err.Error(), tt.path) {
				t.Errorf("error = %q, want it to name the file %q", err, tt.path)
			}
			if conf.Info.Title != "Current" || !reflect.DeepEqual(conf.Lines, []string{"first", "second"}) {
				t.Errorf("the current book was changed: info %+v, lines %q", conf.Info, conf.Lines)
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
				conf := &cf.Config{}
				err := OpenBook(conf, writeFile(t, "broken.fb2", []byte(tt.content)), width)
				if err != nil {
					if len(conf.Lines) != 0 {
						t.Errorf("error %q, but %d lines were loaded", err, len(conf.Lines))
					}
					return
				}
				if len(conf.Lines) == 0 {
					t.Error("no error and no lines: an empty book was loaded")
				}
			})
		}
	}
}

func writeGzip(t *testing.T, name string, content []byte) string {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return writeFile(t, name, buf.Bytes())
}

// A book can be packed with zip or gzip, whatever the file is called.
func TestOpenBookPacked(t *testing.T) {
	sample, err := os.ReadFile(sampleBook)
	if err != nil {
		t.Fatal(err)
	}
	plain := &cf.Config{}
	if err := OpenBook(plain, sampleBook, 40); err != nil {
		t.Fatal(err)
	}

	for name, path := range map[string]string{
		"zip":  writeZip(t, "sample.zip", "sample.fb2", sample),
		"gzip": writeGzip(t, "sample.fb2.gz", sample),
	} {
		t.Run(name, func(t *testing.T) {
			conf := &cf.Config{}
			if err := OpenBook(conf, path, 40); err != nil {
				t.Fatal(err)
			}
			checkSampleInfo(t, conf.Info)
			if !reflect.DeepEqual(conf.Lines, plain.Lines) {
				t.Errorf("the packed book has %d lines, the plain one %d, or they differ", len(conf.Lines), len(plain.Lines))
			}
		})
	}
}

// A damaged book is opened with the text that could be read; without any
// text the damage is reported.
func TestOpenBookDamaged(t *testing.T) {
	const head = `<FictionBook><description><title-info><book-title>Broken</book-title></title-info></description><body><section>`

	conf := &cf.Config{}
	err := OpenBook(conf, writeFile(t, "cut.fb2", []byte(head+`<p>First paragraph.</p><p>The text stops in the mid`)), 40)
	if err != nil {
		t.Fatalf("a book with readable text was refused: %v", err)
	}
	if conf.Info.Title != "Broken" || !strings.Contains(strings.Join(conf.Lines, " "), "First paragraph.") {
		t.Errorf("title %q, lines %q; want what was read before the damage", conf.Info.Title, conf.Lines)
	}

	path := writeFile(t, "cut-early.fb2", []byte(`<FictionBook><description><title-info><book-title>Brok`))
	err = OpenBook(conf, path, 40)
	if err == nil {
		t.Fatal("a damaged book without text was opened")
	}
	if !strings.Contains(err.Error(), "the book is damaged") || !strings.Contains(err.Error(), path) {
		t.Errorf("error = %q, want it to name the file and say that the book is damaged", err)
	}
}

func TestBookLine(t *testing.T) {
	conf := &cf.Config{Lines: []string{"first", "second"}}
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
		if got := BookLine(conf, tt.ind); got != tt.want {
			t.Errorf("BookLine(%d) = %q, want %q", tt.ind, got, tt.want)
		}
	}

	// No book at all.
	if got := BookLine(&cf.Config{}, 0); got != "" {
		t.Errorf("BookLine without a book = %q, want empty", got)
	}
}

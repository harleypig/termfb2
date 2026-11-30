package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	cf "github.com/harleypig/termfb2/internal/config"
	fbutils "github.com/harleypig/termfb2/internal/fb2text"
)

// ReadBook is what runs before the terminal UI starts, so everything that is
// wrong with a file has to come out of it, not out of SetBook.
func TestReadBook(t *testing.T) {
	path := sampleBookPath(t)

	book, err := ReadBook(path)
	if err != nil {
		t.Fatal(err)
	}
	if book.FileName != path {
		t.Errorf("FileName = %q, want %q", book.FileName, path)
	}
	checkSampleInfo(t, book.Info)

	// The same book formats to different widths without being read again.
	narrow, wide := &cf.Config{}, &cf.Config{}
	if err := SetBook(narrow, book, 25); err != nil {
		t.Fatal(err)
	}
	if err := SetBook(wide, book, 80); err != nil {
		t.Fatal(err)
	}
	if len(narrow.Lines) <= len(wide.Lines) {
		t.Errorf("width 25 gives %d lines, width 80 gives %d; want more for the narrower width",
			len(narrow.Lines), len(wide.Lines))
	}
	checkSampleInfo(t, narrow.Info)

	// It is the same as opening the file in one step.
	opened := &cf.Config{}
	if err := OpenBook(opened, path, 80); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(opened.Lines, wide.Lines) || opened.Info != wide.Info {
		t.Error("ReadBook and SetBook give another book than OpenBook")
	}
}

func TestReadBookErrors(t *testing.T) {
	if _, err := ReadBook(""); !errors.Is(err, ErrNoBook) {
		t.Errorf("no file name: error = %v, want ErrNoBook", err)
	}

	missing := filepath.Join(t.TempDir(), "missing.fb2")
	if _, err := ReadBook(missing); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing file: error = %v, want a not-exist error", err)
	}

	tests := []struct {
		name string
		path string
		want string
	}{
		{"directory", t.TempDir(), ": it is a directory"},
		{"empty file", writeFile(t, "empty.fb2", nil), ": no FB2 text found"},
		{"plain text", writeFile(t, "notes.txt", []byte("Just some notes.\n")), ": no FB2 text found"},
		{"other XML", writeFile(t, "page.fb2", []byte(`<html><p>Not a book</p></html>`)), ": no FB2 text found"},
		{"description only", writeFile(t, "blank.fb2", []byte(
			`<FictionBook><description><title-info><book-title>Blank</book-title></title-info></description><body></body></FictionBook>`)),
			": no FB2 text found"},
		{"zip without a book", writeZip(t, "notes.zip", "notes.txt", []byte("no book here")), ": the archive holds no .fb2 file and is not an EPUB book"},
		{"broken zip", writeFile(t, "broken.zip", []byte("PK\x03\x04 this is not an archive")), ": zip: not a valid zip file"},
		{"damaged before any text", writeFile(t, "cut.fb2", []byte(`<FictionBook><description><title-info><book-title>Brok`)), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			book, err := ReadBook(tt.path)
			if err == nil || book != nil {
				t.Fatalf("book %v, error %v; want no book and an error", book, err)
			}
			if !strings.Contains(err.Error(), tt.path) {
				t.Errorf("error %q does not name the file", err)
			}
			if !strings.HasSuffix(err.Error(), tt.want) {
				t.Errorf("error %q, want it to end with %q", err, tt.want)
			}
		})
	}

	// Damage after some text: the book is read with what there is.
	cut := writeFile(t, "cut-late.fb2", []byte(
		`<FictionBook><description><title-info><book-title>Cut</book-title></title-info></description>`+
			`<body><section><p>First paragraph.</p><p>The text stops in the mid`))
	book, err := ReadBook(cut)
	if err != nil {
		t.Fatalf("a damaged book with text was refused: %v", err)
	}
	if book.Info.Title != "Cut" {
		t.Errorf("title = %q, want Cut", book.Info.Title)
	}
}

func TestSetBookErrors(t *testing.T) {
	book, err := ReadBook(sampleBookPath(t))
	if err != nil {
		t.Fatal(err)
	}

	// A reader that is too narrow is the one thing only known with the UI.
	conf := &cf.Config{Info: fbutils.BookInfo{Title: "Current"}, Lines: []string{"first", "second"}}
	err = SetBook(conf, book, fbutils.MinWidth-1)
	if !errors.Is(err, fbutils.ErrTooNarrow) {
		t.Errorf("error = %v, want ErrTooNarrow", err)
	}
	if err != nil && !strings.Contains(err.Error(), book.FileName) {
		t.Errorf("error %q does not name the file", err)
	}
	if conf.Info.Title != "Current" || !reflect.DeepEqual(conf.Lines, []string{"first", "second"}) {
		t.Errorf("the current book was changed: info %+v, lines %q", conf.Info, conf.Lines)
	}

	// The justify option of the configuration is used.
	plain, justified := &cf.Config{}, &cf.Config{Justify: true}
	if err := SetBook(plain, book, 40); err != nil {
		t.Fatal(err)
	}
	if err := SetBook(justified, book, 40); err != nil {
		t.Fatal(err)
	}
	if reflect.DeepEqual(plain.Lines, justified.Lines) {
		t.Error("justified text is identical to plain text")
	}
}

// A book that disappears between reading and showing is no problem: it is
// not read again.
func TestSetBookDoesNotReadTheFileAgain(t *testing.T) {
	sample, err := os.ReadFile(sampleBook)
	if err != nil {
		t.Fatal(err)
	}
	path := writeFile(t, "gone.fb2", sample)
	book, err := ReadBook(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}

	conf := &cf.Config{}
	if err := SetBook(conf, book, 40); err != nil {
		t.Fatalf("SetBook after the file was removed: %v", err)
	}
	if len(conf.Lines) == 0 {
		t.Error("no lines")
	}
}

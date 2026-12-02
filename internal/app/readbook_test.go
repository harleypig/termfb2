package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	cf "github.com/harleypig/termreader/internal/config"
	fbutils "github.com/harleypig/termreader/internal/fb2text"

	"github.com/harleypig/termreader/internal/testsupport"
)

// ReadBook is what runs before the terminal UI starts, so everything that is
// wrong with a file has to come out of it, not out of setBook.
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
	narrow, wide := &Session{}, &Session{}
	if err := narrow.setBook(book, 25); err != nil {
		t.Fatal(err)
	}
	if err := wide.setBook(book, 80); err != nil {
		t.Fatal(err)
	}
	if len(narrow.lines) <= len(wide.lines) {
		t.Errorf("width 25 gives %d lines, width 80 gives %d; want more for the narrower width",
			len(narrow.lines), len(wide.lines))
	}
	checkSampleInfo(t, narrow.book.Info)

	// It is the same as opening the file in one step.
	opened := &Session{}
	if err := opened.openBook(path, 80); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(opened.lines, wide.lines) || opened.book.Info != wide.book.Info {
		t.Error("ReadBook and setBook give another book than openBook")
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
		{"empty file", testsupport.TempFile(t, "empty.fb2", nil), ": no FB2 text found"},
		{"plain text", testsupport.TempFile(t, "notes.txt", []byte("Just some notes.\n")), ": no FB2 text found"},
		{"other XML", testsupport.TempFile(t, "page.fb2", []byte(`<html><p>Not a book</p></html>`)), ": no FB2 text found"},
		{"description only", testsupport.TempFile(t, "blank.fb2", []byte(
			`<FictionBook><description><title-info><book-title>Blank</book-title></title-info></description><body></body></FictionBook>`)),
			": no FB2 text found"},
		{"zip without a book", writeZip(t, "notes.zip", "notes.txt", []byte("no book here")), ": the archive holds no .fb2 file and is not an EPUB book"},
		{"broken zip", testsupport.TempFile(t, "broken.zip", []byte("PK\x03\x04 this is not an archive")), ": zip: not a valid zip file"},
		{"damaged before any text", testsupport.TempFile(t, "cut.fb2", []byte(`<FictionBook><description><title-info><book-title>Brok`)), ""},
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
	cut := testsupport.TempFile(t, "cut-late.fb2", []byte(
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
	s := &Session{book: Book{Info: fbutils.BookInfo{Title: "Current"}}, lines: rowsOf("first", "second")}
	err = s.setBook(book, fbutils.MinWidth-1)
	if !errors.Is(err, fbutils.ErrTooNarrow) {
		t.Errorf("error = %v, want ErrTooNarrow", err)
	}
	if err != nil && !strings.Contains(err.Error(), book.FileName) {
		t.Errorf("error %q does not name the file", err)
	}
	if s.book.Info.Title != "Current" || !reflect.DeepEqual(texts(s.lines), []string{"first", "second"}) {
		t.Errorf("the current book was changed: info %+v, lines %q", s.book.Info, texts(s.lines))
	}

	// The justify option of the configuration is used.
	plain, justified := &Session{}, &Session{conf: cf.Config{Justify: true}}
	if err := plain.setBook(book, 40); err != nil {
		t.Fatal(err)
	}
	if err := justified.setBook(book, 40); err != nil {
		t.Fatal(err)
	}
	if reflect.DeepEqual(plain.lines, justified.lines) {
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
	path := testsupport.TempFile(t, "gone.fb2", sample)
	book, err := ReadBook(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}

	s := &Session{}
	if err := s.setBook(book, 40); err != nil {
		t.Fatalf("setBook after the file was removed: %v", err)
	}
	if len(s.lines) == 0 {
		t.Error("no lines")
	}
}

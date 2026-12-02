package app

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	fbutils "github.com/harleypig/termreader/internal/fb2text"

	"github.com/harleypig/termreader/internal/testsupport"
)

// A book that is read only in part says so: below its last line in the
// reader, and after the program has ended (issue #117).

// cutFB2 is the beginning of an FB2 book whose file ends in the middle of
// its text.
const cutFB2 = `<FictionBook><description><title-info><book-title>Broken</book-title></title-info></description><body><section>` +
	`<p>First paragraph.</p><p>Second paragraph.</p><p>The text stops in the mid`

// storedEPUB is writeEPUB without compression, so that the bytes of a
// document can be found in the archive and changed.
func storedEPUB(t *testing.T) []byte {
	t.Helper()
	files := []string{
		"mimetype", "application/epub+zip",
		"META-INF/container.xml", epubContainer,
		"OEBPS/content.opf", epubPackage,
		"OEBPS/ch1.xhtml", epubPage(epubChapter1),
		"OEBPS/ch2.xhtml", epubPage(epubChapter2),
	}
	return testsupport.StoredZip(t, files...)
}

func TestReadBookDamaged(t *testing.T) {
	// the first chapter of an EPUB whose bytes do not match its checksum
	badChapter := storedEPUB(t)
	at := bytes.Index(badChapter, []byte("The first paragraph"))
	badChapter[at] = 'X'

	tests := []struct {
		name string
		path string
		// notice is what the reader shows below the last line, and message
		// the end of what Finish tells
		notice, message string
		// in is a text the book still has, and out one it does not
		in, out string
	}{
		{
			name:    "FB2 cut in the middle",
			path:    testsupport.TempFile(t, "cut.fb2", []byte(cutFB2)),
			notice:  "The book is damaged and its text ends here: XML syntax error on line 1: unexpected EOF",
			message: " is damaged and its text ends early: XML syntax error on line 1: unexpected EOF",
			in:      "Second paragraph.",
			out:     "stops",
		},
		{
			name: "EPUB without a document",
			path: writeArchive(t, "holed.epub", "META-INF/container.xml", epubContainer,
				"OEBPS/content.opf", epubPackage, "OEBPS/ch2.xhtml", epubPage(epubChapter2)),
			notice:  "The book is damaged and a part of its text is missing: the EPUB lacks the document ch1.xhtml",
			message: " is damaged and a part of its text is missing: the EPUB lacks the document ch1.xhtml",
			in:      "Chapter Two",
			out:     "Chapter One",
		},
		{
			name:    "EPUB with a document that cannot be unpacked",
			path:    testsupport.TempFile(t, "bad.epub", badChapter),
			notice:  "The book is damaged and a part of its text is missing: OEBPS/ch1.xhtml: zip: checksum error",
			message: " is damaged and a part of its text is missing: OEBPS/ch1.xhtml: zip: checksum error",
			in:      "Chapter Two",
			out:     "Chapter One",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := sessionIn(t, t.TempDir(), false)
			book, err := ReadBook(s.ChooseBook(tt.path))
			if err != nil {
				t.Fatalf("a damaged book with text was refused: %v", err)
			}
			view, err := s.Start(book, 60, 0)
			if err != nil {
				t.Fatal(err)
			}
			if view.Notice != tt.notice {
				t.Errorf("notice = %q, want %q", view.Notice, tt.notice)
			}
			text := strings.Join(texts(s.lines), "\n")
			if !strings.Contains(text, tt.in) || strings.Contains(text, tt.out) {
				t.Errorf("the text is not what could be read:\n%s", text)
			}
			// The notice is no line of the book: the place in it is counted
			// as it was before, and a saved place stays where it was.
			formatted, err := fbutils.FormatBook(book.parsed, 60, false)
			if err != nil {
				t.Fatal(err)
			}
			if view.Lines != len(formatted) {
				t.Errorf("the book has %d lines, the text %d", view.Lines, len(formatted))
			}

			err = s.Finish()
			var damaged *DamagedBookError
			if !errors.As(err, &damaged) {
				t.Fatalf("Finish error = %v, want a *DamagedBookError", err)
			}
			if want := "the book " + tt.path + tt.message; err.Error() != want {
				t.Errorf("Finish error = %q, want %q", err, want)
			}
			var cause *fbutils.DamagedError
			if errors.As(err, &cause) {
				t.Error("the cause is wrapped in the parser's DamagedError, which says \"damaged\" a second time")
			}
		})
	}
}

// What a damaged book tells, for each kind of book; the cause is the one of
// the parser. A book larger than the parsers read is not called damaged: it
// is too large, and of an EPUB book the part where the limit was reached is
// named.
func TestDamagedBookError(t *testing.T) {
	tests := []struct {
		epub            bool
		cause           error
		notice, message string
	}{
		{false, errors.New("XML syntax error on line 3: unexpected EOF"),
			"The book is damaged and its text ends here: XML syntax error on line 3: unexpected EOF",
			"the book a.fb2 is damaged and its text ends early: XML syntax error on line 3: unexpected EOF"},
		{true, fmt.Errorf("%s: %w", "OEBPS/bad.xhtml", errors.New("unexpected EOF")),
			"The book is damaged and a part of its text is missing: OEBPS/bad.xhtml: unexpected EOF",
			"the book a.fb2 is damaged and a part of its text is missing: OEBPS/bad.xhtml: unexpected EOF"},
		{false, fbutils.ErrTooLarge,
			"The book is too large to be read whole and its text ends here",
			"the book a.fb2 is too large to be read whole and its text ends early"},
		{true, fmt.Errorf("%s: %w", "OEBPS/big.xhtml", fbutils.ErrTooLarge),
			"The book is too large to be read whole and a part of its text is missing: OEBPS/big.xhtml",
			"the book a.fb2 is too large to be read whole and a part of its text is missing: OEBPS/big.xhtml"},
	}
	for _, tt := range tests {
		t.Run(tt.cause.Error(), func(t *testing.T) {
			cause := tt.cause
			e := &DamagedBookError{FileName: "a.fb2", EPUB: tt.epub, Err: cause}
			if got := e.Notice(); got != tt.notice {
				t.Errorf("Notice = %q, want %q", got, tt.notice)
			}
			if got := e.Error(); got != tt.message {
				t.Errorf("Error = %q, want %q", got, tt.message)
			}
			if !errors.Is(e, cause) {
				t.Error("the cause is not in the chain")
			}
		})
	}
}

// A book that was read to its end has no notice, and Finish has nothing to
// tell of it.
func TestReadBookWholeHasNoNotice(t *testing.T) {
	s, view := startSession(t, t.TempDir(), sampleBookPath(t), false)
	if view.Notice != "" {
		t.Errorf("notice = %q, want none", view.Notice)
	}
	if err := s.Finish(); err != nil {
		t.Errorf("Finish: %v", err)
	}
}

// A book that cannot be read at all is refused as before, damaged or not.
func TestReadBookDamagedWithoutText(t *testing.T) {
	whole := storedEPUB(t)
	tests := map[string]string{
		"FB2 cut in its description": testsupport.TempFile(t, "early.fb2", []byte(`<FictionBook><description><title-info><book-title>Brok`)),
		"EPUB cut in half":           testsupport.TempFile(t, "half.epub", whole[:len(whole)/2]),
	}
	for name, path := range tests {
		t.Run(name, func(t *testing.T) {
			if book, err := ReadBook(path); err == nil || book != nil {
				t.Errorf("book %v, error %v; want no book and an error", book, err)
			}
		})
	}
}

// A damaged book that is opened from the library shows its notice, and
// Finish tells it, once however often it was opened.
func TestSessionLibraryKeyOpensDamagedBook(t *testing.T) {
	confDir := t.TempDir()
	damaged := filepath.Join(t.TempDir(), "cut.fb2")
	if err := os.WriteFile(damaged, []byte(cutFB2), 0o644); err != nil {
		t.Fatal(err)
	}
	s, _ := startSession(t, confDir, damaged, true)
	if err := s.Finish(); err == nil {
		t.Fatal("Finish told nothing of the damaged book")
	}

	s, _ = startSession(t, confDir, sampleBookPath(t), true)
	for range 2 {
		got := s.LibraryKey(KeyEnter, 0, rowOf(t, s, damaged), 60)
		if got.Book == nil || !strings.HasPrefix(got.Book.Notice, "The book is damaged") {
			t.Fatalf("Enter on the damaged book: %+v", got)
		}
		if got := s.LibraryKey(KeyEnter, 0, rowOf(t, s, sampleBookPath(t)), 60); got.Book == nil || got.Book.Notice != "" {
			t.Fatalf("Enter on the whole book: %+v", got)
		}
	}

	err := s.Finish()
	var e *DamagedBookError
	if !errors.As(err, &e) || e.FileName != damaged || strings.Count(err.Error(), "damaged") != 1 {
		t.Errorf("Finish error = %v, want the damaged book once", err)
	}
}

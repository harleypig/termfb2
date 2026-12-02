package app

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// What a file below a directory named to -add is, on the line between no
// book at all and a book that is damaged (issue #162). A file is a book if
// its content says so: its XML, plain or packed, begins with a FictionBook
// element, or it is a zip archive that holds a .fb2 file, which the archive
// names as a book. Such a book that cannot be read is told and counted,
// however early it was cut; anything else is passed over without a word.
// Opening each file by name says what it said before the line was drawn.
//
// Goes red if a damaged FB2 book without any of its description is passed
// over in silence (the cuts before byte 160, plain, zipped and gzipped),
// if a file that is no book is told or counted (a text, a picture, XML of
// another kind, a PDF, an empty file, an archive of something else), or if
// opening a file by name says anything other than it did.
func TestAddBooksNoBookOrDamaged(t *testing.T) {
	sample := readSampleBook(t)
	// the byte order mark, and a declared encoding other than UTF-8
	bom := append([]byte("\xef\xbb\xbf"), sample...)
	cp1251 := []byte("<?xml version=\"1.0\" encoding=\"windows-1251\"?>\n<FictionBook><description><title-info><book-title>\xca")

	// In sample.fb2, <FictionBook ...> ends at byte 103, its first
	// description field, the genre, at 160, <body> at 417, and its first
	// line of text at 472.
	const (
		silent     = "passed over"
		unreadable = "could not be read"
		added      = "added in part"
		whole      = "added"
	)
	type fileCase struct {
		name    string
		content []byte
		add     string
		// what opening the file by name says, %[1]s for its path
		open string
	}
	tests := []fileCase{
		{"text", []byte("Just some notes.\n"), silent,
			"cannot open book %[1]s: no FB2 text found"},
		{"text that is no XML", []byte("a < b\n"), silent,
			"cannot open book %[1]s: the book is damaged: XML syntax error on line 1: expected element name after <"},
		{"picture", []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01"), silent,
			"cannot open book %[1]s: the book is damaged: XML syntax error on line 3: invalid UTF-8"},
		{"other XML", []byte(`<?xml version="1.0"?><list><item/></list>`), silent,
			"cannot open book %[1]s: no FB2 text found"},
		{"other XML with a byte order mark", []byte("\xef\xbb\xbf<?xml version=\"1.0\"?><list><item/></list>"), silent,
			"cannot open book %[1]s: no FB2 text found"},
		{"PDF", []byte("%PDF-1.7\n"), silent,
			"cannot open book %[1]s: it is a PDF document; termreader reads FB2 and EPUB books"},
		{"empty", nil, silent,
			"cannot open book %[1]s: no FB2 text found"},
		{"archive of something else", testsupport.Zip(t, "readme.txt", "Nothing.\n"), silent,
			"cannot open book %[1]s: the archive holds no .fb2 file and is not an EPUB book"},
		{"gzipped text", testsupport.Gzip(t, []byte("Just some notes.\n")), silent,
			"cannot open book %[1]s: no FB2 text found"},
		{"archive whose .fb2 is a text", testsupport.Zip(t, "notes.fb2", "Just some notes.\n"), unreadable,
			"cannot open book %[1]s: no FB2 text found"},
		{"FB2 with a byte order mark", bom, whole, ""},
		{"FB2 with a byte order mark, cut at 162", bom[:162], unreadable,
			"cannot open book %[1]s: the book is damaged: XML syntax error on line 5: unexpected EOF"},
		{"FB2 in windows-1251, cut in its title", cp1251, unreadable,
			"cannot open book %[1]s: the book is damaged: XML syntax error on line 2: unexpected EOF"},
	}

	cuts := []struct {
		at   int
		add  string
		open string
	}{
		// before the root element, and inside its start tag: nothing
		// shows a book yet
		{50, silent, "cannot open book %[1]s: the book is damaged: XML syntax error on line 2: unexpected EOF"},
		{102, silent, "cannot open book %[1]s: the book is damaged: XML syntax error on line 2: unexpected EOF"},
		{103, unreadable, "cannot open book %[1]s: the book is damaged: XML syntax error on line 2: unexpected EOF"},
		{150, unreadable, "cannot open book %[1]s: the book is damaged: XML syntax error on line 5: unexpected EOF"},
		{159, unreadable, "cannot open book %[1]s: the book is damaged: XML syntax error on line 5: unexpected EOF"},
		{160, unreadable, "cannot open book %[1]s: the book is damaged: XML syntax error on line 5: unexpected EOF"},
		{300, unreadable, "cannot open book %[1]s: the book is damaged: XML syntax error on line 10: unexpected EOF"},
		{420, unreadable, "cannot open book %[1]s: the book is damaged: XML syntax error on line 16: unexpected EOF"},
		{480, added, "the book %[1]s is damaged and its text ends early: XML syntax error on line 19: unexpected EOF"},
		{len(sample) - 2, added, "the book %[1]s is damaged and its text ends early: XML syntax error on line 26: unexpected EOF"},
	}
	for _, cut := range cuts {
		part := sample[:cut.at]
		tests = append(tests,
			fileCase{fmt.Sprintf("FB2 cut at %d", cut.at), part, cut.add, cut.open},
			fileCase{fmt.Sprintf("gzipped FB2 cut at %d", cut.at), testsupport.Gzip(t, part), cut.add, cut.open})

		// The archive holds a .fb2 file, so it is a book whatever that
		// file holds.
		zipped := fileCase{fmt.Sprintf("zipped FB2 cut at %d", cut.at), testsupport.Zip(t, "book.fb2", string(part)), cut.add, cut.open}
		if zipped.add == silent {
			zipped.add = unreadable
		}
		tests = append(tests, zipped)
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, home := systemDirs(t)
			conf := addConf(t, filepath.Join(home, "conf"))
			path := testsupport.WriteFile(t, filepath.Join(home, "books", "file"), tt.content)

			var open string
			book, err := ReadBook(path)
			switch {
			case err != nil:
				open = err.Error()
			case book.damage != nil:
				open = book.damage.Error()
			}
			want := ""
			if tt.open != "" {
				want = fmt.Sprintf(tt.open, path)
			}
			if open != want {
				t.Errorf("opened by name: %q, want %q", open, want)
			}

			counts, told, err := addAll(t, conf, filepath.Dir(path))
			if err != nil {
				t.Fatalf("AddBooks: %v", err)
			}
			var wantCounts AddedBooks
			var wantTold []string
			switch tt.add {
			case unreadable:
				wantCounts.Unreadable = 1
				wantTold = []string{"cannot add " + path + ": " + strings.TrimPrefix(open, "cannot open book "+path+": ")}
			case added:
				wantCounts.Added = 1
				wantTold = []string{open}
			case whole:
				wantCounts.Added = 1
			}
			if counts != wantCounts || !reflect.DeepEqual(told, wantTold) {
				t.Errorf("-add of its directory (%s): counts %+v, told %q; want %+v, %q", tt.add, counts, told, wantCounts, wantTold)
			}
		})
	}
}

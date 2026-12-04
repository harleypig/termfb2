package app

import (
	"path/filepath"
	"strings"
	"testing"

	cf "github.com/harleypig/termreader/internal/config"
	"github.com/harleypig/termreader/internal/testsupport"
)

// cutSectionBook is an FB2 book cut off inside its first paragraph: the
// parser reads it as the start of a section and nothing more.
const cutSectionBook = `<?xml version="1.0" encoding="utf-8"?><FictionBook><description><title-info>` +
	`<book-title>Cut</book-title></title-info></description><body><section><p>`

// A cut FB2 book with a section begun and no text in it is one thing: a
// book with no text, both when it is opened by name and when -add is given
// it, by name or below a directory (#160 - a cut book with an empty
// section). Its file is told in both cases, never passed over.
func TestCutBookWithAnEmptySection(t *testing.T) {
	path := testsupport.TempFile(t, "cut.fb2", []byte(cutSectionBook))
	const want = "no FB2 text found"

	s := sessionIn(t, t.TempDir(), true)
	book, err := ReadBook(s.ChooseBook(path))
	if err == nil {
		_, err = s.Start(book, 60, 20)
	}
	if err == nil || !strings.HasSuffix(err.Error(), want) {
		t.Errorf("opened by name: %v, want %q", err, want)
	}
	// CheckRows tells it before a terminal is set up, and lets a book with
	// text pass
	if book == nil {
		t.Fatal("ReadBook refused the cut book; it reads, and only its rows are none")
	}
	if err := s.CheckRows(book); err == nil || !strings.HasSuffix(err.Error(), want) {
		t.Errorf("CheckRows: %v, want %q", err, want)
	}
	if sample, err := ReadBook(sampleBookPath(t)); err != nil || s.CheckRows(sample) != nil {
		t.Errorf("CheckRows of the sample book: %v, %v; want it read and passed", err, s.CheckRows(sample))
	}

	for _, given := range []string{path, filepath.Dir(path)} {
		conf, err := cf.InitConfigIn(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		var told []error
		counts, err := AddBooks(conf, []string{given}, func(problem error) { told = append(told, problem) })
		if err != nil || counts.Added != 0 || counts.Unreadable != 1 {
			t.Errorf("-add %s: %+v, %v; want 1 that could not be read", given, counts, err)
		}
		if len(told) != 1 || !strings.HasSuffix(told[0].Error(), want) {
			t.Errorf("-add %s told %v, want %q", given, told, want)
		}
	}
}

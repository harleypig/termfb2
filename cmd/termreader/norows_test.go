package main

import (
	"path/filepath"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// A book that reads but formats to no rows is refused before the UI starts,
// as a file that is no book is (#160): here a cut FB2 book whose one
// section is begun and holds no text, which the parser reads as a section
// start and nothing more. Goes red if the rows are first made inside the
// UI, which has set up the terminal by then.
func TestRunBookWithNoRows(t *testing.T) {
	dir := t.TempDir()
	const cut = `<?xml version="1.0" encoding="utf-8"?><FictionBook><description><title-info>` +
		`<book-title>Cut</book-title></title-info></description><body><section><p>`
	book := testsupport.WriteFile(t, filepath.Join(dir, "cut.fb2"), []byte(cut))

	code, stderr, ui := runWith(t, nil, "-config-dir", filepath.Join(dir, "conf"), book)
	if want := "termreader: cannot open book " + book + ": no FB2 text found\n"; code != exitError || stderr != want {
		t.Errorf("exit code %d, standard error %q; want %d and %q", code, stderr, exitError, want)
	}
	if ui.started {
		t.Error("the UI was started")
	}
}

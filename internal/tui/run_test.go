package tui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harleypig/termfb2/internal/app"
	"github.com/harleypig/termfb2/internal/common"
	cf "github.com/harleypig/termfb2/internal/config"
)

// Without a terminal Run must return an error. It used to go on, crash in the
// first widget, and then deadlock while closing a terminal that was never
// opened.
func TestRunWithoutTerminal(t *testing.T) {
	stopped := false
	oldStart, oldStop := startUI, stopUI
	startUI = func() bool { return false }
	stopUI = func() { stopped = true }
	t.Cleanup(func() { startUI, stopUI = oldStart, oldStop })

	book, err := app.ReadBook(filepath.Join("..", "app", "testdata", "sample.fb2"))
	if err != nil {
		t.Fatal(err)
	}
	// The session as main hands it over: another book was open the last
	// time, and this one is the book to show.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, common.LASTFILE), []byte("previous.fb2\n7\n70\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	conf, err := cf.InitConfigIn(dir)
	if err != nil {
		t.Fatal(err)
	}
	session := app.NewSession(conf)
	session.ChooseBook(book.FileName)
	before := session.LastFileInfo()

	err = Run(conf, session, book)

	if !errors.Is(err, ErrNoTerminal) {
		t.Errorf("error = %v, want ErrNoTerminal", err)
	}
	// One line that goes on after the colon with the reason, and without the
	// old hint: redirecting the output does not stop the UI.
	const start = "cannot start the terminal UI: no "
	if msg := err.Error(); !strings.HasPrefix(msg, start) || strings.Contains(msg, "\n") || strings.Contains(msg, "redirected") {
		t.Errorf("message = %q, want one line that starts with %q", msg, start)
	}
	if stopped {
		t.Error("the terminal was closed although it was never opened")
	}
	// Nothing was shown, so nothing about the saved state may change:
	// neither what the session would save, nor what is saved.
	if got := session.LastFileInfo(); got != before || session.BookLine(0) != "" {
		t.Errorf("the session was changed: it would save %+v, want %+v; its first line is %q, want no lines",
			got, before, session.BookLine(0))
	}
	if saved := conf.ReadLastFileInfo(); saved.File != "previous.fb2" || saved.Position != 7 || saved.Length != 70 {
		t.Errorf("the last file was changed: %+v", saved)
	}
}

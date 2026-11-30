package tui

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harleypig/termfb2/internal/app"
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
	conf := &cf.Config{LastFile: "previous.fb2", LastPosition: 7, LastLength: 70}

	err = Run(conf, book, "previous.fb2")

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
	// Nothing was shown, so nothing about the saved state may change.
	if conf.LastFile != "previous.fb2" || conf.LastPosition != 7 || conf.LastLength != 70 || len(conf.Lines) != 0 {
		t.Errorf("the configuration was changed: %+v", conf)
	}
}

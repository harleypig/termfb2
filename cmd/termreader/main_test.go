package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/app"
	cf "github.com/harleypig/termreader/internal/config"
	"github.com/harleypig/termreader/internal/db"
)

func TestReportErrorNoBook(t *testing.T) {
	// Neither an argument nor a last book: the same check main() does.
	session := app.NewSession(mustInitConfigIn(t, t.TempDir()))
	fileName := session.ChooseBook("")

	var out bytes.Buffer
	code := reportError(&out, app.CheckBookFile(fileName))
	if code != exitUsage {
		t.Errorf("exit code = %d, want %d", code, exitUsage)
	}
	if got, want := out.String(), "termreader: no book to open\n\n"+usageText; got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
	if !strings.Contains(usageText, "Usage: termreader") {
		t.Errorf("usage text %q does not show how to start the application", usageText)
	}
	// the usage line names every option (-o was missing from it)
	usage, _, _ := strings.Cut(usageText, "\n")
	for _, option := range []string{"[-config-dir DIR]", "[-o NAME=VALUE]..."} {
		if !strings.Contains(usage, option) {
			t.Errorf("the usage line %q does not name %s", usage, option)
		}
	}

	// A wrapped error is still recognised.
	out.Reset()
	if code := reportError(&out, fmt.Errorf("start: %w", app.ErrNoBook)); code != exitUsage {
		t.Errorf("wrapped ErrNoBook: exit code = %d, want %d", code, exitUsage)
	}
}

func TestReportErrorLastBookIsUsed(t *testing.T) {
	// Without an argument the last book is checked, not the current directory.
	missing := filepath.Join(t.TempDir(), "last.fb2")
	conf := mustInitConfigIn(t, t.TempDir())
	if err := conf.SaveLastFileInfo(cf.LastFileInfo{File: missing, Length: 1}); err != nil {
		t.Fatal(err)
	}
	fileName := app.NewSession(conf).ChooseBook("")

	var out bytes.Buffer
	code := reportError(&out, app.CheckBookFile(fileName))
	if code != exitError {
		t.Errorf("exit code = %d, want %d", code, exitError)
	}
	if strings.Contains(out.String(), "Usage") {
		t.Errorf("output %q shows the usage text for a missing last book", out.String())
	}
}

func TestReportErrorBadFile(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.fb2")
	dir := t.TempDir()

	for _, path := range []string{missing, dir} {
		var out bytes.Buffer
		code := reportError(&out, app.CheckBookFile(path))
		if code != exitError {
			t.Errorf("%s: exit code = %d, want %d", path, code, exitError)
		}
		got := out.String()
		if !strings.HasPrefix(got, "termreader: cannot open book "+path+": ") || !strings.HasSuffix(got, "\n") ||
			strings.Count(got, "\n") != 1 {
			t.Errorf("%s: output = %q, want one line that names the book", path, got)
		}
	}
}

func TestLibraryWarning(t *testing.T) {
	if warning, fatal := libraryWarning(nil); warning != nil || fatal != nil {
		t.Errorf("no error: warning %v, fatal %v; want neither", warning, fatal)
	}

	// Damaged records do not stop the application.
	skipped := &db.SkippedRecordsError{Dir: "books", Files: []string{"corrupt.json"}}
	for _, err := range []error{skipped, fmt.Errorf("start: %w", skipped)} {
		if warning, fatal := libraryWarning(err); warning != err || fatal != nil {
			t.Errorf("%v: warning %v, fatal %v; want it as a warning only", err, warning, fatal)
		}
	}

	// Anything else does, with the usual one-line message.
	failure := errors.New("cannot read the library: access denied")
	warning, fatal := libraryWarning(failure)
	if warning != nil || fatal != failure {
		t.Errorf("failure: warning %v, fatal %v; want it as fatal only", warning, fatal)
	}
	var out bytes.Buffer
	if code := reportError(&out, fatal); code != exitError {
		t.Errorf("exit code = %d, want %d", code, exitError)
	}
	if got, want := out.String(), "termreader: cannot read the library: access denied\n"; got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
}

func TestShowOldHomeNoticeWithoutOldData(t *testing.T) {
	var out strings.Builder
	showOldHomeNotice(&out, mustInitConfigIn(t, t.TempDir()))
	if out.Len() != 0 {
		t.Errorf("a note was printed although there is no old data: %q", out.String())
	}
}

func TestShowOldHomeNoticeOnce(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("HOME differs from the home directory only on Windows")
	}
	oldHome := t.TempDir()
	if err := os.MkdirAll(filepath.Join(oldHome, ".rionnag", "termfb2"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("HOME", oldHome)
	// a new installation: the system's directories, not the runner's
	t.Setenv("AppData", t.TempDir())
	t.Setenv("LocalAppData", t.TempDir())

	var out strings.Builder
	showOldHomeNotice(&out, mustInitConfigIn(t, ""))
	if !strings.HasPrefix(out.String(), "termreader: note: ") || !strings.Contains(out.String(), oldHome) {
		t.Errorf("note = %q", out.String())
	}

	out.Reset()
	showOldHomeNotice(&out, mustInitConfigIn(t, ""))
	if out.Len() != 0 {
		t.Errorf("the note was printed a second time: %q", out.String())
	}
}

func mustInitConfigIn(t *testing.T, dir string) *cf.Config {
	t.Helper()
	conf, err := cf.InitConfigIn(dir)
	if err != nil {
		t.Fatalf("InitConfigIn: %v", err)
	}
	return conf
}

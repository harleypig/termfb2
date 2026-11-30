package main

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harleypig/termfb2/internal/app"
	cf "github.com/harleypig/termfb2/internal/config"
)

func TestGetFilenameFromArgsWithoutArguments(t *testing.T) {
	// The test binary is started without positional arguments.
	if got := getFilenameFromArgs(&cf.Config{}); got != "" {
		t.Errorf("getFilenameFromArgs() = %q, want empty", got)
	}
}

func TestReportErrorNoBook(t *testing.T) {
	// Neither an argument nor a last book: the same check main() does.
	conf := &cf.Config{}
	fileName, _ := app.ChooseBook(conf, "")

	var out bytes.Buffer
	code := reportError(&out, app.CheckBookFile(fileName))
	if code != exitUsage {
		t.Errorf("exit code = %d, want %d", code, exitUsage)
	}
	if got, want := out.String(), "termfb2: no book to open\n\n"+usageText; got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
	if !strings.Contains(usageText, "Usage: termfb2") {
		t.Errorf("usage text %q does not show how to start the application", usageText)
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
	conf := &cf.Config{LastFile: missing}
	fileName, _ := app.ChooseBook(conf, "")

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
		if !strings.HasPrefix(got, "termfb2: cannot open book "+path+": ") || !strings.HasSuffix(got, "\n") ||
			strings.Count(got, "\n") != 1 {
			t.Errorf("%s: output = %q, want one line that names the book", path, got)
		}
	}
}

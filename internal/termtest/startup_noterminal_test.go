//go:build terminal && !windows

package termtest

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// Starting without a terminal (#50). These tests need a process without a
// controlling terminal, which is made with setsid(2); hence not on Windows.

// runWithoutTerminal runs the program in a session of its own, so that it
// has no terminal at all: nothing to open as /dev/tty, and standard input,
// output and error are not a terminal either.
func runWithoutTerminal(t *testing.T, confDir string, args ...string) (code int, stdout, stderr string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()

	var out, errOut bytes.Buffer
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Env = append(os.Environ(), "TERMREADER_CONFIG_DIR="+confDir)
	cmd.Stdin = nil // the null device
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("the program did not end without a terminal; standard error:\n%s", errOut.String())
	}
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit):
		code = exit.ExitCode()
	default:
		t.Fatalf("cannot run the program: %v", err)
	}
	return code, out.String(), errOut.String()
}

func TestStartupWithoutATerminal(t *testing.T) {
	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf")
	book := Book(t, dir, "english.fb2")

	code, stdout, stderr := runWithoutTerminal(t, confDir, book)

	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	const want = "termreader: cannot start the terminal UI: no terminal to draw on (cannot open /dev/tty)\n"
	if stderr != want {
		t.Errorf("standard error = %q, want %q", stderr, want)
	}
	for _, crash := range []string{"panic", "goroutine", "fatal error", "deadlock"} {
		if strings.Contains(stderr, crash) {
			t.Errorf("the program crashed (%q in its standard error)", crash)
		}
	}
	if stdout != "" {
		t.Errorf("standard output = %q, want nothing: no part of the UI may be written", stdout)
	}

	// The book was never shown, so there is nothing to save.
	if _, err := os.Stat(filepath.Join(confDir, "last")); err == nil {
		t.Errorf("a last file was written although the book was never shown")
	}
	if records := SavedRecords(t, confDir); len(records) != 0 {
		t.Errorf("the library has records although the book was never shown: %+v", records)
	}
}

// Without a terminal the other start-up errors are reported as with one:
// they are found before the terminal is needed.
func TestStartupWithoutATerminalOtherErrorsComeFirst(t *testing.T) {
	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf")

	code, _, stderr := runWithoutTerminal(t, confDir)
	if code != 2 || !strings.Contains(stderr, "termreader: no book to open") || !strings.Contains(stderr, "Usage: termreader") {
		t.Errorf("without a book: exit code %d, standard error %q; want 2 and the usage text", code, stderr)
	}

	missing := filepath.Join(dir, "no-such-book.fb2")
	code, _, stderr = runWithoutTerminal(t, confDir, missing)
	if want := "termreader: cannot open book " + missing + ": no such file or directory\n"; code != 1 || stderr != want {
		t.Errorf("with a missing book: exit code %d, standard error %q; want 1 and %q", code, stderr, want)
	}
}

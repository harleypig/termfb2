//go:build terminal && windows

package termtest

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// -version (issue #188) in the Windows build the terminal tests made: it
// prints one line, ends with 0 and makes no settings directory, and F1 in
// the reader shows the same line last. Its twin on the other systems,
// TestVersionWithoutATerminalAndInTheHelp, starts the program with no
// terminal at all (setsid), which Windows has no call for; here it is a
// plain child process with its output captured, so this checks the Windows
// binary and its console help, not the absence of a console.
//
// Goes red if the Windows build's -version ends with another code than 0,
// writes to standard error, makes the settings directory, prints anything
// but one line of the form, or if the end of the reader's help in the
// console is another text than that line. It does not cover what the
// version says: that is whatever this checkout's build carries, and the
// forms of each kind of build are TestVersionOf's (internal/app).
func TestVersionOnTheConsoleAndInTheHelp(t *testing.T) {
	confDir := filepath.Join(t.TempDir(), "conf")

	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()

	var out, errOut bytes.Buffer
	cmd := exec.CommandContext(ctx, binary, "-version")
	cmd.Env = sessionEnv(confDir, nil)
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("-version did not end; standard error:\n%s", errOut.String())
	}
	code := 0
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit):
		code = exit.ExitCode()
	default:
		t.Fatalf("cannot run the program: %v", err)
	}

	// Fprintln writes "\n" on Windows too; a "\r\n" here would be a change
	// worth seeing, so the form does not allow it
	form := regexp.MustCompile(`^termreader (v\S+|\(unknown version\))( \([^()\n]+\))?\n$`)
	if code != 0 || errOut.Len() != 0 || !form.MatchString(out.String()) {
		t.Fatalf("exit code %d, standard output %q, standard error %q; want 0, one line of the form %s, nothing",
			code, out.String(), errOut.String(), form)
	}
	if _, err := os.Stat(confDir); err == nil {
		t.Errorf("-version made %s", confDir)
	}

	line := strings.TrimSuffix(out.String(), "\n")
	r := openReader(t, "reader-long.fb2", readerOptions{Cols: 100, Rows: 30})
	r.Press("F1", "End")
	r.waitFor("the help to end with "+line, func(screen []string) bool {
		for i := len(screen) - 2; i > 0; i-- {
			row := strings.TrimSpace(strings.Trim(screen[i], "║"))
			if row != "" {
				return row == line
			}
		}
		return false
	})
	r.Press("Escape")
}

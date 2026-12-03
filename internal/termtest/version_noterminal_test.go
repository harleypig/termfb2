//go:build terminal && !windows

package termtest

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// -version (issue #188) in the program the terminal tests built: it prints
// one line and ends without a terminal, and F1 in the reader shows the same
// line last. What the version says is whatever this build carries, so the
// test checks the form and that the two places say the same.
//
// Goes red if -version needs a terminal, writes to standard error, ends
// with another code than 0, makes the settings directory, prints more than
// one line of the form, or if the end of the reader's help is another text.
func TestVersionWithoutATerminalAndInTheHelp(t *testing.T) {
	confDir := filepath.Join(t.TempDir(), "conf")
	code, stdout, stderr := runWithoutTerminal(t, confDir, "-version")
	form := regexp.MustCompile(`^termreader (v\S+|\(unknown version\))( \([^()\n]+\))?\n$`)
	if code != 0 || stderr != "" || !form.MatchString(stdout) {
		t.Fatalf("exit code %d, standard output %q, standard error %q; want 0, one line of the form %s, nothing",
			code, stdout, stderr, form)
	}
	if _, err := os.Stat(confDir); err == nil {
		t.Errorf("-version made %s", confDir)
	}

	line := strings.TrimSuffix(stdout, "\n")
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

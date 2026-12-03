//go:build terminal && !windows

package termtest

import (
	"path/filepath"
	"strings"
	"testing"
)

// Goes red if -write-config or -paths needs a terminal (#167): both end
// before the UI, so a start with no terminal at all - a cron job, a script
// under setsid - must still do its work and end with 0. setsid(2) makes such
// a process (runWithoutTerminal), hence not on Windows.
func TestWriteConfigAndPathsWithoutATerminal(t *testing.T) {
	confDir := filepath.Join(t.TempDir(), "conf")
	want := filepath.Join(confDir, "termreader.conf")

	code, stdout, stderr := runWithoutTerminal(t, confDir, "-write-config")
	if code != 0 || stdout != want+"\n" || stderr != "" {
		t.Errorf("-write-config: exit code %d, standard output %q, standard error %q; want 0, %q, nothing",
			code, stdout, stderr, want+"\n")
	}

	code, stdout, stderr = runWithoutTerminal(t, confDir, "-paths")
	if line := "settings file:    " + want + " (exists)\n"; code != 0 || !strings.HasPrefix(stdout, line) || stderr != "" {
		t.Errorf("-paths: exit code %d, standard output %q, standard error %q; want 0, %q first, nothing",
			code, stdout, stderr, line)
	}
}

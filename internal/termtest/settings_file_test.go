//go:build terminal

package termtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// -write-config and -paths (#167) through the real program and a real shell:
// the unit tests (cmd/termreader/settings_test.go) call runTo with buffers,
// so what they cannot show is the binary's own standard output handed to a
// pipe or a file, the shell's quoting of a path with a space, and a
// directory that cannot be written on Windows, where the unit test of that
// case is skipped (chmod does not stop a write there; ReadOnlyDir does).
//
// The settings directory reaches the program through TERMREADER_CONFIG_DIR
// (sessionEnv), so these also run the environment-variable branch of where
// the settings are, through main.

// confDirWithSpace is a settings directory whose path has a space, which the
// program must print as it is and the shell must hand over as one word.
func confDirWithSpace(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "conf dir")
}

// lineOf returns what a redirected output holds as one line: its text
// without the line end, and whether there was exactly one line. sort on
// Windows, which takes the pipe there, ends its lines with CR LF.
func lineOf(data []byte) (string, bool) {
	text := strings.TrimSuffix(string(data), "\n")
	if onWindows {
		text = strings.TrimSuffix(text, "\r")
	}
	return text, len(data) > 0 && !strings.ContainsAny(text, "\r\n") && len(text) < len(data)
}

// Goes red if -write-config does not put the path, and nothing else, on its
// standard output when that is a file or a pipe; if it writes anything of
// the UI or to standard error; if the path is not the one the program reads
// (in the system's own separators, the space kept); or if -paths, redirected
// the same way, does not show the file as there.
func TestWriteConfigOutputRedirected(t *testing.T) {
	tests := []struct {
		name     string
		redirect func(out string) string
	}{
		{"output to a file", outputTo},
		{"output to a pipe", pipeTo},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			confDir := confDirWithSpace(t)
			want := filepath.Join(confDir, "termreader.conf")
			out := filepath.Join(dir, "output")

			s := StartShell(t, ShellOptions{Options: Options{Dir: dir, ConfDir: confDir, Spaced: true}},
				shellLine(binary, "-write-config")+test.redirect(out))
			if code := s.WaitExit(); code != 0 {
				t.Errorf("-write-config: exit code = %d, want 0", code)
			}
			if stderr := s.Stderr(); stderr != "" {
				t.Errorf("-write-config: standard error = %q, want nothing", stderr)
			}
			s.ExpectNoUI()
			s.WaitFor(shellPrompt)
			data, _ := os.ReadFile(out)
			if line, one := lineOf(data); !one || line != want {
				t.Errorf("-write-config: the redirected output = %q, want the path %q alone on a line", data, want)
			}
			if _, err := os.Stat(want); err != nil {
				t.Errorf("the settings file was not written: %v", err)
			}

			s = StartShell(t, ShellOptions{Options: Options{Dir: dir, ConfDir: confDir, Spaced: true}},
				shellLine(binary, "-paths")+test.redirect(out))
			if code := s.WaitExit(); code != 0 {
				t.Errorf("-paths: exit code = %d, want 0", code)
			}
			s.ExpectNoUI()
			s.WaitFor(shellPrompt)
			data, _ = os.ReadFile(out)
			if wantLine := "settings file:    " + want + " (exists)"; !strings.Contains(string(data), wantLine) {
				t.Errorf("-paths: the redirected output = %q, want a line %q", data, wantLine)
			}
		})
	}
}

// Goes red if a settings file that is there is overwritten on this system
// (O_EXCL is what stops it, and Windows implements it apart), or if the
// refusal is not exit code 1 with the file named; or if a directory that
// cannot be written - on Windows too, by its access control list - gives
// anything but exit code 1, the path, the system's reason, and no file.
func TestWriteConfigRefused(t *testing.T) {
	t.Run("there already", func(t *testing.T) {
		dir := t.TempDir()
		confDir := confDirWithSpace(t)
		path := filepath.Join(confDir, "termreader.conf")
		if err := os.MkdirAll(confDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("justify = 1\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		s := StartShell(t, ShellOptions{Options: Options{Dir: dir, ConfDir: confDir, Spaced: true}}, shellLine(binary, "-write-config"))
		s.ExpectCleanFailure(1, "the settings file "+path+" is there already")
		if data, _ := os.ReadFile(path); string(data) != "justify = 1\n" {
			t.Errorf("the settings file was changed: %q", data)
		}
	})

	t.Run("cannot be written", func(t *testing.T) {
		dir := t.TempDir()
		confDir := confDirWithSpace(t)
		if err := os.MkdirAll(confDir, 0o755); err != nil {
			t.Fatal(err)
		}
		testsupport.ReadOnlyDir(t, confDir)

		s := StartShell(t, ShellOptions{Options: Options{Dir: dir, ConfDir: confDir, Spaced: true}}, shellLine(binary, "-write-config"))
		s.ExpectCleanFailure(1, "cannot write the settings file "+filepath.Join(confDir, "termreader.conf")+": ", accessDenied)
		if entries, _ := os.ReadDir(confDir); len(entries) != 0 {
			t.Errorf("left in a directory that cannot be written: %v", entries)
		}
	})
}

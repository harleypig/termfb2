package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/app"
)

// The command line's -version (issue #188). What the line says for each
// kind of build is tested in internal/app (version_test.go); this is the
// option: where the line goes, the exit codes and the wrong uses.

// Goes red if -version or --version prints anything but the version line
// alone on standard output, writes to standard error, starts the reader,
// ends with another code than 0, or reads or makes the settings directory:
// a -config-dir that is a file and an -o that is no option are no matter.
func TestRunVersion(t *testing.T) {
	inTheWay := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(inTheWay, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	want := app.VersionLine() + "\n"

	for _, args := range [][]string{
		{"-version"},
		{"--version"},
		{"-config-dir", inTheWay, "-o", "noSuchOption=1", "-version"},
	} {
		code, stdout, stderr, ui := runToBuffers(t, args...)
		if code != 0 || stdout != want || stderr != "" || ui.started {
			t.Errorf("%v: exit code %d, standard output %q, standard error %q, UI started %v; want 0, %q, nothing, no UI",
				args, code, stdout, stderr, ui.started, want)
		}
	}
}

// Goes red if -version given with a book, with -add, -paths or
// -write-config does anything but say so with the usage text and end with
// the code of a wrong option, or makes the settings directory.
func TestRunVersionUsage(t *testing.T) {
	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf")
	book := sampleBook(t, dir)

	tests := []struct {
		args []string
		msg  string
	}{
		{[]string{"-version", book}, "-version takes no book"},
		{[]string{"-version", "-add", book}, "-version and -add cannot be given together"},
		{[]string{"-paths", "-version"}, "-version and -paths cannot be given together"},
		{[]string{"-version", "-write-config"}, "-version and -write-config cannot be given together"},
	}
	for _, tt := range tests {
		code, stdout, stderr, ui := runToBuffers(t, append([]string{"-config-dir", confDir}, tt.args...)...)
		want := "termreader: " + tt.msg + "\n\n" + usageText
		if code != exitUsage || stdout != "" || stderr != want || ui.started {
			t.Errorf("%v: exit code %d, standard output %q, standard error %q, UI started %v; want %d, nothing, %q",
				tt.args, code, stdout, stderr, ui.started, exitUsage, want)
		}
		if _, err := os.Stat(confDir); err == nil {
			t.Fatalf("%v: %s was made", tt.args, confDir)
		}
	}
}

// Goes red if -h prints the version, or does not name the option.
func TestHelpNamesVersionWithoutPrintingIt(t *testing.T) {
	code, stdout, stderr, _ := runToBuffers(t, "-h")
	if code != 0 || stdout != "" {
		t.Fatalf("-h: exit code %d, standard output %q", code, stdout)
	}
	if !strings.Contains(stderr, "\n  -version\n") || !strings.Contains(stderr, "termreader -version\n") {
		t.Errorf("-h does not name -version:\n%s", stderr)
	}
	if strings.Contains(stderr, app.VersionLine()) {
		t.Errorf("-h prints the version %q", app.VersionLine())
	}
}

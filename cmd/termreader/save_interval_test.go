package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/app"
)

// The test hook that shortens the save while reading (app.SaveIntervalEnv,
// #160) is for the terminal tests and is told to nobody else: neither -h,
// nor -paths, nor the settings file -write-config writes, nor the README
// names it, even while it is set. Goes red if any of them mentions it.
func TestSaveIntervalHookIsNotShown(t *testing.T) {
	t.Setenv(app.SaveIntervalEnv, "2s")
	confDir := t.TempDir()

	for _, args := range [][]string{
		{"-h"},
		{"-config-dir", confDir, "-paths"},
		{"-config-dir", confDir, "-write-config"},
	} {
		code, stdout, stderr, _ := runToBuffers(t, args...)
		if code != 0 {
			t.Errorf("%v: exit code %d, standard error %q", args, code, stderr)
		}
		if strings.Contains(stdout+stderr, app.SaveIntervalEnv) {
			t.Errorf("%v names %s:\n%s%s", args, app.SaveIntervalEnv, stdout, stderr)
		}
	}

	for _, path := range []string{filepath.Join(confDir, "termreader.conf"), filepath.Join("..", "..", "README.md")} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), app.SaveIntervalEnv) {
			t.Errorf("%s names %s", path, app.SaveIntervalEnv)
		}
	}
}

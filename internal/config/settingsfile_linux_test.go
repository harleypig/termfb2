package config

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"

	"github.com/harleypig/termreader"
)

// cutShortDirEnv names, in a child process of
// TestWriteSettingsFileCutShortLeavesNothing, the directory to write the
// settings file in under a limit on the size of a file.
const cutShortDirEnv = "TERMREADER_TEST_CUT_SHORT_DIR"

// cutShortLimit is the greatest size of a file the child may write: less
// than the example, so the write fails part way, after the file was made -
// the way a full disk fails it.
const cutShortLimit = 1024

// Goes red if a settings file whose write failed part way is left behind
// (#167): the reader would read half of the example, and the next
// -write-config would say that a settings file is there already. A full
// disk is made by RLIMIT_FSIZE, which applies to the whole process, so the
// write runs in a child that is this test binary again; Go ignores SIGXFSZ,
// so the write returns EFBIG instead of the process being killed. Linux
// only: the limit and its signal are not the same elsewhere, and Windows has
// neither.
func TestWriteSettingsFileCutShortLeavesNothing(t *testing.T) {
	if dir := os.Getenv(cutShortDirEnv); dir != "" {
		writeCutShort(t, dir)
		return
	}
	if len(termreader.ConfigExample) <= cutShortLimit {
		t.Fatalf("the example is %d bytes, not more than the limit %d: the write would not fail",
			len(termreader.ConfigExample), cutShortLimit)
	}

	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestWriteSettingsFileCutShortLeavesNothing$", "-test.count=1")
	cmd.Env = append(os.Environ(), cutShortDirEnv+"="+dir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the child: %v\n%s", err, out)
	}

	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		names := make([]string, len(entries))
		for i, e := range entries {
			names[i] = e.Name()
		}
		t.Errorf("left after a write that failed part way: %v", names)
	}
	if _, err := mustInitConfigIn(t, dir).WriteSettingsFile(); err != nil {
		t.Errorf("-write-config after the failed one: %v; want the file written", err)
	}
}

// writeCutShort is the child of TestWriteSettingsFileCutShortLeavesNothing:
// it writes the settings file in dir with files limited to cutShortLimit
// bytes, and fails unless the write fails with "file too large" and names
// the path.
func writeCutShort(t *testing.T, dir string) {
	var limit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
		t.Fatal(err)
	}
	lowered := limit
	lowered.Cur = cutShortLimit
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &lowered); err != nil {
		t.Fatal(err)
	}

	path, err := mustInitConfigIn(t, dir).WriteSettingsFile()

	// The limit is put back before anything else is written: under
	// go test -cover the child writes its coverage data as it ends, and
	// that would fail under the limit too.
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
		t.Fatal(err)
	}
	if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "file too large") {
		t.Fatalf("WriteSettingsFile() = %q, %v; want an error that the file is too large, naming it", path, err)
	}
}

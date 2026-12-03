package config

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/harleypig/termreader/internal/common"
)

// killedSaveDirEnv names, in a child process of TestSaveKilledBeforeTheMove,
// the directory of the settings file it saves to and is killed in.
const killedSaveDirEnv = "TERMREADER_TEST_KILLED_SAVE_DIR"

// tempNames returns the names in dir of the files a save writes before it
// moves one onto the settings file.
func tempNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	var names []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "."+common.CONFIGFILE+".") && strings.HasSuffix(e.Name(), ".tmp") {
			names = append(names, e.Name())
		}
	}
	return names
}

// Goes red if a save killed after it wrote the new file and before it moved
// it onto the settings file does not leave that file behind (then the test
// shows nothing: it no longer kills the save at that point), changes the
// settings file, or if the next save does not remove the file it left once
// that is older than staleTempAge (#160). The save runs in a child, this
// test binary again, that kills itself where the move would be.
func TestSaveKilledBeforeTheMove(t *testing.T) {
	if dir := os.Getenv(killedSaveDirEnv); dir != "" {
		renameFile = func(string, string) error {
			self, _ := os.FindProcess(os.Getpid())
			self.Kill()
			select {}
		}
		mustInitConfigIn(t, dir).SaveSettings([]Change{{"readerPages", "two"}})
		t.Fatal("the save was not killed")
	}

	dir := t.TempDir()
	writeConfig(t, dir, "readerPages = one\n")
	cmd := exec.Command(os.Args[0], "-test.run=^TestSaveKilledBeforeTheMove$", "-test.count=1")
	cmd.Env = append(os.Environ(), killedSaveDirEnv+"="+dir)
	out, err := cmd.CombinedOutput()
	if _, killed := err.(*exec.ExitError); !killed {
		t.Fatalf("the child was not killed: %v\n%s", err, out)
	}

	left := tempNames(t, dir)
	if len(left) != 1 {
		t.Fatalf("left after the killed save: %v; want one file", left)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, common.CONFIGFILE)); string(data) != "readerPages = one\n" {
		t.Errorf("the settings file is %q after the killed save, want it as it was", data)
	}

	old := time.Now().Add(-staleTempAge - time.Minute)
	if err := os.Chtimes(filepath.Join(dir, left[0]), old, old); err != nil {
		t.Fatal(err)
	}
	if _, _, err := mustInitConfigIn(t, dir).SaveSettings([]Change{{"readerPages", "two"}}); err != nil {
		t.Fatal(err)
	}
	if left := tempNames(t, dir); len(left) != 0 {
		t.Errorf("left after the next save: %v; want none", left)
	}
}

// Goes red if a save removes a file that may be another running reader's
// in the middle of its own save - one younger than staleTempAge - or a
// file, directory or link that a save does not make, whatever its age.
func TestSaveKeepsTempFilesThatAreNotStale(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, "readerPages = one\n")
	old := time.Now().Add(-staleTempAge - time.Minute)

	young := writeAged(t, dir, "."+common.CONFIGFILE+".123456.tmp", time.Now())
	kept := []string{
		young,
		writeAged(t, dir, "."+common.CONFIGFILE+".backup.tmp", old),
		writeAged(t, dir, "."+common.CONFIGFILE+".123.tmp.x", old),
		writeAged(t, dir, common.CONFIGFILE+".123.tmp", old),
		writeAged(t, dir, "."+common.CONFIGFILE+"..tmp", old),
	}
	subdir := filepath.Join(dir, "."+common.CONFIGFILE+".42.tmp")
	if err := os.Mkdir(subdir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(subdir, old, old); err != nil {
		t.Fatal(err)
	}
	kept = append(kept, filepath.Base(subdir))

	// A link of a temporary file's name to an old regular file: removing
	// it would take what somebody put there, and only a stat that follows
	// the link sees a regular file at all. Without the link the check
	// below cannot tell Lstat from Stat, so it goes red on Stat only
	// because of this entry. Windows may refuse a link to a user that may
	// not make one; the rest of the test still runs there.
	target := writeAged(t, dir, "someone-elses-file", old)
	link := "." + common.CONFIGFILE + ".77.tmp"
	if err := os.Symlink(target, filepath.Join(dir, link)); err == nil {
		kept = append(kept, link, target)
	} else {
		t.Logf("no symbolic link here, its case is not run: %v", err)
	}

	if _, _, err := mustInitConfigIn(t, dir).SaveSettings([]Change{{"readerPages", "two"}}); err != nil {
		t.Fatal(err)
	}
	for _, name := range kept {
		if _, err := os.Lstat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s was removed: %v", name, err)
		}
	}
	if names := tempNames(t, dir); !slices.Contains(names, young) {
		t.Errorf("the young file is gone: %v", names)
	}
}

// writeAged writes an empty file name in dir, modified at modified,
// and returns its name.
func writeAged(t *testing.T, dir, name string, modified time.Time) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, modified, modified); err != nil {
		t.Fatal(err)
	}
	return name
}

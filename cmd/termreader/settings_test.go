package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/harleypig/termreader"
	cf "github.com/harleypig/termreader/internal/config"
	"github.com/harleypig/termreader/internal/testsupport"
)

// The command line's -write-config and -paths (issue #167): what each
// prints, where, and the exit codes. Where the file goes in each branch of
// the order of the directories is tested in internal/config
// (settingsfile_test.go).

// runToBuffers is runWith with standard output kept apart.
func runToBuffers(t *testing.T, args ...string) (code int, stdout, stderr string, ui *fakeUI) {
	t.Helper()
	ui = &fakeUI{}
	var out, errOut bytes.Buffer
	code = runTo(args, &out, &errOut, ui.run)
	return code, out.String(), errOut.String(), ui
}

// snapshot is every path below dir, dir itself included, with its size,
// mode and modification time; nil if dir is not there.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	if _, err := os.Stat(dir); err != nil {
		return nil
	}
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// Not d.Info(): on Windows that is what the directory listing
		// holds, and NTFS brings a directory's time there up to date
		// late, so a directory looked changed when nothing was written.
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		files[path] = fmt.Sprint(info.Mode(), " ", info.ModTime(), " ", info.Size())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// Goes red if -write-config does not write the example where -config-dir
// says, print its path alone on standard output and end with 0; if a second
// run changes the file, by its bytes or its modification time, or ends with
// another code than 1 with the file named; or if the reader then finds a
// problem in the file.
func TestRunWriteConfig(t *testing.T) {
	dir := t.TempDir()
	confDir := filepath.Join(dir, "not", "yet")
	path := filepath.Join(confDir, "termreader.conf")

	code, stdout, stderr, ui := runToBuffers(t, "-config-dir", confDir, "-write-config")
	if code != 0 || stdout != path+"\n" || stderr != "" || ui.started {
		t.Fatalf("exit code %d, standard output %q, standard error %q, UI started %v; want 0, %q, nothing, no UI",
			code, stdout, stderr, ui.started, path+"\n")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != termreader.ConfigExample {
		t.Fatalf("the file holds %d bytes (%v), want the example", len(data), err)
	}

	past := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(path, past, past); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, confDir)
	code, stdout, stderr, _ = runToBuffers(t, "-config-dir", confDir, "-write-config")
	want := "termreader: the settings file " + path + " is there already; it is left as it is\n"
	if code != exitError || stdout != "" || stderr != want {
		t.Errorf("again: exit code %d, standard output %q, standard error %q; want %d, nothing, %q",
			code, stdout, stderr, exitError, want)
	}
	if after := snapshot(t, confDir); !maps.Equal(before, after) {
		t.Errorf("again: the directory changed\nbefore %v\nafter  %v", before, after)
	}

	book := sampleBook(t, dir)
	code, stderr, ui = runWith(t, nil, "-config-dir", confDir, book)
	if code != 0 || stderr != "" || !ui.started || ui.conf.Justify || !ui.conf.UseDb {
		t.Errorf("the reader with the file: exit code %d, standard error %q, UI started %v; want 0, nothing, the UI with the defaults",
			code, stderr, ui.started)
	}
}

// Goes red if a termfb2.conf of an earlier version is not taken for a
// settings file that is there, or if a directory that cannot be made gives
// another code than 1 or a message without the path.
func TestRunWriteConfigFails(t *testing.T) {
	t.Run("termfb2.conf", func(t *testing.T) {
		confDir := t.TempDir()
		old := testsupport.WriteFile(t, filepath.Join(confDir, "termfb2.conf"), []byte("justify = 1\n"))
		code, stdout, stderr, _ := runToBuffers(t, "-config-dir", confDir, "-write-config")
		want := "termreader: the settings file " + old + " is there already; it is left as it is\n"
		if code != exitError || stdout != "" || stderr != want {
			t.Errorf("exit code %d, standard output %q, standard error %q; want %d, nothing, %q",
				code, stdout, stderr, exitError, want)
		}
		if _, err := os.Stat(filepath.Join(confDir, "termreader.conf")); err == nil {
			t.Error("a termreader.conf was made beside termfb2.conf")
		}
	})

	t.Run("a file in the way", func(t *testing.T) {
		file := testsupport.WriteFile(t, filepath.Join(t.TempDir(), "file"), nil)
		confDir := filepath.Join(file, "sub")
		code, stdout, stderr, _ := runToBuffers(t, "-config-dir", confDir, "-write-config")
		prefix := "termreader: cannot write the settings file " + filepath.Join(confDir, "termreader.conf") + ": "
		if code != exitError || stdout != "" || !strings.HasPrefix(stderr, prefix) {
			t.Errorf("exit code %d, standard output %q, standard error %q; want %d, nothing, %q...",
				code, stdout, stderr, exitError, prefix)
		}
	})
}

// Goes red if, for a termreader.conf that is a symbolic link leading
// nowhere, -paths and -write-config do not both call it "a link to TARGET,
// which does not exist" (#160: one said "does not exist", the other "is
// there already"), if -write-config does not end with 1, or if it makes the
// file the link points at.
func TestRunPathsAndWriteConfigLinkNowhere(t *testing.T) {
	confDir := t.TempDir()
	path := filepath.Join(confDir, "termreader.conf")
	target := filepath.Join(confDir, "gone", "termreader.conf")
	if err := os.Symlink(target, path); err != nil {
		t.Skipf("no symbolic link here: %v", err)
	}
	words := "a link to " + target + ", which does not exist"

	code, stdout, stderr, _ := runToBuffers(t, "-config-dir", confDir, "-paths")
	if want := "settings file:    " + path + " (" + words + ")\n"; code != 0 || !strings.HasPrefix(stdout, want) || stderr != "" {
		t.Errorf("-paths: exit code %d, standard output %q, standard error %q; want 0, %q first, nothing",
			code, stdout, stderr, want)
	}

	code, stdout, stderr, _ = runToBuffers(t, "-config-dir", confDir, "-write-config")
	want := "termreader: the settings file " + path + " is " + words + "; it is left as it is\n"
	if code != exitError || stdout != "" || stderr != want {
		t.Errorf("-write-config: exit code %d, standard output %q, standard error %q; want %d, nothing, %q",
			code, stdout, stderr, exitError, want)
	}
	if _, err := os.Lstat(target); err == nil {
		t.Error("-write-config made the file the link points at")
	}
}

// Goes red if -paths says "exists" for a termreader.conf that is a
// directory or a link to one, which a start cannot read as the settings
// (#160), or if -paths and -write-config do not both call a loop of links
// one, where -write-config said "is there already".
func TestRunPathsDirectoryAndLoop(t *testing.T) {
	paths := func(t *testing.T, confDir, want string) {
		t.Helper()
		code, stdout, stderr, _ := runToBuffers(t, "-config-dir", confDir, "-paths")
		want = "settings file:    " + filepath.Join(confDir, "termreader.conf") + " (" + want + ")\n"
		if code != 0 || !strings.HasPrefix(stdout, want) || stderr != "" {
			t.Errorf("-paths: exit code %d, standard output %q, standard error %q; want 0, %q first, nothing",
				code, stdout, stderr, want)
		}
	}
	directory := "a directory, which cannot be read as the settings"

	t.Run("a directory", func(t *testing.T) {
		confDir := t.TempDir()
		if err := os.Mkdir(filepath.Join(confDir, "termreader.conf"), 0o755); err != nil {
			t.Fatal(err)
		}
		paths(t, confDir, directory)
	})

	t.Run("a link to a directory", func(t *testing.T) {
		confDir := t.TempDir()
		if err := os.Symlink(t.TempDir(), filepath.Join(confDir, "termreader.conf")); err != nil {
			t.Skipf("no symbolic link here: %v", err)
		}
		paths(t, confDir, directory)
	})

	t.Run("a loop of links", func(t *testing.T) {
		confDir := t.TempDir()
		path := filepath.Join(confDir, "termreader.conf")
		if err := os.Symlink("termreader.conf", path); err != nil {
			t.Skipf("no symbolic link here: %v", err)
		}
		paths(t, confDir, cf.LinkLoopText)

		code, stdout, stderr, _ := runToBuffers(t, "-config-dir", confDir, "-write-config")
		want := "termreader: the settings file " + path + " is " + cf.LinkLoopText + "; it is left as it is\n"
		if code != exitError || stdout != "" || stderr != want {
			t.Errorf("-write-config: exit code %d, standard output %q, standard error %q; want %d, nothing, %q",
				code, stdout, stderr, exitError, want)
		}
	})
}

// pathsText is what -paths prints for a run whose settings are in settings
// and whose other files are in data; each state is "exists" or "does not
// exist".
func pathsText(settings, settingsState, data, libraryState, lastState, portable string) string {
	return "settings file:    " + filepath.Join(settings, "termreader.conf") + " (" + settingsState + ")\n" +
		"library:          " + filepath.Join(data, "book.db") + " (" + libraryState + ")\n" +
		"last opened book: " + filepath.Join(data, "last") + " (" + lastState + ")\n" +
		"portable:         " + portable + "\n"
}

// Goes red if -paths prints other places than the reader uses, gets
// whether a file exists or the run is portable wrong, writes anything to
// standard error or to the directory - which is the same before and after,
// down to its modification time - or ends with another code than 0.
func TestRunPaths(t *testing.T) {
	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf")

	check := func(name, want string, args ...string) {
		t.Helper()
		before := snapshot(t, dir)
		code, stdout, stderr, ui := runToBuffers(t, args...)
		if code != 0 || stdout != want || stderr != "" || ui.started {
			t.Errorf("%s: exit code %d, standard error %q, UI started %v; want 0, nothing, no UI\nstandard output:\n%s\nwant:\n%s",
				name, code, stderr, ui.started, stdout, want)
		}
		if after := snapshot(t, dir); !maps.Equal(before, after) {
			t.Errorf("%s: something was written\nbefore %v\nafter  %v", name, before, after)
		}
	}

	check("a directory that is not there",
		pathsText(confDir, "does not exist", confDir, "does not exist", "does not exist", "no"),
		"-config-dir", confDir, "-paths")

	// the files a reader leaves; the fake UI of these tests writes neither
	testsupport.WriteFile(t, filepath.Join(confDir, "last"), []byte("book.fb2\n0\n1\n"))
	if err := os.MkdirAll(filepath.Join(confDir, "book.db", "books"), 0o755); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr, _ := runToBuffers(t, "-config-dir", confDir, "-write-config"); code != 0 {
		t.Fatalf("-write-config: exit code %d, %s", code, stderr)
	}
	check("after the reader and -write-config",
		pathsText(confDir, "exists", confDir, "exists", "exists", "no"),
		"-config-dir", confDir, "-paths")

	check("the library switched off",
		pathsText(confDir, "exists", confDir, "exists; the library is off (useDb)", "exists", "no"),
		"-config-dir", confDir, "-o", "useDb=0", "-paths")

	t.Run("termfb2.conf", func(t *testing.T) {
		old := t.TempDir()
		testsupport.WriteFile(t, filepath.Join(old, "termfb2.conf"), nil)
		code, stdout, _, _ := runToBuffers(t, "-config-dir", old, "-paths")
		if want := "settings file:    " + filepath.Join(old, "termfb2.conf") + " (exists)\n"; code != 0 || !strings.HasPrefix(stdout, want) {
			t.Errorf("exit code %d, standard output %q; want 0 and %q first", code, stdout, want)
		}
	})
}

// Goes red if the places -paths prints in the system's directories, or in
// portable mode, differ from those of the reader, or if -write-config
// writes the file beside the executable without being asked.
func TestRunPathsAndWriteConfigWithoutConfigDir(t *testing.T) {
	binDir, home := t.TempDir(), t.TempDir()
	t.Cleanup(cf.SetSystemDirs(binDir, home))
	t.Setenv(cf.ConfigDirEnv, "")
	settings := filepath.Join(home, "system", "config", "termreader")
	data := filepath.Join(home, "system", "data", "termreader")

	code, stdout, _, _ := runToBuffers(t, "-paths")
	if want := pathsText(settings, "does not exist", data, "does not exist", "does not exist", "no"); code != 0 || stdout != want {
		t.Errorf("system: exit code %d, standard output\n%s\nwant\n%s", code, stdout, want)
	}

	code, stdout, _, _ = runToBuffers(t, "-write-config")
	if want := filepath.Join(settings, "termreader.conf") + "\n"; code != 0 || stdout != want {
		t.Errorf("-write-config: exit code %d, standard output %q, want 0 and %q", code, stdout, want)
	}
	if entries, _ := os.ReadDir(binDir); len(entries) != 0 {
		t.Errorf("written beside the executable: %v", entries)
	}

	// portable
	testsupport.WriteFile(t, filepath.Join(binDir, "termreader.conf"), nil)
	code, stdout, _, _ = runToBuffers(t, "-paths")
	if want := pathsText(binDir, "exists", binDir, "does not exist", "does not exist", "yes"); code != 0 || stdout != want {
		t.Errorf("portable: exit code %d, standard output\n%s\nwant\n%s", code, stdout, want)
	}
	code, stdout, stderr, _ := runToBuffers(t, "-write-config")
	if code != exitError || stdout != "" || !strings.Contains(stderr, filepath.Join(binDir, "termreader.conf")) {
		t.Errorf("portable -write-config: exit code %d, standard output %q, standard error %q", code, stdout, stderr)
	}
}

// Goes red if -write-config or -paths given with the other, with -add or
// with a book does anything but say so with the usage text and end with the
// code of a wrong option; or if -write-config refuses with the library off.
func TestRunWriteConfigAndPathsUsage(t *testing.T) {
	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf")
	book := sampleBook(t, dir)

	tests := []struct {
		args []string
		msg  string
	}{
		{[]string{"-write-config", "-paths"}, "-write-config and -paths cannot be given together"},
		{[]string{"-write-config", "-add", book}, "-write-config and -add cannot be given together"},
		{[]string{"-paths", "-add"}, "-paths and -add cannot be given together"},
		{[]string{"-write-config", book}, "-write-config takes no book"},
		{[]string{"-paths", book}, "-paths takes no book"},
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

	code, stdout, _, _ := runToBuffers(t, "-config-dir", confDir, "-o", "useDb=0", "-write-config")
	if want := filepath.Join(confDir, "termreader.conf") + "\n"; code != 0 || stdout != want {
		t.Errorf("the library off: exit code %d, standard output %q; want 0 and %q", code, stdout, want)
	}
}

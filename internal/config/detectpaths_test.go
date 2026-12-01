package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harleypig/termfb2/internal/common"
)

// The tests in this file swap the package variables executable, userHomeDir
// and getwd, so none of them runs in parallel. Each swap is put back with
// t.Cleanup.

// swap sets *v to fake for the rest of the test.
func swap[T any](t *testing.T, v *T, fake T) {
	t.Helper()
	saved := *v
	t.Cleanup(func() { *v = saved })
	*v = fake
}

// noPortableExecutable makes the executable live in an empty directory, so
// that no configuration file next to it switches on portable mode.
func noPortableExecutable(t *testing.T) string {
	t.Helper()
	binDir := t.TempDir()
	swap(t, &executable, func() (string, error) {
		return filepath.Join(binDir, "termfb2"), nil
	})
	return binDir
}

func TestInitConfigWithoutHomeOrCurrentDirectory(t *testing.T) {
	// With neither a home directory nor a current directory there is no
	// place for the settings, and InitConfigIn says so, naming both reasons
	// and the two ways to give a directory. Goes red if a configuration
	// with no usable directory is returned instead.
	t.Setenv(ConfigDirEnv, "")
	noPortableExecutable(t)
	swap(t, &userHomeDir, func() (string, error) { return "", errors.New("no home here") })
	swap(t, &getwd, func() (string, error) { return "", errors.New("no cwd here") })

	conf, err := InitConfigIn("")
	if err == nil {
		t.Fatalf("InitConfigIn returned no error and the directory %q", conf.Dir())
	}
	if conf != nil {
		t.Errorf("InitConfigIn returned a configuration with its error: %+v", conf)
	}
	for _, want := range []string{"no home here", "no cwd here", "-config-dir", ConfigDirEnv} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not say %q", err, want)
		}
	}

	// A directory that is asked for needs neither of them. Goes red if the
	// home directory is looked for before the directory asked for.
	dir := t.TempDir()
	conf, err = InitConfigIn(dir)
	if err != nil {
		t.Fatalf("InitConfigIn(%q): %v", dir, err)
	}
	if conf.Dir() != dir {
		t.Errorf("Dir() = %q, want %q", conf.Dir(), dir)
	}
}

func TestInitConfigWithoutExecutablePath(t *testing.T) {
	// Without the path of the executable there is no portable mode: a
	// configuration file in the current directory is not mistaken for one
	// next to the executable. Goes red if BinPath becomes "." (the
	// directory of an empty path) and the current directory is taken for
	// the directory of the executable.
	t.Setenv(ConfigDirEnv, "")
	swap(t, &executable, func() (string, error) { return "", errors.New("no executable path") })
	cwd := t.TempDir()
	writeConfig(t, cwd, "justify = 1\n")
	t.Chdir(cwd)

	conf := mustInitConfigIn(t, "")

	if conf.BinPath != "" || conf.Portable {
		t.Errorf("BinPath = %q, Portable = %v; want no executable directory and no portable mode",
			conf.BinPath, conf.Portable)
	}
	if want := filepath.Join(testHome, common.VENDOR, common.APPNAME); conf.Dir() != want {
		t.Errorf("Dir() = %q, want %q in the home directory", conf.Dir(), want)
	}
	if conf.Justify {
		t.Error("the configuration file in the current directory was read")
	}
}

func TestDirIsTheDirectoryInUse(t *testing.T) {
	// Dir is where the other packages put the library: it is the directory
	// the settings were looked for in. Goes red if Dir returns anything
	// else, such as the directory of the executable.
	t.Setenv(ConfigDirEnv, "")
	noPortableExecutable(t)

	given := t.TempDir()
	if got := mustInitConfigIn(t, given).Dir(); got != given {
		t.Errorf("with -config-dir: Dir() = %q, want %q", got, given)
	}
	home := filepath.Join(testHome, common.VENDOR, common.APPNAME)
	if got := mustInitConfigIn(t, "").Dir(); got != home {
		t.Errorf("in the home directory: Dir() = %q, want %q", got, home)
	}
}

func TestSaveLastFileInfoKeepsTheOldFileWhenTheNewOneCannotBeWritten(t *testing.T) {
	// The temporary file cannot be written: a directory is in its place.
	// The save fails with the error of that write, and the last file that
	// was there before is left as it was. Goes red if the failed write is
	// not noticed and the rename that follows is what fails, or replaces
	// the old file.
	dir := t.TempDir()
	conf := &Config{confPath: dir}
	if err := conf.SaveLastFileInfo(LastFileInfo{File: "old.fb2", Position: 1, Length: 10}); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, common.LASTFILE+".tmp"), 0o755); err != nil {
		t.Fatal(err)
	}

	err := conf.SaveLastFileInfo(LastFileInfo{File: "new.fb2", Position: 2, Length: 20})
	if err == nil {
		t.Fatal("saving with a directory in the place of the temporary file returned no error")
	}
	var pathErr *fs.PathError
	if !errors.As(err, &pathErr) || !strings.Contains(err.Error(), "cannot save the last opened book") {
		t.Errorf("error = %q (%T), want the error of writing the temporary file", err, errors.Unwrap(err))
	}
	if last := conf.ReadLastFileInfo(); last.File != "old.fb2" || last.Position != 1 || last.Length != 10 {
		t.Errorf("read back %q %d/%d, want the old old.fb2 1/10", last.File, last.Position, last.Length)
	}
}

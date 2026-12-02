package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/harleypig/termfb2/internal/common"
)

// The tests in this file swap the package variables executable, userHomeDir,
// getwd, userConfigDir and userDataDir, so none of them runs in parallel. Each swap is put back with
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
	_, home := systemDirs(t)
	swap(t, &executable, func() (string, error) { return "", errors.New("no executable path") })
	cwd := t.TempDir()
	writeConfig(t, cwd, "justify = 1\n")
	t.Chdir(cwd)
	mkOldDir(t, home)

	conf := mustInitConfigIn(t, "")

	if conf.BinPath != "" || conf.Portable {
		t.Errorf("BinPath = %q, Portable = %v; want no executable directory and no portable mode",
			conf.BinPath, conf.Portable)
	}
	if want := filepath.Join(home, common.VENDOR, common.APPNAME); conf.Dir() != want {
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
	_, home := systemDirs(t)

	given := t.TempDir()
	if got := mustInitConfigIn(t, given).Dir(); got != given {
		t.Errorf("with -config-dir: Dir() = %q, want %q", got, given)
	}
	old := mkOldDir(t, home)
	if got := mustInitConfigIn(t, "").Dir(); got != old {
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

// mkOldDir makes the directory of an earlier version in home, and returns
// it.
func mkOldDir(t *testing.T, home string) string {
	t.Helper()
	dir := filepath.Join(home, common.VENDOR, common.APPNAME)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// Each branch of the order in which detectPaths looks for the directories,
// in a home directory of its own.
func TestDetectPathsOrder(t *testing.T) {
	failing := errors.New("no such directory here")

	tests := []struct {
		name string
		// what is there before the start
		given, env, portable, oldDir bool
		configErr, dataErr           error
		// where the settings and the rest are: "given", "env", "bin", "old",
		// or "new" (the system's directories)
		settings, data string
	}{
		{name: "new installation", settings: "new", data: "new"},
		{name: "earlier installation", oldDir: true, settings: "old", data: "old"},
		{name: "no directory for settings", configErr: failing, settings: "old", data: "old"},
		{name: "no directory for data", dataErr: failing, settings: "old", data: "old"},
		{name: "portable wins over an earlier installation", portable: true, oldDir: true, settings: "bin", data: "bin"},
		{name: "TERMFB2_CONFIG_DIR wins over portable", env: true, portable: true, oldDir: true, settings: "env", data: "env"},
		{name: "-config-dir wins over all", given: true, env: true, portable: true, oldDir: true,
			settings: "given", data: "given"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			dirs := map[string]string{
				"given": filepath.Join(home, "given"),
				"env":   filepath.Join(home, "env"),
				"bin":   noPortableExecutable(t),
				"old":   filepath.Join(home, common.VENDOR, common.APPNAME),
			}
			swap(t, &userHomeDir, func() (string, error) { return home, nil })
			swap(t, &userConfigDir, func() (string, error) { return filepath.Join(home, "config"), tt.configErr })
			swap(t, &userDataDir, func(h string) (string, error) {
				if h != home {
					t.Errorf("userDataDir(%q), want the home directory %q", h, home)
				}
				return filepath.Join(home, "data"), tt.dataErr
			})
			newSettings := filepath.Join(home, "config", "termfb2")
			newData := filepath.Join(home, "data", "termfb2")

			t.Setenv(ConfigDirEnv, "")
			if tt.env {
				t.Setenv(ConfigDirEnv, dirs["env"])
			}
			if tt.portable {
				writeConfig(t, dirs["bin"], "")
			}
			if tt.oldDir {
				if err := os.MkdirAll(dirs["old"], 0o755); err != nil {
					t.Fatal(err)
				}
			}
			given := ""
			if tt.given {
				given = dirs["given"]
			}

			conf := mustInitConfigIn(t, given)

			wantSettings, wantData := dirs[tt.settings], dirs[tt.data]
			if tt.settings == "new" {
				wantSettings, wantData = newSettings, newData
			}
			if conf.SettingsDir() != wantSettings || conf.Dir() != wantData {
				t.Errorf("settings in %q, the rest in %q; want %q and %q",
					conf.SettingsDir(), conf.Dir(), wantSettings, wantData)
			}
			if conf.Portable != (tt.settings == "bin") {
				t.Errorf("Portable = %v", conf.Portable)
			}
			// nothing is made in the old place by looking
			if !tt.oldDir {
				if _, err := os.Stat(dirs["old"]); !os.IsNotExist(err) {
					t.Errorf("%s is there: %v", dirs["old"], err)
				}
			}
		})
	}
}

// In a new installation the settings file is read from the directory for
// settings, and the last opened book is kept in the directory for data.
func TestNewInstallationUsesBothDirectories(t *testing.T) {
	home := t.TempDir()
	t.Setenv(ConfigDirEnv, "")
	noPortableExecutable(t)
	swap(t, &userHomeDir, func() (string, error) { return home, nil })
	swap(t, &userConfigDir, func() (string, error) { return filepath.Join(home, "config"), nil })
	swap(t, &userDataDir, func(string) (string, error) { return filepath.Join(home, "data"), nil })
	settings := filepath.Join(home, "config", "termfb2")
	data := filepath.Join(home, "data", "termfb2")
	writeConfig(t, settings, "justify = 1\nnoSuchOption = 1\n")

	conf := mustInitConfigIn(t, "")
	if !conf.Justify {
		t.Error("the settings file in the directory for settings was not read")
	}
	if p := conf.Problems(); len(p) != 1 || p[0].File != filepath.Join(settings, common.CONFIGFILE) {
		t.Errorf("problems %v, want one in %s", p, filepath.Join(settings, common.CONFIGFILE))
	}
	if err := conf.SaveLastFileInfo(LastFileInfo{File: "book.fb2", Length: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(data, common.LASTFILE)); err != nil {
		t.Errorf("the last file is not in the directory for data: %v", err)
	}
	if _, err := os.Stat(filepath.Join(settings, common.LASTFILE)); !os.IsNotExist(err) {
		t.Errorf("the last file is in the directory for settings: %v", err)
	}
}

func TestSystemDataDir(t *testing.T) {
	home := filepath.Join(string(filepath.Separator)+"home", "reader")
	abs := filepath.Join(string(filepath.Separator)+"xdg", "data")
	if runtime.GOOS == "windows" {
		abs = `C:\xdg\data`
	}

	tests := []struct {
		goos string
		env  map[string]string
		want string
		err  bool
	}{
		{goos: "linux", want: filepath.Join(home, ".local", "share")},
		{goos: "linux", env: map[string]string{"XDG_DATA_HOME": abs}, want: abs},
		{goos: "freebsd", env: map[string]string{"XDG_DATA_HOME": "relative/data"}, want: filepath.Join(home, ".local", "share")},
		{goos: "darwin", env: map[string]string{"XDG_DATA_HOME": abs}, want: filepath.Join(home, "Library", "Application Support")},
		{goos: "plan9", want: filepath.Join(home, "lib")},
		{goos: "windows", env: map[string]string{"LocalAppData": abs}, want: abs},
		{goos: "windows", err: true},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.goos, tt.env), func(t *testing.T) {
			got, err := systemDataDir(tt.goos, func(name string) string { return tt.env[name] }, home)
			if (err != nil) != tt.err || got != tt.want {
				t.Errorf("systemDataDir = %q, %v; want %q and an error %v", got, err, tt.want, tt.err)
			}
		})
	}
}

// SetSystemDirs puts its directories in place of the system's and gives the
// system's back when its restore function is called. Goes red if a lookup
// is left out of either half, or if the default lookup of the directory for
// data stops asking systemDataDir: no other test runs that default, since
// every one that starts a configuration sets the directories.
func TestSetSystemDirs(t *testing.T) {
	binDir, home := t.TempDir(), t.TempDir()
	restore := SetSystemDirs(binDir, home)
	exe, exeErr := executable()
	gotHome, homeErr := userHomeDir()
	settings, settingsErr := userConfigDir()
	data, dataErr := userDataDir(home)
	restore()

	for _, c := range []struct {
		name, got, want string
		err             error
	}{
		{"executable", exe, filepath.Join(binDir, common.APPNAME), exeErr},
		{"userHomeDir", gotHome, home, homeErr},
		{"userConfigDir", settings, filepath.Join(home, "system", "config"), settingsErr},
		{"userDataDir", data, filepath.Join(home, "system", "data"), dataErr},
	} {
		if c.got != c.want || c.err != nil {
			t.Errorf("%s while set = %q, %v; want %q", c.name, c.got, c.err, c.want)
		}
	}

	// After restore the lookups are the system's again.
	realExe, _ := os.Executable()
	if got, _ := executable(); got != realExe {
		t.Errorf("executable after restore = %q, want %q", got, realExe)
	}
	if got, _ := userHomeDir(); got == home {
		t.Error("userHomeDir after restore still gives the test's home")
	}
	if got, _ := userConfigDir(); got == settings {
		t.Error("userConfigDir after restore still gives the test's directory")
	}
	wantData, wantErr := systemDataDir(runtime.GOOS, os.Getenv, home)
	if got, err := userDataDir(home); got != wantData || (err != nil) != (wantErr != nil) {
		t.Errorf("userDataDir after restore = %q, %v; want %q, %v", got, err, wantData, wantErr)
	}
}

// SetNoHomeDir takes the home and the current directory away, so that the
// configuration cannot find a directory, and gives both back when its
// restore function is called. Goes red if either lookup is left out of
// either half, or if the executable is not taken from binDir.
func TestSetNoHomeDir(t *testing.T) {
	binDir := t.TempDir()
	t.Setenv(ConfigDirEnv, "")
	homeErr, cwdErr := errors.New("no home here"), errors.New("no current directory here")

	restore := SetNoHomeDir(binDir, homeErr, cwdErr)
	exe, _ := executable()
	_, gotHomeErr := userHomeDir()
	_, gotCwdErr := getwd()
	conf, initErr := InitConfigIn("")
	restore()

	if want := filepath.Join(binDir, common.APPNAME); exe != want {
		t.Errorf("executable while set = %q, want %q", exe, want)
	}
	if gotHomeErr != homeErr || gotCwdErr != cwdErr {
		t.Errorf("errors while set = %v and %v, want %v and %v", gotHomeErr, gotCwdErr, homeErr, cwdErr)
	}
	want := fmt.Sprintf("cannot find a directory for the settings: no home directory (%v) "+
		"and no current directory (%v); use -config-dir or %s", homeErr, cwdErr, ConfigDirEnv)
	if conf != nil || initErr == nil || initErr.Error() != want {
		t.Errorf("InitConfigIn while set = %v, %v; want no configuration and %q", conf, initErr, want)
	}

	// After restore the lookups are the system's again.
	if _, err := userHomeDir(); err == homeErr {
		t.Error("userHomeDir after restore still gives the test's error")
	}
	if _, err := getwd(); err == cwdErr {
		t.Error("getwd after restore still gives the test's error")
	}
	realExe, _ := os.Executable()
	if got, _ := executable(); got != realExe {
		t.Errorf("executable after restore = %q, want %q", got, realExe)
	}
}

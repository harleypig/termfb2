package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/harleypig/termreader"
	"github.com/harleypig/termreader/internal/common"
	"github.com/harleypig/termreader/internal/testsupport"
)

// The settings file the program writes when asked (issue #167). Like the
// tests of detectPaths, these swap package variables and do not run in
// parallel.

// Goes red if the file is written anywhere but where the same start reads
// it, in any branch of the order of detectPaths; if it is written beside the
// executable, or makes the next start portable; or if a file that makes the
// start portable is touched.
func TestWriteSettingsFileInEachPlace(t *testing.T) {
	for _, tt := range pathsCases() {
		t.Run(tt.name, func(t *testing.T) {
			dirs, _, given := arrangePaths(t, tt)
			conf := mustInitConfigIn(t, given)

			path, err := conf.WriteSettingsFile()

			if tt.settings == "bin" {
				// portable: the file that makes it so is there already
				var exists *SettingsFileExistsError
				if !errors.As(err, &exists) || exists.Path != path || filepath.Dir(path) != dirs["bin"] {
					t.Fatalf("WriteSettingsFile() = %q, %v; want the file beside the executable named", path, err)
				}
				if data, _ := os.ReadFile(path); len(data) != 0 {
					t.Errorf("the file beside the executable was written: %q", data)
				}
				return
			}

			if err != nil {
				t.Fatalf("WriteSettingsFile: %v", err)
			}
			if want := filepath.Join(dirs[tt.settings], common.CONFIGFILE); path != want {
				t.Errorf("written to %q, want %q", path, want)
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != termreader.ConfigExample {
				t.Errorf("the file written holds %d bytes (%v), want the example", len(data), err)
			}
			for name, before := range map[string]bool{common.CONFIGFILE: tt.portable, common.OLDCONFIGFILE: tt.oldPortable} {
				if _, err := os.Stat(filepath.Join(dirs["bin"], name)); (err == nil) != before {
					t.Errorf("%s beside the executable: there before %v, stat after: %v", name, before, err)
				}
			}

			next := mustInitConfigIn(t, given)
			if next.Portable || next.SettingsFile() != path || len(next.Problems()) != 0 {
				t.Errorf("the next start: portable %v, settings %q, problems %v; want not portable, %q, none",
					next.Portable, next.SettingsFile(), next.Problems(), path)
			}
		})
	}
}

// Goes red if the text the program writes is not the example of the
// repository, so that the test of the example
// (TestInitConfigExampleFileHasNoProblems) would not cover it; if it has a
// problem when it is read back; or if it switches any option on.
func TestWrittenSettingsFileIsTheExample(t *testing.T) {
	repo, err := os.ReadFile(filepath.Join("..", "..", "termreader.conf.example"))
	if err != nil {
		t.Fatal(err)
	}
	if termreader.ConfigExample != string(repo) {
		t.Fatal("the example in the program is not termreader.conf.example")
	}

	written := mustInitConfigIn(t, t.TempDir())
	path, err := written.WriteSettingsFile()
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); string(data) != string(repo) {
		t.Fatal("the file written is not termreader.conf.example")
	}

	read := mustInitConfigIn(t, written.SettingsDir())
	if problems := read.Problems(); len(problems) != 0 {
		t.Errorf("problems in the file written: %v", problems)
	}
	none := mustInitConfigIn(t, t.TempDir())
	for _, conf := range []*Config{read, none} {
		conf.confPath, conf.settingsPath = "", ""
	}
	if !reflect.DeepEqual(read, none) {
		t.Errorf("with the file written: %+v\nwithout a file:      %+v", read, none)
	}
}

// Goes red if a settings file that is there, under the new name or the old
// one, is changed at all - its bytes or its modification time - or is not
// named in the error, or if a second file is made beside it.
func TestWriteSettingsFileNeverOverwrites(t *testing.T) {
	tests := []struct {
		name  string
		there []string // the files that are there
		named string   // the one the error names
	}{
		{"termreader.conf", []string{common.CONFIGFILE}, common.CONFIGFILE},
		{"termfb2.conf of an earlier version", []string{common.OLDCONFIGFILE}, common.OLDCONFIGFILE},
		{"both", []string{common.CONFIGFILE, common.OLDCONFIGFILE}, common.CONFIGFILE},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			past := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
			for _, name := range tt.there {
				path := testsupport.WriteFile(t, filepath.Join(dir, name), []byte("justify = 1\n"))
				if err := os.Chtimes(path, past, past); err != nil {
					t.Fatal(err)
				}
			}

			path, err := mustInitConfigIn(t, dir).WriteSettingsFile()

			want := filepath.Join(dir, tt.named)
			var exists *SettingsFileExistsError
			if !errors.As(err, &exists) || exists.Path != want || path != want || !errors.Is(err, fs.ErrExist) {
				t.Fatalf("WriteSettingsFile() = %q, %v; want a *SettingsFileExistsError for %s", path, err, want)
			}
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q does not name %s", err, want)
			}
			entries, _ := os.ReadDir(dir)
			if len(entries) != len(tt.there) {
				t.Errorf("%d files in the directory, want %d", len(entries), len(tt.there))
			}
			for _, name := range tt.there {
				info, err := os.Stat(filepath.Join(dir, name))
				if err != nil {
					t.Fatal(err)
				}
				data, _ := os.ReadFile(filepath.Join(dir, name))
				if string(data) != "justify = 1\n" || !info.ModTime().Equal(past) {
					t.Errorf("%s: %q, modified %v; want it as it was", name, data, info.ModTime())
				}
			}
		})
	}
}

// Goes red if a directory that is not there is not made, or if one that
// cannot be made or written to gives an error without the path.
func TestWriteSettingsFileDirectory(t *testing.T) {
	t.Run("not there", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "a", "b")
		path, err := mustInitConfigIn(t, dir).WriteSettingsFile()
		if err != nil || path != filepath.Join(dir, common.CONFIGFILE) {
			t.Fatalf("WriteSettingsFile() = %q, %v", path, err)
		}
		if _, err := os.Stat(path); err != nil {
			t.Error(err)
		}
	})

	t.Run("a file in the way", func(t *testing.T) {
		file := testsupport.WriteFile(t, filepath.Join(t.TempDir(), "file"), nil)
		dir := filepath.Join(file, "sub")
		_, err := mustInitConfigIn(t, dir).WriteSettingsFile()
		var exists *SettingsFileExistsError
		if err == nil || errors.As(err, &exists) || !strings.Contains(err.Error(), filepath.Join(dir, common.CONFIGFILE)) {
			t.Errorf("error %v, want one that it cannot be written, naming the settings file", err)
		}
	})

	t.Run("cannot be written to", func(t *testing.T) {
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("the mode of a directory does not keep this user from writing")
		}
		dir := t.TempDir()
		if err := os.Chmod(dir, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(dir, 0o755) })

		_, err := mustInitConfigIn(t, dir).WriteSettingsFile()
		if !errors.Is(err, fs.ErrPermission) || !strings.Contains(err.Error(), filepath.Join(dir, common.CONFIGFILE)) {
			t.Errorf("error %v, want a permission error that names the settings file", err)
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 0 {
			t.Errorf("left behind: %v", entries)
		}
	})
}

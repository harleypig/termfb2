package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/harleypig/termreader/internal/common"
)

// SettingsUnread is true only for a settings file that is there and cannot
// be read (#160): not for a file that reads, nor for no file at all, which
// sets nothing.
//
// Goes red if a missing file counts as unread, or a directory in the
// file's place, which cannot be read as a file, does not.
func TestSettingsUnread(t *testing.T) {
	for _, c := range []struct {
		name string
		make func(path string) error
		want bool
	}{
		{"no file", func(string) error { return nil }, false},
		{"a file", func(path string) error { return os.WriteFile(path, []byte("textColor = red\n"), 0o644) }, false},
		{"a directory", func(path string) error { return os.Mkdir(path, 0o755) }, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := c.make(filepath.Join(dir, common.CONFIGFILE)); err != nil {
				t.Fatal(err)
			}
			conf, err := InitConfigIn(dir)
			if err != nil {
				t.Fatal(err)
			}
			if got := conf.SettingsUnread(); got != c.want {
				t.Errorf("SettingsUnread %v, want %v (problems %v)", got, c.want, conf.Problems())
			}
		})
	}
}

package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/common"
)

// LinkNowhere names the name that is not there. For one link that is its
// target as it is written; past a link to another link, the last link's
// target, with that link's directory in front of a relative one.
//
// Goes red if a chain of two links is called "a link to" its first hop
// (#160: "a link to hop, which does not exist" while hop is there, a link
// itself), if a link to something that is there is called a link to
// nothing, whether a file or a directory, or if a single link's target is
// rewritten.
func TestLinkNowhere(t *testing.T) {
	dir := t.TempDir()
	mustLink := func(target, name string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.Symlink(target, path); err != nil {
			t.Skipf("no symbolic link here: %v", err)
		}
		return path
	}
	if err := os.WriteFile(filepath.Join(dir, "real"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name, path, target string
		ok                 bool
	}{
		{"one link, relative", mustLink("gone", "one"), "gone", true},
		{"two links", mustLink("hop", "two"), filepath.Join(dir, "sub", "gone"), true},
		{"a link to a file", mustLink("real", "tofile"), "", false},
		{"a link to a directory", mustLink("sub", "todir"), "", false},
		{"a file", filepath.Join(dir, "real"), "", false},
		{"nothing at all", filepath.Join(dir, "absent"), "", false},
	}
	// hop leads from dir into sub, where its relative target is read
	mustLink(filepath.Join("sub", "gone"), "hop")

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if target, ok := LinkNowhere(tt.path); target != tt.target || ok != tt.ok {
				t.Errorf("LinkNowhere = %q, %v; want %q, %v", target, ok, tt.target, tt.ok)
			}
		})
	}
}

// A save from the settings screen to a settings file that is a link to
// nothing is refused with the words -paths and -write-config use, and makes
// nothing where the link points.
//
// Goes red if the refusal says only "no such file or directory" (#160: the
// screen did not say the file is a link to nothing), if it is not a
// *SettingsWriteError, or if the save makes the file the link points at.
func TestSaveSettingsLinkNowhere(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "gone", common.CONFIGFILE)
	if err := os.Symlink(target, filepath.Join(dir, common.CONFIGFILE)); err != nil {
		t.Skipf("no symbolic link here: %v", err)
	}

	_, created, err := mustInitConfigIn(t, dir).SaveSettings([]Change{{"readerPages", "two"}})
	var writeErr *SettingsWriteError
	if !errors.As(err, &writeErr) || created {
		t.Fatalf("err = %v, created %v; want a *SettingsWriteError", err, created)
	}
	if want := "it is " + LinkNowhereText(target) + "; the file is not changed"; !strings.HasSuffix(err.Error(), want) {
		t.Errorf("err = %q, want it to end with %q", err, want)
	}
	if _, err := os.Lstat(target); err == nil {
		t.Error("the save made the file the link points at")
	}
}

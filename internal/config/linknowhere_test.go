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
// rewritten; or if a ".." in a later link is read by the name and not from
// where a linked directory really is.
func TestLinkNowhere(t *testing.T) {
	// resolved, as LinkNowhere resolves the directory of a later link
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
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
		{"a .. past a linked directory", mustLink(filepath.Join("insub", "up"), "dotdot"),
			filepath.Join(dir, "sub", "gone"), true},
		{"a file", filepath.Join(dir, "real"), "", false},
		{"nothing at all", filepath.Join(dir, "absent"), "", false},
	}
	// hop leads from dir into sub, where its relative target is read
	mustLink(filepath.Join("sub", "gone"), "hop")
	// insub is sub/deep under another name, and up, in it, leads to
	// ../gone: sub/gone, where by the name insub/.. it would be dir/gone
	if err := os.Mkdir(filepath.Join(dir, "sub", "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustLink(filepath.Join("sub", "deep"), "insub")
	if err := os.Symlink(filepath.Join("..", "gone"), filepath.Join(dir, "sub", "deep", "up")); err != nil {
		t.Fatal(err)
	}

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

// A loop of links in the settings file's place is said to be one (#160):
// -write-config said "is there already". Goes red if LinkLoop misses a loop
// of one link or of two, or takes a link to a file or one that leads
// nowhere for a loop.
func TestLinkLoop(t *testing.T) {
	dir := t.TempDir()
	link := func(target, name string) string {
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

	self := link("self", "self")
	a := link("b", "a")
	link("a", "b")
	toFile := link("real", "tofile")
	nowhere := link("gone", "nowhere")

	for path, want := range map[string]bool{self: true, a: true, toFile: false, nowhere: false} {
		if got := LinkLoop(path); got != want {
			t.Errorf("LinkLoop(%s) = %v, want %v", filepath.Base(path), got, want)
		}
	}

	conf := mustInitConfigIn(t, dir)
	if err := os.Symlink(common.CONFIGFILE, filepath.Join(dir, common.CONFIGFILE)); err != nil {
		t.Fatal(err)
	}
	_, err := conf.WriteSettingsFile()
	var exists *SettingsFileExistsError
	if !errors.As(err, &exists) || !exists.Loop || !strings.Contains(err.Error(), LinkLoopText) {
		t.Errorf("WriteSettingsFile on a loop: %v", err)
	}
}

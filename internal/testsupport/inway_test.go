package testsupport

import (
	"os"
	"path/filepath"
	"testing"
)

// Goes red if, with DirInTheWay, a file can still be written or removed in
// its place (the tests that use it would then not see a save fail), or if
// the function it returns leaves the next write failing; with a file there
// before and with none.
func TestDirInTheWay(t *testing.T) {
	for _, there := range []bool{true, false} {
		path := filepath.Join(t.TempDir(), "record.json")
		if there {
			WriteFile(t, path, []byte("{}"))
		}

		remove := DirInTheWay(t, path)
		if err := os.WriteFile(path, []byte("{}"), 0o644); err == nil {
			t.Errorf("file there %v: a write in the place of the directory worked", there)
		}
		if err := os.Remove(path); err == nil {
			t.Errorf("file there %v: the directory was removed like a file", there)
		}

		remove()
		if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
			t.Errorf("file there %v: after remove the write fails: %v", there, err)
		}
	}
}

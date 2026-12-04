package testsupport

import (
	"os"
	"path/filepath"
	"testing"
)

// DirInTheWay puts a directory that is not empty in the place of the file
// path, so that a save of the file fails, and so does its removal, whoever
// runs the tests: a directory that is not empty can be neither replaced nor
// removed like a file, also by the administrator, where a read-only
// directory (ReadOnlyDir) stops nobody. A file at path is removed first;
// none need be there. The function it returns removes the directory again,
// so that the next save works.
func DirInTheWay(tb testing.TB, path string) (remove func()) {
	tb.Helper()
	if err := os.RemoveAll(path); err != nil {
		tb.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(path, "in the way"), 0o755); err != nil {
		tb.Fatal(err)
	}
	return func() {
		tb.Helper()
		if err := os.RemoveAll(path); err != nil {
			tb.Fatal(err)
		}
	}
}

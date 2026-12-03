package testsupport

import (
	"errors"
	"io/fs"
	"os"
	"testing"
)

// WriteRefused returns what the operating system says when a file is
// created in dir, a directory made read-only by ReadOnlyDir: "permission
// denied" on Linux and macOS, "Access is denied." on Windows. It fails the
// test if the file can be created, so a test that expects the refusal does
// not pass on a directory that can be written after all.
func WriteRefused(tb testing.TB, dir string) string {
	tb.Helper()
	f, err := os.CreateTemp(dir, "write-refused-")
	if err == nil {
		name := f.Name()
		f.Close()
		os.Remove(name)
		tb.Fatalf("a file could be created in %s, which should be read-only", dir)
	}
	var pathErr *fs.PathError
	if !errors.As(err, &pathErr) {
		tb.Fatalf("creating a file in %s: %v, want an error of the operating system", dir, err)
	}
	return pathErr.Err.Error()
}

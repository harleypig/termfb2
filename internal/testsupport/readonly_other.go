//go:build !windows

package testsupport

import (
	"os"
	"testing"
)

// ReadOnlyDir makes dir one that the program cannot create files in, until
// the test ends: its permission bits allow no writing. The administrator
// may write everywhere, so the test is skipped for one.
//
// The terminal tests have their own copy (internal/termtest), which this
// one follows; a change to either belongs in both.
func ReadOnlyDir(tb testing.TB, dir string) {
	tb.Helper()
	if os.Geteuid() == 0 {
		tb.Skip("file permissions do not stop the administrator")
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { os.Chmod(dir, 0o755) })
}

//go:build windows

package testsupport

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// ReadOnlyDir makes dir one that the program cannot create files in, until
// the test ends. The permission bits of chmod do not do that on Windows; an
// entry of the access control list of the directory that denies the user
// who runs the tests to add a file or a directory to it (WD, AD) does. The
// owner of a directory may change its list, so this needs no administrator,
// and an administrator is stopped by it as well. Reading the directory and
// writing in its subdirectories stay allowed.
//
// The terminal tests have their own copy (internal/termtest), which this
// one follows; a change to either belongs in both.
func ReadOnlyDir(tb testing.TB, dir string) {
	tb.Helper()
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		tb.Fatalf("who runs the tests: %v", err)
	}
	who := "*" + user.User.Sid.String()
	icacls := func(args ...string) error {
		out, err := exec.Command("icacls", append([]string{dir}, args...)...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("icacls %s %s: %v\n%s", dir, strings.Join(args, " "), err, out)
		}
		return nil
	}
	if err := icacls("/deny", who+":(WD,AD)"); err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() {
		if err := icacls("/remove:d", who); err != nil {
			tb.Error(err)
		}
	})
}

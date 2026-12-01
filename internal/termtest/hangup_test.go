//go:build terminal && !windows

package termtest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The terminal is closed under the reader: tmux, the terminal of these
// tests, is ended, and the program gets a hangup (SIGHUP) with no terminal
// left to draw on. It ends, and the place in the book is saved all the same,
// in the last file and in the library record (issue #115).
func TestHangupSavesThePlace(t *testing.T) {
	dir := t.TempDir()
	book := Book(t, dir, "english.fb2")
	s := Start(t, Options{Dir: dir}, book)
	s.WaitTitle(sampleTitle)
	s.Press("Down", "Down", "Down")
	s.WaitTitle(position(3, goldenLines))
	program := programOf(t, s)

	// the private tmux server of this terminal, and nothing else
	if _, err := s.term.(*tmuxTerminal).tmux("kill-server"); err != nil {
		t.Fatal(err)
	}

	// There is no terminal left to show anything on, and the shell that
	// would write down the exit code is gone as well: the process is waited
	// for until it is no more.
	ended := false
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if syscall.Kill(program, 0) != nil {
			ended = true
			break
		}
	}
	if !ended {
		syscall.Kill(program, syscall.SIGKILL)
		t.Fatal("the program did not end after the hangup")
	}

	data, err := os.ReadFile(filepath.Join(s.ConfDir, "last"))
	if want := fmt.Sprintf("%s\n3\n%d\n", book, goldenLines); err != nil || string(data) != want {
		t.Errorf("after the hangup the last file is %q (%v), want %q", data, err, want)
	}
	if record := OnlySavedRecord(t, s.ConfDir); record.LineLast != 3 {
		t.Errorf("after the hangup the library record is at line %d, want 3", record.LineLast)
	}
	// A terminal that went away is no failure of the display: it is how a
	// reader leaves it, and nothing is said about it.
	if stderr := s.Stderr(); stderr != "" {
		t.Errorf("standard error is not empty:\n%s", stderr)
	}
}

// The terminal of a test that ends while the program still runs is closed
// under it, and the program saves before it ends. Close waits for that, so
// that the program does not write into the directories of the test while
// they are removed: when Close returns, the place is saved.
//
// The program runs under a shell that, after a hangup, takes a second more
// to end once the program has ended: a slow end that Close has to wait for,
// whatever the speed of the machine.
func TestHangupCloseWaitsForTheProgram(t *testing.T) {
	dir := t.TempDir()
	book := Book(t, dir, "english.fb2")
	slow := []string{"sh", "-c", `trap "sleep 1" HUP; "$0" "$@"`}
	s := Start(t, Options{Dir: dir, Wrap: slow}, book)
	s.WaitTitle(sampleTitle)
	s.Press("Down")
	s.WaitTitle(position(1, goldenLines))
	program := programOf(t, s)

	s.term.Close()

	if syscall.Kill(program, 0) == nil {
		t.Error("the program still ran when Close returned")
	}
	data, err := os.ReadFile(filepath.Join(s.ConfDir, "last"))
	if want := fmt.Sprintf("%s\n1\n%d\n", book, goldenLines); err != nil || string(data) != want {
		t.Errorf("when Close returned the last file was %q (%v), want %q", data, err, want)
	}
}

// programOf returns the process ID of the program of a session: the child
// of the shell that tmux started in the terminal.
func programOf(t *testing.T, s *Session) int {
	t.Helper()
	shell, err := terminalFlag(s.term, "pane_pid")
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("pgrep", "-P", shell).Output()
	if err != nil {
		t.Fatalf("no program under the shell %s: %v", shell, err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		t.Fatalf("the shell %s has not one child: %q", shell, out)
	}
	return pid
}

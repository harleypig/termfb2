//go:build terminal && !windows

package termtest

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A run of the tests that is killed while the program runs in a terminal
// leaves no tmux server, no program and no directory of the run behind
// (setUp in terminal_tmux_test.go).
//
// The run that is killed is this test binary again, running only
// TestHoldASession, which starts the program on a book and waits. It is
// killed with SIGKILL, which no process can catch: nothing of the tests runs
// after it, so whatever stops the server has to be outside the process.
//
// It goes red if the watcher is not started, or does not stop the servers:
// the server of the killed run is still answering on its socket after the
// wait. What it does not check: the test's own temporary directories
// (t.TempDir), which a killed run leaves as they are; they hold files, and
// no process. The killed run has a temporary directory of its own (TMPDIR),
// which is removed here, so that they do not stay behind this test.
func TestKilledRunLeavesNoServer(t *testing.T) {
	// Not t.TempDir: its path is long, and the path of a socket in it, in
	// the killed run's runDir, can pass the limit of a socket's path
	// (about 104 bytes on macOS).
	tmp, err := os.MkdirTemp("", "trk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(tmp) })

	child := exec.Command(os.Args[0], "-test.run", "^TestHoldASession$", "-test.v")
	child.Env = append(os.Environ(), holdEnv+"=1", "TERMREADER_BIN="+binary, "TMPDIR="+tmp)
	// a group of its own, so that the kill below reaches the child only
	child.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	out, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		child.Process.Kill()
		child.Wait()
	})

	// The child says where its server is once the program shows the book.
	socket := ""
	lines := bufio.NewScanner(out)
	ready := make(chan struct{})
	go func() {
		defer close(ready)
		for lines.Scan() {
			if path, ok := strings.CutPrefix(lines.Text(), holdReady); ok {
				socket = path
				return
			}
		}
	}()
	select {
	case <-ready:
	case <-time.After(waitTimeout + 20*time.Second):
		t.Fatal("the run of TestHoldASession did not start the program")
	}
	if socket == "" {
		t.Fatal("the run of TestHoldASession ended without starting the program")
	}
	dir := filepath.Dir(socket)
	if err := exec.Command("tmux", "-S", socket, "has-session").Run(); err != nil {
		t.Fatalf("the server of the run is not there before the kill: %v", err)
	}

	if err := child.Process.Signal(syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	child.Wait()

	deadline := time.Now().Add(waitTimeout)
	for {
		serverGone := exec.Command("tmux", "-S", socket, "has-session").Run() != nil
		_, statErr := os.Stat(dir)
		dirGone := os.IsNotExist(statErr)
		if serverGone && dirGone {
			return
		}
		if time.Now().After(deadline) {
			if !serverGone {
				exec.Command("tmux", "-S", socket, "kill-server").Run()
				os.RemoveAll(dir)
				t.Fatalf("the tmux server of the killed run is still running (%s)", socket)
			}
			os.RemoveAll(dir)
			t.Fatalf("the directory of the killed run is still there (%s)", dir)
		}
		time.Sleep(pollInterval)
	}
}

// holdEnv set makes TestHoldASession run; TestKilledRunLeavesNoServer sets
// it for the run it kills.
const holdEnv = "TERMREADER_TEST_HOLD"

// holdReady starts the line of TestHoldASession that says the program shows
// the book; the path of the socket of its tmux server follows.
const holdReady = "holding a session, socket "

// TestHoldASession starts the program on a book and waits until it is
// killed. It is a part of TestKilledRunLeavesNoServer and is skipped
// otherwise.
func TestHoldASession(t *testing.T) {
	if os.Getenv(holdEnv) == "" {
		t.Skip("run by TestKilledRunLeavesNoServer only")
	}
	s := Start(t, Options{}, Book(t, t.TempDir(), "english.fb2"))
	s.WaitTitle("The Golden Sample")
	fmt.Println(holdReady + s.term.(*tmuxTerminal).socket)
	time.Sleep(time.Hour)
}

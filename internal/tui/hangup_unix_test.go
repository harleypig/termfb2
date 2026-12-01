//go:build !windows

package tui

import (
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A hangup of the terminal (SIGHUP), which closing the terminal window
// sends, ends Run as Ctrl+Q twice does: the place in the book is saved
// (issue #115).
func TestRunEndsOnHangup(t *testing.T) {
	// The test process has a SIGHUP handler of its own for as long as the
	// test runs, so that a hangup Run does not take ends the test with a
	// failure and not the process.
	ours := make(chan os.Signal, 1)
	signal.Notify(ours, syscall.SIGHUP)
	defer signal.Stop(ours)

	conf, session, book := newSession(t, bookOptions{})
	in, keys := io.Pipe()
	defer keys.Close()
	screen := &screenBuffer{}
	old := openTerminal
	openTerminal = func() (*terminal, error) {
		return &terminal{in: in, out: screen, width: 80, height: 24}, nil
	}
	t.Cleanup(func() { openTerminal = old })

	done := make(chan error, 1)
	go func() { done <- Run(conf, session, book) }()

	// The display has started once it has switched to the alternate screen,
	// and Run watches for a hangup before that.
	waitFor(t, func() bool { return strings.Contains(screen.String(), enterUI) }, "the display")

	if err := syscall.Kill(os.Getpid(), syscall.SIGHUP); err != nil {
		t.Fatal(err)
	}

	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after a hangup")
	}
	// The keys that move the text are in the terminal test of a hangup
	// (internal/termtest); here the place is the first line.
	if saved := conf.ReadLastFileInfo(); saved.File != book.FileName || saved.Position != 0 || saved.Length != longBookLines {
		t.Errorf("the last file is %+v, want %s at line 0 of %d", saved, book.FileName, longBookLines)
	}
	if written := screen.String(); strings.LastIndex(written, leaveUI) < strings.LastIndex(written, enterUI) {
		t.Error("the alternate screen was not left")
	}
}

// waitFor waits up to five seconds for ok to be true, and fails the test if
// it does not get true.
func waitFor(t *testing.T, ok func() bool, what string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("waited in vain for %s", what)
}

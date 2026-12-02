//go:build terminal && !windows

package termtest

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// The place in the book is saved while reading, 30 seconds after a move at
// the latest, so that it is kept when the program is ended by something it
// cannot see coming (issue #115): here SIGKILL, which no program can catch,
// as for a power cut. The test waits for the real timer of the program.
func TestKilledKeepsThePlaceSavedWhileReading(t *testing.T) {
	dir := t.TempDir()
	book := Book(t, dir, "english.fb2")
	s := Start(t, Options{Dir: dir}, book)
	s.WaitTitle(sampleTitle)
	s.Press("Down", "Down", "Down")
	s.WaitTitle(position(3, goldenLines))
	moved := time.Now()
	program := programOf(t, s)
	lastFile := filepath.Join(s.ConfDir, "last")
	want := fmt.Sprintf("%s\n3\n%d\n", book, goldenLines)

	// the save is due 30 seconds after the move; a few more for a slow
	// machine
	for deadline := moved.Add(45 * time.Second); ; time.Sleep(200 * time.Millisecond) {
		if data, _ := os.ReadFile(lastFile); string(data) == want {
			break
		}
		if time.Now().After(deadline) {
			data, err := os.ReadFile(lastFile)
			t.Fatalf("45s after a move the last file is %q (%v), want %q", data, err, want)
		}
	}
	if waited := time.Since(moved); waited < 25*time.Second {
		t.Errorf("the place was saved %v after the move, want about 30s", waited)
	}

	if err := syscall.Kill(program, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	ended := false
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if syscall.Kill(program, 0) != nil {
			ended = true
			break
		}
	}
	if !ended {
		t.Fatal("the program did not end after SIGKILL")
	}

	if data, err := os.ReadFile(lastFile); err != nil || string(data) != want {
		t.Errorf("after the kill the last file is %q (%v), want %q", data, err, want)
	}
	if record := OnlySavedRecord(t, s.ConfDir); record.LineLast != 3 || record.LineTotal != goldenLines {
		t.Errorf("after the kill the library record is at %d/%d, want 3/%d", record.LineLast, record.LineTotal, goldenLines)
	}

	// The next start continues there.
	again := Start(t, Options{Dir: dir, ConfDir: s.ConfDir})
	again.WaitTitle(position(3, goldenLines))
	if code := again.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
}

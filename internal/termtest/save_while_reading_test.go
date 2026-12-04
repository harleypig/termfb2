//go:build terminal && !windows

package termtest

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/harleypig/termreader/internal/app"
)

// The place in the book is saved while reading, 30 seconds after a move at
// the latest, so that it is kept when the program is ended by something it
// cannot see coming (issue #115): here SIGKILL, which no program can catch,
// as for a power cut. The test waits for the timer of the program, which
// the test hook app.SaveIntervalEnv shortens to saveWait (#160): waiting
// out the real 30 seconds made this the slowest terminal test.
func TestKilledKeepsThePlaceSavedWhileReading(t *testing.T) {
	const saveWait = 3 * time.Second
	dir := t.TempDir()
	book := Book(t, dir, "english.fb2")
	s := Start(t, Options{Dir: dir, Env: []string{app.SaveIntervalEnv + "=" + saveWait.String()}}, book)
	s.WaitTitle(sampleTitle)
	s.Press("Down", "Down", "Down")
	s.WaitTitle(position(3, goldenLines))
	moved := time.Now()
	program := programOf(t, s)
	lastFile := filepath.Join(s.ConfDir, "last")
	want := goldenLastFile(t, book, 3)

	// the save is due saveWait after the move; more for a slow machine
	limit := saveWait + 15*time.Second
	for deadline := moved.Add(limit); ; time.Sleep(100 * time.Millisecond) {
		if data, _ := os.ReadFile(lastFile); string(data) == want {
			break
		}
		if time.Now().After(deadline) {
			data, err := os.ReadFile(lastFile)
			t.Fatalf("%v after a move the last file is %q (%v), want %q", limit, data, err, want)
		}
	}
	// moved is taken once the move is seen, a little after it was made
	if waited := time.Since(moved); waited < saveWait-time.Second {
		t.Errorf("the place was saved %v after the move, want about %v", waited, saveWait)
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

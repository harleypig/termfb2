package config

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/harleypig/termreader/internal/common"
)

// A save while another process holds the settings file open, as another
// save does while it reads it: on Windows the rename onto the file is
// refused for as long as the file is open, and tried again until it is
// closed (renameWhenFree); elsewhere the rename works at once.
//
// TestSaveSettingsTwoWritersAtOnce passes on Windows whether or not its
// two saves ever met, so it cannot show that a refusal of the system itself
// is one of renameInUse. Here the file is held open on purpose and the
// renames are counted: on Windows the save must have been refused at least
// once and then succeed; elsewhere it must have renamed once.
//
// Goes red on Windows if the error the system refuses the rename with is
// not in renameInUse (the save fails), or if the save does not wait (no
// refused rename: the file was not held, and the test proves nothing);
// elsewhere if a rename that worked is tried again.
func TestSaveSettingsWaitsForAFileHeldOpen(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, "readerPages = one\n")
	path := filepath.Join(dir, common.CONFIGFILE)
	conf := mustInitConfigIn(t, dir)

	var mu sync.Mutex
	calls, refused := 0, 0
	saved := renameFile
	renameFile = func(from, to string) error {
		err := os.Rename(from, to)
		mu.Lock()
		calls++
		if err != nil {
			refused++
		}
		mu.Unlock()
		return err
	}
	t.Cleanup(func() { renameFile = saved })

	held, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	// Closed well within renameRetryFor, so that a save that waits gets
	// the file; closed again at the end in case the test stops first.
	closed := make(chan struct{})
	go func() {
		time.Sleep(renameRetryFor / 10)
		held.Close()
		close(closed)
	}()
	t.Cleanup(func() { <-closed })

	if _, _, err := conf.SaveSettings([]Change{{"readerPages", "two"}}); err != nil {
		t.Fatalf("save while the file is held open: %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != "readerPages = two\n" {
		t.Errorf("file %q after the save", got)
	}

	mu.Lock()
	defer mu.Unlock()
	if runtime.GOOS == "windows" {
		if refused == 0 || calls != refused+1 {
			t.Errorf("%d renames, %d refused; want at least one refused while the file was open, then one that worked", calls, refused)
		}
	} else if calls != 1 || refused != 0 {
		t.Errorf("%d renames, %d refused; want one that worked", calls, refused)
	}
	t.Logf("%d renames, %d refused", calls, refused)
}

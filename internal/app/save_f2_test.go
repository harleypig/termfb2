package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/harleypig/termreader/internal/common"
)

// failLastFile puts a directory that is not empty in the place of the last
// file in confDir, so that a save of it fails; the function it returns puts
// it back out of the way, and the next save works.
func failLastFile(t *testing.T, confDir string) (restore func()) {
	t.Helper()
	last := filepath.Join(confDir, common.LASTFILE)
	if err := os.RemoveAll(last); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(last, "in the way"), 0o755); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := os.RemoveAll(last); err != nil {
			t.Fatal(err)
		}
	}
}

// The save at F2 is the save while reading: once it has worked, nothing is
// left to save, and no save falls due while the library is shown. It saves
// the last file too, so that a program that is killed then starts again at
// the place the library shows (#160 - F2 clears the mark). Red if F2 leaves
// the mark of the move.
func TestReaderKeyLibrarySaveClearsTheMove(t *testing.T) {
	confDir := t.TempDir()
	s, view := startSession(t, confDir, sampleBookPath(t), true)
	c := &clock{at: time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)}
	s.now = c.now

	s.ReaderMoved(3, view.Lines)
	if _, ok := s.SaveWait(); !ok {
		t.Fatal("after a move there is nothing to save")
	}
	s.ReaderKey(KeyF2)
	if wait, ok := s.SaveWait(); ok {
		t.Errorf("after the save at F2 a save is due in %v, want none", wait)
	}
	if last := s.conf.ReadLastFileInfo(); last.Position != 3 || last.Place == nil {
		t.Errorf("the last file after F2 = %+v, want the place at line 3", last)
	}
}

// F2 pressed again with no move since the save before writes no last file:
// the place it holds is the place now. The first F2 saves it; the file is
// then taken away, so that a second write would bring it back.
//
// Red if F2 saves the last file whether or not the reader has moved: the
// file is back after the second F2.
func TestReaderKeyLibraryWithoutAMoveWritesNoLastFile(t *testing.T) {
	confDir := t.TempDir()
	s, view := startSession(t, confDir, sampleBookPath(t), true)

	s.ReaderMoved(3, view.Lines)
	s.ReaderKey(KeyF2)
	last := filepath.Join(confDir, common.LASTFILE)
	if _, err := os.Stat(last); err != nil {
		t.Fatalf("the first F2 after a move saved no last file: %v", err)
	}
	if err := os.Remove(last); err != nil {
		t.Fatal(err)
	}

	s.ReaderKey(KeyF2)
	if _, err := os.Stat(last); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("F2 with no move since the last save wrote the last file (stat: %v)", err)
	}
}

// A save at F2 that fails leaves the save while reading due, so that it is
// tried again: when the library cannot be written, and when the last file
// cannot be. Red if F2 clears the mark whatever the save did.
func TestReaderKeyLibrarySaveThatFailsKeepsTheMove(t *testing.T) {
	t.Run("the library", func(t *testing.T) {
		s, view := startSession(t, t.TempDir(), sampleBookPath(t), false)
		fake := &fakeDb{updateErr: errors.New("library is read-only")}
		s.library = fake
		c := &clock{at: time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)}
		s.now = c.now

		s.ReaderMoved(5, view.Lines)
		s.ReaderKey(KeyF2)
		if _, ok := s.SaveWait(); !ok {
			t.Fatal("after a save at F2 that failed nothing is left to save")
		}

		fake.updateErr = nil
		c.at = c.at.Add(saveInterval)
		s.SaveIfDue()
		if fake.updates != 2 || fake.lastPosition != 5 {
			t.Errorf("the library was asked %d time(s), last for line %d; want twice, for line 5", fake.updates, fake.lastPosition)
		}
		if _, ok := s.SaveWait(); ok {
			t.Errorf("after the save while reading worked a save is still due")
		}
	})

	t.Run("the last file", func(t *testing.T) {
		confDir := t.TempDir()
		s, view := startSession(t, confDir, sampleBookPath(t), true)
		restore := failLastFile(t, confDir)

		s.ReaderMoved(5, view.Lines)
		s.ReaderKey(KeyF2)
		if _, ok := s.SaveWait(); !ok {
			t.Fatal("after a save of the last file that failed at F2 nothing is left to save")
		}
		restore()
	})
}

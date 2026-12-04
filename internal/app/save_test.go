package app

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/harleypig/termreader/internal/common"
	cf "github.com/harleypig/termreader/internal/config"
)

// The place in the book is saved while reading, saveInterval after the first
// move that is not saved yet (issue #115). The clock of the session is
// moved by the tests; nothing sleeps.

// startClocked starts a session on the sample book, like startSession, with
// a clock that the test moves on.
func startClocked(t *testing.T, confDir string, useDb bool) (*Session, BookView, *clock) {
	t.Helper()
	s, view := startSession(t, confDir, sampleBookPath(t), useDb)
	c := &clock{at: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	s.now = c.now
	return s, view, c
}

func TestSaveWhileReading(t *testing.T) {
	for _, useDb := range []bool{true, false} {
		name := "library on"
		if !useDb {
			name = "library off"
		}
		t.Run(name, func(t *testing.T) {
			confDir := t.TempDir()
			s, view, c := startClocked(t, confDir, useDb)
			lastFile := filepath.Join(confDir, common.LASTFILE)

			// nothing has moved: nothing to save, and no time to wait for
			if wait, ok := s.SaveWait(); ok {
				t.Errorf("SaveWait after the start = %v, true; want nothing to save", wait)
			}

			s.ReaderMoved(5, view.Lines)
			if wait, ok := s.SaveWait(); !ok || wait != saveInterval {
				t.Errorf("SaveWait after a move = %v, %v; want %v", wait, ok, saveInterval)
			}

			// A later move does not put the save off.
			c.at = c.at.Add(10 * time.Second)
			s.ReaderMoved(6, view.Lines)
			if wait, ok := s.SaveWait(); !ok || wait != saveInterval-10*time.Second {
				t.Errorf("SaveWait after a second move = %v, %v; want %v", wait, ok, saveInterval-10*time.Second)
			}

			// not yet due: the last file still holds what the start wrote
			c.at = c.at.Add(saveInterval - 10*time.Second - time.Millisecond)
			s.SaveIfDue()
			if got := s.conf.ReadLastFileInfo(); got.File != sampleBookPath(t) || got.Position != 0 {
				t.Errorf("the last file holds %+v before the save was due, want the book at line 0 of the start", got)
			}

			c.at = c.at.Add(time.Millisecond)
			if wait, ok := s.SaveWait(); !ok || wait != 0 {
				t.Errorf("SaveWait when due = %v, %v; want 0, true", wait, ok)
			}
			s.SaveIfDue()
			want := cf.LastFileInfo{File: sampleBookPath(t), Position: 6, Length: view.Lines, Place: placeOf(s, 6)}
			if got := s.conf.ReadLastFileInfo(); !reflect.DeepEqual(got, want) {
				t.Errorf("the last file holds %+v, want %+v", got, want)
			}
			if useDb {
				if b, _ := s.library.BookByFilePath(sampleBookPath(t)); b.LineLast != 6 || b.LineTotal != view.Lines {
					t.Errorf("library record = %d/%d, want 6/%d", b.LineLast, b.LineTotal, view.Lines)
				}
			}
			if wait, ok := s.SaveWait(); ok {
				t.Errorf("SaveWait after the save = %v, true; want nothing to save", wait)
			}

			// Nothing has moved since: nothing is written, however late.
			if err := os.Remove(lastFile); err != nil {
				t.Fatal(err)
			}
			c.at = c.at.Add(time.Hour)
			s.SaveIfDue()
			if _, err := os.Stat(lastFile); !os.IsNotExist(err) {
				t.Errorf("the last file was written with nothing moved (stat error: %v)", err)
			}

			if err := s.Finish(); err != nil {
				t.Errorf("Finish: %v", err)
			}
		})
	}
}

// The save while reading writes what the save at the end writes: a book at
// its end is completed then.
func TestSaveWhileReadingAtTheEnd(t *testing.T) {
	s, view, c := startClocked(t, t.TempDir(), true)

	s.ReaderMoved(view.Lines-1, view.Lines)
	c.at = c.at.Add(saveInterval)
	s.SaveIfDue()

	b, _ := s.library.BookByFilePath(sampleBookPath(t))
	if b.LineLast != view.Lines-1 || b.Completed == "" {
		t.Errorf("library record = %+v, want it at the last line and completed", b)
	}
}

// A save while reading that falls due while the reader shows none of the
// book, in a terminal that is too small (0 rows, issue #121), does not have
// the book at its end, whatever the rows before showed; when the rows are
// back, the save at the end counts them again.
//
// The display is what tells the session 0 rows there (tui drawnRowsOf);
// this pins that the save while reading reads them as the save at the end
// does.
func TestSaveWhileReadingShowingNothing(t *testing.T) {
	s, view, c := startClocked(t, t.TempDir(), true)
	// the last line is in the rows from line, and not line itself
	const rows = 4
	if view.Lines <= rows {
		t.Fatalf("the sample book has %d lines, want more than %d", view.Lines, rows)
	}
	line := view.Lines - 2

	s.ReaderResized(60, rows)
	s.ReaderMoved(line, view.Lines)
	s.ReaderResized(60, 0)
	c.at = c.at.Add(saveInterval)
	s.SaveIfDue()

	b, _ := s.library.BookByFilePath(sampleBookPath(t))
	if b.LineLast != line || b.AtEnd || b.Completed != "" {
		t.Errorf("saved showing nothing: record = %+v, want it at line %d, not at the end", b, line)
	}

	s.ReaderResized(60, rows)
	if err := s.Finish(); err != nil {
		t.Fatal(err)
	}
	if b, _ = s.library.BookByFilePath(sampleBookPath(t)); !b.AtEnd || b.Completed == "" {
		t.Errorf("saved with the last line shown again: record = %+v, want it at the end and completed", b)
	}
}

// Opening another book from the library saves the place of the one that was
// open; the save while reading has nothing left to do.
func TestSaveWhileReadingAfterAnotherBook(t *testing.T) {
	first, second := twoBooks(t)
	confDir := t.TempDir()
	s, _ := startSession(t, confDir, second, true)
	if err := s.Finish(); err != nil {
		t.Fatal(err)
	}

	s, view := startSession(t, confDir, first, true)
	s.ReaderMoved(3, view.Lines)
	if got := s.LibraryKey(KeyEnter, 0, rowOf(t, s, second), 60); got.Book == nil {
		t.Fatalf("Enter did not open the other book: %+v", got)
	}
	if wait, ok := s.SaveWait(); ok {
		t.Errorf("SaveWait after another book was opened = %v, true; want nothing to save", wait)
	}
}

// A save while reading that fails does not stop the reading. Finish tells
// it once, however often it failed, and also when the save at the end
// works: the place was not kept while the program ran.
func TestSaveWhileReadingFails(t *testing.T) {
	s, view, c := startClocked(t, t.TempDir(), false)
	libraryErr := errors.New("library is read-only")
	fake := &fakeDb{updateErr: libraryErr}
	s.library = fake

	for i := range 3 {
		s.ReaderMoved(i+1, view.Lines)
		c.at = c.at.Add(saveInterval)
		s.SaveIfDue()
	}
	if fake.updates != 3 || fake.lastPosition != 3 {
		t.Errorf("the library was asked %d time(s), last for line %d; want 3 times, for line 3",
			fake.updates, fake.lastPosition)
	}
	// the other half of the place is saved all the same
	if got := s.conf.ReadLastFileInfo(); got.Position != 3 {
		t.Errorf("the last file holds %+v, want line 3", got)
	}

	fake.updateErr = nil
	if err := s.Finish(); err != libraryErr {
		t.Errorf("Finish error = %v, want the failure of the save while reading, once", err)
	}
}

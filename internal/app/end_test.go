package app

import (
	"strings"
	"testing"
	"time"

	"github.com/harleypig/termreader/internal/common"
)

// A book is at its end when its last line is on the screen (issue #112):
// the title shows 100% then, and the book is completed when its place is
// saved. The place that is saved is still the line at the top.

// startRows starts a session on a book, like startSession, in a reader that
// shows rows rows of text.
func startRows(t *testing.T, confDir, argFile string, rows int) (*Session, BookView) {
	t.Helper()
	s := sessionIn(t, confDir, true)
	book, err := ReadBook(s.ChooseBook(argFile))
	if err != nil {
		t.Fatalf("ReadBook: %v", err)
	}
	if err := s.OpenLibrary(); err != nil {
		t.Fatalf("OpenLibrary: %v", err)
	}
	view, err := s.Start(book, 60, rows)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	return s, view
}

// percentOf returns the percent at the start of a title of the reader.
func percentOf(title string) string {
	return title[:strings.Index(title, "]")+1]
}

// record returns the library record of the sample book.
func record(t *testing.T, s *Session) common.BookRecord {
	t.Helper()
	b, found := s.library.BookByFilePath(sampleBookPath(t))
	if !found {
		t.Fatal("the sample book is not in the library")
	}
	return b
}

func TestLastPageIsTheEnd(t *testing.T) {
	const rows = 5
	tests := []struct {
		name string
		// save saves the place the way the program does
		save func(t *testing.T, s *Session, c *clock)
		// lastFile is set for a save that writes the last file as well
		lastFile bool
	}{
		{"at the end of the program", func(t *testing.T, s *Session, _ *clock) {
			if err := s.Finish(); err != nil {
				t.Fatalf("Finish: %v", err)
			}
		}, true},
		{"while reading", func(_ *testing.T, s *Session, c *clock) {
			c.at = c.at.Add(saveInterval)
			s.SaveIfDue()
		}, true},
		{"before the library opens", func(_ *testing.T, s *Session, _ *clock) {
			s.ReaderKey(KeyF2)
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			confDir := t.TempDir()
			s, view := startRows(t, confDir, sampleBookPath(t), rows)
			c := &clock{at: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
			s.now = c.now
			if view.Lines <= rows+1 {
				t.Fatalf("the sample book has %d lines, the test needs more than %d", view.Lines, rows+1)
			}

			// the last line in the last row: the end, at the line at the top
			top := view.Lines - rows
			title := s.ReaderMoved(top, view.Lines)
			if want := ReaderTitle(top, view.Lines, s.book.Info); title != "[100%]"+want[strings.Index(want, "]")+1:] {
				t.Errorf("title at the last page = %q, want 100%% and line %d", title, top+1)
			}

			tt.save(t, s, c)
			b := record(t, s)
			if b.LineLast != top || b.LineTotal != view.Lines || b.Completed == "" || !b.AtEnd {
				t.Errorf("record = %+v, want line %d of %d, completed and at the end", b, top, view.Lines)
			}
			if got := GetBookColumnText(b, 2, time.UTC); got != "100%" {
				t.Errorf("Done = %q, want 100%%", got)
			}
			if got := s.conf.ReadLastFileInfo(); tt.lastFile && got.Position != top {
				t.Errorf("the last file holds line %d, want %d", got.Position, top)
			}
		})
	}
}

// The line before the last page is not the end: the last line is one row
// below the screen.
func TestBeforeTheLastPage(t *testing.T) {
	const rows = 5
	s, view := startRows(t, t.TempDir(), sampleBookPath(t), rows)

	top := view.Lines - rows - 1
	if got, want := s.ReaderMoved(top, view.Lines), ReaderTitle(top, view.Lines, s.book.Info); got != want {
		t.Errorf("title = %q, want %q", got, want)
	}
	if err := s.Finish(); err != nil {
		t.Fatal(err)
	}
	if b := record(t, s); b.Completed != "" || b.AtEnd || b.LineLast != top {
		t.Errorf("record = %+v, want line %d, not completed", b, top)
	}
}

// A book longer than the window, opened at its first line and left, is not
// at its end and not completed.
func TestLongBookOpenedAndLeft(t *testing.T) {
	const rows = 5
	s, view := startRows(t, t.TempDir(), sampleBookPath(t), rows)
	if view.Position != 0 || percentOf(view.Title) == "[100%]" {
		t.Errorf("view = %+v, want line 0 below 100%%", view)
	}
	if err := s.Finish(); err != nil {
		t.Fatal(err)
	}
	b := record(t, s)
	if b.Completed != "" || b.AtEnd || b.LineLast != 0 {
		t.Errorf("record = %+v, want line 0, not at the end", b)
	}
	if got, want := GetBookColumnText(b, 2, time.UTC), percentOf(view.Title); "["+got+"]" != want {
		t.Errorf("Done = %q, want %s as in the title", got, want)
	}
}

// A book saved at its last page opens again at the same line at the top,
// whether from the last file or from the library, and shows 100%.
func TestReopenAtTheLastPage(t *testing.T) {
	const rows = 5
	first, second := twoBooks(t)
	confDir := t.TempDir()

	s, view := startRows(t, confDir, first, rows)
	top := view.Lines - rows
	s.ReaderMoved(top, view.Lines)
	if err := s.Finish(); err != nil {
		t.Fatal(err)
	}

	// the last opened book, from the last file
	s, view = startRows(t, confDir, "", rows)
	if view.Position != top || percentOf(view.Title) != "[100%]" {
		t.Errorf("reopened at line %d, %q; want line %d at 100%%", view.Position, view.Title, top)
	}
	if err := s.Finish(); err != nil {
		t.Fatal(err)
	}

	// another book in between: the first one comes from the library
	s, _ = startRows(t, confDir, second, rows)
	got := s.LibraryKey(KeyEnter, 0, rowOf(t, s, first), 60)
	if got.Book == nil || got.Book.Position != top || percentOf(got.Book.Title) != "[100%]" {
		t.Errorf("from the library the book opened at %+v, want line %d at 100%%", got.Book, top)
	}
	if b, _ := s.library.BookByFilePath(first); !b.AtEnd || b.Completed == "" {
		t.Errorf("opening the book again took its end away: %+v", b)
	}
}

// A book that fits the window is at its end as soon as it is open: the
// title shows 100%, and so does "Done" in the library. It is completed only
// once a key has moved, or tried to move, in it; opening it and leaving does
// not complete it.
func TestBookThatFitsTheWindow(t *testing.T) {
	untouched := []struct {
		name string
		// save saves the place without a key that moves
		save func(t *testing.T, s *Session)
	}{
		{"opened and left", func(t *testing.T, s *Session) {
			if err := s.Finish(); err != nil {
				t.Fatal(err)
			}
		}},
		{"opened and F2", func(_ *testing.T, s *Session) {
			if got := s.ReaderKey(KeyF2); got != ReaderKeyLibrary {
				t.Fatalf("F2 = %v, want the library", got)
			}
		}},
	}
	for _, tt := range untouched {
		t.Run(tt.name, func(t *testing.T) {
			s, view := startRows(t, t.TempDir(), sampleBookPath(t), 1000)
			if percentOf(view.Title) != "[100%]" || view.Position != 0 {
				t.Errorf("view = %+v, want line 0 at 100%%", view)
			}
			tt.save(t, s)
			b := record(t, s)
			if b.Completed != "" || !b.AtEnd || b.LineLast != 0 {
				t.Errorf("record = %+v, want line 0, at the end and not completed", b)
			}
			if got := GetBookColumnText(b, 2, time.UTC); got != "100%" {
				t.Errorf("Done = %q, want 100%% as in the title", got)
			}
		})
	}

	t.Run("a key tried to move", func(t *testing.T) {
		s, view := startRows(t, t.TempDir(), sampleBookPath(t), 1000)
		// End in a book that fits does not move the text
		if title := s.ReaderMoved(0, view.Lines); percentOf(title) != "[100%]" {
			t.Errorf("title = %q, want 100%%", title)
		}
		if _, ok := s.SaveWait(); ok {
			t.Error("a key that did not move the text has the place saved while reading")
		}
		if err := s.Finish(); err != nil {
			t.Fatal(err)
		}
		if b := record(t, s); b.Completed == "" || !b.AtEnd || b.LineLast != 0 {
			t.Errorf("record = %+v, want line 0, completed", b)
		}
	})
}

// A key in one book does not count for the next one opened from the
// library.
func TestBookThatFitsTheWindowFromTheLibrary(t *testing.T) {
	first, second := twoBooks(t)
	confDir := t.TempDir()
	s, _ := startRows(t, confDir, second, 1000)
	if err := s.Finish(); err != nil {
		t.Fatal(err)
	}

	s, view := startRows(t, confDir, first, 1000)
	s.ReaderMoved(0, view.Lines)
	if got := s.LibraryKey(KeyEnter, 0, rowOf(t, s, second), 60); got.Book == nil {
		t.Fatalf("Enter did not open the second book: %+v", got)
	}
	if err := s.Finish(); err != nil {
		t.Fatal(err)
	}
	if b, _ := s.library.BookByFilePath(first); b.Completed == "" {
		t.Errorf("the first book, where a key was pressed, is not completed: %+v", b)
	}
	if b, _ := s.library.BookByFilePath(second); b.Completed != "" {
		t.Errorf("the second book, opened and left, is completed: %+v", b)
	}
}

// A change of the size of the reader can bring the last line onto the
// screen or take it off; the save follows the size at its time.
func TestResizeAtTheEnd(t *testing.T) {
	const rows = 5
	s, view := startRows(t, t.TempDir(), sampleBookPath(t), rows)
	top := view.Lines - rows - 2
	s.ReaderMoved(top, view.Lines)

	if title := s.ReaderResized(s.width, rows+2).Title; percentOf(title) != "[100%]" {
		t.Errorf("title after the reader grew = %q, want 100%%", title)
	}
	title := s.ReaderResized(s.width, rows).Title
	if want := ReaderTitle(top, view.Lines, s.book.Info); title != want {
		t.Errorf("title after the reader shrank = %q, want %q", title, want)
	}
	if err := s.Finish(); err != nil {
		t.Fatal(err)
	}
	if b := record(t, s); b.Completed != "" || b.AtEnd {
		t.Errorf("record = %+v, want it not at the end: the last line was off the screen at the save", b)
	}
}

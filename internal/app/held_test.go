package app

import (
	"strings"
	"testing"
)

// ReaderHeld (issue #227): the display tells the session the last position
// and the line at the top, held back to it. That is no move: nothing falls
// due to be saved and the book does not count as tried. The place stays the
// one the reader was at, so that a size at which the book is held for a
// while does not lose it, and the page counter counts to the last position
// from then on.
//
// Goes red if holding back starts the save timer or counts as a key, if the
// place is moved to the line held at, or if the counter keeps counting to
// the last line.
func TestReaderHeld(t *testing.T) {
	_, confDir := newTestSession(t)
	writeSettings(t, confDir, "readerPages = one\nreaderTopLine = <%{pages}>\n")
	book := unevenBook(t)
	s, view := startAt(t, confDir, book, false, 100)
	far := view.Lines - 3
	s.ReaderMoved(far, view.Lines)
	if err := s.closeBook(); err != nil {
		t.Fatal(err)
	}

	last := view.Lines - 10
	place := s.rowPlace(far)
	title := s.ReaderHeld(last, last)
	if _, due := s.SaveWait(); due {
		t.Error("holding the line back counts as a move: a save is due")
	}
	if s.position != last || s.place != place || s.LastFileInfo().Position != last {
		t.Errorf("held at %d, place %+v; want %d and the place it was at, %+v", s.position, s.place, last, place)
	}
	// The program saves at its end whether or not the reader moved
	// (Finish), so the place written then is the one the reader was at, not
	// the line held at: a book opened once in a taller terminal and left
	// without a key must open at its old place at the old size again.
	if got := s.LastFileInfo().Place; got == nil || got.Paragraph != place.Paragraph || got.Offset != place.Offset {
		t.Errorf("held and saved, the saved place is %+v; want the place the reader was at, %+v", got, place)
	}
	if err := s.Finish(); err != nil {
		t.Fatal(err)
	}
	if got := s.conf.ReadLastFileInfo().Place; got == nil || got.Paragraph != place.Paragraph || got.Offset != place.Offset {
		t.Errorf("held, then the program ended: the last file has the place %+v; want %+v", got, place)
	}
	reopened, _ := startAt(t, confDir, book, false, 100)
	if reopened.position != far {
		t.Errorf("reopened at line %d after a hold and an end without a key; want the line it was left at, %d", reopened.position, far)
	}

	pages := strings.Trim(title, "<>")
	if total := pages[strings.Index(pages, "/")+1:]; pages != total+"/"+total {
		t.Errorf("at the last position the counter is %q, want it at its total", title)
	}
	if before := s.ReaderMoved(last-1, view.Lines); before == title {
		t.Errorf("one line before the last position the counter is %q already", before)
	}

	// A top line past the end of the book (#160): a damaged book whose
	// notice is longer than the screen. What is saved is the place of the
	// book's last line, never the beginning of the book.
	//
	// Goes red if a line past the end is saved as the beginning of the book.
	s.ReaderMoved(view.Lines-1, view.Lines)
	s.ReaderHeld(view.Lines+3, view.Lines+3)
	end := s.rowPlace(view.Lines - 1)
	if got := s.LastFileInfo().Place; got == nil || got.Paragraph != end.Paragraph || got.Offset != end.Offset || end.Paragraph == 0 {
		t.Errorf("held past the end, the saved place is %+v; want that of the last line, %+v", got, end)
	}

	// a book only opened, held back, has not been tried
	s2, view2 := startAt(t, confDir, unevenBook(t), false, 100)
	s2.ReaderHeld(0, view2.Lines-25)
	if s2.tried || s2.completed() {
		t.Errorf("a book only opened and held is tried %v, completed %v; want neither", s2.tried, s2.completed())
	}
}

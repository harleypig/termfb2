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
	s, view := startAt(t, confDir, unevenBook(t), false, 100)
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
	pages := strings.Trim(title, "<>")
	if total := pages[strings.Index(pages, "/")+1:]; pages != total+"/"+total {
		t.Errorf("at the last position the counter is %q, want it at its total", title)
	}
	if before := s.ReaderMoved(last-1, view.Lines); before == title {
		t.Errorf("one line before the last position the counter is %q already", before)
	}

	// a book only opened, held back, has not been tried
	s2, view2 := startAt(t, confDir, unevenBook(t), false, 100)
	s2.ReaderHeld(0, view2.Lines-25)
	if s2.tried || s2.completed() {
		t.Errorf("a book only opened and held is tried %v, completed %v; want neither", s2.tried, s2.completed())
	}
}

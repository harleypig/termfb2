package tui

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/harleypig/termreader/internal/app"
)

// A book opened from the library at a place that is a guess says so in the
// bottom line of the reader, as one opened at the start does (issues #173
// and #160): its record has a line and a number of lines only, as records
// of v0.8.0 have, and its file has changed since the record was written.
//
// Goes red if the display drops the notice the session tells with the book
// it opens from the library (a d.book.placeNotice = "" after readerOf in
// libraryKey), or if the library stays open. The terminal tests open such a
// book as well, through the program; this is the display's own check.
func TestPlaceNoticeForABookFromTheLibrary(t *testing.T) {
	s := openLibrary(t, standardLibrary())

	// Bleak House: a record with no place, and a book file made newer than
	// the record (newSession made every book file an hour older)
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(s.file("bleak.fb2"), later, later); err != nil {
		t.Fatal(err)
	}
	s.press("Down", "Down")
	if row := strings.Join(s.rows()[2], " "); !strings.Contains(row, "Bleak House") {
		t.Fatalf("the third row is %q, want Bleak House", row)
	}
	s.press("Enter")

	if s.display.libraryOpen {
		t.Fatal("Enter did not open the book")
	}
	if title := s.title(); !strings.Contains(title, "Bleak House") {
		t.Fatalf("the reader shows %q, want Bleak House", title)
	}
	if got := s.bottomText(); got != app.GuessNotice {
		t.Errorf("the bottom line of the book opened from the library is %q, want %q", got, app.GuessNotice)
	}
}

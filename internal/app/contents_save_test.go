package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/common"
	cf "github.com/harleypig/termreader/internal/config"
)

// The other side of TestGoToEntryWhereTheReaderIsSavesNothing (#160): since
// GoToEntry counts only a new place as a move, a jump whose top line does
// not change must still make a save due when its place does. A save lost
// is worse than a save too many, so these look for a jump that saves
// nothing although the place changed.
//
// What these do not cover: the display's own arithmetic for the last
// position (lastPageTop in internal/tui). heldTop below stands in for it,
// close enough to put both short entries on one held screen; the real
// display is exercised by the terminal tests.
//
// — agent-authored

// shortEndBook writes a book whose last two entries are short enough to
// share the last screen: going to either holds the reader at the same last
// position, so only the place tells the two jumps apart.
func shortEndBook(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	for i := range 40 {
		fmt.Fprintf(&b, "<p>One, paragraph %d.</p>\n", i+1)
	}
	content := `<?xml version="1.0" encoding="UTF-8"?>
<FictionBook xmlns="http://www.gribuser.ru/xml/fictionbook/2.0">
<description><title-info><author><last-name>Doe</last-name></author><book-title>Short end</book-title></title-info></description>
<body>
<section><title><p>Chapter 1</p></title>` + b.String() + `</section>
<section><title><p>Short A</p></title><p>A one.</p><p>A two.</p></section>
<section><title><p>Short B</p></title><p>B one.</p><p>B two.</p></section>
</body></FictionBook>
`
	path := filepath.Join(t.TempDir(), "shortend.fb2")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// heldTop is the last position the display would give the session for a
// readerEndSpace of space percent: the top that puts the end of the book
// on the last row of the last page, and space percent of a page's rows
// further. An approximation of the display's lastPageTop, see above.
func heldTop(s *Session, space int) int {
	base := s.length + 2 - s.shownRows()
	if base <= 0 {
		return 0
	}
	if space > 0 {
		base += max((s.rows*space+50)/100, 1)
	}
	return base
}

// goHeld goes to an entry as the display does (wentTo): GoToEntry, then
// the line at the top held back to the last position.
func goHeld(s *Session, entry, space int) {
	view := s.GoToEntry(entry)
	last := heldTop(s, space)
	s.ReaderHeld(min(view.Position, last), last)
}

// saveNow runs the save while reading as if its timer had ended.
func saveNow(s *Session) {
	restore := SaveAtOnce()
	s.SaveIfDue()
	restore()
}

// placeIs fails the test unless got is the place of entry, without what is
// saved beside it.
func placeIs(t *testing.T, s *Session, got *common.Place, entry int, what string) {
	t.Helper()
	want := s.book.toc.entries[entry].place
	if got == nil || got.Paragraph != want.Paragraph || got.Offset != want.Offset {
		t.Errorf("%s: saved place %+v, want entry %d's %+v", what, got, entry, want)
	}
}

// Two entries on the last screen: going from one to the other leaves the
// top line where it is (both are held to the last position), yet the place
// changes, so a save falls due, and the save, the last file and the
// library's record after Finish name the entry gone to. With one page and
// with two, and with readerEndSpace 0 and 50.
//
// Goes red if GoToEntry counts a move by the line at the top, which is the
// same for both entries here, or if the saved place is the line held at
// rather than the entry's place (savedPlace).
func TestGoToAnotherEntryOnTheLastScreenSaves(t *testing.T) {
	for _, tt := range []struct {
		pages string
		width int
	}{{"one", 60}, {"two", 130}} {
		for _, space := range []int{0, 50} {
			t.Run(fmt.Sprintf("%s/%d", tt.pages, space), func(t *testing.T) {
				_, confDir := newTestSession(t)
				writeSettings(t, confDir, "readerPages = "+tt.pages+"\n")
				book := shortEndBook(t)
				s, _ := startAt(t, confDir, book, true, tt.width)
				if want := map[string]int{"one": 1, "two": 2}[tt.pages]; s.pages != want {
					t.Fatalf("%d pages at width %d, want %d", s.pages, tt.width, want)
				}
				a, b := len(s.Contents())-2, len(s.Contents())-1

				goHeld(s, a, space)
				heldAt := s.position
				saveNow(s)
				goHeld(s, b, space)
				if s.position != heldAt {
					t.Fatalf("the two last entries are held at %d and %d; the book does not test what it should", heldAt, s.position)
				}
				if _, due := s.SaveWait(); !due {
					t.Fatal("going to the other entry of the last screen made no save due")
				}
				saveNow(s)
				placeIs(t, s, s.LastFileInfo().Place, b, "after going to the last entry")

				goHeld(s, a, space)
				if _, due := s.SaveWait(); !due {
					t.Fatal("going back to the entry before made no save due")
				}

				if err := s.Finish(); err != nil {
					t.Fatal(err)
				}
				rec, found := s.libraryRecord(book)
				if !found {
					t.Fatal("the book is not in the library after Finish")
				}
				placeIs(t, s, rec.Place, a, "the library after Finish")
			})
		}
	}
}

// After a resize and after a setting that formats the book again, going to
// the entry the reader is at saves nothing, and going to another one still
// makes a save due; the same at the last entry, held back, after the
// terminal grew taller and the last position moved.
//
// Goes red if a resize or Configure leaves the place of the session other
// than the entry's (a new line found at the old place would read as a new
// place, a save too many), or if a jump to another entry after them is not
// counted (a save lost).
func TestGoToEntryAfterResizeAndSettings(t *testing.T) {
	_, confDir := newTestSession(t)
	writeSettings(t, confDir, "readerPages = one\n")
	s, _ := startAt(t, confDir, shortEndBook(t), false, 60)

	s.GoToEntry(0)
	saveNow(s)
	s.ReaderResized(100, 20)
	s.GoToEntry(0)
	if _, due := s.SaveWait(); due {
		t.Error("after a resize, going to the entry the reader is at made a save due")
	}
	s.GoToEntry(1)
	if _, due := s.SaveWait(); !due {
		t.Error("after a resize, going to another entry made no save due")
	}
	saveNow(s)
	placeIs(t, s, s.LastFileInfo().Place, 1, "after a resize")

	s.Configure(changed(t, s, cf.Change{Name: "justify", Value: "on"}), 100)
	s.GoToEntry(1)
	if _, due := s.SaveWait(); due {
		t.Error("after a setting change, going to the entry the reader is at made a save due")
	}
	s.GoToEntry(0)
	if _, due := s.SaveWait(); !due {
		t.Error("after a setting change, going to another entry made no save due")
	}
	saveNow(s)
	placeIs(t, s, s.LastFileInfo().Place, 0, "after a setting change")

	last := len(s.Contents()) - 1
	goHeld(s, last, 0)
	saveNow(s)
	s.ReaderResized(100, 30)
	s.ReaderHeld(min(s.position, heldTop(s, 0)), heldTop(s, 0))
	goHeld(s, last, 0)
	if _, due := s.SaveWait(); due {
		t.Error("after a taller terminal, going to the last entry again made a save due")
	}
	placeIs(t, s, s.LastFileInfo().Place, last, "held at the last entry in a taller terminal")
	goHeld(s, 0, 0)
	if _, due := s.SaveWait(); !due {
		t.Error("after a taller terminal, going from the held last entry to the first made no save due")
	}
}

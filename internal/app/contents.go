package app

import (
	"sort"

	"github.com/harleypig/termreader/internal/common"
	fbutils "github.com/harleypig/termreader/internal/fb2text"
)

// The table of contents of the open book (issue #166): what the session
// offers its view, and the chapter of the line at the top.

// ContentsEntry is an entry of the table of contents as the view shows it:
// its title, never empty and not shortened, and its depth, 1 for an entry
// at the top of the table and one more for each entry it is inside.
type ContentsEntry struct {
	Title string
	Depth int
	// place is where it points, the same at every width
	place common.Place
}

// bookContents is the table of a book: the entries in the order of the
// book's own table, and the indexes of the entries in the order of their
// places, so that the entry the reader is in is found by a binary search.
type bookContents struct {
	entries []ContentsEntry
	byPlace []int
}

// contentsOf returns the table of a book from the entries a parser gives.
func contentsOf(toc []fbutils.ContentsEntry) bookContents {
	if len(toc) == 0 {
		return bookContents{}
	}

	c := bookContents{entries: make([]ContentsEntry, len(toc)), byPlace: make([]int, len(toc))}
	for i, e := range toc {
		c.entries[i] = ContentsEntry{Title: e.Title, Depth: e.Depth, place: common.Place{Paragraph: e.Line, Offset: e.Offset}}
		c.byPlace[i] = i
	}
	// entries at one place keep the order of the table, the inner one last
	sort.SliceStable(c.byPlace, func(i, j int) bool {
		return placeBefore(c.entries[c.byPlace[i]].place, c.entries[c.byPlace[j]].place)
	})
	return c
}

// placeBefore tells whether place a is before place b in the book.
func placeBefore(a, b common.Place) bool {
	return a.Paragraph < b.Paragraph || a.Paragraph == b.Paragraph && a.Offset < b.Offset
}

// Contents returns the table of contents of the open book, in the order of
// the book's own table; empty for a book that has none. The entries are
// those of the book and are not to be changed. A view shows the selected
// entry by index: CurrentEntry, GoToEntry.
func (s *Session) Contents() []ContentsEntry {
	return s.book.toc.entries
}

// CurrentEntry returns the index in Contents of the entry the line at the
// top of the reader is in: the last entry that begins at or before the
// place it holds, which is the innermost one where entries are nested in
// the order of the text. Of entries at one place it is the last in the
// table. The empty row that sets a section apart, which is the row before
// the title of a section, counts as the start of that section. -1 before
// the first entry, and for a book without a table.
//
// The one exception is an entry gone to (GoToEntry) whose line the display
// held below the top at the last position of the book (ReaderHeld, issue
// #227): that entry, until the text moves.
func (s *Session) CurrentEntry() int {
	toc := s.book.toc
	if len(toc.entries) == 0 || len(s.lines) == 0 {
		return -1
	}
	if s.entryHeld {
		return s.goneTo
	}

	place := s.currentPlace()
	if r := s.position; r >= 0 && r+1 < len(s.lines) && s.isSectionRow(r) {
		place = s.rowPlace(r + 1)
	}

	// the first entry that begins after the place
	after := sort.Search(len(toc.byPlace), func(i int) bool {
		return placeBefore(place, toc.entries[toc.byPlace[i]].place)
	})
	if after == 0 {
		return -1
	}
	return toc.byPlace[after-1]
}

// isSectionRow tells whether a row of the formatted book is the empty row of
// the start of a section.
func (s *Session) isSectionRow(row int) bool {
	line := s.lines[row].Line
	return line >= 0 && line < len(s.book.parsed) && s.book.parsed[line].Kind == fbutils.SectionStart
}

// GoToEntry moves the reader to an entry of Contents and returns what it
// shows then: the line that holds the entry's place at the top, of the left
// page with two pages. It is a move like those of the keys (ReaderMoved):
// the place is saved as after any move, and a book whose last line is on
// the screen then is read to its end. The entry's place is the place the
// book is read at from then on, so the same text stays at the top at every
// width. An index outside Contents leaves the reader where it is.
func (s *Session) GoToEntry(index int) BookView {
	toc := s.book.toc.entries
	if index < 0 || index >= len(toc) || len(s.lines) == 0 {
		return s.view()
	}

	place := toc[index].place
	position := fbutils.RowOf(s.lines, place.Paragraph, place.Offset)
	s.goneTo, s.goneToPending, s.entryHeld = index, true, false
	s.tried = true
	// Only a new place is a move. The line alone can differ at the same
	// place: the display holds the last entry back to the last position
	// (ReaderHeld), and going there again saves nothing new.
	if place != s.place && !s.moved {
		s.moved, s.movedAt = true, s.now()
	}
	s.position, s.place = position, place
	return s.view()
}

// chapter returns the title of the entry the line at the top is in
// (CurrentEntry); empty if there is none.
func (s *Session) chapter() string {
	if i := s.CurrentEntry(); i >= 0 {
		return s.book.toc.entries[i].Title
	}
	return ""
}

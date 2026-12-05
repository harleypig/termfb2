package app

import (
	cf "github.com/harleypig/termreader/internal/config"
	fbutils "github.com/harleypig/termreader/internal/fb2text"
)

// A configuration changed while the program runs (issue #168): the settings
// screen tries a setting by giving the running program the configuration
// with the change in it, and gives it back the one it had when a change is
// dropped. Configure is the one place where that happens; everything that
// depends on a setting is told there, or reads the setting from the session
// whenever it is used.

// Configured is what changes in the display when the configuration does:
// the reader, and what the display keeps of the settings itself.
type Configured struct {
	// Book is what the reader shows with the new configuration.
	Book BookView
	// TextColor and BackColor are the colours of the text of a book.
	TextColor, BackColor cf.Colour
	// MouseSelects tells that the reader leaves the mouse to the terminal
	// (readerMouse = select).
	MouseSelects bool
	// SearchDropped tells that the last search is no valid search with the
	// new readerSearch (text that is no regular expression), and was
	// dropped: n and N have nothing to repeat until the next search.
	SearchDropped bool
}

// Config returns a copy of the configuration the session runs with.
func (s *Session) Config() *cf.Config {
	conf := s.conf
	return &conf
}

// Configure makes conf the configuration of the running program, in a
// reader whose text is width characters wide in all, and returns what
// changes in the display. Per setting:
//
//   - justify, readerPages, readerMaxWidth, readerBoxes,
//     readerParagraphSpace and readerMargin: the book is formatted again
//     for the new page width and justification, with or without its boxes
//     (from the lines as parsed, which keep the marks of a box either way),
//     with the new space between paragraphs and margin in a box, and the
//     margin of a page is in Book; the line at the top is
//     the one that holds the place the book is read at, as after a resize:
//     the same text stays at the top. The place does not change, so
//     nothing is saved.
//   - readerBookStyles: its boxes part as readerBoxes; where its looks
//     part changes, the book is formatted again in the same way, with the
//     marks of its styles or of its tags (looks.go). An EPUB book opened
//     with the looks part off is read again for its styles when the part
//     is turned on; the text is the same, so the place holds.
//   - readerTopLine: the title is made from the session's configuration
//     whenever it is asked for, so the new one is in Book at once.
//   - readerSearch: the last search is made again for the new kind, or
//     dropped where its text is no valid pattern of that kind
//     (SearchDropped), so that n and N never repeat a search of the old
//     kind.
//   - textColor, backColor and readerMouse: the display keeps them, and
//     takes them from the result.
//   - readerClickArea: the display reads it from the session at every
//     click, so the next click has the new bands.
//   - readerStyles: the rows carry the marks of the book whatever it says,
//     and TextStyles reads the setting whenever it is asked, so the next
//     drawing shows the new looks; nothing is formatted again and the rows
//     stay as they are.
//   - readerEndMark: the line below the last line of the book is in Book
//     (BookView.EndMark), so the next drawing shows the new one; its row is
//     there whatever it says, so nothing is formatted again and nothing
//     moves.
//   - readerEndSpace: the display reads it from the session for the last
//     position, and tells the session that position after every view
//     (ReaderHeld), this one included, so a line at the top past the new
//     last position is held back to it, and one held back goes back to the
//     place the reader is at (as in ReaderResized); nothing is formatted
//     again.
//   - useDb: the library is opened once, at the start; the new value is
//     kept for the next start (the settings file) and changes nothing now.
func (s *Session) Configure(conf *cf.Config, width int) Configured {
	old := s.conf
	s.conf = *conf
	result := Configured{TextColor: conf.TextColor, BackColor: conf.BackColor, MouseSelects: conf.MouseSelects}

	if s.search.set && conf.SearchRegexp != old.SearchRegexp {
		result.SearchDropped = !s.remakeSearch()
	}

	pageWidth := s.layout(width)
	looks := conf.BookStyles.Looks() != old.BookStyles.Looks()
	if looks && conf.BookStyles.Looks() {
		s.readForm()
	}
	if s.length > 0 && (pageWidth != s.width || conf.Justify != old.Justify || conf.NoBoxes != old.NoBoxes || looks ||
		conf.ParagraphSpace != old.ParagraphSpace || conf.Margin != old.Margin) {
		if lines, err := s.formatRows(&s.book, pageWidth); err == nil && len(lines) > 0 {
			s.lines, s.width = lines, pageWidth
			s.position = fbutils.RowOf(lines, s.place.Paragraph, s.place.Offset)
			s.length = len(lines)
		}

	} else if s.lastTop >= 0 && s.position == s.lastTop && s.length > 0 {
		// held at the last position with the place further on, as in
		// ReaderResized: a larger readerEndSpace may show the place again
		s.position = max(s.position, fbutils.RowOf(s.lines, s.place.Paragraph, s.place.Offset))
	}

	result.Book = s.view()
	return result
}

// remakeSearch makes the matcher of the last search again with the
// configuration as it is now, and tells whether it could: where the text is
// no valid pattern now, the search is dropped.
func (s *Session) remakeSearch() bool {
	match, err := s.newMatcher(s.search.text)
	if err != nil {
		s.search = lastSearch{}
		return false
	}

	s.search.match, s.search.of = match, nil
	if len(s.book.parsed) > 0 {
		s.search.of = &s.book.parsed[0]
	}
	return true
}

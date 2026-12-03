package app

import (
	"github.com/harleypig/termreader/internal/common"
	fbutils "github.com/harleypig/termreader/internal/fb2text"
	"strings"
	"unicode/utf8"
)

// recordBook saves the current book and its reading position (the stored
// name, the line it is read at of its number of lines, the place it is read
// at, whether its last line
// is on the screen, and whether it is completed, see completed) to the
// library,
// adding the book if the library does not have it yet. It does nothing if
// the library is off or no book is open.
//
// It is called when a book has been opened and is shown, so that the book is
// in the library from then on and not only after it was closed, and again by
// closeBook to save where the book was left. For a book that is already in
// the library at this position nothing is written.
//
// The record is saved under libraryRecordKey, so a book that is in the
// library under another spelling of its name keeps its one record, which is
// moved to the stored name.
func (s *Session) recordBook() error {
	if s.library == nil || s.file == "" || s.length == 0 {
		return nil
	}

	brec := BookRecordFromInfo(s.book.Info)
	key, keyErr := s.libraryRecordKey(s.file)

	lastShown := common.LastLineShown(s.position, s.length, s.shownRows())
	return JoinErrors(keyErr, s.library.SaveBookPlace(key, s.position, s.length, s.savedPlace(), lastShown, s.completed(), &brec))
}

// completed tells whether the book is completed for the save: the reader
// shows its last line (common.LastLineShown). A book that fits the reader
// shows it as soon as it is opened at its first line, and is read to its end
// then, as the title says; it is completed only once a key has moved or
// tried to move in it (Session.ReaderMoved), so that opening it and leaving
// does not complete it.
func (s *Session) completed() bool {
	return common.LastLineShown(s.position, s.length, s.shownRows()) && (s.position > 0 || s.tried)
}

// closeBook saves the current reading progress to a database and file. Both
// are tried even if the first one fails; the error tells what was not saved.
// The place counts as saved then either way: it is not saved again until
// the reader moves.
func (s *Session) closeBook() error {
	err := s.savePlace()
	s.moved = false

	return err
}

// savePlace saves the current reading progress to the last file and to the
// library, as closeBook does, and leaves the mark of a move as it is.
func (s *Session) savePlace() error {
	fileErr := s.conf.SaveLastFileInfo(s.LastFileInfo())
	dbErr := s.recordBook()

	return JoinErrors(fileErr, dbErr)
}

// JoinErrors combines the errors that are not nil into one whose message is
// a single line, so that it fits a status line as well as the terminal. It
// returns nil if there is nothing to report.
//
// A failure is reported once: an error whose message is already there is
// left out. The library of a book that cannot be recorded when it is opened
// usually cannot be written when the book is closed either, and saying that
// twice helps nobody.
func JoinErrors(errs ...error) error {
	var joined joinedError
	seen := map[string]bool{}
	for _, err := range errs {
		if err == nil {
			continue
		}

		// an error that was joined earlier is taken apart again, so that its
		// parts are compared one by one
		parts := []error{err}
		if j, ok := err.(joinedError); ok {
			parts = j
		}
		for _, part := range parts {
			if msg := part.Error(); !seen[msg] {
				seen[msg] = true
				joined = append(joined, part)
			}
		}
	}

	switch len(joined) {
	case 0:
		return nil
	case 1:
		return joined[0]
	}
	return joined
}

// joinedError is several errors shown on one line.
type joinedError []error

func (e joinedError) Error() string {
	msgs := make([]string, len(e))
	for i, err := range e {
		msgs[i] = err.Error()
	}
	return strings.Join(msgs, "; ")
}

func (e joinedError) Unwrap() []error {
	return e
}

// TitleForBook generates a short description of a book by its full info
// Used to show it in a reader title
func TitleForBook(info fbutils.BookInfo) string {
	var s string

	if info.FirstName != "" {
		r, _ := utf8.DecodeRuneInString(info.FirstName)
		s = string(r) + "." + info.LastName
	} else {
		s = info.LastName
	}
	s += " - " + info.Title

	return s
}

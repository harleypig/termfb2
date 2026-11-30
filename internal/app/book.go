package app

import (
	"fmt"
	"github.com/harleypig/termfb2/internal/common"
	cf "github.com/harleypig/termfb2/internal/config"
	fbutils "github.com/harleypig/termfb2/internal/fb2text"
	"strings"
	"unicode/utf8"
)

// Generate a text for TableView control that displays book library
func GetBookColumnText(book common.BookRecord, col int) string {
	text := ""
	switch col {
	case 0:
		text = book.LastName + ", " + book.FirstName
	case 1:
		text = book.Title
	case 2:
		text = fmt.Sprintf("%v%%", common.PercentRead(book.LineLast, book.LineTotal))
	case 3:
		text = book.Sequence
	case 4:
		text = book.Genre
	case 5:
		text = book.Added
	case 6:
		text = book.Completed
	case 7:
		text = book.FilePath
	}

	return text
}

// RecordBook saves the current book and its reading position (conf.LastFile,
// conf.LastPosition of conf.LastLength lines) to the library, adding the book
// if the library does not have it yet. It does nothing if the library is off
// or no book is open.
//
// It is called when a book has been opened and is shown, so that the book is
// in the library from then on and not only after it was closed, and again by
// CloseBook to save where the book was left. For a book that is already in
// the library at this position nothing is written.
//
// The record is saved under LibraryKey, so a book that is in the library
// under another spelling of its name keeps its one record.
func RecordBook(conf *cf.Config) error {
	if !conf.UseDb || conf.LastFile == "" || conf.LastLength == 0 {
		return nil
	}

	brec := BookRecordFromInfo(conf.Info)

	return conf.DbDriver.UpdateBookInDb(LibraryKey(conf, conf.LastFile), conf.LastPosition, conf.LastLength, &brec)
}

// CloseBook saves the current reading progress to a database and file. Both
// are tried even if the first one fails; the error tells what was not saved.
func CloseBook(conf *cf.Config) error {
	fileErr := conf.SaveLastFileInfo()
	dbErr := RecordBook(conf)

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

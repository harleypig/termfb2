package app

import (
	"fmt"
	"github.com/harleypig/termfb2/internal/common"
	cf "github.com/harleypig/termfb2/internal/config"
	fbutils "github.com/harleypig/termfb2/internal/fb2text"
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
		if book.LineTotal == 0 {
			text = "0%"
		} else {
			text = fmt.Sprintf("%v%%", book.LineLast*100/book.LineTotal)
		}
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

// CloseBook saves the current reading progress to a database and file. Both
// are tried even if the first one fails; the error tells what was not saved.
//
// The library record is saved under LibraryKey, so a book that is in the
// library under another spelling of its name keeps its one record.
func CloseBook(conf *cf.Config) error {
	fileErr := conf.SaveLastFileInfo()

	var dbErr error
	if conf.UseDb && conf.LastFile != "" && conf.LastLength != 0 {
		brec := BookRecordFromInfo(conf.Info)

		dbErr = conf.DbDriver.UpdateBookInDb(LibraryKey(conf, conf.LastFile), conf.LastPosition, conf.LastLength, &brec)
	}

	return JoinErrors(fileErr, dbErr)
}

// JoinErrors combines the errors that are not nil into one whose message is
// a single line, so that it fits a status line as well as the terminal. It
// returns nil if there is nothing to report.
func JoinErrors(errs ...error) error {
	var joined error
	for _, err := range errs {
		switch {
		case err == nil:
		case joined == nil:
			joined = err
		default:
			joined = &joinedError{joined, err}
		}
	}
	return joined
}

// joinedError is two errors shown on one line.
type joinedError struct {
	first, second error
}

func (e *joinedError) Error() string {
	return e.first.Error() + "; " + e.second.Error()
}

func (e *joinedError) Unwrap() []error {
	return []error{e.first, e.second}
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

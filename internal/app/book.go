package app

import (
	"fmt"
	fbutils "github.com/VladimirMarkelov/fb2text"
	"github.com/harleypig/termfb2/internal/common"
	cf "github.com/harleypig/termfb2/internal/config"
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

// CloseBook saves the current reading progress to a database and file. The
// library record is saved under LibraryKey, so a book that is in the library
// under another spelling of its name keeps its one record.
func CloseBook(conf *cf.Config) {
	conf.SaveLastFileInfo()

	if conf.UseDb && conf.LastFile != "" && conf.LastLength != 0 {
		brec := BookRecordFromInfo(conf.Info)

		conf.DbDriver.UpdateBookInDb(LibraryKey(conf, conf.LastFile), conf.LastPosition, conf.LastLength, &brec)
	}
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

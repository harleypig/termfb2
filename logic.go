package main

import (
	"fmt"
	path "path/filepath"
	"unicode/utf8"

	ui "github.com/VladimirMarkelov/clui"
	fbutils "github.com/VladimirMarkelov/fb2text"
	"github.com/harleypig/termfb2/common"
	cf "github.com/harleypig/termfb2/config"
)

// This file holds the application logic that does not need a terminal, so it
// can be unit tested. The widgets and event handlers in termfb2.go call it.

// resolveBookPath turns a file name from the command line into the path that
// is stored for the book. A relative name is made absolute unless the current
// directory is the directory of the executable.
func resolveBookPath(fileName, currDir, binPath string) string {
	if fileName != "" && !path.IsAbs(fileName) {
		if currDir != binPath {
			absName, err := path.Abs(fileName)
			if err == nil {
				fileName = absName
			}
		}
	}

	return fileName
}

// chooseBook decides which book to open at startup: the one given on the
// command line or, without an argument, the last opened one. It returns the
// file to open and the last opened file as it was read from the configuration.
func chooseBook(conf *cf.Config, argFile string) (fileName string, lastFileConf string) {
	fileName = argFile
	lastFileConf = conf.LastFile
	if fileName == "" {
		fileName = conf.LastFile
	} else {
		conf.LastFile = fileName
	}

	return fileName, lastFileConf
}

// openBook parses a book and formats it for the given text width.
func openBook(conf *cf.Config, fileName string, width int) {
	var lines []string
	conf.Info, lines = fbutils.ParseBook(fileName, true)
	conf.Lines = fbutils.FormatBook(lines, width, conf.Justify)
}

// restorePosition sets the position to start reading from. The position of
// the last opened book is scaled to the current number of lines; for any
// other book the position saved in the library is used.
func restorePosition(conf *cf.Config, fileName, lastFileConf string) {
	if conf.LastLength > 0 && conf.LastLength != len(conf.Lines) {
		conf.LastPosition = conf.LastPosition * len(conf.Lines) / conf.LastLength
	}
	if fileName != "" && lastFileConf != conf.LastFile && conf.UseDb {
		b, found := conf.DbDriver.BookByFilePath(fileName)
		if found {
			conf.LastPosition = b.LineLast
			conf.LastLength = b.LineTotal
		} else {
			conf.LastPosition = 0
		}
	}
}

// prepareLibraryBook opens a book from the library and makes it the current
// one. It returns the line to show first: the saved position, limited to the
// length of the formatted book.
func prepareLibraryBook(conf *cf.Config, b common.BookRecord, width int) int {
	fileName := b.FilePath

	openBook(conf, fileName, width)
	lastPosition := b.LineLast
	conf.LastLength = len(conf.Lines)
	conf.LastFile = fileName

	if lastPosition >= conf.LastLength {
		lastPosition = conf.LastLength - 1
	}

	return lastPosition
}

// readerTitle generates the reader window title: percent read, the current
// line out of the total, and a short book description. topLine starts from 0.
func readerTitle(topLine, totalLines int, info fbutils.BookInfo) string {
	topLine++
	return fmt.Sprintf("[%v%%] [%v/%v] %s",
		int(topLine*100/totalLines),
		topLine, totalLines, titleForBook(info))
}

// libraryTitle generates the library dialog title that shows the filter.
func libraryTitle(filter string) string {
	return fmt.Sprintf("Book list [%s]", filter)
}

// removeBookPrompt generates the question for the delete confirmation dialog.
func removeBookPrompt(title string) string {
	return fmt.Sprintf("Information about book <c:bright green>'%s'<c:> will be removed from the library. Continue?", title)
}

// filterAddRune appends a typed character to the library filter and returns
// the new filter.
func filterAddRune(db common.BookDb, ch rune) string {
	filter := db.Filter() + string(ch)
	db.SetFilter(filter)

	return filter
}

// filterBackspace removes the last character of the library filter. It
// returns the new filter and whether anything changed.
func filterBackspace(db common.BookDb) (string, bool) {
	filter := db.Filter()
	if filter == "" {
		return filter, false
	}

	_, size := utf8.DecodeLastRuneInString(filter)
	filter = filter[:len(filter)-size]
	db.SetFilter(filter)

	return filter, true
}

// libraryCellText returns the text of a library table cell. The second value
// is false if the row is outside the filtered book list.
func libraryCellText(db common.BookDb, row, col int) (string, bool) {
	filtered := db.FilteredBooks()
	if row >= len(filtered) {
		return "", false
	}

	return getBookColumnText(filtered[row], col), true
}

// applySort changes the library sort mode after a click on a column header.
func applySort(db common.BookDb, col int, sort ui.SortOrder) {
	if col == -1 {
		return
	}
	fields := []string{
		common.FIELD_AUTHOR,
		common.FIELD_TITLE,
		common.FIELD_PERCENT,
		"",
		common.FIELD_GENRE,
		common.FIELD_ADDED,
		common.FIELD_COMPLETED,
	}

	if sort == ui.SortNone || col >= len(fields) {
		db.SetSortMode(common.FIELD_AUTHOR, true)
		return
	}

	field := fields[col]
	if field == "" {
		db.SetSortMode(common.FIELD_AUTHOR, sort == ui.SortAsc)
	} else {
		db.SetSortMode(field, sort == ui.SortAsc)
	}
}

// bookRecordFromInfo copies the book description to a library record.
func bookRecordFromInfo(info fbutils.BookInfo) common.BookRecord {
	var brec common.BookRecord
	brec.FirstName = info.FirstName
	brec.LastName = info.LastName
	brec.Title = info.Title
	brec.Language = info.Language
	brec.Sequence = info.Sequence
	brec.Genre = info.Genre

	return brec
}

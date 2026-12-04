package app

import (
	"fmt"
	"unicode/utf8"

	"github.com/harleypig/termreader/internal/common"
	cf "github.com/harleypig/termreader/internal/config"
	fbutils "github.com/harleypig/termreader/internal/fb2text"
)

// ReaderTopLine returns the line at the top of the reader as the setting
// line (readerTopLine, issue #165) has it: topLine is the line at the top of
// the text, from 0, of totalLines, and rows the number of rows of text the
// reader shows on all of its pages, 0 while it shows none. The chapter is
// empty: the session gives it (Session.topLine).
func ReaderTopLine(line cf.TopLine, topLine, totalLines, rows int, info fbutils.BookInfo) string {
	return readerTopLine(line, topLine, totalLines, lastLineTop(totalLines, rows), rows, info, "")
}

// readerTopLine is ReaderTopLine with lastTop, the last line that may be at
// the top (pageCounter), and chapter, the title of the entry of the table
// of contents the top line is in (Session.CurrentEntry).
func readerTopLine(line cf.TopLine, topLine, totalLines, lastTop, rows int, info fbutils.BookInfo, chapter string) string {
	values := topLineValues(topLine, totalLines, lastTop, rows, info, chapter)
	return line.Render(func(name string) string { return values[name] })
}

// topLine returns the line at the top of the reader for the line at the
// top of the text, of totalLines, with the chapter the reader is in.
func (s *Session) topLine(topLine, totalLines int) string {
	lastTop := s.lastTop
	if lastTop < 0 {
		lastTop = lastLineTop(totalLines, s.shownRows())
	}
	return readerTopLine(s.conf.TopLine, topLine, totalLines, lastTop, s.shownRows(), s.book.Info, s.chapter())
}

// lastLineTop returns the first line at the top that shows the last of
// totalLines lines on rows rows: the last position of a reader that draws
// nothing below the book, which the page counter counts to until the
// display tells the session its own (Session.ReaderHeld).
func lastLineTop(totalLines, rows int) int {
	return max(totalLines-rows, 0)
}

// topLineValues returns the value of every name of cf.TopLineNames, as the
// pattern form shows it.
//
// The percent is 100 when the last line is on the screen
// (common.LastLineShown), and else common.PercentRead of the top line, the
// same as in the library; the line counter is the top line out of all; the
// page counter counts to lastTop (pageCounter). Without a book (no lines)
// all are 0. The author is empty for a book without one, and the chapter is
// the one given.
func topLineValues(topLine, totalLines, lastTop, rows int, info fbutils.BookInfo, chapter string) map[string]string {
	percent, lines := 0, "0/0"
	if totalLines > 0 {
		percent = common.PercentRead(topLine, totalLines)
		if common.LastLineShown(topLine, totalLines, rows) {
			percent = 100
		}
		lines = fmt.Sprintf("%d/%d", topLine+1, totalLines)
	}

	return map[string]string{
		"percent": fmt.Sprint(percent),
		"lines":   lines,
		"pages":   pageCounter(topLine, totalLines, lastTop, rows),
		"author":  authorForBook(info),
		"title":   info.Title,
		"chapter": chapter,
	}
}

// pageCounter returns the screen the reader is on out of how many there are
// at this size, "3/12". A screen is what one press of a page key moves by:
// all the rows shown less one, with one page or two. The last screen is the
// one with lastTop at the top, the last position of the book (issue #227),
// and the counter is how many presses reach it from the top of the book, so
// it is the last exactly there. Without a book it is "0/0", and while the
// reader shows no rows it is empty.
func pageCounter(topLine, totalLines, lastTop, rows int) string {
	if rows <= 0 {
		return ""
	}
	if totalLines <= 0 {
		return "0/0"
	}

	step := max(rows-1, 1)
	// presses is how many presses of a page key reach the last screen
	presses := func(from int) int {
		left := max(lastTop-max(from, 0), 0)
		return (left + step - 1) / step
	}

	pages := presses(0) + 1
	return fmt.Sprintf("%d/%d", pages-presses(topLine), pages)
}

// authorForBook returns the author as the title of the reader shows it: the
// first letter of the first name and the last name, "J.Doe".
func authorForBook(info fbutils.BookInfo) string {
	if info.FirstName == "" {
		return info.LastName
	}
	r, _ := utf8.DecodeRuneInString(info.FirstName)
	return string(r) + "." + info.LastName
}

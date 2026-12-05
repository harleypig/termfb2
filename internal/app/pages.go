package app

import (
	cf "github.com/harleypig/termreader/internal/config"
	fbutils "github.com/harleypig/termreader/internal/fb2text"
)

// Two pages side by side in a wide terminal, as in an open book (issue
// #121): the text runs down the left page and on at the top of the right
// one.

const (
	// TwoPagesWidth is the width of the text of the reader, in characters,
	// from which readerPages = auto shows two pages: each is then about as
	// wide as the text of a reader in a classic terminal of 80 columns.
	TwoPagesWidth = 160
	// PageGap is the number of empty columns between the two pages.
	PageGap = 4
)

// PageLayout returns how many pages the reader shows side by side, with
// text width characters wide in all (the terminal without the frame), and
// the width of each page. mode is the setting (readerPages). Two pages fit
// when each is as wide as the text of the narrowest terminal the program
// runs in; where they do not, there is one page, whatever the setting.
//
// margin is the number of empty columns asked for between the frame and the
// text on each side of a page (readerMargin, issue #187), and pageMargin
// the number the page has: the room of a page is its width with a margin at
// each side, and in a room too narrow for the margin and a page of
// fb2text.MinWidth the margin gives way before the text does. With two
// pages each has its margins, and PageGap stays between them.
//
// maxWidth is the greatest width of a page (readerMaxWidth, issue #163), 0
// for no limit. It counts the text, not the margins. It narrows the pages
// and not the room: how many pages there are is counted from width, and the
// display centres narrower pages in it.
func PageLayout(mode cf.Pages, width, maxWidth, margin int) (pages, pageWidth, pageMargin int) {
	pages, room := 1, width
	if two := (width - PageGap) / 2; two >= MinTerminalWidth-2 &&
		(mode == cf.PagesTwo || mode == cf.PagesAuto && width >= TwoPagesWidth) {
		pages, room = 2, two
	}

	pageMargin = min(max(margin, 0), max((room-fbutils.MinWidth)/2, 0))
	pageWidth = room - 2*pageMargin
	if maxWidth > 0 {
		pageWidth = min(pageWidth, maxWidth)
	}
	return pages, pageWidth, pageMargin
}

// layout sets the number of pages and their margin for text width
// characters wide in all (PageLayout), and returns the width of a page: the
// width the book is formatted for.
func (s *Session) layout(width int) int {
	pages, pageWidth, margin := PageLayout(s.conf.Pages, width, s.conf.MaxPageWidth, s.conf.Margin)
	s.pages, s.margin = pages, margin
	return pageWidth
}

// formatRows formats the lines of a book for a page width characters wide,
// as the settings lay it out: justified or not, with or without its boxes,
// with marks of the book's tags or, where the looks part of
// readerBookStyles is on and the book was read with them, of its styles
// (looks.go), with the space between paragraphs and the margin in a box.
func (s *Session) formatRows(book *Book, width int) ([]fbutils.Row, error) {
	layout := fbutils.Layout{
		Width: width, Justify: s.conf.Justify, Space: s.conf.ParagraphSpace, BoxMargin: s.conf.Margin,
	}
	if s.conf.BookStyles.Looks() && book.looked != nil {
		layout.Marks = book.lookedMarksOf
	}
	return fbutils.FormatLayout(s.shownLines(book), layout)
}

// shownRows returns the number of lines of the book the reader shows at
// once: the rows of a page on every page.
func (s *Session) shownRows() int {
	return max(s.pages, 1) * s.rows
}

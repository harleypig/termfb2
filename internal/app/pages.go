package app

import cf "github.com/harleypig/termreader/internal/config"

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
// maxWidth is the greatest width of a page (readerMaxWidth, issue #163), 0
// for no limit. It narrows the pages and not the room: how many pages there
// are is counted from width, and the display centres narrower pages in it.
func PageLayout(mode cf.Pages, width, maxWidth int) (pages, pageWidth int) {
	pages, pageWidth = 1, width
	if two := (width - PageGap) / 2; two >= MinTerminalWidth-2 &&
		(mode == cf.PagesTwo || mode == cf.PagesAuto && width >= TwoPagesWidth) {
		pages, pageWidth = 2, two
	}

	if maxWidth > 0 {
		pageWidth = min(pageWidth, maxWidth)
	}
	return pages, pageWidth
}

// layout sets the number of pages for text width characters wide in all
// (PageLayout), and returns the width of a page: the width the book is
// formatted for.
func (s *Session) layout(width int) int {
	pages, pageWidth := PageLayout(s.conf.Pages, width, s.conf.MaxPageWidth)
	s.pages = pages
	return pageWidth
}

// shownRows returns the number of lines of the book the reader shows at
// once: the rows of a page on every page.
func (s *Session) shownRows() int {
	return max(s.pages, 1) * s.rows
}

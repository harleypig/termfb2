package testsupport

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/harleypig/termreader/internal/common"
)

// ReaderTitle is the default line at the top of the reader, written out
// here rather than taken from the program, so that the tests of the display
// compare the line the program draws with what it should be and not with
// itself: "[35%] [56/160] J.Doe - Sample". topLine is the line at the top,
// from 0, of totalLines, and rows the rows of text the reader shows on all
// of its pages. The percent is 100 while the last line is on the screen;
// without lines the position is "[0%] [0/0]". The author is the initial of
// the first name and the last name, and the dash stands only between an
// author and a title.
//
// The book is given by its names and not as an fb2text.BookInfo: the tests
// of fb2text use this package, which therefore cannot import it.
func ReaderTitle(topLine, totalLines, rows int, firstName, lastName, title string) string {
	position := "[0%] [0/0]"
	if totalLines > 0 {
		percent := common.PercentRead(topLine, totalLines)
		if common.LastLineShown(topLine, totalLines, rows) {
			percent = 100
		}
		position = fmt.Sprintf("[%d%%] [%d/%d]", percent, topLine+1, totalLines)
	}

	author := lastName
	if firstName != "" {
		r, _ := utf8.DecodeRuneInString(firstName)
		author = string(r) + "." + lastName
	}

	shown := []string{position}
	if book := joinNonEmpty(" - ", author, title); book != "" {
		shown = append(shown, book)
	}
	return strings.Join(shown, " ")
}

// joinNonEmpty joins the texts that are not empty with sep.
func joinNonEmpty(sep string, texts ...string) string {
	var kept []string
	for _, text := range texts {
		if text != "" {
			kept = append(kept, text)
		}
	}
	return strings.Join(kept, sep)
}

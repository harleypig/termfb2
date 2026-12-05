package tui

import (
	"unicode"

	"github.com/charmbracelet/x/ansi"
	"github.com/harleypig/termreader/internal/app"
)

// drawnLetters returns a row's text as it is drawn: the letters of each
// stretch whose Letters change them (small capitals, a book's
// text-transform; app.Letters) changed, the rest as written. A letter is
// changed only where its changed form is one character of as many cells,
// so that no character's cell moves ("ß" stays "ß"). Only what is drawn
// changes: the book's text, and so search, copying and the place, keep
// its own letters.
func drawnLetters(text string, stretches []app.Styled, cells ansi.Method) string {
	changes := false
	for _, s := range stretches {
		changes = changes || s.Letters != app.LettersAsWritten
	}
	if !changes {
		return text
	}

	runes := []rune(text)
	for _, s := range stretches {
		for k := max(s.Start, 0); k < min(s.End, len(runes)); k++ {
			r, to := runes[k], runes[k]
			switch s.Letters {
			case app.LettersUpper:
				to = unicode.ToUpper(r)
			case app.LettersLower:
				to = unicode.ToLower(r)
			case app.LettersTitle:
				// the first character of a row starts a word unless the
				// row goes on with a word broken at the end of the one above
				if (k == 0 && !s.MidWord) || (k > 0 && !app.InWord(runes[k-1])) {
					to = unicode.ToTitle(r)
				}
			}
			if to != r && cells.StringWidth(string(to)) == cells.StringWidth(string(r)) {
				runes[k] = to
			}
		}
	}
	return string(runes)
}

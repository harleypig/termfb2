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
				if k == 0 || !inWord(runes[k-1]) {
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

// inWord tells whether a character before a letter keeps the letter in the
// same word, for capitalize: a letter, a digit, a mark, or an apostrophe
// ("don't" is one word).
func inWord(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '\'' || r == '’'
}

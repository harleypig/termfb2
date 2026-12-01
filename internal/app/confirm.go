package app

import "strings"

// TextPart is a piece of a text for the user that says what it is, so that
// the display can show the pieces of a text in different ways. The pieces of
// a text one after another, with nothing between them, are the text.
type TextPart struct {
	// Text is the piece as it is meant: it is not written for any display,
	// and whatever is in it is to be shown as it is.
	Text string
	// Title tells that the piece is the title of a book, with the quotation
	// marks around it.
	Title bool
}

// RemoveBookQuestion returns what the "Remove book" confirmation of the
// library asks about the book with this title: one sentence and a question,
// in pieces, so that the display can set the title off from the words around
// it.
//
// The title is one line in it: a line break in the title, and spaces of any
// kind and number, are one space. How the question is fitted into the place
// the display has for it - where its lines end, and what is left out of a
// title that is too long - is for the display to decide.
func RemoveBookQuestion(title string) []TextPart {
	title = strings.Join(strings.Fields(title), " ")

	return []TextPart{
		{Text: "Information about book "},
		{Text: "'" + title + "'", Title: true},
		{Text: " will be removed from the library. Continue?"},
	}
}

package tui

import (
	"strings"

	ui "github.com/VladimirMarkelov/clui"
)

// Text that the UI library must show as it is (issue #93).
//
// The application gives every text as it is meant: it knows nothing of what
// is written here, and it is this package that takes a text past the UI
// library.
//
// The UI library (clui v1.2.1) draws nearly every text through a parser of
// colour tags. A tag is a "<", one of the letters c, t, f (the colour of the
// text) or b (the background), a ":", and everything up to the next ">":
// "<c:red>", "<b:bright blue>", "<t:>". The parser shows nothing of a tag,
// and what follows it is drawn in the colour the tag names; a name it does
// not know, or none, is the colour the text had at its beginning. A "<" that
// does not begin all of that is an ordinary character: also "<c:red" if no
// ">" follows before the text ends.
//
// The text of a book, its title and its author, the name of a file and what
// the user types into the filter of the library are not written for that
// parser. The parser has no way to write a "<" that is only a "<", but a "<"
// right before a tag is never the beginning of one. So a tag that changes
// nothing is put after every "<" (escapeTags). Which tag changes nothing
// depends on what the UI library does with the text before it draws it:
//
//   - A text that it draws as it gets it (plainText): "<c:>", back to the
//     colour of the beginning. That is the colour in use, because nothing
//     else in the text changes it.
//   - A line of the reader (plainReaderLine), which the reader widget always
//     writes anew first.
//   - A text with colours of the program in it: the tag of the colour that
//     is in use at that place (the delete confirmation, confirmLineText).
//
// The library also writes a text anew when it cuts one that is too wide for
// its place: a cell of a table, a label, the title of a window. It writes
// the tags anew then, and not as they were: "<c:>" comes out as the tag of
// black text, and a tag right after the first character of the text is left
// out. No tag stays without effect both in a text that is cut and in one
// that is not. So the program cuts such a text itself, as the library would
// have, before it puts the tags in (plainFit, plainTitle), and the library
// gets a text that fits. See plain.go for where the widths come from.
//
// What is escaped here must not be escaped again, and must not be measured:
// the program keeps a text as it is and calls these functions where it hands
// the text to the UI library, and nowhere else.

const (
	// plainTag puts back the colour a text began with.
	plainTag = "<c:>"

	// readerTag does the same in a line of the reader. The reader widget
	// writes every line anew before it draws it (SliceColorized), with each
	// tag as the name of the colour it stands for, and it has no name for
	// white: this tag comes out as "<t:>", which puts back the colour the
	// line began with. "<c:>" would come out as the tag of black text.
	readerTag = "<t:white>"

	// titleEllipsis is what the UI library puts at the end of a title that
	// it has shortened.
	titleEllipsis = "..."
)

// escapeTags returns text with the tag colour after every "<" of it, so that
// the UI library reads no "<" of the text as the beginning of a colour tag.
// colour must be a tag that changes nothing where the text is drawn.
//
// Every "<" gets the tag, not only one that begins a tag: what makes a tag
// can be completed by the text that follows this one.
func escapeTags(text, colour string) string {
	return strings.ReplaceAll(text, "<", "<"+colour)
}

// plainText returns text as the UI library must be given it to show exactly
// text in the colours of its place. It is for a text that the library draws
// as it gets it, and that fits into its place: see plainFit and plainTitle
// for the others. The result is for the UI library only.
func plainText(text string) string {
	return escapeTags(text, plainTag)
}

// plainReaderLine is plainText for a line of the reader widget: what the
// widget's OnDrawLine callback returns. The widget cuts a line that is wider
// than itself; such a line stays right.
func plainReaderLine(text string) string {
	return escapeTags(text, readerTag)
}

// oneLine returns the characters of a text without its line breaks.
func oneLine(text string) []rune {
	runes := []rune(text)
	kept := runes[:0]
	for _, r := range runes {
		if r != '\n' {
			kept = append(kept, r)
		}
	}
	return kept
}

// plainFit is plainText for a place that is width characters wide, where the
// UI library shows only a part of a text that is wider: the cell of a table
// and a label of one line. The text is cut as the library cuts it: for a
// place that is aligned left the beginning is kept, for one that is aligned
// right the end, for one that is centred the middle.
//
// Line breaks are left out first. The library does not draw them in these
// places, but it counts them.
func plainFit(text string, width int, align ui.Align) string {
	runes := oneLine(text)
	if extra := len(runes) - max(width, 0); extra > 0 {
		skip := 0
		switch align {
		case ui.AlignRight:
			skip = extra
		case ui.AlignCenter:
			skip = extra / 2
		}
		runes = runes[skip : skip+max(width, 0)]
	}

	return plainText(string(runes))
}

// plainTitle is plainText for the title of a window whose title bar has room
// for width characters. A title that is wider is shortened as the UI library
// shortens it: to its beginning and three dots. Line breaks are left out, as
// in plainFit.
func plainTitle(text string, width int) string {
	runes := oneLine(text)
	if len(runes) > width && width >= len(titleEllipsis) {
		runes = append(runes[:width-len(titleEllipsis)], []rune(titleEllipsis)...)
	}

	return plainText(string(runes))
}

// Package confirm is the "Remove book" confirmation of the library as a
// window: how its question is fitted into the window, how large the window is
// and where on the screen it goes. It is worked out for the size the terminal
// has when the window is shown, and again when that size changes (issue #83).
//
// The display draws the window from this (internal/tui), and the terminal
// tests compare what is on the screen with it (internal/termtest). Nothing
// here knows a UI library: the layout is the program's, and stays what it is
// when the display is written anew, which has happened once (issue #19).
//
// What the confirmation asks is the application's (app.RemoveBookQuestion):
// a text in pieces, of which one is the title of the book. Where the lines
// of the question end, how much room the frame and the buttons take, and
// what is left out of a title that is too long, is decided here.
//
// The window, from the top: the title bar, an empty row, the question, an
// empty row, the two buttons, the bottom border. The question has an empty
// column at each side, and the buttons end where the question ends. In the
// smallest terminal of the program, 27x17:
//
//	╔Remove book═════════[■]
//	║                      ║
//	║ Information about    ║
//	║ book 'Villette' will ║
//	║ be removed from the  ║
//	║ library. Continue?   ║
//	║                      ║
//	║                      ║
//	║     Remove   Cancel  ║
//	║                      ║
//	║                      ║
//	╚══════════════════════╝
//
// Widths are counted in cells of the terminal, the way the rows of a book
// are (fb2text.TerminalCells): a Chinese character takes two, a combining
// mark none, and a character and its marks are never split (issue #49).
package confirm

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/harleypig/termreader/internal/app"
	"github.com/harleypig/termreader/internal/fb2text"
)

const (
	// Margin is the number of free cells that are kept between the window
	// and every edge of the terminal.
	Margin = 1
	// Side is the number of cells of the window at each side of the
	// question: the frame and an empty column.
	Side = 2
	// OtherRows is the number of rows of the window that are not the
	// question: the title bar, an empty row, an empty row, the rows of the
	// buttons, and the bottom border.
	OtherRows = 4 + ButtonHeight
	// ButtonWidth and ButtonHeight are the size of a button. It is three
	// cells wider than its name, "Remove" or "Cancel", and four rows high:
	// the name has a cell at each side and a row above and below, and the
	// last column and the last row are kept free. (The UI library the window
	// was first drawn with moved a button into them while it was pressed.)
	ButtonWidth  = 6 + 3
	ButtonHeight = 4
	// ButtonsWidth is the width of the two buttons side by side.
	ButtonsWidth = 2 * ButtonWidth
	// MinTextWidth is the width of the narrowest question. The row of the
	// buttons is as wide as the question and its two empty columns, and left
	// of the buttons there is a filler of at least one cell.
	MinTextWidth = ButtonsWidth + 1 - 2
	// MaxTextWidth is the width of the widest question: longer lines are
	// hard to read, and in a wide terminal the window would be a strip from
	// edge to edge.
	MaxTextWidth = 60
)

// MinWidth and MinHeight are the smallest terminal the confirmation fits
// into, whatever the title of the book is: the words around the title take
// five lines of the narrowest width, and a title that is shortened far
// enough adds none. For a smaller terminal Question answers as for this one.
const (
	MinWidth  = MinTextWidth + 2*Side + 2*Margin
	MinHeight = 5 + OtherRows + 2*Margin
)

// Layout is the "Remove book" confirmation for a terminal of some size.
type Layout struct {
	// X and Y are the top left corner of the window, Width and Height its
	// size; the frame is part of it.
	X, Y, Width, Height int
	// TextWidth is the width of the question: no line is longer, and the
	// window is four cells wider.
	TextWidth int
	// Lines is the question, line by line, each as its words (see LineText).
	Lines [][]Word
}

// RemoveBook lays out the confirmation that asks whether to remove the book
// with this title, for a terminal of termWidth x termHeight cells: the
// question of the application (app.RemoveBookQuestion) as Question fits it
// in.
func RemoveBook(title string, termWidth, termHeight int) Layout {
	return Question(app.RemoveBookQuestion(title), termWidth, termHeight)
}

// Question lays out the confirmation that asks question, for a terminal of
// termWidth x termHeight cells.
//
// The window is in the middle of the terminal and leaves a cell free at
// every edge. The question is broken into lines between words, of at most 60
// cells; only a word that is longer than a line is cut. The window is as
// wide as the longest line needs and as the buttons need, and as high as the
// question needs. A title that makes the question too long for the terminal
// is shortened in the middle, with three dots between its beginning and its
// end.
func Question(question []app.TextPart, termWidth, termHeight int) Layout {
	termWidth = max(termWidth, MinWidth)
	termHeight = max(termHeight, MinHeight)

	textWidth := min(termWidth-2*Margin-2*Side, MaxTextWidth)
	maxLines := termHeight - 2*Margin - OtherRows

	layout := Layout{TextWidth: MinTextWidth, Lines: questionLines(question, textWidth, maxLines)}
	for _, line := range layout.Lines {
		layout.TextWidth = max(layout.TextWidth, LineLength(line))
	}
	layout.Width = layout.TextWidth + 2*Side
	layout.Height = len(layout.Lines) + OtherRows
	layout.X = (termWidth - layout.Width) / 2
	layout.Y = (termHeight - layout.Height) / 2

	return layout
}

// Word is a word of the question.
type Word struct {
	// Text is the word as it is to be shown.
	Text string
	// Title tells that the word is part of the title of the book, which a
	// display sets off from the words around it.
	Title bool
	// Glued tells that there is no space between the word and the one
	// before it. A line can still end between them.
	Glued bool
}

// titleLength returns the number of characters of the title in a question,
// counted as the terminal draws them (see characters),
// between the quotation marks around it: of the first piece that is a title.
// It is -1 for a question that has no title, or one without anything around
// it.
func titleLength(question []app.TextPart) int {
	for _, part := range question {
		if part.Title {
			return len(characters(oneSpaced(part.Text))) - 2
		}
	}

	return -1
}

// characters returns text as the characters a terminal draws: a letter
// with its combining marks is one.
func characters(text string) []string {
	var chars []string
	for text != "" {
		size, _ := fb2text.TerminalCells(text)
		chars = append(chars, text[:size])
		text = text[size:]
	}

	return chars
}

// cells returns the number of cells text takes on the terminal.
func cells(text string) int {
	n := 0
	for text != "" {
		size, w := fb2text.TerminalCells(text)
		n += w
		text = text[size:]
	}

	return n
}

// oneSpaced returns a text as its words with one space between them: for
// this window a text is words, and a line break in it is a space.
func oneSpaced(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// questionLines returns the question in lines of at most width cells. If
// these are more than maxLines lines, the title is shortened until they are
// not, if need be to its three dots: from the smallest terminal on that is
// enough.
func questionLines(question []app.TextPart, width, maxLines int) [][]Word {
	length := titleLength(question)
	lines := wrapWords(questionWords(question, length), width)

	// The lines cannot hold more characters of the title than they have
	// cells, and the three dots must stand for more characters than they
	// are.
	for keep := min(length-4, width*maxLines); len(lines) > maxLines && keep >= 0; keep-- {
		lines = wrapWords(questionWords(question, keep), width)
	}

	return lines
}

// questionWords returns the words of a question. Of the title in it - the
// first piece that is one - only the first and the last characters are
// shown, keep of them in all, with three dots in place of the ones between
// them; all of it if it has no more than keep characters. The quotation
// marks around the title, its very first and its very last character, are
// shown always and are not counted.
//
// The quotes belong to the first and to the last word of the title. The
// three dots are a word of their own, without a space before or after them:
// a line can end at either side of them, so that what is left of a word of
// the title is not cut again to fit them in.
//
// The pieces of a question follow each other with nothing between them. A
// piece that neither begins with a space nor follows one begins in the
// middle of a word for the reader, and its first word is glued to the word
// before it.
func questionWords(question []app.TextPart, keep int) []Word {
	var words []Word
	add := func(text string, inTitle, glued bool) {
		for i, word := range strings.Fields(text) {
			words = append(words, Word{Text: word, Title: inTitle, Glued: glued && i == 0})
		}
	}

	// whether the title that may be shortened, the first one, is still to
	// come
	firstTitle := true
	// whether a word can follow what was added so far without a space
	// before it: not at the beginning, and not after a space
	open := false
	for _, part := range question {
		first, _ := utf8.DecodeRuneInString(part.Text)
		glued := open && part.Text != "" && !unicode.IsSpace(first)
		if last, size := utf8.DecodeLastRuneInString(part.Text); size > 0 {
			open = !unicode.IsSpace(last)
		}

		shorten := part.Title && firstTitle
		firstTitle = firstTitle && !part.Title
		title := characters(oneSpaced(part.Text))
		if !shorten || keep >= len(title)-2 {
			add(part.Text, part.Title, glued)
			continue
		}

		// the quotation marks and keep characters between them: the larger
		// half at the beginning
		head := strings.TrimRight(strings.Join(title[:1+(keep+1)/2], ""), " ")
		tail := strings.TrimLeft(strings.Join(title[len(title)-1-keep/2:], ""), " ")
		// a quote is never left alone
		dots := "..."
		headAlone := head == title[0]
		if headAlone {
			dots = head + dots
		} else {
			add(head, true, glued)
		}
		tailAlone := tail == title[len(title)-1]
		if tailAlone {
			dots += tail
		}
		add(dots, true, !headAlone || glued)
		if !tailAlone {
			add(tail, true, true)
		}
	}

	return words
}

// wrapWords breaks words into lines of at most width cells, with one space
// between the words of a line unless a word is glued to the one before it.
// A word that is longer than a line starts on a line of its own and is cut
// into pieces of at most width cells, between two characters.
func wrapWords(words []Word, width int) [][]Word {
	var lines [][]Word
	var line []Word
	used := 0

	for _, word := range words {
		text, w := word.Text, cells(word.Text)
		space := 1
		if word.Glued {
			space = 0
		}
		if used > 0 && used+space+w <= width {
			line = append(line, word)
			used += space + w
			continue
		}

		if used > 0 {
			lines = append(lines, line)
		}
		for w > width {
			piece, pieceCells := cutCells(text, width)
			lines = append(lines, []Word{{Text: piece, Title: word.Title}})
			text, w = text[len(piece):], w-pieceCells
		}
		line = []Word{{Text: text, Title: word.Title}}
		used = w
	}
	if used > 0 {
		lines = append(lines, line)
	}

	return lines
}

// cutCells returns the longest beginning of text that takes no more than
// width cells and does not split a character, and its cells. It is at least
// one character, so that a line of text that is too long always gets
// shorter.
func cutCells(text string, width int) (string, int) {
	end, used := 0, 0
	for end < len(text) {
		size, w := fb2text.TerminalCells(text[end:])
		if end > 0 && used+w > width {
			break
		}
		end += size
		used += w
	}

	return text[:end], used
}

// LineLength returns the number of cells of a line.
func LineLength(line []Word) int {
	length := 0
	for i, word := range line {
		if i > 0 && !word.Glued {
			length++
		}
		length += cells(word.Text)
	}

	return length
}

// LineText returns a line as the text it is: its words, with a space before
// every word that is not the first of the line and not glued to the one
// before it. A display draws a line word by word, to set the title off; this
// is what is on the screen then.
func LineText(line []Word) string {
	var text strings.Builder
	for i, word := range line {
		if i > 0 && !word.Glued {
			text.WriteByte(' ')
		}
		text.WriteString(word.Text)
	}

	return text.String()
}

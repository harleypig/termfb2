package app

import "strings"

// The "Remove book" confirmation of the library: what it asks and where its
// window goes. It is worked out for the size the terminal has when the window
// is shown, and again when that size changes (issue #83); the widgets are in
// the tui package.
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
// Widths are counted in characters, as the UI library counts them when it
// draws: a character that takes two cells of the terminal is one (issue #49).

const (
	// The free cells that are kept between the window and every edge of
	// the terminal.
	confirmMargin = 1
	// The cells of the window at each side of the question: the frame and
	// an empty column.
	confirmSide = 2
	// The rows of the window that are not the question: the title bar, an
	// empty row, an empty row, four rows of buttons (a button of the UI
	// library is four rows high: three for its face and one more that it
	// uses while it is pressed), and the bottom border.
	confirmOtherRows = 8
	// The width of the two buttons side by side. A button of the UI library
	// is three cells wider than its name, "Remove" or "Cancel"; the last
	// cell is used while it is pressed.
	confirmButtonsWidth = 2 * (6 + 3)
	// The narrowest question. The row of the buttons is as wide as the
	// question and its two empty columns, and left of the buttons there is
	// a filler of at least one cell.
	confirmMinTextWidth = confirmButtonsWidth + 1 - 2
	// The widest question: longer lines are hard to read, and in a wide
	// terminal the window would be a strip from edge to edge.
	confirmMaxTextWidth = 60

	// The colour tags of the UI library around the title of the book.
	confirmTitleColour = "<c:bright green>"
	confirmTextColour  = "<c:>"
)

// ConfirmMinWidth and ConfirmMinHeight are the smallest terminal the
// confirmation fits into, whatever the title of the book is: the words
// around the title take five lines of the narrowest width, and a title that
// is shortened far enough adds none. For a smaller terminal RemoveBookConfirm
// answers as for this one.
const (
	ConfirmMinWidth  = confirmMinTextWidth + 2*confirmSide + 2*confirmMargin
	ConfirmMinHeight = 5 + confirmOtherRows + 2*confirmMargin
)

// ConfirmLayout is the "Remove book" confirmation for a terminal of some
// size.
type ConfirmLayout struct {
	// X and Y are the top left corner of the window, Width and Height its
	// size; the frame is part of it.
	X, Y, Width, Height int
	// TextWidth is the width of the question: no line is longer, and the
	// window is four cells wider.
	TextWidth int
	// Lines is the question, line by line. The title of the book is between
	// colour tags of the UI library; every line opens and closes its own.
	Lines []string
}

// RemoveBookConfirm lays out the confirmation that asks whether to remove
// the book with this title, for a terminal of termWidth x termHeight cells.
//
// The window is in the middle of the terminal and leaves a cell free at
// every edge. The question is broken into lines between words, of at most 60
// characters; only a word that is longer than a line is cut. The window is as
// wide as the longest line needs and as the buttons need, and as high as the
// question needs. A title that makes the question too long for the terminal
// is shortened in the middle, with three dots between its beginning and its
// end.
func RemoveBookConfirm(title string, termWidth, termHeight int) ConfirmLayout {
	termWidth = max(termWidth, ConfirmMinWidth)
	termHeight = max(termHeight, ConfirmMinHeight)

	textWidth := min(termWidth-2*confirmMargin-2*confirmSide, confirmMaxTextWidth)
	maxLines := termHeight - 2*confirmMargin - confirmOtherRows
	lines := removeBookQuestion(title, textWidth, maxLines)

	layout := ConfirmLayout{TextWidth: confirmMinTextWidth}
	for _, line := range lines {
		layout.TextWidth = max(layout.TextWidth, confirmLineLength(line))
		layout.Lines = append(layout.Lines, confirmLineText(line))
	}
	layout.Width = layout.TextWidth + 2*confirmSide
	layout.Height = len(lines) + confirmOtherRows
	layout.X = (termWidth - layout.Width) / 2
	layout.Y = (termHeight - layout.Height) / 2

	return layout
}

// confirmWord is a word of the question.
type confirmWord struct {
	text string
	// title tells that the word is part of the title of the book, which is
	// shown in a colour of its own.
	title bool
	// glued tells that there is no space between the word and the one
	// before it. A line can still end between them.
	glued bool
}

// removeBookQuestion returns the question in lines of at most width
// characters. If these are more than maxLines lines, the title is shortened
// until they are not, if need be to its three dots: from the smallest
// terminal on that is enough.
func removeBookQuestion(title string, width, maxLines int) [][]confirmWord {
	// a title is one line here: a line break in it is a space
	runes := []rune(strings.Join(strings.Fields(title), " "))
	lines := wrapConfirmWords(removeBookWords(runes, len(runes)), width)

	// The lines cannot hold more of the title than they have cells, and the
	// three dots must stand for more characters than they are.
	for keep := min(len(runes)-4, width*maxLines); len(lines) > maxLines && keep >= 0; keep-- {
		lines = wrapConfirmWords(removeBookWords(runes, keep), width)
	}

	return lines
}

// removeBookWords returns the words of the question about the book with this
// title. Of the title only the first and the last characters are shown, keep
// of them in all, with three dots in place of the ones between them; all of
// it if it has no more than keep characters.
//
// The quotes around the title belong to its first and its last word. The
// three dots are a word of their own, without a space before or after them:
// a line can end at either side of them, so that what is left of a word of
// the title is not cut again to fit them in.
func removeBookWords(title []rune, keep int) []confirmWord {
	var words []confirmWord
	add := func(text string, inTitle, glued bool) {
		for i, word := range strings.Fields(text) {
			words = append(words, confirmWord{text: word, title: inTitle, glued: glued && i == 0})
		}
	}

	add("Information about book", false, false)
	if keep >= len(title) {
		add("'"+string(title)+"'", true, false)
	} else {
		head := strings.TrimRight(string(title[:(keep+1)/2]), " ")
		tail := strings.TrimLeft(string(title[len(title)-keep/2:]), " ")
		// a quote is never left alone
		dots := "..."
		if head == "" {
			dots = "'" + dots
		} else {
			add("'"+head, true, false)
		}
		if tail == "" {
			dots += "'"
		}
		add(dots, true, head != "")
		if tail != "" {
			add(tail+"'", true, true)
		}
	}
	add("will be removed from the library. Continue?", false, false)

	return words
}

// wrapConfirmWords breaks words into lines of at most width characters, with
// one space between the words of a line unless a word is glued to the one
// before it. A word that is longer than a line starts on a line of its own
// and is cut into pieces of width characters.
func wrapConfirmWords(words []confirmWord, width int) [][]confirmWord {
	var lines [][]confirmWord
	var line []confirmWord
	used := 0

	for _, word := range words {
		runes := []rune(word.text)
		space := 1
		if word.glued {
			space = 0
		}
		if used > 0 && used+space+len(runes) <= width {
			line = append(line, word)
			used += space + len(runes)
			continue
		}

		if used > 0 {
			lines = append(lines, line)
		}
		for len(runes) > width {
			lines = append(lines, []confirmWord{{text: string(runes[:width]), title: word.title}})
			runes = runes[width:]
		}
		line = []confirmWord{{text: string(runes), title: word.title}}
		used = len(runes)
	}
	if used > 0 {
		lines = append(lines, line)
	}

	return lines
}

// confirmLineLength returns the number of characters of a line.
func confirmLineLength(line []confirmWord) int {
	length := 0
	for i, word := range line {
		if i > 0 && !word.glued {
			length++
		}
		length += len([]rune(word.text))
	}

	return length
}

// confirmLineText returns a line as the UI library draws it: with a colour
// tag before the words of the title and one after them.
//
// A "<" could begin a tag: the UI library reads "<c:" and what follows up to
// the next ">" as one, and shows none of it. It has no way to write a "<"
// that is only a "<", but a "<" right before a tag is never the beginning of
// one. So every "<" of a word is followed by the tag of the colour that is
// in use anyway.
func confirmLineText(line []confirmWord) string {
	var text strings.Builder
	inTitle := false

	for i, word := range line {
		if inTitle && !word.title {
			text.WriteString(confirmTextColour)
			inTitle = false
		}
		if i > 0 && !word.glued {
			text.WriteByte(' ')
		}
		colour := confirmTextColour
		if word.title {
			colour = confirmTitleColour
			if !inTitle {
				text.WriteString(confirmTitleColour)
				inTitle = true
			}
		}
		text.WriteString(strings.ReplaceAll(word.text, "<", "<"+colour))
	}
	if inTitle {
		text.WriteString(confirmTextColour)
	}

	return text.String()
}

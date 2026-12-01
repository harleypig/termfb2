package tui

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/harleypig/termfb2/internal/app"
)

// The "Remove book" confirmation of the library: how its question is fitted
// into a window and where that window goes. It is worked out for the size
// the terminal has when the window is shown, and again when that size
// changes (issue #83); the widgets are in tui.go.
//
// What the confirmation asks is the application's (app.RemoveBookQuestion):
// a text in pieces, of which one is the title of the book. Everything else
// is done here, because it depends on what clui draws and how: where the
// lines of the question end (a label of clui breaks a line where it is full,
// in the middle of a word), how wide a text is, how much room the frame and
// the buttons take, and how the title gets its colour.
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

// confirmMinWidth and confirmMinHeight are the smallest terminal the
// confirmation fits into, whatever the title of the book is: the words
// around the title take five lines of the narrowest width, and a title that
// is shortened far enough adds none. For a smaller terminal layoutConfirm
// answers as for this one.
const (
	confirmMinWidth  = confirmMinTextWidth + 2*confirmSide + 2*confirmMargin
	confirmMinHeight = 5 + confirmOtherRows + 2*confirmMargin
)

// ConfirmLayout is the "Remove book" confirmation for a terminal of some
// size. It is exported, with RemoveBookConfirm, for the terminal tests: they
// compare what is on the screen with it.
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
// the book with this title, for a terminal of termWidth x termHeight cells:
// the question of the application (app.RemoveBookQuestion) as layoutConfirm
// fits it in.
func RemoveBookConfirm(title string, termWidth, termHeight int) ConfirmLayout {
	return layoutConfirm(app.RemoveBookQuestion(title), termWidth, termHeight)
}

// layoutConfirm lays out the confirmation that asks question, for a terminal
// of termWidth x termHeight cells.
//
// The window is in the middle of the terminal and leaves a cell free at
// every edge. The question is broken into lines between words, of at most 60
// characters; only a word that is longer than a line is cut. The window is as
// wide as the longest line needs and as the buttons need, and as high as the
// question needs. A title that makes the question too long for the terminal
// is shortened in the middle, with three dots between its beginning and its
// end.
func layoutConfirm(question []app.TextPart, termWidth, termHeight int) ConfirmLayout {
	termWidth = max(termWidth, confirmMinWidth)
	termHeight = max(termHeight, confirmMinHeight)

	textWidth := min(termWidth-2*confirmMargin-2*confirmSide, confirmMaxTextWidth)
	maxLines := termHeight - 2*confirmMargin - confirmOtherRows
	lines := confirmLines(question, textWidth, maxLines)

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

// titleLength returns the number of characters of the title in a question,
// between the quotation marks around it: of the first piece that is a title.
// It is -1 for a question that has no title, or one without anything around
// it.
func titleLength(question []app.TextPart) int {
	for _, part := range question {
		if part.Title {
			return utf8.RuneCountInString(oneSpaced(part.Text)) - 2
		}
	}

	return -1
}

// oneSpaced returns a text as its words with one space between them: for
// this window a text is words, and a line break in it is a space.
func oneSpaced(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// confirmLines returns the question in lines of at most width characters. If
// these are more than maxLines lines, the title is shortened until they are
// not, if need be to its three dots: from the smallest terminal on that is
// enough.
func confirmLines(question []app.TextPart, width, maxLines int) [][]confirmWord {
	length := titleLength(question)
	lines := wrapConfirmWords(confirmWords(question, length), width)

	// The lines cannot hold more of the title than they have cells, and the
	// three dots must stand for more characters than they are.
	for keep := min(length-4, width*maxLines); len(lines) > maxLines && keep >= 0; keep-- {
		lines = wrapConfirmWords(confirmWords(question, keep), width)
	}

	return lines
}

// confirmWords returns the words of a question. Of the title in it - the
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
func confirmWords(question []app.TextPart, keep int) []confirmWord {
	var words []confirmWord
	add := func(text string, inTitle, glued bool) {
		for i, word := range strings.Fields(text) {
			words = append(words, confirmWord{text: word, title: inTitle, glued: glued && i == 0})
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
		title := []rune(oneSpaced(part.Text))
		if !shorten || keep >= len(title)-2 {
			add(part.Text, part.Title, glued)
			continue
		}

		// the quotation marks and keep characters between them: the larger
		// half at the beginning
		head := strings.TrimRight(string(title[:1+(keep+1)/2]), " ")
		tail := strings.TrimLeft(string(title[len(title)-1-keep/2:]), " ")
		// a quote is never left alone
		dots := "..."
		headAlone := utf8.RuneCountInString(head) == 1
		if headAlone {
			dots = head + dots
		} else {
			add(head, true, glued)
		}
		tailAlone := utf8.RuneCountInString(tail) == 1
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
// A "<" of a word could begin a tag, and the UI library would show nothing
// of it. So every "<" is followed by the tag of the colour that is in use
// anyway (see escapeTags).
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
		text.WriteString(escapeTags(word.text, colour))
	}
	if inTitle {
		text.WriteString(confirmTextColour)
	}

	return text.String()
}

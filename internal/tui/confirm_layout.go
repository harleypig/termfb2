package tui

import (
	"strings"

	"github.com/harleypig/termfb2/internal/app"
	"github.com/harleypig/termfb2/internal/confirm"
)

// The "Remove book" confirmation of the library as this display draws it.
//
// How its question is fitted into a window and where that window goes is
// worked out in package confirm, for every display the program has. What is
// added here is what clui needs to draw it: the lines of the question as
// texts with colour tags, which give the title its colour. The widgets are
// in tui.go.

const (
	// The sizes of the window that this package and its tests name; see
	// package confirm for what they are.
	confirmMinTextWidth = confirm.MinTextWidth
	confirmMaxTextWidth = confirm.MaxTextWidth
	confirmMinWidth     = confirm.MinWidth
	confirmMinHeight    = confirm.MinHeight

	// The colour tags of the UI library around the title of the book.
	confirmTitleColour = "<c:bright green>"
	confirmTextColour  = "<c:>"
)

// ConfirmLayout is the "Remove book" confirmation for a terminal of some
// size (confirm.Layout), with its lines as clui draws them.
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
// of termWidth x termHeight cells (confirm.Question), and writes its lines
// for clui.
func layoutConfirm(question []app.TextPart, termWidth, termHeight int) ConfirmLayout {
	neutral := confirm.Question(question, termWidth, termHeight)

	layout := ConfirmLayout{
		X: neutral.X, Y: neutral.Y, Width: neutral.Width, Height: neutral.Height,
		TextWidth: neutral.TextWidth,
	}
	for _, line := range neutral.Lines {
		layout.Lines = append(layout.Lines, confirmLineText(line))
	}

	return layout
}

// confirmLineText returns a line as the UI library draws it: with a colour
// tag before the words of the title and one after them.
//
// A "<" of a word could begin a tag, and the UI library would show nothing
// of it. So every "<" is followed by the tag of the colour that is in use
// anyway (see escapeTags).
func confirmLineText(line []confirm.Word) string {
	var text strings.Builder
	inTitle := false

	for i, word := range line {
		if inTitle && !word.Title {
			text.WriteString(confirmTextColour)
			inTitle = false
		}
		if i > 0 && !word.Glued {
			text.WriteByte(' ')
		}
		colour := confirmTextColour
		if word.Title {
			colour = confirmTitleColour
			if !inTitle {
				text.WriteString(confirmTitleColour)
				inTitle = true
			}
		}
		text.WriteString(escapeTags(word.Text, colour))
	}
	if inTitle {
		text.WriteString(confirmTextColour)
	}

	return text.String()
}

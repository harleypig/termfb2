package tui

import (
	"github.com/charmbracelet/x/ansi"
	cf "github.com/harleypig/termreader/internal/config"
)

// The colours of the settings as the display draws with them.
//
// Everything is drawn in the terminal's own colours unless the settings say
// otherwise: nothing selects a colour then, so the program looks right in a
// light and in a dark terminal. The settings have a colour for the text of
// the book and one for what is behind it (textColor and backColor), and they
// are for the text of the reader only.

// terminalColour returns a colour of the settings as one of the sixteen
// colours of a terminal; ok is false for the terminal's own colour, and for a
// colour that has no name there, which the settings cannot hold.
func terminalColour(name cf.ColourName) (colour ansi.BasicColor, ok bool) {
	if name < cf.ColourBlack || name > cf.ColourLightCyan {
		return 0, false
	}
	// both count the eight colours and then the eight lighter ones in the
	// same order
	return ansi.BasicColor(name - cf.ColourBlack), true
}

// textStyle returns how the text of the reader is drawn: text is the colour
// of the settings for the text and back the one for what is behind it. The
// style of the two zero colours is no style at all: the terminal's own
// colours.
//
// A colour of the settings is a colour and the ways the text is drawn in it
// (cf.Colour). What they mean here:
//
//   - The text is drawn bold and underlined if its colour says so.
//   - The two colours change places if either says "reverse".
//   - A bold background is the lighter one of its colour: that is what
//     "bright blue" asks for, there is no other way to draw a background
//     bold, and it is how the Windows console showed it.
//   - An underlined background means nothing.
func textStyle(text, back cf.Colour) ansi.Style {
	var style ansi.Style

	if text.Bold {
		style = style.Bold()
	}
	if text.Underline {
		style = style.Underline(true)
	}
	if text.Reverse || back.Reverse {
		style = style.Reverse(true)
	}
	if colour, ok := terminalColour(text.Name); ok {
		style = style.ForegroundColor(colour)
	}
	if colour, ok := terminalColour(back.Name); ok {
		if back.Bold && colour < ansi.BrightBlack {
			colour += ansi.BrightBlack
		}
		style = style.BackgroundColor(colour)
	}

	return style
}

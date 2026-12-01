package tui

import (
	ui "github.com/VladimirMarkelov/clui"
	"github.com/harleypig/termfb2/internal/app"
	cf "github.com/harleypig/termfb2/internal/config"
	term "github.com/nsf/termbox-go"
)

// The application has types of its own for the keys it gives a meaning, for
// the order and the alignment of a column and for the colours of the
// settings: it knows neither clui nor termbox. This file translates between
// its types and theirs, and nothing else does.

// appKey returns the key of a key event of termbox (its Key and its Ch) as
// the application knows it, and the character of a key that types one.
//
// termbox reports a printable character in ch with a zero key, and
// everything else - including Space - as a key with a zero ch. For the
// application the space bar types a character like any other.
//
// Backspace has two codes because terminals disagree on what the key sends:
// 0x08 (KeyBackspace, the same as Ctrl+H) or 0x7F (KeyBackspace2, what most
// Linux and macOS terminals send).
func appKey(key term.Key, ch rune) (app.Key, rune) {
	if ch != 0 {
		return app.KeyChar, ch
	}

	switch key {
	case term.KeySpace:
		return app.KeyChar, ' '
	case term.KeyBackspace, term.KeyBackspace2:
		return app.KeyBackspace, 0
	case term.KeyCtrlU:
		return app.KeyCtrlU, 0
	case term.KeyEsc:
		return app.KeyEscape, 0
	case term.KeyEnter:
		return app.KeyEnter, 0
	}

	return app.KeyOther, 0
}

// readerKey returns the key of a key event of termbox in the reader window
// (its Key) as the application knows it.
//
// The reader has keys of its own kind. Nothing is typed there - a letter is
// a key of the widget that moves the text, or no key at all - and nothing is
// answered, so appKey, which translates for the library and for the
// confirmation, is not for it. Of the keys that are left to the window the
// application has a use for one, F2; the dialogs have none for it, and for
// them it stays a key the application does not know.
func readerKey(key term.Key) app.Key {
	if key == term.KeyF2 {
		return app.KeyF2
	}

	return app.KeyOther
}

// wheelLines tells whether a mouse event of termbox is a turn of the wheel,
// from its Key, and by how many lines the turn scrolls a text: down for a
// number above 0, up for one below.
func wheelLines(key term.Key) (lines int, isWheel bool) {
	switch key {
	case term.MouseWheelUp:
		return -app.WheelLines, true
	case term.MouseWheelDown:
		return app.WheelLines, true
	}

	return 0, false
}

// appSort returns a sort order of a clui table as the application knows it.
func appSort(sort ui.SortOrder) app.SortOrder {
	switch sort {
	case ui.SortAsc:
		return app.SortAsc
	case ui.SortDesc:
		return app.SortDesc
	}

	return app.SortNone
}

// cluiSort returns a sort order of the application as a clui table marks it
// in the header of a column.
func cluiSort(sort app.SortOrder) ui.SortOrder {
	switch sort {
	case app.SortAsc:
		return ui.SortAsc
	case app.SortDesc:
		return ui.SortDesc
	}

	return ui.SortNone
}

// cluiAlign returns an alignment of the application as clui knows it.
func cluiAlign(align app.Align) ui.Align {
	switch align {
	case app.AlignRight:
		return ui.AlignRight
	case app.AlignCenter:
		return ui.AlignCenter
	}

	return ui.AlignLeft
}

// termColours are the colours of the settings as termbox names them.
var termColours = map[cf.ColourName]term.Attribute{
	cf.ColourDefault:      term.ColorDefault,
	cf.ColourBlack:        term.ColorBlack,
	cf.ColourRed:          term.ColorRed,
	cf.ColourGreen:        term.ColorGreen,
	cf.ColourYellow:       term.ColorYellow,
	cf.ColourBlue:         term.ColorBlue,
	cf.ColourMagenta:      term.ColorMagenta,
	cf.ColourCyan:         term.ColorCyan,
	cf.ColourWhite:        term.ColorWhite,
	cf.ColourDarkGray:     term.ColorDarkGray,
	cf.ColourLightRed:     term.ColorLightRed,
	cf.ColourLightGreen:   term.ColorLightGreen,
	cf.ColourLightYellow:  term.ColorLightYellow,
	cf.ColourLightBlue:    term.ColorLightBlue,
	cf.ColourLightMagenta: term.ColorLightMagenta,
	cf.ColourLightCyan:    term.ColorLightCyan,
}

// colourAttribute returns a colour of the settings as the attribute clui and
// termbox draw with: what clui's StringToColor made of the value the colour
// was read from, when the settings were still read with it. A colour that
// is not configured is termbox's ColorDefault; see orTerminal for what the
// widgets are given then.
func colourAttribute(colour cf.Colour) term.Attribute {
	// a colour that has no name here cannot come from the settings; it is
	// the terminal's own colour then
	attr := termColours[colour.Name]
	if colour.Bold {
		attr |= term.AttrBold
	}
	if colour.Underline {
		attr |= term.AttrUnderline
	}
	if colour.Reverse {
		attr |= term.AttrReverse
	}

	return attr
}

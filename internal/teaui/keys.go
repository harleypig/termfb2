package teaui

import (
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/harleypig/termfb2/internal/app"
)

// What the keys of Bubble Tea mean here. The application has a type of its
// own for the keys it gives a meaning (app.Key) and knows nothing of Bubble
// Tea; the keys that only move the text are the display's. This file
// translates, and nothing else looks at the code of a key.

// readerMove is what a key does to the text of the reader.
type readerMove int

const (
	// moveNone is every key that does not move the text.
	moveNone readerMove = iota
	moveLineUp
	moveLineDown
	// A page is one line less than the reader shows (reader.page).
	movePageUp
	movePageDown
	// moveHome goes to the first line of the book and moveEnd to the last.
	moveHome
	moveEnd
)

// lockKeys are the modifiers that are no keys held with another one but
// states of the keyboard. Some terminals report them with every key that is
// not a character; they change nothing about what a key means here.
const lockKeys = tea.ModCapsLock | tea.ModNumLock | tea.ModScrollLock

// heldWith returns the modifier keys that are held with a key.
func heldWith(key tea.Key) tea.KeyMod {
	return key.Mod &^ lockKeys
}

// readerMoveOf returns what a key does to the text of the reader. The keys
// are those the reader always had:
//
//	Up, k            one line up
//	Down, j          one line down
//	Page Up, u       one page up
//	Page Down, d,
//	Space            one page down
//	Home             the first line
//	End              the last line
//
// A letter counts in either case, and a key of the number pad like the key
// it is named after. A key that is held with Ctrl or another modifier is
// another key: Ctrl+D is not d.
func readerMoveOf(key tea.Key) readerMove {
	held := heldWith(key)

	if held == 0 {
		switch key.Code {
		case tea.KeyUp, tea.KeyKpUp:
			return moveLineUp
		case tea.KeyDown, tea.KeyKpDown:
			return moveLineDown
		case tea.KeyPgUp, tea.KeyKpPgUp:
			return movePageUp
		case tea.KeyPgDown, tea.KeyKpPgDown, tea.KeySpace:
			return movePageDown
		case tea.KeyHome, tea.KeyKpHome:
			return moveHome
		case tea.KeyEnd, tea.KeyKpEnd:
			return moveEnd
		}
	}

	// A capital letter comes as the letter with Shift held, the letter
	// itself small or capital depending on how the terminal reports keys.
	if held == 0 || held == tea.ModShift {
		switch unicode.ToLower(key.Code) {
		case 'k':
			return moveLineUp
		case 'j':
			return moveLineDown
		case 'u':
			return movePageUp
		case 'd':
			return movePageDown
		}
	}

	return moveNone
}

// isCtrlQ tells whether a key is Ctrl+Q, the key that ends the program when
// it is pressed twice.
//
// It is the key that is Q on a US keyboard, whatever letter the layout in
// use puts there: a terminal that reports keys the older way sends the same
// for Ctrl with that key in every layout, and one that reports them the
// newer way names the letter of the layout, and the key of the US keyboard
// next to it if it is asked to (see reader.View). Without that a reader with
// a Russian layout could not end the program in such a terminal.
func isCtrlQ(key tea.Key) bool {
	return heldWith(key) == tea.ModCtrl && (key.Code == 'q' || key.BaseCode == 'q')
}

// readerKey returns a key that was pressed in the reader as the application
// knows it. Nothing is typed in the reader, and the keys that move the text
// are not the application's; of the others it has a use for one, F2.
func readerKey(key tea.Key) app.Key {
	if key.Code == tea.KeyF2 && heldWith(key) == 0 {
		return app.KeyF2
	}

	return app.KeyOther
}

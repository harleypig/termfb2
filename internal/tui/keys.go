package tui

import (
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/harleypig/termfb2/internal/app"
)

// What the keys of Bubble Tea mean here. The application has a type of its
// own for the keys it gives a meaning (app.Key) and knows nothing of Bubble
// Tea; the keys that only move through a text or a list are the display's.
// This file translates, and nothing else looks at the code of a key.

// lockKeys are the modifiers that are no keys held with another one but
// states of the keyboard. Some terminals report them with every key that is
// not a character; they change nothing about what a key means here.
const lockKeys = tea.ModCapsLock | tea.ModNumLock | tea.ModScrollLock

// heldWith returns the modifier keys that are held with a key.
func heldWith(key tea.Key) tea.KeyMod {
	return key.Mod &^ lockKeys
}

// withoutAlt returns a key that was pressed with Alt as the key alone. What
// the key types, which a terminal does not report for a key with Alt, is
// put back.
func withoutAlt(key tea.Key) tea.Key {
	key.Mod &^= tea.ModAlt
	if held := heldWith(key); key.Text == "" && (held == 0 || held == tea.ModShift) {
		typed := key.Code
		if held == tea.ModShift && key.ShiftedCode != 0 {
			typed = key.ShiftedCode
		}
		// a key with a name, as an arrow is, has a code that is no character
		if typed <= unicode.MaxRune && unicode.IsPrint(typed) {
			key.Text = string(typed)
		}
	}
	return key
}

// typedWithAltGr tells whether a key is a character typed with AltGr, and
// returns it as the character it types.
//
// The Windows console has no AltGr of its own: it reports it as Ctrl and
// Alt held together, and gives the key the character it types. The UI
// library keeps both modifiers on such a key. A terminal that sends Alt with
// a key as Escape and the key reports no text for it, so a key with text and
// with Ctrl and Alt held is AltGr, and not Escape and a key.
func typedWithAltGr(key tea.Key) (tea.Key, bool) {
	if key.Text == "" || !key.Mod.Contains(tea.ModCtrl|tea.ModAlt) {
		return key, false
	}
	key.Mod &^= tea.ModCtrl | tea.ModAlt
	return key, true
}

// isModifierKey tells whether a key is a modifier key pressed on its own:
// Shift, Ctrl, Alt and the like. Only a terminal that reports every key
// press reports these, as the Windows console does for AltGr before the
// character it types; such a press is no key here.
func isModifierKey(key tea.Key) bool {
	return key.Code >= tea.KeyLeftShift && key.Code <= tea.KeyIsoLevel5Shift
}

// isCtrlQ tells whether a key is Ctrl+Q, the key that ends the program when
// it is pressed twice.
//
// It is the key that is Q on a US keyboard, whatever letter the layout in
// use puts there: a terminal that reports keys the older way sends the same
// for Ctrl with that key in every layout, and one that reports them the
// newer way names the letter of the layout, and the key of the US keyboard
// next to it if it is asked to (see display.View). Without that a reader
// with a Russian layout could not end the program in such a terminal.
func isCtrlQ(key tea.Key) bool {
	return heldWith(key) == tea.ModCtrl && (key.Code == 'q' || key.BaseCode == 'q')
}

// isEscape tells whether a key is Escape.
func isEscape(key tea.Key) bool {
	return key.Code == tea.KeyEscape && heldWith(key) == 0
}

// appKey returns a key as the application knows it, and for a key that
// types something the text it types: one character, or the characters that
// are drawn as one.
//
// Backspace is two keys, because terminals disagree on what the key sends:
// the code of Backspace, or the one of Ctrl+H.
func appKey(key tea.Key) (app.Key, string) {
	held := heldWith(key)

	switch {
	case held == 0 && key.Code == tea.KeyEscape:
		return app.KeyEscape, ""
	case held == 0 && (key.Code == tea.KeyEnter || key.Code == tea.KeyKpEnter):
		return app.KeyEnter, ""
	case held == 0 && key.Code == tea.KeyBackspace, held == tea.ModCtrl && key.Code == 'h':
		return app.KeyBackspace, ""
	case held == tea.ModCtrl && key.Code == 'u':
		return app.KeyCtrlU, ""
	case held == 0 && key.Code == tea.KeyF2:
		return app.KeyF2, ""
	case key.Text != "" && (held == 0 || held == tea.ModShift):
		return app.KeyChar, key.Text
	}

	return app.KeyOther, ""
}

// move is what a key does to the place in a text or in a list.
type move int

const (
	// moveNone is every key that moves nothing.
	moveNone move = iota
	moveLineUp
	moveLineDown
	movePageUp
	movePageDown
	// moveHome and moveEnd go to the beginning and to the end: of a book
	// its first and its last line, of a row of the library its first and
	// its last column.
	moveHome
	moveEnd
	// moveLeft and moveRight go to the column before and after; only the
	// library has columns.
	moveLeft
	moveRight
)

// moveOf returns what a key with a name does: an arrow, Page Up and Page
// Down, Home and End. A key of the number pad counts like the key it is
// named after. A key that is held with Ctrl or another modifier is another
// key.
func moveOf(key tea.Key) move {
	if heldWith(key) != 0 {
		return moveNone
	}

	switch key.Code {
	case tea.KeyUp, tea.KeyKpUp:
		return moveLineUp
	case tea.KeyDown, tea.KeyKpDown:
		return moveLineDown
	case tea.KeyPgUp, tea.KeyKpPgUp:
		return movePageUp
	case tea.KeyPgDown, tea.KeyKpPgDown:
		return movePageDown
	case tea.KeyHome, tea.KeyKpHome:
		return moveHome
	case tea.KeyEnd, tea.KeyKpEnd:
		return moveEnd
	case tea.KeyLeft, tea.KeyKpLeft:
		return moveLeft
	case tea.KeyRight, tea.KeyKpRight:
		return moveRight
	}
	return moveNone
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
// A letter counts in either case. A key that is held with Ctrl or another
// modifier is another key: Ctrl+D is not d. The reader has no columns: Left
// and Right move nothing.
func readerMoveOf(key tea.Key) move {
	switch m := moveOf(key); m {
	case moveLeft, moveRight:
		return moveNone
	case moveNone:
	default:
		return m
	}

	held := heldWith(key)
	if held == 0 && key.Code == tea.KeySpace {
		return movePageDown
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

package tui

import (
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/harleypig/termreader/internal/app"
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
	// moveHalfUp and moveHalfDown move by half a page; only the reader has
	// such keys.
	moveHalfUp
	moveHalfDown
	// moveHome and moveEnd go to the beginning and to the end: of a book
	// its first line and its last page, of a row of the library its first
	// and its last column.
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

// letterOf returns the letter a key types, small, if it is a letter that is
// pressed alone or with Shift, and whether Shift made it a capital. A capital
// letter comes as the letter with Shift held, the letter itself small or
// capital depending on how the terminal reports keys. It returns 0 for any
// other key.
func letterOf(key tea.Key) (letter rune, capital bool) {
	held := heldWith(key)
	if held != 0 && held != tea.ModShift {
		return 0, false
	}
	letter = unicode.ToLower(key.Code)
	if letter > unicode.MaxRune || !unicode.IsLetter(letter) {
		return 0, false
	}
	return letter, held == tea.ModShift || key.Code != letter
}

// isCtrl tells whether a key is Ctrl with a letter, given small.
func isCtrl(key tea.Key, letter rune) bool {
	return heldWith(key) == tea.ModCtrl && key.Code == letter
}

// readerMoveOf returns what a key does to the text of the reader (see
// app.KeysOf for the list the help shows):
//
//	Up, k                    one line up
//	Down, j                  one line down
//	Page Up, b, Ctrl+B       one page up
//	Page Down, Space, f,
//	Ctrl+F                   one page down
//	u, Ctrl+U                half a page up
//	d, Ctrl+D                half a page down
//	Home, g                  the first line
//	End, G                   the last page
//
// A letter counts in either case, but g and G (issue #112). A key that is
// held with Ctrl or another modifier is another key: Ctrl+K is not k. The
// reader has no columns: Left and Right move nothing.
func readerMoveOf(key tea.Key) move {
	switch m := moveOf(key); m {
	case moveLeft, moveRight:
		return moveNone
	case moveNone:
	default:
		return m
	}

	switch {
	case heldWith(key) == 0 && key.Code == tea.KeySpace, isCtrl(key, 'f'):
		return movePageDown
	case isCtrl(key, 'b'):
		return movePageUp
	case isCtrl(key, 'd'):
		return moveHalfDown
	case isCtrl(key, 'u'):
		return moveHalfUp
	}

	letter, capital := letterOf(key)
	switch letter {
	case 'k':
		return moveLineUp
	case 'j':
		return moveLineDown
	case 'b':
		return movePageUp
	case 'f':
		return movePageDown
	case 'u':
		return moveHalfUp
	case 'd':
		return moveHalfDown
	case 'g':
		if capital {
			return moveEnd
		}
		return moveHome
	}

	return moveNone
}

// isContentsKey tells whether a key is t, which opens the table of contents
// in the reader and closes it again (issue #166). In the library t is typed
// into the filter.
func isContentsKey(key tea.Key) bool {
	letter, _ := letterOf(key)
	return letter == 't'
}

// isReaderQuit tells whether a key is q, which ends the program at once in
// the reader. In the library q is typed into the filter.
func isReaderQuit(key tea.Key) bool {
	letter, _ := letterOf(key)
	return letter == 'q'
}

// isReaderCopy tells whether a key is c, which copies the text on the
// screen in the reader (issue #147). In the library c is typed into the
// filter.
func isReaderCopy(key tea.Key) bool {
	letter, _ := letterOf(key)
	return letter == 'c'
}

// isSettingsKey tells whether a key is s, which opens the settings screen
// from the reader (issue #168). In the library s is typed into the filter.
func isSettingsKey(key tea.Key) bool {
	letter, _ := letterOf(key)
	return letter == 's'
}

// isHelpKey tells whether a key opens the help in a view: F1 in every view,
// and in the reader h as well. In the library h is typed into the filter. ?
// searches backward in the reader, as in less and vi (issue #175).
func isHelpKey(key tea.Key, view app.KeyView) bool {
	if heldWith(key) == 0 && key.Code == tea.KeyF1 {
		return true
	}
	if view != app.ViewReader {
		return false
	}
	letter, _ := letterOf(key)
	return letter == 'h'
}

// searchKey is what a key of the search in the reader does (issue #175).
type searchKey int

const (
	searchNone searchKey = iota
	// searchForward and searchBackward ask for what to find.
	searchForward
	searchBackward
	// searchNext goes to the next match the way of the last search, and
	// searchPrevious the other way.
	searchNext
	searchPrevious
)

// readerSearchOf returns what a key does for the search in the reader: / and
// ? ask for what to find, forward and backward, n goes to the next match and
// N to the one before, as in less and vi. / and ? are known by what they
// type, so that they work wherever a keyboard layout puts them. In the
// library they are typed into the filter.
func readerSearchOf(key tea.Key) searchKey {
	if heldWith(key)&^tea.ModShift == 0 {
		switch key.Text {
		case "/":
			return searchForward
		case "?":
			return searchBackward
		}
	}

	letter, capital := letterOf(key)
	if letter != 'n' {
		return searchNone
	}
	if capital {
		return searchPrevious
	}
	return searchNext
}

// isRedraw tells whether a key is Ctrl+L, which draws the whole screen again
// in every view: the usual cure for a screen that something else has written
// over.
func isRedraw(key tea.Key) bool {
	return isCtrl(key, 'l')
}

// libraryRowEnd tells whether a key is Ctrl+Home or Ctrl+End, which go to
// the first and to the last row of the library, and which of them: rows is
// -1 for the first row and 1 for the last one, 0 for any other key.
func libraryRowEnd(key tea.Key) (rows int) {
	if heldWith(key) != tea.ModCtrl {
		return 0
	}
	switch key.Code {
	case tea.KeyHome, tea.KeyKpHome:
		return -1
	case tea.KeyEnd, tea.KeyKpEnd:
		return 1
	}
	return 0
}

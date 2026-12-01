package app

// Key is a key of the keyboard, as far as the application gives it a
// meaning. The display tells which key was pressed in its own way; it
// translates that to a Key before it asks the application what the key does.
//
// The keys that only the display deals with - the arrow keys and the others
// that move through a text or a list - are not here.
type Key int

const (
	// KeyOther is every key the application has no use for.
	KeyOther Key = iota
	// KeyChar is a key that types a character, the space bar among them.
	// Which character it is comes along with the key.
	KeyChar
	// KeyBackspace is the key that takes back the last typed character.
	KeyBackspace
	// KeyCtrlU is Ctrl+U.
	KeyCtrlU
	// KeyEscape is the Escape key.
	KeyEscape
	// KeyEnter is the Enter key.
	KeyEnter
	// KeyF2 is the F2 key.
	KeyF2
)

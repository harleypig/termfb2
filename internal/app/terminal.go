package app

import (
	"errors"
	"fmt"
)

// What the application asks of the terminal it is shown in, whatever the
// display draws with: that there is one, and how large it has to be.

// ErrNoTerminal is the error of a display that cannot be started: the
// program is not run from a terminal at all, or the terminal is one that
// cannot be drawn on. The error a display returns wraps it and adds the
// reason as far as it is known.
var ErrNoTerminal = errors.New("cannot start the terminal UI")

// The smallest terminal the program can be used in, in columns and rows. In
// a smaller one the windows would be cut or empty, so a display shows a
// notice instead (TooSmallMessage).
//
// The size is the one the library needs: a frame of one cell at each side
// around a table that is as large as the smallest reader, and one row more
// for the line under the table. The reader alone would fit into one row
// less.
const (
	MinTerminalWidth  = 27
	MinTerminalHeight = 17
)

// TerminalTooSmall tells whether a terminal of this size is too small for
// the program.
func TerminalTooSmall(width, height int) bool {
	return width < MinTerminalWidth || height < MinTerminalHeight
}

// TooSmallMessage is what is shown in a terminal of this size that is too
// small. The most important part comes first: often only the beginning fits.
func TooSmallMessage(width, height int) string {
	return fmt.Sprintf("Terminal too small: %dx%d. Needs %dx%d or more. Ctrl+Q twice quits.",
		width, height, MinTerminalWidth, MinTerminalHeight)
}

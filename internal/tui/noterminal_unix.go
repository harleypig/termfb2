//go:build !windows

package tui

import (
	"fmt"
	"os"
)

// noTerminalReason says, as far as it is known, why the terminal UI could
// not be started.
//
// The UI library opens the terminal itself, /dev/tty, so redirecting the
// input or the output does not stop it. It fails if there is no terminal at
// all, or if it cannot find out how to draw on the terminal: TERM is not
// set, or names a terminal that is unknown or cannot do what the UI needs
// (dumb).
func noTerminalReason() string {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return "no terminal to draw on (cannot open /dev/tty)"
	}
	tty.Close()

	return unusableTermReason(os.Getenv("TERM"))
}

// unusableTermReason is the reason if there is a terminal: its type.
func unusableTermReason(termType string) string {
	if termType == "" {
		return "no usable terminal: TERM is not set"
	}
	return fmt.Sprintf("no usable terminal: TERM is %q", termType)
}

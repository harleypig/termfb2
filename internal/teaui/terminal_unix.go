//go:build !windows

package teaui

import (
	"errors"
	"fmt"
	"os"
)

// openTTY opens the terminal of the program: /dev/tty, the terminal the
// process is controlled from, for reading and for writing. The error says,
// as far as it is known, why the terminal UI cannot be started; nothing was
// written to a terminal then.
//
// There are two reasons. The program has no terminal at all: started by a
// service, with its input and output in files. Or the terminal says of
// itself that it cannot do what a UI needs: TERM is "dumb", or is not set,
// which no terminal that can be drawn on leaves it. Any other terminal is
// drawn on with the escape sequences every terminal of today understands;
// its type is not looked up anywhere.
func openTTY() (*terminal, error) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, errors.New("no terminal to draw on (cannot open /dev/tty)")
	}
	opened := &terminal{in: tty, out: tty, opened: []*os.File{tty}}

	err = unusableTerm(os.Getenv("TERM"))
	if err == nil {
		err = opened.measure(tty)
	}
	if err != nil {
		opened.close()
		return nil, err
	}

	return opened, nil
}

// unusableTerm returns why a terminal of this type, the value of TERM,
// cannot be drawn on; nil if it can.
func unusableTerm(termType string) error {
	switch termType {
	case "":
		return errors.New("no usable terminal: TERM is not set")
	case "dumb":
		return fmt.Errorf("no usable terminal: TERM is %q", termType)
	}
	return nil
}

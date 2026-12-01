package teaui

import (
	"errors"
	"fmt"
	"os"

	"github.com/charmbracelet/x/term"
	"golang.org/x/sys/windows"
)

// openTTY opens the console of the program for reading and for writing. The
// error says why the terminal UI cannot be started: the program has no
// console. Nothing was written to a console then. TERM is not used on
// Windows.
//
// The screen is CONOUT$, the screen buffer of the console, whatever the
// standard output is. The keys are read from the standard input if that is
// the console. If it is redirected, the console is opened as CONIN$ and made
// the standard input for as long as the display runs (standardInput).
func openTTY() (*terminal, error) {
	noConsole := errors.New("no console to draw on")

	out, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		return nil, noConsole
	}
	console := &terminal{in: os.Stdin, out: out, opened: []*os.File{out}}

	if !term.IsTerminal(os.Stdin.Fd()) {
		in, err := os.OpenFile("CONIN$", os.O_RDWR, 0)
		if err != nil {
			console.close()
			return nil, noConsole
		}
		console.in = in
		console.opened = append(console.opened, in)

		restore, err := standardInput(in)
		if err != nil {
			console.close()
			return nil, fmt.Errorf("no usable console: its input cannot be read (%v)", err)
		}
		console.restore = restore
	}

	if err := console.measure(out); err != nil {
		console.close()
		return nil, err
	}

	return console, nil
}

// standardInput makes the input of the console the standard input of the
// process, and returns what puts the old one back.
//
// The UI library (Bubble Tea v2.2.0) reads the console in two ways. From the
// standard input it reads the events of the console: the keys, the mouse,
// and that the window has got another size, which nothing else tells a
// program on Windows. From any other file, CONIN$ among them, it reads
// characters: the display then does not follow the window to another size,
// and a read that waits for a key cannot be taken back, so the program would
// not end before another key is pressed. Nothing else in the program reads
// the standard input, so while the display runs the console is it.
func standardInput(console *os.File) (restore func(), err error) {
	file := os.Stdin
	handle, err := windows.GetStdHandle(windows.STD_INPUT_HANDLE)
	if err != nil {
		return nil, err
	}
	if err := windows.SetStdHandle(windows.STD_INPUT_HANDLE, windows.Handle(console.Fd())); err != nil {
		return nil, err
	}
	os.Stdin = console

	return func() {
		os.Stdin = file
		windows.SetStdHandle(windows.STD_INPUT_HANDLE, handle)
	}, nil
}

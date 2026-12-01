package tui

import (
	ui "github.com/VladimirMarkelov/clui"
	term "github.com/nsf/termbox-go"
)

// Switching the terminal to the UI and back (startUI and stopUI of Run).
//
// Starting is left to the UI library. Closing is not: clui.DeinitLibrary
// places the cursor at column 3, row 3 before it closes the terminal, and the
// Windows console refuses a position outside itself. In a console of fewer
// than 4 columns or rows the program ended with "panic: The parameter is
// incorrect." and exit code 2 instead of its own (issue #86). The cursor does
// not need the call: closing the terminal library shows it again, on Windows
// as it was before the UI started.
//
// On Windows two more things are looked after here, because the terminal
// library (termbox-go v1.1.2) does them in a way that goes wrong; see
// consoleArea and closeUI. On other systems that part does nothing.

// termClose closes the terminal library. It is a variable so that a test can
// see what closeUI does when closing fails.
var termClose = term.Close

// console is what openUI found, for closeUI.
var console struct {
	// before is the console before the UI library changed it.
	before consoleState
	// started is its buffer and window as the UI library made them for the
	// UI.
	started consoleArea
	// known is false if the console could not be read (and always on a
	// system that is not Windows): then closeUI leaves it alone.
	known bool
}

// openUI starts the UI library. It returns false if there is no terminal the
// library can draw on.
func openUI() bool {
	before, beforeOK := readConsole()
	if !ui.InitLibrary() {
		return false
	}
	started, startedOK := readConsole()

	console.before, console.started = before, started.area
	console.known = beforeOK && startedOK
	return true
}

// closeUI switches the terminal back. It cannot fail: it runs after the
// progress was saved and before Run returns what could not be saved, and a
// panic here would replace both that message and the exit code.
func closeUI() {
	last, lastOK := readConsole()
	closed := closeTerminal()
	if !console.known {
		return
	}

	if !closed {
		// What the terminal library did not get to: the shell would be left
		// without a cursor and with the mouse reported as input.
		restoreConsoleModes(console.before)
	}

	// The terminal library puts back the size the console had when the UI
	// started, also if the window was given another size since. Then the size
	// the console has at the end is the one to leave it with.
	area, resized := console.before.area, false
	if lastOK {
		area, resized = areaToKeep(console.before.area, console.started, last.area)
	}
	if resized || !closed {
		setConsoleArea(area)
	}
}

// closeTerminal closes the terminal library and tells whether that went
// through. A panic of the library is caught: there is nothing the program
// could do about it but end as it would have ended.
func closeTerminal() (closed bool) {
	defer func() {
		closed = recover() == nil
	}()
	termClose()
	return true
}

// consoleArea is the part of a Windows console that the terminal library
// changes for the UI and puts back when it is closed: the size of the screen
// buffer and the size of the window, which is the part of the buffer that is
// shown. Both in character cells.
//
// A console window has a buffer that is usually much higher than the window:
// the lines that can be scrolled back to. The library makes the buffer as
// large as the window while the UI runs. In a pseudo-console, which is what
// Windows Terminal and every other terminal program give a console program,
// the buffer always is as large as the window, and that is the size of the
// terminal.
type consoleArea struct {
	bufferWidth, bufferHeight int
	width, height             int // of the window
}

// areaToKeep returns the buffer and the window a console should be left with
// when the UI ends, and whether that is something else than before: what the
// terminal library puts back.
//
// before is the console before the UI started, started what the library made
// of it for the UI, last what it was just before the UI was closed.
//
// The library puts everything back as it was before. That is right as long
// as the window still has the size it had when the UI started. If it has
// another one, the terminal was resized while the UI ran, and putting the old
// size back is wrong:
//
//   - A pseudo-console is told a size its terminal does not have, and the
//     console host draws for that size. After the terminal was enlarged, the
//     lines below the old size were not cleared, and the end of the last
//     screen of the UI stayed there after the program had ended (issue #86).
//   - A console window jumps back to the size its user has changed. If it
//     was made wider, the library cannot even do that (the old buffer is
//     narrower than the window): it leaves a buffer of the size of the
//     window, without the lines to scroll back to.
//
// So the window keeps the size it had last. The buffer follows it where it
// was exactly as large as the window, and otherwise stays as it was, or as
// much larger as the window needs.
func areaToKeep(before, started, last consoleArea) (area consoleArea, resized bool) {
	if last.width == started.width && last.height == started.height {
		return before, false
	}

	return consoleArea{
		bufferWidth:  bufferSizeToKeep(before.bufferWidth, before.width, last.width),
		bufferHeight: bufferSizeToKeep(before.bufferHeight, before.height, last.height),
		width:        last.width,
		height:       last.height,
	}, true
}

// bufferSizeToKeep is areaToKeep for the width or the height of the buffer:
// buffer and window are the sizes before the UI started, last is the size of
// the window at the end.
func bufferSizeToKeep(buffer, window, last int) int {
	if buffer == window {
		return last
	}
	return max(buffer, last)
}

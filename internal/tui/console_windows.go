package tui

import (
	"syscall"
	"unsafe"
)

// The console of Windows, as far as closeUI needs it. The terminal library
// keeps its handles and what it saved to itself, so the console is opened
// here once more for every call; errors are ignored like the library ignores
// them when it closes the console: there is nothing to do about them.

// The structures of the console API (wincon.h).
type (
	consoleCoord struct {
		x, y int16
	}
	consoleRect struct {
		left, top, right, bottom int16
	}
	consoleBufferInfo struct {
		size           consoleCoord
		cursorPosition consoleCoord
		attributes     uint16
		window         consoleRect
		maximumWindow  consoleCoord
	}
	consoleCursorInfo struct {
		size    uint32
		visible int32
	}
)

var (
	kernel32                       = syscall.NewLazyDLL("kernel32.dll")
	procGetConsoleScreenBufferInfo = kernel32.NewProc("GetConsoleScreenBufferInfo")
	procSetConsoleScreenBufferSize = kernel32.NewProc("SetConsoleScreenBufferSize")
	procSetConsoleWindowInfo       = kernel32.NewProc("SetConsoleWindowInfo")
	procGetConsoleCursorInfo       = kernel32.NewProc("GetConsoleCursorInfo")
	procSetConsoleCursorInfo       = kernel32.NewProc("SetConsoleCursorInfo")
	procSetConsoleMode             = kernel32.NewProc("SetConsoleMode")
)

// consoleState is what the terminal library changes in a console and puts
// back when it is closed.
type consoleState struct {
	area consoleArea
	// how the keyboard and the mouse are read
	inputMode uint32
	cursor    consoleCursorInfo
}

// withConsole calls do with the input and the screen buffer of the console
// of the program. It returns false if the program has no console.
func withConsole(do func(in, out syscall.Handle) bool) bool {
	in, err := syscall.Open("CONIN$", syscall.O_RDWR, 0)
	if err != nil {
		return false
	}
	defer syscall.Close(in)
	out, err := syscall.Open("CONOUT$", syscall.O_RDWR, 0)
	if err != nil {
		return false
	}
	defer syscall.Close(out)

	return do(in, out)
}

func bufferInfo(out syscall.Handle) (info consoleBufferInfo, ok bool) {
	r, _, _ := procGetConsoleScreenBufferInfo.Call(uintptr(out), uintptr(unsafe.Pointer(&info)))
	return info, r != 0
}

// readConsole returns the state of the console; ok is false if it cannot be
// read.
func readConsole() (state consoleState, ok bool) {
	ok = withConsole(func(in, out syscall.Handle) bool {
		info, ok := bufferInfo(out)
		if !ok {
			return false
		}
		state.area = consoleArea{
			bufferWidth:  int(info.size.x),
			bufferHeight: int(info.size.y),
			width:        int(info.window.right) - int(info.window.left) + 1,
			height:       int(info.window.bottom) - int(info.window.top) + 1,
		}

		if syscall.GetConsoleMode(in, &state.inputMode) != nil {
			return false
		}
		r, _, _ := procGetConsoleCursorInfo.Call(uintptr(out), uintptr(unsafe.Pointer(&state.cursor)))
		return r != 0
	})
	return state, ok
}

// restoreConsoleModes puts back how the input is read and how the cursor is
// shown.
func restoreConsoleModes(state consoleState) {
	withConsole(func(in, out syscall.Handle) bool {
		procSetConsoleCursorInfo.Call(uintptr(out), uintptr(unsafe.Pointer(&state.cursor)))
		procSetConsoleMode.Call(uintptr(in), uintptr(state.inputMode))
		return true
	})
}

// setConsoleArea gives the console a buffer and a window of these sizes. The
// window is put at the top left corner of the buffer: that is where the
// terminal library leaves the cursor, and the window with it.
func setConsoleArea(area consoleArea) {
	withConsole(func(in, out syscall.Handle) bool {
		info, ok := bufferInfo(out)
		if !ok {
			return false
		}

		// A window cannot be larger than its buffer, neither the buffer it
		// has nor the one it gets. So the window is first made small enough
		// for both, then the buffer is changed, then the window gets its
		// size.
		setConsoleWindow(out, min(int(info.size.x), area.width), min(int(info.size.y), area.height))
		// a COORD is passed by value, x in the low word
		procSetConsoleScreenBufferSize.Call(uintptr(out),
			uintptr(uint16(area.bufferWidth))|uintptr(uint16(area.bufferHeight))<<16)
		setConsoleWindow(out, area.width, area.height)
		return true
	})
}

// setConsoleWindow gives the window a size, at the top left corner of the
// buffer.
func setConsoleWindow(out syscall.Handle, width, height int) {
	window := consoleRect{right: int16(width - 1), bottom: int16(height - 1)}
	const absolute = 1 // the coordinates are positions in the buffer
	procSetConsoleWindowInfo.Call(uintptr(out), absolute, uintptr(unsafe.Pointer(&window)))
}

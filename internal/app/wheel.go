package app

import (
	term "github.com/nsf/termbox-go"
)

// WheelLines is how many lines one step of the mouse wheel scrolls the text.
const WheelLines = 3

// WheelTarget decides what a mouse event does to the reader if it is a turn
// of the wheel: it returns the line that becomes the top line, and true. For
// any other mouse event it returns the top line as it is, and false. key is
// the Key of the terminal event, topLine the current top line (from 0) and
// totalLines the length of the book.
//
// The wheel moves the text by WheelLines lines and stops at the first and at
// the last line, as the arrow keys do.
func WheelTarget(key term.Key, topLine, totalLines int) (int, bool) {
	switch key {
	case term.MouseWheelUp:
		topLine -= WheelLines
	case term.MouseWheelDown:
		topLine += WheelLines
	default:
		return topLine, false
	}

	if topLine > totalLines-1 {
		topLine = totalLines - 1
	}
	if topLine < 0 {
		topLine = 0
	}

	return topLine, true
}

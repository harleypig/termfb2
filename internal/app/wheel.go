package app

// WheelLines is how many lines one step of the mouse wheel scrolls the text.
const WheelLines = 3

// ScrollTarget returns the line that becomes the top line of the reader when
// the text is scrolled by lines lines: down for a number above 0, up for one
// below. topLine is the current top line (from 0) and lastTop the last line
// that may be at the top: the last position of the book, which the display
// works out (readerEndSpace, issue #227).
//
// The text stops at its first line and at lastTop, as it does for the arrow
// keys. The display tells what a turn of the mouse wheel is; one step of it
// scrolls by WheelLines lines.
func ScrollTarget(topLine, lines, lastTop int) int {
	return max(min(topLine+lines, lastTop), 0)
}

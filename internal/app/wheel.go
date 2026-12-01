package app

// WheelLines is how many lines one step of the mouse wheel scrolls the text.
const WheelLines = 3

// ScrollTarget returns the line that becomes the top line of the reader when
// the text is scrolled by lines lines: down for a number above 0, up for one
// below. topLine is the current top line (from 0) and totalLines the length
// of the book.
//
// The text stops at its first and at its last line, as it does for the arrow
// keys. The display tells what a turn of the mouse wheel is; one step of it
// scrolls by WheelLines lines.
func ScrollTarget(topLine, lines, totalLines int) int {
	topLine += lines

	if topLine > totalLines-1 {
		topLine = totalLines - 1
	}
	if topLine < 0 {
		topLine = 0
	}

	return topLine
}

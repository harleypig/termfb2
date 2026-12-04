package app

import "testing"

// A step of the mouse wheel scrolls the reader by WheelLines lines, and the
// text stops at the first line and at the last position the display gives
// (issue #227). Which events of the mouse are a turn of the wheel, and what
// the last position is, are tested where the display is (package tui).
//
// Goes red if the text can pass the last position or the first line.
func TestScrollTarget(t *testing.T) {
	const down, up = WheelLines, -WheelLines
	tests := []struct {
		name             string
		lines            int
		topLine, lastTop int
		want             int
	}{
		{"down", down, 10, 99, 10 + WheelLines},
		{"up", up, 10, 99, 10 - WheelLines},
		{"down from the first line", down, 0, 99, WheelLines},
		{"up at the first line", up, 0, 99, 0},
		{"up near the first line", up, WheelLines - 1, 99, 0},
		{"up exactly to the first line", up, WheelLines, 99, 0},
		{"down at the last position", down, 99, 99, 99},
		{"down near the last position", down, 98, 99, 99},
		{"down exactly to the last position", down, 99 - WheelLines, 99, 99},
		{"up from the last position", up, 99, 99, 99 - WheelLines},
		{"down where the last position is the first line", down, 0, 0, 0},
		{"up where the last position is the first line", up, 0, 0, 0},
		{"down by less than a step to the last position", down, 0, 1, 1},
		{"not at all", 0, 10, 99, 10},
		{"down by one line", 1, 10, 99, 11},
		{"up by more than there is", -1000, 10, 99, 0},
		{"down by more than there is", 1000, 10, 99, 99},
		{"down, the last position before the end of the book", down, 80, 82, 82},
		{"not at all, past the last position", 0, 90, 82, 82},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ScrollTarget(tt.topLine, tt.lines, tt.lastTop); got != tt.want {
				t.Errorf("ScrollTarget(%d, %d, %d) = %d, want %d", tt.topLine, tt.lines, tt.lastTop, got, tt.want)
			}
		})
	}
}

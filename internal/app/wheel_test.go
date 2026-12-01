package app

import "testing"

// A step of the mouse wheel scrolls the reader by WheelLines lines, and the
// text stops at both ends of the book. Which events of the mouse are a turn
// of the wheel is tested where the display is (package tui).
func TestScrollTarget(t *testing.T) {
	const down, up = WheelLines, -WheelLines
	tests := []struct {
		name           string
		lines          int
		topLine, total int
		want           int
	}{
		{"down", down, 10, 100, 10 + WheelLines},
		{"up", up, 10, 100, 10 - WheelLines},
		{"down from the first line", down, 0, 100, WheelLines},
		{"up at the first line", up, 0, 100, 0},
		{"up near the first line", up, WheelLines - 1, 100, 0},
		{"up exactly to the first line", up, WheelLines, 100, 0},
		{"down at the last line", down, 99, 100, 99},
		{"down near the last line", down, 98, 100, 99},
		{"down exactly to the last line", down, 99 - WheelLines, 100, 99},
		{"up from the last line", up, 99, 100, 99 - WheelLines},
		{"down in a book of one line", down, 0, 1, 0},
		{"up in a book of one line", up, 0, 1, 0},
		{"down in a book shorter than a step", down, 0, 2, 1},
		{"down without a book", down, 0, 0, 0},
		{"up without a book", up, 0, 0, 0},
		{"not at all", 0, 10, 100, 10},
		{"down by one line", 1, 10, 100, 11},
		{"up by more than there is", -1000, 10, 100, 0},
		{"down by more than there is", 1000, 10, 100, 99},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ScrollTarget(tt.topLine, tt.lines, tt.total); got != tt.want {
				t.Errorf("ScrollTarget(%d, %d, %d) = %d, want %d", tt.topLine, tt.lines, tt.total, got, tt.want)
			}
		})
	}
}

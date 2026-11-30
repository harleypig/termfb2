package app

import (
	"testing"

	term "github.com/nsf/termbox-go"
)

// The mouse wheel scrolls the reader by WheelLines lines and stops at both
// ends of the book; no other mouse event is a turn of the wheel.
func TestWheelTarget(t *testing.T) {
	tests := []struct {
		name           string
		key            term.Key
		topLine, total int
		want           int
		wantWheel      bool
	}{
		{"down", term.MouseWheelDown, 10, 100, 10 + WheelLines, true},
		{"up", term.MouseWheelUp, 10, 100, 10 - WheelLines, true},
		{"down from the first line", term.MouseWheelDown, 0, 100, WheelLines, true},
		{"up at the first line", term.MouseWheelUp, 0, 100, 0, true},
		{"up near the first line", term.MouseWheelUp, WheelLines - 1, 100, 0, true},
		{"up exactly to the first line", term.MouseWheelUp, WheelLines, 100, 0, true},
		{"down at the last line", term.MouseWheelDown, 99, 100, 99, true},
		{"down near the last line", term.MouseWheelDown, 98, 100, 99, true},
		{"down exactly to the last line", term.MouseWheelDown, 99 - WheelLines, 100, 99, true},
		{"up from the last line", term.MouseWheelUp, 99, 100, 99 - WheelLines, true},
		{"down in a book of one line", term.MouseWheelDown, 0, 1, 0, true},
		{"up in a book of one line", term.MouseWheelUp, 0, 1, 0, true},
		{"down in a book shorter than a step", term.MouseWheelDown, 0, 2, 1, true},
		{"down without a book", term.MouseWheelDown, 0, 0, 0, true},
		{"up without a book", term.MouseWheelUp, 0, 0, 0, true},
		{"left button", term.MouseLeft, 10, 100, 10, false},
		{"middle button", term.MouseMiddle, 10, 100, 10, false},
		{"right button", term.MouseRight, 10, 100, 10, false},
		{"release", term.MouseRelease, 10, 100, 10, false},
		{"a key that is not of the mouse", term.KeyArrowDown, 10, 100, 10, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, isWheel := WheelTarget(tt.key, tt.topLine, tt.total)
			if got != tt.want || isWheel != tt.wantWheel {
				t.Errorf("WheelTarget(%v, %d, %d) = %d, %v, want %d, %v",
					tt.key, tt.topLine, tt.total, got, isWheel, tt.want, tt.wantWheel)
			}
		})
	}
}

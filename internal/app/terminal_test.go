package app

import (
	"errors"
	"fmt"
	"testing"
)

func TestTerminalTooSmall(t *testing.T) {
	tests := []struct {
		width, height int
		want          bool
	}{
		{MinTerminalWidth, MinTerminalHeight, false},
		{80, 24, false},
		{300, 80, false},
		{MinTerminalWidth - 1, MinTerminalHeight, true},
		{MinTerminalWidth, MinTerminalHeight - 1, true},
		{MinTerminalWidth - 1, 80, true},
		{300, MinTerminalHeight - 1, true},
		{1, 1, true},
		{0, 0, true},
	}
	for _, tt := range tests {
		if got := TerminalTooSmall(tt.width, tt.height); got != tt.want {
			t.Errorf("TerminalTooSmall(%d, %d) = %v, want %v", tt.width, tt.height, got, tt.want)
		}
	}
}

func TestTooSmallMessage(t *testing.T) {
	got := TooSmallMessage(26, 16)
	want := "Terminal too small: 26x16. Needs 27x17 or more. Ctrl+Q twice quits."
	if got != want {
		t.Errorf("TooSmallMessage(26, 16) = %q, want %q", got, want)
	}
}

// What a display returns when it cannot start is this error with the reason
// after it, on one line: main prints it as it is.
func TestErrNoTerminal(t *testing.T) {
	err := fmt.Errorf("%w: %s", ErrNoTerminal, "no terminal to draw on")
	if !errors.Is(err, ErrNoTerminal) {
		t.Errorf("%v is not ErrNoTerminal", err)
	}
	if got, want := err.Error(), "cannot start the terminal UI: no terminal to draw on"; got != want {
		t.Errorf("message = %q, want %q", got, want)
	}
}

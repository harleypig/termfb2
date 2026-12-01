package tui

import (
	"errors"
	"testing"
)

// Closing the terminal must not end the program, whatever the terminal
// library does: clui.DeinitLibrary did, in a Windows console of fewer than 4
// columns or rows, with "panic: The parameter is incorrect.".
func TestCloseUISurvivesAPanicOfTheTerminalLibrary(t *testing.T) {
	old := termClose
	t.Cleanup(func() { termClose = old })

	calls := 0
	termClose = func() {
		calls++
		panic(errors.New("The parameter is incorrect."))
	}

	if closeTerminal() {
		t.Error("closeTerminal() = true after a panic")
	}
	closeUI() // must return
	if calls != 2 {
		t.Errorf("the terminal library was closed %d times, want once by each call", calls)
	}

	termClose = func() { calls++ }
	if !closeTerminal() {
		t.Error("closeTerminal() = false although closing went through")
	}
}

// Only a failure to close the terminal is caught. If the program itself
// crashed, closeUI runs on the way out, as the deferred call of Run, and the
// crash must still be reported after the terminal was closed.
func TestCloseUILeavesAPanicOfTheProgramAlone(t *testing.T) {
	old := termClose
	t.Cleanup(func() { termClose = old })

	closed := false
	termClose = func() { closed = true }

	var crash any
	func() {
		defer func() { crash = recover() }()
		defer closeUI()
		panic("the program crashed")
	}()

	if crash != "the program crashed" {
		t.Errorf("after closeUI the panic is %v, want the one of the program", crash)
	}
	if !closed {
		t.Error("the terminal was not closed")
	}
}

func TestAreaToKeep(t *testing.T) {
	// a pseudo-console, and a console while the UI runs: the buffer is as
	// large as the window
	pty := func(width, height int) consoleArea {
		return consoleArea{bufferWidth: width, bufferHeight: height, width: width, height: height}
	}
	// a console window of 120x30 on a buffer of 9001 lines
	window := consoleArea{bufferWidth: 120, bufferHeight: 9001, width: 120, height: 30}

	tests := []struct {
		name                  string
		before, started, last consoleArea
		want                  consoleArea
		resized               bool
	}{
		{
			name:   "nothing changed: what the library puts back is right",
			before: pty(80, 24), started: pty(80, 24), last: pty(80, 24),
			want: pty(80, 24),
		},
		{
			name:   "the terminal was enlarged (issue #86)",
			before: pty(40, 18), started: pty(40, 18), last: pty(80, 24),
			want: pty(80, 24), resized: true,
		},
		{
			name:   "the terminal was made smaller",
			before: pty(80, 24), started: pty(80, 24), last: pty(40, 18),
			want: pty(40, 18), resized: true,
		},
		{
			name:   "only the width changed",
			before: pty(80, 24), started: pty(80, 24), last: pty(100, 24),
			want: pty(100, 24), resized: true,
		},
		{
			// The library does not go below a smallest size of its own; a
			// console that is smaller is not told another size for that.
			name:   "a console below the smallest size of the library",
			before: pty(2, 2), started: pty(2, 3), last: pty(2, 3),
			want: pty(2, 2),
		},
		{
			name:   "a console below the smallest size that was enlarged",
			before: pty(2, 2), started: pty(2, 3), last: pty(80, 24),
			want: pty(80, 24), resized: true,
		},
		{
			name:   "a console window that was not resized keeps its lines",
			before: window, started: pty(120, 30), last: pty(120, 30),
			want: window,
		},
		{
			name:   "a console window that was enlarged",
			before: window, started: pty(120, 30), last: pty(150, 40),
			want:    consoleArea{bufferWidth: 150, bufferHeight: 9001, width: 150, height: 40},
			resized: true,
		},
		{
			name:   "a console window that was made smaller",
			before: window, started: pty(120, 30), last: pty(100, 20),
			want:    consoleArea{bufferWidth: 100, bufferHeight: 9001, width: 100, height: 20},
			resized: true,
		},
		{
			name:    "a window that became higher than its buffer",
			before:  consoleArea{bufferWidth: 120, bufferHeight: 40, width: 120, height: 30},
			started: pty(120, 30), last: pty(120, 60),
			want:    consoleArea{bufferWidth: 120, bufferHeight: 60, width: 120, height: 60},
			resized: true,
		},
		{
			name:    "a buffer wider than the window stays as wide",
			before:  consoleArea{bufferWidth: 200, bufferHeight: 9001, width: 120, height: 30},
			started: pty(120, 30), last: pty(100, 30),
			want:    consoleArea{bufferWidth: 200, bufferHeight: 9001, width: 100, height: 30},
			resized: true,
		},
		{
			name:    "a buffer wider than the window is widened for a wider window",
			before:  consoleArea{bufferWidth: 130, bufferHeight: 9001, width: 120, height: 30},
			started: pty(120, 30), last: pty(150, 30),
			want:    consoleArea{bufferWidth: 150, bufferHeight: 9001, width: 150, height: 30},
			resized: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, resized := areaToKeep(tt.before, tt.started, tt.last)
			if got != tt.want || resized != tt.resized {
				t.Errorf("areaToKeep() = %+v, %v\nwant %+v, %v", got, resized, tt.want, tt.resized)
			}
			// a window is never larger than its buffer
			if got.width > got.bufferWidth || got.height > got.bufferHeight {
				t.Errorf("the window of %+v is larger than its buffer", got)
			}
		})
	}
}

package tui

import (
	"runtime"
	"strings"
	"testing"

	"github.com/hinshun/vt10x"
)

// newlineMode is the sequence that makes a terminal take a line feed for a
// new line (LNM).
const newlineMode = "\x1b[20h"

// lastScreen returns the rows of the alternate screen as a terminal of
// cols x rows cells showed them just before the program left it: what was
// written to the terminal, played into a model of one (vt10x). ok is false
// if the alternate screen was not left.
//
// Text that a frame draws is not to be looked for in what was written. The
// renderer of Bubble Tea writes only the cells that changed since the frame
// before, so a title such as "[19%] [24/121] ..." that follows
// "[0%] [1/121] ..." is written without its first "[". Which frames are
// drawn depends on how fast the keys are taken, so what is written in one
// piece is a matter of timing. The screen the cells add up to is not.
//
// Outside Windows the model takes a line feed for a new line, as the
// terminal driver makes it: Bubble Tea counts on that there when it does not
// read from a terminal (as in the tests), and then moves down with "\n" to
// the start of the next line. On Windows it counts on a line feed that only
// moves down, and so does the model.
//
// vt10x knows the sequences that Bubble Tea writes for the terminal
// withTerminal says it is, but not all it writes for every terminal (not
// REP, for one).
func lastScreen(written string, cols, rows int) (screen []string, ok bool) {
	left := strings.LastIndex(written, leaveUI)
	if left < 0 {
		return nil, false
	}
	shown := written[:left]
	if runtime.GOOS != "windows" {
		shown = newlineMode + shown
	}

	model := vt10x.New(vt10x.WithSize(cols, rows))
	// a write to the model takes everything and fails never
	_, _ = model.Write([]byte(shown))
	return strings.Split(strings.TrimSuffix(model.String(), "\n"), "\n"), true
}

// The model puts together a screen from what the renderer writes: the cells
// that changed, wherever they are, a line of the alternate screen that is
// written over, and none of what comes after the alternate screen is left.
func TestLastScreen(t *testing.T) {
	tests := []struct {
		name    string
		written string
		want    []string
	}{
		{
			name:    "one frame",
			written: enterUI + "\x1b[H\x1b[2Jone\r\ntwo" + leaveUI,
			want:    []string{"one ", "two ", "    "},
		},
		{
			// the first "[" is not written again: it did not change
			name:    "only the cells that changed",
			written: enterUI + "\x1b[H\x1b[2J[0%] [1/9]\x1b[1;2H19%] [24/9]" + leaveUI,
			want:    []string{"[19%] [24/9]", "            "},
		},
		{
			name:    "a line erased and written again",
			written: enterUI + "\x1b[H\x1b[2Jabcdef\r\nghijkl\x1b[1;1H\x1b[2Kxy" + leaveUI,
			want:    []string{"xy    ", "ghijkl"},
		},
		{
			// "\n" in the middle of a line: outside Windows, what the
			// terminal driver makes of it is the start of the next line.
			// "cd" does not end in the last column: a character written
			// there makes the next one go to a new line, on Windows too.
			name:    "a line feed",
			written: enterUI + "\x1b[H\x1b[2Jab\x1b[1;5Hcd\nef" + leaveUI,
			want:    lineFeed([]string{"ab  cd  ", "ef      "}, []string{"ab  cd  ", "      ef"}),
		},
		{
			name:    "what follows the alternate screen",
			written: enterUI + "\x1b[H\x1b[2Jshown" + leaveUI + "after",
			want:    []string{"shown", "     "},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := lastScreen(tt.written, len(tt.want[0]), len(tt.want))
			if !ok {
				t.Fatal("the alternate screen was not left, it says")
			}
			if strings.Join(got, "\n") != strings.Join(tt.want, "\n") {
				t.Errorf("screen:\n%q\nwant:\n%q", got, tt.want)
			}
		})
	}

	if _, ok := lastScreen(enterUI+"\x1b[H\x1b[2Jshown", 5, 1); ok {
		t.Error("the alternate screen was left, it says, although it was not")
	}
}

// lineFeed returns newLine, the screen after a line feed that is a new line,
// or, on Windows, down, the screen after a line feed that only moves down.
func lineFeed(newLine, down []string) []string {
	if runtime.GOOS == "windows" {
		return down
	}
	return newLine
}

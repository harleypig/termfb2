package tui

import (
	"testing"

	ui "github.com/VladimirMarkelov/clui"
)

// The reader widget keeps its lines and top line without a terminal, so the
// order of the calls in setReaderPosition can be tested. A widget is left at
// some line of a book and then given another book.
func TestSetReaderPosition(t *testing.T) {
	tests := []struct {
		name string
		// the book that is open and the line it is left at; 0 lines for a
		// reader that has not shown a book yet
		oldLines, oldTop int
		// the book to show and the line to show it from
		lines, position int
	}{
		{"first book", 0, 0, 200, 0},
		{"first book from the middle", 0, 0, 200, 120},
		{"first book from the last line", 0, 0, 200, 199},
		{"longer book", 100, 40, 300, 250},
		{"shorter book", 300, 250, 100, 40},
		{"shorter book than the line the old one is left at", 300, 250, 100, 99},
		{"same length", 200, 50, 200, 50},
		{"same length, another line", 200, 50, 200, 0},
		// clui: SetLineCount(n) does nothing if the top line is n
		{"as many lines as the line the old book is left at", 500, 200, 200, 10},
		{"as many lines as the line the old book is left at, from the beginning", 500, 200, 200, 0},
		{"as many lines as the line the old book is left at, from the last line", 500, 200, 200, 199},
		{"old book left at its last line", 201, 200, 200, 30},
		{"book of one line", 500, 1, 1, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reader := ui.CreateTextReader(nil, minWidth, minHeight, 1)
			if tt.oldLines > 0 {
				reader.SetLineCount(tt.oldLines)
				reader.SetTopLine(tt.oldTop)
				if reader.LineCount() != tt.oldLines || reader.TopLine() != tt.oldTop {
					t.Fatalf("setup: reader at %d of %d, want %d of %d",
						reader.TopLine(), reader.LineCount(), tt.oldTop, tt.oldLines)
				}
			}

			// what the callback reported last is what the title would show
			// if it were left to the callback
			lastTop, lastTotal := -1, -1
			reader.OnPositionChanged(func(topLine, totalLines int) {
				lastTop, lastTotal = topLine, totalLines
			})

			setReaderPosition(reader, tt.lines, tt.position)

			if reader.LineCount() != tt.lines || reader.TopLine() != tt.position {
				t.Errorf("reader at %d of %d, want %d of %d",
					reader.TopLine(), reader.LineCount(), tt.position, tt.lines)
			}
			if lastTop != tt.position || lastTotal != tt.lines {
				t.Errorf("last reported position = %d of %d, want %d of %d",
					lastTop, lastTotal, tt.position, tt.lines)
			}
		})
	}
}

// Pins the clui v1.2.1 behaviour that setReaderPosition works around. If
// this fails after a clui update, the workaround may not be needed anymore.
func TestReaderSetLineCountQuirk(t *testing.T) {
	reader := ui.CreateTextReader(nil, minWidth, minHeight, 1)
	reader.SetLineCount(500)
	reader.SetTopLine(200)

	reader.SetLineCount(200)

	if reader.LineCount() != 500 {
		t.Errorf("line count = %d, want 500: clui no longer ignores SetLineCount(n) at top line n",
			reader.LineCount())
	}
}

package tui

import (
	"slices"
	"strings"
	"testing"

	ui "github.com/VladimirMarkelov/clui"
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

// The smallest terminal is the smallest library dialog: a window with a
// frame around a table of the smallest size and the line under it. If clui
// computes another size for that window, the constants do not fit anymore.
func TestMinTerminalSizeIsTheSmallestLibraryDialog(t *testing.T) {
	window := ui.CreateWindow(0, 0, 12, 7, "")
	window.SetPack(ui.Vertical)
	ui.CreateTableView(window, minWidth, minHeight, 1)
	ui.CreateLabel(window, 1, 1, "", ui.Fixed)

	if w, h := window.MinimalSize(); w != MinTerminalWidth || h != MinTerminalHeight {
		t.Errorf("the smallest library dialog is %dx%d, want %dx%d", w, h, MinTerminalWidth, MinTerminalHeight)
	}

	reader := ui.CreateWindow(0, 0, 12, 7, "")
	reader.SetPack(ui.Vertical)
	ui.CreateTextReader(reader, minWidth, minHeight, 1)
	if w, h := reader.MinimalSize(); w > MinTerminalWidth || h > MinTerminalHeight {
		t.Errorf("the smallest reader is %dx%d, larger than the smallest terminal %dx%d", w, h, MinTerminalWidth, MinTerminalHeight)
	}
}

func TestTooSmallMessage(t *testing.T) {
	got := TooSmallMessage(26, 16)
	want := "Terminal too small: 26x16. Needs 27x17 or more. Ctrl+Q twice quits."
	if got != want {
		t.Errorf("TooSmallMessage(26, 16) = %q, want %q", got, want)
	}
}

func TestWrapWords(t *testing.T) {
	const text = "Terminal too small: 10x5. Needs 27x17 or more. Ctrl+Q twice quits."
	tests := []struct {
		name          string
		width, height int
		want          []string
	}{
		{"one line", 80, 24, []string{text}},
		{"just fits", len(text), 1, []string{text}},
		{"wrapped", 26, 16, []string{"Terminal too small: 10x5.", "Needs 27x17 or more.", "Ctrl+Q twice quits."}},
		{"more lines than rows", 10, 5, []string{"Terminal", "too small:", "10x5.", "Needs", "27x17 or"}},
		{"words longer than a line", 5, 4, []string{"Termi", "nal", "too", "small"}},
		{"two cells", 2, 2, []string{"Te", "rm"}},
		{"one cell", 1, 1, []string{"T"}},
		{"no width", 0, 5, nil},
		{"no height", 5, 0, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := wrapWords(text, tt.width, tt.height)
			if !slices.Equal(got, tt.want) {
				t.Errorf("wrapWords(%d, %d) = %q, want %q", tt.width, tt.height, got, tt.want)
			}
		})
	}

	// Whatever the size: never more or longer lines than fit, and nothing
	// but the text in them.
	for width := 1; width <= len(text)+1; width++ {
		for height := 1; height <= 8; height++ {
			lines := wrapWords(text, width, height)
			if len(lines) > height {
				t.Fatalf("%dx%d: %d lines", width, height, len(lines))
			}
			for _, line := range lines {
				if len(line) > width || line != strings.TrimSpace(line) {
					t.Fatalf("%dx%d: line %q", width, height, line)
				}
			}
			joined := strings.ReplaceAll(strings.Join(lines, ""), " ", "")
			if joined == "" || !strings.HasPrefix(strings.ReplaceAll(text, " ", ""), joined) {
				t.Fatalf("%dx%d: lines %q are not the beginning of the text", width, height, lines)
			}
		}
	}
}

package tui

import (
	"slices"
	"strings"
	"testing"
)

// Where the settings screen (issue #168) meets boxes (issue #172): the row
// of readerBoxes switches the boxes of the reader behind the screen at
// once, and Drop gives the reader back the boxes it had.
//
// Goes red if the row is missing, if a change of readerBoxes is not shown
// behind the screen (the frames stay, or do not come back), or if Drop
// leaves the reader with or without boxes otherwise than before.
func TestSettingsBoxesShownAndDropped(t *testing.T) {
	for _, tt := range []struct {
		name, conf string
		frames     bool
	}{
		{"on, switched off", "", true},
		{"off, switched on", "readerBoxes = 0\n", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := openBoxBook(t, bookOptions{conf: tt.conf}, noteBook()...)
			before := s.screen()
			if got := hasFrame(s); got != tt.frames {
				t.Fatalf("frames at the start: %v, want %v", got, tt.frames)
			}

			s.press("s")
			s.selectSetting("readerBoxes", "")
			s.press("Right")
			if got := hasFrame(s); got == tt.frames {
				t.Errorf("after the change the reader behind has frames %v, want %v", got, !tt.frames)
			}

			s.press("Escape", "Left", "Enter")
			if s.display.settingsOpen {
				t.Fatal("the screen is still open after Drop")
			}
			if after := s.screen(); !slices.Equal(after, before) {
				t.Errorf("the reader is not back:\n%s\nwant\n%s", strings.Join(after, "\n"), strings.Join(before, "\n"))
			}
		})
	}
}

// hasFrame tells whether the reader, drawn without the settings screen over
// it, shows the top line of a box.
func hasFrame(s *shown) bool {
	c := s.drawn()
	for y := range s.display.height {
		for x := range s.display.width {
			if cell := c.at(x, y); cell != nil && cell.text == boxTopLeft {
				return true
			}
		}
	}
	return false
}

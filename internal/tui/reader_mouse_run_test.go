package tui

import (
	"strings"
	"testing"
)

// The terminal's alternate scroll (mode 1007) through Run, as a terminal
// sees it (issue #147): the reader that leaves the mouse to the terminal
// asks whether the mode is on, switches it on only if the terminal says
// it is off, and switches it off again once the program has ended.
//
// TestReaderMouseSelectsAsksForAlternateScroll checks the display's own
// half with messages made by hand. These go through Bubble Tea: the
// terminal's answer is bytes on the input, so they also go red if Bubble
// Tea stops reading that answer, and they are the only tests that reach
// the reset in show.

// What the program writes about mode 1007, and what a terminal answers
// (DECRQM and DECRPM; 2 is "reset", 1 is "set").
const (
	askAltScroll    = "\x1b[?1007$p"
	setAltScroll    = "\x1b[?1007h"
	resetAltScroll  = "\x1b[?1007l"
	altScrollIsOff  = "\x1b[?1007;2$y"
	altScrollIsOn   = "\x1b[?1007;1$y"
	readerMouseKeys = "jjj\x11\x11"
)

// runWithAnswer runs the long book with the configuration conf, in a
// terminal that sends answer and then three lines down and Ctrl+Q twice,
// and returns what Run wrote.
func runWithAnswer(t *testing.T, conf, answer string) string {
	t.Helper()
	c, session, book := newSession(t, bookOptions{conf: conf})
	screen := withTerminal(t, answer+readerMouseKeys, 80, 24)
	if err := Run(c, session, book); err != nil {
		t.Fatalf("Run: %v", err)
	}
	return screen.String()
}

// A terminal that has the mode off gets it back off: the reset is written
// after the alternate screen is left, and after a set if one was written.
// Goes red if show stops writing the reset, or writes it while the UI is
// still up.
//
// Whether the set itself reaches the output before the program ends is
// not asserted here: the set is a command Bubble Tea runs on a goroutine
// of its own, and the two Ctrl+Q of the same input can end the program
// first. The display's half of it is checked by
// TestReaderMouseSelectsAsksForAlternateScroll.
func TestRunReaderMouseSelectsGivesAlternateScrollBack(t *testing.T) {
	written := runWithAnswer(t, selectConf, altScrollIsOff)

	if !strings.Contains(written, askAltScroll) {
		t.Fatalf("the program did not ask for mode 1007: %q", written)
	}
	reset := strings.LastIndex(written, resetAltScroll)
	if reset < 0 {
		t.Fatalf("mode 1007 was not switched off at the end: %q", written)
	}
	if left := strings.LastIndex(written, leaveUI); left < 0 || reset < left {
		t.Errorf("mode 1007 was switched off before the alternate screen was left (reset at %d, left at %d)", reset, left)
	}
	if set := strings.LastIndex(written, setAltScroll); set > reset {
		t.Errorf("mode 1007 was switched on after it was switched off (set at %d, reset at %d)", set, reset)
	}
	// the reader is shown the whole time, so the mouse is never asked for
	if strings.Contains(written, mouseOn) {
		t.Errorf("the reader that leaves the mouse asked for it (%q)", mouseOn)
	}
}

// A terminal that has the mode on already, or a reader that takes the
// mouse, is left as it is: nothing switches mode 1007 on or off. Goes red
// if the answer is not looked at (the mode is set and reset whatever the
// terminal says), or if the reader that takes the mouse asks at all.
func TestRunReaderMouseLeavesAlternateScrollAsItIs(t *testing.T) {
	for _, tt := range []struct {
		name, conf, answer string
		asks               bool
	}{
		{"select, the mode on", selectConf, altScrollIsOn, true},
		{"select, no answer", selectConf, "", true},
		{"the default, the mode off", "", altScrollIsOff, false},
		{"page, the mode off", "readerMouse = page\n", altScrollIsOff, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			written := runWithAnswer(t, tt.conf, tt.answer)

			if asked := strings.Contains(written, askAltScroll); asked != tt.asks {
				t.Errorf("asked for mode 1007: %v, want %v", asked, tt.asks)
			}
			for _, mode := range []string{setAltScroll, resetAltScroll} {
				if strings.Contains(written, mode) {
					t.Errorf("%q was written to the terminal", mode)
				}
			}
			// the reader that takes the mouse asks for it as before
			if !tt.asks && !strings.Contains(written, mouseOn) {
				t.Errorf("the reader that takes the mouse did not ask for it (%q)", mouseOn)
			}
		})
	}
}

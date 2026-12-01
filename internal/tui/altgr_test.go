package tui

import (
	"fmt"
	"testing"
)

// Keys as the Windows console reports them: Win32 input mode, a sequence for
// every key that goes down or up, with the virtual key, the character it
// types and the modifiers held (the control key state). The UI library turns
// the keys of the console into this form when it reads them without VT
// input, and a terminal that was asked for this mode (CSI ?9001h) sends it.
const (
	// the control key state
	rightAlt    = 0x0001
	leftAlt     = 0x0002
	leftCtrl    = 0x0008
	numLock     = 0x0020
	enhancedKey = 0x0100
	altGr       = leftCtrl | rightAlt

	// the virtual keys
	vkControl = 0x11
	vkMenu    = 0x12
)

// win32Key returns what the console reports for a key that goes down (or up)
// with the modifiers in state, and types char.
func win32Key(vk int, char rune, down bool, state int) string {
	kd := 0
	if down {
		kd = 1
	}
	return fmt.Sprintf("\x1b[%d;0;%d;%d;%d;1_", vk, char, kd, state)
}

// win32AltGr returns all that the console reports when a character is typed
// with AltGr: AltGr down, which comes as left Ctrl and then right Alt, the
// key down and up, and AltGr up again.
func win32AltGr(vk int, char rune) string {
	return win32Key(vkControl, 0, true, leftCtrl) +
		win32Key(vkMenu, 0, true, altGr|enhancedKey) +
		win32Key(vk, char, true, altGr) +
		win32Key(vk, char, false, altGr) +
		win32Key(vkMenu, 0, false, leftCtrl|enhancedKey) +
		win32Key(vkControl, 0, false, 0)
}

// A character typed with AltGr goes into the filter of the library, as any
// character typed there does. The keys are read by the decoder of the UI
// library, from what the Windows console reports. Alt with a key is still
// Escape and the key (issue #116).
func TestLibraryAltGr(t *testing.T) {
	for _, tt := range []struct {
		name  string
		input string
		// open is whether the library is still open after the input, and
		// title the title of the library or of the reader then.
		open  bool
		title string
	}{
		// German layout: AltGr+Q is @, AltGr+7 is {, AltGr+E is €.
		{"@ on a German layout, the key alone", win32Key('Q', '@', true, altGr), true, "Book list [x@]"},
		{"@ on a German layout", win32AltGr('Q', '@'), true, "Book list [x@]"},
		{"{ on a German layout", win32AltGr('7', '{'), true, "Book list [x{]"},
		{"euro sign on a German layout", win32AltGr('E', '€'), true, "Book list [x€]"},
		// Polish layout: AltGr+A is ą.
		{"a with ogonek on a Polish layout", win32AltGr('A', 'ą'), true, "Book list [xą]"},
		{"with Num Lock on", win32Key('Q', '@', true, altGr|numLock), true, "Book list [x@]"},
		// AltGr pressed and let go without a key types nothing.
		{"AltGr alone", win32Key(vkControl, 0, true, leftCtrl) + win32Key(vkMenu, 0, true, altGr|enhancedKey) +
			win32Key(vkMenu, 0, false, leftCtrl|enhancedKey) + win32Key(vkControl, 0, false, 0), true, "Book list [x]"},

		// Alt with a key, which types nothing on the console, is still
		// Escape and the key: the library closes, and j moves the text of
		// the reader one line down.
		{"Alt+J on the console", win32Key('J', 'j', true, leftAlt), false, "[52%] [33/63] I.Asimov - Foundation"},
		// as a terminal sends Alt with a key
		{"Escape and j in one piece", "\x1bj", false, "[52%] [33/63] I.Asimov - Foundation"},
		// Ctrl and Alt with a key that types nothing is no AltGr either:
		// the library closes, and Ctrl+A does nothing in the reader.
		{"Escape and Ctrl+A in one piece", "\x1b\x01", false, "[50%] [32/63] I.Asimov - Foundation"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := openLibrary(t, standardLibrary())
			s.typeText("x")

			s.send(typed(t, tt.input)...)

			if s.display.libraryOpen != tt.open {
				t.Errorf("the library is open: %v, want %v", s.display.libraryOpen, tt.open)
			}
			if got := s.title(); got != tt.title {
				t.Errorf("the title is %q, want %q", got, tt.title)
			}
		})
	}
}

// A character typed with AltGr while the question about a book is asked
// leaves the question open: it is no Escape. Alt with a key still cancels
// it (issue #116).
func TestQuestionAltGr(t *testing.T) {
	for _, tt := range []struct {
		name   string
		input  string
		asking bool
	}{
		{"@ on a German layout", win32AltGr('Q', '@'), true},
		{"Alt+J on the console", win32Key('J', 'j', true, leftAlt), false},
		{"Escape and x in one piece", "\x1bx", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := askAbout(t, 80, 24)

			s.send(typed(t, tt.input)...)

			if s.display.asking != tt.asking {
				t.Errorf("the question is asked: %v, want %v", s.display.asking, tt.asking)
			}
		})
	}
}

// A character typed with AltGr in the reader moves nothing, and two of them
// do not end the program, although @ is AltGr with the key Q on a German
// layout, and Ctrl+Q twice ends it (issue #116).
func TestReaderAltGr(t *testing.T) {
	s := openBook(t, standardLibrary())
	if cmd := s.send(typed(t, win32AltGr('Q', '@')+win32AltGr('Q', '@'))...); quits(cmd) {
		t.Fatal("AltGr+Q twice ended the program")
	}
	if s.display.quitting {
		t.Error("AltGr+Q was taken for Ctrl+Q: the next Ctrl+Q would end the program")
	}
	if got, want := s.title(), standardReaderTitle; got != want {
		t.Errorf("the title is %q, want %q", got, want)
	}
}

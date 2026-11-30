//go:build terminal

package termtest

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// The library dialog and its confirmation as windows: the buttons and the
// commands the UI library has for every window (issue #65). The same for the
// reader is in reader_keys_test.go.

// The title bar of the library has no buttons of the UI library.
func TestLibraryTitleBarHasNoButtons(t *testing.T) {
	_, s := startStandardLibrary(t, Options{})

	want := "╔Book list []" + strings.Repeat("═", 80-2-len("Book list []")) + "╗"
	if got := s.Screen()[0]; got != want {
		t.Errorf("the title bar is\n%q, want\n%q", got, want)
	}
	s.Press("Escape")
	s.WaitTitle(libraryFoundationTitle)
	s.LibraryQuit()
}

// The library always fills the terminal: clicks where the buttons of the UI
// library were, its keys for resizing (Ctrl+S and arrows) and moving (Ctrl+P
// and arrows) and dragging the frame change nothing. The arrow keys after
// Ctrl+S and Ctrl+P move the selection as they always do.
func TestLibraryWindowCannotBeResizedOrMoved(t *testing.T) {
	_, s := startStandardLibrary(t, Options{})
	s.Press("Down")
	s.WaitLibraryStatus("Bronte, Charlotte")

	commands := []struct {
		name string
		do   func()
		// the bottom line afterwards: the text of the selected cell
		status string
	}{
		{"click where the maximize button was", func() { readerMouse(s, 0, 4, 1) }, "Bronte, Charlotte"},
		{"click where the bottom button was", func() { readerMouse(s, 0, 3, 1) }, "Bronte, Charlotte"},
		{"click where the close button was", func() { readerMouse(s, 0, 79, 1) }, "Bronte, Charlotte"},
		{"Ctrl+S Right", func() { s.Press("C-s", "Right", "Escape") }, "Villette"},
		{"Ctrl+S Down Down", func() { s.Press("C-s", "Down", "Down", "Escape") }, "Anna Karenina"},
		{"Ctrl+P Left", func() { s.Press("C-p", "Left", "Escape") }, "Tolstoy, Leo"},
		{"Ctrl+P Up Up", func() { s.Press("C-p", "Up", "Up", "Escape") }, "Bronte, Charlotte"},
		{"drag the title", func() { readerMouseDrag(s, [][2]int{{40, 1}, {45, 1}, {50, 1}}) }, "Bronte, Charlotte"},
		{"drag the left border", func() { readerMouseDrag(s, [][2]int{{1, 10}, {1, 12}, {1, 14}}) }, "Bronte, Charlotte"},
		{"drag the bottom border", func() { readerMouseDrag(s, [][2]int{{40, 24}, {30, 24}}) }, "Bronte, Charlotte"},
		{"drag the bottom right corner", func() { readerMouseDrag(s, [][2]int{{80, 24}, {79, 24}}) }, "Bronte, Charlotte"},
	}
	for _, command := range commands {
		t.Logf("%s", command.name)
		command.do()
		// The keys are handled in order: when the selection has moved
		// there and back, the command before has been handled.
		s.Press("Right")
		s.WaitLibrary("the selection one cell to the right", func(v libraryView) bool {
			return v.Status != command.status
		})
		s.Press("Left")
		v := s.WaitLibraryStatus(command.status)
		if v.Titles() != libraryStandardOrder {
			t.Errorf("the list is %q, want %q", v.Titles(), libraryStandardOrder)
		}
		checkFrame(t, s.Screen(), 80, 24)
	}

	s.Press("Escape")
	s.WaitTitle(libraryFoundationTitle)
	s.LibraryQuit()
}

// A click on the frame of the library or on its bottom line does not take
// the keyboard from the table: the next arrow key moves the selection, and
// Delete asks. (The UI library takes the focus from a control when a place
// without a control that takes keys is clicked; an arrow key then only
// brought the focus back, and Delete did nothing.)
func TestLibraryClickOutsideTheTableKeepsTheKeyboard(t *testing.T) {
	places := []struct {
		name     string
		col, row int
	}{
		{"the title bar", 40, 1},
		{"the left border", 1, 10},
		{"the bottom border", 40, 24},
		{"the bottom line", 40, 23},
	}
	for _, place := range places {
		t.Run(place.name, func(t *testing.T) {
			lib, s := startStandardLibrary(t, Options{})
			s.Press("Down")
			s.WaitLibraryStatus("Bronte, Charlotte")

			readerMouse(s, 0, place.col, place.row)
			s.Press("Down")
			s.WaitLibraryStatus("Dickens, Charles")

			readerMouse(s, 0, place.col, place.row)
			libraryAskRemove(s, 1, "Bleak House")
			s.Press("Space")
			s.WaitGone("Remove book")
			s.WaitLibraryStatus("Dickens, Charles")
			if got := lib.RecordFiles(); got != libraryStandardFiles {
				t.Errorf("records = %q, want %q", got, libraryStandardFiles)
			}

			s.Press("Escape")
			s.WaitTitle(libraryFoundationTitle)
			s.LibraryQuit()
		})
	}
}

// Ctrl+W Ctrl+C, the key of the UI library that closes the window on top,
// closes the library as Escape does: the reader is back with the book it had.
func TestLibraryCtrlWCtrlCClosesTheDialog(t *testing.T) {
	lib, s := startStandardLibrary(t, Options{})
	s.Press("Down")
	s.WaitLibraryStatus("Bronte, Charlotte")

	s.Press("C-w", "C-c")
	s.WaitTitle(libraryFoundationTitle)
	s.Press("Down")
	s.WaitTitle("[33/63] I.Asimov - Foundation")

	// the library opens again, and there is one of it: Escape leads back to
	// the reader
	s.OpenLibrary()
	s.Press("Escape")
	s.WaitTitle("[33/63] I.Asimov - Foundation")
	s.LibraryQuit()
	if got := lib.RecordFiles(); got != libraryStandardFiles {
		t.Errorf("records = %q, want %q", got, libraryStandardFiles)
	}
}

// Ctrl+W Ctrl+H is the key of the UI library that sends the window on top
// behind the others. The library stays on top, also after the confirmation
// was shown and closed: it used to go behind the reader then, still open.
// (In a terminal Ctrl+H is Backspace, which the library takes as well: it
// removes the last character of the filter, and there is none here.)
func TestLibraryCtrlWCtrlHKeepsTheDialogOnTop(t *testing.T) {
	_, s := startStandardLibrary(t, Options{})
	s.Press("Down")
	s.WaitLibraryStatus("Bronte, Charlotte")

	stillOnTop := func(when string) {
		t.Helper()
		t.Logf("%s", when)
		s.Press("C-w", "C-h", "Escape")
		s.Press("Right")
		s.WaitLibraryStatus("Villette")
		s.Press("Left")
		v := s.WaitLibraryStatus("Bronte, Charlotte")
		if v.Title != "Book list []" || v.Titles() != libraryStandardOrder {
			t.Errorf("%s: the library shows %q %q", when, v.Title, v.Titles())
		}
	}
	stillOnTop("a library that was just opened")

	libraryAskRemove(s, 1, "Villette")
	// with the confirmation on top the command does nothing either
	s.Press("C-w", "C-h", "Escape")
	s.Press("Space")
	s.WaitGone("Remove book")
	s.WaitLibraryStatus("Bronte, Charlotte")
	stillOnTop("after Cancel in the confirmation")

	// One Escape closes the library, and nothing is left behind it.
	s.Press("Escape")
	s.WaitTitle(libraryFoundationTitle)
	s.Press("Down")
	s.WaitTitle("[33/63] I.Asimov - Foundation")
	s.LibraryQuit()
}

// The confirmation has the close button of the UI library and no others. A
// click on it closes the confirmation and removes nothing.
func TestLibraryConfirmationCloseButton(t *testing.T) {
	lib, s := startStandardLibrary(t, Options{})
	s.Press("Down")
	s.WaitLibraryStatus("Bronte, Charlotte")
	libraryAskRemove(s, 1, "Villette")

	// the title bar of the confirmation, somewhere on the screen
	col, row := 0, 0
	for i, line := range s.Screen() {
		at := strings.Index(line, "╔Remove book")
		if at < 0 {
			continue
		}
		// the close button takes the place of the right corner
		bar := line[at:]
		button := strings.Index(bar, "[■]")
		if button < 0 {
			t.Fatalf("the title bar of the confirmation has no close button: %q", line)
		}
		bar = bar[:button+len("[■]")]
		if !strings.HasPrefix(bar, "╔Remove book═") || strings.ContainsAny(bar, "_^") {
			t.Errorf("the title bar of the confirmation is %q, want the title and only the close button", bar)
		}
		col, row = utf8.RuneCountInString(line[:at+button])+2, i+1
	}
	if row == 0 {
		t.Fatalf("no title bar with a close button in the confirmation:\n%s", strings.Join(s.Screen(), "\n"))
	}

	readerMouse(s, 0, col, row)
	s.WaitGone("Remove book")
	s.WaitLibraryStatus("Bronte, Charlotte")
	if got := lib.RecordFiles(); got != libraryStandardFiles {
		t.Errorf("records = %q, want %q", got, libraryStandardFiles)
	}

	// the library has the keyboard again
	s.Press("Right")
	s.WaitLibraryStatus("Villette")
	s.Press("Escape")
	s.WaitTitle(libraryFoundationTitle)
	s.LibraryQuit()
}

//go:build terminal

package termtest

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// The library dialog and its confirmation as windows (issue #65). The UI
// library the program was first written with (clui) gave every window
// buttons in its title bar and commands of its own, to close, move, resize
// and reorder it. The windows of this program fill the terminal and stay
// where they are; these tests hold that. The same for the reader is in
// reader_keys_test.go.

// The title bar of the library has no buttons.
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

// The library always fills the terminal: clicks where the buttons of clui
// were, its keys for resizing (Ctrl+S and arrows) and moving (Ctrl+P and
// arrows) and dragging the frame change nothing. The arrow keys after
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
		// The four commands with keys move the selection round and back to
		// where it was, so the others expect the same without them.
		if strings.HasPrefix(command.name, "Ctrl+") {
			undecidedPart(t, command.name, noWindowCommands)
			continue
		}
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

// While the library is open the reader is not drawn. (Issue #78: the UI
// library the program had then drew every window again after each key, from
// the bottom one up, and sent each to the terminal on its own: the whole
// reader was on the screen for a moment after every key in the library, and
// then the library again.)
//
// The screen is looked at as often as the terminal allows while keys are
// pressed, and every look must find the library.
//
// The terminal of the Windows console hands back the screen only when the
// console host has stopped writing, so a look cannot find a reader that is
// there for a moment. There the bytes the console host writes for the
// terminal are read as well: the title of the reader must not be among them.
// (The console host does not write every state of the console. With keys
// that wait for each other, as here, the title was written in one run of ten;
// with keys that do not wait it was written a few times for every hundred.)
func TestLibraryKeysDoNotShowTheReader(t *testing.T) {
	_, s := startStandardLibrary(t, Options{})

	// what was written before the keys does not count; Screen waits for the
	// console host to finish it
	s.Screen()
	raw, hasRaw := s.term.(interface{ Raw() string })
	written := 0
	if hasRaw {
		written = len(raw.Raw())
	}

	type looks struct {
		all, other int
		// the first screen that was not the library
		first []string
		err   error
	}
	stop := make(chan struct{})
	done := make(chan looks, 1)
	go func() {
		var l looks
		defer func() { done <- l }()
		for {
			select {
			case <-stop:
				return
			default:
			}
			screen, err := s.term.Screen()
			if err != nil {
				l.err = err
				return
			}
			l.all++
			if lines := screenLines(screen); !libraryOnScreen(lines) {
				l.other++
				if l.first == nil {
					l.first = lines
				}
			}
			// a terminal that hands back the screen at once would keep a
			// processor busy with this
			time.Sleep(time.Millisecond)
		}
	}()

	// Keys that change the screen, and one that does not (F3). The keys are
	// handled in order, so when the selection is in the other row, the four
	// keys of a round have been handled. The next round waits for that: a
	// long row of keys does not arrive whole on the Windows console (see
	// Session.Press).
	const rounds = 30
	var v libraryView
	for i := 0; i < rounds; i++ {
		s.Press("Right", "Left", "F3", "Down")
		s.WaitLibraryStatus("Bronte, Charlotte")
		s.Press("Right", "Left", "F3", "Up")
		v = s.WaitLibraryStatus("Asimov, Isaac")
	}
	close(stop)
	l := <-done

	if l.err != nil {
		t.Fatalf("cannot read the screen: %v", l.err)
	}
	t.Logf("%d keys, %d looks at the screen, %d of them without the library", rounds*8, l.all, l.other)
	if l.all == 0 {
		t.Error("the screen was never looked at")
	}
	if l.other > 0 {
		t.Errorf("%d of %d looks at the screen did not find the library; the first:\n%s",
			l.other, l.all, strings.Join(l.first, "\n"))
	}

	if v.Titles() != libraryStandardOrder {
		t.Errorf("the list is %q, want %q", v.Titles(), libraryStandardOrder)
	}

	if hasRaw {
		s.Screen()
		sent := raw.Raw()[written:]
		const readerTitle = "I.Asimov - Foundation"
		n := strings.Count(sent, readerTitle)
		t.Logf("%d bytes written to the terminal, the title of the reader %d times", len(sent), n)
		if n > 0 {
			t.Errorf("the title of the reader was written to the terminal %d times while the library was open", n)
		}
	}

	s.Press("Escape")
	s.WaitTitle(libraryFoundationTitle)
	s.LibraryQuit()
}

// The reader, which is not drawn while the library is open, stays away
// while the terminal is too small and when it is large enough again, with
// the library alone and with the confirmation on top of it. It is back when
// the dialog closes, with the book that was opened from the dialog, and it
// has the keys.
func TestLibraryReaderIsBackAfterResizeAndConfirmation(t *testing.T) {
	lib, s := startStandardLibrary(t, Options{})
	s.Press("Down")
	s.WaitLibraryStatus("Bronte, Charlotte")
	withLibrary := s.Screen()

	s.Resize(26, 16)
	s.waitTooSmall(26, 16)
	s.Resize(80, 24)
	s.WaitLibraryScreen(withLibrary)

	libraryAskRemove(s, 1, "Villette")
	// The library and the confirmation are sent to the terminal one after
	// the other: the screen to compare with is one that has both.
	withQuestion := s.waitFor("the whole confirmation", func(screen []string) bool {
		_, ok := parseConfirmation(screen)
		return ok
	})
	if joined := strings.Join(withQuestion, "\n"); strings.Contains(joined, "I.Asimov") {
		t.Errorf("the reader is on the screen with the confirmation:\n%s", joined)
	}
	s.Resize(80, 10)
	s.waitTooSmall(80, 10)
	s.Resize(80, 24)
	s.WaitLibraryScreen(withQuestion)
	s.Press("Space")
	s.WaitGone("Remove book")
	s.WaitLibraryScreen(withLibrary)
	if got := lib.RecordFiles(); got != libraryStandardFiles {
		t.Errorf("records = %q, want %q", got, libraryStandardFiles)
	}

	// Enter opens the selected book: the reader shows it where it was left,
	// at its last line
	s.Press("Enter")
	screen := s.waitFrame("[100%] [63/63] C.Bronte - Villette", 80, 24)
	if got := strings.TrimSpace(textOf(screen)[0]); got != "Villette, paragraph 60." {
		t.Errorf("the first line of the reader is %q, want the last paragraph of Villette", got)
	}
	s.Press("Up")
	s.waitFrame("[62/63] C.Bronte - Villette", 80, 24)

	// too small and back with the reader alone, and the dialog once more
	s.Resize(26, 16)
	s.waitTooSmall(26, 16)
	s.Resize(80, 24)
	reader := s.waitFrame("[62/63] C.Bronte - Villette", 80, 24)
	s.OpenLibrary()
	s.Press("Escape")
	s.WaitLibraryScreen(reader)
	s.Press("Up")
	s.WaitTitle("[61/63] C.Bronte - Villette")

	s.LibraryQuit()
}

// libraryOnScreen tells whether the screen is the library dialog of the
// standard library with all its books and nothing else: no other window, in
// whole or in part.
func libraryOnScreen(screen []string) bool {
	v, ok := parseLibrary(screen)
	return ok && v.Title == "Book list []" && v.Titles() == libraryStandardOrder &&
		frameProblem(screen, 80, 24) == ""
}

// A click on the frame of the library or on its bottom line does not take
// the keyboard from the table: the next arrow key moves the selection, and
// Delete asks. (The UI library the program was first written with took the
// focus from a control when a place without a control that takes keys was
// clicked; an arrow key then only brought the focus back, and Delete did
// nothing.)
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

// Ctrl+W Ctrl+C, the key of clui that closed the window on top, closes the
// library as Escape does: the reader is back with the book it had.
func TestLibraryCtrlWCtrlCClosesTheDialog(t *testing.T) {
	undecided(t, "the test asserts that Ctrl+W Ctrl+C closes the library as Escape does; "+noWindowCommands+
		". The library stays open after the two keys, and Escape closes it")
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

// Ctrl+W Ctrl+H is the key of clui that sent the window on top behind the
// others. The library stays on top, also after the confirmation
// was shown and closed: it used to go behind the reader then, still open.
// (In a terminal Ctrl+H is Backspace, which the library takes as well: it
// removes the last character of the filter, and there is none here.)
func TestLibraryCtrlWCtrlHKeepsTheDialogOnTop(t *testing.T) {
	undecided(t, "the test asserts that Ctrl+W Ctrl+H does not send the library behind the reader, and takes the Ctrl+W back with Escape; "+
		noWindowCommands+". There is nothing a view could be sent behind")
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

// The confirmation has a close button at the end of its title bar and no
// other buttons there. A click on it closes the confirmation and removes
// nothing.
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

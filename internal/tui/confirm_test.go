package tui

import (
	"fmt"
	"strings"
	"testing"

	ui "github.com/VladimirMarkelov/clui"
	"github.com/harleypig/termfb2/internal/app"
)

// Tests for the size and the place of the delete confirmation (issue #83).
// clui lays a window out without a terminal; what is drawn is tested by the
// terminal tests.

// newTestConfirm builds the confirmation as createBookConfirm does, in a
// window that is not on a screen.
func newTestConfirm() *ControlList {
	controls := &ControlList{}
	buildBookConfirm(controls, ui.CreateWindow(offScreen, offScreen, 1, 1, "Remove book"))
	return controls
}

// checkConfirmPlaced reports an error if the widgets of the confirmation are
// not where app.RemoveBookConfirm puts them for this title and this terminal.
func checkConfirmPlaced(t *testing.T, controls *ControlList, title string, width, height int) {
	t.Helper()
	want := app.RemoveBookConfirm(title, width, height)
	lines := len(want.Lines)

	type rect struct{ x, y, w, h int }
	of := func(control ui.Control) rect {
		x, y := control.Pos()
		w, h := control.Size()
		return rect{x, y, w, h}
	}
	check := func(name string, control ui.Control, want rect) {
		t.Helper()
		if got := of(control); got != want {
			t.Errorf("%dx%d, title %q: %s is %dx%d at %d,%d, want %dx%d at %d,%d", width, height, title,
				name, got.w, got.h, got.x, got.y, want.w, want.h, want.x, want.y)
		}
	}

	check("the window", controls.askWindow, rect{want.X, want.Y, want.Width, want.Height})
	// the window is exactly as large as its widgets need: nothing is cut
	// and nothing is stretched
	if w, h := controls.askWindow.MinimalSize(); w != want.Width || h != want.Height {
		t.Errorf("%dx%d, title %q: the widgets need %dx%d, the window is %dx%d", width, height, title,
			w, h, want.Width, want.Height)
	}

	// The question: under the title bar and an empty row, right of the frame
	// and an empty column. The label has one more column than the question.
	check("the question", controls.askLabel, rect{want.X + 2, want.Y + 2, want.TextWidth + 1, lines})
	if got := controls.askLabel.Title(); got != strings.Join(want.Lines, "\n") {
		t.Errorf("%dx%d, title %q: the question is %q, want the lines %q", width, height, title, got, want.Lines)
	}

	// The buttons: under the question and an empty row, side by side, and
	// they end where the question ends. Their last row and their last column
	// are empty unless they are pressed.
	buttonsY := want.Y + 2 + lines + 1
	right := want.X + want.Width - 1 // the frame
	check("Remove", controls.askRemove, rect{right - 18, buttonsY, 9, 4})
	check("Cancel", controls.askCancel, rect{right - 9, buttonsY, 9, 4})
	if buttonsY+4 != want.Y+want.Height-1 {
		t.Errorf("%dx%d, title %q: the buttons end at row %d, the bottom border is row %d", width, height, title,
			buttonsY+4, want.Y+want.Height-1)
	}
}

// The window is laid out again and again, for other titles and other sizes
// of the terminal: larger and smaller than before, in any order.
func TestPlaceBookConfirm(t *testing.T) {
	long := strings.Repeat("The Extraordinarily Long Title of a Book. ", 5)
	steps := []struct {
		title         string
		width, height int
	}{
		{"Villette", 80, 24},
		{long, 80, 24},
		{"Villette", 80, 24},
		{"Villette", MinTerminalWidth, MinTerminalHeight},
		{long, MinTerminalWidth, MinTerminalHeight},
		{"", MinTerminalWidth, MinTerminalHeight},
		{"Война и мир", 40, 20},
		{strings.Repeat("Pneumonoultramicroscopic", 9), 40, 20},
		{"Villette", 300, 80},
		{long, 300, 80},
		{"Villette", MinTerminalWidth, 80},
		{"Villette", 300, MinTerminalHeight},
		{"Villette", 40, 20},
	}

	controls := newTestConfirm()
	for _, step := range steps {
		controls.askTitle = step.title
		placeBookConfirm(controls, step.width, step.height)
		checkConfirmPlaced(t, controls, step.title, step.width, step.height)
	}

	// and every size of a terminal from the smallest one on, growing and
	// shrinking
	controls.askTitle = long
	for width := MinTerminalWidth; width <= 90; width++ {
		for _, height := range []int{MinTerminalHeight, 24, 18, 40} {
			placeBookConfirm(controls, width, height)
			checkConfirmPlaced(t, controls, long, width, height)
			if t.Failed() {
				t.Fatalf("stopped at %dx%d", width, height)
			}
		}
	}
}

// A new confirmation, as it is shown for the first time.
func TestPlaceBookConfirmFirstTime(t *testing.T) {
	for _, size := range []struct{ width, height int }{{MinTerminalWidth, MinTerminalHeight}, {40, 20}, {80, 24}, {300, 80}} {
		t.Run(fmt.Sprintf("%dx%d", size.width, size.height), func(t *testing.T) {
			controls := newTestConfirm()
			controls.askTitle = "Villette"
			placeBookConfirm(controls, size.width, size.height)
			checkConfirmPlaced(t, controls, "Villette", size.width, size.height)

			// on the screen, with a free cell at every edge
			x, y := controls.askWindow.Pos()
			w, h := controls.askWindow.Size()
			if x < 1 || y < 1 || x+w > size.width-1 || y+h > size.height-1 {
				t.Errorf("the window is %dx%d at %d,%d", w, h, x, y)
			}
		})
	}
}

// Before it is shown the confirmation is off the screen, and it is built as
// createBookConfirm needs it: the close button only, and Tab goes from one
// button to the other and to nothing else.
func TestBuildBookConfirm(t *testing.T) {
	controls := newTestConfirm()
	window := controls.askWindow

	if x, y := window.Pos(); x != offScreen || y != offScreen {
		t.Errorf("a new confirmation is at %d,%d, want it off the screen", x, y)
	}
	// As small as it can be: the frame around the two buttons and a filler
	// of one cell, and around a question of one line. A window that is built
	// larger keeps rows of that size, and its buttons are outside it when it
	// is made smaller.
	if w, h := window.MinimalSize(); w != 2+1+9+9 || h != 2+1+1+1+4 {
		t.Errorf("a new confirmation needs %dx%d, want %dx%d", w, h, 2+1+9+9, 2+1+1+1+4)
	}
	if got := window.TitleButtons(); got != ui.ButtonClose {
		t.Errorf("buttons of the title bar = %b, want the close button only (%b)", got, ui.ButtonClose)
	}
	if !controls.askLabel.Multiline() {
		t.Error("the question is not a label of several lines")
	}

	ui.ActivateControl(window, controls.askCancel)
	if got := ui.ActiveControl(window); got != ui.Control(controls.askCancel) {
		t.Fatalf("the control that has the focus is %T, want Cancel", got)
	}
	if got := ui.NextControl(window, controls.askCancel, true); got != ui.Control(controls.askRemove) {
		t.Errorf("after Cancel comes %T, want Remove", got)
	}
	if got := ui.NextControl(window, controls.askRemove, true); got != ui.Control(controls.askCancel) {
		t.Errorf("after Remove comes %T, want Cancel", got)
	}
}

// A confirmation that is open follows the terminal to a new size and keeps
// the focus where it was; in a terminal that is too small it is left alone.
func TestResizeBookConfirm(t *testing.T) {
	controls := newTestConfirm()
	controls.askTitle = "Villette"
	placeBookConfirm(controls, 80, 24)
	ui.ActivateControl(controls.askWindow, controls.askRemove)

	resizeBookConfirm(controls, 40, 20)
	checkConfirmPlaced(t, controls, "Villette", 40, 20)
	if got := ui.ActiveControl(controls.askWindow); got != ui.Control(controls.askRemove) {
		t.Errorf("after the resize the focus is on %T, want it still on Remove", got)
	}

	for _, size := range []struct{ width, height int }{
		{MinTerminalWidth - 1, MinTerminalHeight}, {MinTerminalWidth, MinTerminalHeight - 1}, {80, 10}, {1, 1},
	} {
		resizeBookConfirm(controls, size.width, size.height)
		// still as it was for 40x20
		checkConfirmPlaced(t, controls, "Villette", 40, 20)
	}

	resizeBookConfirm(controls, MinTerminalWidth, MinTerminalHeight)
	checkConfirmPlaced(t, controls, "Villette", MinTerminalWidth, MinTerminalHeight)
}

// The confirmation fits into every terminal the program shows its windows
// in.
func TestMinTerminalSizeFitsTheConfirmation(t *testing.T) {
	if MinTerminalWidth < app.ConfirmMinWidth || MinTerminalHeight < app.ConfirmMinHeight {
		t.Errorf("the smallest terminal is %dx%d, the confirmation needs %dx%d",
			MinTerminalWidth, MinTerminalHeight, app.ConfirmMinWidth, app.ConfirmMinHeight)
	}
}

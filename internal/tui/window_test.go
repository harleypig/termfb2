package tui

import (
	"testing"

	ui "github.com/VladimirMarkelov/clui"
	"github.com/harleypig/termfb2/internal/app"
	term "github.com/nsf/termbox-go"
)

// Tests for what is done about the window buttons and commands of clui
// (issue #65). Windows and widgets keep their settings without a terminal;
// what the commands do on the screen is tested by the terminal tests.

// The wrappers must be usable wherever clui takes a control.
var (
	_ ui.Control = (*readerControl)(nil)
	_ ui.Control = (*tableControl)(nil)
)

func TestFixWindow(t *testing.T) {
	tests := []struct {
		name    string
		buttons ui.ViewButton
	}{
		{"no buttons", ui.ButtonDefault},
		{"close button only", ui.ButtonClose},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			window := ui.CreateWindow(0, 0, 12, 7, "title")
			// what fixWindow has to change: clui gives every window all
			// buttons and lets it be resized and moved
			all := ui.ViewButton(ui.ButtonClose | ui.ButtonBottom | ui.ButtonMaximize)
			if window.TitleButtons() != all || !window.Sizable() || !window.Movable() {
				t.Fatalf("a new window has buttons %b, sizable %v, movable %v; want all buttons, true, true",
					window.TitleButtons(), window.Sizable(), window.Movable())
			}

			fixWindow(window, tt.buttons)

			if got := window.TitleButtons(); got != tt.buttons {
				t.Errorf("buttons = %b, want %b", got, tt.buttons)
			}
			if window.Sizable() {
				t.Error("the window can still be resized")
			}
			if window.Movable() {
				t.Error("the window can still be moved")
			}
		})
	}
}

// A window that cannot be moved or resized has nothing to drag: its title bar
// and its border are like its inside for the mouse, and without buttons there
// is no button to hit.
func TestFixWindowLeavesNothingToDrag(t *testing.T) {
	window := ui.CreateWindow(0, 0, 40, 10, "title")
	fixWindow(window, ui.ButtonDefault)

	points := []struct {
		name string
		x, y int
	}{
		{"where the left buttons were", 2, 0},
		{"where the maximize button was", 3, 0},
		{"the title", 20, 0},
		{"where the close button was", 38, 0},
		{"the top left corner", 0, 0},
		{"the top right corner", 39, 0},
		{"the left border", 0, 5},
		{"the right border", 39, 5},
		{"the bottom border", 20, 9},
		{"the bottom left corner", 0, 9},
		{"the bottom right corner", 39, 9},
	}
	for _, p := range points {
		if got := window.HitTest(p.x, p.y); got != ui.HitInside {
			t.Errorf("%s (%d,%d): hit = %v, want HitInside (%v)", p.name, p.x, p.y, got, ui.HitInside)
		}
	}
}

// clui asks a window before it closes it, and closes it unless the answer is
// no: the reader window says no, a window without the callback is closed.
func TestRefuseClose(t *testing.T) {
	window := ui.CreateWindow(0, 0, 12, 7, "title")
	closeEvent := ui.Event{Type: ui.EventClose, X: 1}

	if !window.ProcessEvent(closeEvent) {
		t.Fatal("a window without OnClose refuses to close: clui has changed")
	}

	window.OnClose(refuseClose)

	if window.ProcessEvent(closeEvent) {
		t.Error("the window agrees to be closed")
	}
}

// newTestReader returns a reader in a window, as createView builds it,
// showing a book of lines lines from the line top. The reader is minWidth x
// minHeight cells at 1,1, inside the frame of the window. keys counts the
// calls of afterKey.
func newTestReader(t *testing.T, lines, top int) (reader *readerControl, window *ui.Window, keys *int) {
	t.Helper()

	window = ui.CreateWindow(0, 0, 12, 7, "title")
	widget := ui.CreateTextReader(nil, minWidth, minHeight, 1)
	widget.SetParent(window)
	keys = new(int)
	reader = &readerControl{TextReader: widget, afterKey: func() { *keys++ }}
	window.AddChild(reader)
	// lay the window out as clui does on the screen: the reader fills it
	// inside the frame
	window.SetSize(minWidth+2, minHeight+2)
	window.ResizeChildren()
	window.PlaceChildren()
	if x, y := reader.Pos(); x != 1 || y != 1 {
		t.Fatalf("setup: the reader is at %d,%d, want 1,1", x, y)
	}
	if w, h := reader.Size(); w != minWidth || h != minHeight {
		t.Fatalf("setup: the reader is %dx%d, want %dx%d", w, h, minWidth, minHeight)
	}
	if !ui.ActivateControl(window, reader) {
		t.Fatal("the reader is not found in its window")
	}
	if !reader.Active() {
		t.Fatal("the reader is not active")
	}

	setReaderPosition(widget, lines, top)
	if widget.TopLine() != top {
		t.Fatalf("setup: top line = %d, want %d", widget.TopLine(), top)
	}
	return reader, window, keys
}

func TestReaderControlMouseWheel(t *testing.T) {
	tests := []struct {
		name       string
		key        term.Key
		lines, top int
		want       int
	}{
		{"wheel down", term.MouseWheelDown, 100, 10, 10 + app.WheelLines},
		{"wheel up", term.MouseWheelUp, 100, 10, 10 - app.WheelLines},
		{"wheel up at the first line", term.MouseWheelUp, 100, 0, 0},
		{"wheel up near the first line", term.MouseWheelUp, 100, 1, 0},
		{"wheel down at the last line", term.MouseWheelDown, 100, 99, 99},
		{"wheel down near the last line", term.MouseWheelDown, 100, 98, 99},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reader, window, keys := newTestReader(t, tt.lines, tt.top)
			reported := -1
			reader.OnPositionChanged(func(topLine, totalLines int) {
				reported = topLine
			})

			// through the window, as clui sends it: the wheel goes to the
			// active control wherever the mouse is
			handled := window.ProcessEvent(ui.Event{Type: ui.EventMouse, Key: tt.key, X: 5, Y: 3})

			if !handled {
				t.Error("the wheel was not handled")
			}
			if got := reader.TopLine(); got != tt.want {
				t.Errorf("top line = %d, want %d", got, tt.want)
			}
			// the title follows the position through this callback
			if tt.want != tt.top && reported != tt.want {
				t.Errorf("reported position = %d, want %d", reported, tt.want)
			}
			if *keys != 0 {
				t.Errorf("afterKey was called %d times for the mouse", *keys)
			}
		})
	}
}

// A left click turns the page, as the widget does it; the reports of the
// mouse moving with the button held, which follow a click that is not let go
// at once, do not turn it again.
func TestReaderControlMouseMoveIsNotAClick(t *testing.T) {
	reader, window, _ := newTestReader(t, 100, 0)
	x, y := reader.Pos()
	_, height := reader.Size()
	page := height - 1
	// the lower half of the text: a click there is one page down
	click := ui.Event{Type: ui.EventMouse, Key: term.MouseLeft, X: x + 2, Y: y + height - 1}

	window.ProcessEvent(click)
	if got := reader.TopLine(); got != page {
		t.Fatalf("top line after a click = %d, want %d", got, page)
	}

	move := click
	move.Mod = term.ModMotion
	for i := 0; i < 3; i++ {
		move.X++
		if !window.ProcessEvent(move) {
			t.Error("a move of the mouse was not handled")
		}
	}
	if got := reader.TopLine(); got != page {
		t.Errorf("top line after the mouse moved = %d, want %d", got, page)
	}

	window.ProcessEvent(click)
	if got := reader.TopLine(); got != 2*page {
		t.Errorf("top line after a second click = %d, want %d", got, 2*page)
	}
}

// The other buttons are left to the widget: the right and the middle button
// do nothing.
func TestReaderControlOtherMouseButtons(t *testing.T) {
	for _, key := range []term.Key{term.MouseRight, term.MouseMiddle, term.MouseRelease} {
		reader, _, keys := newTestReader(t, 100, 10)

		if reader.ProcessEvent(ui.Event{Type: ui.EventMouse, Key: key, X: 5, Y: 3}) {
			t.Errorf("mouse event %v was handled", key)
		}
		if got := reader.TopLine(); got != 10 {
			t.Errorf("mouse event %v: top line = %d, want 10", key, got)
		}
		if *keys != 0 {
			t.Errorf("mouse event %v: afterKey was called", key)
		}
	}
}

// The keys do what the widget does with them, and afterKey is called once for
// every key, whether the reader knows it or not: that is when a prefix key is
// forgotten (see cancelKeyPrefix). It is not called for Escape, which is what
// cancelKeyPrefix itself sends - it would never end.
func TestReaderControlKeys(t *testing.T) {
	tests := []struct {
		name      string
		ev        ui.Event
		top       int
		want      int
		wantCalls int
	}{
		{"Down", ui.Event{Key: term.KeyArrowDown}, 10, 11, 1},
		{"Up", ui.Event{Key: term.KeyArrowUp}, 10, 9, 1},
		{"Page Down", ui.Event{Key: term.KeyPgdn}, 10, 10 + minHeight - 1, 1},
		{"Page Up", ui.Event{Key: term.KeyPgup}, 50, 50 - minHeight + 1, 1},
		{"Home", ui.Event{Key: term.KeyHome}, 10, 0, 1},
		{"End", ui.Event{Key: term.KeyEnd}, 10, 99, 1},
		{"j", ui.Event{Ch: 'j'}, 10, 11, 1},
		{"Up at the first line", ui.Event{Key: term.KeyArrowUp}, 0, 0, 1},
		{"Down at the last line", ui.Event{Key: term.KeyArrowDown}, 99, 99, 1},
		{"Home at the first line", ui.Event{Key: term.KeyHome}, 0, 0, 1},
		{"a key the reader does not know", ui.Event{Key: term.KeyF2}, 10, 10, 1},
		{"a letter the reader does not know", ui.Event{Ch: 'x'}, 10, 10, 1},
		{"Enter, which is Ctrl+M", ui.Event{Key: term.KeyCtrlM}, 10, 10, 1},
		{"Ctrl+C", ui.Event{Key: term.KeyCtrlC}, 10, 10, 1},
		{"Escape", ui.Event{Key: term.KeyEsc}, 10, 10, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reader, _, keys := newTestReader(t, 100, tt.top)
			tt.ev.Type = ui.EventKey

			reader.ProcessEvent(tt.ev)

			if got := reader.TopLine(); got != tt.want {
				t.Errorf("top line = %d, want %d", got, tt.want)
			}
			if *keys != tt.wantCalls {
				t.Errorf("afterKey was called %d times, want %d", *keys, tt.wantCalls)
			}
		})
	}
}

// A reader without the callback works as well.
func TestReaderControlWithoutAfterKey(t *testing.T) {
	reader, _, _ := newTestReader(t, 100, 10)
	reader.afterKey = nil

	reader.ProcessEvent(ui.Event{Type: ui.EventKey, Key: term.KeyArrowDown})

	if got := reader.TopLine(); got != 11 {
		t.Errorf("top line = %d, want 11", got)
	}
}

// A click on a window where no control is makes clui take the focus from all
// its controls. The reader keeps it, and goes on taking keys.
func TestReaderControlStaysActive(t *testing.T) {
	reader, window, _ := newTestReader(t, 100, 10)

	// a left click on the title bar, as it reaches a window that cannot be
	// moved
	window.ProcessEvent(ui.Event{Type: ui.EventMouse, Key: term.MouseLeft, X: 5, Y: 0})
	if !reader.Active() {
		t.Error("the reader is not active after a click on the title bar")
	}

	ui.DeactivateControls(window)
	if !reader.Active() {
		t.Error("the reader is not active after DeactivateControls")
	}

	reader.SetActive(false)
	if !reader.Active() {
		t.Error("the reader is not active after SetActive(false)")
	}

	window.ProcessEvent(ui.Event{Type: ui.EventKey, Key: term.KeyArrowDown})
	if got := reader.TopLine(); got != 11 {
		t.Errorf("top line after Down = %d, want 11: the reader does not take keys", got)
	}
}

// Pins the clui v1.2.1 behaviour that readerControl and tableControl work
// around: a click where no control is takes the focus from a plain widget.
// If this fails after a clui update, the wrappers may not need SetActive.
func TestClickOutsideControlsTakesTheFocus(t *testing.T) {
	window := ui.CreateWindow(0, 0, 12, 7, "title")
	widget := ui.CreateTextReader(window, minWidth, minHeight, 1)
	window.SetSize(minWidth+2, minHeight+2)
	window.ResizeChildren()
	window.PlaceChildren()
	ui.ActivateControl(window, widget)
	if x, y := widget.Pos(); x != 1 || y != 1 {
		t.Fatalf("setup: the widget is at %d,%d, want 1,1", x, y)
	}
	if !widget.Active() {
		t.Fatal("setup: the widget is not active")
	}

	window.ProcessEvent(ui.Event{Type: ui.EventMouse, Key: term.MouseLeft, X: 5, Y: 0})

	if widget.Active() {
		t.Error("a plain widget is still active after a click on the title bar: clui has changed")
	}
}

// The library table keeps the focus when the status line below it or the
// frame of the window is clicked.
func TestTableControlStaysActive(t *testing.T) {
	window := ui.CreateWindow(0, 0, 12, 7, "title")
	window.SetPack(ui.Vertical)
	widget := ui.CreateTableView(nil, minWidth, minHeight, 1)
	widget.SetParent(window)
	table := &tableControl{TableView: widget}
	window.AddChild(table)
	status := ui.CreateLabel(window, 1, 1, "", ui.Fixed)
	if !ui.ActivateControl(window, table) {
		t.Fatal("the table is not found in its window")
	}
	if !table.Active() {
		t.Fatal("the table is not active")
	}

	// what clui does for a click on the status line
	ui.ActivateControl(window, status)
	if !table.Active() {
		t.Error("the table is not active after the status line was activated")
	}
	if got := ui.ActiveControl(window); got != ui.Control(table) {
		t.Errorf("the control that takes the keys is %T, want the table", got)
	}

	// what clui does for a click on the frame
	ui.DeactivateControls(window)
	if !table.Active() {
		t.Error("the table is not active after DeactivateControls")
	}

	// the dialog code still asks to activate the TableView itself: that
	// finds nothing and must not take the focus away
	ui.ActivateControl(window, widget)
	if !table.Active() {
		t.Error("the table is not active after ActivateControl for the TableView")
	}
}

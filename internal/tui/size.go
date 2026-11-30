package tui

import (
	"fmt"
	"strings"

	ui "github.com/VladimirMarkelov/clui"
	term "github.com/nsf/termbox-go"
)

// The smallest terminal the program can be used in, in columns and rows. In
// a smaller one the windows would be cut or empty, so a notice is shown
// instead (see sizeGuard).
//
// The size is the one the library dialog needs: a frame of one cell at each
// side around a table that is as large as the smallest reader, and one row
// more for the line under the table. The reader alone would fit into one row
// less.
const (
	MinTerminalWidth  = 27
	MinTerminalHeight = 17
)

// The smallest size of the reader widget and of the table of the library:
// what is left of the smallest terminal inside the frame of the window, and
// above the line under the table.
const (
	minWidth  = MinTerminalWidth - 2
	minHeight = MinTerminalHeight - 3
)

// TerminalTooSmall tells whether a terminal of this size is too small for
// the program.
func TerminalTooSmall(width, height int) bool {
	return width < MinTerminalWidth || height < MinTerminalHeight
}

// TooSmallMessage is what is shown in a terminal of this size that is too
// small. The most important part comes first: often only the beginning fits.
func TooSmallMessage(width, height int) string {
	return fmt.Sprintf("Terminal too small: %dx%d. Needs %dx%d or more. Ctrl+Q twice quits.",
		width, height, MinTerminalWidth, MinTerminalHeight)
}

// wrapWords breaks text into at most height lines of at most width
// characters, at spaces where it can. A word that is longer than a line is
// cut into pieces; what does not fit into the lines is left out.
func wrapWords(text string, width, height int) []string {
	if width < 1 || height < 1 {
		return nil
	}

	var lines []string
	line := ""
	for _, word := range strings.Fields(text) {
		if line != "" && len(line)+1+len(word) <= width {
			line += " " + word
			continue
		}
		if line != "" {
			lines = append(lines, line)
		}
		for len(word) > width {
			lines = append(lines, word[:width])
			word = word[width:]
		}
		line = word
	}
	if line != "" {
		lines = append(lines, line)
	}

	if len(lines) > height {
		lines = lines[:height]
	}
	return lines
}

// offScreen is where the top left corner of a window is put to keep it off
// the screen: nothing of it is drawn, and no mouse click reaches it.
const offScreen = 1 << 14

// sizeGuard shows a notice instead of the windows while the terminal is
// smaller than MinTerminalWidth x MinTerminalHeight, and brings the windows
// back when it is large enough again.
//
// While the notice is shown the windows are moved off the screen: clui would
// draw them, cut, before the notice otherwise. A window of its own lies on
// top of them. It is off the screen as well; its only child paints the notice
// over the whole screen. As the top window it gets all keys and ignores them,
// so nothing can be done to a book that cannot be seen; clui handles Ctrl+Q
// twice before any window, so that still quits.
type sizeGuard struct {
	controls *ControlList
	// the window of the notice; nil while the terminal is large enough
	window *ui.Window
	// the windows that were moved off the screen, and where they were
	parked []parkedWindow
}

type parkedWindow struct {
	window *ui.Window
	x, y   int
}

// check shows or removes the notice for a terminal of this size. It must be
// called when the UI starts and after every change of the size.
func (g *sizeGuard) check(width, height int) {
	tooSmall := TerminalTooSmall(width, height)
	switch {
	case tooSmall && g.window == nil:
		g.show()
	case !tooSmall && g.window != nil:
		g.hide()
	}
}

func (g *sizeGuard) show() {
	// The library dialog may be closed: then its window is not on the
	// screen anymore, and moving it does nothing.
	for _, window := range []*ui.Window{g.controls.mainWindow, g.controls.bookListWindow, g.controls.askWindow} {
		if window == nil {
			continue
		}
		x, y := window.Pos()
		g.parked = append(g.parked, parkedWindow{window, x, y})
		window.SetPos(offScreen, offScreen)
		window.PlaceChildren()
	}

	g.window = ui.AddWindow(offScreen, offScreen, 3, 3, "")
	g.window.SetModal(true)
	g.window.SetSizable(false)
	g.window.SetMovable(false)
	g.window.SetTitleButtons(ui.ButtonDefault)
	// the command that closes the top window must not close this one
	g.window.OnClose(func(ui.Event) bool { return false })
	g.window.AddChild(&tooSmallNotice{BaseControl: ui.NewBaseControl()})
}

func (g *sizeGuard) hide() {
	for _, p := range g.parked {
		p.window.SetPos(p.x, p.y)
		p.window.PlaceChildren()
	}
	g.parked = nil

	// The window that was on top before the notice is on top again.
	ui.WindowManager().DestroyWindow(g.window)
	g.window = nil
}

// tooSmallNotice paints the notice of sizeGuard. It does not draw inside its
// window but over the whole screen, whatever size that has: a clui window
// cannot be smaller than its frame.
type tooSmallNotice struct {
	ui.BaseControl
}

// The notice takes no part in the layout of its window and never has the
// focus. clui v1.2.1 draws the children of a window without asking whether
// they are visible.
func (n *tooSmallNotice) Visible() bool { return false }

func (n *tooSmallNotice) Draw() {
	width, height := term.Size()
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			term.SetCell(x, y, ' ', termDefault, termDefault)
		}
	}
	// The terminal can be large enough already when this is drawn for the
	// last time, just before the windows come back.
	if !TerminalTooSmall(width, height) {
		return
	}

	lines := wrapWords(TooSmallMessage(width, height), width, height)
	top := (height - len(lines)) / 2
	for i, line := range lines {
		left := (width - len(line)) / 2
		for j, ch := range line {
			term.SetCell(left+j, top+i, ch, termDefault, termDefault)
		}
	}
}

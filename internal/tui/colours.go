package tui

import (
	ui "github.com/VladimirMarkelov/clui"
	term "github.com/nsf/termbox-go"
)

// termDefault is the colour "whatever the terminal uses by default", for
// text or for the background, in a form that clui accepts.
//
// clui reads its own ColorDefault (0, the same value as termbox's
// ColorDefault) as "take the colour from my theme", and its themes cannot
// hold the terminal's default colour either: clui stops with a panic if a
// theme colour is 0. termbox, which does the drawing, looks only at the
// lowest bits of an attribute for the colour and at the bits from AttrBold to
// AttrReverse for the style. So a value that is not 0 but has none of those
// bits set passes through clui untouched and is the terminal's default
// colour for termbox: no colour is sent after the attributes are reset. In
// the Windows console, where termbox cannot ask for the console's colours,
// it is light grey text and a black background.
const termDefault = term.Attribute(1) << 62

// selected is the text colour of what has the focus on a background of
// termDefault: the selected cell of the library, the active button. Reverse
// video is visible whatever the colours of the terminal are.
const selected = termDefault | term.AttrReverse

// orTerminal returns a colour of the configuration (see colourAttribute) as
// the widgets need it: the colour itself, or the terminal's default colour if
// none is configured.
func orTerminal(colour term.Attribute) term.Attribute {
	if colour == term.ColorDefault {
		return termDefault
	}
	return colour
}

// useTerminalColours makes a window and everything in it use the terminal's
// default colours instead of the colours of clui's theme. It has to be
// called after the widgets of the window are created.
//
// Every widget gets its colours explicitly, so that nothing is left to the
// theme. Two things clui draws in theme colours whatever the widget is told:
// the scroll bars of a table and the face of the button that has the focus.
// Those are painted over after they are drawn (see painter).
func useTerminalColours(window *ui.Window) {
	setTerminalColours(window)
}

func setTerminalColours(control ui.Control) {
	control.SetTextColor(termDefault)
	control.SetBackColor(termDefault)

	var painters []*painter
	for _, child := range control.Children() {
		setTerminalColours(child)

		switch widget := child.(type) {
		case *ui.Button:
			// The shadow has a theme colour as well, and a button without a
			// shadow needs none painted over.
			widget.SetShadowType(ui.ShadowNone)
			widget.SetActiveTextColor(termDefault)
			painters = append(painters, newPainter(func() { paintActiveButton(widget) }))
		case *ui.TableView:
			painters = append(painters, newPainter(func() { paintScrollBars(widget) }))
		case *tableControl:
			// the table of the library is in its window in this wrapper
			painters = append(painters, newPainter(func() { paintScrollBars(widget.TableView) }))
		}
	}
	// after the loop: this adds children to control, behind the widgets
	// they paint over
	for _, p := range painters {
		control.AddChild(p)
	}
}

// painter is a control that changes the colours of what another control,
// which is drawn before it, has put on the screen. clui has no setting for
// some of its colours; this is the way to change them without changing clui.
// A painter is also what does something every time a window is drawn, for
// what is drawn after it: see plain.go.
//
// A painter is not visible for clui, so it takes no part in the layout of
// its window and never has the focus; clui v1.2.1 draws the children of a
// control without asking whether they are visible. Should that change, the
// theme colours are back and nothing else happens.
type painter struct {
	ui.BaseControl
	paint func()
}

func newPainter(paint func()) *painter {
	return &painter{BaseControl: ui.NewBaseControl(), paint: paint}
}

func (p *painter) Visible() bool { return false }

func (p *painter) Draw() { p.paint() }

// paintScrollBars gives the scroll bars of a table the terminal's default
// colours: the vertical bar at the right, the horizontal one at the bottom.
func paintScrollBars(table *ui.TableView) {
	x, y := table.Pos()
	w, h := table.Size()
	toTerminal := func(term.Cell) (fg, bg term.Attribute) { return termDefault, termDefault }
	recolour(x+w-1, y, 1, h, toTerminal)
	recolour(x, y+h-1, w, 1, toTerminal)
}

// paintActiveButton shows the face of a button that has the focus in
// reverse video. clui draws it with the background of its theme; every other
// cell of a button has the terminal's default background by now.
func paintActiveButton(button *ui.Button) {
	x, y := button.Pos()
	w, h := button.Size()
	recolour(x, y, w, h, func(cell term.Cell) (fg, bg term.Attribute) {
		if cell.Bg == termDefault {
			return cell.Fg, cell.Bg
		}
		return selected, termDefault
	})
}

// recolour changes the colours of the cells of a rectangle of the screen and
// leaves their characters as they are. Cells outside the screen are skipped.
func recolour(x, y, w, h int, colours func(term.Cell) (fg, bg term.Attribute)) {
	width, height := term.Size()
	for yy := max(y, 0); yy < min(y+h, height); yy++ {
		for xx := max(x, 0); xx < min(x+w, width); xx++ {
			cell := term.GetCell(xx, yy)
			fg, bg := colours(cell)
			term.SetCell(xx, yy, cell.Ch, fg, bg)
		}
	}
}

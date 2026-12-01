package teaui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/harleypig/termfb2/internal/app"
	cf "github.com/harleypig/termfb2/internal/config"
)

// reader is the reading view: a frame around the text of the open book, with
// the place in the book in its top line. It is the model of the Bubble Tea
// program (tea.Model): Update is told what the user did and View is what the
// screen shows then, and neither needs a terminal.
//
// What the reader shows comes from the session, and the session is told
// every move of the text (app.Session.ReaderMoved), so that it knows the
// place to save. A reader is a value: Update returns the reader as it is
// after the event.
type reader struct {
	session *app.Session

	// style is how the text of the book is drawn: the colours of the
	// settings. The frame and the title are in the terminal's own colours.
	style ansi.Style

	// width and height are the size of the terminal, in cells.
	width, height int

	// lines is the number of lines of the book and top the line in the first
	// row of the text, from 0. title is the title of the reader for that
	// line. All three are what the session said last.
	lines, top int
	title      string

	// quitting is true after Ctrl+Q, until the next key: a second Ctrl+Q
	// then ends the program.
	quitting bool

	// cells is how the terminal counts the cells of a character; see
	// Update for the message that sets it.
	cells ansi.Method
}

// newReader returns the reader of a session that shows view, the book as the
// session opened it, in a terminal of width x height cells. Of the settings
// it takes the colours of the text.
func newReader(conf *cf.Config, session *app.Session, view app.BookView, width, height int) reader {
	return reader{
		session: session,
		style:   textStyle(conf.TextColor, conf.BackColor),
		width:   width,
		height:  height,
		lines:   view.Lines,
		top:     view.Position,
		title:   view.Title,
		cells:   ansi.WcWidth,
	}
}

// textWidth returns the width of the text of the reader, in characters, in a
// terminal that is width cells wide: the terminal without the frame. A book
// is formatted for it when it is opened (app.Session.Start).
//
// In a terminal that is too narrow for the program the text gets the width
// it has in the narrowest one that is not, so that the book is there when
// the terminal is made larger.
func textWidth(width int) int {
	return max(width, app.MinTerminalWidth) - 2
}

// textRows returns the number of rows the text has: the terminal without the
// title line and the bottom line of the frame.
func (r reader) textRows() int {
	return r.height - 2
}

// page is how many lines a page key moves the text: one less than the reader
// shows, so that the last line of a page is the first of the next and the
// place is not lost.
func (r reader) page() int {
	return r.textRows() - 1
}

// tooSmall tells whether the terminal is too small for the reader. A notice
// is shown then, and nothing can be done to the book, which cannot be seen;
// only quitting works.
func (r reader) tooSmall() bool {
	return app.TerminalTooSmall(r.width, r.height)
}

// Init is part of tea.Model. The reader has nothing to start.
func (r reader) Init() tea.Cmd {
	return nil
}

// Update is part of tea.Model: it returns the reader after a key, a move of
// the mouse or a change of the terminal.
func (r reader) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		// The frame follows the terminal. The text keeps the lines it was
		// given when the book was opened (issue #13).
		r.width, r.height = msg.Width, msg.Height

	case tea.KeyPressMsg:
		return r.pressed(tea.Key(msg))

	case tea.MouseWheelMsg:
		r = r.wheeled(msg.Button)

	case tea.MouseClickMsg:
		r = r.clicked(tea.Mouse(msg))

	case tea.ModeReportMsg:
		// Bubble Tea asks the terminal at the start whether it counts the
		// cells of a group of characters that are drawn as one (an emoji made
		// of several) as one character; this is the answer. If the terminal
		// does, Bubble Tea lays the screen out that way from now on, and the
		// reader has to cut and fill its rows the same way, or a row with
		// such characters would not end at the frame.
		if msg.Mode == ansi.ModeUnicodeCore &&
			(msg.Value == ansi.ModeSet || msg.Value == ansi.ModeReset || msg.Value == ansi.ModePermanentlySet) {
			r.cells = ansi.GraphemeWidth
		}
	}

	return r, nil
}

// pressed returns the reader after a key press.
//
// Ctrl+Q twice ends the program. Any key between the two takes the first one
// back, whatever else it does; the mouse does not.
func (r reader) pressed(key tea.Key) (tea.Model, tea.Cmd) {
	// A terminal sends Alt with a key as Escape followed by the key, and
	// Escape followed at once by a key cannot be told from that. This
	// program has no use for Alt, so such a key is what it may have been as
	// well: Escape, which does nothing but take a Ctrl+Q back, and then the
	// key.
	if key.Mod.Contains(tea.ModAlt) {
		r.quitting = false
		key.Mod &^= tea.ModAlt
	}

	if isCtrlQ(key) {
		if r.quitting {
			return r, tea.Quit
		}
		r.quitting = true
		return r, nil
	}
	r.quitting = false

	if r.tooSmall() {
		return r, nil
	}

	switch readerMoveOf(key) {
	case moveLineUp:
		r = r.scrolled(-1)
	case moveLineDown:
		r = r.scrolled(1)
	case movePageUp:
		r = r.scrolled(-r.page())
	case movePageDown:
		r = r.scrolled(r.page())
	case moveHome:
		r = r.scrolled(-r.top)
	case moveEnd:
		r = r.scrolled(r.lines)
	default:
		// The keys that do not move the text are the session's to give a
		// meaning.
		switch r.session.ReaderKey(readerKey(key)) {
		case app.ReaderKeyLibrary:
			// The library is the next stage of this display (issue #19).
			// Until it is there, the key that opens it does nothing.
		}
	}

	return r, nil
}

// scrolled returns the reader with the text moved by a number of lines: down
// for a number above 0, up for one below. The text stops at the first and at
// the last line of the book (app.ScrollTarget). The session is told the new
// place, and gives the title for it.
func (r reader) scrolled(lines int) reader {
	top := app.ScrollTarget(r.top, lines, r.lines)
	if top != r.top {
		r.top = top
		r.title = r.session.ReaderMoved(r.top, r.lines)
	}
	return r
}

// wheeled returns the reader after a turn of the mouse wheel, wherever the
// mouse is: the text moves by app.WheelLines lines.
func (r reader) wheeled(button tea.MouseButton) reader {
	if r.tooSmall() {
		return r
	}

	switch button {
	case tea.MouseWheelUp:
		return r.scrolled(-app.WheelLines)
	case tea.MouseWheelDown:
		return r.scrolled(app.WheelLines)
	}
	return r
}

// clicked returns the reader after a mouse button was pressed.
//
// The left button on the text turns the page: in the upper half of the text
// one page back, in the lower half one page on. The other buttons do
// nothing, and nor does a click on the frame. A click is where the button
// goes down: moving the mouse with the button held and letting the button go
// are other messages, which the reader does not act on.
func (r reader) clicked(mouse tea.Mouse) reader {
	if r.tooSmall() || mouse.Button != tea.MouseLeft {
		return r
	}

	// the text is inside the frame: one cell from every edge
	row := mouse.Y - 1
	if mouse.X < 1 || mouse.X > r.width-2 || row < 0 || row >= r.textRows() {
		return r
	}

	if row < r.textRows()/2 {
		return r.scrolled(-r.page())
	}
	return r.scrolled(r.page())
}

// View is part of tea.Model: what the terminal shows, and how the terminal is
// used for it.
func (r reader) View() tea.View {
	var view tea.View

	// The reader has the whole terminal, and gives back what was on it when
	// it ends. There is no cursor: nothing is typed here.
	view.AltScreen = true
	// Clicks and the wheel. This is the least Bubble Tea offers; it also
	// reports the mouse while a button is held, which is not used.
	view.MouseMode = tea.MouseModeCellMotion
	// With a keyboard layout that has no Latin letters, a terminal that can
	// names the key as it is on a US keyboard as well: see isCtrlQ.
	view.KeyboardEnhancements.ReportAlternateKeys = true

	if r.tooSmall() {
		view.SetContent(r.notice())
	} else {
		view.SetContent(r.screen())
	}

	return view
}

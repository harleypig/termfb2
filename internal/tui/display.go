package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/harleypig/termreader/internal/app"
	cf "github.com/harleypig/termreader/internal/config"
)

// display is what the program shows and what it does with a key or with the
// mouse: the model of the Bubble Tea program (tea.Model). Update is told
// what the user did and View is what the screen shows then; neither needs a
// terminal.
//
// These are the views, and what each one covers:
//
//   - the reader, with the open book (reader.go);
//   - the table of contents of the book, which t opens and which covers the
//     reader (contents.go);
//   - the library, which F2 opens and which covers the reader (library.go);
//   - the question whether to remove a book from the library, a small window
//     over the library (confirm.go);
//   - the settings screen, which s opens and which covers the reader, its
//     preview of the reader, and its question on leaving (settings.go,
//     issues #168 and #231);
//   - the help with the keys of the view under it, which F1 opens over any
//     of them (help.go).
//
// The view on top has the keys and the mouse. A few things are the same in
// every view and are done here: Ctrl+Q twice ends the program, Ctrl+L draws
// the screen again, the bottom line of the frame names the keys of the help
// and of leaving the view, and in a terminal that is too small a notice
// takes the place of the views until the terminal is large enough again;
// nothing can be done to what cannot be seen until then.
//
// What the views show comes from the session, and the session is told what
// the user did (app.Session). A display is a value: Update returns the
// display as it is after the event.
type display struct {
	session *app.Session

	// style is how the text of the book is drawn: the colours of the
	// settings. Everything else is in the terminal's own colours.
	style ansi.Style

	// width and height are the size of the terminal, in cells.
	width, height int

	// cells is how the terminal counts the cells of a character; see Update
	// for the message that sets it.
	cells ansi.Method

	// quitting is true after Ctrl+Q, until the next key: a second Ctrl+Q
	// then ends the program.
	quitting bool

	// book is the reader: the open book and the place in it.
	book reader

	// library is the library while libraryOpen is set. A library that is
	// opened starts anew: what it was like the last time is not kept here,
	// only what the session keeps, its filter and its order.
	libraryOpen bool
	library     library

	// question is the question about a book of the library while asking is
	// set.
	asking   bool
	question question

	// contents is the table of contents of the book while contentsOpen is
	// set. Like the library it starts anew each time it is opened.
	contentsOpen bool
	contents     contents

	// help is the help, over the other views, while helpOpen is set.
	helpOpen bool
	help     help

	// saving is set while a timer runs for the save of the place in the
	// book while reading (see Update).
	saving bool

	// mouseSelects is set when the reader leaves the mouse to the terminal
	// (readerMouse = select, issue #147): the program does not ask for it
	// while the reader has the keys, so that a plain drag selects text, and
	// the wheel comes as arrow keys where the terminal sends it so. The
	// library and its question take the mouse in any case.
	mouseSelects bool
	// altScrollSet is set when the display switched the terminal's
	// alternate scroll on (see Update); show switches it off again at the
	// end.
	altScrollSet bool

	// copied is set when the copy key has sent the text of the screen to
	// the clipboard, until the next key, move of the mouse or change of the
	// terminal: the bottom line of the frame says so meanwhile.
	copied bool

	// noContents is set when the key of the table of contents was pressed
	// in a book that has none, until the next key, move of the mouse or
	// change of the terminal: the bottom line of the frame says so
	// meanwhile.
	noContents bool

	// search is the search in the reader: its entry line, the marks of the
	// matches and its notice (search.go, issue #175).
	search searchState

	// settings is the settings screen while settingsOpen is set
	// (settings.go, issue #168). settingsNotice is what the bottom line of
	// the reader says after a save from it, until the next key, move of the
	// mouse or change of the terminal.
	settingsOpen   bool
	settings       settingsView
	settingsNotice pathNotice
}

// altScroll is the mode of a terminal that sends the arrow keys for the
// wheel on the alternate screen to a program that does not take the mouse:
// "alternate scroll" (1007), which xterm has and many terminals do by
// default.
const altScroll = ansi.DECMode(1007)

// saveDue is the message of the timer of the save while reading.
type saveDue struct{}

// saveTimer starts the timer of the save while reading: its command gives
// saveDue after the time has passed. It is a variable for the tests, which
// do not wait.
var saveTimer = func(wait time.Duration) tea.Cmd {
	return tea.Tick(wait, func(time.Time) tea.Msg { return saveDue{} })
}

// newDisplay returns the display of a session that shows view, the book as
// the session opened it, in a terminal of width x height cells, held to its
// last position: a book saved further on opens there. Of the settings it
// takes the colours of the text and readerMouse.
func newDisplay(conf *cf.Config, session *app.Session, view app.BookView, width, height int) display {
	d := display{
		session: session,
		style:   textStyle(conf.TextColor, conf.BackColor),
		width:   width,
		height:  height,
		cells:   ansi.WcWidth,

		mouseSelects: conf.MouseSelects,
	}
	return d.held(view)
}

// tooSmall tells whether the terminal is too small for the program.
func (d display) tooSmall() bool {
	return app.TerminalTooSmall(d.width, d.height)
}

// Init is part of tea.Model. A reader that leaves the mouse to the terminal
// asks the terminal whether it sends the arrow keys for the wheel (see
// Update for the answer); otherwise there is nothing to start.
func (d display) Init() tea.Cmd {
	if d.mouseSelects {
		return tea.Raw(ansi.RequestMode(altScroll))
	}
	return nil
}

// Update is part of tea.Model: it returns the display after a key, a move of
// the mouse, a change of the terminal or the timer of the save while reading.
//
// The place in the book is saved while reading, as soon as the session says
// that is due (app.Session.SaveWait): a timer is started when the reader has
// moved and none runs, and when it ends the session saves. No timer is
// started while the library is shown, where the place does not move, and
// none runs while there is nothing to save.
func (d display) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(saveDue); ok {
		d.saving = false
		d = d.saveFallenDue()
	}

	selects := d.mouseSelects
	model, cmd := d.update(msg)
	d = model.(display)
	// readerMouse = select from the settings screen: the terminal is asked
	// about alternate scroll, as Init does at the start
	if d.mouseSelects && !selects && !d.altScrollSet {
		cmd = tea.Batch(cmd, tea.Raw(ansi.RequestMode(altScroll)))
	}
	if d.saving || d.libraryOpen {
		return d, cmd
	}
	wait, ok := d.session.SaveWait()
	if !ok {
		return d, cmd
	}
	d.saving = true
	return d, tea.Batch(cmd, saveTimer(wait))
}

// update returns the display after a message, apart from the save while
// reading.
func (d display) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if !d.keepsNotices(msg) {
		d = d.withoutNotices(msg)
	}

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		d = d.resized(msg.Width, msg.Height)

	case tea.KeyPressMsg:
		return d.pressed(tea.Key(msg))

	case tea.PasteMsg:
		d = d.pasted(msg.Content)

	case tea.MouseWheelMsg:
		d = d.wheeled(msg.Button)

	case tea.MouseClickMsg:
		d = d.clicked(tea.Mouse(msg))

	case tea.MouseReleaseMsg:
		d = d.released(tea.Mouse(msg))

	case tea.ModeReportMsg:
		// Bubble Tea asks the terminal at the start whether it counts the
		// cells of a group of characters that are drawn as one (an emoji made
		// of several) as one character; this is the answer. If the terminal
		// does, Bubble Tea lays the screen out that way from now on, and the
		// display has to cut and fill its rows the same way, or a row with
		// such characters would not end at the frame.
		if msg.Mode == ansi.ModeUnicodeCore &&
			(msg.Value == ansi.ModeSet || msg.Value == ansi.ModeReset || msg.Value == ansi.ModePermanentlySet) {
			d.cells = ansi.GraphemeWidth
			// The notice of a damaged book is wrapped by cells, and its
			// rows count for the last position. A new view, as at a resize:
			// a last position further on shows more of the place a held
			// reader stands before (#160).
			d = d.resized(d.width, d.height)
		}

		// The answer to Init: a terminal that has alternate scroll and has
		// it off is asked to switch it on, so that the wheel scrolls the
		// reader that does not take the mouse. One that has it on already,
		// or does not answer, is left as it is.
		if msg.Mode == altScroll && msg.Value == ansi.ModeReset && d.mouseSelects && !d.altScrollSet {
			d.altScrollSet = true
			return d, tea.Raw(ansi.SetMode(altScroll))
		}
	}

	return d, nil
}

// withoutNotices returns the display with the notices of the bottom line
// taken down that go with msg: a key, a paste, a click or a turn of the
// wheel takes down every notice, a change of the terminal all but the
// guessed place, and in a terminal that is too small, where it cannot be
// seen, the guessed place stays.
func (d display) withoutNotices(msg tea.Msg) display {
	switch msg.(type) {
	case tea.WindowSizeMsg, tea.KeyPressMsg, tea.PasteMsg, tea.MouseWheelMsg, tea.MouseClickMsg:
		d.copied = false
		d.search.notice = ""
		d.noContents = false
		d.settingsNotice = pathNotice{}
	}
	switch msg.(type) {
	case tea.KeyPressMsg, tea.PasteMsg, tea.MouseWheelMsg, tea.MouseClickMsg:
		if !d.tooSmall() {
			d.book.placeNotice = ""
		}
	}
	return d
}

// keepsNotices tells whether msg leaves the notices of the bottom line
// where they are: a modifier key alone, which is no key here, and Ctrl+L,
// which draws the same screen again, notice and all (#160); and a click in
// the reader that does not turn the page, any button, which changes nothing
// on the screen (#225).
func (d display) keepsNotices(msg tea.Msg) bool {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return isModifierKey(tea.Key(msg)) || isRedraw(tea.Key(msg))
	case tea.MouseClickMsg:
		return d.readerHasClick() &&
			(msg.Button != tea.MouseLeft || d.mouseSelects || d.clickTurn(msg.Y) == 0)
	}
	return false
}

// resized returns the display in a terminal of another size. The frames
// follow the terminal. The session is told the width of the text and the
// rows of it that are drawn (drawnRowsOf): it formats the book again for a
// new width, with the same text at the top (issue #13), and the rows that
// are shown can bring the last line onto the screen or take it off. In a
// terminal that is too small the text keeps the width of the smallest one
// that is not (textWidth), and gets the width of the terminal when it is
// made large enough; no row of it is drawn until then. The library shows as
// many rows as it has room for now.
func (d display) resized(width, height int) display {
	d.width, d.height = width, height
	// the session tells a place that is a guess once; it stays until the
	// first key, paste or mouse event (update)
	placeNotice := d.book.placeNotice
	d = d.held(d.session.ReaderResized(textWidth(width), drawnRowsOf(width, height)))
	d.book.placeNotice = placeNotice
	if d.libraryOpen {
		d.library = d.library.fitted(d.libraryPage())
	}
	if d.contentsOpen {
		d.contents = d.contents.fitted(d.contentsPage())
	}
	if d.settingsOpen {
		d.settings = d.settings.shown(d.settingsListRows())
	}
	return d
}

// pressed returns the display after a key press.
//
// Ctrl+Q twice ends the program, whatever is on the screen. Any key between
// the two takes the first one back, and then does what it always does - but
// for Escape, which only takes the Ctrl+Q back. The mouse takes nothing
// back.
func (d display) pressed(key tea.Key) (tea.Model, tea.Cmd) {
	if isModifierKey(key) {
		return d, nil
	}

	// a key between the click that opened the open list and the next click
	// makes the two no double click
	d.settings.values.byClick = false

	// Any key comes back from the preview of the settings screen and does
	// nothing else, Escape among them: it was pressed to stop looking. But
	// Ctrl+Q twice quits from any view, the preview too, so a Ctrl+Q there
	// comes back and is the first of the two - or quits, when it is the
	// second: a click on the label after the first takes nothing back. In a
	// terminal too small the notice has the keys, as below.
	if d.settingsOpen && d.settings.previewing && !d.tooSmall() {
		if isCtrlQ(key) && d.quitting {
			return d, tea.Quit
		}
		d.quitting = isCtrlQ(key)
		return d.previewEnded(), nil
	}

	// A terminal sends Alt with a key as Escape followed by the key, and
	// Escape followed at once by a key cannot be told from that. This
	// program has no use for Alt, so such a key is what it may have been as
	// well: Escape, and then the key. A character typed with AltGr is no
	// such key: it is the character.
	if typed, ok := typedWithAltGr(key); ok {
		key = typed
	} else if key.Mod.Contains(tea.ModAlt) {
		d = d.pressedOne(tea.Key{Code: tea.KeyEscape})
		key = withoutAlt(key)
	}

	if isCtrlQ(key) {
		if d.quitting {
			return d, tea.Quit
		}
		d.quitting = true
		return d, nil
	}

	// q ends the program at once, but only where it types nothing: in the
	// reader (issue #112), but for its entry line of the search. Ctrl+L
	// takes a Ctrl+Q back like any other key.
	inReader := !d.tooSmall() && d.keyView() == app.ViewReader && !d.search.entering
	if inReader && isReaderQuit(key) {
		return d, tea.Quit
	}
	if isRedraw(key) {
		d.quitting = false
		return d, tea.ClearScreen
	}

	// c copies the text on the screen, through the terminal (issue #147).
	if inReader && isReaderCopy(key) {
		d.quitting = false
		d.copied = true
		return d, tea.SetClipboard(d.screenText())
	}

	return d.pressedOne(key), nil
}

// pressedOne returns the display after a key that is not Ctrl+Q.
func (d display) pressedOne(key tea.Key) display {
	if d.quitting {
		d.quitting = false
		if isEscape(key) {
			return d
		}
	}
	if d.tooSmall() {
		return d
	}

	switch {
	case d.helpOpen:
		return d.helpPressed(key)
	case d.search.entering && d.keyView() == app.ViewReader:
		return d.entryPressed(key)
	case isHelpKey(key, d.keyView()):
		return d.openHelp()
	case d.asking:
		return d.questionPressed(key)
	case d.libraryOpen:
		return d.libraryPressed(key)
	case d.contentsOpen:
		return d.contentsPressed(key)
	case d.settingsOpen:
		return d.settingsPressed(key)
	}
	return d.readerPressed(key)
}

// pasted returns the display after text was pasted into the terminal. It is
// not typed: a letter of it is no key of the reader, and a line break in it
// opens no book. In the library it is added to the filter, and in the entry
// line of the search to what is typed there, as far as it is text.
func (d display) pasted(text string) display {
	if d.tooSmall() || d.helpOpen || d.asking || d.settingsOpen {
		return d
	}
	if !d.libraryOpen {
		if d.search.entering {
			return d.entryTyped(text)
		}
		return d
	}
	return d.libraryTyped(plain(text))
}

// wheeled returns the display after a turn of the mouse wheel.
func (d display) wheeled(button tea.MouseButton) display {
	switch {
	case d.tooSmall(), d.asking && !d.helpOpen:
		return d
	case d.helpOpen:
		return d.helpWheeled(button)
	case d.libraryOpen:
		return d.libraryWheeled(button)
	case d.contentsOpen:
		return d.contentsWheeled(button)
	case d.settingsOpen:
		return d.settingsWheeled(button)
	case d.search.entering:
		return d
	}
	return d.readerWheeled(button)
}

// clicked returns the display after a mouse button was pressed. A click is
// where the button goes down: moving the mouse with the button held is
// another message, which no view acts on. While the entry line of the
// search is open neither a click nor the wheel moves the book (#160): the
// line has the keys, and a move under it would change where the search
// begins.
func (d display) clicked(mouse tea.Mouse) display {
	if d.tooSmall() || d.helpOpen {
		return d
	}
	// any button comes back from the preview of the settings screen, and
	// does nothing else
	if d.settingsOpen && d.settings.previewing {
		return d.previewEnded()
	}
	if mouse.Button != tea.MouseLeft {
		return d
	}

	switch {
	case d.asking:
		return d.questionClicked(mouse.X, mouse.Y)
	case d.libraryOpen:
		return d.libraryClicked(mouse.X, mouse.Y)
	case d.contentsOpen:
		return d.contentsClicked(mouse.X, mouse.Y)
	case d.settingsOpen:
		return d.settingsClicked(mouse.X, mouse.Y)
	case d.search.entering:
		return d
	}
	return d.readerClicked(mouse.Y)
}

// readerHasClick tells whether the reader is the view a click goes to: no
// question, list or entry line over it, the help closed and the terminal
// large enough.
func (d display) readerHasClick() bool {
	return !d.tooSmall() && !d.helpOpen && !d.asking && !d.libraryOpen && !d.contentsOpen &&
		!d.settingsOpen && !d.search.entering
}

// released returns the display after a mouse button was let go. Only the
// buttons of a question wait for that.
func (d display) released(mouse tea.Mouse) display {
	if d.tooSmall() || d.helpOpen || !d.asking {
		return d
	}
	return d.questionReleased(mouse.X, mouse.Y)
}

// leavesMouse tells whether the program leaves the mouse to the terminal
// now: in the reader, and in the help over it, if the settings say so. The
// library, its question, the table of contents and the settings screen
// always take it: they are lists to choose from, with no text to select.
func (d display) leavesMouse() bool {
	return d.mouseSelects && !d.libraryOpen && !d.asking && !d.contentsOpen && !d.settingsOpen
}

// View is part of tea.Model: what the terminal shows, and how the terminal is
// used for it.
func (d display) View() tea.View {
	var view tea.View

	// The program has the whole terminal, and gives back what was on it when
	// it ends. There is no cursor: nothing has one here.
	view.AltScreen = true
	// Clicks and the wheel. This is the least Bubble Tea offers; it also
	// reports the mouse while a button is held, which is not used. A reader
	// that leaves the mouse to the terminal does not ask for it.
	view.MouseMode = tea.MouseModeCellMotion
	if d.leavesMouse() {
		view.MouseMode = tea.MouseModeNone
	}
	// With a keyboard layout that has no Latin letters, a terminal that can
	// names the key as it is on a US keyboard as well: see isCtrlQ.
	view.KeyboardEnhancements.ReportAlternateKeys = true

	if d.tooSmall() {
		view.SetContent(d.notice())
		return view
	}

	screen := newCanvas(d.width, d.height, d.cells, d.style)
	switch {
	case d.asking:
		d.drawLibrary(screen, frameBehind)
		d.drawQuestion(screen)
	case d.libraryOpen:
		d.drawLibrary(screen, frameOnTop)
	case d.contentsOpen:
		d.drawContents(screen)
	case d.settingsOpen && !d.settings.previewing:
		d.drawSettings(screen)
	default:
		d.drawReader(screen)
	}
	if d.helpOpen {
		d.drawHelp(screen)
	}
	d.drawKeyHint(screen)
	view.SetContent(screen.String())

	return view
}

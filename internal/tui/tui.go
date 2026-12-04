// Package tui is the display of the program: what it draws on the terminal
// and what it reads from it, with Bubble Tea (charm.land/bubbletea/v2).
//
// What the program does is the session's (app.Session); this package tells
// it what the user did and draws what it answers. It is the only package
// that imports the Charm libraries (imports_test.go), so that they can be
// replaced by replacing the package. That was done once: the program was
// written with clui and termbox-go, and this display took the place of that
// one (issue #19). It shows the screen the program always had, for the same
// keys; the terminal tests (internal/termtest) hold it to that.
//
// The display is one model of a Bubble Tea program (display.go) with three
// views: the reader (reader.go), the library (library.go) and the question
// whether to remove a book from the library (confirm.go). Each is drawn on a
// canvas of the cells of the terminal (canvas.go).
package tui

import (
	"errors"
	"fmt"
	"io"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/harleypig/termreader/internal/app"
	cf "github.com/harleypig/termreader/internal/config"
)

// openTerminal opens the terminal the display is shown in (see terminal). It
// is a variable so that tests can run without a terminal.
var openTerminal = openTTY

// Run starts the terminal UI, shows the book and returns after the user
// closes the application. The reading progress is saved before returning.
// session is the session the UI is the display of; of the settings, conf,
// the display itself needs the colours and readerMouse only. book is the
// book to show; it is read before the UI starts (app.ReadBook), its
// FileName is the open path of the book (see app.Session.ChooseBook).
//
// If there is no usable terminal, an error that wraps app.ErrNoTerminal is
// returned, the session is as it was and nothing was written to a terminal.
// If the book cannot be shown, an error is returned and nothing is saved; the
// terminal is not touched then either. A book that is shown is added to the
// library at once (app.Session.Start). If that failed, or the progress of
// the book could not be saved, an error tells what was lost
// (app.Session.Finish). The terminal is restored before Run returns in every
// case, so the caller can print the error.
//
// In a terminal smaller than app.MinTerminalWidth x app.MinTerminalHeight a
// notice is shown instead of the views until the terminal is large enough.
func Run(conf *cf.Config, session *app.Session, book *app.Book) error {
	term, err := openTerminal()
	if err != nil {
		return fmt.Errorf("%w: %w", app.ErrNoTerminal, err)
	}
	defer term.close()

	// The book is formatted to fit the width of the reader, which is why the
	// size of the terminal is known before anything is drawn, and with it
	// whether the book can be shown at all.
	start, err := startDisplay(conf, session, book, term.width, term.height)
	if err != nil {
		return err
	}

	// A terminal that is closed under the program ends the display, and
	// does not end the process before the place is saved.
	hangup, stopWatching := watchHangup()
	defer stopWatching()

	shown := show(start, term.in, term.out, hangup)

	// Whatever happened to the display, the place in the book is saved: a
	// terminal that went away must not cost it.
	return app.JoinErrors(shown, session.Finish())
}

// startDisplay starts session on book in a terminal of cols x rows and
// returns the display that shows it (app.Session.Start). Run starts with it,
// and so do the tests of the display, so that a change to what Run gives the
// session is a change to what they test.
func startDisplay(conf *cf.Config, session *app.Session, book *app.Book, cols, rows int) (display, error) {
	view, err := session.Start(book, textWidth(cols), drawnRowsOf(cols, rows))
	if err != nil {
		return display{}, err
	}
	return newDisplay(conf, session, view, cols, rows), nil
}

// show runs the display on a terminal that is read from in and drawn on
// out, and returns when the program is closed. Something sent on hangup
// closes it as well. The error is nil if the user closed it or the program
// was asked to end; the terminal is as it was before in every case.
func show(start display, in io.Reader, out io.Writer, hangup <-chan os.Signal) error {
	program := tea.NewProgram(start,
		tea.WithInput(in),
		tea.WithOutput(out),
		// for a terminal that does not tell its size; one that does is asked
		// again when the program starts
		tea.WithWindowSize(start.width, start.height),
		// The colours of the settings are the sixteen every terminal has, and
		// they are drawn as they are configured: what the terminal says about
		// itself, or NO_COLOR, would otherwise take them away.
		tea.WithColorProfile(colorprofile.ANSI),
	)

	hungUp := false
	ended, watched := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(watched)
		select {
		case <-hangup:
			hungUp = true
			// as the UI library does with SIGTERM; Send returns once the
			// program has ended, also if it ended before taking this
			program.Send(tea.QuitMsg{})
		case <-ended:
		}
	}()

	final, err := program.Run()
	close(ended)
	<-watched

	// The terminal's alternate scroll, if the display switched it on, is
	// switched off again: the terminal had it off before.
	if shown, ok := final.(display); ok && shown.altScrollSet {
		io.WriteString(out, ansi.ResetMode(altScroll))
	}

	// An interrupt from outside (SIGINT; Ctrl+C is a key here) ends the
	// program like a request to end it (SIGTERM) does: it is no failure of
	// the display. Neither is what failed on a terminal that was closed under
	// it, which nothing could be drawn on any more.
	if err == nil || errors.Is(err, tea.ErrInterrupted) || hungUp {
		return nil
	}
	return fmt.Errorf("the terminal UI stopped: %w", err)
}

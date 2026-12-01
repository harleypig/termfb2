package tui

import "os"

// watchHangup returns a channel that is never sent anything, and what stops
// nothing. Windows has no hangup: Go hands a console window that is closed
// to a program as SIGTERM (see os/signal), which the UI library ends the
// display on. That this saves the place in time on a real console was not
// checked: Windows ends the process a few seconds after the event.
func watchHangup() (hangup <-chan os.Signal, stop func()) {
	return nil, func() {}
}

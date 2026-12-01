//go:build !windows

package tui

import (
	"os"
	"os/signal"
	"syscall"
)

// watchHangup returns a channel that is sent a hangup of the terminal
// (SIGHUP), and what stops that. Closing the terminal window sends one.
// Until stop is called a hangup does not end the process, which is what it
// does by default and what the UI library leaves it to do: Run ends the
// display on it and saves the place in the book first.
func watchHangup() (hangup <-chan os.Signal, stop func()) {
	c := make(chan os.Signal, 1)
	signal.Notify(c, syscall.SIGHUP)
	return c, func() { signal.Stop(c) }
}

//go:build !windows

package tui

// Only the console of Windows has a state that closeUI looks after (see
// console_windows.go). A terminal that is drawn on with escape sequences
// tells its size itself, and the terminal library changes nothing about it.

type consoleState struct {
	area consoleArea
}

func readConsole() (consoleState, bool) { return consoleState{}, false }

func restoreConsoleModes(consoleState) {}

func setConsoleArea(consoleArea) {}

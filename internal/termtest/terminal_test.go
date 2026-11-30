//go:build terminal

package termtest

// A terminal is what the program under test runs in. There are two: a tmux
// session (terminal_tmux_test.go), for the build of the program that draws
// with escape sequences, and a pseudo-console (terminal_windows_test.go), for
// the Windows build, which draws through the console API. Session and all
// the helpers of the tests are written against this interface, so that the
// same tests run in both.
//
// Each of the two files also has:
//
//	startTerminal(command) (terminal, error)   starts a command in a new terminal
//	noTerminal() string                        why there is no terminal here, or ""
//	exeSuffix                                  the ending of a program's file name
type terminal interface {
	// Press sends one key by its tmux name: "Down", "PageUp", "F2", "Enter",
	// "Escape", "BSpace", "DC", "Space", "Tab", "C-q", or a single character.
	Press(key string) error
	// Send sends a text as it is, in one piece.
	Send(text string) error
	// Resize changes the size of the terminal.
	Resize(cols, rows int) error
	// Screen returns the characters on the screen, every line of the
	// terminal followed by a line feed.
	Screen() (string, error)
	// Colours returns the lines first to last of the screen (from 0; all
	// lines from first on if last is negative) in the form of "tmux
	// capture-pane -e": the characters, with the escape sequences that select
	// bold text and the colours where these change. Before the first
	// character everything is taken to be the terminal's default.
	Colours(first, last int) (string, error)
	// Exit tells whether the command has ended and, if so, its exit code.
	// The terminal stays open, with what the command left on the screen.
	Exit() (code int, ended bool, err error)
	// Close ends the command if it still runs, and frees the terminal.
	Close()
}

// command is what startTerminal starts.
type command struct {
	// Words are the program and its arguments.
	Words []string
	// Cols and Rows are the size of the terminal.
	Cols, Rows int
	// Env is the whole environment, as "NAME=value".
	Env []string
	// Stderr names the file that takes the standard error of the program:
	// a terminal has one stream of output, and that is the screen.
	Stderr string
}

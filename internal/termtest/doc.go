// Package termtest holds the terminal tests: they start the real termfb2
// binary in a real terminal, press keys, and check what is on the screen and
// what is on disk afterwards.
//
// The program draws in two ways, so there are two terminals, behind one
// interface (terminal_test.go); the same tests run in both:
//
//   - On Linux and macOS the terminal is a tmux session of a fixed size.
//     tmux gives the program a terminal to draw on with escape sequences,
//     takes key names to send, and hands back the screen as plain text.
//   - On Windows the program draws through the console API. The terminal is
//     a pseudo-console (ConPTY) there: the console host carries out the
//     calls of the program and writes the result as escape sequences, which
//     a terminal emulator in the test process turns into the screen. Keys
//     are sent as the escape sequences of a terminal.
//
// The tests are behind the build tag "terminal", so that `go test ./...`
// needs neither tmux nor a terminal:
//
//	go test -tags terminal ./internal/termtest
//
// On Windows that tests the Windows build in a pseudo-console.
// scripts/terminal-tests.sh can also build for Linux and run the tests in
// tmux in the Windows Subsystem for Linux, which is the code path of the
// other systems:
//
//	scripts/terminal-tests.sh            (Windows: Linux build in WSL)
//	scripts/terminal-tests.sh console    (Windows: Windows build, pseudo-console)
//	scripts/terminal-tests.sh both
//
// Not every test can pass on the Windows console. Such a test is skipped
// there with a reason that starts with "windows:" and says what differs:
// something the program does differently on Windows, or something the
// terminal of the tests cannot do. In particular:
//
//   - Tests that run a shell command line and read the bytes written to the
//     terminal (StartShell, StartProgram) need a POSIX shell and tmux. What
//     comes out of a pseudo-console is written by the console host, not by
//     the program.
//   - The Windows console knows neither TERM nor the permission bits of
//     chmod.
//   - A cell of the Windows console has sixteen colours for the text and for
//     the background and nothing else: bold text is text in a bright colour,
//     reverse video is the two colours swapped, and the terminal's own
//     colours are white on black. Session.Colours reports them the way the
//     program means them (see Colours in terminal_windows_test.go).
//   - The temporary directory of the tests is put at the top of the drive,
//     in a directory with only digits in its name: the usual one is below
//     the home directory, and the filter of the library would find the name
//     of the user in the path of every book.
//
// The two packages that make the Windows terminal
// (github.com/UserExistsError/conpty and github.com/hinshun/vt10x) are
// imported by terminal_windows_test.go only: the program does not depend on
// them.
//
// While the UI library is replaced (issue #19) the program has two displays,
// and the tests run against either: the one it uses, drawn with clui, and,
// with TERMFB2_UI=tea, the one that is written with Bubble Tea. They are the
// same tests, and the new display has to pass them as they are. Two kinds of
// test end early on the new display, skipped with a reason that starts with
// "new display:" (display_test.go): a test that goes on to the library,
// which that display does not have yet, and a test of something that only
// the old libraries do. The new display draws with escape sequences on
// Windows as well; what is said above about the console API is about the
// old one. The terminals of the tests are the same for both.
//
// Environment:
//
//   - TERMFB2_BIN: a termfb2 binary to test. Without it the tests build one
//     with the Go toolchain.
//   - TERMFB2_UI: the display the program draws with, which is the variable
//     the program reads itself: "tea" for the new one, anything else or
//     nothing for the one it uses.
//   - TERMFB2_KNOWN_BUGS: if set, the tests that are skipped because of a
//     known bug run as well, to see whether the bug is still there.
//
// scripts/terminal-tests.sh hands the last two over to the Linux subsystem
// when it runs the tests there.
package termtest

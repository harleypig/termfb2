// Package termtest holds the terminal tests: they start the real termfb2
// binary in a real terminal, press keys, and check what is on the screen and
// what is on disk afterwards.
//
// The terminal is a tmux session of a fixed size. tmux gives the program a
// terminal to draw on, takes key names to send, and hands back the screen as
// plain text.
//
// The tests are behind the build tag "terminal", so that `go test ./...`
// needs neither tmux nor a terminal:
//
//	go test -tags terminal ./internal/termtest
//
// On Windows there is no tmux; scripts/terminal-tests.sh builds for Linux and
// runs the tests in the Windows Subsystem for Linux. The Windows console
// itself, which the Windows build draws on through another code path, is not
// covered by these tests.
//
// Environment:
//
//   - TERMFB2_BIN: a termfb2 binary to test. Without it the tests build one
//     with the Go toolchain.
//   - TERMFB2_KNOWN_BUGS: if set, the tests that are skipped because of a
//     known bug run as well, to see whether the bug is still there. (Through
//     scripts/terminal-tests.sh on Windows, also set WSLENV=TERMFB2_KNOWN_BUGS
//     to hand the variable over to the Linux subsystem.)
package termtest

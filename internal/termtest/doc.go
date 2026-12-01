// Package termtest holds the terminal tests: they start the real termfb2
// binary in a real terminal, press keys, and check what is on the screen and
// what is on disk afterwards.
//
// The program draws with escape sequences on every system, but a terminal
// is not the same thing everywhere, so there are two, behind one interface
// (terminal_test.go); the same tests run in both:
//
//   - On Linux and macOS the terminal is a tmux session of a fixed size.
//     tmux gives the program a terminal to draw on, takes key names to send,
//     and hands back the screen as plain text.
//   - On Windows the terminal is a pseudo-console (ConPTY): the console host
//     reads what the program writes, keeps a console, and writes what a
//     terminal has to show of it as escape sequences, which a terminal
//     emulator in the test process turns into the screen. Keys are sent as
//     the escape sequences of a terminal, and the program reads them as the
//     key events of a console.
//
// The tests are behind the build tag "terminal", so that `go test ./...`
// needs neither tmux nor a terminal:
//
//	go test -tags terminal ./internal/termtest
//
// On Windows that tests the Windows build in a pseudo-console.
// scripts/terminal-tests.sh can also build for Linux and run the tests in
// tmux in the Windows Subsystem for Linux, which is how the program meets a
// terminal on the other systems:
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
//   - The console host does not write the text colour of a cell without a
//     character that has the terminal's own background, and the emulator of
//     the tests takes every character for one cell (windowsBlankCells and
//     the two constants after it in session_test.go).
//   - The emulator keeps reverse video and bold in a way of its own;
//     Session.Colours reports them the way the program means them (see
//     Colours in terminal_windows_test.go).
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
// Two more kinds of test are skipped, on every system:
//
//   - A test that describes how the program should behave but does not
//     behave today, with a reason that starts with "known bug:" and names
//     the issue (knownBug in platform_helpers_test.go).
//   - A test that asserts what only the libraries did that the program was
//     first drawn with, clui on termbox-go, which the display written with
//     Bubble Tea replaced (issue #19). Most of the tests were written
//     against that display, and the one that draws now passes them as they
//     were. The few it does not are for the owner to decide, in issue #110;
//     until then they are skipped with a reason that starts with "issue
//     #110:" (undecided_test.go). Where a comment in these tests speaks of
//     "the first UI library", that is clui.
//
// Environment:
//
//   - TERMFB2_BIN: a termfb2 binary to test. Without it the tests build one
//     with the Go toolchain.
//   - TERMFB2_KNOWN_BUGS: if set, the tests that are skipped because of a
//     known bug run as well, to see whether the bug is still there.
//
// scripts/terminal-tests.sh hands the second over to the Linux subsystem
// when it runs the tests there.
package termtest

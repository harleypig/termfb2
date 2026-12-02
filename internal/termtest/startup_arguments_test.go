//go:build terminal

package termtest

import "testing"

// Only one book can be opened: a second one on the command line is a usage
// error, and neither book is opened (#51).
func TestStartupTooManyArguments(t *testing.T) {
	dir := t.TempDir()
	first := Book(t, dir, "english.fb2")
	second := Book(t, dir, "reader-long.fb2")

	s := StartProgram(t, ShellOptions{Options: Options{Dir: dir}}, binary, first, second)

	s.ExpectCleanFailure(2, "termfb2: too many arguments: only one book can be opened",
		"Usage: termfb2 [-config-dir DIR] [-o NAME=VALUE]... [BOOK]")
	expectNothingSaved(t, s.ConfDir)
	s.ExpectTerminalGivenBack()
}

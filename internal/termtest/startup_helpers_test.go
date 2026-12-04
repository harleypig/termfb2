//go:build terminal

package termtest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/harleypig/termreader/internal/testsupport"
)

// Helpers of the tests for start-up, exit and what is saved.

const (
	// shellPrompt is the prompt of the shell that a ShellSession leaves in
	// the terminal after the program has ended.
	shellPrompt = "termtest-shell>"
	// startupEndMarker is written to the terminal when the program has ended, so
	// that what the program itself wrote can be told from what came later.
	// It has no spaces: the console host of Windows may write a space as a
	// move of the cursor.
	startupEndMarker = "[termtest:the-program-has-ended]"
)

// ShellSession is a Session that runs a whole shell command line instead of
// only the program, records every byte that is written to the terminal, and
// leaves an interactive shell behind when the command has ended. It is for
// what a Session cannot show: whether the terminal was ever switched to the
// UI, in what state the program leaves the terminal, another binary, another
// current directory, redirections.
//
// The shell is a POSIX shell in tmux, and cmd.exe in the pseudo-console of
// Windows; a test writes its command line with shellLine, shellWord, inDir
// and the redirections (outputTo, inputFrom, pipeTo, nullDevice), which
// each terminal file spells for its shell. On Windows what is recorded is
// what the console host writes for the terminal, not the bytes of the
// program, and the checks of the UI and the terminal state say what they
// mean there (uiStartedProblem, expectShellUsable).
type ShellSession struct {
	*Session

	rawFile string
}

// ShellOptions change how a ShellSession is started.
type ShellOptions struct {
	Options

	// StderrOnScreen leaves the standard error of the command on the
	// terminal, where a reader sees it, instead of collecting it in a file.
	// Stderr returns nothing then.
	StderrOnScreen bool
}

// shellLine makes a shell command line of a program and its arguments.
func shellLine(program string, args ...string) string {
	words := []string{shellWord(program)}
	for _, arg := range args {
		words = append(words, shellWord(arg))
	}
	return strings.Join(words, " ")
}

// StartShell runs a shell command line in a new terminal. The exit code of
// the session is the one of the command line.
func StartShell(t *testing.T, opts ShellOptions, line string) *ShellSession {
	t.Helper()

	if noShell != "" {
		t.Skip(noShell)
	}
	if opts.Cols == 0 {
		opts.Cols, opts.Rows = 80, 24
	}
	s := &ShellSession{Session: &Session{
		t:       t,
		Dir:     opts.Dir,
		ConfDir: opts.ConfDir,
	}}
	if s.Dir == "" {
		s.Dir = t.TempDir()
	}
	if s.ConfDir == "" {
		s.ConfDir = filepath.Join(s.Dir, "conf")
	}
	if !opts.Spaced {
		pinUnspaced(t, s.ConfDir)
	}
	run := t.TempDir()
	s.stderrFile = filepath.Join(run, "stderr")
	s.rawFile = filepath.Join(run, "raw")

	stderrFile := s.stderrFile
	if opts.StderrOnScreen {
		stderrFile = ""
	}
	term, err := startShell(shell{
		Line:   line,
		Cols:   opts.Cols,
		Rows:   opts.Rows,
		Env:    sessionEnv(s.ConfDir, opts.Env),
		Stderr: stderrFile,
		Raw:    s.rawFile,
		Dir:    run,
	})
	if err != nil {
		t.Fatalf("cannot start the terminal: %v", err)
	}
	s.term = term
	s.cleanup(func() {
		if raw, err := os.ReadFile(s.rawFile); err == nil {
			t.Logf("written to the terminal:\n%q", raw)
		}
	})

	return s
}

// shell is what startShell starts: a shell command line in a terminal, with
// every byte that is written to that terminal recorded in a file (in tmux;
// on Windows what the console host wrote is kept by the terminal itself).
// When the command line has ended, startupEndMarker is written to the
// terminal and an interactive shell with the prompt shellPrompt takes over.
type shell struct {
	// Line is the command line, for the shell of the terminal: a POSIX shell
	// in tmux, cmd.exe on Windows.
	Line string
	// Cols and Rows are the size of the terminal.
	Cols, Rows int
	// Env is the whole environment, as "NAME=value".
	Env []string
	// Stderr names the file that takes the standard error of the command
	// line; it stays on the terminal if this is empty.
	Stderr string
	// Raw names the file that takes every byte written to the terminal.
	Raw string
	// Dir is a directory for files of the terminal's own.
	Dir string
}

// StartProgram runs a termreader binary, which need not be the one under test
// in its usual place, with the given arguments in a ShellSession.
func StartProgram(t *testing.T, opts ShellOptions, program string, args ...string) *ShellSession {
	t.Helper()
	return StartShell(t, opts, shellLine(program, args...))
}

// RawSoFar returns every byte that the program wrote to the terminal until
// now, escape sequences included. On Windows, where the console host does
// not hand them on, it skips the test (noProgramBytes).
func (s *ShellSession) RawSoFar() string {
	s.t.Helper()
	skipOnWindows(s.t, noProgramBytes)
	raw, _ := terminalOutput(s)
	return raw
}

// output waits for the command to end and returns what was written for the
// terminal until then: the bytes of the program in tmux, what the console
// host made of them on Windows.
func (s *ShellSession) output() string {
	s.t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for {
		raw, ended := terminalOutput(s)
		if ended {
			return raw
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("the command did not end; written for the terminal:\n%q", raw)
		}
		time.Sleep(pollInterval)
	}
}

// Raw waits for the command to end and returns every byte that it wrote to
// the terminal, escape sequences included. An empty string means that the
// terminal was not touched at all. On Windows it skips the test, as
// RawSoFar does.
func (s *ShellSession) Raw() string {
	s.t.Helper()
	skipOnWindows(s.t, noProgramBytes)
	return s.output()
}

// RawUntil returns RawSoFar once done holds for it, or, if it never does
// within the wait, what was written by then; the caller says what is
// missing. It is for a test that reads the bytes right after the screen
// showed what follows them: the bytes reach the file of RawSoFar through a
// pipe of tmux's own (pipe-pane into cat), which can be behind the screen
// tmux already shows, so a single read can miss a sequence that is on its
// way.
func (s *ShellSession) RawUntil(done func(raw string) bool) string {
	s.t.Helper()
	raw := s.RawSoFar()
	for deadline := time.Now().Add(waitTimeout); !done(raw) && time.Now().Before(deadline); raw = s.RawSoFar() {
		time.Sleep(pollInterval)
	}
	return raw
}

// clipboardDone returns a test for RawUntil: true once more than before
// clipboard sequences (OSC 52 for "c") were written and the last one has
// come whole, its end included.
func clipboardDone(before int) func(string) bool {
	return func(raw string) bool {
		i := strings.LastIndex(raw, clipboardStart)
		return strings.Count(raw, clipboardStart) > before && strings.ContainsAny(raw[i+len(clipboardStart):], "\a\x1b")
	}
}

// clipboardStart begins the sequence that sets the clipboard.
const clipboardStart = "\x1b]52;c;"

// WaitRaw waits until the text was written to the terminal.
func (s *ShellSession) WaitRaw(text string) {
	s.t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for !strings.Contains(s.RawSoFar(), text) {
		if time.Now().After(deadline) {
			s.t.Fatalf("timed out waiting for %q to be written to the terminal; written:\n%q", text, s.RawSoFar())
		}
		time.Sleep(pollInterval)
	}
}

// Flag returns a tmux format variable of the terminal, like "cursor_flag"
// (1 if the cursor is visible) or "alternate_on" (1 on the alternate screen).
// On Windows only "cursor_flag" is known (terminalFlag).
func (s *ShellSession) Flag(name string) string {
	s.t.Helper()
	flag, err := terminalFlag(s.term, name)
	if err != nil {
		s.t.Fatal(err)
	}
	return flag
}

// ExpectNoUI checks, after the command has ended, that the terminal was
// never switched to the UI (uiStartedProblem): in tmux not a single escape
// sequence was written to it; on Windows the console host never wrote the
// frame of a window, and none is on the screen.
func (s *ShellSession) ExpectNoUI() {
	s.t.Helper()
	if problem := uiStartedProblem(s); problem != "" {
		s.t.Error(problem)
	}
	s.checkNoUI()
}

// ExpectUIShown checks, while the program shows a book, that the terminal
// shows its UI, in the way ExpectNoUI looks for one: what shows that
// ExpectNoUI can tell the difference.
func (s *ShellSession) ExpectUIShown() {
	s.t.Helper()
	expectUIShown(s)
}

// ExpectUILeft checks, after the command has ended, that the program left
// the alternate screen (uiLeftProblem): in tmux the program wrote the switch
// back; on Windows the console host handed it on after the last frame of the
// UI.
func (s *ShellSession) ExpectUILeft() {
	s.t.Helper()
	if problem := uiLeftProblem(s.output()); problem != "" {
		s.t.Error(problem)
	}
}

// ExpectTerminalGivenBack checks, after the command has ended, that the
// terminal is as a shell needs it: the normal screen without anything of the
// UI on it, a prompt, and what expectShellUsable checks for the terminal
// (a visible cursor and typed text that echoes and is run, everywhere).
func (s *ShellSession) ExpectTerminalGivenBack() {
	s.t.Helper()

	screen := strings.Join(s.WaitFor(shellPrompt), "\n")
	if strings.ContainsAny(screen, "╔║╚═") {
		s.t.Errorf("the frame is still on the screen after the program ended:\n%s", screen)
	}
	expectShellUsable(s)
}

// ExpectCleanFailure checks that the program ended with the exit code for an
// error, said why on its standard error in one line that starts with its
// name, and never touched the terminal.
func (s *ShellSession) ExpectCleanFailure(wantCode int, wantInStderr ...string) {
	s.t.Helper()

	if code := s.WaitExit(); code != wantCode {
		s.t.Errorf("exit code = %d, want %d", code, wantCode)
	}
	stderr := s.Stderr()
	if !strings.HasPrefix(stderr, "termreader: ") {
		s.t.Errorf("standard error = %q, want a message that starts with the name of the program", stderr)
	}
	for _, want := range wantInStderr {
		if !strings.Contains(stderr, want) {
			s.t.Errorf("standard error = %q, want it to contain %q", stderr, want)
		}
	}
	if strings.Contains(stderr, "panic") || strings.Contains(stderr, "goroutine") {
		s.t.Errorf("the program crashed:\n%s", stderr)
	}
	s.ExpectNoUI()
	s.WaitFor(shellPrompt)
}

// SavedRecord is a record of the library as it is on disk.
type SavedRecord struct {
	FilePath, Id, Added, Completed string
	LineLast, LineTotal            int
	FirstName, LastName, Title     string
	Sequence, Language, Genre      string
}

// SavedRecords reads the records of the library in a configuration directory.
// Without a library there are none.
func SavedRecords(t *testing.T, confDir string) []SavedRecord {
	t.Helper()
	dir := filepath.Join(confDir, "book.db", "books")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	var records []SavedRecord
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		var r SavedRecord
		if err := json.Unmarshal(data, &r); err != nil {
			t.Fatalf("library record %s: %v\n%s", e.Name(), err, data)
		}
		if r.Id+".json" != e.Name() {
			t.Errorf("library record %s has the ID %q", e.Name(), r.Id)
		}
		records = append(records, r)
	}
	return records
}

// OnlySavedRecord returns the only record of the library, and fails the test if
// there is not exactly one.
func OnlySavedRecord(t *testing.T, confDir string) SavedRecord {
	t.Helper()
	records := SavedRecords(t, confDir)
	if len(records) != 1 {
		t.Fatalf("the library has %d records, want one: %+v", len(records), records)
	}
	return records[0]
}

// PutBook copies a book from testdata to the given path, which may be in a
// directory that does not exist yet, and returns the path.
func PutBook(t *testing.T, name, path string) string {
	t.Helper()
	data, err := os.ReadFile(testdataPath(name))
	if err != nil {
		t.Fatal(err)
	}
	return testsupport.WriteFile(t, path, data)
}

// PutZip writes a zip archive with the given files, name and content in
// turn, and returns its path.
func PutZip(t *testing.T, path string, files ...string) string {
	t.Helper()
	return testsupport.WriteFile(t, path, testsupport.Zip(t, files...))
}

// PutGzip writes a gzip file with the given content and returns its path.
func PutGzip(t *testing.T, path, content string) string {
	t.Helper()
	return testsupport.WriteFile(t, path, testsupport.Gzip(t, []byte(content)))
}

// TestdataText returns the content of a file in testdata.
func TestdataText(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(testdataPath(name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// CopyBinary copies the program under test into a directory and returns the
// path of the copy, termreader with the ending of a program (exeSuffix).
func CopyBinary(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "termreader"+exeSuffix)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// TitlePosition returns the line and the number of lines from a title of the
// reader, "[percent%] [line/total] ...". The line counts from 1.
func TitlePosition(t *testing.T, title string) (line, total int) {
	t.Helper()
	if _, err := fmt.Sscanf(title[strings.Index(title, "] [")+2:], "[%d/%d]", &line, &total); err != nil {
		t.Fatalf("no position in the title %q: %v", title, err)
	}
	return line, total
}

// SkipIfRoot skips a test that needs a file the program may not read or
// write: the administrator may read and write everything.
func SkipIfRoot(t *testing.T) {
	t.Helper()
	skipOnWindows(t, "the permission bits that chmod sets do not stop a program from reading a file or writing into a directory")
	if os.Geteuid() == 0 {
		t.Skip("file permissions do not stop the administrator")
	}
}

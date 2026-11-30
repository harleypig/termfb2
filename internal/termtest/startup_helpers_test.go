//go:build terminal

package termtest

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Helpers of the tests for start-up, exit and what is saved.

const (
	// shellPrompt is the prompt of the shell that a ShellSession leaves in
	// the terminal after the program has ended.
	shellPrompt = "termtest-shell>"
	// startupEndMarker is written to the terminal when the program has ended, so
	// that what the program itself wrote can be told from what came later.
	startupEndMarker = "[termtest: the program has ended]"

	// What a terminal is sent to switch to the alternate screen, where the
	// UI is drawn, and to leave it again.
	enterUI = "\x1b[?1049h"
	leaveUI = "\x1b[?1049l"
)

// ShellSession is a Session that runs a whole shell command line instead of
// only the program, records every byte that is written to the terminal, and
// leaves an interactive shell behind when the command has ended. It is for
// what a Session cannot show: whether the terminal was ever switched to the
// UI, in what state the program leaves the terminal, another binary, another
// current directory, redirections.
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
	words := []string{quote(program)}
	for _, arg := range args {
		words = append(words, quote(arg))
	}
	return strings.Join(words, " ")
}

// StartShell runs a shell command line in a new terminal. The exit code of
// the session is the one of the command line.
func StartShell(t *testing.T, opts ShellOptions, line string) *ShellSession {
	t.Helper()

	if opts.Cols == 0 {
		opts.Cols, opts.Rows = 80, 24
	}
	s := &ShellSession{Session: &Session{
		t:       t,
		socket:  fmt.Sprintf("termfb2-test-%d-%d", os.Getpid(), sessionCounter.Add(1)),
		Dir:     opts.Dir,
		ConfDir: opts.ConfDir,
	}}
	if s.Dir == "" {
		s.Dir = t.TempDir()
	}
	if s.ConfDir == "" {
		s.ConfDir = filepath.Join(s.Dir, "conf")
	}
	run := t.TempDir()
	s.exitFile = filepath.Join(run, "exit")
	s.stderrFile = filepath.Join(run, "stderr")
	s.rawFile = filepath.Join(run, "raw")
	gate := filepath.Join(run, "go")

	// The command waits for the gate file, so that the recording of the
	// terminal is running before the first byte is written. After the
	// command the exit code is written down, the end is marked on the
	// terminal, and a shell with a known prompt takes over.
	redirect := " 2>" + quote(s.stderrFile)
	if opts.StderrOnScreen {
		redirect = ""
	}
	script := fmt.Sprintf("while [ ! -e %s ]; do sleep 0.02; done\n{ %s\n}%s\necho $? >%s\necho %s\nENV= PS1=%s exec sh -i",
		quote(gate), line, redirect, quote(s.exitFile), quote(startupEndMarker), quote(shellPrompt+" "))

	cmd := exec.Command("tmux", "-L", s.socket, "-f", "/dev/null",
		"new-session", "-d", "-x", strconv.Itoa(opts.Cols), "-y", strconv.Itoa(opts.Rows),
		"sh", "-c", script)
	cmd.Env = append(os.Environ(), "TERMFB2_CONFIG_DIR="+s.ConfDir)
	cmd.Env = append(cmd.Env, opts.Env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("cannot start tmux: %v\n%s", err, out)
	}

	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("last screen:\n%s", s.dump())
			if stderr := s.Stderr(); stderr != "" {
				t.Logf("standard error:\n%s", stderr)
			}
			if raw, err := os.ReadFile(s.rawFile); err == nil {
				t.Logf("written to the terminal:\n%q", raw)
			}
		}
		exec.Command("tmux", "-L", s.socket, "kill-server").Run()
	})

	s.tmux("pipe-pane", "cat >"+quote(s.rawFile))
	if err := os.WriteFile(gate, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	return s
}

// StartProgram runs a termfb2 binary, which need not be the one under test
// in its usual place, with the given arguments in a ShellSession.
func StartProgram(t *testing.T, opts ShellOptions, program string, args ...string) *ShellSession {
	t.Helper()
	return StartShell(t, opts, shellLine(program, args...))
}

// RawSoFar returns every byte that was written to the terminal until now,
// escape sequences included.
func (s *ShellSession) RawSoFar() string {
	data, _ := os.ReadFile(s.rawFile)
	return string(data)
}

// Raw waits for the command to end and returns every byte that it wrote to
// the terminal, escape sequences included. An empty string means that the
// terminal was not touched at all.
func (s *ShellSession) Raw() string {
	s.t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for {
		raw := s.RawSoFar()
		if i := strings.Index(raw, startupEndMarker); i >= 0 {
			return raw[:i]
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("the command did not end; written to the terminal:\n%q", raw)
		}
		time.Sleep(pollInterval)
	}
}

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
func (s *ShellSession) Flag(name string) string {
	s.t.Helper()
	return strings.TrimSpace(s.tmux("display-message", "-p", "#{"+name+"}"))
}

// ExpectNoUI checks, after the command has ended, that the terminal was
// never switched to the UI: not a single escape sequence was written to it.
func (s *ShellSession) ExpectNoUI() {
	s.t.Helper()
	if raw := s.Raw(); strings.Contains(raw, "\x1b") {
		s.t.Errorf("the terminal was switched to the UI; written to it:\n%q", raw)
	}
}

// ExpectTerminalGivenBack checks, after the command has ended, that the
// terminal is as a shell needs it: the normal screen without anything of the
// UI on it, a visible cursor, no mouse reporting, a prompt, and typed text
// that echoes and is run.
func (s *ShellSession) ExpectTerminalGivenBack() {
	s.t.Helper()

	screen := strings.Join(s.WaitFor(shellPrompt), "\n")
	if strings.ContainsAny(screen, "╔║╚═") {
		s.t.Errorf("the frame is still on the screen after the program ended:\n%s", screen)
	}
	for flag, want := range map[string]string{
		"alternate_on":        "0", // the normal screen
		"cursor_flag":         "1", // the cursor is visible
		"mouse_any_flag":      "0", // no mouse reporting
		"mouse_standard_flag": "0",
		"mouse_button_flag":   "0",
		"keypad_flag":         "0", // the keypad sends its usual keys
		"insert_flag":         "0",
	} {
		if got := s.Flag(flag); got != want {
			s.t.Errorf("terminal state %s = %s after the program ended, want %s", flag, got, want)
		}
	}

	// Typed text echoes: the terminal is out of raw mode. The shell computes
	// the answer, so the answer on the screen is not the echo.
	s.Type("echo typed-$((6*7))")
	s.WaitFor(shellPrompt + " echo typed-$((6*7))")
	s.Press("Enter")
	s.WaitFor("typed-42")

	// The terminal settings as the shell sees them.
	s.Type("stty -a")
	s.Press("Enter")
	s.waitFor("the terminal settings", func(screen []string) bool {
		return strings.Contains(strings.Join(screen, "\n"), "isig")
	})
	settings := " " + strings.Join(strings.FieldsFunc(strings.Join(s.Screen(), " "), func(r rune) bool {
		return r == ' ' || r == ';'
	}), " ") + " "
	for _, mode := range []string{"echo", "icanon", "isig", "icrnl", "opost"} {
		if !strings.Contains(settings, " "+mode+" ") {
			s.t.Errorf("terminal setting %q is off after the program ended; stty -a:\n%s", mode, settings)
		}
	}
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
	if !strings.HasPrefix(stderr, "termfb2: ") {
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

// PutFile writes a file of a test, with the directories above it.
func PutFile(t *testing.T, path string, data []byte) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// PutBook copies a book from testdata to the given path, which may be in a
// directory that does not exist yet, and returns the path.
func PutBook(t *testing.T, name, path string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return PutFile(t, path, data)
}

// PutZip writes a zip archive with the given files, name and content in
// turn, and returns its path.
func PutZip(t *testing.T, path string, files ...string) string {
	t.Helper()
	var packed bytes.Buffer
	w := zip.NewWriter(&packed)
	for i := 0; i+1 < len(files); i += 2 {
		f, err := w.Create(files[i])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(files[i+1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return PutFile(t, path, packed.Bytes())
}

// PutGzip writes a gzip file with the given content and returns its path.
func PutGzip(t *testing.T, path, content string) string {
	t.Helper()
	var packed bytes.Buffer
	w := gzip.NewWriter(&packed)
	if _, err := w.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return PutFile(t, path, packed.Bytes())
}

// TestdataText returns the content of a file in testdata.
func TestdataText(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// CopyBinary copies the program under test into a directory and returns the
// path of the copy.
func CopyBinary(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "termfb2")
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
	if os.Geteuid() == 0 {
		t.Skip("file permissions do not stop the administrator")
	}
}

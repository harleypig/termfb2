//go:build terminal && !windows

package termtest

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"
)

// The terminal of Linux and macOS: a tmux session of a fixed size. tmux
// gives the program a terminal to draw on, takes key names to send, and
// hands back the screen as plain text.

const exeSuffix = ""

func noTerminal() string {
	if _, err := exec.LookPath("tmux"); err != nil {
		return "tmux is not installed"
	}
	return ""
}

// setUp makes sure that no tmux server of the tests outlives the run that
// started it, however the run ends.
//
// A tmux server leaves the process that starts it: when the test process is
// killed (a timeout, Ctrl+C, kill -9), nothing of the test runs any more,
// and the server and the program in it went on running, holding the binary
// in the temporary directory, until somebody stopped them. So the sockets of
// the servers are all in runDir, and a watcher, a process of its own,
// reads a pipe that only the test process writes to. When the test process
// ends, in whatever way, the system closes the pipe; the watcher then stops
// every server whose socket is in runDir and removes runDir. A run that
// ends as it should has closed every terminal before, and the watcher finds
// nothing to stop.
//
// The watcher is in a process group of its own, so that a Ctrl+C in the
// terminal of the tests, which goes to the whole group, does not stop it
// with the tests. What it cannot outlive is a kill of its own, or of every
// process of the user; reapRuns, at the start of the next run, is for that.
func setUp() (cleanup func(), err error) {
	reapRuns()

	watcher := exec.Command("sh", "-c", watcherScript, "watcher", runDir)
	watcher.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	pipe, err := watcher.StdinPipe()
	if err != nil {
		return nil, err
	}
	if err := watcher.Start(); err != nil {
		return nil, fmt.Errorf("cannot start the watcher of the tmux servers: %v", err)
	}
	return func() {
		pipe.Close()
		watcher.Wait()
	}, nil
}

// watcherScript waits for the end of its standard input, then stops every
// tmux server whose socket is in the directory $1, and removes the
// directory.
const watcherScript = `cat >/dev/null
for s in "$1"/tmux-*; do
  [ -S "$s" ] && tmux -S "$s" kill-server 2>/dev/null
done
rm -rf "$1"`

// reapRuns stops what earlier runs of the tests left behind and no watcher
// stopped: the directory of a run whose process is gone (runDirName), with
// the tmux servers whose sockets are in it, and the tmux servers that runs
// before the directories existed started with "tmux -L" under the name
// termreader-test-<process>-<n>.
//
// A run whose process is gone is one whose number no process has. Should
// the system have given the number to a new process since, the leftovers of
// that run stay until that process has ended too.
func reapRuns() {
	runs, _ := filepath.Glob(filepath.Join(os.TempDir(), runDirPrefix+"*"))
	for _, dir := range runs {
		if !processGone(strings.TrimPrefix(filepath.Base(dir), runDirPrefix)) {
			continue
		}
		sockets, _ := filepath.Glob(filepath.Join(dir, "tmux-*"))
		for _, socket := range sockets {
			exec.Command("tmux", "-S", socket, "kill-server").Run()
		}
		os.RemoveAll(dir)
	}

	// The sockets of "tmux -L name" are in tmux-<uid> in TMUX_TMPDIR, or
	// in /tmp. tmux leaves the socket file when its server ends, so most
	// of these are files only: a socket that nothing answers on is removed
	// without starting tmux for it.
	tmpdir := os.Getenv("TMUX_TMPDIR")
	if tmpdir == "" {
		tmpdir = "/tmp"
	}
	old, _ := filepath.Glob(filepath.Join(tmpdir, fmt.Sprintf("tmux-%d", os.Getuid()), "termreader-test-*-*"))
	for _, socket := range old {
		pid, _, _ := strings.Cut(strings.TrimPrefix(filepath.Base(socket), "termreader-test-"), "-")
		if !processGone(pid) {
			continue
		}
		if conn, err := net.Dial("unix", socket); err == nil {
			conn.Close()
			exec.Command("tmux", "-S", socket, "kill-server").Run()
		}
		os.Remove(socket)
	}
}

// processGone tells whether no process has the number pid, written in
// decimal. Not a number is not gone: it is nothing of the tests.
func processGone(pid string) bool {
	n, err := strconv.Atoi(pid)
	if err != nil || n <= 0 {
		return false
	}
	return syscall.Kill(n, 0) == syscall.ESRCH
}

var tmuxCounter atomic.Int64

type tmuxTerminal struct {
	// socket is the path of the private tmux server of this terminal, in
	// runDir, so that it never touches a tmux the developer is using and
	// the watcher of setUp finds it.
	socket string
	// exitFile is where the shell in the terminal writes the exit code of
	// the command.
	exitFile string
	// dir is a directory to remove with the terminal, if not empty.
	dir string
}

func startTerminal(c command) (terminal, error) {
	run, err := os.MkdirTemp("", "termreader-run-")
	if err != nil {
		return nil, err
	}
	words := make([]string, len(c.Words))
	for i, word := range c.Words {
		words[i] = quote(word)
	}
	// When the program ends, its exit code is written down and the terminal
	// is kept open, so that the screen it left can still be read.
	exitFile := filepath.Join(run, "exit")
	script := fmt.Sprintf("%s 2>%s; echo $? >%s; exec sleep 600",
		strings.Join(words, " "), quote(c.Stderr), quote(exitFile))
	t, err := startTmux(c.Cols, c.Rows, c.Env, script, exitFile)
	if err != nil {
		os.RemoveAll(run)
		return nil, err
	}
	t.dir = run
	return t, nil
}

// startTmux runs a shell script in a new tmux session. The script has to
// write the exit code of what it runs to exitFile, and must not end.
func startTmux(cols, rows int, env []string, script, exitFile string) (*tmuxTerminal, error) {
	t := &tmuxTerminal{
		socket:   filepath.Join(runDir, fmt.Sprintf("tmux-%d", tmuxCounter.Add(1))),
		exitFile: exitFile,
	}
	cmd := exec.Command("tmux", "-S", t.socket, "-f", "/dev/null",
		"new-session", "-d", "-x", strconv.Itoa(cols), "-y", strconv.Itoa(rows),
		"sh", "-c", script)
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("cannot start tmux: %v\n%s", err, out)
	}
	return t, nil
}

func (t *tmuxTerminal) tmux(args ...string) (string, error) {
	out, err := exec.Command("tmux", append([]string{"-S", t.socket}, args...)...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("tmux %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out), nil
}

func (t *tmuxTerminal) Press(key string) error {
	_, err := t.tmux("send-keys", key)
	return err
}

func (t *tmuxTerminal) Send(text string) error {
	_, err := t.tmux("send-keys", "-l", text)
	return err
}

func (t *tmuxTerminal) Resize(cols, rows int) error {
	_, err := t.tmux("resize-window", "-x", strconv.Itoa(cols), "-y", strconv.Itoa(rows))
	return err
}

func (t *tmuxTerminal) Screen() (string, error) {
	return t.capture()
}

func (t *tmuxTerminal) Colours(first, last int) (string, error) {
	args := []string{"-e", "-S", strconv.Itoa(first)}
	if last >= 0 {
		args = append(args, "-E", strconv.Itoa(last))
	}
	return t.capture(args...)
}

// capture returns the screen as "tmux capture-pane -p" with these arguments
// hands it back, with the cells that tmux keeps as a tab written as the
// cells without a character that they are on the screen (expandTabs).
func (t *tmuxTerminal) capture(args ...string) (string, error) {
	// the width of the screen first, in the same call, so that the two
	// belong together also while the terminal is resized
	command := append([]string{"display-message", "-p", "#{pane_width}", ";", "capture-pane", "-p"}, args...)
	out, err := t.tmux(command...)
	if err != nil {
		return "", err
	}
	width, screen, _ := strings.Cut(out, "\n")
	cols, err := strconv.Atoi(strings.TrimSpace(width))
	if err != nil {
		return "", fmt.Errorf("tmux %s: no width of the screen in %q", strings.Join(command, " "), out)
	}

	lines := strings.Split(screen, "\n")
	for i, line := range lines {
		lines[i] = expandTabs(line, cols)
	}
	return strings.Join(lines, "\n"), nil
}

// expandTabs returns a line of the screen as capture-pane wrote it, of a
// screen that is cols cells wide, with every tab in it as the cells without
// a character that the tab stands for.
//
// A program may move the cursor to the right with a tab character instead of
// an escape sequence, and Bubble Tea, which the program draws with, does. A
// newer tmux does not take such a tab for a move only: where the cursor
// passes cells without a character, it keeps them as a tab, and capture-pane
// writes a tab for them where an older tmux writes the spaces. (Seen with
// tmux 3.6a, on the runners of GitHub; tmux 3.4 writes spaces.) What is on
// the screen is the same in both: a tab goes to the next column that is a
// multiple of eight, and not past the last column of the screen.
//
// The escape sequences of "capture-pane -e", which select colours, take no
// cell.
func expandTabs(line string, cols int) string {
	if !strings.Contains(line, "\t") {
		return line
	}

	var out strings.Builder
	col := 0
	for len(line) > 0 {
		if strings.HasPrefix(line, "\x1b[") {
			if end := strings.IndexByte(line, 'm'); end >= 0 {
				out.WriteString(line[:end+1])
				line = line[end+1:]
				continue
			}
		}

		r, size := utf8.DecodeRuneInString(line)
		line = line[size:]
		if r != '\t' {
			out.WriteRune(r)
			col += runeWidth(r)
			continue
		}
		next := min((col/8+1)*8, cols-1)
		for ; col < next; col++ {
			out.WriteByte(' ')
		}
	}
	return out.String()
}

func (t *tmuxTerminal) Exit() (code int, ended bool, err error) {
	data, err := os.ReadFile(t.exitFile)
	text := strings.TrimSpace(string(data))
	if err != nil || text == "" {
		return 0, false, nil
	}
	code, err = strconv.Atoi(text)
	if err != nil {
		return 0, true, fmt.Errorf("exit code %q: %v", data, err)
	}
	return code, true, nil
}

func (t *tmuxTerminal) Close() {
	running := t.processes()
	exec.Command("tmux", "-S", t.socket, "kill-server").Run()
	// tmux leaves the socket file when its server ends
	os.Remove(t.socket)
	// A program that is still running gets a hangup and saves the place in
	// its book before it ends (issue #115). It is waited for, so that it
	// does not write into the directories of the test while they are
	// removed.
	for deadline := time.Now().Add(10 * time.Second); len(running) > 0 && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if syscall.Kill(running[0], 0) != nil {
			running = running[1:]
		}
	}
	if t.dir != "" {
		os.RemoveAll(t.dir)
	}
}

// processes returns the process IDs of what runs in the terminal: the shell
// that tmux started and the commands it runs. None if the terminal is gone.
func (t *tmuxTerminal) processes() []int {
	out, err := t.tmux("display-message", "-p", "#{pane_pid}")
	if err != nil {
		return nil
	}
	shell := strings.TrimSpace(out)
	// pgrep exits 1 if the shell has no child; that leaves the shell
	children, _ := exec.Command("pgrep", "-P", shell).Output()
	var pids []int
	for _, field := range strings.Fields(shell + " " + string(children)) {
		if pid, err := strconv.Atoi(field); err == nil {
			pids = append(pids, pid)
		}
	}
	return pids
}

// noWrap says why Options.Wrap cannot be used here, or is empty.
const noWrap = ""

// noSuchFile is what the system says about a file that is not there.
const noSuchFile = "no such file or directory"

// noShell says why a ShellSession cannot be started here, or is empty.
const noShell = ""

// noProgramBytes says why a test cannot read the bytes the program writes
// to the terminal, or is empty.
const noProgramBytes = ""

// The shell of a ShellSession here is a POSIX shell, and its command lines
// are written for it: shellWord, inDir, the redirections below.

// accessDenied is what the system says about a file that may not be
// written.
const accessDenied = "permission denied"

// ReadOnlyDir makes a directory one that the program cannot create files
// in, until the test ends: its permission bits allow no writing. The
// administrator may write everywhere, so the test is skipped for one.
func ReadOnlyDir(t *testing.T, dir string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("file permissions do not stop the administrator")
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
}

// quote makes a string a single word for the shell.
func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// shellWord makes a string a single word for the shell.
func shellWord(s string) string { return quote(s) }

// What a terminal is sent to switch to the alternate screen, where the UI is
// drawn, and to leave it again.
const (
	enterUI = "\x1b[?1049h"
	leaveUI = "\x1b[?1049l"
)

// inDir makes a command line that runs line in the directory dir.
func inDir(dir, line string) string {
	return "cd " + quote(dir) + " && " + line
}

// The redirections of the standard input and output in a POSIX shell.
func outputTo(path string) string  { return " >" + quote(path) }
func inputFrom(path string) string { return " <" + quote(path) }
func pipeTo(path string) string    { return " | cat >" + quote(path) }

const nullDevice = "/dev/null"

// terminalOutput returns every byte written to the terminal of a
// ShellSession until the command line ended (startupEndMarker), and whether
// it has ended.
func terminalOutput(s *ShellSession) (string, bool) {
	data, _ := os.ReadFile(s.rawFile)
	raw := string(data)
	if i := strings.Index(raw, startupEndMarker); i >= 0 {
		return raw[:i], true
	}
	return raw, false
}

// uiStartedProblem tells, from the bytes the program wrote to the terminal,
// why the UI was started, or returns "": the program must not have written
// a single escape sequence.
func uiStartedProblem(s *ShellSession) string {
	if raw := s.output(); strings.Contains(raw, "\x1b") {
		return fmt.Sprintf("the terminal was switched to the UI; written to it:\n%q", raw)
	}
	return ""
}

// expectUIShown checks, while the program shows a book, that the terminal
// was switched to the alternate screen. It is what shows that
// uiStartedProblem can tell a UI from none.
func expectUIShown(s *ShellSession) {
	s.t.Helper()
	if raw := s.RawSoFar(); !strings.Contains(raw, enterUI) {
		s.t.Errorf("the terminal was not switched to the alternate screen; written to it:\n%q", raw)
	}
	if got := s.Flag("alternate_on"); got != "1" {
		s.t.Errorf("alternate_on = %s while the UI is shown, want 1", got)
	}
}

// uiLeftProblem tells why the alternate screen was not left, from the bytes
// written to the terminal until the command line ended, or returns "".
func uiLeftProblem(raw string) string {
	if !strings.Contains(raw, leaveUI) {
		return fmt.Sprintf("the alternate screen was not left; the end of what was written to the terminal:\n%q",
			raw[max(0, len(raw)-200):])
	}
	return ""
}

// messageAfterUIProblem tells why a message of the program was not written
// after the UI was closed, as one line that starts with beginning and ends
// with end, or returns "". raw is every byte written to the terminal until
// the command line ended.
func messageAfterUIProblem(raw, beginning, end string) string {
	left := strings.Index(raw, leaveUI)
	if left < 0 {
		return uiLeftProblem(raw)
	}
	if strings.Contains(raw[:left], "termreader:") {
		return "a message was written while the UI was shown"
	}
	// What follows the last escape sequence is the message; a terminal
	// turns its line end into "\r\n".
	after := raw[left:]
	after = after[strings.LastIndex(after, "\x1b"):]
	message := after[max(0, strings.Index(after, "termreader:")):]
	if !strings.HasPrefix(message, beginning) || !strings.HasSuffix(message, end+"\r\n") ||
		strings.Count(message, "\n") != 1 {
		return fmt.Sprintf("after the UI was closed %q was written, want one line %q ... %q", after, beginning, end)
	}
	return ""
}

// expectShellUsable checks, after the program ended, that the terminal is
// as a shell needs it: a visible cursor, no mouse reporting, the keypad and
// the insert mode as usual, and typed text that echoes and is run, in the
// terminal settings a shell expects.
func expectShellUsable(s *ShellSession) {
	s.t.Helper()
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

// startShell runs a shell command line in a new tmux session.
func startShell(c shell) (terminal, error) {
	exitFile := filepath.Join(c.Dir, "exit")
	gate := filepath.Join(c.Dir, "go")

	// The command waits for the gate file, so that the recording of the
	// terminal is running before the first byte is written. After the
	// command the exit code is written down, the end is marked on the
	// terminal, and a shell with a known prompt takes over.
	redirect := ""
	if c.Stderr != "" {
		redirect = " 2>" + quote(c.Stderr)
	}
	script := fmt.Sprintf("while [ ! -e %s ]; do sleep 0.02; done\n{ %s\n}%s\necho $? >%s\necho %s\nENV= PS1=%s exec sh -i",
		quote(gate), c.Line, redirect, quote(exitFile), quote(startupEndMarker), quote(shellPrompt+" "))

	t, err := startTmux(c.Cols, c.Rows, c.Env, script, exitFile)
	if err != nil {
		return nil, err
	}
	if _, err := t.tmux("pipe-pane", "cat >"+quote(c.Raw)); err != nil {
		t.Close()
		return nil, err
	}
	if err := os.WriteFile(gate, nil, 0o644); err != nil {
		t.Close()
		return nil, err
	}
	return t, nil
}

// terminalFlag returns a tmux format variable of the terminal, like
// "cursor_flag".
func terminalFlag(t terminal, name string) (string, error) {
	out, err := t.(*tmuxTerminal).tmux("display-message", "-p", "#{"+name+"}")
	return strings.TrimSpace(out), err
}

// The terminal of the tests reads a tab that tmux kept as the cells it
// stands for, whatever is in front of it on the line.
func TestTmuxTabsAreTheCellsTheyStandFor(t *testing.T) {
	blank := func(n int) string { return strings.Repeat(" ", n) }
	for _, tt := range []struct {
		name, line string
		cols       int
		want       string
	}{
		{"no tab", "║  Short.   ║", 80, "║  Short.   ║"},
		// as tmux 3.6a wrote a row of the reader: the text ends in column
		// 57, the tabs go to 64, 72 and to the last column, 79
		{"to the border", "║" + blank(26) + "be wrapped onto several lines.\t\t\t║", 80,
			"║" + blank(26) + "be wrapped onto several lines." + blank(22) + "║"},
		{"at 40 columns", "║very long title.\t\t\t║", 40, "║very long title." + blank(22) + "║"},
		{"from the first column", "\t\tx", 80, blank(16) + "x"},
		{"from a column that is a multiple of eight", "12345678\tx", 80, "12345678" + blank(8) + "x"},
		{"between words", "║a\tb\tc║", 80, "║a" + blank(6) + "b" + blank(7) + "c║"},
		// a letter of two bytes is one cell, a wide character two
		{"after Russian text", "║Война\tи мир║", 80, "║Война" + blank(2) + "и мир║"},
		{"after wide characters", "║中文\tx║", 80, "║中文" + blank(3) + "x║"},
		// the sequences that select colours are no cells
		{"with colours", "║\x1b[32m\x1b[44m  Jane\t\tDoe\x1b[39m\x1b[49m║", 80,
			"║\x1b[32m\x1b[44m  Jane" + blank(1) + blank(8) + "Doe\x1b[39m\x1b[49m║"},
		{"in the last column", "1234567\t", 8, "1234567"},
	} {
		got := expandTabs(tt.line, tt.cols)
		if got != tt.want {
			t.Errorf("%s: expandTabs(%q, %d) = %q, want %q", tt.name, tt.line, tt.cols, got, tt.want)
		}
		if strings.Contains(got, "\t") {
			t.Errorf("%s: a tab is left in %q", tt.name, got)
		}
	}
}

//go:build terminal && !windows

package termtest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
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

// setUp prepares the machine for the tests; there is nothing to do here.
func setUp() (cleanup func(), err error) {
	return func() {}, nil
}

var tmuxCounter atomic.Int64

type tmuxTerminal struct {
	// socket names the private tmux server of this terminal, so that it
	// never touches a tmux the developer is using.
	socket string
	// exitFile is where the shell in the terminal writes the exit code of
	// the command.
	exitFile string
	// dir is a directory to remove with the terminal, if not empty.
	dir string
}

func startTerminal(c command) (terminal, error) {
	run, err := os.MkdirTemp("", "termfb2-run-")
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
		socket:   fmt.Sprintf("termfb2-test-%d-%d", os.Getpid(), tmuxCounter.Add(1)),
		exitFile: exitFile,
	}
	cmd := exec.Command("tmux", "-L", t.socket, "-f", "/dev/null",
		"new-session", "-d", "-x", strconv.Itoa(cols), "-y", strconv.Itoa(rows),
		"sh", "-c", script)
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("cannot start tmux: %v\n%s", err, out)
	}
	return t, nil
}

func (t *tmuxTerminal) tmux(args ...string) (string, error) {
	out, err := exec.Command("tmux", append([]string{"-L", t.socket}, args...)...).CombinedOutput()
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
	return t.tmux("capture-pane", "-p")
}

func (t *tmuxTerminal) Colours(first, last int) (string, error) {
	args := []string{"capture-pane", "-p", "-e", "-S", strconv.Itoa(first)}
	if last >= 0 {
		args = append(args, "-E", strconv.Itoa(last))
	}
	return t.tmux(args...)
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
	exec.Command("tmux", "-L", t.socket, "kill-server").Run()
	if t.dir != "" {
		os.RemoveAll(t.dir)
	}
}

// noWrap says why Options.Wrap cannot be used here, or is empty.
const noWrap = ""

// noSuchFile is what the system says about a file that is not there.
const noSuchFile = "no such file or directory"

// noShell says why a ShellSession cannot be started here, or is empty.
const noShell = ""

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

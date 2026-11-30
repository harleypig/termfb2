//go:build terminal

package termtest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// How long to wait for something to appear on the screen, and how often to
// look. Generous, because a loaded CI machine is slow; a test that passes
// returns as soon as the screen is right.
const (
	waitTimeout  = 10 * time.Second
	pollInterval = 40 * time.Millisecond
)

// binary is the termfb2 program under test, set by TestMain.
var binary string

var sessionCounter atomic.Int64

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	if runtime.GOOS == "windows" {
		fmt.Println("terminal tests need tmux; on Windows run scripts/terminal-tests.sh")
		return 0
	}
	if _, err := exec.LookPath("tmux"); err != nil {
		fmt.Println("terminal tests skipped: tmux is not installed")
		return 0
	}

	binary = os.Getenv("TERMFB2_BIN")
	if binary == "" {
		dir, err := os.MkdirTemp("", "termfb2-bin-")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		defer os.RemoveAll(dir)

		binary = filepath.Join(dir, "termfb2")
		build := exec.Command("go", "build", "-o", binary, "../../cmd/termfb2")
		if out, err := build.CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "cannot build termfb2: %v\n%s", err, out)
			return 1
		}
	}

	return m.Run()
}

// Session is one run of termfb2 in a terminal of its own.
type Session struct {
	t *testing.T
	// socket names the private tmux server of this session, so that it never
	// touches a tmux the developer is using.
	socket string
	// Dir is a temporary directory for the books of the test.
	Dir string
	// ConfDir is where the program keeps its settings, last book and library.
	ConfDir string

	exitFile, stderrFile string
}

// Options change how a session is started.
type Options struct {
	// Cols and Rows are the size of the terminal; 80x24 if zero.
	Cols, Rows int
	// Dir and ConfDir continue with the files of an earlier session, to
	// start the program a second time. New temporary ones if empty.
	Dir, ConfDir string
	// Env are extra environment variables, as "NAME=value".
	Env []string
	// Wrap are words put before the program on its command line, to change
	// what the program itself sees: tmux sets TERM for everything it starts,
	// so a test of another terminal type runs "env TERM=linux termfb2 ...".
	Wrap []string
}

// Start runs termfb2 with the given arguments in a new terminal.
func Start(t *testing.T, opts Options, args ...string) *Session {
	t.Helper()

	if opts.Cols == 0 {
		opts.Cols, opts.Rows = 80, 24
	}
	s := &Session{
		t:       t,
		socket:  fmt.Sprintf("termfb2-test-%d-%d", os.Getpid(), sessionCounter.Add(1)),
		Dir:     opts.Dir,
		ConfDir: opts.ConfDir,
	}
	if s.Dir == "" {
		s.Dir = t.TempDir()
	}
	if s.ConfDir == "" {
		s.ConfDir = filepath.Join(s.Dir, "conf")
	}
	run := t.TempDir()
	s.exitFile = filepath.Join(run, "exit")
	s.stderrFile = filepath.Join(run, "stderr")

	// The program draws on the terminal directly, so its standard error can
	// go to a file: that is where its messages before and after the UI are.
	// When it ends, its exit code is written down and the terminal is kept
	// open, so that the screen it left can still be read.
	words := make([]string, 0, len(opts.Wrap)+len(args)+1)
	for _, word := range opts.Wrap {
		words = append(words, quote(word))
	}
	words = append(words, quote(binary))
	for _, arg := range args {
		words = append(words, quote(arg))
	}
	script := fmt.Sprintf("%s 2>%s; echo $? >%s; exec sleep 600",
		strings.Join(words, " "), quote(s.stderrFile), quote(s.exitFile))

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
		}
		exec.Command("tmux", "-L", s.socket, "kill-server").Run()
	})

	return s
}

// quote makes a string a single word for the shell.
func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func (s *Session) tmux(args ...string) string {
	s.t.Helper()
	out, err := exec.Command("tmux", append([]string{"-L", s.socket}, args...)...).CombinedOutput()
	if err != nil {
		s.t.Fatalf("tmux %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

// Screen returns the lines of the terminal, without trailing spaces.
func (s *Session) Screen() []string {
	s.t.Helper()
	lines := strings.Split(strings.TrimRight(s.tmux("capture-pane", "-p"), "\n"), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return lines
}

func (s *Session) dump() string {
	out, err := exec.Command("tmux", "-L", s.socket, "capture-pane", "-p").CombinedOutput()
	if err != nil {
		return fmt.Sprintf("(no screen: %v)", err)
	}
	return string(out)
}

// Title returns the first line of the screen without the frame: the title of
// the window that is on top.
func (s *Session) Title() string {
	s.t.Helper()
	return titleOf(s.Screen())
}

func titleOf(screen []string) string {
	if len(screen) == 0 {
		return ""
	}
	// ╔title═══...═══╗
	// The windows that fill the terminal, the reader and the library, have no
	// buttons in the title bar (#65): the title starts right after the corner,
	// and a title that is cut reaches the other corner. Only the corner is
	// taken off at the left: the title of the reader starts with "[".
	title := strings.TrimPrefix(screen[0], "╔")
	return strings.TrimRight(title, "═╗ ")
}

// Text returns the lines inside the frame of the window: the screen without
// its first and last line and without the border at both sides.
func (s *Session) Text() []string {
	s.t.Helper()
	return textOf(s.Screen())
}

func textOf(screen []string) []string {
	if len(screen) < 3 {
		return nil
	}
	rows := make([]string, 0, len(screen)-2)
	for _, line := range screen[1 : len(screen)-1] {
		line = strings.TrimPrefix(line, "║")
		line = strings.TrimSuffix(line, "║")
		rows = append(rows, strings.TrimRight(line, " "))
	}
	return rows
}

// waitFor polls until ok is true for the screen, and fails the test with the
// screen if that does not happen in time.
func (s *Session) waitFor(what string, ok func(screen []string) bool) []string {
	s.t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for {
		screen := s.Screen()
		if ok(screen) {
			return screen
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("timed out waiting for %s; screen:\n%s", what, strings.Join(screen, "\n"))
		}
		time.Sleep(pollInterval)
	}
}

// WaitFor waits until the text is somewhere on the screen.
func (s *Session) WaitFor(text string) []string {
	s.t.Helper()
	return s.waitFor(fmt.Sprintf("%q on the screen", text), func(screen []string) bool {
		return strings.Contains(strings.Join(screen, "\n"), text)
	})
}

// WaitGone waits until the text is nowhere on the screen.
func (s *Session) WaitGone(text string) []string {
	s.t.Helper()
	return s.waitFor(fmt.Sprintf("%q to leave the screen", text), func(screen []string) bool {
		return !strings.Contains(strings.Join(screen, "\n"), text)
	})
}

// WaitTitle waits until the title of the top window contains the text.
func (s *Session) WaitTitle(text string) []string {
	s.t.Helper()
	return s.waitFor(fmt.Sprintf("the title to contain %q", text), func(screen []string) bool {
		return strings.Contains(titleOf(screen), text)
	})
}

// Press sends keys by their tmux names: "Down", "PageUp", "F2", "Enter",
// "Escape", "BSpace", "DC" (Delete), "Space", "Tab", "C-q" (Ctrl+Q), or a
// single character. Each key is sent on its own, as a person would press it.
func (s *Session) Press(keys ...string) {
	s.t.Helper()
	for _, key := range keys {
		s.tmux("send-keys", key)
	}
}

// Type sends the characters of a text as they are.
func (s *Session) Type(text string) {
	s.t.Helper()
	for _, c := range text {
		s.tmux("send-keys", "-l", string(c))
	}
}

// Resize changes the size of the terminal while the program runs.
func (s *Session) Resize(cols, rows int) {
	s.t.Helper()
	s.tmux("resize-window", "-x", strconv.Itoa(cols), "-y", strconv.Itoa(rows))
}

// Quit closes the program the way a reader does, Ctrl+Q twice, and returns
// its exit code.
func (s *Session) Quit() int {
	s.t.Helper()
	s.Press("C-q", "C-q")
	return s.WaitExit()
}

// WaitExit waits for the program to end and returns its exit code.
func (s *Session) WaitExit() int {
	s.t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for {
		if data, err := os.ReadFile(s.exitFile); err == nil && len(strings.TrimSpace(string(data))) > 0 {
			code, err := strconv.Atoi(strings.TrimSpace(string(data)))
			if err != nil {
				s.t.Fatalf("exit code %q: %v", data, err)
			}
			return code
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("the program did not end; screen:\n%s", s.dump())
		}
		time.Sleep(pollInterval)
	}
}

// Running tells whether the program is still running.
func (s *Session) Running() bool {
	_, err := os.Stat(s.exitFile)
	return err != nil
}

// Stderr returns what the program wrote to its standard error so far.
func (s *Session) Stderr() string {
	data, _ := os.ReadFile(s.stderrFile)
	return string(data)
}

// LastFile returns the three lines of the "last" file: the book, the line
// and the number of lines. It fails the test if the file is not there.
func (s *Session) LastFile() (book string, line, total int) {
	s.t.Helper()
	data, err := os.ReadFile(filepath.Join(s.ConfDir, "last"))
	if err != nil {
		s.t.Fatalf("no last file: %v", err)
	}
	fields := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(fields) != 3 {
		s.t.Fatalf("last file has %d lines, want 3:\n%s", len(fields), data)
	}
	line, err1 := strconv.Atoi(fields[1])
	total, err2 := strconv.Atoi(fields[2])
	if err1 != nil || err2 != nil {
		s.t.Fatalf("last file is not book, line, total:\n%s", data)
	}
	return fields[0], line, total
}

// LibraryRecords returns the names of the record files of the library.
func (s *Session) LibraryRecords() []string {
	s.t.Helper()
	entries, err := os.ReadDir(filepath.Join(s.ConfDir, "book.db", "books"))
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// Book copies a book from testdata into the directory of the session and
// returns its path there.
func Book(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

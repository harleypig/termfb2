//go:build terminal && windows

package termtest

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
	"unsafe"

	"github.com/UserExistsError/conpty"
	"github.com/hinshun/vt10x"
	"golang.org/x/sys/windows"
)

// The terminal of Windows: a pseudo-console (ConPTY). The program writes
// escape sequences to its console, as it does everywhere. The console host
// reads them, keeps a console of its own, and writes what a terminal has to
// show of that console as escape sequences to a pipe. A terminal emulator in
// this process (vt10x) reads the pipe and keeps the screen. Keys go the
// other way: escape sequences written to the pipe for input, which the
// console host turns into the key events the program reads.
//
// So the screen the tests see is what the console host makes of what the
// program writes, the same bytes that Windows Terminal is sent, and neither
// the bytes of the program nor the console buffer itself.

const exeSuffix = ".exe"

func noTerminal() string {
	if !conpty.IsConPtyAvailable() {
		return "this version of Windows has no pseudo-console"
	}
	return ""
}

// setUp prepares the machine for the tests; there is nothing to do here.
//
// The tests use the usual temporary directory of the user, below the home
// directory (C:\Users\name\AppData\Local\Temp), although the filter of the
// library looks at the whole path of a book and the name of the user can
// hold the words of a filter ("le" is in "Charles"). Session.LibraryShows
// takes a book whose path holds the filter for one the program must show,
// as it does on Linux for /tmp and the name of the user there. (Until issue
// #87 the tests made a directory with only digits in its name at the top of
// the drive and pointed TMP and TEMP at it.)
func setUp() (cleanup func(), err error) {
	return func() {}, nil
}

type consoleTerminal struct {
	pty *conpty.ConPty
	// screen is the emulator; it has a lock of its own.
	screen vt10x.Terminal

	mu         sync.Mutex // guards cols, rows, raw, written and sent
	cols, rows int
	raw        []byte
	written    time.Time // when the console host last wrote something
	sent       time.Time // when a key or text was last sent

	stop    context.CancelFunc
	ended   chan struct{} // closed when the command has ended
	code    int
	waitErr error
	drained chan struct{} // closed when the output of the console is read to its end
}

func startTerminal(c command) (terminal, error) {
	// cmd.exe is what redirects the standard error; it hands on the exit
	// code of the program.
	words := make([]string, len(c.Words))
	for i, word := range c.Words {
		quoted, err := cmdQuote(word)
		if err != nil {
			return nil, err
		}
		words[i] = quoted
	}
	stderr, err := cmdQuote(c.Stderr)
	if err != nil {
		return nil, err
	}
	// /d: no AutoRun commands; /s: the line between the outer quotes is
	// taken as it is.
	line := fmt.Sprintf(`%s /d /s /c "%s 2>%s"`, cmdExe(), strings.Join(words, " "), stderr)
	return startConsole(c.Cols, c.Rows, c.Env, line)
}

// startConsole runs a command line in a new pseudo-console.
func startConsole(cols, rows int, env []string, line string) (*consoleTerminal, error) {
	pty, err := conpty.Start(line, conpty.ConPtyDimensions(cols, rows), conpty.ConPtyEnv(lastOfEach(env)))
	if err != nil {
		return nil, fmt.Errorf("cannot start a pseudo-console: %v", err)
	}

	ctx, stop := context.WithCancel(context.Background())
	t := &consoleTerminal{
		pty: pty,
		// The emulator answers what the console host asks the terminal.
		screen:  vt10x.New(vt10x.WithSize(cols, rows), vt10x.WithWriter(pty)),
		cols:    cols,
		rows:    rows,
		stop:    stop,
		ended:   make(chan struct{}),
		drained: make(chan struct{}),
	}

	go func() {
		defer close(t.drained)
		buf := make([]byte, 32*1024)
		var rest []byte // the start of a character that is not complete yet
		for {
			n, err := pty.Read(buf)
			if n > 0 {
				t.mu.Lock()
				t.raw = append(t.raw, buf[:n]...)
				t.mu.Unlock()

				data := append(rest, buf[:n]...)
				whole := len(data)
				for cut := 1; cut <= utf8.UTFMax-1 && cut <= len(data); cut++ {
					if tail := data[len(data)-cut:]; utf8.RuneStart(tail[0]) {
						if !utf8.FullRune(tail) {
							whole = len(data) - cut
						}
						break
					}
				}
				t.screen.Write(data[:whole])
				rest = append([]byte(nil), data[whole:]...)

				t.mu.Lock()
				t.written = time.Now()
				t.mu.Unlock()
			}
			if err != nil {
				return
			}
		}
	}()

	go func() {
		code, err := pty.Wait(ctx)
		t.code, t.waitErr = int(code), err
		close(t.ended)
	}()

	return t, nil
}

// lastOfEach returns the environment with one value for every variable, the
// last one, as os/exec does it: a later "NAME=value" is how a test changes a
// variable, and Windows must not be left to choose between two. The names
// are compared without regard to case.
func lastOfEach(env []string) []string {
	out := make([]string, 0, len(env))
	seen := make(map[string]bool, len(env))
	for i := len(env) - 1; i >= 0; i-- {
		// a name may start with "=": "=C:=C:\dir" is the current directory
		// of drive C
		name := env[i]
		if eq := strings.Index(name[min(1, len(name)):], "="); eq >= 0 {
			name = name[:eq+1]
		}
		if name = strings.ToUpper(name); !seen[name] {
			seen[name] = true
			out = append(out, env[i])
		}
	}
	slices.Reverse(out)
	return out
}

func cmdExe() string {
	if comspec := os.Getenv("ComSpec"); comspec != "" {
		return comspec
	}
	return "cmd.exe"
}

// cmdQuote makes a string one word of a cmd.exe command line that the
// program started by it reads back unchanged. Within the double quotes
// cmd.exe leaves everything alone but the percent sign, and a double quote
// would end them: there is no way to write either that both cmd.exe and the
// program understand, so they are refused.
func cmdQuote(s string) (string, error) {
	if strings.ContainsAny(s, "\"%\r\n") {
		return "", fmt.Errorf("cannot write %q on a cmd.exe command line", s)
	}
	// Backslashes at the end would take the closing quote with them.
	trimmed := strings.TrimRight(s, `\`)
	return `"` + s + strings.Repeat(`\`, len(s)-len(trimmed)) + `"`, nil
}

// consoleKeys are the escape sequences a terminal sends for the keys that
// tmux has names for. The console host turns them into key events.
//
// A long run of arrow keys sent without waiting once arrived in part as
// Escape, "[" and a letter (before keyPace); with keyPace it has not since
// (TestHarnessLongRunOfArrowKeys; issue #87 counted 0 of 24 runs of 200
// keys, in this form and as win32-input-mode key events alike).
var consoleKeys = map[string]string{
	"Up":       "\x1b[A",
	"Down":     "\x1b[B",
	"Right":    "\x1b[C",
	"Left":     "\x1b[D",
	"Home":     "\x1b[H",
	"End":      "\x1b[F",
	"IC":       "\x1b[2~",
	"DC":       "\x1b[3~",
	"PageUp":   "\x1b[5~",
	"PPage":    "\x1b[5~",
	"PageDown": "\x1b[6~",
	"NPage":    "\x1b[6~",
	"F1":       "\x1bOP",
	"F2":       "\x1bOQ",
	"F3":       "\x1bOR",
	"F4":       "\x1bOS",
	"F5":       "\x1b[15~",
	"F6":       "\x1b[17~",
	"F7":       "\x1b[18~",
	"F8":       "\x1b[19~",
	"F9":       "\x1b[20~",
	"F10":      "\x1b[21~",
	"F11":      "\x1b[23~",
	"F12":      "\x1b[24~",
	"Enter":    "\r",
	// Escape alone is also how the sequence of another key starts, and
	// before a letter it is Alt with that letter: a terminal can only tell
	// by waiting. So Escape goes in the form that the console host has for
	// a key event as it is (win32-input-mode): virtual key 27, scan code 1,
	// character 27, pressed and then released.
	"Escape": "\x1b[27;1;27;1;0;1_\x1b[27;1;27;0;0;1_",
	"Space":  " ",
	"Tab":    "\t",
	"BTab":   "\x1b[Z",
	"BSpace": "\x7f",
}

func consoleKey(key string) (string, error) {
	if seq, ok := consoleKeys[key]; ok {
		return seq, nil
	}
	if utf8.RuneCountInString(key) == 1 {
		return key, nil
	}
	// Ctrl with a letter goes as the key event of a keyboard, in the same
	// form as Escape: the virtual key of the letter, the control character,
	// and Ctrl held (8). A terminal would send the control character alone,
	// but the console host takes some of those for other keys: 0x08 is
	// Ctrl+Backspace for it, not Ctrl+H.
	if len(key) == 3 && strings.HasPrefix(key, "C-") {
		if c := key[2] | 0x20; c >= 'a' && c <= 'z' {
			vk, char := int(c-'a'+'A'), int(c-'a'+1)
			return fmt.Sprintf("\x1b[%d;0;%d;1;8;1_\x1b[%d;0;%d;0;8;1_", vk, char, vk, char), nil
		}
	}
	return "", fmt.Errorf("no escape sequence known for the key %q", key)
}

func (t *consoleTerminal) Press(key string) error {
	seq, err := consoleKey(key)
	if err != nil {
		return err
	}
	return t.Send(seq)
}

// inputSettle is the least time between a key and a resize that follows it.
//
// Keys and a new size reach the console host through two pipes, and it may
// take the size first although the keys were sent before it. The program has
// to see them in the order of the test (keys pressed while the terminal is
// too small must not arrive when it is large again), so the keys get a head
// start. The other way round nothing waits: after a resize a test waits for
// what the program draws for the new size (Session.Resize), and resizes that
// follow each other at once are something the program has to get right
// (TestResizeManyTimesAtOnce).
const inputSettle = 200 * time.Millisecond

// keyPace is the least time between two keys.
//
// A key goes to the console host as an escape sequence of up to 34 bytes
// (consoleKey). The console host reads what has come in so far, at most a few
// hundred bytes at a time, and what it has read it takes for complete: a
// sequence that goes on in the next piece is not a key for it but the
// characters of its first part, and the program is given those. Keys that
// are sent faster than they are read pile up, and one in so many bytes is
// cut this way. Measured on Windows 11 23H2 with 120 keys at once, 60 times:
// about eight of the 120 arrived as something else every time, and none with
// this pause. A keyboard never types that fast; it is the tests that do.
const keyPace = 2 * time.Millisecond

func (t *consoleTerminal) Send(text string) error {
	t.mu.Lock()
	wait := keyPace - time.Since(t.sent)
	t.mu.Unlock()
	if wait > 0 {
		time.Sleep(wait)
	}

	_, err := t.pty.Write([]byte(text))
	t.mu.Lock()
	t.sent = time.Now()
	t.mu.Unlock()
	return err
}

func (t *consoleTerminal) Resize(cols, rows int) error {
	t.mu.Lock()
	wait := inputSettle - time.Since(t.sent)
	t.mu.Unlock()
	if wait > 0 {
		time.Sleep(wait)
	}

	t.mu.Lock()
	defer t.mu.Unlock()
	// The emulator first: the console host draws for the new size at once.
	t.screen.Resize(cols, rows)
	t.cols, t.rows = cols, rows
	return t.pty.Resize(cols, rows)
}

// The console host writes a frame in several pieces, and what the program
// writes for one window may end up in two frames. A screen that
// is read between two pieces has the title of the new window and the text of
// the old one. So the screen is read when nothing has been written for
// screenQuiet, a few frames of the console host; if the writing does not
// stop, it is read after screenWait all the same.
const (
	screenQuiet = 50 * time.Millisecond
	screenWait  = time.Second
)

// settle waits until the console host has stopped writing.
func (t *consoleTerminal) settle() {
	deadline := time.Now().Add(screenWait)
	for {
		t.mu.Lock()
		quiet := time.Since(t.written)
		t.mu.Unlock()
		if quiet >= screenQuiet || time.Now().After(deadline) {
			return
		}
		time.Sleep(screenQuiet - quiet)
	}
}

// glyphs returns the cells of the lines first to last of the screen.
func (t *consoleTerminal) glyphs(first, last int) [][]vt10x.Glyph {
	t.settle()

	t.mu.Lock()
	defer t.mu.Unlock()
	t.screen.Lock()
	defer t.screen.Unlock()

	if last < 0 || last >= t.rows {
		last = t.rows - 1
	}
	var lines [][]vt10x.Glyph
	for y := max(first, 0); y <= last; y++ {
		line := make([]vt10x.Glyph, t.cols)
		for x := range line {
			line[x] = t.screen.Cell(x, y)
			if line[x].Char == 0 {
				line[x].Char = ' '
			}
		}
		lines = append(lines, line)
	}
	return lines
}

func (t *consoleTerminal) Screen() (string, error) {
	var out strings.Builder
	for _, line := range t.glyphs(0, -1) {
		for _, g := range line {
			out.WriteRune(g.Char)
		}
		out.WriteByte('\n')
	}
	return out.String(), nil
}

// The bits of vt10x.Glyph.Mode for reverse video and bold text (attrReverse
// and attrBold in vt10x, which does not export them).
const (
	glyphReverse = 1 << 0
	glyphBold    = 1 << 2
)

// Colours writes the screen the way "tmux capture-pane -e" does, so that
// the tests can read the colours in one form: when a cell differs from the
// one before it, the attributes come first, in one escape sequence (1 for
// bold, 7 for reverse video; with a 0 in front if one is switched off, and
// then both colours are written again), then the colour of the text, then
// the background.
//
// The console host hands on what the program selects: the colours, also
// "the terminal's own", bold, and reverse video. Two things the emulator
// keeps in a way of its own, and they are written as the program means
// them:
//
//   - Reverse video: the emulator keeps such a cell with its two colours
//     swapped, next to the mark that it is one. Here it has the colours the
//     program chose.
//   - Bold: the emulator keeps bold text in one of the eight colours as text
//     in the bright colour. That is bold text in the plain colour here.
func (t *consoleTerminal) Colours(first, last int) (string, error) {
	var out strings.Builder
	bold, reverse, fg, bg := false, false, vt10x.DefaultFG, vt10x.DefaultBG
	for _, line := range t.glyphs(first, last) {
		for i := range line {
			g := &line[i]
			if g.Mode&glyphReverse != 0 {
				g.FG, g.BG = g.BG, g.FG
			}
			if g.FG >= vt10x.DarkGrey && g.FG <= vt10x.White {
				g.FG -= 8
				g.Mode |= glyphBold
			}
		}
		// like tmux, leave out the cells after the last character
		end := len(line)
		for end > 0 && line[end-1].Char == ' ' && line[end-1].BG == vt10x.DefaultBG && line[end-1].Mode&glyphReverse == 0 {
			end--
		}
		for _, g := range line[:end] {
			gBold, gReverse := g.Mode&glyphBold != 0, g.Mode&glyphReverse != 0
			var codes []string
			reset := bold && !gBold || reverse && !gReverse
			if reset {
				codes = append(codes, "0")
				bold, reverse = false, false
			}
			if gBold && !bold {
				codes = append(codes, "1")
			}
			if gReverse && !reverse {
				codes = append(codes, "7")
			}
			bold, reverse = gBold, gReverse
			if len(codes) > 0 {
				out.WriteString("\x1b[" + strings.Join(codes, ";") + "m")
			}
			if reset || g.FG != fg {
				out.WriteString("\x1b[" + sgrColour(g.FG, 30) + "m")
				fg = g.FG
			}
			if reset || g.BG != bg {
				out.WriteString("\x1b[" + sgrColour(g.BG, 40) + "m")
				bg = g.BG
			}
			out.WriteRune(g.Char)
		}
		out.WriteByte('\n')
	}
	return out.String(), nil
}

// sgrColour returns the parameters that select a colour; base is 30 for the
// text and 40 for the background.
func sgrColour(c vt10x.Color, base int) string {
	switch {
	case c < 8:
		return strconv.Itoa(base + int(c))
	case c < 16:
		return strconv.Itoa(base + 60 + int(c) - 8)
	case c < 256:
		return strconv.Itoa(base+8) + ";5;" + strconv.Itoa(int(c))
	case c == vt10x.DefaultFG || c == vt10x.DefaultBG:
		return strconv.Itoa(base + 9)
	}
	return fmt.Sprintf("%d;2;%d;%d;%d", base+8, c>>16&0xff, c>>8&0xff, c&0xff)
}

func (t *consoleTerminal) Exit() (code int, ended bool, err error) {
	select {
	case <-t.ended:
		return t.code, true, t.waitErr
	default:
		return 0, false, nil
	}
}

func (t *consoleTerminal) Close() {
	running := t.processes()
	t.stop()
	t.pty.Close()

	// Closing the console tells its programs to end. On Windows Server 2025
	// the call is back while they still run (seen on the runners of GitHub;
	// on Windows 11 23H2 they had always ended by then). A program that is
	// told to end may save something first - the display that is written
	// with Bubble Tea saves the place in the book - and the files of the
	// test must not be removed under it. So wait here.
	deadline := time.Now().Add(closeWait)
	for _, process := range running {
		windows.WaitForSingleObject(process, uint32(max(time.Until(deadline), 0).Milliseconds()))
		windows.CloseHandle(process)
	}

	select {
	case <-t.drained:
	case <-time.After(5 * time.Second):
	}
}

// closeWait is how long Close waits for the programs of the terminal to end.
// Windows itself ends a program that has not ended five seconds after its
// console was closed.
const closeWait = 6 * time.Second

// processes returns the processes that run in the terminal now, each as a
// handle to wait on, which the caller closes: the command, and whatever it
// has started, directly or not. The command is cmd.exe, which runs the
// program under test.
func (t *consoleTerminal) processes() []windows.Handle {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snapshot)

	children := map[uint32][]uint32{}
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err := windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		children[entry.ParentProcessID] = append(children[entry.ParentProcessID], entry.ProcessID)
	}

	var running []windows.Handle
	seen := map[uint32]bool{}
	for queue := []uint32{uint32(t.pty.Pid())}; len(queue) > 0; queue = queue[1:] {
		pid := queue[0]
		// the number of a process that has ended is given to another one:
		// a list of children can lead back to where it came from
		if seen[pid] {
			continue
		}
		seen[pid] = true
		if process, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid); err == nil {
			running = append(running, process)
		}
		queue = append(queue, children[pid]...)
	}
	return running
}

// Raw returns every byte the console host has written for the terminal
// until now: what to look at when the screen is not what it should be.
func (t *consoleTerminal) Raw() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.raw)
}

// noWrap says why Options.Wrap cannot be used here, or is empty.
const noWrap = "windows: the test starts the program through a POSIX command (env, sh) to give it another TERM; the Windows console has no such command, and the Windows build of the program does not look at TERM"

// noSuchFile is what the system says about a file that is not there.
const noSuchFile = "The system cannot find the file specified."

// accessDenied is what the system says about a file that may not be
// written.
const accessDenied = "Access is denied."

// ReadOnlyDir makes a directory one that the program cannot create files
// in, until the test ends. The permission bits of chmod do not do that on
// Windows; an entry of the access control list of the directory that denies
// the user who runs the tests to add a file or a directory to it (WD, AD)
// does. The owner of a directory may change its list, so this needs no
// administrator, and an administrator is stopped by it as well. Reading the
// directory and writing in its subdirectories stay allowed.
func ReadOnlyDir(t *testing.T, dir string) {
	t.Helper()
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatalf("who runs the tests: %v", err)
	}
	who := "*" + user.User.Sid.String()
	icacls := func(args ...string) error {
		out, err := exec.Command("icacls", append([]string{dir}, args...)...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("icacls %s %s: %v\n%s", dir, strings.Join(args, " "), err, out)
		}
		return nil
	}
	if err := icacls("/deny", who+":(WD,AD)"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := icacls("/remove:d", who); err != nil {
			t.Error(err)
		}
	})
}

// noShell says why a ShellSession cannot be started here, or is empty.
const noShell = ""

// noProgramBytes says why a test cannot read the bytes the program writes
// to the terminal (ShellSession.RawSoFar): what comes out of a
// pseudo-console is what the console host writes of its console, not what
// the program wrote.
const noProgramBytes = "the console host does not hand on the bytes the program writes, only what it makes of them for the terminal"

// The shell of a ShellSession on Windows is cmd.exe, and its command lines
// are written for it: shellWord, inDir, the redirections below.

// shellWord makes a string one word of a cmd.exe command line (cmdQuote).
// The shell runs with delayed expansion (startShell), so "!" cannot be
// written either. A string that cannot be written is marked with NUL
// characters around the reason, and startShell refuses the line: the test
// that wrote it fails there, with the reason.
func shellWord(s string) string {
	if strings.Contains(s, "!") {
		return "\x00cannot write " + strconv.Quote(s) + " on a cmd.exe command line with delayed expansion\x00"
	}
	word, err := cmdQuote(s)
	if err != nil {
		return "\x00" + err.Error() + "\x00"
	}
	return word
}

// inDir makes a command line that runs line in the directory dir.
func inDir(dir, line string) string {
	return "cd /d " + shellWord(dir) + " && " + line
}

// The redirections of the standard input and output in cmd.exe.
func outputTo(path string) string  { return " >" + shellWord(path) }
func inputFrom(path string) string { return " <" + shellWord(path) }
func pipeTo(path string) string    { return " | sort >" + shellWord(path) }

const nullDevice = "NUL"

// shellPromptSpec is the prompt command's spelling of shellPrompt and the
// space after it ($G is ">", $S a space).
const shellPromptSpec = "termtest-shell$G$S"

// shellConsole is a pseudo-console that runs a cmd.exe command line and
// then the interactive cmd.exe that it was started in.
type shellConsole struct {
	*consoleTerminal
	// exitFile is where cmd.exe writes the exit code of the command line;
	// the command that runs in the console, cmd.exe, does not end.
	exitFile string
}

// startShell runs a cmd.exe command line in a new pseudo-console. What a
// pseudo-console hands the terminal is written by the console host, so
// c.Raw is not used: ShellSession reads what the console host wrote from
// the terminal (consoleTerminal.Raw).
func startShell(c shell) (terminal, error) {
	if first := strings.IndexByte(c.Line, 0); first >= 0 {
		rest := c.Line[first+1:]
		return nil, fmt.Errorf("%s", rest[:max(strings.IndexByte(rest, 0), 0)])
	}
	exitFile := filepath.Join(c.Dir, "exit")
	exitWord, err := cmdQuote(exitFile)
	if err != nil {
		return nil, err
	}
	redirect := ""
	if c.Stderr != "" {
		word, err := cmdQuote(c.Stderr)
		if err != nil {
			return nil, err
		}
		redirect = " 2>" + word
	}

	// /k: cmd.exe goes on as an interactive shell after the line; /v:on:
	// delayed expansion, so that !errorlevel! is the exit code of the line
	// and not its value when the whole line was read; /d: no AutoRun
	// commands; /s: the line between the outer quotes is taken as it is.
	// The redirection of the exit code goes first: "0>file" would redirect
	// the standard input.
	line := fmt.Sprintf(`%s /d /v:on /s /k "(%s)%s & >%s echo !errorlevel! & echo %s & prompt %s"`,
		cmdExe(), c.Line, redirect, exitWord, startupEndMarker, shellPromptSpec)
	t, err := startConsole(c.Cols, c.Rows, c.Env, line)
	if err != nil {
		return nil, err
	}
	return &shellConsole{consoleTerminal: t, exitFile: exitFile}, nil
}

// Exit reads the exit code that cmd.exe wrote for the command line.
func (t *shellConsole) Exit() (code int, ended bool, err error) {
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

// terminalOutput returns what the console host has written for the
// terminal of a ShellSession until the command line ended
// (startupEndMarker), and whether it has ended.
func terminalOutput(s *ShellSession) (string, bool) {
	raw := s.term.(*shellConsole).Raw()
	if i := strings.Index(raw, startupEndMarker); i >= 0 {
		return raw[:i], true
	}
	return raw, false
}

// uiFrame are the characters of the frame of a window. The console host
// does not hand on the switch to the alternate screen, where the program
// draws the UI, but it writes what is on that screen: a frame that was on
// the console for one of its frames is among the bytes it wrote.
const uiFrame = "╔║╚═╗╝"

// leaveUI is what a terminal is sent to leave the alternate screen. The
// console host hands this one on (messageAfterUIProblem).
const leaveUI = "\x1b[?1049l"

// uiStartedProblem tells, from what was written for the terminal until the
// command line ended, why the UI was started, or returns "".
//
// What it does not see: a UI that was drawn and taken away again between
// two frames of the console host, a few hundredths of a second, and a UI
// that never drew its frame. On Linux the check is that the program wrote
// no escape sequence at all.
func uiStartedProblem(s *ShellSession) string {
	raw := s.output()
	if i := strings.IndexAny(raw, uiFrame); i >= 0 {
		return fmt.Sprintf("the console host wrote the frame of a window for the terminal; around it:\n%q",
			raw[max(0, i-100):min(len(raw), i+100)])
	}
	return ""
}

// expectUIShown checks, while the program shows a book, that what was
// written for the terminal shows the UI: the frame of the window. It is
// what shows that uiStartedProblem can tell a UI from none.
func expectUIShown(s *ShellSession) {
	s.t.Helper()
	if raw, _ := terminalOutput(s); !strings.ContainsAny(raw, uiFrame) {
		s.t.Errorf("the console host wrote no frame of a window while the book is shown; written:\n%q", raw)
	}
}

// uiLeftProblem tells why the alternate screen was not left, or returns "".
// raw is what the console host wrote until the command line ended.
//
// The console host does not hand on the switch to the alternate screen, but
// it hands on the switch back (leaveUI, #182): it must be there, after the
// last frame of a window it wrote. A frame after it is a UI drawn on the
// normal screen, or drawn again. ExpectTerminalGivenBack checks the screen
// itself.
func uiLeftProblem(raw string) string {
	left := strings.LastIndex(raw, leaveUI)
	if left < 0 {
		return fmt.Sprintf("the console host did not write that the alternate screen was left (%q); the end of what it wrote:\n%q",
			leaveUI, raw[max(0, len(raw)-300):])
	}
	if frame := strings.LastIndexAny(raw, uiFrame); frame > left {
		return fmt.Sprintf("the console host wrote the frame of a window after it left the alternate screen; from there:\n%q",
			raw[left:min(len(raw), frame+100)])
	}
	return ""
}

// messageAfterUIProblem tells why the message that starts with beginning
// was not written for the terminal after the UI was closed, or returns "".
// raw is what the console host wrote until the command line ended.
//
// What the program writes while its UI is shown lands on the alternate
// screen. The console host writes it for the terminal there, often after
// the last frame of the UI, since the UI is not drawn again; and it is lost
// when the console goes back to the normal screen. So the message must come
// after the console host wrote that it left the alternate screen (leaveUI),
// and not before. The last leaveUI counts: a message before it was written
// while some UI was shown.
//
// Seen on the console host of the Windows Server 2025 runner (#160, run
// 47002320829): it hands on leaveUI, though not the switch to the
// alternate screen, and a warning written 300 ms into the UI came before
// leaveUI, where the earlier check, "after the last character of the
// frame", passed it. A console host that does not hand on leaveUI fails
// here, saying so, rather than letting the order go unchecked.
//
// The console host wraps the line at the width of the terminal and may
// move the cursor inside it, so only its first words are looked for, and
// not whether it is one line.
func messageAfterUIProblem(raw, beginning, end string) string {
	firstWords := beginning[:min(len(beginning), 30)]
	if !strings.ContainsAny(raw, uiFrame) {
		return fmt.Sprintf("the console host never wrote the frame of a window; written:\n%q", raw)
	}
	left := strings.LastIndex(raw, leaveUI)
	if left < 0 {
		return fmt.Sprintf("the console host did not write that the alternate screen was left (%q), so the order of the message and the UI cannot be told; the end of what it wrote:\n%q",
			leaveUI, raw[max(0, len(raw)-300):])
	}
	if strings.Contains(raw[:left], firstWords) {
		return "the message was written while the UI was shown"
	}
	if !strings.Contains(raw[left:], firstWords) {
		return fmt.Sprintf("after the UI was closed the console host wrote %q, want the message %q ... %q",
			raw[left:], beginning, end)
	}
	return ""
}

// terminalFlag returns what is known on Windows of a tmux format variable of
// the terminal: whether the cursor is visible ("cursor_flag"), which the
// console host hands on. The other states that the tests ask tmux for, the
// alternate screen, mouse reporting and the keypad, it keeps to itself.
func terminalFlag(t terminal, name string) (string, error) {
	if name != "cursor_flag" {
		return "", fmt.Errorf("the Windows console has no terminal state %q for the tests", name)
	}
	c := t.(*shellConsole)
	c.settle()
	c.screen.Lock()
	defer c.screen.Unlock()
	if c.screen.CursorVisible() {
		return "1", nil
	}
	return "0", nil
}

// expectShellUsable checks, after the program ended, that the terminal is
// usable in the shell: the cursor is visible, typed text echoes, and a
// command line runs.
//
// What it does not check: the input mode of the console, which a program
// outside the console cannot read, and which cmd.exe may set for itself
// before it reads a line (on Linux stty -a shows it); and mouse reporting and
// the keypad, which the console host does not hand on.
func expectShellUsable(s *ShellSession) {
	s.t.Helper()
	if got := s.Flag("cursor_flag"); got != "1" {
		s.t.Errorf("the cursor is hidden after the program ended")
	}

	// cmd.exe computes the answer, so the answer on the screen is not the
	// echo.
	s.Type("set /a 6*7")
	s.WaitFor(shellPrompt + " set /a 6*7")
	s.Press("Enter")
	s.waitFor("the answer 42 on a line of its own", func(screen []string) bool {
		for _, line := range screen {
			if strings.TrimSpace(line) == "42" {
				return true
			}
		}
		return false
	})
}

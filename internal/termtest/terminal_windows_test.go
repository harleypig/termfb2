//go:build terminal && windows

package termtest

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
	"unsafe"

	"github.com/UserExistsError/conpty"
	"github.com/hinshun/vt10x"
	"golang.org/x/sys/windows"
)

// The terminal of Windows: a pseudo-console (ConPTY). The Windows build of
// the program does not write escape sequences; it draws through the console
// API. The console host carries those calls out on a console of its own and
// writes what a terminal has to show as escape sequences to a pipe. A
// terminal emulator in this process (vt10x) reads the pipe and keeps the
// screen. Keys go the other way: escape sequences written to the pipe for
// input, which the console host turns into the key events the program reads.
//
// So the screen the tests see is what the console host makes of the calls of
// the program, the same bytes that Windows Terminal is sent, and not the
// console buffer itself.

const exeSuffix = ".exe"

func noTerminal() string {
	if !conpty.IsConPtyAvailable() {
		return "this version of Windows has no pseudo-console"
	}
	return ""
}

// setUp gives the tests a temporary directory with only digits in its name,
// at the top of the drive. The usual one is below the home directory of the
// user, C:\Users\name\AppData\Local\Temp, and the filter of the library
// looks at the whole path of a book: a test of the filter that types "le"
// would find every book of a user called Charles. (On Linux the tests rely
// on /tmp for the same reason.)
func setUp() (cleanup func(), err error) {
	top := filepath.VolumeName(os.TempDir()) + `\`
	dir, err := os.MkdirTemp(top, "0-")
	if err != nil {
		fmt.Printf("terminal tests: no directory with a neutral name (%v); the tests of the library filter fail if their words are in %s\n", err, os.TempDir())
		return func() {}, nil
	}
	os.Setenv("TMP", dir)
	os.Setenv("TEMP", dir)
	return func() { os.RemoveAll(dir) }, nil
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

func (t *consoleTerminal) Send(text string) error {
	_, err := t.pty.Write([]byte(text))
	t.mu.Lock()
	t.sent = time.Now()
	t.mu.Unlock()
	return err
}

func (t *consoleTerminal) Resize(cols, rows int) error {
	// Keys and a new size reach the console host through two pipes, and it
	// may take the size first although the keys were sent before it. The
	// program has to see them in the order of the test (keys pressed while
	// the terminal is too small must not arrive when it is large again), so
	// the keys get a head start.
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
	err := t.pty.Resize(cols, rows)
	// The call returns before the console host has told the program. Give
	// it the time a terminal gives it: a window that is dragged to another
	// size changes a few dozen times a second, not six times in a
	// millisecond. Without the pause the console can be left with one of
	// the sizes in between (see resizeSettle).
	time.Sleep(resizeSettle)
	return err
}

// inputSettle is the least time between a key and a resize that follows it.
const inputSettle = 200 * time.Millisecond

// resizeSettle is the pause after a resize of the pseudo-console.
//
// Without it, resizes that follow each other at once leave the console with
// a size that is not the last one: the program draws for that size, a window
// that does not fit the terminal or the notice that the terminal is too
// small, and stays so until the next resize. Measured on Windows 11 23H2
// with series of six and seven resizes that end at 80x24: 70 of 100 runs
// without a pause, none of 100 with 5 ms between the resizes, none with 40
// and with 100 ms (issue #86).
//
// It is a race in the terminal library, not something the program draws
// wrong. For every size it finds changed, termbox-go v1.1.2 reads the size
// of the console window and then writes it back as the size of the screen
// buffer (update_size_maybe), a few system calls later. If the terminal is
// resized in between, the console host takes the size that is written back,
// the old one, for a new size of the console: it now has a size its terminal
// does not have. Nothing shows that to a program. The console reports the
// old size, and the resize events are those of a terminal that went to the
// new size and back to the old one. So the program cannot find out the size
// of the terminal and cannot repair this; the next resize of the terminal
// does.
const resizeSettle = 100 * time.Millisecond

// The console host writes a frame in several pieces, and the program may
// draw a window with several calls that end up in two frames. A screen that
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
// A cell of the Windows console has sixteen colours for the text and sixteen
// for the background, and nothing else. A pseudo-console starts with white
// on black (attribute 0x07), which is what the UI library writes for "the
// terminal's own colours", and the console host reports a cell with that
// attribute as "the default colours". What the program draws with an
// attribute is therefore not an attribute here, and is written as the
// program means it:
//
//   - White text is the terminal's own text colour, and a black background
//     the terminal's own background, also next to another colour.
//   - Bold: the UI library sets the intensity bit of the text colour, and
//     the console host reports one of the eight bright colours. That is bold
//     text in the plain colour.
//   - Reverse video: the UI library swaps the two colours. Black on white is
//     the terminal's own colours in reverse video. (Other colours that were
//     swapped cannot be told from colours that were chosen that way.)
//
// The display that draws with escape sequences on Windows as well selects
// reverse video as such, and the console host hands that on. The emulator
// keeps a cell in reverse video with its two colours swapped, next to the
// mark that it is one; here it has the colours the program chose.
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
			if g.FG == vt10x.Black && g.BG == vt10x.LightGrey {
				g.FG, g.BG = vt10x.DefaultFG, vt10x.DefaultBG
				g.Mode |= glyphReverse
			}
			if g.FG == vt10x.LightGrey {
				g.FG = vt10x.DefaultFG
			}
			if g.BG == vt10x.Black {
				g.BG = vt10x.DefaultBG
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

// noShell says why a ShellSession cannot be started here, or is empty.
const noShell = "windows: the test runs a POSIX shell command line in the terminal, reads the bytes the program writes to the terminal and asks tmux for the state of the terminal; a pseudo-console has no such shell, and what is read from it is written by the console host, not by the program"

func startShell(c shell) (terminal, error) {
	return nil, fmt.Errorf("no shell sessions on the Windows console")
}

func terminalFlag(t terminal, name string) (string, error) {
	return "", fmt.Errorf("the Windows console has no terminal state %q", name)
}

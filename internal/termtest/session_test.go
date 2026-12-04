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

// binary is the termreader program under test, set by TestMain.
var binary string

// runDir is the directory of this run of the tests, set by TestMain.
var runDir string

// runDirName is the name of the directory of the run of the tests in the
// process pid, in the temporary directory of the system. A later run knows
// such a directory by its name, and the process it belongs to by the number.
func runDirName(pid int) string {
	return runDirPrefix + strconv.Itoa(pid)
}

const runDirPrefix = "termreader-tests-"

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	if why := noTerminal(); why != "" {
		fmt.Println("terminal tests skipped: " + why)
		return 0
	}

	// Everything the run makes outside a test's own directories goes in one
	// directory named for this process (runDirName): the binary, the
	// system's directories below, and on Linux and macOS the sockets of the
	// tmux servers. A run that is cut off before it can clean up leaves
	// that one directory, and the tmux side stops its servers and removes
	// it by itself (setUp in terminal_tmux_test.go).
	runDir = filepath.Join(os.TempDir(), runDirName(os.Getpid()))
	os.RemoveAll(runDir) // of an earlier process that had this number
	if err := os.Mkdir(runDir, 0o700); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(runDir)

	cleanup, err := setUp()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer cleanup()

	binary = os.Getenv("TERMREADER_BIN")
	if binary == "" {
		dir := filepath.Join(runDir, "bin")
		if err := os.Mkdir(dir, 0o700); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}

		binary = filepath.Join(dir, "termreader"+exeSuffix)
		build := exec.Command("go", "build", "-o", binary, "../../cmd/termreader")
		if out, err := build.CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "cannot build termreader: %v\n%s", err, out)
			return 1
		}
	}

	// A program started with no directory for its settings would make a new
	// installation in the system's directories: these, in place of the ones
	// of the user who runs the tests. Set after the build, which reads the
	// go command's own settings from there.
	system := filepath.Join(runDir, "system")
	for _, name := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "AppData", "LocalAppData"} {
		os.Setenv(name, filepath.Join(system, name))
	}

	return m.Run()
}

// Session is one run of termreader in a terminal of its own.
type Session struct {
	t *testing.T
	// term is the terminal the program runs in.
	term terminal
	// Dir is a temporary directory for the books of the test.
	Dir string
	// ConfDir is where the program keeps its settings, last book and library.
	ConfDir string

	stderrFile string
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
	// so a test of another terminal type runs "env TERM=linux termreader ...".
	// The words are for a POSIX system; the Windows console has no "env".
	Wrap []string
	// Spaced leaves the space between paragraphs and the margin (#187) as
	// the settings file has them, the program's defaults if it does not set
	// them, and leaves the file alone. Without it, Start pins both to 0 in
	// the settings file (pinUnspaced): the screen the tests were written for.
	Spaced bool
}

// The settings of #187, which Start pins to 0 for a test that is not about
// them.
var unspacedSettings = []string{"readerParagraphSpace", "readerMargin"}

// unspacedConf is the settings file pinUnspaced makes where there was none.
const unspacedConf = "readerParagraphSpace = 0\nreaderMargin = 0\n"

// pinUnspaced adds "readerParagraphSpace = 0" and "readerMargin = 0" at the
// end of the settings file in confDir, each unless the file already sets
// it, and makes the file if there is none. Where only the old name
// termfb2.conf is there it adds to that one, which the program reads then.
//
// A settings file, not -o: an option given on the command line shows on the
// settings screen as such, and makes a different start of the program.
func pinUnspaced(t *testing.T, confDir string) {
	t.Helper()
	path := filepath.Join(confDir, "termreader.conf")
	if _, err := os.Stat(path); err != nil {
		if old := filepath.Join(confDir, "termfb2.conf"); fileThere(old) {
			path = old
		}
	}
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("cannot read the settings file: %v", err)
	}

	text := string(data)
	add := ""
	for _, name := range unspacedSettings {
		if !confSets(text, name) {
			add += name + " = 0\n"
		}
	}
	if add == "" {
		return
	}

	if text != "" && !strings.HasSuffix(text, "\n") {
		add = "\n" + add
	}
	if err := os.MkdirAll(confDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text+add), 0o644); err != nil {
		t.Fatal(err)
	}
}

// confSets tells whether a line of a settings file sets the option name:
// the name first on the line, in any case, then an equals sign. A byte
// order mark before it is passed over, as the program does.
func confSets(text, name string) bool {
	bom := string(rune(0xFEFF))
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimLeft(strings.TrimPrefix(line, bom), " \t")
		key, _, found := strings.Cut(line, "=")
		if found && strings.EqualFold(strings.TrimSpace(key), name) {
			return true
		}
	}
	return false
}

// fileThere tells whether there is a file at path.
func fileThere(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// Start runs termreader with the given arguments in a new terminal.
func Start(t *testing.T, opts Options, args ...string) *Session {
	t.Helper()

	if len(opts.Wrap) > 0 && noWrap != "" {
		t.Skip(noWrap)
	}
	if opts.Cols == 0 {
		opts.Cols, opts.Rows = 80, 24
	}
	s := &Session{
		t:       t,
		Dir:     opts.Dir,
		ConfDir: opts.ConfDir,
	}
	if s.Dir == "" {
		s.Dir = t.TempDir()
	}
	if s.ConfDir == "" {
		s.ConfDir = filepath.Join(s.Dir, "conf")
	}
	s.stderrFile = filepath.Join(t.TempDir(), "stderr")
	if !opts.Spaced {
		pinUnspaced(t, s.ConfDir)
	}

	// The program draws on the terminal directly, so its standard error can
	// go to a file: that is where its messages before and after the UI are.
	// When it ends, the terminal is kept open, so that the screen it left
	// can still be read.
	words := make([]string, 0, len(opts.Wrap)+len(args)+1)
	words = append(words, opts.Wrap...)
	words = append(words, binary)
	words = append(words, args...)

	term, err := startTerminal(command{
		Words:  words,
		Cols:   opts.Cols,
		Rows:   opts.Rows,
		Env:    sessionEnv(s.ConfDir, opts.Env),
		Stderr: s.stderrFile,
	})
	if err != nil {
		t.Fatalf("cannot start the terminal: %v", err)
	}
	s.term = term
	s.cleanup(nil)

	return s
}

// sessionEnv is the environment of the program in a session: the one of the
// tests, the directory for the settings, and what the test adds.
func sessionEnv(confDir string, extra []string) []string {
	env := append(os.Environ(), "TERMREADER_CONFIG_DIR="+confDir)
	return append(env, extra...)
}

// cleanup closes the terminal when the test ends. If the test failed it
// logs the last screen and the standard error first, and then calls more,
// if there is one, for what else there is to log.
func (s *Session) cleanup(more func()) {
	s.t.Cleanup(func() {
		if s.t.Failed() {
			s.t.Logf("last screen:\n%s", s.dump())
			if stderr := s.Stderr(); stderr != "" {
				s.t.Logf("standard error:\n%s", stderr)
			}
			if raw, ok := s.term.(interface{ Raw() string }); ok {
				const most = 4000
				written := raw.Raw()
				if len(written) > most {
					written = written[len(written)-most:]
				}
				s.t.Logf("the last bytes written to the terminal:\n%q", written)
			}
			if more != nil {
				more()
			}
		}
		s.term.Close()
	})
}

// skipOnWindows skips a test that cannot pass on the Windows console, and
// says why: what the program does differently there, or what the terminal of
// the tests cannot do.
func skipOnWindows(t *testing.T, why string) {
	t.Helper()
	if onWindows {
		t.Skip("windows: " + why)
	}
}

// onWindows tells whether the tests run on the Windows console.
const onWindows = runtime.GOOS == "windows"

// What the Windows terminal of the tests makes of characters that are not
// one cell wide. The console host knows that a Chinese character, a kana, a
// fullwidth letter or an emoji takes two cells, and writes a line with them
// as the characters it has, without a new position after each. The screen
// of these tests takes every character for one cell (the emulator knows no
// others), so on it such a line is shorter than the terminal is wide. That
// does no harm to a line that is written on an empty screen: the characters
// are all there, in their order, and the tests of such lines run. A line
// that is written over another one keeps the end of the old line.
const windowsWideOverwritten = "the screen of these tests takes every character for one cell: a line with wide characters is shorter on it than the terminal is wide, and where it is drawn over another line the end of that line stays behind it. What the console host shows of it was not checked"

// What the Windows console does with a mark that is drawn over the character
// before it.
const windowsCombiningMarks = "the console host writes a line with combining marks with fewer cells than the terminal is wide: the border after it is out of place. What a reader sees in a terminal that knows such marks was not checked"

// Screen returns the lines of the terminal, without trailing spaces.
func (s *Session) Screen() []string {
	s.t.Helper()
	screen, err := s.term.Screen()
	if err != nil {
		s.t.Fatalf("cannot read the screen: %v", err)
	}
	return screenLines(screen)
}

// screenLines cuts the screen as a terminal hands it back into its lines,
// without trailing spaces.
func screenLines(screen string) []string {
	lines := strings.Split(strings.TrimRight(screen, "\n"), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return lines
}

// Colours returns the screen with the colours and the bold text of its
// characters, as tmux writes them for "capture-pane -e": in front of the
// first character that differs from the one before it there are the escape
// sequences that select what changed ("\x1b[1m" for bold, "\x1b[30m" for
// black text, "\x1b[43m" for a yellow background, ...).
func (s *Session) Colours() string {
	s.t.Helper()
	return s.coloursOf(0, -1)
}

// LineColours is Colours for one line of the screen, counted from 0. The
// colours of the first character are always written out.
func (s *Session) LineColours(line int) string {
	s.t.Helper()
	return s.coloursOf(line, line)
}

func (s *Session) coloursOf(first, last int) string {
	s.t.Helper()
	colours, err := s.term.Colours(first, last)
	if err != nil {
		s.t.Fatalf("cannot read the colours of the screen: %v", err)
	}
	return colours
}

func (s *Session) dump() string {
	screen, err := s.term.Screen()
	if err != nil {
		return fmt.Sprintf("(no screen: %v)", err)
	}
	return screen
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

// insideOf returns the rows of a screen as textOf does, without the empty
// column the table of contents, the settings screen and the help keep
// inside the frame at each side (#231). It fails the test where a row has
// something in either of the two columns: stripping a column without
// looking would pass a screen that draws into it, or one that has lost it
// on the left and keeps a leading space of its own, such as an indent.
func insideOf(t *testing.T, screen []string) []string {
	t.Helper()
	if len(screen) < 3 {
		return nil
	}
	rows := make([]string, 0, len(screen)-2)
	for i, line := range screen[1 : len(screen)-1] {
		inner, left := strings.CutPrefix(line, "║")
		inner, right := strings.CutSuffix(inner, "║")
		if left && !strings.HasPrefix(inner, " ") || right && !strings.HasSuffix(inner, " ") {
			t.Errorf("row %d has no empty column inside the frame at both sides: %q", i, line)
		}
		rows = append(rows, strings.TrimRight(strings.TrimPrefix(inner, " "), " "))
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
// A long run of keys can be sent without waiting for what they do on the
// screen (TestHarnessLongRunOfArrowKeys).
func (s *Session) Press(keys ...string) {
	s.t.Helper()
	for _, key := range keys {
		if err := s.term.Press(key); err != nil {
			s.t.Fatalf("cannot press %s: %v", key, err)
		}
	}
}

// Type sends the characters of a text as they are.
func (s *Session) Type(text string) {
	s.t.Helper()
	for _, c := range text {
		s.Send(string(c))
	}
}

// Send sends a text to the program in one piece, as a terminal sends the
// escape sequence of a mouse click.
func (s *Session) Send(text string) {
	s.t.Helper()
	if err := s.term.Send(text); err != nil {
		s.t.Fatalf("cannot send %q: %v", text, err)
	}
}

// Resize changes the size of the terminal while the program runs.
//
// It returns when the terminal has the new size, which is before the program
// knows of it: a key that is pressed right after it may reach the program
// first. A test that goes on with a key waits for what the program draws
// for the new size (waitFrame, waitTooSmall).
func (s *Session) Resize(cols, rows int) {
	s.t.Helper()
	if err := s.term.Resize(cols, rows); err != nil {
		s.t.Fatalf("cannot resize the terminal to %dx%d: %v", cols, rows, err)
	}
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
		code, ended, err := s.term.Exit()
		if err != nil {
			s.t.Fatalf("exit code: %v", err)
		}
		if ended {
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
	_, ended, _ := s.term.Exit()
	return !ended
}

// Stderr returns what the program wrote to its standard error so far.
func (s *Session) Stderr() string {
	data, _ := os.ReadFile(s.stderrFile)
	return string(data)
}

// LastFile returns the first three lines of the "last" file: the book, the
// line and the number of lines. The place of the book (#118) follows them in
// two more lines, and its mark and the size and the time of the book's file
// (#173) in three after those; none of them is returned. It fails the test
// if the file is not there.
func (s *Session) LastFile() (book string, line, total int) {
	s.t.Helper()
	data, err := os.ReadFile(filepath.Join(s.ConfDir, "last"))
	if err != nil {
		s.t.Fatalf("no last file: %v", err)
	}
	fields := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(fields) != 3 && len(fields) != 5 && len(fields) != 8 {
		s.t.Fatalf("last file has %d lines, want 3, 5 with the place, or 8 with its mark and file:\n%s", len(fields), data)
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

// testdataPath returns the path of the test file name. The two books that
// the tests of the parser read as well are kept once, in the testdata of
// internal/fb2text (#52): english.fb2, and russian.fb2, which the tests here
// call platform-russian.fb2. The others are in testdata here.
func testdataPath(name string) string {
	switch name {
	case "english.fb2":
		return filepath.Join("..", "fb2text", "testdata", "english.fb2")
	case "platform-russian.fb2":
		return filepath.Join("..", "fb2text", "testdata", "russian.fb2")
	}
	return filepath.Join("testdata", name)
}

// Book copies a test book (see testdataPath) into the directory of the
// session and returns its path there.
func Book(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(testdataPath(name))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

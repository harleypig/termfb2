//go:build terminal

package termtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/harleypig/termreader/internal/testsupport"
)

// How the reader stops, and in what state it leaves the terminal.

func TestExitCtrlQTwice(t *testing.T) {
	dir := t.TempDir()
	book := Book(t, dir, "english.fb2")
	// Something is on the screen before the reader starts, as in a shell
	// that has been used for a while.
	s := StartShell(t, ShellOptions{Options: Options{Dir: dir}},
		"echo written before the reader&& "+shellLine(binary, book))
	s.WaitTitle(sampleTitle)
	if got := s.Flag("cursor_flag"); got != "0" {
		t.Errorf("cursor_flag = %s while the book is shown, want 0: the reader has no cursor", got)
	}

	s.Press("C-q", "C-q")
	if code := s.WaitExit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stderr := s.Stderr(); stderr != "" {
		t.Errorf("standard error is not empty:\n%s", stderr)
	}

	// The terminal is usable: the prompt is back, the cursor is visible,
	// typed text echoes.
	s.ExpectUILeft()
	screen := s.WaitFor(shellPrompt)
	if screen[0] != "written before the reader" {
		t.Errorf("first line of the screen = %q, want what was there before the reader started", screen[0])
	}
	s.ExpectTerminalGivenBack()
}

func TestExitCtrlQOnceIsNotEnough(t *testing.T) {
	dir := t.TempDir()
	s := Start(t, Options{Dir: dir}, Book(t, dir, "english.fb2"))
	s.WaitTitle(sampleTitle)

	s.Press("C-q")
	time.Sleep(500 * time.Millisecond)
	if !s.Running() {
		t.Fatal("the program ended after a single Ctrl+Q")
	}
	if got := s.Title(); got != sampleTitle {
		t.Errorf("title = %q after a single Ctrl+Q, want the book as it was: %q", got, sampleTitle)
	}

	// Nothing was saved yet.
	if _, err := os.Stat(filepath.Join(s.ConfDir, "last")); err == nil {
		t.Errorf("a last file was written while the program is still running")
	}

	// The second Ctrl+Q ends the program, however late it comes.
	s.Press("C-q")
	if code := s.WaitExit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
}

// After a single Ctrl+Q the reader goes on as before: the next key does what
// it always does, once. (It used to act twice, #65; see
// TestReaderKeyAfterAPrefixKeyActsOnce.)
func TestExitKeyAfterASingleCtrlQActsOnce(t *testing.T) {
	dir := t.TempDir()
	s := Start(t, Options{Dir: dir}, Book(t, dir, "english.fb2"))
	s.WaitTitle(sampleTitle)

	s.Press("C-q", "Down")
	s.WaitGone(goldenPosition(0))
	if got := s.Title(); got != goldenTitle(1) {
		t.Errorf("title after Ctrl+Q, Down = %q, want the second line: %q", got, goldenTitle(1))
	}

	// Later keys are not affected.
	s.Press("Down")
	s.WaitTitle(goldenPosition(2))

	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
}

// Ctrl+Q, Escape, Ctrl+Q is not Ctrl+Q twice: Escape takes the first one
// back.
func TestExitEscapeTakesCtrlQBack(t *testing.T) {
	dir := t.TempDir()
	s := Start(t, Options{Dir: dir}, Book(t, dir, "english.fb2"))
	s.WaitTitle(sampleTitle)

	s.Press("C-q", "Escape", "C-q")
	time.Sleep(500 * time.Millisecond)
	if !s.Running() {
		t.Fatal("the program ended although Escape was pressed between the two Ctrl+Q")
	}
	if got := s.Title(); got != sampleTitle {
		t.Errorf("title = %q, want the book as it was: %q", got, sampleTitle)
	}

	s.Press("C-q")
	if code := s.WaitExit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
}

// The other keys that close other programs do not close the reader: only
// Ctrl+Q twice does, and q in the reader (#112, TestReaderQuitsWithQ).
func TestExitOtherKeysDoNotQuit(t *testing.T) {
	dir := t.TempDir()
	s := Start(t, Options{Dir: dir}, Book(t, dir, "english.fb2"))
	s.WaitTitle(sampleTitle)

	// Ctrl+D moves half a page down (#152), and Ctrl+U back up to the top.
	s.Press("Escape", "C-c", "C-d", "C-u", "Escape", "Escape", "C-x")
	// The keys are handled in order, so when the line has moved they have
	// all been handled.
	s.Press("Down")
	s.WaitTitle(goldenPosition(1))
	if !s.Running() {
		t.Fatal("the program ended without Ctrl+Q")
	}

	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
}

// Ctrl+W, Ctrl+C does not close the reader (#65): the book stays, and the
// program ends with Ctrl+Q Ctrl+Q as always and saves the place in the book.
// (The UI library the program was first written with, clui, had this key of
// its own to close the window on top. It used to close the reader window
// but not the program, which went on running with nothing on the screen.)
func TestExitCtrlWCtrlCDoesNotLeaveAnEmptyScreen(t *testing.T) {
	dir := t.TempDir()
	book := Book(t, dir, "english.fb2")
	s := StartProgram(t, ShellOptions{Options: Options{Dir: dir}}, binary, book)
	s.WaitTitle(sampleTitle)
	s.Press("Down", "Down")
	s.WaitTitle(goldenPosition(2))

	s.Press("C-w", "C-c")
	time.Sleep(500 * time.Millisecond)
	if !s.Running() {
		t.Fatal("the program ended after Ctrl+W, Ctrl+C")
	}
	if got := s.Title(); got != goldenTitle(2) {
		t.Fatalf("the book is not on the screen any more:\n%s", strings.Join(s.Screen(), "\n"))
	}
	// Nothing was saved yet.
	if _, err := os.Stat(filepath.Join(s.ConfDir, "last")); err == nil {
		t.Errorf("a last file was written while the program is still running")
	}
	s.Press("C-q", "C-q")

	if code := s.WaitExit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stderr := s.Stderr(); stderr != "" {
		t.Errorf("standard error is not empty:\n%s", stderr)
	}
	if gotBook, line, total := s.LastFile(); gotBook != book || line != 2 || total != goldenLines {
		t.Errorf("last file = %q %d/%d, want %q 2/%d", gotBook, line, total, book, goldenLines)
	}
	s.ExpectTerminalGivenBack()
}

// expectAfterUI checks that a message of the program is on the screen after
// the program has ended, and that it was written after the UI was closed and
// not while it was shown, where it would be drawn over or lost.
//
// The message is one line that starts with beginning and ends with end. What
// is looked for in what was written for the terminal differs between tmux
// and Windows (messageAfterUIProblem).
func expectAfterUI(t *testing.T, s *ShellSession, beginning, end string) {
	t.Helper()

	if problem := messageAfterUIProblem(s.output(), beginning, end); problem != "" {
		t.Error(problem)
	}
	{ // SCRATCH (#160, reverted): what the terminal was sent, around the message
		raw := s.output()
		fw := beginning[:min(len(beginning), 30)]
		t.Logf("SCRATCH raw %d bytes; message at %v; last frame char at %d", len(raw), allIndex(raw, fw), lastFrame(raw))
		for _, i := range allIndex(raw, fw) {
			t.Logf("SCRATCH around %d: %q", i, raw[max(0, i-600):min(len(raw), i+300)])
		}
		t.Logf("SCRATCH tail: %q", raw[max(0, len(raw)-1500):])
	}

	// On the screen the message is wrapped at the width of the terminal, so
	// only its first words are looked for.
	firstWords := beginning[:min(len(beginning), 40)]
	s.WaitFor(shellPrompt)
	if screen := strings.Join(s.Screen(), "\n"); !strings.Contains(screen, firstWords) {
		t.Errorf("the message is not on the screen after the program ended:\n%s", screen)
	}
}

// SCRATCH (#160, reverted)
func allIndex(s, sub string) []int {
	var out []int
	for i := 0; ; {
		j := strings.Index(s[i:], sub)
		if j < 0 {
			return out
		}
		out = append(out, i+j)
		i += j + 1
	}
}

// SCRATCH (#160, reverted)
func lastFrame(raw string) int {
	last := -1
	for _, r := range "╔║╚═╗╝" {
		last = max(last, strings.LastIndex(raw, string(r)))
	}
	return last
}

// SCRATCH (#160, reverted): the warning written during the UI only, and
// during the UI and after it.
func TestScratchWarningDuringTheUI(t *testing.T) {
	for _, mode := range []string{"during", "both"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			confDir := filepath.Join(dir, "conf")
			books := filepath.Join(confDir, "book.db", "books")
			book := Book(t, dir, "english.fb2")
			testsupport.WriteFile(t, filepath.Join(books, "damaged.json"), []byte("this is not a library record"))
			s := StartProgram(t, ShellOptions{Options: Options{Dir: dir, ConfDir: confDir, Env: []string{"TERMREADER_BREAK=" + mode}}, StderrOnScreen: true}, binary, book)
			s.WaitTitle(sampleTitle)
			time.Sleep(time.Second)
			t.Logf("SCRATCH screen during the UI:\n%s", strings.Join(s.Screen(), "\n"))
			s.Quit()
			expectAfterUI(t, s, "termreader: warning: skipped 1 damaged library record(s) in "+books+": ", "damaged.json")
			t.Logf("SCRATCH screen after:\n%s", strings.Join(s.Screen(), "\n"))
		})
	}
}

func TestExitWarningAboutSkippedRecordsComesAfterTheUI(t *testing.T) {
	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf")
	books := filepath.Join(confDir, "book.db", "books")
	book := Book(t, dir, "english.fb2")
	testsupport.WriteFile(t, filepath.Join(books, "damaged.json"), []byte("this is not a library record"))

	s := StartProgram(t, ShellOptions{Options: Options{Dir: dir, ConfDir: confDir}, StderrOnScreen: true}, binary, book)
	s.WaitTitle(sampleTitle)
	if screen := strings.Join(s.Screen(), "\n"); strings.Contains(screen, "warning") {
		t.Errorf("the warning is drawn into the UI:\n%s", screen)
	}

	// A warning: the program ran, so the exit code is 0.
	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	expectAfterUI(t, s, "termreader: warning: skipped 1 damaged library record(s) in "+books+": ", "damaged.json")
	s.ExpectTerminalGivenBack()

	// The damaged file is left alone, and the book got its record.
	if data, err := os.ReadFile(filepath.Join(books, "damaged.json")); err != nil || string(data) != "this is not a library record" {
		t.Errorf("the damaged record was changed: %q, %v", data, err)
	}
	if entries, _ := os.ReadDir(books); len(entries) != 2 {
		t.Errorf("the library has %d files, want the damaged one and the record of the book", len(entries))
	}
}

func TestExitFailedSaveComesAfterTheUI(t *testing.T) {
	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf")
	books := filepath.Join(confDir, "book.db", "books")
	book := Book(t, dir, "english.fb2")
	if err := os.MkdirAll(books, 0o755); err != nil {
		t.Fatal(err)
	}
	ReadOnlyDir(t, books)

	s := StartProgram(t, ShellOptions{Options: Options{Dir: dir, ConfDir: confDir}, StderrOnScreen: true}, binary, book)
	s.WaitTitle(sampleTitle)

	if code := s.Quit(); code != 1 {
		t.Errorf("exit code = %d, want 1: the progress was not saved", code)
	}
	expectAfterUI(t, s, "termreader: cannot add "+book+" to the library: ", accessDenied)
	s.ExpectTerminalGivenBack()
}

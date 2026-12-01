//go:build terminal

package termtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Terminal types: what the program does with different values of TERM.
//
// tmux sets TERM for everything it starts (to "tmux-256color" or "screen",
// depending on its version) whatever the value outside is, so Options.Env
// cannot change it. These tests start the program through env(1) instead
// (Options.Wrap). The terminal is tmux in every case: a test with another
// TERM shows that the program finds the description of that terminal and
// draws with it, as far as that terminal and tmux agree. They agree on the
// drawing and on Page Down; function and arrow keys differ, so they are not
// pressed here.

// printTerm is a wrapper that writes the TERM the program gets to standard
// error and then runs the program.
var printTerm = []string{"sh", "-c", `echo "TERM=$TERM" >&2; exec "$@"`, "sh"}

func TestTermIsSetByTmux(t *testing.T) {
	dir := t.TempDir()
	s := Start(t, Options{Dir: dir, Env: []string{"TERM=linux"}, Wrap: printTerm}, Book(t, dir, "english.fb2"))
	s.WaitTitle("The Golden Sample")

	term := strings.TrimSpace(s.Stderr())
	if !strings.HasPrefix(term, "TERM=tmux") && !strings.HasPrefix(term, "TERM=screen") {
		t.Errorf("the program was started with %q, want the TERM of tmux (tmux... or screen...)", term)
	}
	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
}

func TestTermTypesThatWork(t *testing.T) {
	for _, term := range []string{"xterm-256color", "xterm", "screen", "screen-256color", "tmux-256color", "linux"} {
		t.Run(term, func(t *testing.T) {
			dir := t.TempDir()
			book := Book(t, dir, "english.fb2")
			s := Start(t, Options{Dir: dir, Wrap: []string{"env", "TERM=" + term}}, book)

			screen := s.waitFrame("[3%] [1/33] J.Doe - The Golden Sample", 80, 24)
			text := textOf(screen)
			if got := strings.TrimSpace(text[0]); got != "Jane Doe" {
				t.Errorf("first line of text = %q, want %q", got, "Jane Doe")
			}

			last := text[len(text)-1]
			s.Press("PageDown")
			screen = s.waitFrame("[66%] [22/33]", 80, 24)
			if got := textOf(screen)[0]; got != last {
				t.Errorf("after a page down the first line is %q, want the line that was last: %q", got, last)
			}

			if code := s.Quit(); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if stderr := s.Stderr(); stderr != "" {
				t.Errorf("standard error is not empty:\n%s", stderr)
			}
			// The terminal is given back.
			s.checkNoUI()
			if gotBook, line, total := s.LastFile(); gotBook != book || line != 21 || total != 33 {
				t.Errorf("last file = %q %d/%d, want %q 21/33", gotBook, line, total, book)
			}
		})
	}
}

// A terminal the UI cannot be drawn on gives a message and an error, not a
// broken screen. The message is one line that names what is known: the
// value of TERM. Nothing is saved: the book was not shown.
func TestTermTypesThatCannotWork(t *testing.T) {
	for _, c := range []struct {
		name   string
		wrap   []string
		reason string
	}{
		{"dumb", []string{"env", "TERM=dumb"}, `TERM is "dumb"`},
		{"unset", []string{"env", "-u", "TERM"}, "TERM is not set"},
		{"empty", []string{"env", "TERM="}, "TERM is not set"},
		{"unknown", []string{"env", "TERM=no-such-terminal"}, `TERM is "no-such-terminal"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.name == "unknown" {
				oldDisplayOnly(t, "the test asserts that a TERM without an entry in the terminfo database stops the program with an error; "+
					"that came from the terminal library looking TERM up there. The new display looks nothing up: it refuses a TERM that is "+
					"\"dumb\" or not set and draws on every other terminal with the usual escape sequences")
			}
			dir := t.TempDir()
			s := Start(t, Options{Dir: dir, Wrap: c.wrap}, Book(t, dir, "english.fb2"))

			if code := s.WaitExit(); code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			want := "termfb2: cannot start the terminal UI: no usable terminal: " + c.reason + "\n"
			if stderr := s.Stderr(); stderr != want {
				t.Errorf("standard error = %q, want %q", stderr, want)
			}
			s.checkNoCrash()
			s.checkNoUI()
			if _, err := os.Stat(filepath.Join(s.ConfDir, "last")); err == nil {
				t.Errorf("a last file was written although no book was shown")
			}
		})
	}
}

// The message for a terminal type that cannot be used names the type. It
// does not ask whether the output is redirected: that does not stop the
// program (TestStartupRedirectedInATerminal).
func TestTermTypeMessageNamesTheTerminal(t *testing.T) {
	dir := t.TempDir()
	s := Start(t, Options{Dir: dir, Wrap: []string{"env", "TERM=dumb"}}, Book(t, dir, "english.fb2"))
	if code := s.WaitExit(); code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if stderr := s.Stderr(); !strings.Contains(stderr, "dumb") || strings.Contains(stderr, "redirected") {
		t.Errorf("standard error = %q, want a message that names the terminal type dumb", stderr)
	}
}

// textColours returns the first line of text of the reader with the escape
// sequences for its colours, as tmux reports them.
func (s *Session) textColours() string {
	s.t.Helper()
	lines := strings.Split(s.LineColours(1), "\n")
	return lines[0]
}

// Colours: without settings the text and the frame have the terminal's own
// colours, that is, the program selects none, whatever the terminal type is.
// The settings textColor and backColor change the colours of the text; one
// of them alone leaves the other colour to the terminal.
func TestColours(t *testing.T) {
	const (
		esc    = "\x1b["
		fgNone = esc + "39m" // back to the terminal's text colour
		bgNone = esc + "49m" // back to the terminal's background
		jane   = "Jane Doe"
	)
	spaces := strings.Repeat(" ", 35)
	check := func(t *testing.T, s *Session, want string) {
		t.Helper()
		s.waitFrame("[1/33]", 80, 24)
		if got := s.textColours(); got != want {
			t.Errorf("the first line of text with its colours is\n%q\nwant\n%q", got, want)
		}
		if code := s.Quit(); code != 0 {
			t.Errorf("exit code = %d, want 0", code)
		}
	}

	for _, term := range []string{"", "xterm-256color", "screen", "linux"} {
		name := term
		var wrap []string
		if term == "" {
			name = "TERM of tmux"
		} else {
			wrap = []string{"env", "TERM=" + term}
		}
		t.Run("default/"+name, func(t *testing.T) {
			dir := t.TempDir()
			// no escape sequence at all: nothing but the terminal's colours
			check(t, Start(t, Options{Dir: dir, Wrap: wrap}, Book(t, dir, "english.fb2")),
				"║"+spaces+jane+spaces+"║")
		})
	}

	for _, c := range []struct {
		name, conf, want string
	}{
		{"both", "textColor=green\nbackColor=blue\n",
			"║" + esc + "32m" + esc + "44m" + spaces + jane + spaces + fgNone + bgNone + "║"},
		{"text only", "textColor=green\n",
			"║" + esc + "32m" + spaces + jane + spaces + fgNone + "║"},
		{"background only", "backColor=blue\n",
			"║" + esc + "44m" + spaces + jane + spaces + bgNone + "║"},
		{"default by name", "textColor=default\nbackColor=default\n",
			"║" + spaces + jane + spaces + "║"},
	} {
		t.Run("configured/"+c.name, func(t *testing.T) {
			if c.name == "text only" {
				skipOnWindows(t, windowsBlankCells)
			}
			if c.name == "both" || c.name == "text only" {
				needsTextColourInBlankCells(t)
			}
			dir := t.TempDir()
			confDir := filepath.Join(dir, "conf")
			if err := os.MkdirAll(confDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(confDir, "termfb2.conf"), []byte(c.conf), 0o644); err != nil {
				t.Fatal(err)
			}
			check(t, Start(t, Options{Dir: dir, ConfDir: confDir}, Book(t, dir, "english.fb2")), c.want)
		})
	}
}

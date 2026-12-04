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
// (Options.Wrap). The terminal is tmux in every case.
//
// The program does not look TERM up anywhere: it draws with the escape
// sequences every terminal of today understands, whatever TERM names. It
// reads TERM for one thing only, to refuse a terminal that says of itself
// that it cannot be drawn on: "dumb", or no value at all. That is a
// courtesy, not support for terminal types (issue #110, and the README).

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

// The last one is a name no terminal has: the program starts with it like
// with any other. (The libraries the program was first written with looked
// TERM up in the terminfo database and refused a name that was not there.)
func TestTermTypesThatWork(t *testing.T) {
	for _, term := range []string{"xterm-256color", "xterm", "screen", "screen-256color", "tmux-256color", "linux", "no-such-terminal"} {
		t.Run(term, func(t *testing.T) {
			dir := t.TempDir()
			book := Book(t, dir, "english.fb2")
			s := Start(t, Options{Dir: dir, Wrap: []string{"env", "TERM=" + term}}, book)

			screen := s.waitFrame(goldenTitle(0), 80, 24)
			text := textOf(screen)
			if got := strings.TrimSpace(text[0]); got != "Jane Doe" {
				t.Errorf("first line of text = %q, want %q", got, "Jane Doe")
			}

			// a page down stops at the end of the book (#227), with the
			// line that was last higher up on the screen
			last := text[len(text)-1]
			s.Press("PageDown")
			screen = s.waitFrame(goldenPlace(goldenLastPosition), 80, 24)
			if row := len(text) - 1 - goldenLastPosition; textOf(screen)[row] != last {
				t.Errorf("after a page down row %d is %q, want the line that was last: %q", row+1, textOf(screen)[row], last)
			}

			if code := s.Quit(); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if stderr := s.Stderr(); stderr != "" {
				t.Errorf("standard error is not empty:\n%s", stderr)
			}
			// The terminal is given back.
			s.checkNoUI()
			if gotBook, line, total := s.LastFile(); gotBook != book || line != goldenLastPosition || total != goldenLines {
				t.Errorf("last file = %q %d/%d, want %q %d/%d", gotBook, line, total, book, goldenLastPosition, goldenLines)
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
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			s := Start(t, Options{Dir: dir, Wrap: c.wrap}, Book(t, dir, "english.fb2"))

			if code := s.WaitExit(); code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			want := "termreader: cannot start the terminal UI: no usable terminal: " + c.reason + "\n"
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
		bgNone = esc + "49m" // back to the terminal's background
		jane   = "Jane Doe"
	)
	spaces := strings.Repeat(" ", 35)
	check := func(t *testing.T, s *Session, want string) {
		t.Helper()
		s.waitFrame(goldenPosition(0), 80, 24)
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

	// With a text colour the line is checked cell by cell and not as what
	// the terminal reports for it: where the text colour begins and ends in
	// a line depends on which cells without a character the terminal gives
	// it (see hasTextColours).
	checkCells := func(t *testing.T, s *Session, fg, bg int) {
		t.Helper()
		s.waitFrame(goldenPosition(0), 80, 24)
		row := readerCells(s)[1]
		var text strings.Builder
		for x, cell := range row {
			text.WriteRune(cell.Char)
			if x == 0 || x == len(row)-1 {
				if cell.Fg != 39 || cell.Bg != 49 {
					t.Errorf("column %d (%q, the frame) has the colours %d on %d, want the terminal's own (39 on 49)",
						x+1, cell.Char, cell.Fg, cell.Bg)
				}
			} else if !cell.hasTextColours(fg, bg) {
				t.Errorf("column %d (%q) has the colours %d on %d, want %d on %d", x+1, cell.Char, cell.Fg, cell.Bg, fg, bg)
			}
		}
		if got, want := text.String(), "║"+spaces+jane+spaces+"║"; got != want {
			t.Errorf("the first line of text is\n%q\nwant\n%q", got, want)
		}
		if code := s.Quit(); code != 0 {
			t.Errorf("exit code = %d, want 0", code)
		}
	}

	for _, c := range []struct {
		name, conf string
		// what the terminal reports for the line; or, if it is empty, the
		// colours of the cells of the text
		want   string
		fg, bg int
	}{
		{"both", "textColor=green\nbackColor=blue\n", "", 32, 44},
		{"text only", "textColor=green\n", "", 32, 49},
		{"background only", "backColor=blue\n",
			"║" + esc + "44m" + spaces + jane + spaces + bgNone + "║", 0, 0},
		{"default by name", "textColor=default\nbackColor=default\n",
			"║" + spaces + jane + spaces + "║", 0, 0},
	} {
		t.Run("configured/"+c.name, func(t *testing.T) {
			dir := t.TempDir()
			confDir := filepath.Join(dir, "conf")
			if err := os.MkdirAll(confDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(confDir, "termreader.conf"), []byte(c.conf), 0o644); err != nil {
				t.Fatal(err)
			}
			s := Start(t, Options{Dir: dir, ConfDir: confDir}, Book(t, dir, "english.fb2"))
			if c.want == "" {
				checkCells(t, s, c.fg, c.bg)
			} else {
				check(t, s, c.want)
			}
		})
	}
}

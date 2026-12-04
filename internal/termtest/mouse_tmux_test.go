//go:build terminal && !windows

package termtest

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/harleypig/termreader/internal/app"
)

// Real mouse events (#160). readerMouse in reader_helpers_test.go writes a
// mouse report straight into the program's input, so the program gets it
// whether it asked the terminal for the mouse or not, and nothing there
// shows that it asks. Here the program's tmux is itself shown in a pane of
// a second tmux, which plays the terminal: the program's request for mouse
// reports goes out through its tmux to that pane, a report written into
// the pane is read by the client of the program's tmux as a terminal's
// mouse input, and the program's tmux hands it on only if the program
// asked for the mouse, as a terminal does.
//
// tmux only: the Windows console has no second terminal to play a
// terminal's part, and no state that tells whether the program asks for
// the mouse.

// outerTerminal is the second tmux: one pane, running a client of the
// program's tmux.
type outerTerminal struct {
	*tmuxTerminal
	s *Session
}

// attachTerminal shows the tmux of s in a pane of a new tmux of the same
// size, and waits until that client is attached. The status line of the
// program's tmux is switched off, so that the program keeps the whole
// pane and a row of a mouse report is a row of the program's screen.
func attachTerminal(s *Session) *outerTerminal {
	s.t.Helper()
	inner := s.term.(*tmuxTerminal)
	if _, err := inner.tmux("set-option", "-g", "status", "off"); err != nil {
		s.t.Fatal(err)
	}
	size, err := inner.tmux("display-message", "-p", "#{pane_width} #{pane_height}")
	if err != nil {
		s.t.Fatal(err)
	}
	var cols, rows int
	if _, err := fmt.Sscan(size, &cols, &rows); err != nil {
		s.t.Fatalf("the size of the program's tmux, %q: %v", size, err)
	}

	run, err := os.MkdirTemp(runDir, "outer-")
	if err != nil {
		s.t.Fatal(err)
	}
	exitFile := filepath.Join(run, "exit")
	// TMUX is set in a pane of tmux, and a client started there refuses to
	// attach while it is
	script := fmt.Sprintf("env -u TMUX tmux -S %s attach; echo $? >%s; exec sleep 600", quote(inner.socket), quote(exitFile))
	outer, err := startTmux(cols, rows, os.Environ(), script, exitFile)
	if err != nil {
		os.RemoveAll(run)
		s.t.Fatal(err)
	}
	outer.dir = run
	s.t.Cleanup(outer.Close)

	o := &outerTerminal{tmuxTerminal: outer, s: s}
	o.waitFor("the client of the program's tmux to attach", func() bool {
		attached, _ := inner.tmux("display-message", "-p", "#{session_attached}")
		return strings.TrimSpace(attached) == "1"
	})
	return o
}

// waitFor waits until done holds, and fails the test if it does not.
func (o *outerTerminal) waitFor(what string, done func() bool) {
	o.s.t.Helper()
	for deadline := time.Now().Add(waitTimeout); !done(); time.Sleep(pollInterval) {
		if code, ended, _ := o.Exit(); ended {
			o.s.t.Fatalf("waiting for %s: the client of the program's tmux ended with %d", what, code)
		}
		if time.Now().After(deadline) {
			o.s.t.Fatalf("timed out waiting for %s", what)
		}
	}
}

// waitMouse waits until the pane of the second tmux asks for clicks and the
// wheel ("1") or not ("0"): what the program asked its own terminal for,
// handed on by its tmux.
func (o *outerTerminal) waitMouse(want string) {
	o.s.t.Helper()
	got := ""
	o.waitFor("mouse_button_flag "+want+" in the terminal of the program's tmux", func() bool {
		out, err := o.tmux("display-message", "-p", "#{mouse_button_flag}")
		got = strings.TrimSpace(out)
		return err == nil && got == want
	})
}

// Mouse writes a mouse report into the pane of the second tmux, as a
// terminal does when the mouse is used in it: SGR encoding, col and row
// from 1, button as for readerMouse; a release after a button.
func (o *outerTerminal) Mouse(button, col, row int) {
	o.s.t.Helper()
	at := strconv.Itoa(button) + ";" + strconv.Itoa(col) + ";" + strconv.Itoa(row)
	report := "\x1b[<" + at + "M"
	if button < 64 {
		report += "\x1b[<" + at + "m"
	}
	if err := o.Send(report); err != nil {
		o.s.t.Fatal(err)
	}
}

// Press sends keys through the second tmux, the way the mouse reports go:
// a key sent so arrives after a report sent before it, which a key sent to
// the program's tmux directly need not.
func (o *outerTerminal) Press(keys ...string) {
	o.s.t.Helper()
	for _, key := range keys {
		if err := o.tmuxTerminal.Press(key); err != nil {
			o.s.t.Fatal(err)
		}
	}
}

// With readerMouse = page, the default, the program asks the terminal for
// the mouse: a turn of the wheel and a click in the bottom band that a
// terminal reports reach it, and move the text.
//
// Goes red if the program does not ask the terminal for clicks and the
// wheel, or if a wheel or a click the terminal reports does not move the
// reader as it should.
func TestRealMouseReachesTheReader(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{Conf: "readerMouse = page\n"})
	o := attachTerminal(r.Session)
	o.waitMouse("1")

	o.Mouse(65, 40, 10)
	r.WaitAt(app.WheelLines)
	o.Mouse(0, 40, 24)
	r.WaitAt(app.WheelLines + r.Page())
}

// With readerMouse = select the program does not ask the terminal for the
// mouse in the reader, so the same wheel and click, reported by the
// terminal all the same, do not reach it; in the library, which takes the
// mouse, they do.
//
// Goes red if the program asks for the mouse in the reader, if a report
// reaches it there although it did not ask, or if the library does not get
// the mouse.
func TestRealMouseLeftToTheTerminal(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{Conf: "readerMouse = select\n"})
	o := attachTerminal(r.Session)
	o.waitMouse("0")

	o.Mouse(65, 40, 10)
	o.Mouse(0, 40, 24)
	o.Press("Down")
	r.WaitAt(1)

	o.Press("F2")
	r.WaitFor("Book list")
	o.waitMouse("1")
}

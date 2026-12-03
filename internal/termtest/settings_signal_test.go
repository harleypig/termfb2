//go:build terminal && !windows

package termtest

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// The settings screen (issue #168) with a change pending, and the program
// ended from outside: the terminal closed under it (a hangup, as in
// hangup_test.go), an interrupt, or a request to end. None of these is
// Save, so the settings file stays as it was: its bytes, its time, and
// nothing beside it.
//
// Goes red if the way the program ends on a signal saves the pending
// changes of the screen or of its question, or leaves a file beside the
// settings file.
func TestSettingsNotWrittenOnASignal(t *testing.T) {
	const conf = "# mine\njustify = 0\n"
	ways := []struct {
		name     string
		question bool
		end      func(t *testing.T, s *Session, program int)
	}{
		{"the terminal closed, the screen open", false, settingsHangup},
		{"the terminal closed, the question open", true, settingsHangup},
		{"an interrupt, the screen open", false, settingsSignal(syscall.SIGINT)},
		{"a request to end, the question open", true, settingsSignal(syscall.SIGTERM)},
	}
	for _, way := range ways {
		t.Run(way.name, func(t *testing.T) {
			dir := t.TempDir()
			confDir := filepath.Join(dir, "conf")
			path := agedSettingsConf(t, confDir, "termreader.conf", conf)
			s := Start(t, Options{Dir: dir, ConfDir: confDir, Spaced: true}, settingsScreenBook(t, dir))
			s.WaitTitle("Settings Sample")

			settingsChangeJustify(s, "on")
			if way.question {
				s.Press("Escape")
				s.WaitFor("Settings changed")
			}
			way.end(t, s, programOf(t, s))
			settingsUntouched(t, path, conf)
		})
	}
}

// settingsHangup closes the terminal of the session under the program.
func settingsHangup(t *testing.T, s *Session, program int) {
	t.Helper()
	if _, err := s.term.(*tmuxTerminal).tmux("kill-server"); err != nil {
		t.Fatal(err)
	}
	settingsWaitEnded(t, program)
}

// settingsSignal sends the program a signal.
func settingsSignal(sig syscall.Signal) func(t *testing.T, s *Session, program int) {
	return func(t *testing.T, s *Session, program int) {
		t.Helper()
		if err := syscall.Kill(program, sig); err != nil {
			t.Fatal(err)
		}
		settingsWaitEnded(t, program)
	}
}

// settingsWaitEnded waits for the process to end, as hangup_test.go does:
// with the terminal gone nothing can show an exit code.
func settingsWaitEnded(t *testing.T, program int) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if syscall.Kill(program, 0) != nil {
			return
		}
	}
	syscall.Kill(program, syscall.SIGKILL)
	t.Fatal("the program did not end")
}

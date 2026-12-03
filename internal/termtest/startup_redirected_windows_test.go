//go:build terminal && windows

package termtest

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// Standard input or output that is redirected does not stop the reader on
// Windows either, as long as the program has a console: it draws on the
// console itself and reads the keys from it, and follows its window to
// another size. Nothing of the UI goes into the redirected output.
//
// TestStartupRedirectedInATerminal runs on the Windows console as well, in a
// ShellSession of cmd.exe; this one adds the wheel of the mouse and a resize
// with the redirections. Its command line is written here and not by
// StartShell, which leaves the interactive cmd.exe behind.
func TestStartupRedirectedInAConsole(t *testing.T) {
	tests := []struct {
		name     string
		redirect func(out string) string
	}{
		{"output to a file", func(out string) string { return ">" + out }},
		{"input from the null device", func(out string) string { return "<NUL" }},
		{"input from a file", func(out string) string { return "<" + out + ".in" }},
		{"input and output", func(out string) string { return "<NUL >" + out }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			book := Book(t, dir, "english.fb2")
			out := filepath.Join(dir, "output")
			testsupport.WriteFile(t, out+".in", []byte("jjjj\r\n"))

			s := &Session{t: t, Dir: dir, ConfDir: filepath.Join(dir, "conf"), stderrFile: filepath.Join(dir, "stderr")}
			// the counters this test waits for are those of the reader
			// without space or margin (#187), as Start pins them
			pinUnspaced(t, s.ConfDir)
			var words []string
			for _, word := range []string{binary, book, out, s.stderrFile} {
				quoted, err := cmdQuote(word)
				if err != nil {
					t.Fatal(err)
				}
				words = append(words, quoted)
			}
			// as startTerminal runs a program, with the redirection in front
			// of the one of the standard error
			line := fmt.Sprintf(`%s /d /s /c "%s %s %s 2>%s"`, cmdExe(), words[0], words[1], test.redirect(words[2]), words[3])
			term, err := startConsole(80, 24, sessionEnv(s.ConfDir, nil), line)
			if err != nil {
				t.Fatalf("cannot start the terminal: %v", err)
			}
			s.term = term
			s.cleanup(nil)

			s.WaitTitle(sampleTitle)
			s.Press("Down")
			s.WaitTitle(goldenPosition(1))
			// the wheel as well: the mouse is read from the console
			readerMouse(s, 65, 40, 10)
			s.WaitTitle(goldenPosition(4))
			// the book is formatted again for the new width (#13), with the
			// same text at the top (#118)
			top, total, _ := reflowedAt(t, book, 80, 4, 60)
			s.Resize(60, 20)
			s.waitFrame(fmt.Sprintf("[%d/%d]", top+1, total), 60, 20)

			s.Press("C-q", "C-q")
			if code := s.WaitExit(); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if stderr := s.Stderr(); stderr != "" {
				t.Errorf("standard error is not empty:\n%s", stderr)
			}
			if data, err := os.ReadFile(out); err == nil && len(data) != 0 {
				t.Errorf("%d bytes of the UI went into the redirected output: %q...", len(data), data[:min(len(data), 60)])
			}
			if _, line, _ := s.LastFile(); line != top {
				t.Errorf("line in the last file = %d, want %d", line, top)
			}
			s.checkNoUI()
		})
	}
}

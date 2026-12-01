//go:build terminal

package termtest

import (
	"path/filepath"
	"strings"
	"testing"
)

// A book whose file ends in the middle of its text is shown up to there, and
// says so where the text ends and again after the program has ended (issue
// #117).
func TestDamagedBookSaysSo(t *testing.T) {
	dir := t.TempDir()
	text := TestdataText(t, "english.fb2")
	book := PutFile(t, filepath.Join(dir, "cut.fb2"), []byte(text[:strings.Index(text, "Averyvery")+5]))

	s := Start(t, Options{Dir: dir}, book)
	s.WaitFor("Short.")
	// The book fits the window: the notice is there before End, which is
	// waited for so that the screen below is the one at the end.
	s.Press("End")
	s.WaitTitle("[100%] [17/17]")
	screen := s.WaitFor("*** The book is damaged and its text ends here: XML syntax error on line 43:")
	if joined := strings.Join(screen, "\n"); !strings.Contains(joined, "unexpected EOF ***") || !strings.Contains(joined, "--- THE END ---") {
		t.Errorf("the end of the text is not the notice and the marker:\n%s", joined)
	}

	// The book was shown, and the message is not lost when the screen is
	// given back. The exit code is that of a failure, as for any message
	// after the end (Finish); telling a damaged book apart is the start-up
	// code's to do.
	if code := s.Quit(); code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	want := "termfb2: the book " + book + " is damaged and its text ends early: XML syntax error on line 43: unexpected EOF\n"
	if got := s.Stderr(); got != want {
		t.Errorf("standard error = %q, want %q", got, want)
	}
}

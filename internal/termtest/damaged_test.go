//go:build terminal

package termtest

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// A book whose file ends in the middle of its text is shown up to there, and
// says so where the text ends and again after the program has ended (issue
// #117).
func TestDamagedBookSaysSo(t *testing.T) {
	dir := t.TempDir()
	text := TestdataText(t, "english.fb2")
	book := testsupport.WriteFile(t, filepath.Join(dir, "cut.fb2"), []byte(text[:strings.Index(text, "Averyvery")+5]))

	s := Start(t, Options{Dir: dir}, book)
	s.WaitFor("Short.")
	// End shows the last page, with the notice above the marker of the
	// end, which is waited for so that the screen below is the one at the
	// end. The last line is on the screen: the title shows 100%.
	s.Press("End")
	s.WaitFor("--- THE END ---")
	s.WaitTitle("[100%]")
	screen := s.WaitFor("*** The book is damaged and its text ends here: XML syntax error on line 43:")
	if joined := strings.Join(screen, "\n"); !strings.Contains(joined, "unexpected EOF ***") || !strings.Contains(joined, "--- THE END ---") {
		t.Errorf("the end of the text is not the notice and the marker:\n%s", joined)
	}

	// The message is not lost when the screen is given back. The book was
	// shown, so it is no failure: the exit code is 0.
	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	want := "termreader: the book " + book + " is damaged and its text ends early: XML syntax error on line 43: unexpected EOF\n"
	if got := s.Stderr(); got != want {
		t.Errorf("standard error = %q, want %q", got, want)
	}
}

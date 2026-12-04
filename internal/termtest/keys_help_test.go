//go:build terminal

package termtest

import (
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/app"
)

// The keys on the screen and the keys that are standard in other pagers
// (#112): the hint in the bottom line of the frame, the help on F1, ? and h,
// q to quit, and the new keys of the library and of the question.

// waitBottomLine waits until the bottom line of the frame begins with the
// corner and a hint.
func waitBottomLine(s *Session, corner, hint string) {
	s.t.Helper()
	s.waitFor("the bottom line to begin with "+corner+hint, func(screen []string) bool {
		return strings.HasPrefix(screen[len(screen)-1], corner+hint)
	})
}

func TestKeyHintInTheBottomLine(t *testing.T) {
	_, s := startStandardLibrary(t, Options{})
	waitBottomLine(s, "╚", app.KeyHint(app.ViewLibrary))

	s.Press("Down", "DC")
	s.WaitFor("Remove")
	waitBottomLine(s, "└", app.KeyHint(app.ViewQuestion))

	s.Press("F1")
	s.WaitTitle("Keys: Remove book")
	waitBottomLine(s, "╚", app.KeyHint(app.ViewHelp))

	// one Escape at a time: the help, the question, the library
	s.Press("Escape")
	s.WaitTitle("Book list []")
	s.WaitFor("Remove")
	s.Press("Escape")
	s.WaitGone("Remove")
	s.Press("Escape")
	s.WaitTitle(libraryFoundationTitle)
	waitBottomLine(s, "╚", "F1 help  q quit═")
	s.LibraryQuit()
}

// F1 and h open the help of the reader; Escape, F1 and q close it, and
// the reader is where it was.
//
// The terminal is 80x30, 28 rows of text, as in the unit test of the help
// screen (TestHelpScreen): the reader's help has 25 rows at 80 columns
// today, the version last, so three more keys still fit before this
// terminal has to grow. It
// is not 80x24, because the help is not held to 24 rows (issue #160): what
// does not fit scrolls, which the second case checks at 80x24.
//
// Goes red if a key does not open the help or close it, if the reader is
// not where it was after it, if q in the help ends the program, or if a
// line of the reader's keys is not on the screen.
func TestReaderHelp(t *testing.T) {
	const cols, rows = 80, 30
	r := openReader(t, "reader-long.fb2", readerOptions{Cols: cols, Rows: rows})
	r.Press("Down", "Down")
	r.WaitAt(2)

	for _, keys := range [][2]string{{"F1", "Escape"}, {"h", "F1"}, {"h", "q"}, {"H", "Escape"}} {
		t.Logf("%s opens, %s closes", keys[0], keys[1])
		r.Press(keys[0])
		screen := r.WaitTitle("Keys: Reader")
		checkFrame(t, screen, cols, rows)
		text := strings.Join(screen, "\n")
		for _, line := range app.KeysOf(app.ViewReader) {
			if !strings.Contains(text, line.What) {
				t.Errorf("the help does not say %q:\n%s", line.What, text)
			}
		}
		r.Press(keys[1])
		r.WaitAt(2)
	}

	// q in the help closes the help and does not end the program
	if !r.Running() {
		t.Fatal("the program ended")
	}

	// At 80x24 the help does not fit: its title counts the 22 rows shown,
	// and End scrolls to the last ones. The first screen and the last one
	// together say every line of the reader's keys. Goes red if a line of
	// the keys cannot be reached by scrolling, or is left out.
	t.Run("80x24 scrolls", func(t *testing.T) {
		r := openReader(t, "reader-long.fb2", readerOptions{})
		r.Press("h")
		first := r.WaitTitle("[1-22/")
		checkFrame(t, first, 80, 24)
		r.Press("End")
		last := r.waitFor("the help scrolled to its end", func(screen []string) bool {
			return strings.Contains(screen[0], "Keys: Reader") && !strings.Contains(screen[0], "[1-22/")
		})
		checkFrame(t, last, 80, 24)
		text := strings.Join(append(first, last...), "\n")
		for _, line := range app.KeysOf(app.ViewReader) {
			if !strings.Contains(text, line.What) {
				t.Errorf("scrolling the help does not show %q:\n%s", line.What, text)
			}
		}
		r.Press("Escape")
		r.WaitAt(0)
	})
}

// The help of the library, over the library: typed letters close nothing
// and filter nothing while it is open.
func TestLibraryHelp(t *testing.T) {
	_, s := startStandardLibrary(t, Options{})
	s.Press("F1")
	screen := s.WaitTitle("Keys: Library")
	checkFrame(t, screen, 80, 24)
	if text := strings.Join(screen, "\n"); !strings.Contains(text, "Ctrl+Home, Ctrl+End") || !strings.Contains(text, "filter the list") {
		t.Errorf("the help of the library is\n%s", text)
	}
	s.Press("a", "Escape")
	s.WaitLibraryFilter("", libraryStandardOrder)
	s.LibraryQuit()
}

// In the smallest terminal the program allows, the help scrolls, and its
// title says which rows are shown. Below that size the notice of the
// too-small terminal takes its place until the terminal is large enough.
func TestHelpInTheSmallestTerminal(t *testing.T) {
	cols, rows := app.MinTerminalWidth, app.MinTerminalHeight
	dir := t.TempDir()
	r := Start(t, Options{Cols: cols, Rows: rows, Dir: dir}, Book(t, dir, "reader-long.fb2"))
	r.WaitFor("Paragraph 001")
	r.Press("F1")
	screen := r.WaitTitle("[1-15/")
	checkFrame(t, screen, cols, rows)
	// the help keeps an empty column inside the frame, and begins with the
	// heading of the view's keys (#231)
	if !strings.HasPrefix(screen[1], "║ Reader ─") || !strings.HasPrefix(screen[2], "║ Down, j") {
		t.Errorf("the first rows of the help are %q and %q", screen[1], screen[2])
	}

	r.Press("End")
	screen = r.WaitFor("draw the")
	checkFrame(t, screen, cols, rows)

	r.Resize(cols-1, rows)
	r.waitTooSmall(cols-1, rows)
	r.Resize(cols, rows)
	r.WaitTitle("Keys: R")
	r.Press("Escape")
	r.WaitFor("Paragraph 001")
	waitBottomLine(r, "╚", app.KeyHint(app.ViewReader)+"═")
}

// q ends the program at once in the reader, and the place is saved as
// after Ctrl+Q twice.
func TestReaderQuitsWithQ(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{})
	r.Press("Down", "Down", "Down")
	r.WaitAt(3)
	r.Press("q")
	if code := r.WaitExit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if _, saved, total := r.LastFile(); saved != 3 || total != len(r.Lines) {
		t.Errorf("saved position = %d/%d, want 3/%d", saved, total, len(r.Lines))
	}
}

// Ctrl+L draws the screen again and moves nothing; the program goes on.
func TestRedrawKey(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{})
	r.Press("Down", "C-l", "Down")
	r.WaitAt(2)
	checkFrame(t, r.Screen(), 80, 24)
}

// Ctrl+Home and Ctrl+End go to the first and the last row of the library,
// and the wheel moves the selection by three rows.
func TestLibraryRowKeysAndWheel(t *testing.T) {
	_, s := startStandardLibrary(t, Options{})

	s.Send("\x1b[1;5F")
	s.WaitLibrarySelected("5", "Tolstoy, Leo")
	s.Send("\x1b[1;5H")
	s.WaitLibrarySelected("1", "Asimov, Isaac")

	readerMouse(s, 65, 40, 10)
	s.WaitLibrarySelected("4", "Tolstoy, Leo")
	readerMouse(s, 64, 40, 10)
	s.WaitLibrarySelected("1", "Asimov, Isaac")
	s.LibraryQuit()
}

// Left and Right choose the other answer of the question, as Tab does.
func TestQuestionLeftAndRight(t *testing.T) {
	lib, s := startLibraryAt(t, 80, 24, libraryStandardBooks()...)
	s.Press("DC")
	s.waitConfirmation(80, 24, "Villette")

	// Cancel is chosen first: Left chooses Remove, Right Cancel again, and
	// Left Remove, which Enter gives
	s.Press("Left", "Right", "Left", "Enter")
	s.WaitLibraryTitles("Foundation, Bleak House, Anna Karenina, War and Peace")
	if _, ok := lib.Records()["zzz.fb2"]; ok {
		t.Error("the record of Villette is still there")
	}
	s.LibraryQuit()
}

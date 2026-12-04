//go:build terminal

package termtest

import (
	"strings"
	"testing"
)

// The table of contents where it meets the other views, through the real
// program (#160): the mouse it takes under readerMouse = select and gives
// back, its own help, and t where something else has the keys. The display's
// tests (internal/tui contents_test.go) check the same in Update; these check
// that a terminal sees it.
//
// A key that is to do nothing is followed by one that does something, and
// the test waits for that: keys reach the program in order, so once the
// second has acted the first has been read.

// With readerMouse = select the table asks the terminal for the mouse and
// gives it back when it closes, by Escape and by going to an entry.
//
// Goes red if the reader asks for the mouse, if the table does not, or if
// the reader still asks for it after the table closed either way.
func TestContentsGivesTheMouseBack(t *testing.T) {
	skipOnWindows(t, "the Windows console has no state that tells whether the program asks for the mouse")
	dir := t.TempDir()
	readerConf(t, dir, "readerMouse = select\n")
	s := Start(t, Options{Dir: dir}, contentsBook(t, dir, "nested.fb2", contentsSections(t)))
	s.WaitFor("Part One")
	waitMouseButton(s, "the reader", "0")

	s.Press("t")
	s.WaitTitle("[1/7] Contents")
	waitMouseButton(s, "the table", "1")
	s.Press("Escape")
	s.WaitGone("Contents")
	waitMouseButton(s, "the reader after Escape in the table", "0")

	s.Press("t")
	s.WaitTitle("[1/7] Contents")
	waitMouseButton(s, "the table again", "1")
	s.Press("Down", "Enter")
	s.WaitGone("Contents")
	waitMouseButton(s, "the reader after an entry was chosen", "0")
	s.Quit()
}

// F1 in the table shows the table's help, and Escape closes it to the table
// as it was.
//
// Goes red if F1 shows another help or none, or if the table is not back
// with its selection after the help.
func TestContentsHelpThroughTheTerminal(t *testing.T) {
	dir := t.TempDir()
	s := Start(t, Options{Dir: dir}, contentsBook(t, dir, "nested.fb2", contentsSections(t)))
	s.WaitFor("Part One")

	s.Press("t", "Down", "Down")
	s.WaitTitle("[3/7] Contents")
	s.Press("F1")
	s.WaitTitle("Keys: Contents")
	s.Press("Escape")
	s.WaitTitle("[3/7] Contents")
	s.Quit()
}

// t does nothing while the help of the reader is open, and nothing at the
// question whether to remove a book: it opens no table, and at the question
// it is not typed into the filter of the library behind it.
//
// Goes red if t opens the table behind the help (it is there once the help
// is closed), or if it changes the filter at the question.
func TestContentsKeyWhereOthersHaveTheKeys(t *testing.T) {
	t.Run("the help", func(t *testing.T) {
		dir := t.TempDir()
		s := Start(t, Options{Dir: dir}, contentsBook(t, dir, "nested.fb2", contentsSections(t)))
		s.WaitFor("Part One")
		s.Press("F1")
		s.WaitTitle("Keys: Reader")
		s.Press("t", "Escape")
		screen := s.WaitGone("Keys: Reader")
		if title := titleOf(screen); strings.Contains(title, "Contents") {
			t.Errorf("t with the help open opened the table: the title is %q", title)
		}
		s.Quit()
	})

	t.Run("the question", func(t *testing.T) {
		_, s := startStandardLibrary(t, Options{})
		libraryAskRemove(s, 2, "Villette")
		s.Press("t", "Escape")
		s.WaitGone("Remove book")
		s.WaitLibraryFilter("", libraryStandardOrder)
		if title := titleOf(s.Screen()); strings.Contains(title, "Contents") {
			t.Errorf("t at the question opened the table: the title is %q", title)
		}
	})
}

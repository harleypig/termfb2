//go:build terminal

package termtest

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/harleypig/termfb2/internal/tui"
)

// The size and the place of the "Remove book" confirmation. Issue #83: it
// got them once, when the program started. In the smallest terminal it lay
// over the title of the library with its question cut off, in every terminal
// the question was broken in the middle of a word, and after a resize it was
// where it had been before.
//
// Now it is laid out when it is shown, and again when the terminal is
// resized while it is open: in the middle of the screen, with the question
// broken between words and a title that is too long shortened in its middle.
// What the keys do in it is in library_delete_test.go.

// confirmView is the confirmation as it is on the screen.
type confirmView struct {
	// Col and Row are the top left corner of the window on the screen, from
	// 0; Width and Height are its size with the frame.
	Col, Row, Width, Height int
	// Inside holds the lines inside the frame, as wide as the window is
	// inside.
	Inside []string
	// Buttons is the line of Inside that has the names of the buttons.
	Buttons int
	// Question holds the lines of the question, without the spaces around
	// them.
	Question []string
}

// parseConfirmation reads the confirmation from a screen. ok is false if it
// is not on the screen with all of its frame, or if its two buttons are not
// in one row: a button that is pressed is drawn one row lower for a moment.
func parseConfirmation(screen []string) (view confirmView, ok bool) {
	for row, line := range screen {
		at := strings.Index(line, "╔Remove book")
		if at < 0 {
			continue
		}
		// the close button takes the place of the right corner
		button := strings.Index(line[at:], "[■]")
		if button < 0 {
			return view, false
		}
		left := utf8.RuneCountInString(line[:at])
		right := left + utf8.RuneCountInString(line[at:at+button]) + 2

		view = confirmView{Col: left, Row: row, Width: right - left + 1, Buttons: -1}
		for _, below := range screen[row+1:] {
			cells := []rune(below)
			if len(cells) <= right {
				return view, false
			}
			inside := string(cells[left+1 : right])
			if cells[left] == '╚' {
				if cells[right] != '╝' || inside != strings.Repeat("═", right-left-1) {
					return view, false
				}
				view.Height = len(view.Inside) + 2
				return view, view.Buttons >= 0
			}
			if cells[left] != '║' || cells[right] != '║' {
				return view, false
			}

			remove := strings.Index(inside, " Remove ")
			switch {
			case view.Buttons >= 0:
			case remove >= 0 && strings.Contains(inside[remove:], " Cancel "):
				view.Buttons = len(view.Inside)
			case strings.TrimSpace(inside) != "":
				view.Question = append(view.Question, strings.TrimSpace(inside))
			}
			view.Inside = append(view.Inside, inside)
		}
	}
	return view, false
}

var confirmColourTag = regexp.MustCompile(`<c:[^>]*>`)

// confirmationProblem tells what is wrong with the confirmation for the book
// with this title on the screen of a terminal of cols x rows cells, or
// returns "" if it is as it should be:
//
//   - the whole window is on the screen, in the middle of it, with a free
//     cell at every edge, over a library that fills the terminal;
//   - inside the frame there are an empty row, the question with an empty
//     column at each side, another empty row, and the two buttons at the
//     right, with nothing cut off;
//   - the window is where tui.RemoveBookConfirm puts it for this terminal,
//     and the question has the lines it has there.
func confirmationProblem(screen []string, cols, rows int, title string) string {
	if len(screen) != rows {
		return fmt.Sprintf("the screen has %d lines, want %d", len(screen), rows)
	}
	if w := cellWidth(screen[0]); w != cols || !strings.Contains(screen[0], "Book list [") {
		return fmt.Sprintf("the first line is not the title bar of a library of %d columns: %q", cols, screen[0])
	}
	view, ok := parseConfirmation(screen)
	if !ok {
		return "there is no complete confirmation with its buttons on the screen"
	}

	left, right := view.Col, cols-view.Col-view.Width
	top, bottom := view.Row, rows-view.Row-view.Height
	if left < 1 || right < left || right > left+1 || top < 1 || bottom < top || bottom > top+1 {
		return fmt.Sprintf("the window of %dx%d at %d,%d is not in the middle of the screen with a free cell at every edge",
			view.Width, view.Height, view.Col, view.Row)
	}

	// an empty row, the question, an empty row, the three rows of the
	// buttons with their names in the middle one, and the row they use
	// while they are pressed
	lines := len(view.Question)
	if len(view.Inside) != lines+6 || view.Buttons != lines+3 {
		return fmt.Sprintf("the window has %d rows inside with the buttons in row %d, want %d rows and the buttons in row %d for a question of %d lines",
			len(view.Inside), view.Buttons, lines+6, lines+3, lines)
	}
	blank := strings.Repeat(" ", view.Width-2)
	for i, inside := range view.Inside {
		switch {
		case i >= 1 && i <= lines:
			text := view.Question[i-1]
			if want := " " + text + strings.Repeat(" ", view.Width-3-utf8.RuneCountInString(text)); len(text) > view.Width-4 || inside != want {
				return fmt.Sprintf("row %d is %q, want a line of the question with an empty column at each side", i, inside)
			}
		case i == view.Buttons:
			if want := blank[:len(blank)-18] + " Remove   Cancel  "; inside != want {
				return fmt.Sprintf("the row of the buttons is %q, want %q", inside, want)
			}
		default:
			if inside != blank {
				return fmt.Sprintf("row %d is %q, want it empty", i, inside)
			}
		}
	}

	want := tui.RemoveBookConfirm(title, cols, rows)
	if view.Col != want.X || view.Row != want.Y || view.Width != want.Width || view.Height != want.Height {
		return fmt.Sprintf("the window is %dx%d at %d,%d, want %dx%d at %d,%d", view.Width, view.Height, view.Col, view.Row,
			want.Width, want.Height, want.X, want.Y)
	}
	var wantLines []string
	for _, line := range want.Lines {
		wantLines = append(wantLines, confirmColourTag.ReplaceAllString(line, ""))
	}
	if !slices.Equal(view.Question, wantLines) {
		return fmt.Sprintf("the question is\n%s\nwant\n%s", strings.Join(view.Question, "\n"), strings.Join(wantLines, "\n"))
	}
	return ""
}

// waitConfirmation waits until the confirmation for the book with this title
// is on the screen as it should be in a terminal of cols x rows cells (see
// confirmationProblem), and returns it.
func (s *Session) waitConfirmation(cols, rows int, title string) confirmView {
	s.t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for {
		screen := s.Screen()
		problem := confirmationProblem(screen, cols, rows, title)
		if problem == "" {
			view, _ := parseConfirmation(screen)
			return view
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("the confirmation at %dx%d: %s\nscreen:\n%s", cols, rows, problem, strings.Join(screen, "\n"))
		}
		time.Sleep(pollInterval)
	}
}

// removeQuestion is the whole question of the confirmation, in one line.
func removeQuestion(title string) string {
	return "Information about book '" + title + "' will be removed from the library. Continue?"
}

// startLibraryAt starts the program on Foundation of a library in a terminal
// of cols x rows cells, opens the library and moves to its second row: the
// book of Charlotte Bronte, zzz.fb2. In a small terminal the table shows
// little of its books; the bottom line tells where the selection is.
func startLibraryAt(t *testing.T, cols, rows int, books ...libBook) (*library, *Session) {
	t.Helper()
	lib := newLibrary(t, books...)
	s := lib.Start("found.fb2", Options{Cols: cols, Rows: rows})
	needsLibrary(t)
	s.Press("F2")
	s.waitFrame("Book list []", cols, rows)
	s.Press("Down")
	s.WaitLibraryStatus("Bronte, Charlotte")
	return lib, s
}

// At every size the program can be used at, the smallest one first: the
// confirmation is on the screen with all of it, the question is whole and
// no word of it is broken, and both buttons are there and do what they say.
func TestLibraryConfirmationAtUsableSizes(t *testing.T) {
	for _, size := range usableSizes {
		t.Run(fmt.Sprintf("%dx%d", size.cols, size.rows), func(t *testing.T) {
			lib, s := startLibraryAt(t, size.cols, size.rows, libraryStandardBooks()...)

			libraryPressDelete(s)
			view := s.waitConfirmation(size.cols, size.rows, "Villette")
			// the words of the question, each of them whole
			if got := strings.Join(view.Question, " "); got != removeQuestion("Villette") {
				t.Errorf("the question is\n%s\nwant the words of %q", strings.Join(view.Question, "\n"), removeQuestion("Villette"))
			}
			// the library is behind it, and its title is not covered
			if screen := s.Screen(); !strings.HasPrefix(screen[0], "┌Book list []") {
				t.Errorf("the title of the library is not on the screen:\n%s", strings.Join(screen, "\n"))
			}

			// Cancel, the default
			s.Press("Space")
			s.WaitGone("Remove book")
			s.WaitLibraryStatus("Bronte, Charlotte")
			if got := lib.RecordFiles(); got != libraryStandardFiles {
				t.Errorf("records after Cancel = %q, want %q", got, libraryStandardFiles)
			}

			// Remove: the book below moves up into the selected row
			libraryPressDelete(s)
			s.waitConfirmation(size.cols, size.rows, "Villette")
			s.Press("Tab", "Space")
			s.WaitGone("Remove book")
			s.WaitLibraryStatus("Dickens, Charles")
			if got := lib.RecordFiles(); got != "anna.fb2 bleak.fb2 found.fb2 peace.fb2" {
				t.Errorf("records after Remove = %q, want all but zzz.fb2", got)
			}
			s.waitFrame("Book list []", size.cols, size.rows)

			s.Press("Escape")
			s.WaitTitle("[32/63]")
			s.LibraryQuit()
		})
	}
}

// A title of 200 characters, in words and as one word. Where there is room
// it is shown whole, the long word cut at the end of the lines; in the
// smallest terminal its middle is left out. The question always fits, and
// the book can be removed.
func TestLibraryConfirmationLongTitle(t *testing.T) {
	titles := []struct{ name, title string }{
		{"words", strings.Repeat("The Extraordinarily Long Title of a Book. ", 5)[:200]},
		{"one word", strings.Repeat("Pneumonoultramicroscopicsilicovolcanoconiosis", 5)[:200]},
	}
	for _, tt := range titles {
		for _, size := range usableSizes {
			t.Run(fmt.Sprintf("%s/%dx%d", tt.name, size.cols, size.rows), func(t *testing.T) {
				name, title := tt.name, tt.title
				books := libraryStandardBooks()
				books[3].Title = title
				lib, s := startLibraryAt(t, size.cols, size.rows, books...)

				libraryPressDelete(s)
				view := s.waitConfirmation(size.cols, size.rows, title)

				// a cut word has a line break in it: compare without spaces
				got := strings.Join(strings.Fields(strings.Join(view.Question, " ")), "")
				whole := strings.Join(strings.Fields(removeQuestion(title)), "")
				if size.cols >= 40 {
					if got != whole {
						t.Errorf("the question is\n%s\nwant the whole title", strings.Join(view.Question, "\n"))
					}
				} else {
					// it begins and ends as the title does
					start, end := title[:10], strings.TrimSpace(title[len(title)-10:])
					start, end = strings.Join(strings.Fields(start), ""), strings.Join(strings.Fields(end), "")
					if got == whole || !strings.Contains(got, "...") ||
						!strings.Contains(got, "'"+start) || !strings.Contains(got, end+"'") {
						t.Errorf("the question is\n%s\nwant the title shortened in the middle, from %q to %q",
							strings.Join(view.Question, "\n"), start, end)
					}
				}
				if name == "words" {
					// every word on the screen is a word of the title or of
					// the question, but the two around the three dots
					known := strings.Fields(removeQuestion(title))
					for _, word := range strings.Fields(strings.Join(view.Question, " ")) {
						if !slices.Contains(known, word) && !strings.Contains(word, "...") &&
							!slices.ContainsFunc(known, func(k string) bool { return strings.HasSuffix(k, word) }) {
							t.Errorf("%q is not a word of the question:\n%s", word, strings.Join(view.Question, "\n"))
						}
					}
				}

				s.Press("Tab", "Space")
				s.WaitGone("Remove book")
				s.WaitLibraryStatus("Dickens, Charles")
				if got := lib.RecordFiles(); got != "anna.fb2 bleak.fb2 found.fb2 peace.fb2" {
					t.Errorf("records after Remove = %q, want all but zzz.fb2", got)
				}
				s.Press("Escape")
				s.WaitTitle("[32/63]")
				s.LibraryQuit()
			})
		}
	}
}

// A confirmation that is open follows the terminal: after every resize it is
// in the middle of the new screen, laid out for the new size, and the button
// that had the focus still has it.
func TestLibraryConfirmationFollowsAResize(t *testing.T) {
	lib, s := startLibraryAt(t, 80, 24, libraryStandardBooks()...)
	libraryPressDelete(s)
	s.waitConfirmation(80, 24, "Villette")

	for _, size := range []struct{ cols, rows int }{{40, 20}, {minCols, minRows}, {120, 30}, {80, 24}} {
		s.Resize(size.cols, size.rows)
		view := s.waitConfirmation(size.cols, size.rows, "Villette")
		if got := strings.Join(view.Question, " "); got != removeQuestion("Villette") {
			t.Errorf("%dx%d: the question is\n%s\nwant the words of %q", size.cols, size.rows,
				strings.Join(view.Question, "\n"), removeQuestion("Villette"))
		}
		// Cancel still has the focus
		if colours := s.Colours(); !libraryButtonsAtRest.MatchString(colours) {
			t.Errorf("%dx%d: Cancel is not shown as the button with the focus:\n%q", size.cols, size.rows, colours)
		}
	}

	// Too small for the program and large again, at another size than
	// before: the notice, and then the confirmation for the new size.
	s.Resize(minCols-1, minRows-1)
	s.waitTooSmall(minCols-1, minRows-1)
	s.Resize(60, 20)
	s.waitConfirmation(60, 20, "Villette")

	// The focus goes with it: Remove gets it, the terminal is resized, and
	// Enter presses Remove.
	s.Press("Tab")
	s.Resize(40, 20)
	s.waitConfirmation(40, 20, "Villette")
	if got := lib.RecordFiles(); got != libraryStandardFiles {
		t.Errorf("records before the answer = %q, want %q", got, libraryStandardFiles)
	}
	s.Press("Enter")
	s.WaitGone("Remove book")
	s.WaitLibraryStatus("Dickens, Charles")
	if got := lib.RecordFiles(); got != "anna.fb2 bleak.fb2 found.fb2 peace.fb2" {
		t.Errorf("records after Remove = %q, want all but zzz.fb2", got)
	}
	s.waitFrame("Book list []", 40, 20)

	s.Press("Escape")
	s.WaitTitle("[32/63]")
	s.LibraryQuit()
}

// A terminal that is resized while the confirmation is closed: the next
// confirmation is made for the size the terminal has then, not for the one
// it had when the program started or when the confirmation was shown last.
func TestLibraryConfirmationAfterAResize(t *testing.T) {
	lib, s := startLibraryAt(t, 80, 24, libraryStandardBooks()...)

	for _, size := range []struct{ cols, rows int }{{minCols, minRows}, {100, 30}, {40, 20}} {
		s.Resize(size.cols, size.rows)
		s.waitFrame("Book list []", size.cols, size.rows)

		libraryPressDelete(s)
		view := s.waitConfirmation(size.cols, size.rows, "Villette")
		if got := strings.Join(view.Question, " "); got != removeQuestion("Villette") {
			t.Errorf("%dx%d: the question is\n%s\nwant the words of %q", size.cols, size.rows,
				strings.Join(view.Question, "\n"), removeQuestion("Villette"))
		}
		s.Press("Escape")
		s.WaitGone("Remove book")
		s.waitFrame("Book list []", size.cols, size.rows)
	}

	if got := lib.RecordFiles(); got != libraryStandardFiles {
		t.Errorf("records = %q, want %q", got, libraryStandardFiles)
	}
	s.Press("Escape")
	s.WaitTitle("[32/63]")
	s.LibraryQuit()
}

// A click outside the confirmation does not close it and answers nothing:
// the question stays until it is answered.
func TestLibraryConfirmationClickOutside(t *testing.T) {
	lib, s := startLibraryAt(t, 80, 24, libraryStandardBooks()...)
	libraryPressDelete(s)
	view := s.waitConfirmation(80, 24, "Villette")
	before := s.Screen()

	places := []struct {
		name     string
		col, row int // from 1, as the terminal reports the mouse
	}{
		{"the table of the library", 3, 4},
		{"the bottom line of the library", 40, 23},
		{"left of the confirmation", view.Col, view.Row + 3},
		{"under the confirmation", view.Col + 10, view.Row + view.Height + 1},
	}
	for _, place := range places {
		t.Logf("a click on %s", place.name)
		readerMouse(s, 0, place.col, place.row)
		s.LibraryUnchanged(before)
		if got := lib.RecordFiles(); got != libraryStandardFiles {
			t.Fatalf("records after a click on %s = %q, want %q", place.name, got, libraryStandardFiles)
		}
	}

	// it still takes its keys, and the library after it
	s.Press("Escape")
	s.WaitGone("Remove book")
	s.WaitLibraryStatus("Bronte, Charlotte")
	s.Press("Right")
	s.WaitLibraryStatus("Villette")
	if got := lib.RecordFiles(); got != libraryStandardFiles {
		t.Errorf("records = %q, want %q", got, libraryStandardFiles)
	}
	s.Press("Escape")
	s.WaitTitle(libraryFoundationTitle)
	s.LibraryQuit()
}

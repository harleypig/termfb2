package tui

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/harleypig/termreader/internal/app"
	"github.com/harleypig/termreader/internal/common"
	"github.com/harleypig/termreader/internal/confirm"
	"github.com/harleypig/termreader/internal/fb2text"
)

// askAbout opens the standard library in a terminal of this size and asks
// about its second book, Villette, which is not the open one.
func askAbout(t *testing.T, cols, rows int) *shown {
	t.Helper()
	o := standardLibrary()
	o.cols, o.rows = cols, rows
	s := openLibrary(t, o)
	s.press("Down", "DC")
	if !s.display.asking {
		t.Fatalf("Delete did not ask; the line under the table is %q", s.status())
	}
	return s
}

// find returns the column and the row of the terminal, counted from 1, where
// a text begins that is on the screen once. The screens of these tests have
// no characters of two cells before it.
func (s *shown) find(text string) (col, row int) {
	s.t.Helper()
	for y, line := range s.screen() {
		if before, _, found := strings.Cut(line, text); found {
			if col != 0 {
				s.t.Fatalf("%q is on the screen more than once", text)
			}
			col, row = len([]rune(before))+1, y+1
		}
	}
	if col == 0 {
		s.t.Fatalf("%q is not on the screen:\n%s", text, strings.Join(s.screen(), "\n"))
	}
	return col, row
}

// mouse sends what a terminal reports for the left mouse button going down,
// or up, in a cell.
func (s *shown) mouse(down bool, col, row int) {
	s.t.Helper()
	input := mouseUp(0, col, row)
	if down {
		input = mouseDown(0, col, row)
	}
	if quits(s.send(typed(s.t, input)...)) {
		s.t.Fatal("the mouse ended the program")
	}
}

// wantChosen fails the test unless the question is asked and the button
// with this name is the chosen one: its face, three rows of eight cells, is
// in reverse video. Nothing else on the screen is, but for the selected cell
// of the library in a terminal that is large enough to show it beside the
// question.
func (s *shown) wantChosen(name string) {
	s.t.Helper()
	if !s.display.asking {
		s.t.Errorf("the question is not asked")
		return
	}
	rows, texts := s.reversed()
	if len(rows) == 4 && rows[0] < s.display.questionLayout().Y {
		rows, texts = rows[1:], texts[1:]
	}
	if len(rows) != 3 || texts[0] != "" || texts[1] != name || texts[2] != "" || rows[1] != rows[0]+1 || rows[2] != rows[0]+2 {
		s.t.Errorf("in reverse video: %q in the rows %v, want the three rows of the button %s", texts, rows, name)
	}
}

// buttons returns where the names of the two buttons of the question begin
// on the screen: the columns, and the row of both.
func (s *shown) buttons() (remove, cancel, row int) {
	s.t.Helper()
	remove, row = s.find("Remove   Cancel")
	return remove, remove + len("Remove   "), row
}

// records returns the names of the files the library keeps its books in.
func (s *shown) records() []string {
	s.t.Helper()
	entries, err := os.ReadDir(filepath.Join(filepath.Dir(s.path), "conf", "book.db", "books"))
	if err != nil {
		s.t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

// The whole screen with the question in a terminal of 60x17: the library
// behind it has the frame of a window that is not on top, the question is in
// the middle with the close button at the end of its title, the title of the
// book stands out, and Cancel is the chosen button.
func TestQuestionScreen(t *testing.T) {
	s := askAbout(t, 60, 17)

	want := []string{
		"┌Book list []──────────────────────────────────────────────┐",
		"│#│Author          │Title                    │ Done│Sequenc│",
		"│─┼────────────────┼─────────────────────────┼─────┼───────│",
		"│╔Remove book═══════════════════════════════════════════[■]│",
		"│║                                                        ║│",
		"│║ Information about book 'Villette' will be removed from ║│",
		"│║ the library. Continue?                                 ║│",
		"│║                                                        ║│",
		"│║                                                        ║│",
		"│║                                       Remove   Cancel  ║│",
		"│║                                                        ║│",
		"│║                                                        ║│",
		"│╚════════════════════════════════════════════════════════╝│",
		"│                                                          │",
		"│◄■░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░►│",
		"│Bronte, Charlotte                                         │",
		"└F1 help  Esc cancel───────────────────────────────────────┘",
	}
	if got := s.screen(); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the screen is\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	s.checkLaidOutFrame()
	s.wantChosen("Cancel")

	content := s.display.View().Content
	for _, part := range []string{
		" book \x1b[1;32m'Villette'\x1b[m will ",
		"║│\n│║                                       Remove  \x1b[7m Cancel \x1b[m ║│\n│║",
		"  \x1b[7m        \x1b[m ║│\n",
	} {
		if !strings.Contains(content, part) {
			t.Errorf("the screen has no %q: %q", part, content)
		}
	}
	// the title, and three rows of a button
	if got := strings.Count(content, "\x1b"); got != 8 {
		t.Errorf("the screen has %d escape sequences, want the 8 of the title of the book and of the chosen button: %q", got, content)
	}
}

// At the sizes the terminal tests ask at, and at a large one, the window is
// where the layout says, and its rows have the lines of the layout. The
// smallest terminal the program runs in has room for the question.
func TestQuestionFollowsTheLayout(t *testing.T) {
	for _, size := range [][2]int{{27, 17}, {40, 20}, {80, 24}, {200, 60}} {
		s := askAbout(t, size[0], size[1])
		layout := confirm.RemoveBook("Villette", size[0], size[1])
		screen := s.screen()

		top := []rune(screen[layout.Y])[layout.X : layout.X+layout.Width]
		if got, want := string(top), frameTopLeft+questionTitle; !strings.HasPrefix(got, want) || !strings.HasSuffix(got, closeButton) {
			t.Errorf("%dx%d: the title bar of the question is %q", size[0], size[1], got)
		}
		bottom := []rune(screen[layout.Y+layout.Height-1])[layout.X : layout.X+layout.Width]
		if got, want := string(bottom), frameBottomLeft+strings.Repeat(frameHorizontal, layout.Width-2)+frameBottomRight; got != want {
			t.Errorf("%dx%d: the last row of the question is %q", size[0], size[1], got)
		}
		for i, line := range layout.Lines {
			row := []rune(screen[layout.Y+2+i])[layout.X : layout.X+layout.Width]
			want := frameVertical + " " + confirm.LineText(line)
			if got := strings.TrimRight(string(row[:len(row)-1]), " "); got != want || string(row[len(row)-1:]) != frameVertical {
				t.Errorf("%dx%d: row %d of the question is %q, want %q and the frame", size[0], size[1], i, string(row), want)
			}
		}
		s.checkFrame(size[0], size[1])
		s.checkLaidOutFrame()
		s.wantChosen("Cancel")
	}
}

// A title that does not fit into a line goes on in the next ones, and all of
// it stands out. Text in it that is not written for a terminal is shown as
// it is.
func TestQuestionWithALongTitle(t *testing.T) {
	ask := func(title string) *shown {
		o := bookOptions{
			cols: 40, rows: 20, paragraphs: []string{"One."},
			records: []common.BookRecord{{FilePath: "gone.fb2", FirstName: "Laurence", LastName: "Sterne", Title: title}},
		}
		s := openLibrary(t, o)
		s.press("Down", "DC")
		if !s.display.asking {
			t.Fatalf("Delete did not ask; the line under the table is %q", s.status())
		}
		s.checkFrame(40, 20)
		s.checkLaidOutFrame()
		return s
	}

	// The layout counts cells (issue #49): a line with characters of two
	// cells, or with combining marks, is shown whole, and the frame of the
	// window is right after it, where the layout puts it.
	for _, title := range []string{
		"The Life and Opinions of Tristram Shandy, Gentleman, in 宽字符宽字符宽字符宽字符 Volumes",
		strings.Repeat("宽字符", 12),
		"Cafe\u0301 nai\u0308ve o\u0302 and Cafe\u0301 nai\u0308ve o\u0302 again",
	} {
		s := ask(title)
		layout := confirm.RemoveBook(title, 40, 20)
		buf := s.laidOut()
		for i, line := range layout.Lines {
			y := layout.Y + 2 + i
			var row strings.Builder
			for x := layout.X + 2; x < layout.X+layout.Width-2; x++ {
				if cell := buf.CellAt(x, y); cell != nil {
					row.WriteString(cell.Content)
				}
			}
			if got, want := strings.TrimRight(row.String(), " "), confirm.LineText(line); got != want {
				t.Errorf("%q: row %d of the question is %q, want %q", title, i, got, want)
			}
			if cell := buf.CellAt(layout.X+layout.Width-1, y); cell == nil || cell.Content != frameVertical {
				t.Errorf("%q: row %d of the question does not end with the frame at cell %d", title, i, layout.X+layout.Width-1)
			}
		}
	}

	s := ask("The <c:red>Life\u009b2J and Opinions of Tristram Shandy, Gentleman, in Nine Volumes")

	var bold strings.Builder
	content := s.display.View().Content
	for _, part := range strings.Split(content, "\x1b[1;32m")[1:] {
		text, _, _ := strings.Cut(part, "\x1b[m")
		bold.WriteString(text + " ")
	}
	if got, want := strings.TrimSpace(bold.String()), "'The <c:red>Life 2J and Opinions of Tristram Shandy, Gentleman, in Nine Volumes'"; got != want {
		t.Errorf("what stands out is %q, want %q", got, want)
	}
	if strings.ContainsRune(content, '\u009b') {
		t.Errorf("the screen has the control character of the title")
	}
}

// Tab and the arrows up and down go from one button to the other. No other
// key does anything while the question is asked: not the keys of the
// library, and not F2.
func TestQuestionKeys(t *testing.T) {
	s := askAbout(t, 80, 24)

	// Left and Right as well, as the buttons are side by side (#112)
	for i, key := range []string{"Tab", "Tab", "BTab", "BTab", "Down", "Down", "Up", "Up", "Left", "Left", "Right", "Right"} {
		s.press(key)
		want := "Remove"
		if i%2 == 1 {
			want = "Cancel"
		}
		s.wantChosen(want)
	}

	for _, chosen := range []string{"Cancel", "Remove"} {
		before := s.display
		for _, key := range []string{
			"Home", "End", "PageUp", "PageDown", "DC", "IC", "BSpace",
			"F2", "F3", "F4", "x", "y", "n", "r", "c", "q", "j", "k", "C-u", "C-h", "C-w", "C-c", "C-s", "C-p",
		} {
			s.press(key)
			if !reflect.DeepEqual(s.display, before) {
				t.Errorf("with %s chosen, %s changed the question", chosen, key)
				s.display = before
			}
		}
		s.wantChosen(chosen)
		s.press("Tab")
	}
}

// Cancel, in each of the ways there are: the list, the selected book, the
// records of the library and the filter are what they were.
func TestQuestionCancel(t *testing.T) {
	for name, cancel := range map[string]func(s *shown){
		"Space on Cancel":          func(s *shown) { s.press("Space") },
		"Enter on Cancel":          func(s *shown) { s.press("Enter") },
		"Escape":                   func(s *shown) { s.press("Escape") },
		"Escape with Remove":       func(s *shown) { s.press("Tab", "Escape") },
		"Tab twice, Space":         func(s *shown) { s.press("Tab", "Tab", "Space") },
		"a click on Cancel":        func(s *shown) { _, col, row := s.buttons(); s.click(0, col, row) },
		"a click above its name":   func(s *shown) { _, col, row := s.buttons(); s.click(0, col+6, row-1) },
		"a click on the close box": func(s *shown) { col, row := s.find(closeButton); s.click(0, col+1, row) },
		"the close box with Remove": func(s *shown) {
			s.press("Tab")
			col, row := s.find(closeButton)
			s.click(0, col+1, row)
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := askAbout(t, 80, 24)
			records := s.records()
			cancel(s)
			if s.display.asking {
				t.Fatal("the question is still asked")
			}
			if got := s.titles(); got != standardOrder {
				t.Errorf("the list is %q", got)
			}
			if got := s.records(); !reflect.DeepEqual(got, records) {
				t.Errorf("the records of the library are %q, were %q", got, records)
			}
			s.wantSelected("2", "Bronte, Charlott", "Bronte, Charlotte")
			if got := s.screen()[0]; !strings.HasPrefix(got, frameTopLeft+"Book list []") {
				t.Errorf("the library is not the window on top again: %q", got)
			}

			// the next question starts with Cancel again
			s.press("DC")
			s.wantChosen("Cancel")
		})
	}
}

// Remove, in each of the ways there are: the book is gone from the list and
// from the records of the library, and the row it was in is still the
// selected one, with the next book in it.
func TestQuestionRemove(t *testing.T) {
	for name, remove := range map[string]func(s *shown){
		"Tab, Space":        func(s *shown) { s.press("Tab", "Space") },
		"Tab, Enter":        func(s *shown) { s.press("Tab", "Enter") },
		"Down, Enter":       func(s *shown) { s.press("Down", "Enter") },
		"Up, Space":         func(s *shown) { s.press("Up", "Space") },
		"a click on Remove": func(s *shown) { col, _, row := s.buttons(); s.click(0, col, row) },
		"a click in the corner of Remove": func(s *shown) {
			col, _, row := s.buttons()
			s.click(0, col-1, row+1)
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := askAbout(t, 80, 24)
			remove(s)
			if s.display.asking {
				t.Fatal("the question is still asked")
			}
			if got, want := s.titles(), "Foundation, Bleak House, Anna Karenina, War and Peace"; got != want {
				t.Errorf("the list is %q, want %q", got, want)
			}
			if got := s.records(); len(got) != 4 || strings.Contains(strings.Join(got, " "), "000000000004") {
				t.Errorf("the records of the library are %q, want the four without the fourth", got)
			}
			s.wantSelected("2", "Dickens, Charles", "Dickens, Charles")
		})
	}
}

// The last book of the list is removed: the selection goes to the one that
// is the last now. A filter stays, and when its last book is removed the
// list is empty.
func TestQuestionRemoveTheLastRow(t *testing.T) {
	s := openLibrary(t, standardLibrary())
	s.typeText("tolstoy")
	s.press("Down", "Right", "DC")
	if !s.display.asking || s.display.session.AskedTitle() != "War and Peace" {
		t.Fatalf("asking: %v, about %q", s.display.asking, s.display.session.AskedTitle())
	}
	s.press("Tab", "Enter")
	if got := s.titles(); got != "Anna Karenina" || s.title() != "Book list [tolstoy]" {
		t.Errorf("the list is %q under the title %q", got, s.title())
	}
	s.wantSelected("1", "Anna Karenina", "Anna Karenina")

	s.press("DC", "Tab", "Enter")
	if got := s.titles(); got != "" || s.display.asking {
		t.Errorf("the list is %q", got)
	}
	if rows, _ := s.reversed(); len(rows) != 0 || s.status() != "" {
		t.Errorf("an empty list has a selected cell, or the line %q under it", s.status())
	}
	s.press("C-u")
	if got, want := s.titles(), "Foundation, Villette, Bleak House"; got != want {
		t.Errorf("without the filter the list is %q, want %q", got, want)
	}
}

// A book that cannot be removed stays in the list, and the line under the
// table says why.
func TestQuestionRemoveThatFails(t *testing.T) {
	s := openLibrary(t, standardLibrary())
	// Villette is the fourth record; a directory that is not empty is in
	// the place of its file
	record := filepath.Join(filepath.Dir(s.path), "conf", "book.db", "books", "00000000-0000-4000-8000-000000000004.json")
	if err := os.Remove(record); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(record, "in the way"), 0o755); err != nil {
		t.Fatal(err)
	}

	s.press("Down", "DC", "Tab", "Space")
	if s.display.asking {
		t.Fatal("the question is still asked")
	}
	if got := s.titles(); got != standardOrder {
		t.Errorf("the list is %q", got)
	}
	status := s.status()
	if !strings.HasPrefix(status, "cannot remove 'Villette' from the library: ") {
		t.Errorf("the line under the table is %q, want the reason", status)
	}
	s.wantSelected("2", "Bronte, Charlott", status)
}

// A book that cannot be removed stays selected also when the rows move as
// it fails: the look at the book files ends after the list was drawn, and
// finds that the file of a book read to its end has changed since, which
// takes it below 100% in a list sorted by Done (#160 - a failed removal
// keeps its book selected).
func TestQuestionRemoveThatFailsAfterTheRowsMoved(t *testing.T) {
	release, restore := app.DelayFileChecks()
	t.Cleanup(restore)
	o := standardLibrary()
	o.records = []common.BookRecord{
		{FilePath: "zzz.fb2", FirstName: "Charlotte", LastName: "Bronte", Title: "Villette", LineLast: 62},
		{FilePath: "emma.fb2", FirstName: "Jane", LastName: "Austen", Title: "Emma", LineLast: 62},
		{FilePath: "book.fb2", FirstName: "Isaac", LastName: "Asimov", Title: "Foundation", LineLast: 31},
	}
	o.others = nil
	s := openLibrary(t, o)

	s.press("Right", "Right", "F4", "F4")
	if got, want := s.titles(), "Villette, Emma, Foundation"; got != want {
		t.Fatalf("sorted by Done the list is %q, want %q", got, want)
	}
	// Emma is the second record; a directory that is not empty is in the
	// place of its file
	record := filepath.Join(filepath.Dir(s.path), "conf", "book.db", "books", "00000000-0000-4000-8000-000000000002.json")
	if err := os.Remove(record); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(record, "in the way"), 0o755); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(s.file("zzz.fb2"), later, later); err != nil {
		t.Fatal(err)
	}

	s.press("Down", "DC")
	if !s.display.asking || s.display.session.AskedTitle() != "Emma" {
		t.Fatalf("asking: %v, about %q", s.display.asking, s.display.session.AskedTitle())
	}
	release()
	s.press("Tab", "Space")

	if got, want := s.titles(), "Emma, Villette, Foundation"; got != want {
		t.Errorf("after the look at the files the list is %q, want %q", got, want)
	}
	status := s.status()
	if !strings.HasPrefix(status, "cannot remove 'Emma' from the library: ") {
		t.Errorf("the line under the table is %q, want the reason", status)
	}
	s.wantSelected("1", "100%", status)
}

// A mouse button that goes down on a button of the question chooses it, and
// presses it only when it is let go there. Clicks anywhere else do nothing:
// not on the library behind the question, not in the window, and not on the
// brackets of the close button.
func TestQuestionMouse(t *testing.T) {
	s := askAbout(t, 80, 24)
	removeCol, cancelCol, removeRow := s.buttons()
	cancelRow := removeRow
	closeCol, closeRow := s.find(closeButton)
	questionCol, questionRow := s.find("Information")

	before := s.display
	for name, at := range map[string][2]int{
		"the table of the library":            {30, 4},
		"a name of a column":                  {30, 2},
		"the scroll bar of the library":       {79, 21},
		"the line under the table":            {5, 23},
		"the frame of the library":            {1, 1},
		"the question":                        {questionCol, questionRow},
		"the title of the question":           {closeCol - 20, closeRow},
		"the bracket before the close box":    {closeCol, closeRow},
		"the bracket after the close box":     {closeCol + 2, closeRow},
		"between the buttons":                 {cancelCol - 2, cancelRow},
		"left of Remove":                      {removeCol - 2, removeRow},
		"the row above the buttons":           {cancelCol, cancelRow - 2},
		"the row under the buttons":           {cancelCol, cancelRow + 2},
		"the column after the face of Cancel": {cancelCol + 7, cancelRow},
	} {
		s.click(0, at[0], at[1])
		if !reflect.DeepEqual(s.display, before) {
			t.Errorf("a click on %s changed the question", name)
			s.display = before
		}
	}
	// the other buttons and the wheel, on a button of the question
	for _, button := range []int{1, 2, 64, 65} {
		s.click(button, removeCol, removeRow)
		if !reflect.DeepEqual(s.display, before) {
			t.Errorf("mouse button %d changed the question", button)
			s.display = before
		}
	}

	// down on Remove: chosen, and not pressed
	s.mouse(true, removeCol, removeRow)
	s.wantChosen("Remove")
	// let go beside it: still not pressed
	s.mouse(false, removeCol, removeRow+5)
	s.wantChosen("Remove")
	// let go on it without having gone down on it: nothing
	s.mouse(false, removeCol, removeRow)
	s.wantChosen("Remove")
	// down on Cancel and up on Remove: Cancel is chosen, nothing is pressed
	s.mouse(true, cancelCol, cancelRow)
	s.mouse(false, removeCol, removeRow)
	s.wantChosen("Cancel")
	if got := s.records(); len(got) != 5 {
		t.Fatalf("the records of the library are %q, want all five", got)
	}

	// down and up on Remove
	s.mouse(true, removeCol+5, removeRow)
	s.mouse(false, removeCol, removeRow-1)
	if s.display.asking || s.titles() != "Foundation, Bleak House, Anna Karenina, War and Peace" {
		t.Errorf("asking: %v; the list is %q", s.display.asking, s.titles())
	}

	// A button that was held when the question closed is not held in the
	// next one.
	s.press("DC")
	s.mouse(true, removeCol, removeRow)
	s.press("Escape", "DC")
	s.mouse(false, removeCol, removeRow)
	s.wantChosen("Cancel")
}

// The question follows the terminal to another size, with the button that
// was chosen. In a terminal that is too small there is the notice only, and
// keys do nothing; the question is there again when the terminal is large
// enough.
func TestQuestionResize(t *testing.T) {
	s := askAbout(t, 80, 24)
	s.press("Tab")

	for _, size := range [][2]int{{27, 17}, {120, 40}, {40, 20}, {80, 24}} {
		s.resize(size[0], size[1])
		s.checkFrame(size[0], size[1])
		s.checkLaidOutFrame()
		s.wantChosen("Remove")

		layout := confirm.RemoveBook("Villette", size[0], size[1])
		if col, row := s.find(questionTitle); col != layout.X+2 || row != layout.Y+1 {
			t.Errorf("at %dx%d the question is at %d,%d, want %d,%d", size[0], size[1], col, row, layout.X+2, layout.Y+1)
		}
	}

	s.resize(26, 17)
	if got := strings.Join(s.screen(), "\n"); strings.Contains(got, questionTitle) || !strings.Contains(got, "Terminal too small") {
		t.Errorf("at 26x17 the screen is\n%s", got)
	}
	s.press("Space", "Enter", "Escape", "Tab")
	s.click(0, 10, 10)
	s.resize(80, 24)
	s.wantChosen("Remove")
	s.press("Escape")
	if got := s.titles(); got != standardOrder {
		t.Errorf("after the keys in a terminal that was too small the list is %q", got)
	}
}

// Ctrl+Q twice ends the program while the question is asked, and removes
// nothing. Escape between the two takes the first one back and does not
// answer the question; another key does what it always does.
func TestQuestionCtrlQ(t *testing.T) {
	s := askAbout(t, 80, 24)
	records := s.records()

	s.press("C-q", "Escape")
	s.wantChosen("Cancel")
	s.press("C-q", "Tab")
	s.wantChosen("Remove")
	s.press("C-q", "x", "C-q")
	s.wantChosen("Remove")
	if !quits(s.send(typed(t, "\x11")...)) {
		t.Error("Ctrl+Q twice does not end the program while the question is asked")
	}
	if got := s.records(); !reflect.DeepEqual(got, records) {
		t.Errorf("the records of the library are %q, were %q", got, records)
	}

	// Escape and a key in one piece: Escape cancels, and the key is one of
	// the library.
	s = askAbout(t, 80, 24)
	s.press("Tab")
	s.send(typed(t, "\x1bx")...)
	if s.display.asking || s.title() != "Book list [x]" {
		t.Errorf("after Escape and x in one piece: asking: %v, the title is %q", s.display.asking, s.title())
	}
	if got := s.records(); !reflect.DeepEqual(got, records) {
		t.Errorf("the records of the library are %q, were %q", got, records)
	}
}

// Text that is pasted while the question is asked answers nothing and is
// not kept for the filter: a line break in it is not Enter, and a space is
// not Space.
func TestQuestionIgnoresPastedText(t *testing.T) {
	s := askAbout(t, 80, 24)
	s.press("Tab")
	before := s.display
	s.send(tea.PasteStartMsg{}, tea.PasteMsg{Content: " \r\n\x1b\tyes "}, tea.PasteEndMsg{})
	if !reflect.DeepEqual(s.display, before) {
		t.Errorf("pasted text changed the question")
	}
	s.press("Escape")
	if got := s.title(); got != "Book list []" || len(s.records()) != 5 {
		t.Errorf("after the question the title is %q and the library has %d records", got, len(s.records()))
	}
}

// The rows of a book and the lines of the confirmation are counted with
// fb2text.TerminalCells, and the display lays them out with its library's
// count. The two agree, also where RUNEWIDTH_EASTASIAN makes a character of
// ambiguous width (Cyrillic, Greek, many symbols) take two cells: the
// library reads that variable once, when the program starts, so the test
// runs itself again with it set.
func TestCellsAgreeWithTheDisplay(t *testing.T) {
	texts := []string{
		"Bleak House",
		"Война и мир",
		"Ὀδύσσεια",
		"± § ° ½ ×",
		"紅樓夢",
		"Cafe\u0301 nai\u0308ve",
	}
	for _, text := range texts {
		cells := 0
		for rest := text; rest != ""; {
			size, w := fb2text.TerminalCells(rest)
			cells += w
			rest = rest[size:]
		}
		for name, method := range map[string]ansi.Method{"WcWidth": ansi.WcWidth, "GraphemeWidth": ansi.GraphemeWidth} {
			if want := method.StringWidth(text); cells != want {
				t.Errorf("RUNEWIDTH_EASTASIAN=%q: %q is %d cells, the display counts %d (%s)",
					os.Getenv("RUNEWIDTH_EASTASIAN"), text, cells, want, name)
			}
		}
	}
	if os.Getenv("TERMREADER_CELLS_AGAIN") != "" {
		return
	}

	for _, value := range []string{"1", "true", "0", "yes"} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestCellsAgreeWithTheDisplay$", "-test.count=1")
		cmd.Env = append(os.Environ(), "TERMREADER_CELLS_AGAIN=1", "RUNEWIDTH_EASTASIAN="+value)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("with RUNEWIDTH_EASTASIAN=%s: %v\n%s", value, err, out)
		}
	}
}

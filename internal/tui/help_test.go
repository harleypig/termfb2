package tui

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/harleypig/termreader/internal/app"
)

// The keys on the screen (#112): every key the help lists does what the help
// says, the help shows them in every view and in every size the program
// allows, and the bottom line of the frame names the help.

// shownKeyInputs are what a terminal sends for the keys as the help names
// them, where the name is not the one of the terminal tests (terminalKeys).
var shownKeyInputs = map[string]string{
	"Page Down": "PageDown",
	"Page Up":   "PageUp",
	"Esc":       "Escape",
	"Shift+Tab": "BTab",
	"Backspace": "BSpace",
	"Delete":    "DC",
	"Ctrl+Home": "\x1b[1;5H",
	"Ctrl+End":  "\x1b[1;5F",
}

// shownKey returns what a terminal sends for a key as the help names it:
// "Page Down", "Ctrl+F", "?".
func shownKey(t *testing.T, name string) string {
	t.Helper()
	if input, ok := shownKeyInputs[name]; ok {
		if _, named := terminalKeys[input]; named {
			return terminalKeys[input]
		}
		return input
	}
	if letter, ok := strings.CutPrefix(name, "Ctrl+"); ok && len(letter) == 1 {
		return terminalKey(t, "C-"+strings.ToLower(letter))
	}
	return terminalKey(t, name)
}

// pressShown presses a key as the help names it and returns the command of
// the display.
func (s *shown) pressShown(name string) tea.Cmd {
	s.t.Helper()
	return s.send(typed(s.t, shownKey(s.t, name))...)
}

// readerAt opens the long book at line 50, where every key can move it.
func readerAt(t *testing.T) *shown {
	t.Helper()
	s := openBook(t, bookOptions{})
	for range 50 {
		s.press("Down")
	}
	return s
}

// redraws tells whether a command of Update is the one that clears the
// screen and draws it again.
func redraws(cmd tea.Cmd) bool {
	return cmd != nil && reflect.TypeOf(cmd()) == reflect.TypeOf(tea.ClearScreen())
}

// keyCheck presses a key of the help, given by its name, in a display of its
// own and fails the test unless the key does what the help says.
type keyCheck func(t *testing.T, key string)

// readerLine returns the check of a key of the reader that moves the text
// from line 50 to the line want returns for the key.
func readerLine(want func(key string) int) keyCheck {
	return func(t *testing.T, key string) {
		s := readerAt(t)
		s.pressShown(key)
		s.wantAt(want(key))
	}
}

// at returns the same line for every key.
func at(line int) func(string) int {
	return func(string) int { return line }
}

// everywhere are the checks of the keys that work in every view, made for
// a function that opens a display in that view.
func everywhere(open func(t *testing.T) *shown) map[string]keyCheck {
	return map[string]keyCheck{
		"quit, from any view": func(t *testing.T, _ string) {
			s := open(t)
			if quits(s.send(typed(t, "\x11")...)) || !quits(s.send(typed(t, "\x11")...)) {
				t.Error("Ctrl+Q Ctrl+Q does not end the program, or one does")
			}
		},
		"draw the screen again": func(t *testing.T, key string) {
			s := open(t)
			before := s.display
			if !redraws(s.pressShown(key)) {
				t.Errorf("%s does not clear the screen", key)
			}
			if !reflect.DeepEqual(s.display, before) {
				t.Errorf("%s changed the display", key)
			}
		},
	}
}

// with returns checks and more checks together.
func with(checks map[string]keyCheck, more map[string]keyCheck) map[string]keyCheck {
	for what, check := range more {
		checks[what] = check
	}
	return checks
}

// keyChecks are the checks of every line of the help, by view and by what
// the line says the keys do. A line of the help that has no check here fails
// TestEveryKeyOfTheHelp, so the help cannot list a key that nothing tests.
func keyChecks() map[app.KeyView]map[string]keyCheck {
	library := func(t *testing.T) *shown { return openLibrary(t, standardLibrary()) }
	question := func(t *testing.T) *shown { return askAbout(t, 80, 24) }
	// the help of the reader in the smallest terminal, where it scrolls
	helpOpen := func(t *testing.T) *shown {
		s := openBook(t, bookOptions{cols: app.MinTerminalWidth, rows: app.MinTerminalHeight})
		s.press("F1")
		return s
	}
	lastPage := longBookEnd

	return map[app.KeyView]map[string]keyCheck{
		app.ViewReader: with(everywhere(readerAt), map[string]keyCheck{
			"one line down":    readerLine(at(51)),
			"one line up":      readerLine(at(49)),
			"one page down":    readerLine(at(71)),
			"one page up":      readerLine(at(29)),
			"half a page down": readerLine(at(61)),
			"half a page up":   readerLine(at(39)),
			"the first line":   readerLine(at(0)),
			"the last page":    readerLine(at(lastPage)),
			"search forward: type, then Enter": func(t *testing.T, key string) {
				s := readerAt(t)
				s.pressShown(key)
				s.enter("Paragraph 060")
				s.wantAt(59)
			},
			"search backward": func(t *testing.T, key string) {
				s := readerAt(t)
				s.pressShown(key)
				s.enter("paragraph 040")
				s.wantAt(39)
			},
			// one line of the help, so that the reader's help fits a
			// terminal of 24 rows with the table of contents' key (#166)
			"the next match, the match before": func(t *testing.T, key string) {
				s := readerAt(t)
				s.press("/")
				s.enter("0 of")
				s.wantAt(59)
				s.pressShown(key)
				s.wantAt(map[string]int{"n": 69, "N": 49}[key])
			},
			"open the settings": func(t *testing.T, key string) {
				s := readerAt(t)
				s.pressShown(key)
				if !s.display.settingsOpen {
					t.Errorf("%s did not open the settings", key)
				}
			},
			"take the marks of the matches away": func(t *testing.T, key string) {
				s := readerAt(t)
				s.press("/")
				s.enter("Paragraph 060")
				if s.markedText() == "" {
					t.Fatal("the match is not marked")
				}
				s.pressShown(key)
				if got := s.markedText(); got != "" {
					t.Errorf("after %s the screen marks %q", key, got)
				}
				s.wantAt(59)
			},
			"show the table of contents": func(t *testing.T, key string) {
				s := nestedBook(t, bookOptions{})
				s.toEntry(2)
				s.pressShown(key)
				s.selectedEntry(2)
			},
			"open the library": func(t *testing.T, key string) {
				s := readerAt(t)
				s.pressShown(key)
				if !s.display.libraryOpen {
					t.Errorf("%s did not open the library", key)
				}
			},
			"show the keys": func(t *testing.T, key string) {
				s := readerAt(t)
				s.pressShown(key)
				if !s.display.helpOpen || s.display.help.view != app.ViewReader {
					t.Errorf("%s did not open the help of the reader", key)
				}
			},
			"copy the text on the screen, without the frame": func(t *testing.T, key string) {
				s := readerAt(t)
				if text, ok := clipboardOf(s.pressShown(key)); !ok || text != s.display.screenText() {
					t.Errorf("%s does not copy the text on the screen", key)
				}
			},
			"quit": func(t *testing.T, key string) {
				if !quits(readerAt(t).pressShown(key)) {
					t.Errorf("%s does not end the program", key)
				}
			},
			"three lines up or down": func(t *testing.T, _ string) {
				s := readerAt(t)
				s.click(65, 40, 12)
				s.wantAt(50 + app.WheelLines)
				s.click(64, 40, 12)
				s.wantAt(50)
			},
			"top/bottom rows: a page up/down": func(t *testing.T, _ string) {
				// 24 rows: the bands are rows 1-2 and 23-24, from 1
				s := readerAt(t)
				s.click(0, 40, 23)
				s.wantAt(71)
				s.click(0, 40, 2)
				s.wantAt(50)
				s.click(0, 40, 12)
				s.wantAt(50)

				// with two pages the same rows, on either page
				w := openWide(t, "")
				w.click(0, w.display.pageLeft(0)+1, wideRows)
				w.wantPages(2*wideRowsOfText - 1)
				w.click(0, w.display.pageLeft(1)+1, 1)
				w.wantPages(0)
			},
			// the terminal's own selection: the program never sees it
			"select text in the terminal": nil,
		}),

		app.ViewContents: contentsKeyChecks(),

		app.ViewLibrary: with(everywhere(library), map[string]keyCheck{
			"the row above, below": func(t *testing.T, key string) {
				s := library(t)
				s.press("Down")
				s.pressShown(key)
				if want := map[string]int{"Up": 0, "Down": 2}[key]; s.display.library.row != want {
					t.Errorf("%s from row 1 goes to row %d, want %d", key, s.display.library.row, want)
				}
			},
			"a page of rows up, down": func(t *testing.T, key string) {
				s := library(t)
				s.press("Down")
				s.pressShown(key)
				if want := map[string]int{"Page Up": 0, "Page Down": 4}[key]; s.display.library.row != want {
					t.Errorf("%s from row 1 goes to row %d, want %d", key, s.display.library.row, want)
				}
			},
			"the first, the last row": func(t *testing.T, key string) {
				s := library(t)
				s.press("Down", "Down", "Right")
				s.pressShown(key)
				number := map[string]string{"Ctrl+Home": "1", "Ctrl+End": "5"}[key]
				title := map[string]string{"Ctrl+Home": "Foundation", "Ctrl+End": "War and Peace"}[key]
				s.wantSelected(number, title, title)
			},
			"the column before, after": func(t *testing.T, key string) {
				s := library(t)
				s.press("Right")
				s.pressShown(key)
				if want := map[string]int{"Left": 0, "Right": 2}[key]; s.display.library.col != want {
					t.Errorf("%s from column 1 goes to column %d, want %d", key, s.display.library.col, want)
				}
			},
			"the first, the last column": func(t *testing.T, key string) {
				s := library(t)
				s.press("Right")
				s.pressShown(key)
				if want := map[string]int{"Home": 0, "End": len(libraryColumns) - 1}[key]; s.display.library.col != want {
					t.Errorf("%s goes to column %d, want %d", key, s.display.library.col, want)
				}
			},
			"filter the list": func(t *testing.T, _ string) {
				s := library(t)
				s.press("l", "e", "o")
				if got := s.title(); got != "Book list [leo]" {
					t.Errorf("after typing leo the title is %q", got)
				}
			},
			"take back a character of the filter": func(t *testing.T, key string) {
				s := library(t)
				s.press("l", "e")
				s.pressShown(key)
				if got := s.title(); got != "Book list [l]" {
					t.Errorf("after %s the title is %q", key, got)
				}
			},
			"clear the filter": func(t *testing.T, key string) {
				s := library(t)
				s.press("l", "e")
				s.pressShown(key)
				if got := s.title(); got != "Book list []" {
					t.Errorf("after %s the title is %q", key, got)
				}
			},
			"open the book of the row": func(t *testing.T, key string) {
				s := library(t)
				s.press("Down", "Down")
				s.pressShown(key)
				if s.display.libraryOpen || !strings.Contains(s.title(), "Bleak House") {
					t.Errorf("%s did not open Bleak House: %q", key, s.title())
				}
			},
			"remove the book from the library, after a question": func(t *testing.T, key string) {
				s := library(t)
				s.press("Down")
				s.pressShown(key)
				if !s.display.asking {
					t.Errorf("%s did not ask", key)
				}
			},
			"sort by the column: up, down, off": func(t *testing.T, key string) {
				s := library(t)
				s.press("Right")
				s.pressShown(key)
				s.wantSelected("1", "Anna Karenina", "Anna Karenina")
				s.pressShown(key)
				s.wantSelected("1", "War and Peace", "War and Peace")
				s.pressShown(key)
				s.wantSelected("1", "Foundation", "Foundation")
			},
			"close the library": func(t *testing.T, key string) {
				s := library(t)
				s.pressShown(key)
				if s.display.libraryOpen {
					t.Errorf("%s did not close the library", key)
				}
			},
			"show the keys": func(t *testing.T, key string) {
				s := library(t)
				s.press("a")
				s.pressShown(key)
				if !s.display.helpOpen || s.display.help.view != app.ViewLibrary {
					t.Errorf("%s did not open the help of the library", key)
				}
				if s.title() != "Keys: Library" {
					t.Errorf("the title of the help is %q", s.title())
				}
			},
			"three rows up or down": func(t *testing.T, _ string) {
				s := library(t)
				s.click(65, 40, 12)
				s.wantSelected("4", "Tolstoy, Leo", "Tolstoy, Leo")
				s.click(64, 40, 12)
				s.wantSelected("1", "Asimov, Isaac", "Asimov, Isaac")
			},
			"select a cell; on the name of a column: sort": func(t *testing.T, _ string) {
				s := library(t)
				s.click(0, 25, 6)
				s.wantSelected("3", "Bleak House", "Bleak House")
				s.click(0, 25, 2)
				if s.display.library.sortColumn != 1 || s.display.library.sortOrder != app.SortAsc {
					t.Errorf("a click on the name of the Title column did not sort by it")
				}
			},
		}),

		app.ViewQuestion: with(everywhere(question), map[string]keyCheck{
			"choose the other answer": func(t *testing.T, key string) {
				s := question(t)
				s.pressShown(key)
				s.wantChosen("Remove")
				s.pressShown(key)
				s.wantChosen("Cancel")
			},
			"give the chosen answer": func(t *testing.T, key string) {
				s := question(t)
				s.press("Tab")
				s.pressShown(key)
				if s.display.asking || strings.Contains(s.titles(), "Villette") {
					t.Errorf("%s with Remove chosen did not remove Villette: %s", key, s.titles())
				}
			},
			"cancel": func(t *testing.T, key string) {
				s := question(t)
				s.press("Tab")
				s.pressShown(key)
				if s.display.asking || !strings.Contains(s.titles(), "Villette") {
					t.Errorf("%s did not cancel: %s", key, s.titles())
				}
			},
			"show the keys": func(t *testing.T, key string) {
				s := question(t)
				s.pressShown(key)
				if !s.display.helpOpen || s.display.help.view != app.ViewQuestion || !s.display.asking {
					t.Errorf("%s did not open the help of the question over it", key)
				}
			},
			"press a button; [■] cancels": func(t *testing.T, _ string) {
				s := question(t)
				col, row := s.find(closeButton)
				s.click(0, col+1, row)
				if s.display.asking {
					t.Error("a click on the close button did not cancel")
				}
			},
		}),

		app.ViewSettings:      with(everywhere(settingsAt), settingsKeyChecks()),
		app.ViewSettingValues: with(everywhere(valuesAt), valuesKeyChecks()),
		app.ViewLeaveSettings: with(everywhere(leavingAt), leaveKeyChecks()),

		app.ViewHelp: with(everywhere(helpOpen), map[string]keyCheck{
			"scroll the help": func(t *testing.T, key string) {
				s := helpOpen(t)
				last := s.display.helpLastTop()
				if last < 2 {
					t.Fatalf("the help of the reader fits into the smallest terminal; it has to scroll here")
				}
				if key == "Wheel" {
					s.click(65, 10, 10)
					if s.display.help.top != app.WheelLines {
						t.Errorf("the wheel scrolled the help to row %d", s.display.help.top)
					}
					return
				}
				s.press("Down")
				s.pressShown(key)
				want := map[string]int{
					"Up": 0, "Down": 2, "Page Up": 0, "Page Down": min(1+s.display.helpPage(), last),
					"Home": 0, "End": last,
				}[key]
				if s.display.help.top != want || !s.display.helpOpen {
					t.Errorf("%s from row 1 scrolled to row %d, want %d", key, s.display.help.top, want)
				}
			},
			"close the help": func(t *testing.T, key string) {
				s := helpOpen(t)
				s.pressShown(key)
				if s.display.helpOpen {
					t.Errorf("%s did not close the help", key)
				}
				s.wantAt(0)
			},
		}),
	}
}

// Every key the help lists does what the help says it does, in its view
// (#112). The help is the one list of the keys; this presses each of them.
func TestEveryKeyOfTheHelp(t *testing.T) {
	checks := keyChecks()
	for _, view := range app.KeyViews {
		for _, line := range app.KeysOf(view) {
			check, ok := checks[view][line.What]
			if !ok {
				t.Errorf("the help of the %s lists %v: %q, and nothing tests it", app.KeyViewName(view), line.Keys, line.What)
				continue
			}
			if check == nil {
				continue
			}
			for _, key := range line.Keys {
				t.Run(fmt.Sprintf("%s/%s", app.KeyViewName(view), key), func(t *testing.T) { check(t, key) })
			}
		}
	}
}

// The help shows every line of the list of its view, the keys at the left
// and what they do at the right, in the terminal's own colours, and over
// the whole screen.
//
// The first case is a terminal where all of it fits: 80x30, 28 rows of
// text, so it has to grow once the reader's help (its keys, an empty row
// and the version) takes more than 28 rows. It is not 80x24, because the
// help is not held to 24 rows (issue #160): what does not fit scrolls,
// which the second case checks at 80 columns in a terminal exactly one row
// too short for the help, a height it takes from the help itself.
//
// Goes red if the help of the reader does not open with h, leaves out a
// line of the keys, selects a colour, has another bottom line, or does not
// close to the reader where it was; and, in the second case, if the title
// does not count the rows when they do not fit, or if a row cannot be
// reached by scrolling.
func TestHelpScreen(t *testing.T) {
	const cols, rows = 80, 30
	s := openBook(t, bookOptions{cols: cols, rows: rows})
	s.press("Down", "h")
	s.checkFrame(cols, rows)
	if got := s.title(); got != "Keys: Reader" {
		t.Errorf("the title is %q, want Keys: Reader", got)
	}

	text := strings.Join(s.inner(), "\n")
	for _, line := range app.KeysOf(app.ViewReader) {
		if !strings.Contains(text, strings.Join(line.Keys, ", ")) || !strings.Contains(text, line.What) {
			t.Errorf("the help does not show %v: %s:\n%s", line.Keys, line.What, text)
		}
	}
	// the first row is the heading of the reader's keys (#231)
	if want := headingRow("Reader", cols-4); s.inner()[0] != want {
		t.Errorf("the first row is %q, want the heading %q", s.inner()[0], want)
	}
	if !strings.Contains(s.inner()[1], "Down, j") || !strings.HasSuffix(s.inner()[1], "one line down") {
		t.Errorf("the row after the heading is %q, want the keys and what they do", s.inner()[1])
	}
	if content := s.display.View().Content; strings.Contains(content, "\x1b") {
		t.Errorf("the help selects a colour or a look: %q", content)
	}
	if want := "╚Esc close" + strings.Repeat("═", cols-2-len("Esc close")) + "╝"; s.screen()[rows-1] != want {
		t.Errorf("the bottom line is %q, want %q", s.screen()[rows-1], want)
	}

	// closing it shows the reader where it was
	s.press("Escape")
	s.wantAt(1)

	t.Run("one row too long", func(t *testing.T) {
		// the frame and the empty columns inside it take four columns
		all := helpText("Reader", app.KeysOf(app.ViewReader), app.VersionLine(), cols-4, ansi.GraphemeWidth)
		// the frame takes two rows: one row of the help has no room
		short := len(all) + 1
		s := openBook(t, bookOptions{cols: cols, rows: short})
		s.press("h")
		s.checkFrame(cols, short)
		shown := short - 2
		if got, want := s.title(), fmt.Sprintf("[1-%d/%d] Keys: Reader", shown, len(all)); got != want {
			t.Errorf("at %dx%d the title is %q, want %q", cols, short, got, want)
		}
		first := s.inner()

		s.press("Down")
		if got, want := s.title(), fmt.Sprintf("[2-%d/%d] Keys: Reader", len(all), len(all)); got != want {
			t.Errorf("scrolled one row the title is %q, want %q", got, want)
		}
		last := s.inner()

		// the first screen and the one scrolled by a row are every row
		if seen := append(first[:1:1], last...); !reflect.DeepEqual(seen, all) {
			t.Errorf("scrolling shows\n%s\nwant\n%s", strings.Join(seen, "\n"), strings.Join(all, "\n"))
		}
		text := strings.Join(append(first, last...), "\n")
		for _, line := range app.KeysOf(app.ViewReader) {
			if !strings.Contains(text, strings.Join(line.Keys, ", ")) || !strings.Contains(text, line.What) {
				t.Errorf("scrolling does not show %v: %s", line.Keys, line.What)
			}
		}
	})
}

// In the smallest terminal the program allows the help is readable: no row
// is cut, the keys are broken between two keys and what they do between two
// words, and what does not fit is reached by scrolling, which the title
// counts. Below that size the notice of the too-small terminal is shown, as
// in every view, and the help comes back with the size.
func TestHelpInTheSmallestTerminal(t *testing.T) {
	cols, rows := app.MinTerminalWidth, app.MinTerminalHeight
	for _, view := range []app.KeyView{app.ViewReader, app.ViewLibrary, app.ViewQuestion} {
		t.Run(app.KeyViewName(view), func(t *testing.T) {
			var s *shown
			switch view {
			case app.ViewReader:
				s = openBook(t, bookOptions{cols: cols, rows: rows})
			case app.ViewLibrary:
				o := standardLibrary()
				o.cols, o.rows = cols, rows
				s = openLibrary(t, o)
			default:
				s = askAbout(t, cols, rows)
			}
			s.press("F1")

			// the frame and the empty columns inside it take four columns
			all := helpText(app.KeyViewName(view), app.KeysOf(view), app.VersionLine(), cols-4, ansi.GraphemeWidth)
			var seen []string
			for {
				s.checkFrame(cols, rows)
				shown := s.inner()
				for _, row := range shown {
					if len([]rune(row)) > cols-4 {
						t.Errorf("the row %q is wider than the window", row)
					}
				}
				seen = append(seen, shown[:min(len(shown), len(all)-s.display.help.top)]...)
				if s.display.help.top == s.display.helpLastTop() {
					break
				}
				s.press("PageDown")
				seen = seen[:s.display.help.top]
			}
			if !reflect.DeepEqual(seen, all) {
				t.Errorf("scrolling shows\n%s\nwant\n%s", strings.Join(seen, "\n"), strings.Join(all, "\n"))
			}

			// every word of the list is on some row
			joined := strings.Join(all, " ")
			for _, line := range app.KeysOf(view) {
				for _, word := range strings.Fields(strings.Join(line.Keys, " ") + " " + line.What) {
					if !strings.Contains(joined, word) {
						t.Errorf("%q of %v is not in the help", word, line.Keys)
					}
				}
			}

			s.resize(cols-1, rows)
			if screen := strings.Join(s.screen(), "\n"); !strings.Contains(screen, "Terminal too small") {
				t.Errorf("below the smallest size the screen is\n%s", screen)
			}
			s.resize(cols, rows)
			if !s.display.helpOpen || !strings.Contains(s.title(), "Keys: ") {
				t.Errorf("the help is not back with the size: %q", s.title())
			}
		})
	}
}

// The title of a help that scrolls says which of its rows are shown.
func TestHelpTitleCountsTheRows(t *testing.T) {
	s := openBook(t, bookOptions{cols: app.MinTerminalWidth, rows: app.MinTerminalHeight})
	s.press("h")
	total := len(s.display.helpRows())
	shown := app.MinTerminalHeight - 2
	if got, want := s.title(), shortTitle(fmt.Sprintf("[1-%d/%d] Keys: Reader", shown, total), app.MinTerminalWidth-2); got != want {
		t.Errorf("the title is %q, want %q", got, want)
	}
	s.press("End")
	if got, want := s.title(), shortTitle(fmt.Sprintf("[%d-%d/%d] Keys: Reader", total-shown+1, total, total), app.MinTerminalWidth-2); got != want {
		t.Errorf("at the end the title is %q, want %q", got, want)
	}
}

// While the help is open, no other key does anything: the keys of the view
// under it, letters, the mouse. Ctrl+Q twice still ends the program.
func TestHelpTakesNoOtherKeys(t *testing.T) {
	s := askAbout(t, 80, 24)
	s.press("F1")
	before := s.display
	for _, key := range []string{"Enter", "Tab", "Space", "DC", "F2", "F4", "Left", "Right", "j", "a", "?", "h", "C-u", "BSpace"} {
		s.press(key)
		if !reflect.DeepEqual(s.display, before) {
			t.Errorf("%s changed the display under the help", key)
			s.display = before
		}
	}
	s.click(0, 40, 12)
	s.mouse(false, 40, 12)
	s.send(tea.PasteMsg{Content: "text"})
	if !reflect.DeepEqual(s.display, before) {
		t.Error("the mouse or a paste changed the display under the help")
	}

	// Escape closes the help only, and the question is still asked
	s.press("Escape")
	s.wantChosen("Cancel")

	s.press("F1", "C-q")
	if !quits(s.send(typed(t, "\x11")...)) {
		t.Error("Ctrl+Q twice does not end the program from the help")
	}
}

// The bottom line of the frame names the key of the help and the key that
// leaves the view, in every view and in the smallest terminal (#112).
func TestKeyHintInTheBottomLine(t *testing.T) {
	for _, cols := range []int{80, app.MinTerminalWidth} {
		rows := 24
		o := standardLibrary()
		o.cols, o.rows = cols, rows
		s := openBook(t, o)
		for _, step := range []struct {
			keys []string
			want string
		}{
			{nil, "F1 help  q quit"},
			{[]string{"F2"}, "F1 help  Esc back"},
			{[]string{"Down", "DC"}, "F1 help  Esc cancel"},
			{[]string{"F1"}, "Esc close"},
		} {
			s.press(step.keys...)
			bottom := s.screen()[rows-1]
			if !strings.HasPrefix(bottom, s.frame().bottomLeft+step.want+s.frame().horizontal) {
				t.Errorf("at %d columns after %v the bottom line is %q, want it to begin with %q", cols, step.keys, bottom, step.want)
			}
		}
	}
}

// In the reader a letter of the keys counts in either case, but g and G,
// which go to the first line and to the last page.
func TestReaderCapitalLetters(t *testing.T) {
	for key, want := range map[string]int{"F": 71, "B": 29, "D": 61, "U": 39, "J": 51, "K": 49, "g": 0, "G": longBookEnd} {
		s := readerAt(t)
		s.press(key)
		if s.display.book.top != want {
			t.Errorf("%s from line 50 goes to line %d, want %d", key, s.display.book.top, want)
		}
	}
	for _, key := range []string{"Q", "H"} {
		s := readerAt(t)
		cmd := s.send(typed(t, key)...)
		if key == "Q" && !quits(cmd) || key == "H" && !s.display.helpOpen {
			t.Errorf("%s is not %s", key, strings.ToLower(key))
		}
	}
}

// End shows the last page, with the marker readerEndSpace (10%, two rows of
// 22) above its bottom, and Page Down goes no further (issue #227); a book
// shorter than the window is all on its first page.
func TestReaderEndShowsTheLastPage(t *testing.T) {
	s := openBook(t, bookOptions{})
	s.press("End")
	last := s.display.book.top
	rows := s.text()
	marker := len(rows) - 1 - spaceRows(len(rows), 10)
	if got := strings.TrimSpace(rows[marker]); got != endMarker {
		t.Errorf("row %d of the last page is %q, want the marker of the end", marker, got)
	}
	if got := rows[marker-endMarkerGap-1]; got != "  Paragraph 120 of the long book." {
		t.Errorf("the row above the gap is %q, want the last line of the book", got)
	}

	s.press("PageDown", "End")
	s.wantAt(last)

	short := openBook(t, bookOptions{paragraphs: []string{"One.", "Two."}})
	short.press("End")
	short.wantAt(0)
}

// Ctrl+L takes the first of two Ctrl+Q back, like any other key.
func TestRedrawBetweenTwoCtrlQ(t *testing.T) {
	s := openBook(t, bookOptions{})
	s.press("C-q", "C-l")
	if quits(s.send(typed(t, "\x11")...)) {
		t.Error("Ctrl+Q, Ctrl+L, Ctrl+Q ends the program")
	}
}

// In a terminal that is too small q does nothing, as every key but Ctrl+Q:
// the notice says how to quit.
func TestQuitKeyInATerminalThatIsTooSmall(t *testing.T) {
	s := openBook(t, bookOptions{cols: 20, rows: 10})
	for _, key := range []string{"q", "F1", "?"} {
		before := s.display
		if quits(s.send(typed(t, key)...)) || !reflect.DeepEqual(s.display, before) {
			t.Errorf("%s did something in a terminal that is too small", key)
		}
	}
}

// keyRows breaks the keys between two keys and what they do between two
// words, and cuts what cannot be broken.
func TestKeyRows(t *testing.T) {
	lines := []app.KeyHelp{
		{Keys: []string{"Page Down", "Space", "f", "Ctrl+F"}, What: "one page down"},
		{Keys: []string{"x"}, What: "a longer text than fits"},
	}
	for _, tt := range []struct {
		width int
		want  []string
	}{
		{80, []string{"Page Down, Space, f, Ctrl+F  one page down", "x                            a longer text than fits"}},
		{25, []string{"Page Down, one page down", "Space, f,", "Ctrl+F", "x          a longer text", "           than fits"}},
	} {
		if got := keyRows(lines, tt.width, ansi.GraphemeWidth); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("at %d columns the rows are\n%q\nwant\n%q", tt.width, got, tt.want)
		}
	}

	// far narrower than any terminal the program allows: words are cut, and
	// no row is wider all the same
	for _, row := range keyRows(lines, 5, ansi.GraphemeWidth) {
		if len([]rune(row)) > 5 {
			t.Errorf("at 5 columns the row %q is wider", row)
		}
	}
}

// A key of two strokes that does not fit the column of the keys, Ctrl+Q
// Ctrl+Q in the smallest terminal, goes on in the row below indented, so
// that it does not read as the same key listed twice (#160).
//
// Goes red if the second stroke starts its row as a key of its own does.
func TestKeyRowsKeyOfTwoStrokes(t *testing.T) {
	lines := []app.KeyHelp{
		{Keys: []string{"Ctrl+Q Ctrl+Q"}, What: "quit, from any view"},
		{Keys: []string{"Shift+drag"}, What: "select"},
	}
	want := []string{"Ctrl+Q     quit, from", "  Ctrl+Q   any view", "Shift+drag select"}
	if got := keyRows(lines, 23, ansi.GraphemeWidth); !reflect.DeepEqual(got, want) {
		t.Errorf("at 23 columns the rows are\n%q\nwant\n%q", got, want)
	}
}

// A key whose words are a description, not one stroke repeated, such as
// "Click (P)review", wraps as any other key: the keys before it stay on
// their row, and its words go on unindented (#160).
//
// Goes red if every key with a space is taken for a key of several
// strokes: p alone on the first row, (P)review indented.
func TestKeyRowsKeyOfWordsIsNotStrokes(t *testing.T) {
	lines := []app.KeyHelp{{Keys: []string{"p", "Click (P)review"}, What: "preview the changes; any key or click comes back"}}
	// 36 is the help's width in a terminal of 40 columns: a column of 14
	// for the keys, one cell short of the whole of Click (P)review
	rows := keyRows(lines, 36, ansi.GraphemeWidth)
	if len(rows) < 2 || !strings.HasPrefix(rows[0], "p, Click ") || !strings.HasPrefix(rows[1], "(P)review") {
		t.Errorf("at 36 columns the rows are\n%q\nwant p, Click on the first and (P)review at the start of the second", rows)
	}
}

// The last line of the help, in every view, is the version (issue #188):
// the line `termreader -version` prints, after an empty row below the keys.
// What the version says depends on how the test was built, so the test
// compares the screen with app.VersionLine, which -version prints.
//
// Goes red if the version is left out, is not the last row, has no empty
// row before it, or is another text than app.VersionLine.
func TestHelpEndsWithTheVersion(t *testing.T) {
	for _, view := range []app.KeyView{app.ViewReader, app.ViewLibrary} {
		t.Run(app.KeyViewName(view), func(t *testing.T) {
			var s *shown
			if view == app.ViewReader {
				s = openBook(t, bookOptions{cols: 80, rows: 24})
			} else {
				s = openLibrary(t, standardLibrary())
			}
			s.press("F1", "End")

			text := s.inner()
			last := len(text) - 1
			for last > 0 && text[last] == "" {
				last--
			}
			if text[last] != app.VersionLine() || text[last-1] != "" {
				t.Errorf("the help ends with %q, %q; want \"\", %q", text[last-1], text[last], app.VersionLine())
			}
		})
	}
}

package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/harleypig/termreader/internal/app"
	"github.com/harleypig/termreader/internal/testsupport"
)

// The table of contents, the settings screen and the help keep one empty
// column inside their frame at each side, as the text of the reader keeps
// its margin, at every size of the terminal (#231); and the settings
// screen's top line is its name, with no count in it.

// gapSizes are the sizes the empty columns are checked at: the smallest
// terminal the program draws in, 80x24, and a wide one.
var gapSizes = [][2]int{{app.MinTerminalWidth, app.MinTerminalHeight}, {80, 24}, {200, 50}}

// drawnScreen returns the canvas of the display as View draws it, before
// the bottom line: so that a test can read the look of a cell, which the
// text of the screen does not show.
func drawnScreen(d display) *canvas {
	screen := newCanvas(d.width, d.height, d.cells, d.style)
	switch {
	case d.helpOpen:
		d.drawHelp(screen)
	case d.contentsOpen:
		d.drawContents(screen)
	case d.settingsOpen:
		d.drawReader(screen)
		d.drawSettings(screen)
	}
	return screen
}

// checkGap fails the test unless, in the rows from top to bottom (counted
// from 0), the column right of the left frame and the column left of the
// right frame are empty and in the terminal's own colours: a space, not the
// second half of a character two cells wide, not a selected row's colour.
// With reached set it also fails unless something - a character or a
// selected row's colour - stands in the column right of the left gap and
// in the one left of the right gap in some row, so that the check is not
// passed by a screen that never comes near its edges.
func checkGap(t *testing.T, screen *canvas, top, bottom int, reached bool) {
	t.Helper()
	left, right := 1, screen.width-2
	reachedLeft, reachedRight := false, false
	for y := top; y <= bottom; y++ {
		for _, x := range []int{left, right} {
			if c := screen.at(x, y); c.text != " " || c.look != lookTerminal {
				t.Errorf("at %dx%d the cell in column %d of row %d is %q in look %d, want an empty one",
					screen.width, screen.height, x, y, c.text, c.look)
			}
		}
		for x, seen := range map[int]*bool{left + 1: &reachedLeft, right - 1: &reachedRight} {
			if c := screen.at(x, y); c.text != " " || c.look != lookTerminal {
				*seen = true
			}
		}
	}
	if reached && (!reachedLeft || !reachedRight) {
		t.Errorf("at %dx%d nothing reaches the column beside the gap: left %v, right %v",
			screen.width, screen.height, reachedLeft, reachedRight)
	}
}

// The table of contents keeps an empty column at each side: its entries,
// a selected entry's colour, a long title cut with a character two cells
// wide at the cut, and the scroll bar all stand inside it. At the smallest
// terminal, at 80x24 and at a wide one.
//
// Goes red if an entry, the selection's colour or the scroll bar is drawn
// in the column next to the frame on either side, or a character two cells
// wide at the cut spills into it.
func TestContentsKeepsAnEmptyColumnAtEachSide(t *testing.T) {
	long := "Chapter " + strings.Repeat("桌", 120)
	sections := []testsupport.Section{{Title: long, Paragraphs: chapterText(t, 1, 1)}}
	for i := range 60 {
		sections = append(sections, testsupport.Section{Title: fmt.Sprintf("Chapter %d", i+2), Paragraphs: chapterText(t, i+2, 1)})
	}
	for _, size := range gapSizes {
		// with the scroll bar, and a table short enough for none, whose
		// rows then reach the right gap themselves
		for _, entries := range []int{len(sections), 2} {
			for _, odd := range []int{0, 1} {
				cols, rows := size[0]+odd, size[1]
				s := openBook(t, sectionsBook(t, bookOptions{cols: cols, rows: rows}, sections[:entries]...))
				s.press("t", "Home")
				if bar := entries > 2; s.display.contentsBar() != bar {
					t.Fatalf("at %dx%d with %d entries the scroll bar is %v, want %v", cols, rows, entries, s.display.contentsBar(), bar)
				}
				checkGap(t, drawnScreen(s.display), 1, rows-2, true)
				s.checkFrame(cols, rows)
				if got := s.inner()[0]; !strings.HasPrefix(got, "Chapter 桌") {
					t.Errorf("at %dx%d the first entry is %q, want the long title from the first column inside the gap", cols, rows, got)
				}
			}
		}
	}
}

// A click on an entry of the table goes to it in the columns it is drawn
// in, the scroll bar takes its clicks in its column, and the empty columns
// take none.
//
// Goes red if a click on an empty column goes to an entry or moves the
// selection, or a click on the first or last column of an entry, or on the
// bar, does not do what it did before the columns moved.
func TestContentsClicksAfterTheGap(t *testing.T) {
	s := manyChapters(t, 100, bookOptions{})
	s.toEntry(50)
	s.press("t")
	// The mouse counts from 1: the frame is in columns 1 and 80, the
	// empty columns are 2 and 79, the bar is in 78.
	s.click(0, 2, 5)
	s.click(0, 79, 5)
	s.selectedEntry(50)
	s.click(0, 78, 2)
	s.selectedEntry(49)
	s.click(0, 3, 4)
	if s.display.contentsOpen || s.session.CurrentEntry() != s.display.contents.top+2 {
		t.Errorf("a click on the first column of an entry did not go to it: open %v, entry %d",
			s.display.contentsOpen, s.session.CurrentEntry())
	}
}

// The help keeps an empty column at each side: its rows are laid out for
// the width inside the two columns and drawn from the first column inside
// the left one, in every view, at the smallest terminal, at 80x24 and at a
// wide one.
//
// Goes red if the rows are drawn in the column next to the left frame, or
// laid out wider than the room inside the two columns, which puts a row's
// end into the right one or cuts it.
func TestHelpKeepsAnEmptyColumnAtEachSide(t *testing.T) {
	for _, size := range gapSizes {
		cols, rows := size[0], size[1]
		for _, view := range []app.KeyView{app.ViewReader, app.ViewContents, app.ViewSettings} {
			s := nestedBook(t, bookOptions{cols: cols, rows: rows})
			switch view {
			case app.ViewContents:
				s.press("t")
			case app.ViewSettings:
				s.press("s")
			}
			s.press("F1")
			for {
				checkGap(t, drawnScreen(s.display), 1, rows-2, false)
				all := s.display.helpRows()
				for _, row := range all {
					if w := cellsOf(row, s.display.cells); w > cols-4 {
						t.Errorf("at %dx%d the row %q of the help of the %s is %d cells, want at most %d",
							cols, rows, row, app.KeyViewName(view), w, cols-4)
					}
				}
				shown := s.inner()
				for i, got := range shown {
					want := ""
					if top := s.display.help.top; top+i < len(all) {
						want = all[top+i]
					}
					if got != want {
						t.Errorf("at %dx%d row %d of the help of the %s is %q, want %q", cols, rows, i, app.KeyViewName(view), got, want)
					}
				}
				if s.display.help.top == s.display.helpLastTop() {
					break
				}
				s.press("PageDown")
			}
		}
	}
}

// The settings screen keeps an empty column at each side: the names, the
// values and where they come from, the selected row's colour and the help
// below the list stand inside it, at the smallest terminal, at 80x24 and
// at a wide one.
//
// Goes red if a row, the selection's colour or the help below the list is
// drawn in the column next to the frame on either side.
func TestSettingsKeepsAnEmptyColumnAtEachSide(t *testing.T) {
	for _, size := range gapSizes {
		cols, rows := size[0], size[1]
		s := openBook(t, bookOptions{conf: settingsConf, cols: cols, rows: rows})
		s.press("s")
		for _, name := range []string{"useDb", "textColor", "readerSearch"} {
			s.selectSetting(name, "")
			y, height := s.display.settingsWindow()
			// Beside the list the explanation is wrapped text, which need
			// not end in the column beside the right gap, and the list ends
			// at its own width (#231); TestSettingsExplanationBeside checks
			// that form's columns.
			checkGap(t, drawnScreen(s.display), y+1, y+height-2, !s.display.settingsBeside())
			for i, line := range s.screen()[y : y+height] {
				if w := s.display.cells.StringWidth(line); w != cols || !strings.HasSuffix(line, frameVertical) && i > 0 && i < height-1 {
					t.Errorf("at %dx%d row %d of the settings screen is %d cells wide or has no right frame: %q", cols, rows, y+i, w, line)
				}
			}
			row := s.screen()[s.itemRow(s.display.settings.item)]
			if want := frameVertical + " " + name[:min(len(name), 10)]; !strings.HasPrefix(row, want) {
				t.Errorf("at %dx%d the selected row is %q, want it to begin %q", cols, rows, row, want)
			}
		}
	}
}

// A click on a row of the settings screen selects it in the columns it is
// drawn in; the empty columns take no click.
//
// Goes red if a click on an empty column selects a row, or a click on the
// first or the last column of a row does not.
func TestSettingsClicksAfterTheGap(t *testing.T) {
	s := settingsAt(t)
	// The mouse counts from 1: the frame is in columns 1 and 80, the
	// empty columns are 2 and 79. The rows of the list are counted
	// without the headings of the groups (itemRow).
	s.click(0, 2, s.itemRow(2)+1)
	s.click(0, 79, s.itemRow(2)+1)
	if s.display.settings.item != 0 {
		t.Errorf("a click on an empty column selected row %d", s.display.settings.item)
	}
	s.click(0, 3, s.itemRow(2)+1)
	if s.display.settings.item != 2 {
		t.Errorf("a click on the first column of row 2 selected row %d", s.display.settings.item)
	}
	s.click(0, 78, s.itemRow(1)+1)
	if s.display.settings.item != 1 {
		t.Errorf("a click on the last column of row 1 selected row %d", s.display.settings.item)
	}
}

// The top line of the settings screen is its name and nothing else: no
// count of the book's lines or pages, and none of the rows of the list,
// whether all of them fit or not and wherever the list is scrolled to.
//
// Goes red if the title shows a count again: the book's place, or which
// rows of the list are on the screen.
func TestSettingsTopLineIsItsName(t *testing.T) {
	for _, size := range gapSizes {
		cols, rows := size[0], size[1]
		s := openBook(t, bookOptions{conf: settingsConf, cols: cols, rows: rows})
		s.press("PageDown", "s")
		for _, key := range []string{"Home", "End"} {
			s.press(key)
			y, _ := s.display.settingsWindow()
			got := strings.TrimRight(strings.TrimPrefix(s.screen()[y], frameTopLeft), frameHorizontal+frameTopRight)
			if got != "Settings" {
				t.Errorf("at %dx%d after %s the top line of the settings screen is %q, want Settings", cols, rows, key, got)
			}
		}
	}
}

// clickSizes are the sizes the clicks on the three screens are checked at:
// the smallest terminal and 80x24, each at its own width and one wider, so
// that an odd width is among them, and a wide one.
var clickSizes = [][2]int{
	{app.MinTerminalWidth, app.MinTerminalHeight}, {app.MinTerminalWidth + 1, app.MinTerminalHeight},
	{80, 24}, {81, 24}, {200, 50},
}

// A click on the table of contents lands on what is drawn where it lands,
// at every size, with the scroll bar and without one: the empty column at
// either side takes none; the first and the last column of an entry go to
// it; and with a bar, its column - the last of the rows, inside the empty
// column at the right - moves the selection by a page and goes nowhere,
// while the column left of it is still the entry's.
//
// Goes red if the click range of the rows reaches into either empty column
// or stops short of the first or last drawn column, or if the bar takes
// clicks in any column but its own (the entry's last column, or the empty
// one at its right), at any of the sizes, odd widths included.
func TestContentsClicksAtEverySize(t *testing.T) {
	for _, size := range clickSizes {
		cols, rows := size[0], size[1]
		// 100 entries need the bar at every size here; 2 never do
		for _, n := range []int{100, 2} {
			open := func() *shown {
				t.Helper()
				s := manyChapters(t, n, bookOptions{cols: cols, rows: rows})
				s.press("t")
				s.selectedEntry(0)
				if bar := n > 2; s.display.contentsBar() != bar {
					t.Fatalf("at %dx%d with %d entries the bar is %v, want %v", cols, rows, n, s.display.contentsBar(), bar)
				}
				return s
			}
			// The mouse counts from 1: the frame is in columns 1 and cols,
			// the empty columns in 2 and cols-1; the rows are 3 to cols-2,
			// and the bar, where there is one, is in cols-2. Row 3 of the
			// terminal is the second entry.
			first, last := 3, cols-2
			if n > 2 {
				last = cols - 3
			}

			s := open()
			for _, x := range []int{2, cols - 1} {
				s.click(0, x, 3)
				if !s.display.contentsOpen || s.display.contents.row != 0 || s.session.CurrentEntry() != 0 {
					t.Errorf("at %dx%d with %d entries a click in empty column %d did something: open %v, row %d, entry %d",
						cols, rows, n, x, s.display.contentsOpen, s.display.contents.row, s.session.CurrentEntry())
				}
			}

			for _, x := range []int{first, last} {
				s := open()
				s.click(0, x, 3)
				if s.display.contentsOpen || s.session.CurrentEntry() != 1 {
					t.Errorf("at %dx%d with %d entries a click in column %d of the second entry did not go to it: open %v, entry %d",
						cols, rows, n, x, s.display.contentsOpen, s.session.CurrentEntry())
				}
			}

			if n > 2 {
				// beside the mark, below it, in the last row but the arrow:
				// a page down, and the table stays open
				s := open()
				page := s.display.contentsPage()
				s.click(0, cols-2, page)
				if !s.display.contentsOpen || s.display.contents.row != page || s.session.CurrentEntry() != 0 {
					t.Errorf("at %dx%d a click on the bar below the mark did not move by a page of %d: open %v, row %d, entry %d",
						cols, rows, page, s.display.contentsOpen, s.display.contents.row, s.session.CurrentEntry())
				}
			}
		}
	}
}

// A click on the settings screen lands on the row it shows at every size:
// the empty column at either side selects nothing, and the first and the
// last drawn column select the row.
//
// Goes red if the click range reaches into either empty column or stops
// short of the first or the last drawn column, at any of the sizes, odd
// widths included.
func TestSettingsClicksAtEverySize(t *testing.T) {
	for _, size := range clickSizes {
		cols, rows := size[0], size[1]
		s := openBook(t, bookOptions{conf: settingsConf, cols: cols, rows: rows})
		s.press("s")
		top, shown := s.display.settingsListArea()
		if shown < 3 || s.display.settings.item != 0 || s.display.settings.top != 0 {
			t.Fatalf("at %dx%d the list shows %d rows from %d, row %d selected; want 3 at least from the first",
				cols, rows, shown, s.display.settings.top, s.display.settings.item)
		}
		if top != 1 {
			t.Fatalf("at %dx%d the list begins in row %d, want 1", cols, rows, top)
		}
		// The mouse counts from 1. The rows of the list are counted
		// without the headings of the groups (itemRow), and the last drawn
		// column is the last of the list's own width, which is short of
		// the right gap where the explanation stands beside it (#231).
		last := 2 + s.display.settingsListWidth()
		for _, x := range []int{2, cols - 1} {
			s.click(0, x, s.itemRow(1)+1)
			if s.display.settings.item != 0 {
				t.Errorf("at %dx%d a click in empty column %d selected row %d", cols, rows, x, s.display.settings.item)
			}
		}
		if s.display.settingsBeside() {
			s.click(0, last+1, s.itemRow(1)+1)
			if s.display.settings.item != 0 {
				t.Errorf("at %dx%d a click on the separator, column %d, selected row %d", cols, rows, last+1, s.display.settings.item)
			}
		}
		s.click(0, 3, s.itemRow(1)+1)
		if s.display.settings.item != 1 {
			t.Errorf("at %dx%d a click on the first drawn column of row 1 selected row %d", cols, rows, s.display.settings.item)
		}
		s.click(0, last, s.itemRow(2)+1)
		if s.display.settings.item != 2 {
			t.Errorf("at %dx%d a click on the last drawn column %d of row 2 selected row %d", cols, rows, last, s.display.settings.item)
		}
	}
}

// resizeSizes are the sizes a screen is resized to while it is open: down
// to the smallest terminal and one wider, an odd width, back to 80x24 and
// a wide odd one.
var resizeSizes = [][2]int{
	{app.MinTerminalWidth, app.MinTerminalHeight}, {app.MinTerminalWidth + 1, app.MinTerminalHeight},
	{81, 24}, {80, 24}, {201, 50},
}

// Each of the three screens keeps its empty columns when the terminal is
// resized while it is open, at odd widths too, with characters two cells
// wide where a row is cut: a long title of the table of contents, and a
// path of the settings screen's notice, which is cut at its start.
//
// Goes red if a screen keeps a width from before the resize anywhere it
// draws or takes its room from, so that a row, the selection's colour, the
// bar or half of a wide character lands in an empty column or the frame;
// or if a width rounds the wrong way at an odd width.
func TestFrameGapAfterAResize(t *testing.T) {
	long := "Chapter " + strings.Repeat("桌", 150)
	var sections []testsupport.Section
	for i := range 40 {
		title := fmt.Sprintf("Chapter %d", i+1)
		if i%7 == 0 {
			// one cell more each time, so that the cut falls on either
			// half of a wide character at one width or another
			title = "Chapter " + strings.Repeat("x", i/7) + long[len("Chapter "):]
		}
		sections = append(sections, testsupport.Section{Title: title, Paragraphs: chapterText(t, i+1, 1)})
	}
	notice := pathNotice{
		before: "cannot save the settings to",
		path:   "/home/" + strings.Repeat("書庫", 30) + "/設定.toml",
		after:  ": " + strings.Repeat("拒否", 40),
	}

	for _, screen := range []string{"contents", "settings", "help"} {
		var s *shown
		switch screen {
		case "contents":
			s = openBook(t, sectionsBook(t, bookOptions{}, sections...))
			s.press("t")
		case "settings":
			s = openBook(t, bookOptions{conf: settingsConf})
			s.press("s")
		case "help":
			s = openBook(t, bookOptions{})
			s.press("s", "F1")
		}
		for _, size := range resizeSizes {
			cols, rows := size[0], size[1]
			s.resize(cols, rows)
			if screen != "settings" {
				// the settings window stands over the reader, with a
				// frame of its own in the middle of the screen
				s.checkFrame(cols, rows)
			}
			d := s.display
			top, bottom := 1, rows-2
			if screen == "settings" {
				d.settings.notice = notice
				y, height := d.settingsWindow()
				top, bottom = y+1, y+height-2
			}
			// the help is not checked for reaching its right side: at most
			// sizes no row of it comes near (TestHelpKeepsAnEmptyColumnAtEachSide);
			// nor the settings where the explanation, wrapped text, stands
			// beside the list (#231): TestSettingsExplanationBeside
			// checks that form after a resize
			checkGap(t, drawnScreen(d), top, bottom, screen != "help" && !(screen == "settings" && d.settingsBeside()))
			if t.Failed() {
				t.Fatalf("the %s after a resize to %dx%d", screen, cols, rows)
			}
		}
	}
}

// keyViews are the help's lists of keys: every view's, and the reader's
// when the mouse is left to the terminal.
func keyViews() map[string][]app.KeyHelp {
	views := map[string][]app.KeyHelp{"reader, mouse to the terminal": app.KeysOfSelectingReader()}
	for _, view := range []app.KeyView{app.ViewReader, app.ViewLibrary, app.ViewQuestion, app.ViewHelp,
		app.ViewContents, app.ViewSettings, app.ViewLeaveSettings} {
		views[app.KeyViewName(view)] = app.KeysOf(view)
	}
	return views
}

// Below 25 columns of help - the smallest terminal, 27 wide, and one wider
// leave it 23 and 24 - no key name and no word of what it does is cut in
// two, in any view's help: the keys column widens to its longest word.
// TestHelpInTheSmallestTerminal checks this through the screen for three
// views at 27 columns; this checks every view's list at both widths.
//
// Goes red if the keys column is held to two fifths of the width again
// (Shift+drag, Shift+Tab, and Ctrl+Home, are cut at 23 and 24), or widened
// so far that what the keys do has its words cut.
func TestHelpCutsNoWordInTheNarrowestWidths(t *testing.T) {
	for name, lines := range keyViews() {
		for _, width := range []int{app.MinTerminalWidth - 4, app.MinTerminalWidth - 3} {
			rows := keyRows(lines, width, ansi.GraphemeWidth)
			for _, row := range rows {
				if w := cellsOf(row, ansi.GraphemeWidth); w > width {
					t.Errorf("the help of the %s at %d columns has the row %q of %d cells", name, width, row, w)
				}
			}
			// every word, with a space at each side: a word cut in two
			// shows as its two pieces apart
			joined := " " + strings.Join(strings.Fields(strings.Join(rows, " ")), " ") + " "
			for _, line := range lines {
				for _, word := range strings.Fields(strings.Join(line.Keys, ", ") + " " + line.What) {
					if !strings.Contains(joined, " "+word+" ") {
						t.Errorf("the help of the %s at %d columns cuts %q:\n%s", name, width, word, strings.Join(rows, "\n"))
					}
				}
			}
		}
	}
}

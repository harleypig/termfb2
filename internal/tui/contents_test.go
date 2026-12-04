package tui

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/harleypig/termreader/internal/app"
	"github.com/harleypig/termreader/internal/testsupport"
)

// The table of contents (issue #166): t opens it over the reader with the
// entry the reader is in selected, the keys and the mouse move through it,
// Enter goes to an entry, and a book without one says so.

// sectionsBook returns the options of a book of sections, as FB2.
func sectionsBook(t *testing.T, o bookOptions, sections ...testsupport.Section) bookOptions {
	t.Helper()
	b := testsupport.Book{
		Title: "Sections", Authors: []testsupport.Author{{First: "Jane", Last: "Doe"}}, Language: "en",
		Sections: sections,
	}
	o.fb2 = testsupport.FB2(t, b)
	return o
}

// chapterText returns n paragraphs, numbered from first on.
func chapterText(t *testing.T, first, n int) []string {
	var paragraphs []string
	for i := range n {
		paragraphs = append(paragraphs, testsupport.Paragraph(t, testsupport.Latin, first+i))
	}
	return paragraphs
}

// nestedBook opens a book of two parts with chapters in them, and scenes
// in the last chapter: seven entries at three depths, each chapter and
// scene longer than a page.
func nestedBook(t *testing.T, o bookOptions) *shown {
	t.Helper()
	return openBook(t, sectionsBook(t, o,
		testsupport.Section{Title: "Part One", Sections: []testsupport.Section{
			{Title: "Chapter 1", Paragraphs: chapterText(t, 1, 30)},
			{Title: "Chapter 2", Paragraphs: chapterText(t, 31, 30)},
		}},
		testsupport.Section{Title: "Part Two", Sections: []testsupport.Section{
			{Title: "Chapter 3", Paragraphs: chapterText(t, 61, 5), Sections: []testsupport.Section{
				{Title: "Scene A", Paragraphs: chapterText(t, 66, 30)},
				{Title: "Scene B", Paragraphs: chapterText(t, 96, 30)},
			}},
		}},
	))
}

// manyChapters opens a book of n chapters of a paragraph each.
func manyChapters(t *testing.T, n int, o bookOptions) *shown {
	t.Helper()
	sections := make([]testsupport.Section, n)
	for i := range sections {
		sections[i] = testsupport.Section{Title: fmt.Sprintf("Chapter %d", i+1), Paragraphs: chapterText(t, i+1, 1)}
	}
	return openBook(t, sectionsBook(t, o, sections...))
}

// toEntry moves the reader to an entry the way the session and the display
// do it (wentTo), apart from the table: held to the last position (#227).
func (s *shown) toEntry(entry int) {
	s.display = s.display.held(s.session.GoToEntry(entry))
}

// selectedEntry fails the test unless the table is open with an entry
// selected.
func (s *shown) selectedEntry(want int) {
	s.t.Helper()
	if !s.display.contentsOpen {
		s.t.Fatalf("the table is not open, want entry %d selected", want)
	}
	if got := s.display.contents.row; got != want {
		s.t.Errorf("entry %d is selected, want %d", got, want)
	}
	if got, want := s.title(), fmt.Sprintf("[%d/%d] Contents", want+1, len(s.display.contents.entries)); got != want {
		s.t.Errorf("the title is %q, want %q", got, want)
	}
}

// wentTo fails the test unless the table is closed and the reader shows an
// entry's title in its top row.
func (s *shown) wentTo(entry int, title string) {
	s.t.Helper()
	if s.display.contentsOpen {
		s.t.Fatalf("the table is still open")
	}
	if got := s.session.CurrentEntry(); got != entry {
		s.t.Errorf("the reader is in entry %d, want %d", got, entry)
	}
	if top := s.text()[0]; !strings.Contains(top, title) {
		s.t.Errorf("the top row is %q, want the title %q", top, title)
	}
}

// The table opens with the entry the reader is in selected: at the first
// line, in the middle of the book, before the first entry (the first one),
// and with two pages (the entry of the left page).
func TestContentsOpensAtTheCurrentEntry(t *testing.T) {
	t.Run("first line", func(t *testing.T) {
		s := nestedBook(t, bookOptions{})
		s.press("t")
		s.selectedEntry(0)
		s.checkFrame(80, 24)
	})

	t.Run("middle", func(t *testing.T) {
		s := nestedBook(t, bookOptions{})
		s.toEntry(5)
		s.press("Down", "Down", "Down")
		s.press("t")
		s.selectedEntry(5)
	})

	t.Run("before the first entry", func(t *testing.T) {
		s := openBook(t, sectionsBook(t, bookOptions{},
			testsupport.Section{Paragraphs: chapterText(t, 1, 5)},
			testsupport.Section{Title: "Chapter 1", Paragraphs: chapterText(t, 6, 5)},
		))
		if got := s.session.CurrentEntry(); got != -1 {
			t.Fatalf("the reader is in entry %d at the first line, want none", got)
		}
		s.press("t")
		s.selectedEntry(0)
	})

	t.Run("two pages", func(t *testing.T) {
		s := nestedBook(t, bookOptions{cols: wideCols, rows: wideRows})
		if s.display.book.pages != 2 {
			t.Fatalf("the reader has %d pages, want 2", s.display.book.pages)
		}
		// the left page in Chapter 2, the right one in Part Two
		s.toEntry(2)
		s.press("Down")
		s.press("t")
		s.selectedEntry(2)
	})
}

// contentsKeyChecks are the checks of the keys of the table that
// TestEveryKeyOfTheHelp presses: a book of 100 chapters, opened at the 51st
// with 22 entries on the screen.
func contentsKeyChecks() map[string]keyCheck {
	open := func(t *testing.T) *shown {
		s := manyChapters(t, 100, bookOptions{})
		s.toEntry(50)
		s.press("t")
		return s
	}
	moves := func(want map[string]int) keyCheck {
		return func(t *testing.T, key string) {
			s := open(t)
			s.pressShown(key)
			s.selectedEntry(want[key])
		}
	}

	return with(everywhere(open), map[string]keyCheck{
		"the entry above, below":     moves(map[string]int{"Up": 49, "Down": 51}),
		"a page of entries up, down": moves(map[string]int{"Page Up": 28, "Page Down": 72}),
		"the first, the last entry":  moves(map[string]int{"Home": 0, "End": 99}),
		"go to the selected entry": func(t *testing.T, key string) {
			s := open(t)
			s.press("Down")
			s.pressShown(key)
			s.wentTo(51, "Chapter 52")
		},
		"show the keys": func(t *testing.T, key string) {
			s := open(t)
			s.pressShown(key)
			if !s.display.helpOpen || s.display.help.view != app.ViewContents {
				t.Fatalf("%s did not open the help of the table", key)
			}
			s.press("Escape")
			s.selectedEntry(50)
		},
		"close the table": func(t *testing.T, key string) {
			s := open(t)
			top := s.display.book.top
			s.press("Down")
			s.pressShown(key)
			if s.display.contentsOpen || s.display.book.top != top {
				t.Errorf("%s left the table open (%v) or moved the reader from %d to %d", key, s.display.contentsOpen, top, s.display.book.top)
			}
		},
		"three entries up or down": func(t *testing.T, _ string) {
			s := open(t)
			s.click(65, 40, 12)
			s.selectedEntry(50 + app.WheelLines)
			s.click(64, 40, 12)
			s.selectedEntry(50)
		},
		"go to the entry clicked": func(t *testing.T, _ string) {
			s := open(t)
			// entry 50 is in the middle of the screen: top is 50-11. The
			// mouse counts from 1, and the first entry is in the second
			// row.
			s.click(0, 10, 2+3)
			s.wentTo(39+3, "Chapter 43")
		},
	})
}

// Enter goes to the selected entry, and the same text stays at the top
// when the terminal changes its size; the table opened again selects that
// entry. The place is to be saved, as after any move.
func TestContentsEnterGoesToTheEntry(t *testing.T) {
	s := nestedBook(t, bookOptions{})
	s.press("t", "Down", "Down", "Down", "Down", "Enter")
	s.wentTo(4, "Chapter 3")
	if len(s.waits) != 1 {
		t.Errorf("after going to an entry the timers of the save are %v, want one", s.waits)
	}

	s.resize(50, 30)
	s.wentTo(4, "Chapter 3")
	s.resize(80, 24)
	s.wentTo(4, "Chapter 3")

	s.press("t")
	s.selectedEntry(4)

	// the entry the reader is in already: its first line comes to the top
	s.press("Escape", "Down", "Down", "t", "Enter")
	s.wentTo(4, "Chapter 3")
}

// Escape closes the table where the reader was: nothing moved, so nothing
// is to be saved.
func TestContentsEscapeMovesNothing(t *testing.T) {
	s := nestedBook(t, bookOptions{})
	s.press("t", "Down", "Down", "End", "Escape")
	if s.display.contentsOpen {
		t.Fatal("Escape did not close the table")
	}
	s.wantAt(0)
	if _, due := s.session.SaveWait(); due || len(s.waits) != 0 {
		t.Errorf("after Escape a save is due (%v) or timers ran: %v", due, s.waits)
	}
}

// A book without a table opens nothing: the bottom line says so until the
// next key.
func TestContentsOfABookWithoutATable(t *testing.T) {
	s := openBook(t, bookOptions{})
	s.press("Down", "t")
	if s.display.contentsOpen {
		t.Fatal("a book without a table opened one")
	}
	if got := s.screen()[23]; !strings.Contains(got, noContentsNotice) {
		t.Errorf("the bottom line is %q, want the notice %q", got, noContentsNotice)
	}
	s.wantAt(1)

	s.press("Down")
	s.checkFrame(80, 24)
	if got := s.screen()[23]; strings.Contains(got, noContentsNotice) {
		t.Errorf("the notice is still there after the next key: %q", got)
	}
	s.wantAt(2)
}

// An entry is indented by its depth, two cells a level, and no more than
// ten: an entry deeper than six levels starts where one six levels deep
// does.
func TestContentsIndent(t *testing.T) {
	var section *testsupport.Section
	var top testsupport.Section
	for depth := 8; depth >= 1; depth-- {
		inner := testsupport.Section{Title: fmt.Sprintf("Level %d", depth), Paragraphs: chapterText(t, depth, 1)}
		if section != nil {
			inner.Sections = []testsupport.Section{*section}
		}
		section, top = &inner, inner
	}
	s := openBook(t, sectionsBook(t, bookOptions{}, top))
	s.press("t")

	for depth := 1; depth <= 8; depth++ {
		want := strings.Repeat(" ", min(2*(depth-1), 10)) + fmt.Sprintf("Level %d", depth)
		if got := s.inner()[depth-1]; got != want {
			t.Errorf("row %d is %q, want %q", depth-1, got, want)
		}
	}
}

// A title longer than the row is cut, and the cut is shown with the mark
// the library uses; a character two cells wide is not split by it. A
// title that fits is shown whole.
func TestContentsLongTitle(t *testing.T) {
	long := "Chapter " + strings.Repeat("桌", 60)
	s := openBook(t, sectionsBook(t, bookOptions{},
		testsupport.Section{Title: long, Paragraphs: chapterText(t, 1, 3)},
		testsupport.Section{Title: "Short", Paragraphs: chapterText(t, 4, 3)},
	))
	s.press("t")

	// 76 cells inside the empty columns: "Chapter " and 33 of them is 74,
	// the mark makes 75, and a 34th would not leave a cell for it
	if got, want := s.inner()[0], "Chapter "+strings.Repeat("桌", 33)+cutMark; got != want {
		t.Errorf("the long title is shown as %q, want %q", got, want)
	}
	if got := s.inner()[1]; got != "Short" {
		t.Errorf("the short title is shown as %q", got)
	}
	s.checkFrame(80, 24)
}

// A control character in a title is text of the book and cannot reach the
// terminal.
func TestContentsTitleWithAControlCharacter(t *testing.T) {
	s := nestedBook(t, bookOptions{})
	s.press("t")
	s.display.contents.entries = []app.ContentsEntry{{Title: "Bad\x1b]0;owned\x07title", Depth: 1}}

	content := s.display.View().Content
	if strings.Contains(content, "\x1b]") || strings.Contains(content, "\x07") {
		t.Errorf("a control character of a title reached the terminal: %q", content)
	}
	if got := s.inner()[0]; got != "Bad ]0;owned title" {
		t.Errorf("the title is shown as %q", got)
	}
}

// A table of 5000 entries opens, pages to its end and back, and shows the
// scroll bar at the right with the mark at the selected entry.
func TestContentsOfThousandsOfEntries(t *testing.T) {
	s := manyChapters(t, 5000, bookOptions{})
	s.press("t")
	s.selectedEntry(0)
	bar := func(row int) string {
		// the last column of the rows, inside the empty one at the right
		return string([]rune(s.screen()[1+row])[77])
	}
	if bar(0) != scrollUp || bar(1) != scrollMark || bar(21) != scrollDown {
		t.Errorf("the bar at the top of the table is %q %q %q", bar(0), bar(1), bar(21))
	}

	pages := 0
	for s.display.contents.row < 4999 {
		s.press("PageDown")
		pages++
	}
	s.selectedEntry(4999)
	if want := (4999 + 21) / 22; pages != want {
		t.Errorf("it took %d pages to the end, want %d", pages, want)
	}
	if got := s.inner()[21]; !strings.HasPrefix(got, "Chapter 5000") {
		t.Errorf("the last row is %q, want the last entry", got)
	}
	if bar(20) != scrollMark {
		t.Errorf("at the end the mark is not above the arrow: %q", bar(20))
	}

	for s.display.contents.row > 0 {
		s.press("PageUp")
		pages--
	}
	if pages != 0 {
		t.Errorf("paging back took %d pages more than paging on", -pages)
	}
	s.selectedEntry(0)
}

// On the scroll bar a click on an arrow moves the selection by one entry,
// and one beside the mark by a page towards the click.
func TestContentsScrollBarClicks(t *testing.T) {
	s := manyChapters(t, 100, bookOptions{})
	s.toEntry(50)
	s.press("t")
	// The mouse counts from 1: the bar is in column 78 (the last of the
	// rows, inside the empty column), its arrows in rows 2 and 23.
	s.click(0, 78, 2)
	s.selectedEntry(49)
	s.click(0, 78, 23)
	s.selectedEntry(50)
	s.click(0, 78, 22)
	s.selectedEntry(72)
	s.click(0, 78, 3)
	s.selectedEntry(50)
	// the frame takes no clicks
	s.click(0, 1, 5)
	s.click(0, 80, 5)
	s.click(0, 10, 1)
	s.click(0, 10, 24)
	s.selectedEntry(50)
}

// With readerMouse = select the table still takes the mouse, as the library
// does: it is a list to choose from, with no text to select. The reader
// leaves it to the terminal again when the table is closed.
func TestContentsMouseWithReaderMouseSelect(t *testing.T) {
	s := nestedBook(t, bookOptions{conf: "readerMouse = select\n"})
	if s.display.View().MouseMode != tea.MouseModeNone {
		t.Fatal("the reader takes the mouse with readerMouse = select")
	}
	s.press("t")
	if s.display.View().MouseMode != tea.MouseModeCellMotion {
		t.Error("the table does not take the mouse with readerMouse = select")
	}
	s.click(65, 40, 12)
	s.selectedEntry(app.WheelLines)
	s.click(0, 10, 2+2)
	s.wentTo(2, "Chapter 2")
	if s.display.View().MouseMode != tea.MouseModeNone {
		t.Error("the reader takes the mouse after the table with readerMouse = select")
	}
}

// In a terminal that is too small the notice takes the place of the table,
// and no key moves it; the table is back with the size.
func TestContentsInATerminalTooSmall(t *testing.T) {
	s := nestedBook(t, bookOptions{})
	s.press("t", "Down")
	s.resize(20, 10)
	if !strings.Contains(strings.Join(s.screen(), " "), "small") {
		t.Errorf("the too-small terminal shows %q", s.screen())
	}
	s.press("Down", "Enter", "Escape")
	s.resize(80, 24)
	s.selectedEntry(1)
}

// When the terminal changes its size while the table is open, the selected
// entry stays selected and on the screen.
func TestContentsResized(t *testing.T) {
	s := manyChapters(t, 100, bookOptions{})
	s.toEntry(50)
	s.press("t", "End")
	for _, size := range [][2]int{{80, 40}, {app.MinTerminalWidth, app.MinTerminalHeight}, {200, 24}} {
		s.resize(size[0], size[1])
		s.selectedEntry(99)
		s.checkFrame(size[0], size[1])
		rows := s.inner()
		if got := rows[len(rows)-1]; !strings.HasPrefix(got, "Chapter 100") {
			t.Errorf("at %dx%d the last row is %q, want the selected entry", size[0], size[1], got)
		}
	}
}

// The keys of the reader that are not the table's do nothing in it: q does
// not quit, c copies nothing, F2 opens no library, h and ? no help, and the
// letters that move the text move neither it nor the selection.
func TestContentsOtherKeysDoNothing(t *testing.T) {
	s := nestedBook(t, bookOptions{})
	s.press("t", "Down", "Down")
	before := s.display

	for _, key := range []string{
		"q", "c", "F2", "h", "?", "j", "k", "g", "G", "f", "b", "d", "u", "Space",
		"Left", "Right", "Tab", "BTab", "BSpace", "DC", "IC", "F3", "F4", "F5",
		"x", "/", "n", "N", "1", "C-f", "C-b", "C-d", "C-u",
	} {
		cmd := s.send(typed(t, terminalKey(t, key))...)
		if quits(cmd) {
			t.Fatalf("%s ended the program", key)
		}
		if _, copied := clipboardOf(cmd); copied {
			t.Errorf("%s copied text", key)
		}
		if !reflect.DeepEqual(s.display, before) {
			t.Errorf("%s changed the display", key)
			s.display = before
		}
	}
	s.selectedEntry(2)
}

// In the library t is typed into the filter: it opens nothing.
func TestContentsKeyInTheLibrary(t *testing.T) {
	s := openLibrary(t, standardLibrary())
	s.press("t")
	if s.display.contentsOpen || !s.display.libraryOpen || !strings.Contains(s.display.library.title, "[t]") {
		t.Errorf("t in the library: table open %v, library open %v, title %q",
			s.display.contentsOpen, s.display.libraryOpen, s.display.library.title)
	}
}

// The help of the table fits the smallest terminal the way the other helps
// do: no row wider than the window.
func TestContentsHelp(t *testing.T) {
	s := nestedBook(t, bookOptions{cols: app.MinTerminalWidth, rows: app.MinTerminalHeight})
	s.press("t", "F1")
	if got := s.title(); !strings.Contains(got, "Keys: Contents") {
		t.Errorf("the title of the help is %q", got)
	}
	// the frame and the empty columns inside it take four columns
	for _, row := range keyRows(app.KeysOf(app.ViewContents), app.MinTerminalWidth-4, ansi.GraphemeWidth) {
		if ansi.StringWidth(row) > app.MinTerminalWidth-4 {
			t.Errorf("the row %q is wider than the window", row)
		}
	}
	s.press("Escape")
	s.selectedEntry(0)
}

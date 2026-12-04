package tui

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/harleypig/termreader/internal/app"
	"github.com/harleypig/termreader/internal/common"
)

// The search in the reader (issue #175): /, ?, n and N, the entry line in
// the bottom line of the frame, and the marks of the matches.

// enter types text into the entry line of the search and presses Enter.
func (s *shown) enter(text string) {
	s.t.Helper()
	s.typeText(text)
	s.press("Enter")
}

// markedRows returns for every row of the screen, from the top line of the
// frame, the characters drawn as a match, the runs of them joined by "|";
// empty for a row without one.
func (s *shown) markedRows() []string {
	screen := newCanvas(s.display.width, s.display.height, s.display.cells, s.display.style)
	s.display.drawReader(screen)
	rows := make([]string, screen.height)
	for y := range screen.height {
		var row strings.Builder
		before := false
		for x := range screen.width {
			cell := screen.at(x, y)
			on := cell.look == lookMatch
			if on && !before && row.Len() > 0 {
				row.WriteString("|")
			}
			if on {
				row.WriteString(cell.text)
			}
			before = on
		}
		rows[y] = row.String()
	}
	return rows
}

// markedText returns every run of characters drawn as a match on the
// screen, joined by "|".
func (s *shown) markedText() string {
	var runs []string
	for _, row := range s.markedRows() {
		if row != "" {
			runs = append(runs, row)
		}
	}
	return strings.Join(runs, "|")
}

// bottomText returns the bottom line of the frame without its corners and
// its line.
func (s *shown) bottomText() string {
	screen := s.screen()
	line := []rune(screen[len(screen)-1])
	return strings.TrimRight(string(line[1:len(line)-1]), s.frame().horizontal+" ")
}

// Forward from the row after the top one, backward from the row before it:
// the match is in the top row then. A search goes on from what is at the
// top, so the match at the top is not found again at once.
//
// Goes red if the search begins at the top row (/Paragraph 051 would not go
// round), if the row of the match is not put at the top, or if backward
// finds the top row itself.
func TestSearchForwardAndBackward(t *testing.T) {
	s := readerAt(t)
	// the match at the top is not found again: the search goes round
	s.press("/")
	s.enter("Paragraph 051")
	s.wantAt(50)
	if got := s.bottomText(); got != noticeWrappedForward {
		t.Errorf("searching for the top row, the bottom line is %q, want %q", got, noticeWrappedForward)
	}

	s.press("/")
	s.enter("Paragraph 052")
	s.wantAt(51)
	if got := s.bottomText(); got != app.KeyHint(app.ViewReader) {
		t.Errorf("after a match the bottom line is %q, want the hint", got)
	}

	s.press("?")
	s.enter("paragraph 051")
	s.wantAt(50)
	s.press("?")
	s.enter("PARAGRAPH 010")
	s.wantAt(9)
}

// n goes on the way of the last search, N the other way; after ? n goes
// backward. Every press moves, as the search begins next to the top row.
//
// Goes red if n and N both go forward, if ? does not turn n round, or if n
// finds the match at the top again.
func TestSearchNextAndPrevious(t *testing.T) {
	s := readerAt(t)
	s.press("/")
	s.enter("5 of")
	s.wantAt(54)
	s.press("n")
	s.wantAt(64)
	s.press("N")
	s.wantAt(54)
	s.press("N")
	s.wantAt(44)

	s.press("?")
	s.enter("5 of")
	s.wantAt(34)
	s.press("n")
	s.wantAt(24)
	s.press("N")
	s.wantAt(34)
}

// The match is at the top of the left page with two pages, and at the top
// of a page that readerMaxWidth narrows and centres; its mark is where its
// characters are drawn.
//
// Goes red if the row of the match is put anywhere else than at the top,
// or if the marks are drawn at the column of the text rather than of the
// page.
func TestSearchTopWithPages(t *testing.T) {
	for _, tt := range []struct {
		name string
		cols int
		conf string
	}{
		{"one page", 80, ""},
		{"two pages", wideCols, ""},
		{"a capped page", 160, "readerPages = one\nreaderMaxWidth = 60\n"},
		{"two capped pages", wideCols, "readerMaxWidth = 60\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := openBook(t, bookOptions{cols: tt.cols, rows: 24, conf: tt.conf})
			s.press("/")
			s.enter("graph 077")
			if s.display.book.top != 76 {
				t.Fatalf("the top line is %d, want 76", s.display.book.top)
			}
			if got := s.markedRows()[1]; got != "graph 077" {
				t.Errorf("the top row marks %q, want the match", got)
			}
			row := []rune(s.screen()[1])
			at := s.display.pageLeft(0) + len("  Para")
			if got := string(row[at : at+len("graph 077")]); got != "graph 077" {
				t.Errorf("the text at column %d is %q, want the match", at, got)
			}
		})
	}
}

// wordBook is a book of paragraphs of words that are all different, so that
// two of them next to each other are found in one place only. It is long
// enough that a match at line 81 of two pages is not in the last screen,
// where it would not be brought to the top (#227).
func wordBook(t *testing.T, cols int) *shown {
	t.Helper()
	var paragraphs []string
	for p := range 60 {
		var words []string
		for w := range 40 {
			words = append(words, fmt.Sprintf("w%02d%02d", p, w))
		}
		paragraphs = append(paragraphs, strings.Join(words, " "))
	}
	return openBook(t, bookOptions{cols: cols, rows: 24, conf: "justify = 1\n", paragraphs: paragraphs})
}

// brokenPhrase returns the last word of the row of the book at line and the
// first word of the next row, which are in one paragraph, as a phrase.
func brokenPhrase(t *testing.T, s *shown, line int) string {
	t.Helper()
	this := strings.Fields(s.session.BookLine(line))
	next := strings.Fields(s.session.BookLine(line + 1))
	if len(this) == 0 || len(next) == 0 || this[0][:3] != next[0][:3] {
		t.Fatalf("lines %d and %d are not of one paragraph: %q, %q", line, line+1, this, next)
	}
	return this[len(this)-1] + " " + next[0]
}

// A phrase the screen breaks over two rows is found, as the search is in
// the paragraph, and both of its parts are marked; with two pages also
// where the break is between the last row of the left page and the first
// of the right one. The spaces justification adds inside a row are marked
// with a match that holds them.
//
// Goes red if the search looks at the rows, or if the marks look at one row
// only.
func TestSearchPhraseOverTwoRows(t *testing.T) {
	s := wordBook(t, 80)
	phrase := brokenPhrase(t, s, 40)
	words := strings.Fields(phrase)
	s.press("/")
	s.enter(phrase)
	if s.display.book.top != 40 {
		t.Fatalf("the top line is %d, want 40", s.display.book.top)
	}
	if got := s.markedRows(); got[1] != words[0] || got[2] != words[1] {
		t.Errorf("the marks of the first two rows are %q and %q, want %q", got[1], got[2], words)
	}

	w := wordBook(t, wideCols)
	rows := w.display.textRows()
	phrase = brokenPhrase(t, w, 60+rows-1)
	words = strings.Fields(phrase)
	w.press("/")
	w.enter(phrase)
	if w.display.book.top != 60+rows-1 {
		t.Fatalf("the top line is %d, want %d", w.display.book.top, 60+rows-1)
	}
	// the match to the last row of the left page
	for range rows - 1 {
		w.press("Up")
	}
	marked := w.markedRows()
	if marked[rows] != words[0] || marked[1] != words[1] {
		t.Errorf("the left page's last row marks %q and the right page's first row %q, want %q", marked[rows], marked[1], words)
	}

	// a space added by justification inside a match is marked: two words
	// that justification set two spaces apart
	var pair []string
	for line := w.display.book.top; pair == nil && line < w.display.book.top+rows; line++ {
		text := strings.TrimSpace(w.session.BookLine(line))
		if at := strings.Index(text, "  "); at > 0 {
			pair = []string{strings.Fields(text[:at])[len(strings.Fields(text[:at]))-1], strings.Fields(text[at:])[0]}
		}
	}
	if pair == nil {
		t.Fatal("no row has two spaces between its words")
	}
	w.press("/")
	w.enter(pair[0] + " " + pair[1])
	if got := w.markedRows()[1]; !strings.HasPrefix(got, pair[0]+"  ") || !strings.HasSuffix(got, " "+pair[1]) || strings.Contains(got, "|") {
		t.Errorf("the marks of %q are %q, want one run with the added space", pair, got)
	}
}

// Letter case is folded fully, as in the filter of the library: ß matches
// SS and SS matches ß, and a script without Latin letters folds as well.
//
// Goes red if the case is folded a character for a character only (ß and SS
// would not match), or not at all.
func TestSearchLetterCase(t *testing.T) {
	paragraphs := []string{"A first line.", "Die Straße ist lang.", "DIE STRASSE IST BREIT.", "Москва и МОСКВА.", "Ουδείς ΟΥΔΕΊΣ."}
	s := openBook(t, bookOptions{paragraphs: paragraphs})
	// the book fits the screen, so it does not scroll (#227): the match's
	// line is the row it is marked in
	for _, tt := range []struct {
		find   string
		line   int
		marked string
	}{
		{"strasse", 1, "Straße"},
		{"STRASSE", 2, "STRASSE"},
		{"straße", 1, "Straße"},
		{"ß", 2, "SS"},
		{"москва", 3, "Москва|МОСКВА"},
		{"ουδείσ", 4, "Ουδείς|ΟΥΔΕΊΣ"},
	} {
		s.press("/")
		s.enter(tt.find)
		if s.display.book.top != 0 {
			t.Errorf("/%s goes to line %d, want the book to stay at 0", tt.find, s.display.book.top)
		}
		if got := s.markedRows()[1+tt.line]; got != tt.marked {
			t.Errorf("/%s marks %q in row %d, want %q", tt.find, got, 1+tt.line, tt.marked)
		}
	}
}

// Past the end the search goes on from the start, and before the start from
// the end, and the bottom line says so until the next key.
//
// Goes red if the search stops at the end, or does not say it went round.
func TestSearchGoesRound(t *testing.T) {
	s := readerAt(t)
	s.press("/")
	s.enter("Paragraph 010")
	s.wantAt(9)
	if got := s.bottomText(); got != noticeWrappedForward {
		t.Errorf("the bottom line is %q, want %q", got, noticeWrappedForward)
	}
	s.press("Down")
	if got := s.bottomText(); got != app.KeyHint(app.ViewReader) {
		t.Errorf("after the next key the bottom line is %q, want the hint", got)
	}

	// line 109 is in the last screen, which the search shows from the last
	// position (#227)
	s.press("?")
	s.enter("Paragraph 110")
	s.wantAt(min(109, longBookEnd))
	if got := s.bottomText(); got != noticeWrappedBackward {
		t.Errorf("the bottom line is %q, want %q", got, noticeWrappedBackward)
	}
}

// Text that is not in the book says so, and the place does not change, nor
// does anything wait to be saved.
//
// Goes red if a search that finds nothing moves, or says nothing.
func TestSearchNothingFound(t *testing.T) {
	s := readerAt(t)
	waits := len(s.waits)
	before := s.session.LastFileInfo()
	s.press("/")
	s.enter("no such words")
	s.wantAt(50)
	if got, want := s.bottomText(), noticeNotFound+"no such words"; got != want {
		t.Errorf("the bottom line is %q, want %q", got, want)
	}
	after := s.session.LastFileInfo()
	if len(s.waits) != waits || after.Position != before.Position || *after.Place != *before.Place {
		t.Error("a search that found nothing has something to save")
	}
	s.press("n")
	s.wantAt(50)
	if got, want := s.bottomText(), noticeNotFound+"no such words"; got != want {
		t.Errorf("after n the bottom line is %q, want %q", got, want)
	}
}

// Every match on the screen is marked, and none after Escape, which moves
// nothing. A new search marks its own matches and not those of the last.
//
// Goes red if only the match at the top is marked, or Escape leaves them.
func TestSearchMarks(t *testing.T) {
	s := readerAt(t)
	s.press("/")
	s.enter("0 of")
	s.wantAt(59)
	if got := s.markedText(); got != "0 of|0 of|0 of" {
		t.Errorf("the marks are %q, want 060, 070 and 080", got)
	}
	marked := s.markedRows()
	for _, row := range []int{1, 11, 21} {
		if marked[row] != "0 of" {
			t.Errorf("row %d marks %q, want the match", row, marked[row])
		}
	}
	if !strings.Contains(s.display.View().Content, "\x1b[7m0 of") {
		t.Error("the screen does not show the match in reverse video")
	}

	s.press("/")
	s.enter("graph 07")
	if got := s.markedText(); strings.Count(got, "graph 07") != 10 || strings.Contains(got, "0 of") {
		t.Errorf("the marks are %q, want the ten of the new search", got)
	}

	s.press("Escape")
	if got := s.markedText(); got != "" {
		t.Errorf("after Escape the marks are %q", got)
	}
	s.wantAt(69)

	// n marks again
	s.press("n")
	if s.markedText() == "" {
		t.Error("n does not mark the matches again")
	}
}

// Enter on an empty entry line searches again for the last text, the way of
// the key that opened the line; before any search it says so.
//
// Goes red if an empty entry searches for nothing, or ignores the way.
func TestSearchEmptyEntryRepeats(t *testing.T) {
	s := readerAt(t)
	s.press("/", "Enter")
	s.wantAt(50)
	if got := s.bottomText(); got != noticeNoSearch {
		t.Errorf("the bottom line is %q, want %q", got, noticeNoSearch)
	}
	s.press("n")
	if got := s.bottomText(); got != noticeNoSearch {
		t.Errorf("after n the bottom line is %q, want %q", got, noticeNoSearch)
	}

	s.press("/")
	s.enter("5 of")
	s.wantAt(54)
	s.press("/", "Enter")
	s.wantAt(64)
	s.press("?", "Enter")
	s.wantAt(54)
	// n goes the way of the last search, now backward
	s.press("n")
	s.wantAt(44)
}

// The entry line shows the key that opened it and what is typed, which the
// keys of the filter of the library edit: Backspace takes back the last
// character, Ctrl+U all of them, and the keys of the reader are typed.
// Escape leaves it without a search.
//
// Goes red if a key of the reader acts while the line is open, or an
// editing key does not edit.
func TestSearchEntryLine(t *testing.T) {
	s := readerAt(t)
	s.press("/")
	s.typeText("qchjk?/nN g")
	if got := s.bottomText(); got != "/qchjk?/nN g" {
		t.Errorf("the entry line is %q", got)
	}
	s.wantAt(50)
	s.press("C-u")
	if got := s.bottomText(); got != "/" {
		t.Errorf("after Ctrl+U the entry line is %q", got)
	}
	s.typeText("Paragraph 0611")
	s.press("BSpace")
	if got := s.bottomText(); got != "/Paragraph 061" {
		t.Errorf("after Backspace the entry line is %q", got)
	}
	s.press("Enter")
	s.wantAt(60)

	s.press("?")
	if got := s.bottomText(); got != "? "+entryHelpHint {
		t.Errorf("after ? the entry line is %q", got)
	}
	s.typeText("Paragraph 010")
	s.press("Escape")
	s.wantAt(60)
	if s.display.search.entering {
		t.Error("Escape left the entry line open")
	}
	if got := s.bottomText(); got != app.KeyHint(app.ViewReader) {
		t.Errorf("after Escape the bottom line is %q, want the hint", got)
	}
	// the last search is still that of before
	s.press("n")
	s.wantAt(60)
	if got := s.bottomText(); got != noticeWrappedForward {
		t.Errorf("after n the bottom line is %q, want %q", got, noticeWrappedForward)
	}
}

// The empty entry line of ? says after its block where the help is, for
// whoever pressed ? for the help as before (#160); the line of / does not,
// a character typed takes it away and Backspace back to empty brings it
// again. F1 opens the help from it, and the hint is cut at the frame in the
// narrowest terminal.
//
// Goes red if the hint is not drawn, is drawn for /, stays after a
// character is typed, or runs over the corner of the frame.
func TestSearchBackwardEntryNamesTheHelp(t *testing.T) {
	s := readerAt(t)
	s.press("/")
	if got := s.bottomText(); got != "/" {
		t.Errorf("the line of / is %q, want only /", got)
	}
	s.press("Escape", "?")
	if got := s.bottomText(); got != "? "+entryHelpHint {
		t.Errorf("the line of ? is %q, want the hint after the block", got)
	}
	s.typeText("x")
	if got := s.bottomText(); got != "?x" {
		t.Errorf("after a character the line is %q, want ?x", got)
	}
	s.press("BSpace")
	if got := s.bottomText(); got != "? "+entryHelpHint {
		t.Errorf("after Backspace the line is %q, want the hint again", got)
	}
	s.press("F1")
	if !s.display.helpOpen {
		t.Error("F1 on the line of ? did not open the help")
	}

	narrow := openBook(t, bookOptions{cols: app.MinTerminalWidth, rows: app.MinTerminalHeight})
	narrow.press("?")
	screen := narrow.screen()
	if bottom := screen[len(screen)-1]; !strings.HasSuffix(bottom, "╝") || len([]rune(bottom)) != app.MinTerminalWidth {
		t.Errorf("in the narrowest terminal the bottom line is %q", bottom)
	}
	// there the hint keeps the words that name F1 (#160)
	if got := narrow.bottomText(); got != "? "+entryHelpShort {
		t.Errorf("in the narrowest terminal the line of ? is %q, want %q", got, "? "+entryHelpShort)
	}
}

// While the entry line is open a click on the text and the wheel do not
// move the book, and the line stays open with what is typed; once it is
// closed they move it again (#160). The clicks are in the rows where a
// click turns the page in the reader, the top and the bottom band at the
// default readerClickArea (#225); a click between the bands would turn none
// whether the line took it or not.
//
// Goes red if the reader takes a click or the wheel while the line is open:
// the page turns, or the text moves by app.WheelLines.
func TestSearchEntryLineKeepsTheMouse(t *testing.T) {
	s := readerAt(t)
	s.press("/")
	s.typeText("Para")
	s.click(0, 40, 1)
	s.click(0, 40, 23)
	s.click(65, 40, 20)
	s.click(64, 40, 20)
	s.click(65, 40, 20)
	s.wantAt(50)
	if got := s.bottomText(); !s.display.search.entering || got != "/Para" {
		t.Errorf("after the mouse the entry line is %q, open %v", got, s.display.search.entering)
	}

	s.press("Escape")
	s.click(65, 40, 20)
	s.wantAt(50 + app.WheelLines)
	s.click(0, 40, 23)
	s.wantAt(50 + app.WheelLines + s.display.page())
}

// What is typed into a long entry line shows its end, and the line keeps
// the frame's width.
//
// Goes red if a long line runs over the corner of the frame.
func TestSearchLongEntryLine(t *testing.T) {
	s := openBook(t, bookOptions{cols: app.MinTerminalWidth, rows: app.MinTerminalHeight})
	text := strings.Repeat("abcdefghij", 10)
	s.press("/")
	s.typeText(text)
	screen := s.screen()
	last := screen[len(screen)-1]
	if width := s.display.cells.StringWidth(last); width != app.MinTerminalWidth {
		t.Errorf("the bottom line is %d cells wide, want %d: %q", width, app.MinTerminalWidth, last)
	}
	if !strings.HasPrefix(last, s.frame().bottomLeft+"/") || !strings.Contains(last, "hij ") {
		t.Errorf("the bottom line is %q, want / and the end of the text", last)
	}
}

// /, ?, n and N are typed into the filter of the library.
//
// Goes red if a key of the search acts in the library.
func TestSearchKeysTypeIntoTheLibraryFilter(t *testing.T) {
	s := openLibrary(t, standardLibrary())
	s.typeText("/?nN")
	if got := s.title(); got != "Book list [/?nN]" {
		t.Errorf("the title is %q, want the filter /?nN", got)
	}
	if s.display.search.entering {
		t.Error("the entry line of the search opened in the library")
	}
}

// With readerSearch = regexp what is typed is a regular expression, with
// letter case ignored; a wrong one is told and nothing moves, and a match of
// no characters is none. Without it the same characters are text.
//
// Goes red if the setting is not read, if a wrong pattern moves the reader
// or is not told, or if an empty match stops the search.
func TestSearchRegexp(t *testing.T) {
	s := readerAt(t)
	s.conf.SearchRegexp = true
	re := openBook(t, bookOptions{conf: "readerSearch = regexp\n"})
	for range 50 {
		re.press("Down")
	}

	re.press("/")
	re.enter(`paragraph 0[6-9]5`)
	re.wantAt(64)
	if got := re.markedText(); got != "Paragraph 065|Paragraph 075|Paragraph 085" {
		t.Errorf("the marks are %q", got)
	}

	re.press("/")
	re.enter(`(ab`)
	re.wantAt(64)
	if got, want := re.bottomText(), noticeBadPattern+"missing closing ): `(ab`"; got != want {
		t.Errorf("the bottom line is %q, want %q", got, want)
	}
	re.press("n")
	re.wantAt(74)

	re.press("/")
	re.enter(`x*`)
	re.wantAt(74)
	if got, want := re.bottomText(), noticeNotFound+"x*"; got != want {
		t.Errorf("the bottom line is %q, want %q", got, want)
	}
	re.press("/")
	re.enter(`(Paragraph 090)?`)
	re.wantAt(89)

	// the same characters as text
	s.press("/")
	s.enter(`paragraph 0[6-9]5`)
	s.wantAt(50)
	if got, want := s.bottomText(), noticeNotFound+"paragraph 0[6-9]5"; got != want {
		t.Errorf("without the setting the bottom line is %q, want %q", got, want)
	}
	s.press("/")
	s.enter(`(ab`)
	if got, want := s.bottomText(), noticeNotFound+"(ab"; got != want {
		t.Errorf("without the setting the bottom line is %q, want %q", got, want)
	}
}

// A character a terminal takes for a command, pasted into the entry line,
// is a space there and in the notice: it cannot reach the terminal.
//
// Goes red if the entry line or the notice is drawn without plain.
func TestSearchEntryControlCharacters(t *testing.T) {
	s := readerAt(t)
	s.press("/")
	s.send(tea.PasteStartMsg{}, tea.PasteMsg{Content: "\x1b]0;evil\x07zz"}, tea.PasteEndMsg{})
	if content := s.display.View().Content; strings.Contains(content, "\x1b]0;") || strings.Contains(content, "\x07") {
		t.Errorf("the entry line sends a command to the terminal: %q", content)
	}
	if got := s.bottomText(); got != "/ ]0;evil zz" {
		t.Errorf("the entry line is %q", got)
	}
	s.press("Enter")
	if content := s.display.View().Content; strings.Contains(content, "\x1b]0;") {
		t.Errorf("the notice sends a command to the terminal: %q", content)
	}
}

// In a terminal that is too small to draw, the keys of the search do
// nothing.
//
// Goes red if the search acts on what cannot be seen.
func TestSearchInATerminalTooSmall(t *testing.T) {
	s := openBook(t, bookOptions{cols: 20, rows: 10})
	before := s.display
	for _, key := range []string{"/", "P", "Enter", "?", "n", "N"} {
		s.press(key)
	}
	if !reflect.DeepEqual(s.display, before) {
		t.Errorf("the search changed the display in a terminal that is too small: %+v", s.display.search)
	}
}

// c copies the text of the screen without the marks.
//
// Goes red if the marks are in what is copied.
func TestSearchCopyWithoutMarks(t *testing.T) {
	s := readerAt(t)
	s.press("/")
	s.enter("0 of")
	text, ok := clipboardOf(s.pressShown("c"))
	if !ok || text != s.session.ScreenText(59, 22) || strings.Contains(text, "\x1b") {
		t.Errorf("c copies %q, want the text of the screen", text)
	}
	if !strings.HasPrefix(text, "Paragraph 060 of the long book.\n") {
		t.Errorf("c copies %q", text)
	}
}

// A move to a match is saved like any other move, and the marks follow the
// text when the terminal changes its size.
//
// Goes red if a search does not start the save while reading, or a resize
// drops the marks.
func TestSearchSavesAndResizes(t *testing.T) {
	s := openBook(t, bookOptions{})
	waits := len(s.waits)
	s.press("/")
	s.enter("Paragraph 077")
	s.wantAt(76)
	if len(s.waits) != waits+1 {
		t.Errorf("the search started %d timers of the save, want 1", len(s.waits)-waits)
	}
	// the section that begins the book is line 0 of the book, and has no row
	if saved := s.session.LastFileInfo(); saved.Place == nil || saved.Place.Paragraph != 77 || saved.Place.Offset != 0 {
		t.Errorf("the session would save %+v, want the paragraph of the match", saved.Place)
	}

	s.resize(wideCols, 24)
	if got := s.markedRows()[1]; got != "Paragraph 077" {
		t.Errorf("after a resize the top row marks %q", got)
	}
}

// numbered returns n paragraphs "<name> paragraph NN.", with word in those
// that at says.
func numbered(name string, n int, word string, at ...int) []string {
	var out []string
	for p := range n {
		text := fmt.Sprintf("%s paragraph %02d.", name, p)
		for _, a := range at {
			if a == p {
				text += " " + word
			}
		}
		out = append(out, text)
	}
	return out
}

// A search is made in the text of the book that is open, also after
// another book was opened from the library in the same run: n there finds
// the matches of the new book, marks them where they are in it, and says
// nothing found where the new book has none. The last search is kept for
// every book (it is not saved), so n works in the new book at once.
//
// Goes red if the matcher keeps the lines or the folded text of the first
// book (n in the second goes to the line of the first book's match, or
// marks the cells the first book's match had), in either mode.
func TestSearchInASecondBook(t *testing.T) {
	for _, conf := range []string{"", "readerSearch = regexp\n"} {
		t.Run(strings.TrimSpace(conf), func(t *testing.T) {
			o := bookOptions{
				conf: conf, first: "Isaac", last: "Asimov", title: "Foundation",
				paragraphs: numbered("Foundation", 60, "needle", 40),
				records: []common.BookRecord{
					{FilePath: "book.fb2", FirstName: "Isaac", LastName: "Asimov", Title: "Foundation", Genre: "sf"},
					{FilePath: "bleak.fb2", FirstName: "Charles", LastName: "Dickens", Title: "Bleak House", Genre: "prose"},
				},
				others: []bookOptions{{file: "bleak.fb2", first: "Charles", last: "Dickens", title: "Bleak House",
					paragraphs: numbered("Bleak", 60, "xx needle", 7, 25)}},
			}
			s := openBook(t, o)
			s.press("/")
			s.enter("needle")
			if line := s.session.BookLine(s.display.book.top); !strings.Contains(line, "Foundation paragraph 40") {
				t.Fatalf("in the first book the top line is %q", line)
			}

			s.press("F2")
			s.typeText("Bleak")
			s.press("Enter")
			if s.display.libraryOpen || !strings.Contains(s.title(), "Bleak House") {
				t.Fatalf("the second book did not open: %q", s.title())
			}
			s.press("n")
			if line := s.session.BookLine(s.display.book.top); !strings.Contains(line, "Bleak paragraph 07") {
				t.Errorf("n in the second book goes to %q, want its paragraph 07", line)
			}
			if got := s.markedRows()[1]; got != "needle" {
				t.Errorf("n in the second book marks %q on the top row, want needle", got)
			}
			s.press("n")
			if line := s.session.BookLine(s.display.book.top); !strings.Contains(line, "Bleak paragraph 25") {
				t.Errorf("the second n goes to %q, want paragraph 25", line)
			}

			// back to the first book, which was left at its match: n goes
			// round to the same match, in its own text
			s.press("F2", "C-u")
			s.typeText("Foundation")
			s.press("Enter")
			s.press("n")
			if line := s.session.BookLine(s.display.book.top); !strings.Contains(line, "Foundation paragraph 40") {
				t.Errorf("n back in the first book goes to %q, want its paragraph 40", line)
			}
			if got := s.bottomText(); got != noticeWrappedForward {
				t.Errorf("n back in the first book says %q, want %q", got, noticeWrappedForward)
			}

			s.press("F2", "C-u")
			s.typeText("Bleak")
			s.press("Enter")
			s.press("/")
			s.enter("Foundation")
			if got, want := s.bottomText(), noticeNotFound+"Foundation"; got != want {
				t.Errorf("searching the second book for the first one's word says %q, want %q", got, want)
			}
		})
	}
}

// The search runs on text with its letter case folded, and the marks are
// drawn on the text itself: after a character whose folded form is longer
// (ß is ss, İ is i and a combining dot, ﬃ is ffi) the marks are still on the
// characters of the match, also on the second row of a paragraph broken
// over rows. The book fits the screen, so it does not scroll (#227), and
// each match is looked for in the row of its line.
//
// Goes red if a match's place in the folded text is taken for its place in
// the text (the marks shift right by what the folding added), or if the row
// of the match is worked out from the folded offset.
func TestSearchAfterLongerFoldedCharacters(t *testing.T) {
	filler := strings.Repeat("ßİﬃ word ", 12)
	paragraphs := []string{"A first line.", filler + "target here " + filler + "second target end."}
	s := openBook(t, bookOptions{paragraphs: paragraphs})
	// rowOf returns the row of the screen that shows the line with text
	rowOf := func(text string) int {
		t.Helper()
		for line := range s.display.book.lines {
			if strings.Contains(s.session.BookLine(line), text) {
				return 1 + line - s.display.book.top
			}
		}
		t.Fatalf("no line has %q", text)
		return -1
	}
	s.press("/")
	s.enter("target")
	if got := s.markedRows()[rowOf("target here")]; got != "target" {
		t.Errorf("the row of the first target marks %q, want target", got)
	}
	if got := s.display.search.match; !strings.Contains(s.session.BookLine(got), "target here") {
		t.Errorf("the search went to %q, want the row with the first target", s.session.BookLine(got))
	}
	s.press("n")
	if got := s.display.search.match; !strings.Contains(s.session.BookLine(got), "second target") {
		t.Errorf("n goes to %q, want the row with the second target", s.session.BookLine(got))
	}
	if got := s.markedRows()[rowOf("second target")]; got != "target" {
		t.Errorf("the row of the second target marks %q, want target", got)
	}

	// what is typed folds the same way: SS finds ß, and a part of a folded
	// character marks the whole character
	s.press("/")
	s.enter("ffi word target")
	if got := s.markedRows()[rowOf("ﬃ word target")]; got != "ﬃ word target" {
		t.Errorf("/ffi word target marks %q", got)
	}
}

// A character two cells wide is marked on both of its cells, inside a match
// and at either edge of it, and the characters after it in the row are
// marked on their own cells; right-to-left text is marked as the characters
// are stored, which is how the reader draws it.
//
// Goes red if mark counts a cell for each character (the marks after a wide
// one shift left by one cell for each), or marks one cell of a wide one.
func TestSearchMarksWideCharacters(t *testing.T) {
	paragraphs := []string{"A first line.", "漢字 target 漢字 word", "שלום target עולם"}
	s := openBook(t, bookOptions{paragraphs: paragraphs})
	for _, tt := range []struct{ find, marked string }{
		{"字 t", "字 t"},
		{"target 漢", "target 漢"},
		{"漢字 word", "漢字 word"},
		{"שלום", "שלום"},
	} {
		s.press("/")
		s.enter(tt.find)
		marked := strings.Join(s.markedRows(), "")
		if marked != tt.marked {
			t.Errorf("/%s marks %q, want %q", tt.find, marked, tt.marked)
		}
	}
	// the cells: 漢 and 字 are two each, so the second 漢字 begins after the
	// indent and "漢字 target " (2+4+1+6+1 cells), and 漢字 word is 4+1+4
	s.press("/")
	s.enter("漢字 word")
	screen := newCanvas(s.display.width, s.display.height, s.display.cells, s.display.style)
	s.display.drawReader(screen)
	// the book fits and does not scroll (#227): line 1 is in row 2
	y := 1 + 1 - s.display.book.top
	left := s.display.pageLeft(0) + 2 + 4 + 1 + 6 + 1
	for col := left; col < left+4+1+4; col++ {
		if screen.at(col, y).look != lookMatch {
			t.Errorf("column %d of 漢字 word is not marked", col)
		}
	}
	if screen.at(left-1, y).look == lookMatch || screen.at(left+9, y).look == lookMatch {
		t.Error("a cell next to 漢字 word is marked")
	}
}

// The entry line stays open, with what is typed, when the terminal changes
// its size and when it is too small for a while; Enter then searches from
// where the reader is.
//
// Goes red if a resize or the notice of a terminal too small closes the
// line or drops what is typed.
func TestSearchEntryLineOverAResize(t *testing.T) {
	s := readerAt(t)
	s.press("/")
	s.typeText("Paragraph 07")
	s.resize(120, 30)
	if got := s.bottomText(); got != "/Paragraph 07" {
		t.Errorf("after a resize the bottom line is %q", got)
	}
	s.resize(20, 8)
	s.resize(80, 24)
	if got := s.bottomText(); got != "/Paragraph 07" {
		t.Errorf("after a terminal too small the bottom line is %q", got)
	}
	s.typeText("3")
	s.press("Enter")
	if line := s.session.BookLine(s.display.book.top); !strings.Contains(line, "Paragraph 073") {
		t.Errorf("the search after the resizes goes to %q", line)
	}
}

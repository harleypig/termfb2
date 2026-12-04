package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/harleypig/termreader/internal/fb2text"
)

// Boxes in the reader (#172): the frame drawn around a block of the book,
// and everything the reader draws landing in the right cells inside it.

// noteBook is a chapter with a note between two paragraphs, and a note
// that ends the book.
func noteBook() []string {
	return []string{
		"<h1>Chapter One</h1><p>Before the note.</p>" + boxNote("A short note.") + "<p>After the note.</p>",
		boxNote("The last note."),
	}
}

// The frame of a note at 80 columns: the top line with its corners in the
// first and the last column of the page, the sides on the row of text, the
// bottom line; the text two cells in; the rows before and after it as they
// are without boxes. The frame is in the colours of the text.
//
// Goes red if a corner or a side is drawn a cell off or not at all, if the
// text does not begin two cells in, or if the frame takes the terminal's
// colours.
func TestBoxFrameAt80Columns(t *testing.T) {
	s := openBoxBook(t, bookOptions{}, noteBook()...)
	text := s.text()
	at := slices.Index(text, boxTopOf(78))
	if at < 1 {
		t.Fatalf("no top line of a box:\n%s", strings.Join(text, "\n"))
	}
	want := []string{"  Before the note.", boxTopOf(78), boxedRow("  A short note.", 78), boxBottomOf(78), "  After the note."}
	if got := text[at-1 : at+4]; !slices.Equal(got, want) {
		t.Errorf("rows\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	c := s.drawn()
	for _, x := range []int{1, 78} {
		for y := 1 + at; y < 1+at+3; y++ {
			if l := c.at(x, y).look; l != lookText {
				t.Errorf("the frame in column %d of row %d has look %d, want the text's", x, y, l)
			}
		}
	}
}

// The text of a justified note fills the box from two cells in to two
// cells before the right side, and the space next to each side stays
// empty.
//
// Goes red if the text is drawn at the left edge of the page or as wide as
// the page, over the space or the side.
func TestBoxJustifiedText(t *testing.T) {
	long := strings.Repeat("A long note that wraps over rows. ", 12)
	s := openBoxBook(t, bookOptions{conf: "justify = 1\n"}, "<p>Before.</p>"+boxNote(long))
	text := s.text()
	var inside []string
	for _, row := range text {
		if strings.HasPrefix(row, boxSide) {
			inside = append(inside, row)
		}
	}
	if len(inside) < 3 {
		t.Fatalf("%d rows inside the box, want 3 or more:\n%s", len(inside), strings.Join(text, "\n"))
	}
	for i, row := range inside {
		r := []rune(row)
		if len(r) != 78 || string(r[0]) != boxSide || r[1] != ' ' || r[76] != ' ' || string(r[77]) != boxSide {
			t.Errorf("row %d of the box is %q, want a side, a space, the text, a space and a side", i, row)
			continue
		}
		if i > 0 && r[2] == ' ' {
			t.Errorf("row %d of the box does not begin two cells in: %q", i, row)
		}
		if i < len(inside)-1 && r[75] == ' ' {
			t.Errorf("row %d of the box is not justified to two cells before the side: %q", i, row)
		}
	}
}

// A note longer than a screen: the first screen has its top line and sides
// to the last row, the next ones sides from the first row and no top line,
// the last one its bottom line.
//
// Goes red if a top or a bottom line is drawn on a screen where the box
// goes on, or the sides are left out of a row.
func TestBoxAcrossTheScreen(t *testing.T) {
	s := openBoxBook(t, bookOptions{}, boxNote(boxParagraphs("Note paragraph", 50)...)+"<p>After the note.</p>")
	if got, want := s.pageKinds(0), "T"+strings.Repeat("S", 21); got != want {
		t.Fatalf("the first screen is %s, want %s", got, want)
	}
	s.press("PageDown")
	if got, want := s.pageKinds(0), strings.Repeat("S", 22); got != want {
		t.Errorf("the second screen is %s, want %s", got, want)
	}
	s.press("PageDown")
	got := s.pageKinds(0)
	if !strings.HasPrefix(got, "SSSS") || strings.Count(got, "B") != 1 || strings.Contains(got, "T") {
		t.Errorf("the third screen is %s, want sides, the bottom line and no top line", got)
	}
}

// With two pages a note that does not fit on the left page goes on at the
// top of the right one with its sides and no top line; one that begins on
// the first row of the right page has its top line there. The columns
// between the pages stay empty.
//
// Goes red if the right page draws a top line where the box goes on, if
// the frame is drawn at the left page's columns on the right page, or if it
// reaches into the gap.
func TestBoxFromTheLeftPageToTheRight(t *testing.T) {
	before := boxParagraphs("Before", 10)
	s := openBoxBook(t, bookOptions{cols: 200, rows: 24}, "<p>"+strings.Join(before, "</p><p>")+"</p>"+
		boxNote(boxParagraphs("Note paragraph", 30)...))
	if s.display.book.pages != 2 {
		t.Fatalf("%d pages at 200 columns, want 2", s.display.book.pages)
	}
	left, right := s.pageKinds(0), s.pageKinds(1)
	if want := strings.Repeat(".", 10) + "T" + strings.Repeat("S", 11); left != want {
		t.Errorf("the left page is %s, want %s", left, want)
	}
	if !strings.HasPrefix(right, strings.Repeat("S", 19)+"B") {
		t.Errorf("the right page is %s, want sides to the bottom line", right)
	}

	c := s.drawn()
	gapFrom := s.display.pageLeft(0) + s.display.book.pageWidth
	for y := 1; y <= 22; y++ {
		for _, cell := range cellsAt(c, gapFrom, y, s.display.pageLeft(1)-gapFrom) {
			if cell != " " {
				t.Fatalf("row %d of the gap between the pages holds %q", y, cell)
			}
		}
	}

	// the box's top line at the top of the right page
	s = openBoxBook(t, bookOptions{cols: 200, rows: 24}, "<p>"+strings.Join(boxParagraphs("Before", 30), "</p><p>")+"</p>"+
		boxNote(boxParagraphs("Note paragraph", 30)...))
	top := 0
	for s.session.BookRow(top).Frame != fb2text.FrameTop {
		top++
	}
	s.display = s.display.scrolled(top - s.display.textRows())
	if right := s.pageKinds(1); !strings.HasPrefix(right, "TSSS") || strings.Contains(s.pageKinds(0), "T") {
		t.Errorf("with the top line in the first row of the right page it is %s", right)
	}
}

// A page narrowed by readerMaxWidth and set in the middle of the text has
// the box at its own columns, the text two cells in from them.
//
// Goes red if the frame is drawn at the edge of the text instead of the
// page, or as wide as the text.
func TestBoxOnACappedPage(t *testing.T) {
	s := openBoxBook(t, bookOptions{conf: "readerPages = one\nreaderMaxWidth = 40\n"}, noteBook()...)
	x := s.display.pageLeft(0)
	if x != 20 || s.display.book.pageWidth != 40 {
		t.Fatalf("the page is %d wide from column %d, want 40 from 20", s.display.book.pageWidth, x)
	}
	kinds := s.pageKinds(0)
	top := strings.Index(kinds, "T")
	if top < 0 || kinds[top:top+3] != "TSB" {
		t.Fatalf("the page is %s, want a box of one row", kinds)
	}
	c := s.drawn()
	if got := strings.Join(cellsAt(c, x-1, 1+top+1, 42), ""); got != " "+boxedRow("  A short note.", 40)+" " {
		t.Errorf("the row of the note is %q", got)
	}
	if got := strings.Join(cellsAt(c, x-1, 1+top, 42), ""); got != " "+boxTopOf(40)+" " {
		t.Errorf("the top line is %q", got)
	}
}

// A page too narrow for the sides has a line above and a line below the
// note, as wide as the page, and its text at the edge of the page as any
// other paragraph.
//
// Goes red if sides are drawn, or if the lines are left out.
func TestBoxOnAPageTooNarrowForSides(t *testing.T) {
	s := openBoxBook(t, bookOptions{conf: "readerPages = one\nreaderMaxWidth = 20\n"}, noteBook()...)
	x, width := s.display.pageLeft(0), s.display.book.pageWidth
	kinds := s.pageKinds(0)
	top := strings.Index(kinds, "R")
	if width != 20 || top < 0 || kinds[top:top+3] != "R.R" {
		t.Fatalf("the page of %d is %s, want a line, the note and a line", width, kinds)
	}
	c := s.drawn()
	if got := strings.Join(cellsAt(c, x-1, 1+top, 22), ""); got != " "+strings.Repeat(boxAcross, 20)+" " {
		t.Errorf("the line above is %q", got)
	}
	if got := strings.Join(cellsAt(c, x, 1+top+1, 20), ""); got != "  A short note."+strings.Repeat(" ", 5) {
		t.Errorf("the row of the note is %q", got)
	}
	for y := 1; y <= 22; y++ {
		if strings.Contains(strings.Join(cellsAt(c, 0, y, 80), ""), boxSide) {
			t.Errorf("row %d has a side", y)
		}
	}
}

// Characters two cells wide fill a box to its inner edge: none is split,
// none covers the space before the right side, and every one is drawn. At
// a page of 42 the rows fill the inner width to its last cell; at 41 one
// cell is left over, which no half of a character takes.
//
// Goes red if the text is drawn one cell further right, over the space
// before the side.
func TestBoxWideCharacters(t *testing.T) {
	char := string(rune(0x6F22))
	for _, width := range []int{41, 42} {
		s := openBoxBook(t, bookOptions{conf: fmt.Sprintf("readerPages = one\nreaderMaxWidth = %d\n", width)}, boxNote(strings.Repeat(char, 40)))
		x := s.display.pageLeft(0)
		c := s.drawn()
		count := 0
		for y := 1; y <= 22; y++ {
			if rowKind(c, x, width, y) != "S" {
				continue
			}
			cells := cellsAt(c, x, y, width)
			if cells[1] != " " || cells[width-2] != " " {
				t.Errorf("page of %d, row %d: %q, want a space next to each side", width, y, cells)
			}
			for i, cell := range cells[2 : width-2] {
				if cell == char {
					count++
					if cells[2+i+1] != "" {
						t.Errorf("page of %d, row %d: the character in cell %d is split", width, y, 2+i)
					}
				}
			}
		}
		if count != 40 {
			t.Errorf("page of %d: %d characters are drawn, want 40", width, count)
		}
	}
}

// A match of the search inside a note is marked on the cells of its
// characters: the row's indent and the cells of the characters before it
// in from the page, with one page and with two.
//
// The text after the note keeps it out of the last screen, where the
// match would not be brought to the top (issue #227).
//
// Goes red if the marks are drawn without the indent, at the edge of the
// page.
func TestBoxSearchMark(t *testing.T) {
	note := boxNote("Thanks for reading; a zebra came to visit.")
	after := "<p>" + strings.Join(boxParagraphs("After", 60), "</p><p>") + "</p>"
	for _, cols := range []int{80, 200} {
		s := openBoxBook(t, bookOptions{cols: cols, rows: 24}, "<p>"+strings.Join(boxParagraphs("Before", 30), "</p><p>")+"</p>"+note+after)
		s.press("/")
		s.enter("zebra")

		check := func(page, y int) {
			t.Helper()
			row := s.display.bookRow(page*s.display.textRows() + y - 1)
			if row.Frame != fb2text.FrameText {
				t.Fatalf("at %d columns row %d of page %d is %+v, want a row of the note", cols, y, page, row)
			}
			at := s.display.pageLeft(page) + row.Indent + utf8.RuneCountInString(row.Text[:strings.Index(row.Text, "zebra")])
			c := s.drawn()
			for x := at - 1; x <= at+5; x++ {
				on := c.at(x, y).look == lookMatch
				if want := x >= at && x < at+5; on != want {
					t.Errorf("at %d columns, page %d: column %d of row %d is marked %v, want %v", cols, page, x, y, on, want)
				}
			}
		}
		check(0, 1)
		if cols == 200 {
			s.display = s.display.scrolled(-s.display.textRows())
			check(1, 1)
		}
	}
}

// The marker of the end after a note that ends the book: endMarkerGap empty
// rows below the bottom line of the frame, as below any last line.
//
// Goes red if the marker moves into the box or lands elsewhere.
func TestBoxEndMarker(t *testing.T) {
	s := openBoxBook(t, bookOptions{}, append(noteBook(), "<p>"+strings.Join(boxParagraphs("Filler", 40), "</p><p>")+"</p>"+boxNote("The very last note."))...)
	s.press("End")
	text := s.text()
	bottom := -1
	for i, row := range text {
		if row == boxBottomOf(78) {
			bottom = i
		}
	}
	if bottom < 0 || bottom+endMarkerGap+1 >= len(text) {
		t.Fatalf("no bottom line with room for the marker:\n%s", strings.Join(text, "\n"))
	}
	if text[bottom-1] != boxedRow("  The very last note.", 78) {
		t.Errorf("the row above the bottom line is %q", text[bottom-1])
	}
	for i := bottom + 1; i <= bottom+endMarkerGap; i++ {
		if text[i] != "" {
			t.Errorf("row %d below the box is %q, want it empty", i-bottom, text[i])
		}
	}
	if marker := text[bottom+endMarkerGap+1]; !strings.Contains(marker, endMarker) {
		t.Errorf("row %d below the box is %q, want the marker", endMarkerGap+1, marker)
	}
}

// drawnAsBefore returns the reader as it was drawn before boxes (v0.8 to
// #172): every row's text at the left edge of its page, as wide as the
// page, with the marks of the search.
func drawnAsBefore(d display) string {
	screen := newCanvas(d.width, d.height, d.cells, d.style)
	screen.window(0, 0, d.width, d.height, d.book.title, frameOnTop, false)
	notice := d.noticeRows()
	marker := d.markerRow(notice)
	marks := d.searchMarks()
	for row := range d.textRows() {
		screen.fill(1, 1+row, d.width-2, 1, lookText)
		for page := range d.book.pages {
			shown := page*d.textRows() + row
			text := d.textRow(shown, marker, notice)
			screen.text(d.pageLeft(page), 1+row, d.book.pageWidth, text, lookText)
			if shown < len(marks) && marks[shown] != nil {
				screen.mark(d.pageLeft(page), 1+row, d.book.pageWidth, text, marks[shown], lookMatch)
			}
		}
	}
	d.drawKeyHint(screen)
	return screen.String()
}

// With readerBoxes = 0 the screen is byte for byte what the reader drew
// before boxes, with colours, at 80 columns, with two pages and with a
// capped page, at the top, at a match and at the end; and no frame of a
// box is on it.
//
// Goes red if anything of a box is drawn with boxes off, or if a row
// without a box is drawn narrower or further in.
func TestBoxesOffDrawsAsBefore(t *testing.T) {
	long := strings.Repeat("A long note that wraps over rows, zebra. ", 6)
	bodies := append(noteBook(), "<p>"+strings.Join(boxParagraphs("Filler", 40), "</p><p>")+"</p>"+boxNote(long))
	for _, tt := range []struct {
		name string
		cols int
		conf string
	}{
		{"80 columns", 80, ""},
		{"two pages", 200, ""},
		{"capped", 80, "readerPages = one\nreaderMaxWidth = 40\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := openBoxBook(t, bookOptions{cols: tt.cols, rows: 24, conf: "readerBoxes = 0\njustify = 1\ntextColor = yellow\n" + tt.conf}, bodies...)
			check := func(where string) {
				t.Helper()
				got := s.display.View().Content
				if want := drawnAsBefore(s.display); got != want {
					t.Errorf("%s: the screen differs from the one before boxes:\n%s\nwant\n%s", where, got, want)
				}
				for _, char := range []string{boxTopLeft, boxSide, boxBottomRight, boxAcross} {
					if strings.Contains(got, char) {
						t.Errorf("%s: a frame character %q with boxes off", where, char)
					}
				}
			}
			check("top")
			s.press("/")
			s.enter("zebra")
			check("match")
			s.press("End")
			check("end")
		})
	}
}

// c on a screen with a note copies its text and no character of a frame.
//
// Goes red if a frame line or a side is in what is copied.
func TestBoxCopy(t *testing.T) {
	s := openBoxBook(t, bookOptions{}, noteBook()...)
	text, ok := clipboardOf(s.pressShown("c"))
	if !ok {
		t.Fatal("c sends nothing to the clipboard")
	}
	// the empty line is the row between the two documents
	if want := "Chapter One\nBefore the note.\nA short note.\nAfter the note.\n\nThe last note."; text != want {
		t.Errorf("c copies %q, want %q", text, want)
	}
	for _, r := range text {
		if r >= 0x2500 && r <= 0x257F {
			t.Errorf("c copies a frame character %q: %q", r, text)
		}
	}

	// a screen whose last row is the top line of a note copies none of it
	s = openBoxBook(t, bookOptions{}, "<p>"+strings.Join(boxParagraphs("Before", 30), "</p><p>")+"</p>"+boxNote("A note below the screen."))
	top := 0
	for s.session.BookRow(top).Frame != fb2text.FrameTop {
		top++
	}
	for range top - s.display.textRows() + 1 {
		s.press("Down")
	}
	if s.pageKinds(0) != strings.Repeat(".", 21)+"T" {
		t.Fatalf("the screen is %s, want the top line of the note in its last row", s.pageKinds(0))
	}
	text, _ = clipboardOf(s.pressShown("c"))
	if !strings.HasSuffix(text, "Before 30.") || strings.Contains(text, "note") {
		t.Errorf("c copies %q, want the paragraphs and nothing of the note", text)
	}
}

// A click on the frame of a box, a side in the bottom band of the
// terminal, turns the page as a click on the text does.
//
// Goes red if the frame catches the click.
func TestBoxClickOnTheFrame(t *testing.T) {
	s := openBoxBook(t, bookOptions{}, boxNote(boxParagraphs("Note paragraph", 50)...))
	c := s.drawn()
	if c.at(1, 22).text != boxSide {
		t.Fatalf("column 1 of row 22 is %q, want a side", c.at(1, 22).text)
	}
	// the mouse counts from 1
	s.click(0, 2, 23)
	if s.display.book.top != s.display.page() {
		t.Errorf("after a click on the side the top line is %d, want %d", s.display.book.top, s.display.page())
	}
}

// In a terminal too small for the program nothing of a box is drawn: the
// screen is the notice alone, as it is without boxes.
//
// Goes red if the reader is drawn in a terminal that is too small.
func TestBoxTerminalTooSmall(t *testing.T) {
	s := openBoxBook(t, bookOptions{}, noteBook()...)
	s.resize(40, 10)
	got := s.display.View().Content
	if got != s.display.notice() {
		t.Errorf("the screen is\n%s\nwant the notice", got)
	}
	if strings.ContainsAny(got, boxTopLeft+boxSide+boxAcross) {
		t.Errorf("a frame character on the screen of a terminal too small:\n%s", got)
	}
}

// A resize with a note at the top of the screen keeps the same text at the
// top, inside its frame.
//
// Goes red if the row at the top loses its sides or its text after the
// resize.
func TestBoxResize(t *testing.T) {
	s := openBoxBook(t, bookOptions{}, "<p>"+strings.Join(boxParagraphs("Before", 30), "</p><p>")+"</p>"+
		boxNote(boxParagraphs("Note paragraph", 50)...))
	s.display = s.display.scrolled(35)
	first := s.text()[0]
	if !strings.HasPrefix(first, boxSide+"   Note paragraph") {
		t.Fatalf("the top row is %q, want a row of the note", first)
	}
	s.resize(120, 30)
	words := strings.TrimSpace(strings.Trim(first, boxSide))
	if got, want := s.text()[0], boxedRow("  "+words, 118); got != want {
		t.Errorf("after the resize the top row is %q, want %q", got, want)
	}
}

// Right-to-left text and a combining mark at a box's inner edge (#160): at
// 80 columns the first row of a note is filled to its last cell of text,
// column 76, by a letter that carries a mark, and the next row begins with
// one. The mark stays in the cell of its letter, the space and the side
// stay in columns 77 and 78, and the next word goes on whole in the next
// row. The program does not reorder right-to-left text; the terminal does.
//
// Goes red if a mark is counted as a cell of its own (the row breaks a cell
// early, or the side moves right), or if a letter and its mark are drawn in
// two cells or broken across two rows.
func TestBoxRightToLeftAndMarksAtTheEdge(t *testing.T) {
	// marks, built from their numbers: a Hebrew vowel sign and an acute
	// accent, both drawn over the letter before them
	qamats, acute := rune(0x05B8), rune(0x0301)
	shalom := string([]rune{0x05E9, 0x05DC, 0x05D5, 0x05DD})
	for _, tt := range []struct {
		name   string
		filler string
		// edge is a word of two cells whose last one, edgeEnd, carries a
		// mark; next begins with nextStart, which carries one
		edge, edgeEnd   string
		next, nextStart string
	}{
		{"right to left", shalom,
			string([]rune{0x05D1, 0x05DD, qamats}), string([]rune{0x05DD, qamats}),
			string([]rune{0x05E9, qamats, 0x05DC, 0x05D5, 0x05DD}), string([]rune{0x05E9, qamats})},
		{"a combining mark", "abcd",
			string([]rune{'f', 'e', acute}), string([]rune{'e', acute}),
			string([]rune{'e', acute, 't', 'u', 'd', 'e'}), string([]rune{'e', acute})},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// the indent of two, fourteen words of four with their spaces,
			// a space and the word of two: the 74 cells of text in the box
			words := append(slices.Repeat([]string{tt.filler}, 14), tt.edge, tt.next, "end.")
			s := openBoxBook(t, bookOptions{}, "<p>Before.</p>"+boxNote(strings.Join(words, " ")))
			top := slices.Index(s.text(), boxTopOf(78))
			if top < 0 {
				t.Fatalf("no box:\n%s", strings.Join(s.text(), "\n"))
			}
			// row 0 of the screen is the title line; the cells from column 1
			c := s.drawn()
			first, second := cellsAt(c, 1, top+2, 78), cellsAt(c, 1, top+3, 78)
			if first[0] != boxSide || first[75] != tt.edgeEnd || first[76] != " " || first[77] != boxSide {
				t.Errorf("the first row of the box is\n%q\nwant the side, the text to %q in column 76, a space and the side", first, tt.edgeEnd)
			}
			if second[0] != boxSide || second[2] != tt.nextStart || second[77] != boxSide {
				t.Errorf("the second row of the box is\n%q\nwant the side, a space and %q in column 3", second, tt.nextStart)
			}
		})
	}
}

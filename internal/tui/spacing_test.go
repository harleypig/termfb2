package tui

import (
	"fmt"
	"strings"
	"testing"
)

// The space between paragraphs and the margin between the frame and the
// text (#187), as the reader draws them.

// The margin is empty columns between the frame and the text on both sides
// of every page, counted on the screen: one page, and two pages that keep
// the gap between them with each page's margins beside it; 0 is the text
// against the frame, as before.
//
// Goes red if the text is drawn from the page's room rather than inside
// its margin, if two pages share one margin, or if the right margin is
// taken from the gap.
func TestMarginOnTheScreen(t *testing.T) {
	tests := []struct {
		name        string
		cols        int
		conf        string
		first, last int
		empty       [2]int
	}{
		// 78 of text: the page from 1 to 76
		{"one page", 80, "readerPages = one\nreaderMargin = 1\n", 1, 76, [2]int{-1, -1}},
		{"no margin", 80, "readerPages = one\nreaderMargin = 0\n", 0, 77, [2]int{-1, -1}},
		// 198 of text: two rooms of 97 and the gap; pages of 93 from 2 and
		// from 103, and the margins and the gap empty between them
		{"two pages", 200, "readerMargin = 2\n", 2, 195, [2]int{95, 102}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := capBook(t, tt.cols, tt.conf)
			s.checkFrame(tt.cols, wideRows)
			first, last, between := s.textColumns(tt.empty[0], tt.empty[1])
			if first != tt.first || last != tt.last {
				t.Errorf("the text takes columns %d-%d, want %d-%d", first, last, tt.first, tt.last)
			}
			if between {
				t.Errorf("text in columns %d-%d, between the pages", tt.empty[0], tt.empty[1])
			}
		})
	}
}

// With a cap on the width of a page the margin is outside the cap: the
// page keeps the width it is capped to.
func TestMarginOutsideTheCap(t *testing.T) {
	s := capBook(t, 200, "readerPages = one\nreaderMaxWidth = 80\nreaderMargin = 3\n")
	if s.display.book.pageWidth != 80 {
		t.Fatalf("a page of %d, want 80", s.display.book.pageWidth)
	}
	// 198 of text, 86 with the margins: 56 at each side, the page from 59
	if first, last, _ := s.textColumns(-1, -1); first != 59 || last != 138 {
		t.Errorf("the text takes columns %d-%d, want 59-138", first, last)
	}
}

// In the narrowest terminal the margin gives way before the text does: the
// page keeps the width a book can be formatted for.
func TestMarginInTheNarrowestTerminal(t *testing.T) {
	for _, margin := range []int{1, 4} {
		t.Run(fmt.Sprint(margin), func(t *testing.T) {
			s := capBook(t, 27, fmt.Sprintf("readerPages = one\nreaderMargin = %d\n", margin))
			want := min(margin, 2)
			if got := s.display.book.margin; got != want || s.display.book.pageWidth != 25-2*want {
				t.Errorf("margin %d and a page of %d, want %d and %d", got, s.display.book.pageWidth, want, 25-2*want)
			}
			if first, _, _ := s.textColumns(-1, -1); first != want {
				t.Errorf("the text begins in column %d, want %d", first, want)
			}
		})
	}
}

// A click in a page's margin is a click on that page.
func TestMarginClick(t *testing.T) {
	s := capBook(t, 200, "readerMargin = 2\n")
	// terminal columns: the left page's right margin at 96 and 97, the
	// right page's left margin at 102 and 103, the gap between them
	for _, tt := range []struct {
		x    int
		page int
		ok   bool
	}{{1, 0, true}, {96, 0, true}, {97, 0, true}, {98, 0, false}, {101, 0, false}, {102, 1, true}, {103, 1, true}, {198, 1, true}} {
		if page, ok := s.display.pageAt(tt.x); page != tt.page || ok != tt.ok {
			t.Errorf("column %d: page %d %v, want %d %v", tt.x, page, ok, tt.page, tt.ok)
		}
	}
}

// Paragraphs have an empty row between them on the screen, and none with
// readerParagraphSpace = 0.
func TestParagraphSpaceOnTheScreen(t *testing.T) {
	paragraphs := boxParagraphs("Paragraph", 5)
	for _, space := range []int{0, 1, 2} {
		t.Run(fmt.Sprint(space), func(t *testing.T) {
			s := openBook(t, bookOptions{conf: fmt.Sprintf("readerParagraphSpace = %d\nreaderMargin = 0\n", space), paragraphs: paragraphs})
			var got []string
			for _, row := range s.text() {
				if strings.Contains(row, "Paragraph") || len(got) > 0 && len(got) < 5+4*space {
					got = append(got, strings.TrimSpace(row))
				}
			}
			var want []string
			for i, p := range paragraphs {
				if i > 0 {
					for range space {
						want = append(want, "")
					}
				}
				want = append(want, p)
			}
			if strings.Join(got[:len(want)], "|") != strings.Join(want, "|") {
				t.Errorf("rows %q, want %q", got[:len(want)], want)
			}
		})
	}
}

// A box keeps the margin between its sides and its text: the side, the
// margin, the text; at 0 the one space a box had before. A row of space
// inside the box has both sides.
func TestBoxMarginOnTheScreen(t *testing.T) {
	for _, margin := range []int{0, 1, 3} {
		t.Run(fmt.Sprint(margin), func(t *testing.T) {
			s := openBoxBook(t, bookOptions{conf: fmt.Sprintf("readerPages = one\nreaderParagraphSpace = 1\nreaderMargin = %d\n", margin)},
				boxNote("Note one.", "Note two."))
			c := s.drawn()
			x, width := s.display.pageLeft(0), s.display.book.pageWidth
			if x != 1+margin {
				t.Errorf("the page begins in column %d, want %d", x, 1+margin)
			}
			inside := max(margin, 1)
			kinds := s.pageKinds(0)
			if !strings.HasPrefix(kinds, "TSSSB") {
				t.Fatalf("rows of the page %q, want a top, three rows with sides, a bottom", kinds)
			}
			// the paragraph's own indent of two after the margin
			row := boxSide + strings.Repeat(" ", inside) + "  Note one."
			text := cellsAt(c, x, 2, len([]rune(row)))
			if got := strings.Join(text, ""); got != row {
				t.Errorf("first row of the box %q, want %q", got, row)
			}
			if got := strings.Join(cellsAt(c, x+1, 3, width-2), ""); strings.TrimSpace(got) != "" {
				t.Errorf("the row of space in the box holds %q", got)
			}
		})
	}
}

// The settings screen at 80 columns shows the name of every setting it
// lists in full, with a space after it; readerParagraphSpace (20
// characters) is the longest today.
//
// Goes red if the column of the names is narrower than the longest name
// and a space: with the column of 16 the screen had before #187 the row
// read "readerParagraph 1" and the name could not be told. It reads every
// setting the screen lists, so a longer name added later turns it red too.
func TestSettingsNamesInFull(t *testing.T) {
	s := openBook(t, bookOptions{conf: "readerParagraphSpace = 2\n", cols: 80, rows: 40})
	s.press("s")
	if !s.display.settingsOpen {
		t.Fatal("s did not open the settings")
	}
	// A setting's name is on its first row; readerTopLine has a row for
	// each name it can show and none without one.
	seen := map[string]bool{}
	for _, item := range s.display.settings.items() {
		name := s.display.settings.list[item.setting].Name
		if !seen[name] {
			seen[name] = true
			s.selectSetting(name, item.name)
			s.settingLine(name)
		}
	}
	if line := s.settingLine("readerParagraphSpace"); !strings.Contains(line, "readerParagraphSpace 2") {
		t.Errorf("the row of readerParagraphSpace is %q", line)
	}
}

//go:build terminal

package termtest

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

// The text of the reading view (issue #58): what the formatter produces for
// the width of the reader, justified or not, in the configured colours.

// The rows on the screen are the lines the formatter produces for the inner
// width of the window: the terminal without the two columns of the frame.
// The whole book is compared, page by page, at several sizes. A reader that
// formats for another width - the full width of the terminal, say - breaks
// the lines elsewhere and fails this test; that the sizes used here can tell
// is checked first.
func TestReaderTextIsFormattedForTheInnerWidth(t *testing.T) {
	// Sizes at which english.fb2 has no line that is too wide (#49) and the
	// title line is not cut.
	for _, size := range []struct{ cols, rows int }{{82, 24}, {68, 20}, {102, 30}, {58, 18}} {
		t.Run(fmt.Sprintf("%dx%d", size.cols, size.rows), func(t *testing.T) {
			r := openReader(t, "english.fb2", readerOptions{Cols: size.cols, Rows: size.rows})

			for _, other := range []int{size.cols, size.cols - 1, size.cols - 4} {
				_, lines := readerFormat(t, r.Path, other, false)
				if equalRows(lines, r.Lines) {
					t.Fatalf("the book is the same at the widths %d and %d: this size cannot show a wrong width", r.Width, other)
				}
			}

			line := 0
			for line < r.Last() {
				r.Press("PageDown")
				line = min(line+r.Page(), r.Last())
				r.WaitAt(line)
			}

			// Every line is as wide as the reader at most, and one of them
			// comes close: the width is used.
			widest := 0
			for _, l := range r.Lines {
				widest = max(widest, utf8.RuneCountInString(strings.TrimRight(l, " ")))
			}
			if widest > r.Width || widest < r.Width-3 {
				t.Errorf("the widest line has %d characters, want (nearly) %d", widest, r.Width)
			}
		})
	}
}

// readerParagraph returns the rows of the first paragraph of english.fb2,
// which is long enough to be wrapped at any width: "The quick brown fox ...
// at any sensible terminal width."
func readerParagraph(t *testing.T, rows []string) []string {
	t.Helper()
	for i, row := range rows {
		if !strings.HasPrefix(row, "  The quick brown fox") {
			continue
		}
		for j := i; j < len(rows); j++ {
			if strings.HasSuffix(rows[j], "terminal width.") {
				return rows[i : j+1]
			}
		}
	}
	t.Fatalf("the paragraph is not on the screen:\n%s", frameRows(rows))
	return nil
}

func TestReaderJustifyOn(t *testing.T) {
	r := openReader(t, "english.fb2", readerOptions{Cols: 82, Rows: 24, Conf: "justify = 1\n", Justify: true})
	paragraph := readerParagraph(t, r.WaitAt(0))
	if len(paragraph) < 3 {
		t.Fatalf("the paragraph has %d rows, want 3 or more:\n%s", len(paragraph), frameRows(paragraph))
	}

	// Every line but the last reaches the right edge, and the spaces that
	// make it do so are between the words.
	stretched := false
	for _, row := range paragraph[:len(paragraph)-1] {
		if width := utf8.RuneCountInString(row); width != r.Width {
			t.Errorf("a justified line is %d characters wide, want %d: %q", width, r.Width, row)
		}
		if strings.Contains(strings.TrimLeft(row, " "), "  ") {
			stretched = true
		}
	}
	if !stretched {
		t.Errorf("no line of the paragraph has wider gaps between its words:\n%s", frameRows(paragraph))
	}
	// The last line is left as it is.
	if last := paragraph[len(paragraph)-1]; strings.Contains(last, "  ") || utf8.RuneCountInString(last) == r.Width {
		t.Errorf("the last line of the paragraph is stretched: %q", last)
	}
}

func TestReaderJustifyOff(t *testing.T) {
	for name, conf := range map[string]string{
		"no configuration": "",
		"justify = 0":      "justify = 0\n",
	} {
		t.Run(name, func(t *testing.T) {
			r := openReader(t, "english.fb2", readerOptions{Cols: 82, Rows: 24, Conf: conf})
			paragraph := readerParagraph(t, r.WaitAt(0))
			if len(paragraph) < 3 {
				t.Fatalf("the paragraph has %d rows, want 3 or more:\n%s", len(paragraph), frameRows(paragraph))
			}

			// One space between words, and the right edge is ragged.
			ragged := false
			for _, row := range paragraph {
				if strings.Contains(strings.TrimLeft(row, " "), "  ") {
					t.Errorf("a line has wider gaps between its words although justification is off: %q", row)
				}
				if utf8.RuneCountInString(row) < r.Width {
					ragged = true
				}
			}
			if !ragged {
				t.Errorf("every line of the paragraph reaches the right edge:\n%s", frameRows(paragraph))
			}
		})
	}
}

// Without justification no line is stretched - but the formatter stretches
// one: when the last word of a paragraph does not fit on the line before it,
// that line is justified whatever the option says, and if it is the first
// line of the paragraph it loses its indent as well (#49, "To check").
//
// reader-lastname.fb2 at 60 columns shows it. The paragraph must read
//
//	  The only paragraph of a book whose author has no first
//	name.
//
// and is shown as
//
//	The only paragraph of a  book whose author has no  first
//	name.
func TestReaderLastLineIsNotStretchedWithoutJustify(t *testing.T) {
	t.Skip("known bug: #49 - the line before a last word that does not fit is justified although justification is off, and loses the paragraph indent")

	dir := t.TempDir()
	s := Start(t, Options{Dir: dir, Cols: 60, Rows: 20}, Book(t, dir, "reader-lastname.fb2"))
	s.WaitTitle("Voltaire - A Book By One Name")
	s.WaitFor("The only paragraph")

	text := s.Text()
	want := []string{
		"",
		"  The only paragraph of a book whose author has no first",
		"name.",
	}
	if !equalRows(text[:len(want)], want) {
		t.Errorf("the paragraph is shown as\n%swant\n%s", frameRows(text[:len(want)]), frameRows(want))
	}
}

// The colours of the configuration are the colours of the text area, and of
// nothing else: the frame keeps the terminal's own colours (39 and 49). A
// colour that is not configured is the terminal's own as well.
func TestReaderColours(t *testing.T) {
	tests := []struct {
		conf   string
		fg, bg int
	}{
		{"textColor = red\nbackColor = blue\n", 31, 44},
		{"textColor = cyan\nbackColor = magenta\n", 36, 45},
		{"backColor = green\ntextColor = black\n", 30, 42},
		{"textColor = red\n", 31, 49},
		{"backColor = blue\n", 39, 44},
		{"textColor = default\nbackColor = blue\n", 39, 44},
	}
	for _, tt := range tests {
		t.Run(strings.ReplaceAll(strings.TrimSpace(tt.conf), "\n", ", "), func(t *testing.T) {
			if tt.fg != 39 && tt.bg == 49 {
				skipOnWindows(t, windowsBlankCells)
			}
			if tt.fg != 39 {
				needsTextColourInBlankCells(t)
			}
			r := openReader(t, "reader-long.fb2", readerOptions{Conf: tt.conf})
			// to the end, so that rows with text, empty rows and the end
			// marker are all on the screen
			r.Press("End", "Up", "Up")
			r.WaitAt(r.Last() - 2)

			screen := readerCells(r.Session)
			if len(screen) != 24 {
				t.Fatalf("the screen has %d rows, want 24", len(screen))
			}
			for y, row := range screen {
				if len(row) != 80 {
					t.Fatalf("row %d has %d characters, want 80", y+1, len(row))
				}
				for x, cell := range row {
					wantFg, wantBg := 39, 49
					if y > 0 && y < len(screen)-1 && x > 0 && x < len(row)-1 {
						wantFg, wantBg = tt.fg, tt.bg
					}
					if cell.Fg != wantFg || cell.Bg != wantBg {
						t.Fatalf("row %d, column %d (%q) has the colours %d on %d, want %d on %d",
							y+1, x+1, cell.Char, cell.Fg, cell.Bg, wantFg, wantBg)
					}
				}
			}
		})
	}
}

// Without colours in the configuration everything has the terminal's own
// colours: the text, the empty rows and the frame, in the reader and in the
// library dialog. Only reverse video is used there, for the selected cell.
func TestReaderDefaultColours(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{})
	check := func(where string) {
		t.Helper()
		screen := readerCells(r.Session)
		if len(screen) != 24 {
			t.Fatalf("%s: the screen has %d rows, want 24", where, len(screen))
		}
		for y, row := range screen {
			for x, cell := range row {
				if cell.Fg != 39 || cell.Bg != 49 {
					t.Fatalf("%s: row %d, column %d (%q) has the colours %d on %d, want the terminal's own (39 on 49)",
						where, y+1, x+1, cell.Char, cell.Fg, cell.Bg)
				}
			}
		}
	}

	check("reader")
	r.Press("End", "Up", "Up")
	r.WaitAt(r.Last() - 2)
	check("end of the book")
	needsLibrary(t)
	r.Press("F2")
	r.WaitTitle("Book list")
	check("library")
}

// The notes, the second <body> of a book, follow the text of the first one.
func TestReaderNotesFollowTheBook(t *testing.T) {
	r := openReader(t, "english.fb2", readerOptions{Cols: 82, Rows: 24})
	r.Press("PageDown")
	rows := r.WaitAt(r.Page())

	// In this order, each on a row of its own, and the note is the last
	// line of the book.
	want := []string{"The last paragraph of the book.", "Notes", "1", "The text of the note."}
	next := 0
	lastRow := -1
	for i, row := range rows {
		if next < len(want) && strings.TrimSpace(row) == want[next] {
			next++
			lastRow = i
		}
	}
	if next != len(want) {
		t.Fatalf("%q is not on the screen after the lines before it:\n%s", want[next], frameRows(rows))
	}
	if r.Page()+lastRow != r.Last() {
		t.Errorf("the text of the note is line %d of %d, want the last line", r.Page()+lastRow+1, len(r.Lines))
	}

	// With the last line at the top nothing follows it but the end marker.
	r.Press("End")
	rows = r.WaitAt(r.Last())
	if rows[0] != "  The text of the note." {
		t.Errorf("the last line of the book is %q, want the text of the note", rows[0])
	}
}

// #49: a wrapped line can be one character wider than the reader, and the
// reader cuts it at the right edge. In the 80 column terminal the title of
// english.fb2 ends "...than a narrow terminal is wid", and two lines of the
// long epigraph lose their last letter in the same way ("into a", "has to").
func TestReaderWideLineIsNotCut(t *testing.T) {
	t.Skip("known bug: #49 - a wrapped line can be one character wider than the reader and is cut at the right edge")

	dir := t.TempDir()
	s := Start(t, Options{Dir: dir}, Book(t, dir, "english.fb2"))
	s.WaitTitle("[1/33] J.Doe - The Golden Sample")
	s.WaitFor("The Golden Sample: a title")

	// Wherever the lines are broken, every word is whole on some row.
	words := map[string]bool{}
	for _, row := range s.Text() {
		for _, word := range strings.Fields(row) {
			words[word] = true
		}
	}
	text := "The Golden Sample: a title that is rather longer than a narrow terminal is wide " +
		"An epigraph that is so long that it cannot fit into a single line of a narrow terminal " +
		"and therefore has to be wrapped onto several lines."
	for _, word := range strings.Fields(text) {
		if !words[word] {
			t.Errorf("the word %q is not whole on the screen:\n%s", word, frameRows(s.Text()))
		}
	}
	// "wid" and "t" are what the cut leaves of "wide" and "to".
	for _, piece := range []string{"wid", "t"} {
		if words[piece] {
			t.Errorf("the screen has %q, a word cut at the right edge:\n%s", piece, frameRows(s.Text()))
		}
	}
}

// #61: the text before a footnote link was dropped, and the link became a
// paragraph of its own. The second paragraph of english.fb2 was shown as
//
//	[1]
//	 to a note, and a line break in the source.
func TestReaderTextBeforeAFootnoteLinkIsShown(t *testing.T) {
	r := openReader(t, "english.fb2", readerOptions{Cols: 82, Rows: 24})
	rows := r.WaitAt(0)

	// The paragraph as one text, however it is wrapped.
	var words []string
	for _, row := range rows {
		words = append(words, strings.Fields(row)...)
	}
	text := strings.Join(words, " ")
	want := "A second paragraph with emphasised and strong words, a link[1] to a note, and a line break in the source."
	if !strings.Contains(text, want) {
		t.Errorf("the paragraph is not whole on the screen, want %q:\n%s", want, frameRows(rows))
	}
	for _, row := range rows {
		if strings.TrimSpace(row) == "[1]" {
			t.Errorf("the footnote link is a paragraph of its own:\n%s", frameRows(rows))
		}
	}
}

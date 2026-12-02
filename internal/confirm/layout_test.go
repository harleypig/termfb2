package confirm

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/harleypig/termreader/internal/app"
)

// Tests for how the question of the delete confirmation is fitted into its
// window and where the window goes (issue #83): its words, the title that
// is shortened, the lines, and the layouts as a whole in terminals of many
// sizes. That the display draws the window so is tested where the display
// is (internal/tui) and in a terminal (internal/termtest).

// The question of the confirmation without the title.
const (
	confirmBefore = "Information about book '"
	confirmAfter  = "' will be removed from the library. Continue?"
)

// The title in the question: whole, or its first and last characters with
// three dots between them.
func TestRemoveBookWords(t *testing.T) {
	tests := []struct {
		title string
		keep  int
		want  string // the words of the title, glued ones after a "+"
	}{
		{"War and Peace", 13, "'War and Peace'"},
		{"War and Peace", 99, "'War and Peace'"},
		{"War and Peace", 9, "'War a +... +eace'"},
		// no space next to the dots
		{"War and Peace", 8, "'War +... +eace'"},
		{"War and Peace", 7, "'War +... +ace'"},
		{"War and Peace", 12, "'War an +... +Peace'"},
		// a quote is not a word of its own
		{"War and Peace", 1, "'W +...'"},
		{"War and Peace", 0, "'...'"},
		{"Война и мир", 4, "'Во +... +ир'"},
		{"", 0, "''"},
	}
	for _, tt := range tests {
		var got []string
		for _, word := range questionWords(app.RemoveBookQuestion(tt.title), tt.keep) {
			switch {
			case !word.Title && word.Glued:
				t.Errorf("title %q, keep %d: %q is glued", tt.title, tt.keep, word.Text)
			case word.Title && word.Glued:
				got = append(got, "+"+word.Text)
			case word.Title:
				got = append(got, word.Text)
			}
		}
		if got := strings.Join(got, " "); got != tt.want {
			t.Errorf("title %q, keep %d: the title is %q, want %q", tt.title, tt.keep, got, tt.want)
		}
	}

	var all []string
	for _, word := range questionWords(app.RemoveBookQuestion("Bleak House"), 99) {
		all = append(all, word.Text)
	}
	if got, want := strings.Join(all, " "), confirmBefore+"Bleak House"+confirmAfter; got != want {
		t.Errorf("the question is %q, want %q", got, want)
	}
}

func TestWrapConfirmWords(t *testing.T) {
	// a word after a "+" is glued to the one before it
	words := func(text string) []Word {
		var words []Word
		for _, word := range strings.Fields(text) {
			glued := strings.HasPrefix(word, "+")
			words = append(words, Word{Text: strings.TrimPrefix(word, "+"), Glued: glued})
		}
		return words
	}
	tests := []struct {
		text  string
		width int
		want  string // the lines, with "|" between them
	}{
		{"", 10, ""},
		{"one", 10, "one"},
		{"one two", 7, "one two"},
		{"one two", 6, "one|two"},
		{"one two three four", 9, "one two|three|four"},
		{"one two three four", 10, "one two|three four"},
		// a word that is longer than a line: on lines of its own, and the
		// line of its last piece goes on
		{"a abcdefghij b", 4, "a|abcd|efgh|ij b"},
		{"abcdefgh", 4, "abcd|efgh"},
		{"abcdefgh i", 4, "abcd|efgh|i"},
		{"мир и война", 5, "мир и|война"},
		// glued words: no space between them, but a line can end there
		{"one +... +two", 9, "one...two"},
		{"one +... +two", 8, "one...|two"},
		{"four +... +two", 6, "four|...two"},
		{"four +... +two", 5, "four|...|two"},
		{"a one +... +two b", 6, "a one|...two|b"},
	}
	for _, tt := range tests {
		var lines []string
		for _, line := range wrapWords(words(tt.text), tt.width) {
			text := LineText(line)
			lines = append(lines, text)
			if got := LineLength(line); got != utf8.RuneCountInString(text) || got > tt.width {
				t.Errorf("%q in lines of %d: LineLength of %q = %d", tt.text, tt.width, text, got)
			}
		}
		if got := strings.Join(lines, "|"); got != tt.want {
			t.Errorf("%q in lines of %d: %q, want %q", tt.text, tt.width, got, tt.want)
		}
	}
}

// A question is whatever pieces the application gives: with spaces between
// them or without, with a title or without one, with more than one.
func TestConfirmWordsOfAnyQuestion(t *testing.T) {
	// the words, a title word in brackets, a glued one after a "+"
	shown := func(words []Word) string {
		var out []string
		for _, word := range words {
			text := word.Text
			if word.Title {
				text = "[" + text + "]"
			}
			if word.Glued {
				text = "+" + text
			}
			out = append(out, text)
		}
		return strings.Join(out, " ")
	}
	tests := []struct {
		name     string
		question []app.TextPart
		keep     int
		want     string
	}{
		{"nothing", nil, 0, ""},
		{"no title", []app.TextPart{{Text: "Remove the book?"}}, 0, "Remove the book?"},
		{"only spaces", []app.TextPart{{Text: " \n "}}, 0, ""},
		{
			"spaces in the pieces around the title",
			[]app.TextPart{{Text: "Remove "}, {Text: "'Emma'", Title: true}, {Text: " now?"}}, 4,
			"Remove ['Emma'] now?",
		},
		{
			"the space at one side only",
			[]app.TextPart{{Text: "Remove"}, {Text: " 'Emma'", Title: true}, {Text: " now?"}}, 99,
			"Remove ['Emma'] now?",
		},
		{
			// what follows a piece without a space goes on in the same word
			"no spaces between the pieces",
			[]app.TextPart{{Text: "Remove:"}, {Text: "'Emma'", Title: true}, {Text: "?"}}, 99,
			"Remove: +['Emma'] +?",
		},
		{
			"a line break between the pieces",
			[]app.TextPart{{Text: "Remove\n"}, {Text: "'Emma'", Title: true}, {Text: "\tnow?"}}, 99,
			"Remove ['Emma'] now?",
		},
		{
			"an empty piece between two",
			[]app.TextPart{{Text: "Remove"}, {Text: ""}, {Text: "'Emma'", Title: true}}, 99,
			"Remove +['Emma']",
		},
		{
			"a shortened title that is glued",
			[]app.TextPart{{Text: "Remove:"}, {Text: "'War and Peace'", Title: true}, {Text: "?"}}, 8,
			"Remove: +['War] +[...] +[eace'] +?",
		},
		{
			"a title shortened to its dots that is glued",
			[]app.TextPart{{Text: "Remove:"}, {Text: "'War and Peace'", Title: true}, {Text: "?"}}, 0,
			"Remove: +['...'] +?",
		},
		{
			// only the first title is shortened
			"two titles",
			[]app.TextPart{{Text: "'War and Peace'", Title: true}, {Text: " or "}, {Text: "'War and Peace'", Title: true}}, 2,
			"['W] +[...] +[e'] or ['War] [and] [Peace']",
		},
		{
			// also where the first one is shown whole
			"a short title and a long one",
			[]app.TextPart{{Text: "'Emma'", Title: true}, {Text: " or "}, {Text: "'War and Peace'", Title: true}}, 4,
			"['Emma'] or ['War] [and] [Peace']",
		},
		{
			// nothing around the title: its first and last character stay
			"a title without quotation marks",
			[]app.TextPart{{Text: "Remove "}, {Text: "Villette", Title: true}}, 2,
			"Remove [Vi] +[...] +[te]",
		},
		{"a title of one character", []app.TextPart{{Text: "X", Title: true}}, 0, "[X]"},
		{"a title of no character", []app.TextPart{{Text: "Remove "}, {Text: "", Title: true}, {Text: "?"}}, 0, "Remove ?"},
	}
	for _, tt := range tests {
		if got := shown(questionWords(tt.question, tt.keep)); got != tt.want {
			t.Errorf("%s, keep %d: the words are %q, want %q", tt.name, tt.keep, got, tt.want)
		}
	}
}

// The number of characters of a title that can be left out.
func TestTitleLength(t *testing.T) {
	tests := []struct {
		question []app.TextPart
		want     int
	}{
		{app.RemoveBookQuestion("Villette"), 8},
		{app.RemoveBookQuestion("War and Peace"), 13},
		{app.RemoveBookQuestion("  Bleak\n\tHouse "), 11},
		{app.RemoveBookQuestion("Война и мир"), 11},
		{app.RemoveBookQuestion(""), 0},
		{[]app.TextPart{{Text: "Remove the book?"}}, -1},
		{nil, -1},
	}
	for _, tt := range tests {
		if got := titleLength(tt.question); got != tt.want {
			t.Errorf("titleLength(%+v) = %d, want %d", tt.question, got, tt.want)
		}
	}
}

// A question without a title is laid out as it is: nothing is left out of
// words that are not a title, also where they do not fit.
func TestQuestionWithoutATitle(t *testing.T) {
	question := []app.TextPart{{Text: strings.Repeat("Remove the book? ", 12)}}
	layout := Question(question, 27, 17)
	var lines []string
	for _, line := range layout.Lines {
		lines = append(lines, LineText(line))
		if n := LineLength(line); n > layout.TextWidth {
			t.Errorf("the line %q is %d characters long, the text is %d wide", LineText(line), n, layout.TextWidth)
		}
	}
	if got, want := strings.Join(lines, " "), strings.TrimSpace(question[0].Text); got != want {
		t.Errorf("the question is %q, want %q", got, want)
	}
}

// Titles of 200 characters: one of words, one without a space.
var (
	longTitle   = strings.Repeat("The Extraordinarily Long Title of a Book. ", 5)[:200]
	longNoSpace = strings.Repeat("Pneumonoultramicroscopicsilicovolcanoconiosis", 5)[:200]
)

// The marks around the words of the title in a line that is written out for
// a test. No title of these tests has them.
const (
	titleBegins = "\u00ab"
	titleEnds   = "\u00bb"
)

// markedLayout is a layout with its lines written out: the words of each
// with a space between those that are not glued, and the title of the book
// between titleBegins and titleEnds. Every line opens and closes its own.
type markedLayout struct {
	X, Y, Width, Height int
	TextWidth           int
	Lines               []string
}

// markedLine writes a line out.
func markedLine(line []Word) string {
	var text strings.Builder
	inTitle := false
	for i, word := range line {
		if inTitle && !word.Title {
			text.WriteString(titleEnds)
			inTitle = false
		}
		if i > 0 && !word.Glued {
			text.WriteByte(' ')
		}
		if word.Title && !inTitle {
			text.WriteString(titleBegins)
			inTitle = true
		}
		text.WriteString(word.Text)
	}
	if inTitle {
		text.WriteString(titleEnds)
	}
	return text.String()
}

// markedRemoveBook is RemoveBook with the lines written out.
func markedRemoveBook(title string, termWidth, termHeight int) markedLayout {
	layout := RemoveBook(title, termWidth, termHeight)
	marked := markedLayout{X: layout.X, Y: layout.Y, Width: layout.Width, Height: layout.Height, TextWidth: layout.TextWidth}
	for _, line := range layout.Lines {
		marked.Lines = append(marked.Lines, markedLine(line))
		// what is written out is what a display shows
		if got, want := strings.NewReplacer(titleBegins, "", titleEnds, "").Replace(markedLine(line)), LineText(line); got != want {
			panic(fmt.Sprintf("the line %q is the text %q", got, want))
		}
	}
	return marked
}

// drawnConfirmLine returns what a display shows of a line that was written
// out: its characters, and for each of them whether it belongs to the title.
func drawnConfirmLine(t *testing.T, line string) (text string, inTitle []bool) {
	t.Helper()
	title := false
	for _, r := range line {
		switch string(r) {
		case titleBegins:
			if title {
				t.Fatalf("a title begins inside a title in the line %q", line)
			}
			title = true
		case titleEnds:
			if !title {
				t.Fatalf("a title ends outside a title in the line %q", line)
			}
			title = false
		default:
			text += string(r)
			inTitle = append(inTitle, title)
		}
	}
	if title {
		t.Fatalf("the title does not end in the line %q", line)
	}
	return text, inTitle
}

// drawnConfirm returns the lines of a layout as they are shown.
func drawnConfirm(t *testing.T, layout markedLayout) []string {
	t.Helper()
	var lines []string
	for _, line := range layout.Lines {
		text, _ := drawnConfirmLine(t, line)
		lines = append(lines, text)
	}
	return lines
}

func noSpaces(text string) string {
	return strings.Join(strings.Fields(text), "")
}

func TestRemoveBookLayout(t *testing.T) {
	tests := []struct {
		name          string
		title         string
		width, height int
		want          markedLayout
	}{
		{
			name: "the usual terminal", title: "Sample Book", width: 80, height: 24,
			want: markedLayout{X: 9, Y: 7, Width: 61, Height: 10, TextWidth: 57, Lines: []string{
				"Information about book «'Sample Book'» will be removed from",
				"the library. Continue?",
			}},
		},
		{
			name: "the smallest terminal of the program", title: "Villette", width: 27, height: 17,
			want: markedLayout{X: 1, Y: 2, Width: 24, Height: 12, TextWidth: 20, Lines: []string{
				"Information about",
				"book «'Villette'» will",
				"be removed from the",
				"library. Continue?",
			}},
		},
		{
			name: "40 columns", title: "Villette", width: 40, height: 20,
			want: markedLayout{X: 1, Y: 4, Width: 37, Height: 11, TextWidth: 33, Lines: []string{
				"Information about book «'Villette'»",
				"will be removed from the library.",
				"Continue?",
			}},
		},
		{
			// no wider than 60 characters of text, in the middle
			name: "a very large terminal", title: "Villette", width: 300, height: 80,
			want: markedLayout{X: 119, Y: 35, Width: 62, Height: 10, TextWidth: 58, Lines: []string{
				"Information about book «'Villette'» will be removed from the",
				"library. Continue?",
			}},
		},
		{
			// the title goes on in the next line
			name: "a title over two lines", title: "War and Peace", width: 40, height: 20,
			want: markedLayout{X: 2, Y: 4, Width: 35, Height: 11, TextWidth: 31, Lines: []string{
				"Information about book «'War and»",
				"«Peace'» will be removed from the",
				"library. Continue?",
			}},
		},
		{
			// characters are counted, not bytes
			name: "a Russian title", title: "Война и мир", width: 40, height: 20,
			want: markedLayout{X: 2, Y: 4, Width: 35, Height: 11, TextWidth: 31, Lines: []string{
				"Information about book «'Война и»",
				"«мир'» will be removed from the",
				"library. Continue?",
			}},
		},
		{
			// a character that takes two cells counts two (issue #49): the
			// first line has 33 cells, "will" would make it 38
			name: "a Chinese title", title: "紅樓夢", width: 40, height: 20,
			want: markedLayout{X: 1, Y: 4, Width: 37, Height: 11, TextWidth: 33, Lines: []string{
				"Information about book «'紅樓夢'»",
				"will be removed from the library.",
				"Continue?",
			}},
		},
		{
			// a combining mark takes no cell: the first line has the 34 cells
			// there is room for, and 36 characters
			name: "a title with combining marks", title: "Cafe\u0301 nai\u0308ve o\u0302", width: 40, height: 20,
			want: markedLayout{X: 1, Y: 4, Width: 38, Height: 11, TextWidth: 34, Lines: []string{
				"Information about book «'Cafe\u0301 nai\u0308ve»",
				"«o\u0302'» will be removed from the",
				"library. Continue?",
			}},
		},
		{
			// a word of wide characters that is longer than a line is cut
			// between two of them, where the next one would not fit: 33
			// cells, of 34
			name: "a long word of wide characters", title: strings.Repeat("宽字符", 12), width: 40, height: 20,
			want: markedLayout{X: 1, Y: 3, Width: 38, Height: 13, TextWidth: 34, Lines: []string{
				"Information about book",
				"«'宽字符宽字符宽字符宽字符宽字符宽»",
				"«字符宽字符宽字符宽字符宽字符宽字符»",
				"«宽字符'» will be removed from the",
				"library. Continue?",
			}},
		},
		{
			name: "no title", title: "", width: 80, height: 24,
			want: markedLayout{X: 8, Y: 7, Width: 63, Height: 10, TextWidth: 59, Lines: []string{
				"Information about book «''» will be removed from the library.",
				"Continue?",
			}},
		},
		{
			// a title is one line: spaces of any kind and number are one
			name: "a title with line breaks", title: "  Bleak\n\tHouse ", width: 80, height: 24,
			want: markedLayout{X: 9, Y: 7, Width: 61, Height: 10, TextWidth: 57, Lines: []string{
				"Information about book «'Bleak House'» will be removed from",
				"the library. Continue?",
			}},
		},
		{
			// seven lines are all there is room for: the middle of the
			// title is left out
			name: "a long title in the smallest terminal", title: longTitle, width: 27, height: 17,
			want: markedLayout{X: 1, Y: 1, Width: 25, Height: 15, TextWidth: 21, Lines: []string{
				"Information about",
				"book «'The»",
				"«Extraordinarily Long»",
				"«Tit...Extraordinarily»",
				"«Long Title o'» will be",
				"removed from the",
				"library. Continue?",
			}},
		},
		{
			name: "a long title where there is room for it", title: longTitle, width: 80, height: 24,
			want: markedLayout{X: 8, Y: 5, Width: 64, Height: 13, TextWidth: 60, Lines: []string{
				"Information about book «'The Extraordinarily Long Title of a»",
				"«Book. The Extraordinarily Long Title of a Book. The»",
				"«Extraordinarily Long Title of a Book. The Extraordinarily»",
				"«Long Title of a Book. The Extraordinarily Long Title o'» will",
				"be removed from the library. Continue?",
			}},
		},
		{
			// a word that is longer than a line is cut
			name: "a long word", title: longNoSpace[:70], width: 40, height: 20,
			want: markedLayout{X: 1, Y: 3, Width: 38, Height: 13, TextWidth: 34, Lines: []string{
				"Information about book",
				"«'Pneumonoultramicroscopicsilicovol»",
				"«canoconiosisPneumonoultramicroscop»",
				"«ics'» will be removed from the",
				"library. Continue?",
			}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := markedRemoveBook(tt.title, tt.width, tt.height)
			if got.X != tt.want.X || got.Y != tt.want.Y || got.Width != tt.want.Width ||
				got.Height != tt.want.Height || got.TextWidth != tt.want.TextWidth {
				t.Errorf("window %dx%d at %d,%d, text width %d; want %dx%d at %d,%d, text width %d",
					got.Width, got.Height, got.X, got.Y, got.TextWidth,
					tt.want.Width, tt.want.Height, tt.want.X, tt.want.Y, tt.want.TextWidth)
			}
			if !slices.Equal(got.Lines, tt.want.Lines) {
				t.Errorf("lines:\n%s\nwant:\n%s", strings.Join(got.Lines, "\n"), strings.Join(tt.want.Lines, "\n"))
			}
		})
	}
}

// checkconfirmLayout reports what is wrong with the confirmation for a title
// in a terminal of width x height cells, which is at least the smallest one.
func checkconfirmLayout(t *testing.T, title string, width, height int) {
	t.Helper()
	layout := markedRemoveBook(title, width, height)
	fail := func(format string, args ...any) {
		t.Helper()
		t.Errorf("%dx%d, title %q: %s\nwindow %dx%d at %d,%d:\n%s", width, height, title,
			fmt.Sprintf(format, args...), layout.Width, layout.Height, layout.X, layout.Y, strings.Join(layout.Lines, "\n"))
	}

	// The window: on the screen with a cell free at every edge, in the
	// middle, as large as the question and the buttons need.
	left, right := layout.X, width-layout.X-layout.Width
	top, bottom := layout.Y, height-layout.Y-layout.Height
	if left < 1 || right < 1 || top < 1 || bottom < 1 {
		fail("the window is not on the screen with a cell free at every edge")
	}
	if right-left < 0 || right-left > 1 || bottom-top < 0 || bottom-top > 1 {
		fail("the window is not in the middle")
	}
	if layout.Width != layout.TextWidth+4 || layout.Height != len(layout.Lines)+8 {
		fail("the window is not 4 cells wider than the text (%d) and 8 rows higher than the question (%d lines)",
			layout.TextWidth, len(layout.Lines))
	}
	if layout.TextWidth < MinTextWidth || layout.TextWidth > MaxTextWidth {
		fail("the text is %d cells wide, want %d to %d", layout.TextWidth, MinTextWidth, MaxTextWidth)
	}

	// The lines: none longer than the text is wide, one of them that long
	// unless the buttons need more, and no spaces but one between words.
	var text string
	var inTitle []bool
	longest := 0
	for i, line := range layout.Lines {
		lineText, lineInTitle := drawnConfirmLine(t, line)
		length := cells(lineText)
		if length == 0 || length > layout.TextWidth {
			fail("line %d is %d cells long, the text is %d wide", i, length, layout.TextWidth)
		}
		if strings.Join(strings.Fields(lineText), " ") != lineText {
			fail("line %d has spaces at an end or two in a row: %q", i, lineText)
		}
		prev := ' '
		for _, r := range lineText {
			if unicode.Is(unicode.Mn, r) && !unicode.IsLetter(prev) {
				fail("line %d has a combining mark split from its letter: %q", i, lineText)
			}
			prev = r
		}
		longest = max(longest, length)
		if i > 0 {
			text += " "
			inTitle = append(inTitle, false)
		}
		text += lineText
		inTitle = append(inTitle, lineInTitle...)
	}
	if longest != layout.TextWidth && layout.TextWidth != MinTextWidth {
		fail("the longest line is %d cells long, the text is %d wide", longest, layout.TextWidth)
	}

	// The question: the words around the title are whole, and the title is
	// there, whole or with three dots in place of its middle. A word of the
	// title that is longer than a line is cut, so the title is compared
	// without its spaces.
	if !strings.HasPrefix(text, confirmBefore) || !strings.HasSuffix(text, confirmAfter) ||
		len(text) < len(confirmBefore)+len(confirmAfter) {
		fail("the question is %q, want the title between %q and %q", text, confirmBefore, confirmAfter)
		return
	}
	shownAs := text[len(confirmBefore) : len(text)-len(confirmAfter)]
	shown, whole := noSpaces(shownAs), strings.Join(strings.Fields(title), " ")
	if shown != noSpaces(whole) && !isShortened(shown, noSpaces(whole)) {
		fail("the title is shown as %q", shownAs)
	}
	// No word is cut that fits into a line of any width, the first and the
	// last one with their quotes: the words on the screen, spaces and all,
	// are the words of the title.
	longestWord := 0
	for _, word := range strings.Fields(whole) {
		longestWord = max(longestWord, cells(word))
	}
	if longestWord+2 <= MinTextWidth && shownAs != whole && !isShortened(shownAs, whole) {
		fail("the title is shown as %q: a word is cut", shownAs)
	}

	// What is marked as the title: the title with its quotes, and nothing
	// else.
	var coloured, plain strings.Builder
	for i, r := range []rune(text) {
		if inTitle[i] {
			coloured.WriteRune(r)
		} else {
			plain.WriteRune(r)
		}
	}
	if got, want := noSpaces(coloured.String()), "'"+shown+"'"; got != want {
		fail("marked as the title: %q, want %q", got, want)
	}
	if got, want := noSpaces(plain.String()), noSpaces(strings.Trim(confirmBefore, "'")+strings.Trim(confirmAfter, "'")); got != want {
		fail("not marked as the title: %q, want %q", got, want)
	}
}

// isShortened tells whether shown is the beginning and the end of whole with
// three dots between them. A line may end before or after the dots, which
// is a space in shown.
func isShortened(shown, whole string) bool {
	for i := 0; i+3 <= len(shown); i++ {
		if shown[i:i+3] != "..." {
			continue
		}
		head, tail := strings.TrimSuffix(shown[:i], " "), strings.TrimPrefix(shown[i+3:], " ")
		if strings.HasPrefix(whole, head) && strings.HasSuffix(whole, tail) {
			return true
		}
	}
	return false
}

// confirmTitles are titles of every kind: none, short, of several words,
// outside ASCII, with what the first UI library of the program took for
// colour tags, and long, with spaces and without.
var confirmTitles = []string{
	"",
	"X",
	"Villette",
	"War and Peace",
	"Война и мир: роман в четырёх томах",
	"紅樓夢 and かな",
	"Cafe\u0301 nai\u0308ve o\u0302",
	strings.Repeat("e\u0301", 120),
	strings.Repeat("宽", 60),
	"Dots... in the title",
	"a <c:red> b < c <b:blue>d<",
	longTitle,
	longNoSpace,
	strings.Repeat("Ж", 200),
}

// endlessTitle does not fit into any terminal.
var endlessTitle = strings.Repeat("words without an end ", 500)

// The confirmation fits into every terminal from the smallest one on, with
// every title.
func TestRemoveBookConfirmFitsEveryTerminal(t *testing.T) {
	type size struct{ width, height int }
	var sizes []size
	// every size up to more than the usual ones, the smallest ones of the
	// confirmation and of the program among them
	for width := MinWidth; width <= 90; width++ {
		for height := MinHeight; height <= 30; height++ {
			sizes = append(sizes, size{width, height})
		}
	}
	// and large ones, also very wide and low or narrow and high
	sizes = append(sizes, size{120, 40}, size{200, 50}, size{300, 80},
		size{300, MinHeight}, size{MinWidth, 80}, size{27, 80}, size{300, 17})

	for _, title := range confirmTitles {
		for _, s := range sizes {
			checkconfirmLayout(t, title, s.width, s.height)
			if t.Failed() {
				return // one size says it; the others would say it again
			}
		}
	}

	for _, s := range []size{{MinWidth, MinHeight}, {27, 17}, {40, 20}, {80, 24}, {300, 80}} {
		checkconfirmLayout(t, endlessTitle, s.width, s.height)
	}
}

// A title is shown whole where there is room for it, and shortened only
// where there is not: 200 characters fit into the usual terminal and not
// into the smallest one.
func TestRemoveBookConfirmShortensOnlyWhenNeeded(t *testing.T) {
	for _, title := range []string{longTitle, longNoSpace} {
		whole := noSpaces(confirmBefore + title + confirmAfter)

		at80x24 := markedRemoveBook(title, 80, 24)
		if got := noSpaces(strings.Join(drawnConfirm(t, at80x24), "")); got != whole {
			t.Errorf("at 80x24 the question is\n%s\nwant the whole title", strings.Join(at80x24.Lines, "\n"))
		}

		at27x17 := markedRemoveBook(title, 27, 17)
		got := noSpaces(strings.Join(drawnConfirm(t, at27x17), ""))
		if got == whole || !strings.Contains(got, "...") {
			t.Errorf("at 27x17 the question is\n%s\nwant a shortened title", strings.Join(at27x17.Lines, "\n"))
		}
		// all the lines there is room for are used
		if len(at27x17.Lines) != 17-2-8 {
			t.Errorf("at 27x17 the question has %d lines, want %d:\n%s", len(at27x17.Lines), 17-2-8, strings.Join(at27x17.Lines, "\n"))
		}
		// the beginning and the end of the title are both there
		start, end := noSpaces(title)[:15], noSpaces(title)[len(noSpaces(title))-15:]
		if !strings.Contains(got, "'"+start) || !strings.Contains(got, end+"'") {
			t.Errorf("at 27x17 the question is\n%s\nwant the title to begin with %q and to end with %q",
				strings.Join(at27x17.Lines, "\n"), start, end)
		}
	}
}

// The smallest terminal the confirmation fits into has room for five lines
// of 17 characters. The words around the title need all five, and leave
// room for a few characters of the title. A smaller terminal gets the same
// answer.
func TestRemoveBookConfirmSmallestTerminal(t *testing.T) {
	smallest := markedRemoveBook(longNoSpace, MinWidth, MinHeight)
	want := markedLayout{X: 1, Y: 1, Width: MinWidth - 2, Height: MinHeight - 2, TextWidth: 17, Lines: []string{
		"Information about",
		"book «'Pneu...osc'»",
		"will be removed",
		"from the library.",
		"Continue?",
	}}
	if smallest.X != want.X || smallest.Y != want.Y || smallest.Width != want.Width || smallest.Height != want.Height ||
		smallest.TextWidth != want.TextWidth || !slices.Equal(smallest.Lines, want.Lines) {
		t.Errorf("in the smallest terminal: %+v\nwant: %+v", smallest, want)
	}

	for _, size := range []struct{ width, height int }{
		{MinWidth - 1, MinHeight - 1}, {10, 5}, {1, 1}, {0, 0}, {-3, -3},
	} {
		got := markedRemoveBook(longNoSpace, size.width, size.height)
		if got.X != smallest.X || got.Y != smallest.Y || got.Width != smallest.Width || got.Height != smallest.Height ||
			!slices.Equal(got.Lines, smallest.Lines) {
			t.Errorf("%dx%d: %+v\nwant what the smallest terminal gets: %+v", size.width, size.height, got, smallest)
		}
	}

	// one cell smaller in one direction only is the smallest in that one
	narrow := markedRemoveBook("Villette", MinWidth-1, 40)
	if want := markedRemoveBook("Villette", MinWidth, 40); narrow.Width != want.Width || narrow.Height != want.Height {
		t.Errorf("a narrower terminal: window %dx%d, want %dx%d", narrow.Width, narrow.Height, want.Width, want.Height)
	}
}

// What the first UI library of the program took for a colour tag (issue
// #93) is text in a title like any other.
func TestRemoveBookConfirmTitleWithTags(t *testing.T) {
	const title = "a <c:red>b< <b:blue> <t:> <"
	layout := markedRemoveBook(title, 120, 40)
	if got, want := strings.Join(drawnConfirm(t, layout), " "), confirmBefore+title+confirmAfter; got != want {
		t.Errorf("the question is drawn as %q, want %q", got, want)
	}
}

// The confirmation fits into every terminal the program shows its windows
// in.
func TestMinTerminalSizeFitsTheConfirmation(t *testing.T) {
	if app.MinTerminalWidth < MinWidth || app.MinTerminalHeight < MinHeight {
		t.Errorf("the smallest terminal is %dx%d, the confirmation needs %dx%d",
			app.MinTerminalWidth, app.MinTerminalHeight, MinWidth, MinHeight)
	}
}

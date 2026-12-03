package fb2text

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/harleypig/termreader/internal/testsupport"
)

// The marks of a line carried on its rows (#191): each row says which of
// its characters carry which mark, after wrapping, justifying, indenting
// and framing, and nothing else of the row changes.

// on returns a mark of kind on the first part of text that is part.
func on(text, part string, kind MarkKind) Mark {
	start := strings.Index(text, part)
	if start < 0 {
		panic(fmt.Sprintf("%q is not in %q", part, text))
	}
	return Mark{Span: Span{start, start + len(part)}, Kind: kind}
}

// shownMarks writes the marks of every row that has any as
// "row: kind|text|", the text being the characters of the row the mark
// covers, between bars so that a space at an end shows.
func shownMarks(rows []Row) []string {
	var out []string
	for i, r := range rows {
		chars := []rune(r.Text)
		for _, m := range r.Marks {
			text := "outside the row"
			if m.Start >= 0 && m.Start <= m.End && m.End <= len(chars) {
				text = string(chars[m.Start:m.End])
			}
			out = append(out, fmt.Sprintf("%d: %s|%s|", i, m.Kind, text))
		}
	}
	return out
}

// wantMarks returns the marks the rows of lines are to carry, found another
// way than FormatLayout finds them: each character of a row is matched to
// the character of its line it shows, as the search matches them, and a
// space the formatting added between two characters of one mark is in that
// mark. Each row gets, in the order of the line's marks, the characters in
// each mark. It is slow, and only for tests.
func wantMarks(lines []Line, rows []Row) [][]RowMark {
	out := make([][]RowMark, len(rows))
	for i, r := range rows {
		line := lines[r.Line]
		if r.Frame.IsRule() || len(line.Marks) == 0 {
			continue
		}
		text := []rune(line.Text)
		chars := matchChars(r, text)
		for _, m := range line.Marks {
			start := utf8.RuneCountInString(line.Text[:max(min(m.Start, len(line.Text)), 0)])
			end := utf8.RuneCountInString(line.Text[:max(min(m.End, len(line.Text)), 0)])
			in := func(k int) bool { return chars[k] >= start && chars[k] < end }
			first, last := -1, -1
			for k := range chars {
				if chars[k] >= 0 && in(k) {
					if first < 0 {
						first = k
					}
					last = k
				}
			}
			if first < 0 {
				continue
			}
			out[i] = append(out[i], RowMark{Start: first, End: last + 1, Kind: m.Kind, Name: m.Name})
		}
	}
	return out
}

// matchChars returns for each character of the text of row the character of
// text, the text of its line, that it shows, or -1 for a space the
// formatting added.
func matchChars(row Row, text []rune) []int {
	shown := []rune(row.Text)
	chars := make([]int, len(shown))
	at := row.Offset
	for i, r := range shown {
		chars[i] = -1
		if at < len(text) && text[at] == r {
			chars[i] = at
			at++
			continue
		}
		if r == ' ' {
			continue
		}
		for at < len(text) && text[at] == ' ' {
			at++
		}
		if at < len(text) && text[at] == r {
			chars[i] = at
			at++
		}
	}
	return chars
}

// checkMarks fails the test where the marks of rows are not those
// wantMarks finds.
func checkMarks(t *testing.T, what string, lines []Line, rows []Row) {
	t.Helper()
	want := wantMarks(lines, rows)
	for i, r := range rows {
		if !reflect.DeepEqual(r.Marks, want[i]) {
			t.Errorf("%s: row %d %q: marks %v, want %v", what, i, r.Text, r.Marks, want[i])
		}
	}
}

// A mark covers its words in the row, past the indent of a paragraph, and
// overlapping marks are both kept: bold inside italic is both.
func TestRowMarksOfAParagraph(t *testing.T) {
	text := "Some quiet words and a loud one."
	line := Line{Text: text, Marks: []Mark{
		on(text, "quiet words and a loud", Italic),
		on(text, "words and", Underlined),
		on(text, "loud", Bold),
	}}
	rows := layoutRows(t, []Line{line}, Layout{Width: 60})
	got := shownMarks(rows)
	want := []string{"0: italic|quiet words and a loud|", "0: underlined|words and|", "0: bold|loud|"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("marks %q, want %q", got, want)
	}
	if rows[0].Marks[0].Start != len(paragraphIndent)+len("Some ") {
		t.Errorf("italic begins at %d, want past the indent", rows[0].Marks[0].Start)
	}
}

// A mark that goes on past the end of a row goes on at the start of the
// next, without the spaces where the row ended.
func TestRowMarksWrap(t *testing.T) {
	text := "aaaa bbbb cccc dddd eeee ffff gggg hhhh"
	line := Line{Text: text, Marks: []Mark{on(text, "cccc dddd eeee ffff gggg", Struck)}}
	rows := layoutRows(t, []Line{line}, Layout{Width: MinWidth})
	got := shownMarks(rows)
	want := []string{"0: struck|cccc|", "1: struck|dddd eeee ffff gggg|"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows %q: marks %q, want %q", rowTexts(rows), got, want)
	}
}

// rowTexts returns the texts of rows.
func rowTexts(rows []Row) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Text
	}
	return out
}

// The spaces justification adds between two words of one mark are in it,
// so an underline runs on unbroken; at the edge of a mark they are not.
func TestRowMarksJustified(t *testing.T) {
	text := "aa bb cc dd eeeeeeeeeeee ff"
	line := Line{Text: text, Marks: []Mark{
		on(text, "bb cc", Underlined),
		on(text, "dd", Struck),
	}}
	rows := layoutRows(t, []Line{line}, Layout{Width: MinWidth, Justify: true})
	if len([]rune(rows[0].Text)) != MinWidth || !strings.Contains(rows[0].Text, "  ") {
		t.Fatalf("the first row %q is not stretched", rows[0].Text)
	}
	got := shownMarks(rows)
	if len(got) != 2 || !strings.HasPrefix(got[0], "0: underlined|bb  ") || !strings.HasSuffix(got[0], " cc|") ||
		got[1] != "0: struck|dd|" {
		t.Errorf("row %q: marks %q, want the underline over bb, every space after it and cc, and dd alone", rows[0].Text, got)
	}
	checkMarks(t, "justified", []Line{line}, rows)
}

// A mark of a line in a box: the same characters of the text, as the box's
// side and margin are no text of the row; with space between paragraphs
// and a margin, a row of space carries nothing.
func TestRowMarksInABox(t *testing.T) {
	text := "Inside the box a word is marked and goes on over the rows."
	mark := on(text, "word is marked and goes on over", Code)
	lines := []Line{
		{Text: "Before."},
		{Text: text, Box: InBox | BoxStart, Marks: []Mark{mark}},
		{Text: "Second " + text, Box: InBox | BoxEnd, Marks: []Mark{{Span: Span{mark.Start + 7, mark.End + 7}, Kind: Code}}},
		{Text: text, Marks: []Mark{mark}},
	}
	for _, layout := range []Layout{
		{Width: 40}, {Width: 40, Justify: true}, {Width: 40, Space: 2, BoxMargin: 4},
		{Width: 40, Justify: true, Space: 1, BoxMargin: 3}, {Width: MinWidth + 2, Space: 1},
	} {
		rows := layoutRows(t, lines, layout)
		what := fmt.Sprintf("%+v", layout)
		checkMarks(t, what, lines, rows)
		framed := 0
		for _, r := range rows {
			if r.Frame.IsRule() && r.Marks != nil {
				t.Errorf("%s: a row without text has marks %v", what, r.Marks)
			}
			if r.Frame == FrameText && r.Marks != nil {
				framed++
			}
		}
		if layout.Width == 40 && framed == 0 {
			t.Errorf("%s: no row in the box has a mark", what)
		}
	}
}

// A title is centred and an epigraph shifted: the spaces that do it are in
// no mark. A long epigraph is cut into rows like a paragraph.
func TestRowMarksTitleAndEpigraph(t *testing.T) {
	title := "A marked title"
	short := "Short epigraph"
	long := "A long epigraph that does not fit the width and is cut into rows"
	lines := []Line{
		{Kind: Title, Text: title, Marks: []Mark{on(title, "marked", Bold)}},
		{Kind: Epigraph, Text: short, Marks: []Mark{on(short, "Short", Italic)}},
		{Kind: SectionStart},
		{Kind: Epigraph, Text: long, Marks: []Mark{on(long, "does not fit the width and is cut", Italic)}},
		{Kind: Title, Text: long, Marks: []Mark{on(long, "epigraph that does not fit the width", Bold)}},
	}
	for _, justify := range []bool{false, true} {
		rows := layoutRows(t, lines, Layout{Width: 30, Justify: justify})
		checkMarks(t, fmt.Sprint("justify ", justify), lines, rows)
		got := shownMarks(rows)
		if got[0] != "0: bold|marked|" || got[1] != "1: italic|Short|" {
			t.Errorf("justify %v: marks %q, want the title's and the short epigraph's first", justify, got)
		}
	}
}

// Characters that take two cells, or none, are one character each: a mark
// counts characters, as the display does where it draws them.
func TestRowMarksCountCharacters(t *testing.T) {
	text := "中文没有空格所以一行写满就在字之间断开中文没有空格所以一行写满"
	combining := "café au lait, crème brûlée"
	lines := []Line{
		{Text: text, Marks: []Mark{on(text, "所以一行写满就在字之间断开中文没", Italic)}},
		{Text: combining, Marks: []Mark{on(combining, "crème", Bold)}},
	}
	rows := layoutRows(t, lines, Layout{Width: MinWidth})
	checkMarks(t, "wide", lines, rows)
	if got := shownMarks(rows); !strings.Contains(strings.Join(got, "\n"), "bold|crème|") {
		t.Errorf("marks %q, want the bold word with its combining mark", got)
	}
}

// A parser may get a mark wrong: one outside the text, empty, backwards,
// or out of order is cut to the text or left out, and nothing panics.
func TestRowMarksLenient(t *testing.T) {
	text := "one two three four"
	line := Line{Text: text, Marks: []Mark{
		on(text, "three", Bold),
		{Span: Span{-5, 3}, Kind: Italic},
		{Span: Span{8, 8}, Kind: Struck},
		{Span: Span{9, 4}, Kind: Struck},
		{Span: Span{14, 400}, Kind: Code},
	}}
	rows := layoutRows(t, []Line{line}, Layout{Width: 40})
	got := shownMarks(rows)
	want := []string{"0: italic|one|", "0: bold|three|", "0: code|four|"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("marks %q, want %q", got, want)
	}
}

// The marks change nothing else of a row: the rows of a book with its
// marks are those of the same book without them, but for Marks, at every
// layout. Goes red if a mark moves a row's text or its place.
func TestRowMarksChangeNothingElse(t *testing.T) {
	marked := benchBookMarks(20_000)
	plain := make([]Line, len(marked))
	copy(plain, marked)
	for i := range plain {
		plain[i].Marks = nil
	}
	for _, layout := range []Layout{{Width: 40}, {Width: 78, Justify: true}, {Width: 50, Justify: true, Space: 2, BoxMargin: 2}} {
		with, without := layoutRows(t, marked, layout), layoutRows(t, plain, layout)
		if len(with) != len(without) {
			t.Fatalf("%+v: %d rows with marks, %d without", layout, len(with), len(without))
		}
		some := false
		for i := range with {
			some = some || with[i].Marks != nil
			r := with[i]
			r.Marks = nil
			if !reflect.DeepEqual(r, without[i]) {
				t.Fatalf("%+v: row %d %+v with marks, %+v without", layout, i, r, without[i])
			}
		}
		if !some {
			t.Errorf("%+v: no row has a mark", layout)
		}
		checkMarks(t, fmt.Sprintf("%+v", layout), marked, with)
	}
}

// Every kind of test book, read by its parser, at three layouts: the marks
// on its rows are those wantMarks finds.
func TestRowMarksOfEveryKind(t *testing.T) {
	for _, kind := range testsupport.Kinds {
		if kind.Format != testsupport.FB2Format || kind.Outcome == testsupport.Refused || testsupport.NotRead[kind.Name] != "" {
			continue
		}
		built := testsupport.BuildKind(t, kind.Name)
		path := testsupport.TempFile(t, built.Name, built.Data)
		_, lines, _ := ParseBook(path, true)
		for _, layout := range []Layout{{Width: MinWidth}, {Width: 33, Justify: true, Space: 1}, {Width: 70, Justify: true, BoxMargin: 3}} {
			checkMarks(t, kind.Name+fmt.Sprintf(" %+v", layout), lines, layoutRows(t, lines, layout))
		}
	}
}

// Formatting a line with thousands of marks grows with the line, not with
// its marks times its rows. Goes red if every row looks at every mark.
func TestRowMarksGrowth(t *testing.T) {
	growth := testsupport.Growth(t, 20_000, func(n int) func() {
		lines := []Line{manyMarksLine(n)}
		return func() {
			if _, err := FormatRows(lines, 40, true); err != nil {
				t.Fatal(err)
			}
		}
	})
	if growth > testsupport.LinearBound {
		t.Errorf("4 times the marks took %.1f times as long, want at most %d", growth, testsupport.LinearBound)
	}
}

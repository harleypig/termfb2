package fb2text

import (
	"fmt"
	"strings"
	"testing"
)

// formatted formats lines and fails the test on an error.
func formatted(t *testing.T, lines []Line, width int, justify bool) []string {
	t.Helper()
	got, err := FormatBook(lines, width, justify)
	if err != nil {
		t.Fatalf("width %d: %v", width, err)
	}
	return got
}

// checkRows compares formatted rows with the rows wanted.
func checkRows(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") || len(got) != len(want) {
		t.Errorf("rows:\n%q\nwant:\n%q", got, want)
	}
}

// An empty line is an empty row, not a row of spaces, wherever it is.
func TestEmptyLineIsEmpty(t *testing.T) {
	tests := []struct {
		name  string
		lines []Line
		want  []string
	}{
		{"between paragraphs", []Line{{Text: "One."}, {Kind: EmptyLine}, {Text: "Two."}}, []string{"  One.", "", "  Two."}},
		{"first", []Line{{Kind: EmptyLine}, {Text: "One."}}, []string{"", "  One."}},
		{"in an epigraph", []Line{{Kind: Epigraph, Text: "Words."}, {Kind: EmptyLine}, {Kind: EpigraphAuthor, Text: "Somebody"}}, []string{
			strings.Repeat(" ", 32) + "Words.", "", strings.Repeat(" ", 32) + "Somebody",
		}},
	}
	for _, tt := range tests {
		for _, justify := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s justify %v", tt.name, justify), func(t *testing.T) {
				checkRows(t, formatted(t, tt.lines, 40, justify), tt.want...)
			})
		}
	}
}

// A book that begins with a section has no empty row before its first
// text, as an FB2 book with a section first and every EPUB book give it.
// The empty row of every later section stays.
func TestNoEmptyRowAtTheStart(t *testing.T) {
	tests := []struct {
		name  string
		lines []Line
		want  []string
	}{
		{"FB2 book with a section first", []Line{
			{Kind: SectionStart}, {Kind: Title, Text: "One"}, {Text: "Text."},
			{Kind: SectionStart}, {Kind: Title, Text: "Two"}, {Text: "More."},
		}, []string{"         One          ", "  Text.", "", "         Two          ", "  More."}},
		{"EPUB book: a section for each document", []Line{
			{Kind: SectionStart}, {Text: "First document."},
			{Kind: SectionStart}, {Text: "Second document."},
		}, []string{"  First document.", "", "  Second document."}},
		{"book with text before its first section", []Line{
			{Kind: Title, Text: "Book"}, {Kind: SectionStart}, {Text: "Text."},
		}, []string{"         Book         ", "", "  Text."}},
		{"two sections at the start", []Line{
			{Kind: SectionStart}, {Kind: SectionStart}, {Text: "Text."},
		}, []string{"  Text."}},
		{"empty line before the first section", []Line{
			{Kind: EmptyLine}, {Kind: SectionStart}, {Text: "Text."},
		}, []string{"", "", "  Text."}},
		{"nothing but a section", []Line{{Kind: SectionStart}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkRows(t, formatted(t, tt.lines, 22, false), tt.want...)
		})
	}
}

// Text outside ASCII is measured in cells, not in bytes: a Russian title
// that fits is centred, a short paragraph is indented, and an epigraph ends
// at the right edge.
func TestFormatBookCyrillic(t *testing.T) {
	lines := []Line{
		{Kind: Title, Text: "Глава четвёртая"},
		{Kind: Epigraph, Text: "Короткий эпиграф."},
		{Kind: EpigraphAuthor, Text: "Автор"},
		{Text: "Короткий абзац."},
	}
	checkRows(t, formatted(t, lines, 25, false),
		"     Глава четвёртая     ",
		"        Короткий эпиграф.",
		"        Автор",
		"  Короткий абзац.",
	)
}

// A title of wide characters is centred by the cells it takes.
func TestWideTitleIsCentredByCells(t *testing.T) {
	checkRows(t, formatted(t, []Line{{Kind: Title, Text: "中文标题"}}, 20, false), "      中文标题      ")
	checkRows(t, formatted(t, []Line{{Kind: Title, Text: "中文标题"}}, 21, false), "      中文标题       ")
}

// checkWidth fails the test for a row that takes more cells than width.
func checkWidth(t *testing.T, rows []string, width int) {
	t.Helper()
	for i, row := range rows {
		if w := cellsOf(row, TerminalCells); w > width {
			t.Errorf("row %d %q takes %d cells, more than %d", i+1, row, w, width)
		}
	}
}

// A title too long for one row is broken at its spaces into rows no wider
// than the width, counting the space that joins each word, and is not
// stretched. It used to be one cell too wide at width 30, and with
// justification off its row before the last was stretched.
func TestLongTitleRows(t *testing.T) {
	title := []Line{{Kind: Title, Text: "The Golden Sample: a title that is rather longer than a narrow terminal is wide"}}
	for _, justify := range []bool{false, true} {
		got := formatted(t, title, 30, justify)
		checkRows(t, got, "The Golden Sample: a title", "that is rather longer than a", "narrow terminal is wide")
	}

	// in cells: a title of wide characters that does not fit
	got := formatted(t, []Line{{Kind: Title, Text: "中文标题中文标题 中文标题"}}, 20, false)
	checkRows(t, got, "中文标题中文标题", "中文标题")
}

// With justification off no row of an epigraph is stretched: the name of a
// long author used to be when the epigraph took two thirds of the width.
// With it on, every row of a line of the epigraph but its last fills the
// two thirds.
func TestEpigraphAuthorIsNotStretched(t *testing.T) {
	lines := []Line{
		{Kind: Epigraph, Text: "An epigraph that is so long that it cannot fit into a single line of a narrow terminal and therefore has to be wrapped onto several lines."},
		{Kind: EpigraphAuthor, Text: "A Very Talkative Author"},
	}
	shift := strings.Repeat(" ", 10)

	got := formatted(t, lines, 30, false)
	checkRows(t, got,
		shift+"An epigraph that is",
		shift+"so long that it",
		shift+"cannot fit into a",
		shift+"single line of a",
		shift+"narrow terminal and",
		shift+"therefore has to be",
		shift+"wrapped onto several",
		shift+"lines.",
		shift+"A Very Talkative",
		shift+"Author",
	)

	got = formatted(t, lines, 30, true)
	checkWidth(t, got, 30)
	for i, row := range got {
		last := i == 7 || i == 9
		if w := cellsOf(row, TerminalCells); !last && w != 30 {
			t.Errorf("justified row %d %q takes %d cells, want 30", i+1, row, w)
		}
		if last && strings.Contains(strings.TrimLeft(row, " "), "  ") {
			t.Errorf("the last row of a line is stretched: %q", row)
		}
	}
}

// An epigraph whose longest line is exactly as wide as the window ends at
// its right edge like any epigraph that fits; it used to be broken into the
// right two thirds.
func TestEpigraphAsWideAsTheWindow(t *testing.T) {
	lines := []Line{
		{Kind: Epigraph, Text: "Twenty-five cells, really"},
		{Kind: EpigraphAuthor, Text: "Somebody"},
	}
	checkRows(t, formatted(t, lines, 25, false), "Twenty-five cells, really", "Somebody")
	checkRows(t, formatted(t, lines, 26, false), " Twenty-five cells, really", " Somebody")
}

// A paragraph is broken into rows no wider than the width, measured in
// cells; its first row, and only that, begins with the indent; with
// justification off no row is stretched. Each case is a defect of the old
// formatter (#49).
func TestParagraphRows(t *testing.T) {
	const (
		fox  = "The quick brown fox jumps over the lazy dog, and then keeps running through the forest until the paragraph is long enough to need wrapping at any sensible terminal width."
		link = "A second paragraph with emphasised and strong words, a link[1] to a note, and a line break in the source."
		long = "Averyveryveryverylongwordwithoutanyspacesatallthatiswiderthananynarrowterminalcouldeverbe and then some more words"
	)
	tests := []struct {
		name  string
		text  string
		width int
		want  []string
	}{
		{"the space that joins a word counts (the last row was one too wide)", fox, 30, []string{
			"  The quick brown fox jumps",
			"over the lazy dog, and then",
			"keeps running through the",
			"forest until the paragraph is",
			"long enough to need wrapping",
			"at any sensible terminal",
			"width.",
		}},
		{"a row uses its last cell (the indent was counted on every row)", link, 30, []string{
			"  A second paragraph with",
			"emphasised and strong words, a",
			"link[1] to a note, and a line",
			"break in the source.",
		}},
		{"wide characters are wrapped by cells", strings.Repeat("中文", 15), 20, []string{
			"  中文中文中文中文中",
			"文中文中文中文中文中",
			"文中文中文中文中文中",
			"文",
		}},
		{"not stretched with justification off, and the indent stays", "The only paragraph of a book whose author has no first name.", 58, []string{
			"  The only paragraph of a book whose author has no first",
			"name.",
		}},
		{"no empty row before a first word wider than a row", long, 30, []string{
			"  Averyveryveryverylongwordwit",
			"houtanyspacesatallthatiswidert",
			"hananynarrowterminalcouldeverb",
			"e and then some more words",
		}},
		{"a paragraph that fits but not with its indent is wrapped, with it", "A paragraph of fifty-five characters, which fits in 56.", 56, []string{
			"  A paragraph of fifty-five characters, which fits in",
			"56.",
		}},
		{"a paragraph that fits with its indent is one row", "A paragraph of fifty-five characters, which fits in 56.", 57, []string{
			"  A paragraph of fifty-five characters, which fits in 56.",
		}},
		{"a paragraph of spaces only is an empty row", "   ", 20, []string{""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatted(t, []Line{{Text: tt.text}}, tt.width, false)
			checkRows(t, got, tt.want...)
			checkWidth(t, got, tt.width)
		})
	}
}

// With justification on, every row of a paragraph but the last fills the
// width, its first row together with the indent, and the last is left as
// it is.
func TestParagraphJustified(t *testing.T) {
	text := "The quick brown fox jumps over the lazy dog, and then keeps running through the forest."
	got := formatted(t, []Line{{Text: text}}, 30, true)
	if len(got) < 3 {
		t.Fatalf("%d rows: %q", len(got), got)
	}
	if !strings.HasPrefix(got[0], "  T") {
		t.Errorf("first row %q has not the indent", got[0])
	}
	for i, row := range got[:len(got)-1] {
		if w := cellsOf(row, TerminalCells); w != 30 {
			t.Errorf("row %d %q takes %d cells, want 30", i+1, row, w)
		}
	}
	if last := got[len(got)-1]; strings.Contains(last, "  ") {
		t.Errorf("the last row %q is stretched", last)
	}
	if strings.Join(strings.Fields(strings.Join(got, " ")), " ") != text {
		t.Errorf("the words changed: %q", got)
	}
}

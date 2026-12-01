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

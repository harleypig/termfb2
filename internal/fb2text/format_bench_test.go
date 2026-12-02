package fb2text

import (
	"strings"
	"testing"
)

// benchBook returns the lines of a made-up book of about size bytes of
// text: sections with a title, an epigraph, an empty line and paragraphs of
// Latin, Cyrillic and Chinese text, as a parser gives them.
func benchBook(size int) []Line {
	latin := strings.Repeat("The quick brown fox jumps over the lazy dog, and then some. ", 12)
	cyrillic := strings.Repeat("Съешь же ещё этих мягких французских булок, да выпей чаю. ", 8)
	chinese := strings.Repeat("中文没有空格所以一行写满就在字之间断开", 10)
	section := []Line{
		{Kind: SectionStart},
		{Kind: Title, Text: "Chapter of the made-up book"},
		{Kind: Epigraph, Text: "A short epigraph, on one line."},
		{Kind: EpigraphAuthor, Text: "Somebody"},
		{Kind: EmptyLine},
		{Kind: Paragraph, Text: strings.TrimSpace(latin)},
		{Kind: Paragraph, Text: strings.TrimSpace(cyrillic)},
		{Kind: Paragraph, Text: chinese},
		{Kind: Paragraph, Text: "A short paragraph."},
	}
	sectionSize := 0
	for _, line := range section {
		sectionSize += len(line.Text)
	}

	var lines []Line
	for total := 0; total < size; total += sectionSize {
		lines = append(lines, section...)
	}
	return lines
}

// BenchmarkFormatBook formats a book of about 5 MB of text at the width of
// an 80 column terminal, with justification on.
func BenchmarkFormatBook(b *testing.B) {
	lines := benchBook(5 << 20)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := FormatBook(lines, 78, true); err != nil {
			b.Fatal(err)
		}
	}
}

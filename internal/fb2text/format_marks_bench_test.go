package fb2text

import (
	"strings"
	"testing"
)

// manyMarksLine returns a paragraph of words words, each word marked: every
// word italic, every third bold inside it, and one mark of underline over
// the whole paragraph, so that marks nest, overlap and run over many rows.
func manyMarksLine(words int) Line {
	var text strings.Builder
	var marks []Mark
	for i := range words {
		if i > 0 {
			text.WriteByte(' ')
		}
		start := text.Len()
		text.WriteString("word")
		marks = append(marks, Mark{Span: Span{start, text.Len()}, Kind: Italic})
		if i%3 == 0 {
			marks = append(marks, Mark{Span: Span{start, start + 2}, Kind: Bold})
		}
	}
	all := Mark{Span: Span{0, text.Len()}, Kind: Underlined}
	return Line{Kind: Paragraph, Text: text.String(), Marks: append([]Mark{all}, marks...)}
}

// benchBookMarks is benchBook with marks on every paragraph that has words
// separated by spaces: every second word emphasised, every fifth strong
// inside it.
func benchBookMarks(size int) []Line {
	lines := benchBook(size)
	for i := range lines {
		if lines[i].Kind != Paragraph {
			continue
		}
		text := lines[i].Text
		var marks []Mark
		word := 0
		for start := 0; start < len(text); {
			end := strings.IndexByte(text[start:], ' ')
			if end < 0 {
				end = len(text)
			} else {
				end += start
			}
			if word%2 == 0 && end > start {
				marks = append(marks, Mark{Span: Span{start, end}, Kind: Emphasised})
				if word%5 == 0 {
					marks = append(marks, Mark{Span: Span{start, end}, Kind: Strong})
				}
			}
			word++
			start = end + 1
		}
		lines[i].Marks = marks
	}
	return lines
}

// BenchmarkFormatBookMarks is BenchmarkFormatBook on a book whose paragraphs
// carry marks on every second word.
func BenchmarkFormatBookMarks(b *testing.B) {
	lines := benchBookMarks(5 << 20)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := FormatRows(lines, 78, true); err != nil {
			b.Fatal(err)
		}
	}
}

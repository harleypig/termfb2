package app

import (
	"fmt"
	"testing"

	"github.com/harleypig/termreader/internal/common"
	fbutils "github.com/harleypig/termreader/internal/fb2text"
)

// The mark of a place (issue #173). Its definition is saved in every
// library and last file, so the values here must never change: a test that
// turns red here is a change that breaks every place saved before it.

func TestTextMarkKnownValues(t *testing.T) {
	tests := []struct{ text, want string }{
		{"Chapter 1", "3178a647e0f2bcd2"},
		// white space of every kind, at the ends and inside, is one space
		{"  Some   words,\tand\nmore.  ", "385fbbef23636da3"},
		{"Some words, and more.", "385fbbef23636da3"},
		// a no-break space is white space as well
		{"a b", "c8687a08aa5d6ed2"},
		{"a b", "c8687a08aa5d6ed2"},
		// the bytes of the text in UTF-8; no Unicode normalisation
		{"Ünïcødé — “quoted”", "2bd404d4c0e65e6b"},
		{"* * *", "109510644bb4c21f"},
		{"", ""},
		{" \t\n", ""},
	}
	for _, tt := range tests {
		if got := textMark(tt.text); got != tt.want {
			t.Errorf("textMark(%q) = %q, want %q", tt.text, got, tt.want)
		}
	}
}

// paragraphs returns the lines of a book with these texts; "" is an empty
// line.
func paragraphs(texts ...string) []fbutils.Line {
	lines := make([]fbutils.Line, len(texts))
	for i, text := range texts {
		lines[i] = fbutils.Line{Kind: fbutils.Paragraph, Text: text}
		if text == "" {
			lines[i].Kind = fbutils.EmptyLine
		}
	}
	return lines
}

func TestPlaceMark(t *testing.T) {
	lines := paragraphs("Chapter 1", "", "* * *", "Some words, and more.")
	tests := []struct {
		line int
		want string
	}{
		{0, "3178a647e0f2bcd2..109510644bb4c21f"},
		{1, ".3178a647e0f2bcd2.109510644bb4c21f"},
		{2, "109510644bb4c21f.3178a647e0f2bcd2.385fbbef23636da3"},
		{3, "385fbbef23636da3.109510644bb4c21f."},
		{4, ""},
		{-1, ""},
	}
	for _, tt := range tests {
		if got := placeMark(lines, tt.line); got != tt.want {
			t.Errorf("placeMark(line %d) = %q, want %q", tt.line, got, tt.want)
		}
	}
}

// numberedTexts returns n paragraphs of text of their own, "<name> 1" and on.
func numberedTexts(name string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("%s %d", name, i+1)
	}
	return out
}

func concat(parts ...[]string) []string {
	var out []string
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func TestFollowMark(t *testing.T) {
	old := paragraphs(concat(numberedTexts("front", 3), numberedTexts("text", 20))...)
	// the place: a character of "text 10", line 12 of the old book
	saved := common.Place{Paragraph: 12, Offset: 4, Mark: placeMark(old, 12)}

	tests := []struct {
		name  string
		lines []string
		want  common.Place
		moved bool
	}{
		{"the same book", concat(numberedTexts("front", 3), numberedTexts("text", 20)), saved, false},
		{"a chapter more", concat(numberedTexts("front", 3), numberedTexts("text", 20), numberedTexts("more", 10)), saved, false},
		{"a paragraph added before", concat(numberedTexts("front", 4), numberedTexts("text", 20)), common.Place{Paragraph: 13, Offset: 4}, true},
		{"a paragraph removed before", concat(numberedTexts("front", 2), numberedTexts("text", 20)), common.Place{Paragraph: 11, Offset: 4}, true},
		{"many paragraphs added before", concat(numberedTexts("front", 300), numberedTexts("text", 20)), common.Place{Paragraph: 309, Offset: 4}, true},
		{
			"the paragraph of the place corrected",
			concat(numberedTexts("front", 4), numberedTexts("text", 9), []string{"text ten, corrected"}, numberedTexts("rest", 10)),
			common.Place{Paragraph: 13, Offset: 4}, true,
		},
		{
			"the paragraph of the place corrected, and its neighbour before",
			concat(numberedTexts("front", 4), numberedTexts("text", 8), []string{"text 9, corrected", "text ten, corrected", "text 11"}, numberedTexts("rest", 9)),
			common.Place{Paragraph: 13, Offset: 4}, true,
		},
		{
			"the paragraph of the place corrected to one shorter than the offset",
			concat(numberedTexts("front", 3), numberedTexts("text", 9), []string{"x"}, []string{"text 11"}),
			common.Place{Paragraph: 12, Offset: 1}, true,
		},
		{"the text gone from the book", numberedTexts("other", 30), saved, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, moved := followMark(paragraphs(tt.lines...), saved)
			if got.Paragraph != tt.want.Paragraph || got.Offset != tt.want.Offset || moved != tt.moved {
				t.Errorf("followMark = %+v, %v; want %+v, %v", got, moved, tt.want, tt.moved)
			}
		})
	}
}

// Text that is in the book several times: the copy whose neighbours agree
// with the mark is the place, and of copies that agree as well, the
// nearest to the saved number.
func TestFollowMarkRepeatedText(t *testing.T) {
	old := paragraphs("a", "* * *", "b", "* * *", "c", "* * *", "d")
	saved := common.Place{Paragraph: 3, Mark: placeMark(old, 3)}

	// two paragraphs added at the front: the separator between b and c is
	// line 5, and line 3 is the one between a and b
	got, moved := followMark(paragraphs("x", "y", "a", "* * *", "b", "* * *", "c", "* * *", "d"), saved)
	if got.Paragraph != 5 || !moved {
		t.Errorf("separator between b and c: %+v, %v; want line 5", got, moved)
	}

	// the neighbours gone: of the copies, the nearest; line 2 and line 6
	// are as far from 4, and the earlier is taken
	saved = common.Place{Paragraph: 4, Mark: placeMark(paragraphs("p", "q", "r", "s", "* * *", "t"), 4)}
	got, _ = followMark(paragraphs("m", "* * *", "* * *", "n", "o", "w", "* * *", "* * *"), saved)
	if got.Paragraph != 2 {
		t.Errorf("no neighbour agrees: line %d, want the nearest copy, 2", got.Paragraph)
	}
	got, _ = followMark(paragraphs("* * *", "m", "n", "o", "w", "* * *"), saved)
	if got.Paragraph != 5 {
		t.Errorf("no neighbour agrees: line %d, want the nearest copy, 5", got.Paragraph)
	}
}

// A place without a mark - saved before marks were kept - and one with a
// mark that is not a mark are where they were.
func TestFollowMarkWithoutMark(t *testing.T) {
	lines := paragraphs("a", "b", "c")
	for _, mark := range []string{"", "nonsense", "a.b"} {
		place := common.Place{Paragraph: 1, Offset: 0, Mark: mark}
		if got, moved := followMark(lines, place); got != place || moved {
			t.Errorf("mark %q: %+v, %v; want the place as it was", mark, got, moved)
		}
	}
}

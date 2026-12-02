package fb2text

import (
	"fmt"
	"sort"
	"strings"
)

// LineKind says what a Line is, and so how FormatBook formats it.
type LineKind uint8

// The kinds of lines. Only a few are told apart, as a terminal cannot show
// more.
const (
	// Paragraph is an ordinary paragraph. FormatBook breaks it into rows no
	// wider than the width, at spaces; the first row begins with an indent
	// of two spaces, also when the paragraph would fit the width without
	// it. A word wider than a row begins a row and is cut where it is full.
	// With justification on, every row of a paragraph but the last is
	// stretched to the full width with extra spaces.
	Paragraph LineKind = iota
	// Title is a line of a title; there can be several in a row. FormatBook
	// centres a title that fits the width and breaks a longer one into rows
	// like a paragraph, without indent and never stretched.
	Title
	// Epigraph is a line of an epigraph. FormatBook takes all consecutive
	// lines of an epigraph and shifts them to the right, so that the longest
	// one ends at the right edge. If the longest does not fit the width,
	// they are broken into rows of the right two thirds of the width.
	Epigraph
	// EpigraphAuthor is the author of an epigraph. FormatBook treats it as
	// Epigraph.
	EpigraphAuthor
	// SectionStart starts a section. It has no text. FormatBook puts an
	// empty row there, but not at the very start of the book.
	SectionStart
	// EmptyLine is an empty line the book asks for. It has no text.
	// FormatBook puts an empty row there.
	EmptyLine
)

// String returns the name of the kind.
func (k LineKind) String() string {
	switch k {
	case Paragraph:
		return "paragraph"
	case Title:
		return "title"
	case Epigraph:
		return "epigraph"
	case EpigraphAuthor:
		return "epigraph author"
	case SectionStart:
		return "section"
	case EmptyLine:
		return "empty line"
	}
	return fmt.Sprintf("kind %d", uint8(k))
}

// Span is a part of the text of a line: the bytes from Start up to, not
// including, End, so that Text[Start:End] is the part.
type Span struct {
	Start, End int
}

// Line is one line of a book as a parser hands it to FormatBook: a
// paragraph, a line of a title, and so on. What a line is and what is
// emphasised in it is held beside its text, never inside it: the text is the
// text of the book and nothing else, whatever characters it consists of.
type Line struct {
	Kind LineKind
	// Text is the text of the line. A SectionStart and an EmptyLine have
	// none.
	Text string
	// Emphasis holds the emphasised parts of Text (<emphasis> and <strong>
	// in FB2; em, i, strong and b in EPUB), in the order of the text. The
	// parts are not empty, do not overlap and do not split a character.
	// FormatBook does not show emphasis.
	Emphasis []Span
}

// String returns the line in a form that is meant to be read in tests and
// while debugging: the kind, the text between bars, and the emphasised parts
// with their positions.
//
//	title |Chapter One|
//	paragraph |Some strong words.| [5:11 "strong"]
//	section
func (l Line) String() string {
	var out strings.Builder
	out.WriteString(l.Kind.String())
	if l.Text != "" || (l.Kind != SectionStart && l.Kind != EmptyLine) {
		out.WriteString(" |" + l.Text + "|")
	}
	for _, s := range l.Emphasis {
		if s.Start < 0 || s.Start > s.End || s.End > len(l.Text) {
			fmt.Fprintf(&out, " [%d:%d outside the text]", s.Start, s.End)
			continue
		}
		fmt.Fprintf(&out, " [%d:%d %q]", s.Start, s.End, l.Text[s.Start:s.End])
	}
	return out.String()
}

// Row is a row of the text to show, as FormatRows makes it: the text of the
// row, and where it comes from, which is the same at every width. Line is
// the index of the line of the book (as the parser returned it) that the row
// is a part of, and Offset the character of that line's Text the row begins
// with, counted in characters (runes) from 0: not in bytes, so that it does
// not depend on how the text is encoded, and not in rows, so that it does
// not depend on the width. A row that shows none of the text of its line -
// the empty row of a SectionStart, an EmptyLine, a line without text - has
// Offset 0.
type Row struct {
	Text   string
	Line   int
	Offset int
}

// RowOf returns the index of the row of rows that holds the place the given
// character of the given line of the book is at: the last row that begins at
// or before it. rows are the rows of FormatRows, at any width, so a place
// taken from the rows of one width is found in those of every other.
//
// A place that is not in the book any more - the file of the book has
// changed since it was taken - is the nearest place that is: a place before
// the first row is the first row, one past the last line of the book the
// last row, and one past the end of its line the last row of that line.
// Without rows the result is 0.
func RowOf(rows []Row, line, offset int) int {
	// the first row that begins after the place
	after := sort.Search(len(rows), func(i int) bool {
		r := rows[i]
		return r.Line > line || (r.Line == line && r.Offset > offset)
	})

	return max(after-1, 0)
}

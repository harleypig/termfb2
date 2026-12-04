package fb2text

import (
	"reflect"
	"strings"
	"testing"
)

// The space between paragraphs and the margin in a box (#187): rows of
// space that hold no text of the book, and a box whose text stands the
// margin in from its sides.

// layoutRows formats lines with a layout and fails the test on an error.
func layoutRows(t *testing.T, lines []Line, layout Layout) []Row {
	t.Helper()
	rows, err := FormatLayout(lines, layout)
	if err != nil {
		t.Fatalf("%+v: %v", layout, err)
	}
	return rows
}

// spacedBook has every kind of line next to a paragraph.
func spacedBook() []Line {
	return []Line{
		{Kind: Title, Text: "Chapter"},
		{Text: "First paragraph."},
		{Text: "Second paragraph."},
		{Kind: EmptyLine},
		{Text: "After an empty line."},
		{Kind: Epigraph, Text: "An epigraph"},
		{Kind: EpigraphAuthor, Text: "Its author"},
		{Text: "After the epigraph."},
		{Kind: SectionStart},
		{Kind: Title, Text: "Title one"},
		{Kind: Title, Text: "Title two"},
		{Text: "Third paragraph."},
		{Text: "Fourth paragraph."},
	}
}

// frames returns the frame of each row, and for a row of space the line it
// leads to.
func frames(rows []Row) []string {
	var out []string
	for _, r := range rows {
		switch {
		case r.Frame == Space:
			out = append(out, "space")
		case r.Frame == FrameSpace:
			out = append(out, "framespace")
		case r.Text == "":
			out = append(out, "empty")
		default:
			out = append(out, strings.TrimSpace(r.Text))
		}
	}
	return out
}

func TestSpaceBetweenParagraphs(t *testing.T) {
	rows := layoutRows(t, spacedBook(), Layout{Width: 40, Space: 1})
	want := []string{
		"Chapter",
		"First paragraph.", "space", "Second paragraph.",
		"empty", "After an empty line.",
		"An epigraph", "Its author", "After the epigraph.",
		"empty", "Title one", "Title two",
		"Third paragraph.", "space", "Fourth paragraph.",
	}
	if got := frames(rows); !reflect.DeepEqual(got, want) {
		t.Fatalf("rows\n%q\nwant\n%q", got, want)
	}

	for i, r := range rows {
		if r.Frame != Space {
			continue
		}
		next := rows[i+1]
		if r.Text != "" || r.Line != next.Line || r.Offset != 0 || r.Indent != 0 {
			t.Errorf("row of space %d: %+v, want no text and the place of the row below, %d:0", i, r, next.Line)
		}
	}
}

// No space between a poem's verses, next to a subtitle, or between the
// parts of a paragraph a line break split; space again between the
// paragraphs around them that are none of these. No space before the author
// of a poem or a quotation, nor after a poem's author. Two stanzas run on
// into each other, since the parsers hand on nothing about where the second
// begins.
//
// Each case goes red if its part of the rule in joined is taken out.
func TestNoSpaceInsideABlock(t *testing.T) {
	for _, c := range []struct {
		name  string
		lines []Line
		want  []string
	}{
		{name: "verses", lines: []Line{
			{Text: "Before."},
			{Kind: Title, Text: "The poem"},
			{Text: "Verse one,", Block: VerseBlock},
			{Text: "verse two.", Block: VerseBlock},
			{Text: "Verse three,", Block: VerseBlock},
			{Text: "A poet", Block: AuthorBlock},
			{Text: "After."},
		}, want: []string{
			"Before.", "The poem", "Verse one,", "verse two.", "Verse three,",
			"A poet", "After.",
		}},
		// A poem without an author runs on into the paragraph after it; the
		// case above holds a poem with one to the same, and goes red if the
		// author ending a poem is taken out of joined.
		{name: "a poem without an author", lines: []Line{
			{Text: "Before."},
			{Text: "Verse one,", Block: VerseBlock},
			{Text: "verse two.", Block: VerseBlock},
			{Text: "After."},
			{Text: "Last."},
		}, want: []string{"Before.", "Verse one,", "verse two.", "After.", "space", "Last."}},
		// A poem's author of two lines, two <text-author>: no space after
		// the second either. Goes red if joined looks back only one line
		// past the author.
		{name: "a poem's author of two lines", lines: []Line{
			{Text: "Verse one,", Block: VerseBlock},
			{Text: "verse two.", Block: VerseBlock},
			{Text: "A poet", Block: AuthorBlock},
			{Text: "and a translator", Block: AuthorBlock},
			{Text: "After."},
			{Text: "Last."},
		}, want: []string{"Verse one,", "verse two.", "A poet", "and a translator", "After.", "space", "Last."}},
		// No space between a quotation and its author, as between an
		// epigraph and its author; after a quotation's author, which ends no
		// poem, the space is there again.
		{name: "a quotation's author", lines: []Line{
			{Text: "Before."},
			{Text: "Cited one.", Block: CiteBlock},
			{Text: "Cited two.", Block: CiteBlock},
			{Text: "Its author", Block: AuthorBlock},
			{Text: "After."},
		}, want: []string{"Before.", "space", "Cited one.", "space", "Cited two.", "Its author", "space", "After."}},
		{name: "a subtitle", lines: []Line{
			{Text: "Before."},
			{Text: "A subtitle", Block: SubtitleBlock},
			{Text: "After."},
			{Text: "Last."},
		}, want: []string{"Before.", "A subtitle", "After.", "space", "Last."}},
		{name: "a line break", lines: []Line{
			{Text: "First."},
			{Text: "Broken here", Break: true},
			{Text: "and here", Break: true},
			{Text: "and ended."},
			{Text: "Last."},
		}, want: []string{"First.", "space", "Broken here", "and here", "and ended.", "space", "Last."}},
		// The items of a list stand directly under each other (#160), a
		// nested list's items under its parent's too, which share the
		// outer List; two paragraphs of one item keep the space, and so do
		// the paragraphs around the list and two lists one after the
		// other. Goes red if joined leaves list items out, or joins two
		// paragraphs of one item or two lists.
		{name: "lists", lines: []Line{
			{Text: "Before."},
			{Text: "- one", Block: ListBlock, List: 1, Item: 1},
			{Text: "- two", Block: ListBlock, List: 1, Item: 2},
			{Text: "- two a", Block: ListBlock, List: 1, Item: 3},
			{Text: "- two b", Block: ListBlock, List: 1, Item: 4},
			{Text: "- three", Block: ListBlock, List: 1, Item: 5},
			{Text: "1. first", Block: ListBlock, List: 2, Item: 6},
			{Text: "more of it", Block: ListBlock, List: 2, Item: 6},
			{Text: "2. second", Block: ListBlock, List: 2, Item: 7},
			{Text: "After."},
		}, want: []string{
			"Before.", "space", "- one", "- two", "- two a", "- two b", "- three",
			"space", "1. first", "space", "more of it", "2. second", "space", "After.",
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := frames(layoutRows(t, c.lines, Layout{Width: 40, Space: 1})); !reflect.DeepEqual(got, c.want) {
				t.Errorf("rows\n%q\nwant\n%q", got, c.want)
			}
		})
	}
}

// Two rows of space where two are asked for; none for 0, which is today's
// look row for row.
func TestSpaceCount(t *testing.T) {
	book := spacedBook()
	plain, err := FormatRows(book, 40, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, space := range []int{-1, 0} {
		if got := layoutRows(t, book, Layout{Width: 40, Justify: true, Space: space}); !reflect.DeepEqual(got, plain) {
			t.Errorf("space %d: rows differ from FormatRows", space)
		}
	}

	two := layoutRows(t, book, Layout{Width: 40, Space: 2})
	one := layoutRows(t, book, Layout{Width: 40, Space: 1})
	if spaces := len(two) - len(plain); spaces != 2*(len(one)-len(plain)) || spaces != 4 {
		t.Errorf("space 2: %d rows more than none, want 4 (one: %d)", spaces, len(one)-len(plain))
	}
}

// The rows of text with space are those without, in the same order: the
// space only adds rows between them.
func TestSpaceKeepsText(t *testing.T) {
	for _, path := range []string{"testdata/english.fb2", "testdata/inline.fb2"} {
		_, parsed, err := ParseBook(path, true)
		if err != nil {
			t.Fatal(err)
		}
		for _, width := range []int{MinWidth, 33, 80} {
			plain := layoutRows(t, parsed, Layout{Width: width})
			spaced := layoutRows(t, parsed, Layout{Width: width, Space: 1})
			var text []Row
			for _, r := range spaced {
				if r.Frame != Space {
					text = append(text, r)
				}
			}
			if !reflect.DeepEqual(text, plain) {
				t.Errorf("%s width %d: the rows of text differ with space", path, width)
			}
			if len(spaced) == len(plain) {
				t.Errorf("%s width %d: no row of space", path, width)
			}
		}
	}
}

// Inside a box the space is a FrameSpace row between its paragraphs, and
// none where the box begins or ends; on a page too narrow for sides it is a
// Space row.
func TestSpaceInBox(t *testing.T) {
	book := boxedBook()
	book = append(book[:3:3], append([]Line{{Text: "More of the note.", Box: InBox}}, book[3:]...)...)

	rows := layoutRows(t, book, Layout{Width: 40, Space: 1})
	var got []Frame
	for _, r := range rows {
		got = append(got, r.Frame)
	}
	want := []Frame{NoFrame, FrameTop, FrameText}
	for range rows[3 : len(rows)-2] {
		want = append(want, FrameText)
	}
	want = append(want, FrameBottom, NoFrame)
	spaces := 0
	for i, f := range got {
		if f == FrameSpace {
			want[i] = FrameSpace
			spaces++
		}
	}
	if spaces != 2 || !reflect.DeepEqual(got, want) {
		t.Fatalf("frames %v, want two FrameSpace rows among %v", got, want)
	}
	for i, r := range rows {
		if r.Frame == FrameSpace && (rows[i-1].Frame != FrameText || rows[i+1].Frame != FrameText || rows[i+1].Line != r.Line) {
			t.Errorf("row %d of space is not between two rows of text of the box", i)
		}
	}

	// a box of paragraphs right after a paragraph, whose end is marked only
	// by the paragraph after it
	edges := []Line{
		{Text: "Before."},
		{Text: "In the box.", Box: InBox | BoxStart},
		{Text: "Still in it.", Box: InBox},
		{Text: "After."},
	}
	got = nil
	for _, r := range layoutRows(t, edges, Layout{Width: 40, Space: 1}) {
		got = append(got, r.Frame)
	}
	if want := []Frame{NoFrame, FrameTop, FrameText, FrameSpace, FrameText, FrameBottom, NoFrame}; !reflect.DeepEqual(got, want) {
		t.Errorf("box of paragraphs: frames %v, want %v", got, want)
	}

	narrow := layoutRows(t, book, Layout{Width: MinWidth, Space: 1})
	for i, r := range narrow {
		if r.Frame == FrameSpace {
			t.Errorf("width %d row %d: FrameSpace in a box without sides", MinWidth, i)
		}
		if r.Frame == Space && (narrow[i-1].Frame.IsRule() || narrow[i+1].Frame.IsRule()) {
			t.Errorf("width %d row %d: space next to a line of the box", MinWidth, i)
		}
	}
}

// RowOf never returns a row of space: every place is on a row of text, and
// a row of space leads to the row below it.
func TestRowOfSkipsSpace(t *testing.T) {
	book := append(spacedBook(), boxedBook()...)
	for _, width := range []int{MinWidth, 30, 40} {
		rows := layoutRows(t, book, Layout{Width: width, Space: 1, BoxMargin: 2})
		for i, r := range rows {
			got := RowOf(rows, r.Line, r.Offset)
			switch {
			case r.Frame == Space || r.Frame == FrameSpace:
				if got != i+1 {
					t.Errorf("width %d: row of space %d leads to row %d, want %d", width, i, got, i+1)
				}
			case !r.Frame.IsRule() && got != i:
				t.Errorf("width %d: row %d leads to row %d", width, i, got)
			}
			if rows[got].Frame.IsRule() {
				t.Errorf("width %d: the place of row %d is on row %d, which holds no text", width, i, got)
			}
		}
	}
}

// The margin in a box: the text stands BoxMargin cells in from each side
// and never nearer, on a justified row, with a character of two cells at
// the inner edge, and on the row of a heading. Less than 1 is 1.
func TestBoxMargin(t *testing.T) {
	wide := strings.Repeat("字", 9) + " " + strings.Repeat("字", 8) + " end of it, and some words more to wrap"
	lines := []Line{
		{Kind: Title, Text: "A heading of a note, long enough to wrap here", Box: InBox | BoxStart},
		{Text: wide, Box: InBox},
		{Text: strings.Repeat("word ", 30), Box: InBox | BoxEnd},
	}
	for _, margin := range []int{-1, 0, 1, 2, 4} {
		indent := 1 + max(margin, 1)
		for _, justify := range []bool{false, true} {
			for _, width := range []int{MinWidth + 2*indent, 31, 40, 80} {
				got := layoutRows(t, lines, Layout{Width: width, Justify: justify, BoxMargin: margin})
				want := layoutRows(t, WithoutBoxes(lines), Layout{Width: width - 2*indent, Justify: justify})
				inside := got[1 : len(got)-1]
				if len(inside) != len(want) {
					t.Fatalf("margin %d width %d: %d rows inside, want %d", margin, width, len(inside), len(want))
				}
				full := false
				for i := range want {
					w := want[i]
					w.Frame, w.Indent = FrameText, indent
					if !reflect.DeepEqual(inside[i], w) {
						t.Errorf("margin %d width %d row %d: %+v, want %+v", margin, width, i, inside[i], w)
					}
					cells := cellsOf(inside[i].Text, TerminalCells)
					if cells > width-2*indent {
						t.Errorf("margin %d width %d row %d takes %d cells, more than %d", margin, width, i, cells, width-2*indent)
					}
					full = full || cells == width-2*indent
				}
				if justify && !full {
					t.Errorf("margin %d width %d: no row fills the room inside the margins", margin, width)
				}
			}
		}
	}

	if got, want := layoutRows(t, lines, Layout{Width: 40}), layoutRows(t, lines, Layout{Width: 40, BoxMargin: 1}); !reflect.DeepEqual(got, want) {
		t.Error("the zero margin is not the margin of 1")
	}
}

// A larger margin takes the sides away where the room inside them would be
// less than MinWidth.
func TestBoxMarginTooNarrowForSides(t *testing.T) {
	const margin = 3
	edge := MinWidth + 2*(1+margin)
	for _, width := range []int{edge - 1, edge} {
		rows := layoutRows(t, boxedBook(), Layout{Width: width, BoxMargin: margin})
		want := FrameTop
		if width < edge {
			want = RuleAbove
		}
		if rows[1].Frame != want {
			t.Errorf("width %d: frame %d above the box, want %d", width, rows[1].Frame, want)
		}
	}
}

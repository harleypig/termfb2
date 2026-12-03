package fb2text

import (
	"reflect"
	"strings"
	"testing"
)

// The rows of a box (#172): a frame line above and below that holds no
// text, and the text between them formatted for the width less the frame.

// boxRows formats lines into rows and fails the test on an error.
func boxRows(t *testing.T, lines []Line, width int, justify bool) []Row {
	t.Helper()
	rows, err := FormatRows(lines, width, justify)
	if err != nil {
		t.Fatalf("width %d: %v", width, err)
	}
	return rows
}

// boxedBook is a paragraph, a box of a title and two paragraphs, and a
// paragraph; the text is long enough to take several rows at 30 cells.
func boxedBook() []Line {
	note := "A note of the author, long enough that it takes a few rows here."
	return []Line{
		{Text: "Before the note."},
		{Kind: Title, Text: "Author's note", Box: InBox | BoxStart},
		{Text: note, Box: InBox},
		{Text: "Thanks.", Box: InBox | BoxEnd},
		{Text: "After the note."},
	}
}

func TestBoxFrameRows(t *testing.T) {
	const width = 30
	rows := boxRows(t, boxedBook(), width, false)

	var frames []Frame
	for _, r := range rows {
		frames = append(frames, r.Frame)
	}
	if rows[0].Frame != NoFrame || rows[1].Frame != FrameTop || rows[len(rows)-2].Frame != FrameBottom ||
		rows[len(rows)-1].Frame != NoFrame {
		t.Fatalf("frames %v: want none, top, text..., bottom, none", frames)
	}
	for i, r := range rows[2 : len(rows)-2] {
		if r.Frame != FrameText || r.Indent != FrameIndent {
			t.Errorf("row %d inside the box: frame %d indent %d, want FrameText and %d", i+2, r.Frame, r.Indent, FrameIndent)
		}
		if cells := cellsOf(r.Text, TerminalCells); cells > width-2*FrameIndent {
			t.Errorf("row %d %q takes %d cells, more than %d", i+2, r.Text, cells, width-2*FrameIndent)
		}
	}

	top, bottom := rows[1], rows[len(rows)-2]
	if top.Text != "" || bottom.Text != "" {
		t.Errorf("frame rows hold text: %q, %q", top.Text, bottom.Text)
	}
	if top.Line != rows[2].Line || top.Offset != rows[2].Offset {
		t.Errorf("top at %d:%d, want the place of the row below, %d:%d", top.Line, top.Offset, rows[2].Line, rows[2].Offset)
	}
	before := rows[len(rows)-3]
	if bottom.Line != before.Line || bottom.Offset != before.Offset {
		t.Errorf("bottom at %d:%d, want the place of the row above, %d:%d", bottom.Line, bottom.Offset, before.Line, before.Offset)
	}
	if rows[2].Indent != FrameIndent || rows[0].Indent != 0 {
		t.Errorf("indent %d inside, %d outside", rows[2].Indent, rows[0].Indent)
	}
}

// The text inside a box is formatted as the same lines without a box are at
// the narrower width: a character of two cells at the edge goes to the next
// row whole, and justification fills the inner width.
func TestBoxTextAtInnerWidth(t *testing.T) {
	wide := strings.Repeat("字", 9) + " " + strings.Repeat("字", 8) + " end of it, and some words more to wrap"
	lines := []Line{
		{Text: wide, Box: InBox | BoxStart},
		{Kind: Epigraph, Text: "A line of an epigraph", Box: InBox},
		{Text: "Short.", Box: InBox | BoxEnd},
	}
	for _, justify := range []bool{false, true} {
		for _, width := range []int{24, 25, 31, 40} {
			got := boxRows(t, lines, width, justify)
			want := boxRows(t, WithoutBoxes(lines), width-2*FrameIndent, justify)
			inside := got[1 : len(got)-1]
			if len(inside) != len(want) {
				t.Fatalf("justify %v width %d: %d rows inside, want %d", justify, width, len(inside), len(want))
			}
			for i := range want {
				w := want[i]
				w.Frame, w.Indent = FrameText, FrameIndent
				if !reflect.DeepEqual(inside[i], w) {
					t.Errorf("justify %v width %d row %d: %+v, want %+v", justify, width, i, inside[i], w)
				}
			}
		}
	}
}

// A page too narrow for the sides gets a line above and below the box, and
// its text at the full width.
func TestBoxTooNarrowForSides(t *testing.T) {
	for width := MinWidth; width < MinWidth+2*FrameIndent+1; width++ {
		got := boxRows(t, boxedBook(), width, true)
		plain := boxRows(t, WithoutBoxes(boxedBook()), width, true)
		sides := width-2*FrameIndent >= MinWidth
		if sides {
			if got[1].Frame != FrameTop {
				t.Errorf("width %d: frame %d above, want FrameTop", width, got[1].Frame)
			}
			continue
		}
		if len(got) != len(plain)+2 {
			t.Fatalf("width %d: %d rows, want %d and two lines", width, len(got), len(plain))
		}
		if got[1].Frame != RuleAbove || got[len(got)-2].Frame != RuleBelow {
			t.Errorf("width %d: frames %d and %d, want RuleAbove and RuleBelow", width, got[1].Frame, got[len(got)-2].Frame)
		}
		rest := append(append([]Row{got[0]}, got[2:len(got)-2]...), got[len(got)-1])
		if !reflect.DeepEqual(rest, plain) {
			t.Errorf("width %d: the text rows differ from those without a box:\n%+v\n%+v", width, rest, plain)
		}
	}
}

// A place is never on a frame line: every place of the book is found on a
// row of text, at every width, and the lines of a frame lead to the row of
// text next to them.
func TestRowOfSkipsFrames(t *testing.T) {
	lines := boxedBook()
	// a box at the very start and at the very end too
	lines = append([]Line{{Text: "First.", Box: InBox | BoxStart | BoxEnd}}, lines...)
	lines = append(lines, Line{Text: "Last.", Box: InBox | BoxStart | BoxEnd})
	for _, width := range []int{20, 23, 24, 30, 80} {
		rows := boxRows(t, lines, width, false)
		for l, line := range lines {
			for off := 0; off <= len([]rune(line.Text))+1; off++ {
				if r := RowOf(rows, l, off); rows[r].Frame.IsRule() {
					t.Errorf("width %d: place %d:%d is on frame row %d", width, l, off, r)
				}
			}
		}
		for i, r := range rows {
			got := RowOf(rows, r.Line, r.Offset)
			switch {
			case r.Frame.isAbove() && got != i+1:
				t.Errorf("width %d: the line above at %d leads to %d, want %d", width, i, got, i+1)
			case r.Frame.IsRule() && !r.Frame.isAbove() && got != i-1:
				t.Errorf("width %d: the line below at %d leads to %d, want %d", width, i, got, i-1)
			case !r.Frame.IsRule() && got != i:
				t.Errorf("width %d: row %d leads to %d", width, i, got)
			}
		}
		if RowOf(rows, -1, 0) != 1 || RowOf(rows, len(lines)+5, 0) != len(rows)-2 {
			t.Errorf("width %d: places outside the book land on %d and %d", width, RowOf(rows, -1, 0), RowOf(rows, len(lines)+5, 0))
		}
	}
}

// Marks a parser got wrong are read leniently.
func TestBoxLenientMarks(t *testing.T) {
	frames := func(lines []Line) []Frame {
		var out []Frame
		for _, r := range boxRows(t, lines, 40, false) {
			out = append(out, r.Frame)
		}
		return out
	}
	tests := []struct {
		name  string
		lines []Line
		want  []Frame
	}{
		{"in a box without a start", []Line{{Text: "a"}, {Text: "b", Box: InBox}, {Text: "c"}},
			[]Frame{NoFrame, FrameTop, FrameText, FrameBottom, NoFrame}},
		{"no end before the end of the book", []Line{{Text: "a", Box: InBox | BoxStart}, {Text: "b", Box: InBox}},
			[]Frame{FrameTop, FrameText, FrameText, FrameBottom}},
		{"a start inside a box", []Line{{Text: "a", Box: InBox | BoxStart}, {Text: "b", Box: InBox | BoxStart | BoxEnd}},
			[]Frame{FrameTop, FrameText, FrameBottom, FrameTop, FrameText, FrameBottom}},
		{"an end without in", []Line{{Text: "a", Box: BoxEnd}, {Text: "b"}},
			[]Frame{FrameTop, FrameText, FrameBottom, NoFrame}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := frames(tt.lines); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("frames %v, want %v", got, tt.want)
			}
		})
	}
}

// Lines without boxes give the rows they gave before boxes were known: no
// row has a frame or an indent.
func TestNoBoxNoFrame(t *testing.T) {
	lines := WithoutBoxes(boxedBook())
	for _, r := range boxRows(t, lines, 30, true) {
		if r.Frame != NoFrame || r.Indent != 0 {
			t.Errorf("row %+v of a book without boxes has a frame", r)
		}
	}
}

func TestWithoutBoxes(t *testing.T) {
	lines := boxedBook()
	out := WithoutBoxes(lines)
	if lines[1].Box == 0 {
		t.Fatal("WithoutBoxes changed the lines it was given")
	}
	for i := range out {
		if out[i].Box != 0 || out[i].Text != lines[i].Text || out[i].Kind != lines[i].Kind {
			t.Errorf("line %d: %v, want %v without its box", i, out[i], lines[i])
		}
	}
	plain := []Line{{Text: "a"}}
	if got := WithoutBoxes(plain); &got[0] != &plain[0] {
		t.Error("lines without boxes were copied")
	}
}

func TestLineStringBox(t *testing.T) {
	tests := map[string]Line{
		"paragraph |a| {box start}":       {Text: "a", Box: InBox | BoxStart},
		"paragraph |b| {box}":             {Text: "b", Box: InBox},
		"title |c| {box start end}":       {Kind: Title, Text: "c", Box: InBox | BoxStart | BoxEnd},
		"empty line {box end}":            {Kind: EmptyLine, Box: InBox | BoxEnd},
		"paragraph |d|":                   {Text: "d"},
		`paragraph |e f| [2:3 "f"] {box}`: {Text: "e f", Emphasis: []Span{{2, 3}}, Box: InBox},
	}
	for want, line := range tests {
		if got := line.String(); got != want {
			t.Errorf("String() = %q, want %q", got, want)
		}
	}
}

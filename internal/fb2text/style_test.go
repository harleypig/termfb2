package fb2text

import (
	"testing"
	"unsafe"
)

// The form travels beside the lines, never in them, so a book opened
// without it costs what it did before the form: Line keeps the size it has
// on master. Falsifier: a field of the form (or any other) added to Line.
// Growing Line on purpose means changing this number, and saying what the
// reader then pays for every line of every book.
func TestLineSizeWithoutForm(t *testing.T) {
	if got := unsafe.Sizeof(Line{}); got != 176 {
		t.Errorf("Line is %d bytes, want 176", got)
	}
}

// Lines add up along nesting as CSS text decorations do: "none" inside
// removes nothing drawn from outside. Falsifier: the inner value replacing
// the outer one.
func TestAddLines(t *testing.T) {
	for _, c := range []struct{ outer, inner, want string }{
		{"", "", ""},
		{"", "underline", "underline"},
		{"underline", "", "underline"},
		{"underline", "none", "underline"},
		{"none", "underline", "underline"},
		{"underline", "line-through", "underline line-through"},
		{"line-through", "underline", "underline line-through"},
		{"underline", "underline", "underline"},
	} {
		if got := AddLines(c.outer, c.inner); got != c.want {
			t.Errorf("AddLines(%q, %q) = %q, want %q", c.outer, c.inner, got, c.want)
		}
	}
}

// FormOfMarks adds the lines of nested marks: struck text in underlined
// text is both. Falsifier: the inner mark's look replacing the outer's.
func TestFormOfMarksNestedLines(t *testing.T) {
	lines := []Line{{Kind: Paragraph, Text: "a bc", Marks: []Mark{
		{Span: Span{Start: 0, End: 4}, Kind: Underlined},
		{Span: Span{Start: 2, End: 4}, Kind: Struck},
	}}}
	table := FormOfMarks(lines)
	if len(table.Lines) != 1 {
		t.Fatalf("form of %d lines, want 1", len(table.Lines))
	}
	var got string
	for _, s := range table.Lines[0].Styles {
		if s.Start == 2 {
			got = table.Table[s.Style].Lines
		}
	}
	if got != "underline line-through" {
		t.Errorf("lines of the struck stretch %q, want both", got)
	}
}

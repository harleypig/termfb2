package epub

import (
	"testing"

	"github.com/harleypig/termreader/internal/fb2text"
)

// What passes from an element to one inside it that says nothing of it:
// the properties CSS inherits pass, those of the box do not. Each
// property is its own case. Falsifiers: a property taken out of the
// passing set in inheritStyle (its "passes" case goes red); a box
// property made to pass (its "stays" case goes red).
func TestFormInheritance(t *testing.T) {
	px := func(n float64) fb2text.Length { return fb2text.Length{Num: n, Unit: "px", Said: true} }
	parent := fb2text.Style{
		Slant: "italic", Weight: 700, Lines: "underline", SmallCaps: "small-caps", Transform: "uppercase",
		Color: "#ff0000", Face: "Georgia", Size: px(20), Align: "center", Indent: px(7),
		WhiteSpace: "pre", ListStyle: "square", Visibility: "hidden",
		Margin: [4]fb2text.Length{px(1), px(2), px(3), px(4)}, Padding: [4]fb2text.Length{px(5), px(5), px(5), px(5)},
		Border:  [4]fb2text.Border{{Style: "solid"}, {Style: "solid"}, {Style: "solid"}, {Style: "solid"}},
		Display: "block", Background: "#00ff00", Raise: "super", Position: "absolute", Left: px(9),
		BreakBefore: "page", BreakAfter: "page", Other: "letter-spacing: 1px",
	}
	got := inheritStyle(fb2text.Style{}, &parent)

	passes := map[string][2]any{
		"slant": {got.Slant, parent.Slant}, "weight": {got.Weight, parent.Weight}, "lines": {got.Lines, parent.Lines},
		"small capitals": {got.SmallCaps, parent.SmallCaps}, "changed letters": {got.Transform, parent.Transform},
		"colour": {got.Color, parent.Color}, "face": {got.Face, parent.Face}, "size": {got.Size, parent.Size},
		"alignment": {got.Align, parent.Align}, "first-line indent": {got.Indent, parent.Indent},
		"white space": {got.WhiteSpace, parent.WhiteSpace}, "list style": {got.ListStyle, parent.ListStyle},
		"visibility": {got.Visibility, parent.Visibility},
	}
	for name, v := range passes {
		t.Run(name+" passes", func(t *testing.T) {
			if v[0] != v[1] {
				t.Errorf("%v inside %v", v[0], v[1])
			}
		})
	}
	stays := map[string]bool{
		"margin": got.Margin != [4]fb2text.Length{}, "padding": got.Padding != [4]fb2text.Length{},
		"border": got.Border != [4]fb2text.Border{}, "display": got.Display != "",
		"background": got.Background != "", "raised": got.Raise != "", "position": got.Position != "",
		"left": got.Left.Said, "break before": got.BreakBefore != "", "break after": got.BreakAfter != "",
		"outside the form": got.Other != "",
	}
	for name, passed := range stays {
		t.Run(name+" stays", func(t *testing.T) {
			if passed {
				t.Errorf("passed inward: %q", got.Describe())
			}
		})
	}

	// what the element says of its own wins
	own := inheritStyle(fb2text.Style{Align: "right", Indent: fb2text.Length{Said: true}}, &parent)
	if own.Align != "right" || own.Indent != (fb2text.Length{Said: true}) {
		t.Errorf("own alignment and indent lost: %q", own.Describe())
	}
}

// The case of the proposal: a paragraph in a centred division is centred,
// and the division's margin is the line's as the space of a block it is
// in, not the paragraph's own. Falsifier: alignment not passing inward.
func TestFormCentredDivision(t *testing.T) {
	looks := blockLooks(t, `.center { text-align: center; margin-left: 3em }`,
		`<div class="center"><p>Chapter</p></div><p>After</p>`)
	if s := lookOf(t, looks, "Chapter"); s.Align != "center" || s.Margin[3].String() != "3em" {
		t.Errorf("in the division: %q, want centred with left 3em", s.Describe())
	}
	if s := lookOf(t, looks, "After"); s.Align != "" || s.Margin[3].Said {
		t.Errorf("after the division: %q, want nothing of it", s.Describe())
	}
}

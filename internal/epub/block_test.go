package epub

import (
	"testing"

	"github.com/harleypig/termreader/internal/fb2text"
)

// A line says what kind of block it came from, and whether a line break
// ended it rather than the end of its block (#195, for the space between
// paragraphs of #187).
func TestLineSaysItsBlockAndBreak(t *testing.T) {
	type got struct {
		block fb2text.Block
		brk   bool
	}
	lines := textLines(`<p>a<br/>b</p><blockquote><p>Q</p></blockquote><ul><li>L</li></ul>` +
		`<pre>x
y</pre><table><tr><td>c</td><td>d</td></tr></table><figure><figcaption>F</figcaption></figure><div>D</div>`)
	want := map[string]got{
		"a": {fb2text.PlainBlock, true}, "b": {fb2text.PlainBlock, false},
		"Q": {fb2text.QuoteBlock, false}, "- L": {fb2text.ListBlock, false},
		"x": {fb2text.PreBlock, true}, "y": {fb2text.PreBlock, false},
		"c | d": {fb2text.TableBlock, false}, "F": {fb2text.CaptionBlock, false},
		"D": {fb2text.PlainBlock, false},
	}
	if len(lines) != len(want) {
		t.Fatalf("lines %v", lines)
	}
	for _, l := range lines {
		if w, ok := want[l.Text]; !ok || (got{l.Block, l.Break}) != w {
			t.Errorf("%v: block %d, break %v; want %v", l, l.Block, l.Break, w)
		}
	}
}

// A line says which list and which item it stands in (#160), so that the
// display can tell two items from two paragraphs of one item, and two
// lists from one: a nested list is part of the outermost list, an item
// carries on after a list nested in it, and a line outside a list is in
// none. Goes red if the parser numbers lists or items otherwise, or stops
// handing them on.
func TestLineSaysItsListAndItem(t *testing.T) {
	type got struct{ list, item int }
	lines := textLines(`<p>P</p><ul><li>a</li><li>b<ol><li>b1</li><li>b2</li></ol>b tail</li></ul>` +
		`<ol><li><p>c</p><p>c more</p></li><li>d</li></ol><li>stray</li><p>Q</p>`)
	want := []struct {
		text string
		got
	}{
		{"P", got{0, 0}}, {"- a", got{1, 1}}, {"- b", got{1, 2}}, {"1. b1", got{1, 3}},
		{"2. b2", got{1, 4}}, {"b tail", got{1, 2}}, {"1. c", got{2, 5}},
		{"c more", got{2, 5}}, {"2. d", got{2, 6}}, {"- stray", got{0, 7}}, {"Q", got{0, 0}},
	}
	if len(lines) != len(want) {
		t.Fatalf("lines %v", lines)
	}
	for i, l := range lines {
		if w := want[i]; l.Text != w.text || (got{l.List, l.Item}) != w.got {
			t.Errorf("line %d %v: list %d, item %d; want %q list %d, item %d",
				i, l, l.List, l.Item, w.text, w.list, w.item)
		}
	}
}

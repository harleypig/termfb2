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

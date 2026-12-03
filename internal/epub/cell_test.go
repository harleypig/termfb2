package epub

import (
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// A block in a table cell after one with text begins its line with the
// cell's separator, "| " (#160), and what lands in it lands on its text,
// not on the separator: an id on the block, an id on an element in it, and
// a link that begins with the text. Red if the separator is dropped (the
// line is "B."), if it is written as in the middle of a line (" | B."), or
// if an offset at the start of the line leaves it out (the links to b
// would land at 0, on "|").
func TestCellSeparatorBeforeABlock(t *testing.T) {
	data := testsupport.Bodies(t, plainMetadata, `<table><tr><td>A</td><td><p id="b">B. <span id="c">C</span></p></td><td><p><a href="#b">D</a></p></td></tr></table>`+
		`<p><a href="#b">to b</a> <a href="#c">to c</a></p>`)
	const want = "section\nparagraph |A|\nparagraph || B. C|\nparagraph || D|\nparagraph |to b to c|"
	if got := boxLines(t, data); got != want {
		t.Fatalf("lines:\n%s\nwant:\n%s", got, want)
	}
	_, lines := mustParse(t, data)
	if got, want := epubLinks(lines[4]), "to b>#b@2:2 to c>#c@2:5"; got != want {
		t.Errorf("links %s, want %s", got, want)
	}
	if got, want := epubLinks(lines[3]), "D>#b@2:2"; got != want {
		t.Errorf("the link in the cell %s, want %s (it begins after the separator)", got, want)
	}
	if l := lines[3].Links[0]; l.Start != 2 {
		t.Errorf("the link in the cell begins at %d, want 2", l.Start)
	}
}

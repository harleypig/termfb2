package app

import (
	"slices"
	"testing"
)

// The help of the reader that leaves the mouse to the terminal (issue
// #147): the keys of the reader, with the lines of the mouse that the
// terminal leaves it, and the keys that work everywhere.
func TestKeysOfSelectingReader(t *testing.T) {
	paging, selecting := KeysOf(ViewReader), KeysOfSelectingReader()

	whats := func(lines []KeyHelp) []string {
		var out []string
		for _, line := range lines {
			out = append(out, line.What)
		}
		return out
	}
	for _, gone := range []string{"upper/lower half, left/right page: a page up/down", "three lines up or down"} {
		if slices.Contains(whats(selecting), gone) {
			t.Errorf("the selecting reader lists %q", gone)
		}
		if !slices.Contains(whats(paging), gone) {
			t.Errorf("the reader that takes the mouse does not list %q", gone)
		}
	}
	if keys := selecting[len(selecting)-len(everywhereKeys)-1].Keys; !slices.Equal(keys, []string{"Drag"}) {
		t.Errorf("the last line of the mouse is %v, want the drag", keys)
	}
	if n := len(viewKeys[ViewReader]) - pagingMouse; !slices.EqualFunc(paging[:n], selecting[:n], func(a, b KeyHelp) bool { return a.What == b.What }) {
		t.Error("the keys of the selecting reader are not those of the reader")
	}
	if !slices.EqualFunc(selecting[len(selecting)-len(everywhereKeys):], everywhereKeys, func(a, b KeyHelp) bool { return a.What == b.What }) {
		t.Error("the help of the selecting reader does not end with the keys that work everywhere")
	}

	// the list of the reader is not changed by it
	selecting[0].What = "changed"
	if KeysOf(ViewReader)[0].What == "changed" || KeysOfSelectingReader()[0].What == "changed" {
		t.Error("changing what KeysOfSelectingReader returned changed the list")
	}
}

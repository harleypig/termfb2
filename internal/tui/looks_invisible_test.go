package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// The characters plain drops from a drawn row (a soft hyphen, a zero-width
// space, a byte order mark) are dropped from a book's text by the parser
// already, before the form of its styles is made, so a stretch after one
// keeps its exact cells: the look positions and the drawn row count the
// same characters (#190, step 2).
//
// Falsifier: a parser that kept one of them in a line's text while plain
// drops it from the row; the stretch would then be drawn one cell to the
// right for each ("hen |underline" in place of "phen|underline").
func TestLooksAfterInvisibleCharacters(t *testing.T) {
	soft, zero, bom := string(rune(0xAD)), string(rune(0x200B)), string(rune(0xFEFF))
	body := "<p>soft" + soft + "hy" + zero + "pa" + bom + "rt <span style=\"text-decoration: underline\">phen</span>" +
		" and <span style=\"text-decoration: line-through\">gone</span> end.</p>\n"
	o := bookOptions{cols: 80, rows: 24, file: "book.epub", fb2: looksEPUB(t, "", body)}
	s := &shown{t: t}
	conf, session, book := newSession(t, o)
	s.conf, s.session, s.path = conf, session, book.FileName
	var err error
	if s.display, err = startDisplay(s.conf, s.session, book, o.cols, o.rows); err != nil {
		t.Fatal(err)
	}
	timer := saveTimer
	t.Cleanup(func() { saveTimer = timer })
	saveTimer = func(time.Duration) tea.Cmd { return nil }

	if text := strings.Join(s.screen(), "\n"); !strings.Contains(text, "softhypart phen and gone end.") {
		t.Fatalf("the screen does not show the text without the invisible characters:\n%s", text)
	}
	want := []string{"phen|underline", "gone|strike"}
	if got := runTexts(styledRuns(s.drawn())); !slices.Equal(got, want) {
		t.Errorf("the styled runs are %q, want %q", got, want)
	}
}

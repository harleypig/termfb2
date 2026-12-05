package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/harleypig/termreader/internal/app"
)

// capitalizeCSS and capitalizeHTML are a book whose capitalized stretch
// begins in the middle of a row and holds a word longer than a row at 27
// columns, broken over the rows below, and a word that breaks after its
// hyphen.
const (
	capitalizeCSS  = `.cap { text-transform: capitalize; }` + "\n"
	capitalizeHTML = `<p>Go <span class="cap">on abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz ` +
		`and abcdefghijklmnopqrstuvwx-yzabcdefg</span> end</p>` + "\n"
)

// A capitalized word broken across rows: the row that goes on with it
// starts in the middle of the word and draws no capital; a row that begins
// a new word draws one, after a hyphen as after a space, and the stretch
// that begins in the middle of the first row starts its words there.
//
// Falsifier: drawnLetters taking the first cell of every row for the start
// of a word (the continuation rows begin "Zabc" and "Yz"); a row taken to
// go on with a word after a hyphen too ("yzabcdefg").
func TestCapitalizeWordBrokenAcrossRows(t *testing.T) {
	o := bookOptions{cols: 27, rows: 17, file: "book.epub", fb2: looksEPUB(t, capitalizeCSS, capitalizeHTML)}
	s := &shown{t: t}
	var book *app.Book
	s.conf, s.session, book = newSession(t, o)
	s.path = book.FileName
	var err error
	if s.display, err = startDisplay(s.conf, s.session, book, o.cols, o.rows); err != nil {
		t.Fatal(err)
	}
	timer := saveTimer
	t.Cleanup(func() { saveTimer = timer })
	saveTimer = func(time.Duration) tea.Cmd { return nil }

	var rows []string
	for _, line := range s.screen()[1 : len(s.screen())-1] {
		rows = append(rows, strings.Trim(line, frameVertical+" "))
	}
	screen := strings.Join(rows, "\n")
	// the third and fourth rows go on with the long word; the sixth goes
	// on after a hyphen, where a word starts
	want := "Go On\nAbcdefghijklmnopqrstuvwxy\nzabcdefghijklmnopqrstuvwx\nyz And\nAbcdefghijklmnopqrstuvwx-\nYzabcdefg end"
	if !strings.Contains(screen, want) {
		t.Errorf("the rows are\n%s\nwant them to hold\n%s", screen, want)
	}
}

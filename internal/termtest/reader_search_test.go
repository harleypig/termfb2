//go:build terminal

package termtest

import (
	"strings"
	"testing"
	"time"

	"github.com/harleypig/termreader/internal/app"
)

// The search in the reader in a real terminal (issue #175): /, ?, n and N,
// the entry line in the bottom line of the frame, the notices, the marks in
// reverse video, and the place that is saved after a move to a match.
//
// reader-long.fb2 has 120 paragraphs "Paragraph NNN of the long book.", one
// line each, so the line of a match is its number less one.

// The notices of the search, as the bottom line shows them.
const (
	searchWrappedBackward = "search went round: on from the end of the book"
	searchNotFound        = "not found: "
	searchBadPattern      = "not a regular expression: "
)

// waitMarked waits until a row of the screen, counted from 0, shows
// something in reverse video, which is how the matches are marked.
func waitMarked(t *testing.T, s *Session, row int) {
	t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for time.Now().Before(deadline) {
		if strings.Contains(s.LineColours(row), "\x1b[7m") {
			return
		}
		time.Sleep(pollInterval)
	}
	t.Fatalf("row %d shows no mark: %q", row, s.LineColours(row))
}

// /, n, N, ? and Escape, a search that goes round and one that finds
// nothing, and the place saved at the end.
func TestReaderSearch(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{})

	r.Press("/")
	waitBottomLine(r.Session, "╚", "/")
	r.Type("graph 060")
	waitBottomLine(r.Session, "╚", "/graph 060")
	r.Press("Enter")
	r.WaitAt(59)
	waitMarked(t, r.Session, 1)

	r.Press("/")
	r.Type("0 OF")
	r.Press("Enter")
	r.WaitAt(69)
	r.Press("n")
	r.WaitAt(79)
	r.Press("N")
	r.WaitAt(69)

	r.Press("?")
	r.Type("Paragraph 110")
	r.Press("Enter")
	r.WaitAt(109)
	waitBottomLine(r.Session, "╚", searchWrappedBackward)

	r.Press("/")
	r.Type("no such words")
	r.Press("Enter")
	waitBottomLine(r.Session, "╚", searchNotFound+"no such words")
	r.WaitAt(109)

	// Escape leaves the entry line, and a key of the reader moves again
	r.Press("/")
	r.Type("Paragraph 001")
	r.Press("Escape")
	waitBottomLine(r.Session, "╚", app.KeyHint(app.ViewReader))
	r.Press("Up")
	r.WaitAt(108)

	if code := r.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if _, saved, total := r.LastFile(); saved != 108 || total != len(r.Lines) {
		t.Errorf("saved position = %d/%d, want 108/%d", saved, total, len(r.Lines))
	}
}

// At 200 columns, with two pages, the match is at the top of the left page.
func TestReaderSearchTwoPages(t *testing.T) {
	dir := t.TempDir()
	s := Start(t, Options{Cols: 200, Rows: 24, Dir: dir}, Book(t, dir, "reader-long.fb2"))
	s.WaitTitle("[1/120]")

	s.Press("/")
	s.Type("paragraph 077")
	s.Press("Enter")
	s.waitFor("the match at the top of the left page", func(screen []string) bool {
		return strings.HasPrefix(screen[1], "║  Paragraph 077 ") && strings.Contains(screen[1], "Paragraph 099 ")
	})
	waitMarked(t, s, 1)
	s.Quit()
}

// With readerSearch = regexp what is typed is a regular expression, and a
// wrong one is told and moves nothing.
func TestReaderSearchRegexp(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{Conf: "readerSearch = regexp\n"})

	r.Press("/")
	r.Type("paragraph 0[6-9]5")
	r.Press("Enter")
	r.WaitAt(64)

	r.Press("/")
	r.Type("(ab")
	r.Press("Enter")
	waitBottomLine(r.Session, "╚", searchBadPattern+"missing closing ): `(ab`")
	r.WaitAt(64)

	r.Press("n")
	r.WaitAt(74)
	r.Quit()
}

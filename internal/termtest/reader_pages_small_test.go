//go:build terminal

package termtest

import (
	"testing"

	"github.com/harleypig/termreader/internal/app"
)

// A book opened in a terminal too small to draw it (issue #121): the real
// program, so that the start goes through tui.Run. The unit tests of the
// display start the session through a helper of their own that mirrors
// Run, so a Run that told the session the rows of a terminal too small to
// draw passes all of them; this test is what sees it.
//
// The long sample is read to line 92 of 120 at 80x24, where 22 rows do not
// reach its end, and closed. Started again in a terminal of 200x16, too
// small, the reader would have two pages of 14 rows: 28 rows from line 92
// reach line 120, the end. Nothing is drawn, so nothing counts: closed
// there, the book stays at line 92 and is not completed.
//
// Goes red if Run tells the session textRowsOf rather than the rows drawn:
// the record is completed (the last file keeps line 92 either way).
func TestStartedTooSmallNearTheEndIsNotRead(t *testing.T) {
	const line = 92
	lib := newLibrary(t)
	book := Book(t, lib.Dir, "reader-long.fb2")
	// both layouts have one line a paragraph, so the line numbers above
	// hold at both widths
	for _, width := range []int{78, (200 - 2 - app.PageGap) / 2} {
		if _, lines := readerFormat(t, book, width, false); len(lines) != longSampleLines {
			t.Fatalf("the long sample has %d lines at %d, want %d", len(lines), width, longSampleLines)
		}
	}

	s := Start(t, Options{Dir: lib.Dir, ConfDir: lib.ConfDir}, book)
	s.waitFrame(position(0, longSampleLines), 80, 24)
	for range line {
		s.Press("Down")
	}
	s.waitFrame(position(line, longSampleLines), 80, 24)
	if code := s.Quit(); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}

	small := Start(t, Options{Dir: lib.Dir, ConfDir: lib.ConfDir, Cols: 200, Rows: 16}, book)
	small.waitTooSmall(200, 16)
	if code := small.Quit(); code != 0 {
		t.Errorf("exit code of the second run = %d, want 0", code)
	}

	if _, got, total := small.LastFile(); got != line || total != longSampleLines {
		t.Errorf("last file = line %d of %d, want %d of %d", got, total, line, longSampleLines)
	}
	if r := lib.Records()["reader-long.fb2"]; r.LineLast != line || r.Completed != "" {
		t.Errorf("record = line %d, completed %q; want line %d, not completed", r.LineLast, r.Completed, line)
	}
}

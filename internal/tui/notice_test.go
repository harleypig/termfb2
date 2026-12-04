package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/harleypig/termreader/internal/app"
)

// A book that was read in part says so where its text ends (issue #117): one
// empty row below its last line, the notice between "***" marks, wrapped to
// the width of the text, and the marker of the end below it.

const cutNotice = "The book is damaged and its text ends here: XML syntax error on line 7: unexpected EOF"

func TestReaderShowsTheNoticeOfADamagedBook(t *testing.T) {
	tests := []struct {
		name       string
		cols, rows int
		notice     []string
	}{
		{"wide", 80, 24, []string{
			"*** The book is damaged and its text ends here: XML syntax error on line 7:",
			"unexpected EOF ***",
		}},
		{"narrowest", app.MinTerminalWidth, app.MinTerminalHeight, []string{
			"*** The book is damaged",
			"and its text ends here:",
			"XML syntax error on line",
			"7: unexpected EOF ***",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := openBook(t, bookOptions{cols: tt.cols, rows: tt.rows, cut: true, paragraphs: []string{"One.", "Two."}})
			// the book fits with its notice and its marker: Page Down
			// leaves it at its first line (issue #227)
			s.press("PageDown")

			if got, want := s.title(), shortTitle(app.ReaderPageTitle(0, len(s.lines), s.display.shownRows(), s.info), tt.cols-2); got != want {
				t.Errorf("title = %q, want %q: the notice is no line of the book", got, want)
			}

			var want []string
			for _, line := range s.lines {
				want = append(want, strings.TrimRight(line, " "))
			}
			want = append(want, "")
			want = append(want, tt.notice...)
			want = append(want, make([]string, endMarkerGap)...)
			want[len(want)-1] = strings.Repeat(" ", (tt.cols-2-len(endMarker))/2) + endMarker
			rows := s.text()
			if strings.Join(rows[:len(want)], "\n") != strings.Join(want, "\n") {
				t.Errorf("at the end the text is\n%s\nwant\n%s", strings.Join(rows, "\n"), strings.Join(want, "\n"))
			}
			for _, row := range rows {
				if w := ansi.StringWidth(row); w > tt.cols-2 {
					t.Errorf("the row %q is %d cells, wider than the text", row, w)
				}
			}
		})
	}
}

// The notice follows the width of the terminal, and the book keeps its
// lines (issue #13): the place in it stays.
func TestReaderNoticeFollowsTheWidth(t *testing.T) {
	s := openBook(t, bookOptions{cut: true, paragraphs: []string{"One.", "Two."}})
	s.press("PageDown")
	s.resize(40, 24)

	// the book fits: Page Down left it at its first line (issue #227)
	rows := s.text()
	if got := strings.Join(rows[3:6], " "); got != "*** "+cutNotice+" ***" {
		t.Errorf("the notice at 40 columns is %q", got)
	}
	if strings.TrimSpace(rows[0]) != "One." || s.session.LastFileInfo().Length != len(s.lines) {
		t.Errorf("after the resize the reader is at %q, %+v", rows[0], s.session.LastFileInfo())
	}
}

// End shows the last page of a damaged book with the notice on it: the
// marker of the end is below the notice, readerEndSpace (10%, two rows of
// 22) above the bottom (issue #227).
func TestReaderEndShowsTheNotice(t *testing.T) {
	paragraphs := make([]string, 40)
	for i := range paragraphs {
		paragraphs[i] = fmt.Sprintf("Paragraph %d.", i+1)
	}
	s := openBook(t, bookOptions{cut: true, paragraphs: paragraphs})
	s.press("End")

	rows := s.text()
	if marker := len(rows) - 1 - spaceRows(len(rows), 10); strings.TrimSpace(rows[marker]) != endMarker {
		t.Errorf("row %d after End is %q, want the marker of the end:\n%s", marker, rows[marker], strings.Join(rows, "\n"))
	}
	if !strings.Contains(strings.Join(rows, "\n"), noticeMark+" The book is damaged") {
		t.Errorf("End does not show the notice:\n%s", strings.Join(rows, "\n"))
	}
}

// A book that was read to its end has no notice.
func TestReaderWholeBookHasNoNotice(t *testing.T) {
	s := openBook(t, bookOptions{paragraphs: []string{"One.", "Two."}})
	s.press("PageDown")
	if strings.Contains(strings.Join(s.text(), "\n"), noticeMark) {
		t.Errorf("a whole book shows a notice:\n%s", strings.Join(s.text(), "\n"))
	}
	// the book fits: Page Down leaves it at its first line (issue #227)
	s.wantAt(0)
}

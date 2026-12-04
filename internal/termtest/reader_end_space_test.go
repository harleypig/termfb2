//go:build terminal

package termtest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/app"
)

// The end of a book on the real screen (readerEndSpace, issue #227): End
// puts the line lastPosition works out at the top, the end marker stands
// endSpaceRows above the bottom of its page, and the counter of screens
// reaches its total there and not one line before. Tried at 80x24, in the
// smallest terminal and with two pages, at 0, the default and 50.
//
// This is where the helpers the other tests take the end of a book from are
// checked against what the program shows, so that the tests and the program
// are not the same arithmetic twice.
//
// Goes red if the space below the marker is not the share of one page's
// rows, rounded to the nearest row, if End stops elsewhere than the helper
// says, or if the counter of screens is at its total before the last
// position or short of it there.
func TestReaderEndSpaceOnTheScreen(t *testing.T) {
	sizes := []struct {
		name       string
		cols, rows int
		pages      int
	}{
		{"80x24", 80, 24, 1},
		{"smallest", app.MinTerminalWidth, app.MinTerminalHeight, 1},
		{"two pages", 200, 24, 2},
	}
	for _, size := range sizes {
		for _, percent := range []int{0, defaultEndSpace, 50} {
			// no % in the name: t.TempDir takes it into a directory name,
			// which the Windows console tests cannot write a book into
			t.Run(fmt.Sprintf("%s space %d", size.name, percent), func(t *testing.T) {
				dir := t.TempDir()
				readerConf(t, dir, fmt.Sprintf("readerTopLine = lines pages\nreaderEndSpace = %d\n", percent))
				book := Book(t, dir, "reader-long.fb2")
				pageWidth := size.cols - 2
				if size.pages == 2 {
					pageWidth = (size.cols - 2 - app.PageGap) / 2
				}
				_, lines := readerFormat(t, book, pageWidth, false)
				pageRows := size.rows - 2
				last := lastPosition(len(lines), pageRows, size.pages, percent)
				if last == 0 {
					t.Fatalf("the book fits the screen: %d lines", len(lines))
				}
				step := size.pages*pageRows - 1
				screens := (last+step-1)/step + 1

				s := Start(t, Options{Cols: size.cols, Rows: size.rows, Dir: dir}, book)
				s.waitFrame(fmt.Sprintf("[1/%d] [1/%d]", len(lines), screens), size.cols, size.rows)

				s.Press("End")
				screen := s.waitFrame(fmt.Sprintf("[%d/%d] [%d/%d]", last+1, len(lines), screens, screens), size.cols, size.rows)
				page := textOf(screen)
				if size.pages == 2 {
					_, page = pagesAt(page, size.cols)
				}
				marker := -1
				for i, row := range page {
					if strings.TrimSpace(row) == endMarker {
						marker = i
					}
				}
				if want := endSpaceRows(pageRows, percent); marker < 0 || pageRows-1-marker != want {
					t.Errorf("the end marker is in row %d of %d of the last page, want %d empty rows below it:\n%s",
						marker+1, pageRows, want, frameRows(page))
				}
				for i := marker + 1; marker >= 0 && i < len(page); i++ {
					if strings.TrimSpace(page[i]) != "" {
						t.Errorf("row %d below the end marker is %q, want it empty", i+1, page[i])
					}
				}

				// one line up is the screen before the last
				s.Press("Up")
				s.waitFrame(fmt.Sprintf("[%d/%d] [%d/%d]", last, len(lines), screens-1, screens), size.cols, size.rows)
				// and Page Down goes back to the last position, no further
				s.Press("PageDown")
				s.waitFrame(fmt.Sprintf("[%d/%d] [%d/%d]", last+1, len(lines), screens, screens), size.cols, size.rows)
				s.Quit()
			})
		}
	}
}

//go:build terminal

package termtest

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/harleypig/termreader/internal/fb2text"
	"github.com/harleypig/termreader/internal/testsupport"
)

// Helpers for the tests of the reading view (reader_*_test.go).

// endMarker is what the reader shows below the last line of a book.
const endMarker = "--- END OF FILE ---"

// endMarkerGap is how many empty rows the reader leaves between the last
// line of the book and the marker.
const endMarkerGap = 5

// readerView is a session that shows a book, together with what the tests
// expect to see: the description of the book and its text as the formatter
// produces it for the width of the reader. The expected text is computed by
// the test itself, with the width it reads off the terminal size, so a
// reader that formats for another width does not match it.
type readerView struct {
	*Session
	t *testing.T

	// Path is the book as it was given to the program.
	Path string
	// Info is the description of the book.
	Info fb2text.BookInfo
	// Lines is the text of the book, formatted for Width.
	Lines []string
	// Width and Height are the size of the text area: the terminal without
	// the frame of the window.
	Width, Height int
}

// readerOptions say how openReader starts the program.
type readerOptions struct {
	// Cols and Rows are the size of the terminal; 80x24 if zero.
	Cols, Rows int
	// Conf is the text of the configuration file; none is written if empty.
	Conf string
	// Justify must be set if Conf switches justification on, so that the
	// expected text is justified as well.
	Justify bool
}

// readerConf writes the configuration file of a session that will run with
// the books in dir.
func readerConf(t *testing.T, dir, text string) {
	t.Helper()
	conf := filepath.Join(dir, "conf")
	if err := os.MkdirAll(conf, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(conf, "termreader.conf"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// longSampleLines is the number of lines of reader-long.fb2 at any width:
// 120 paragraphs of one line each.
const longSampleLines = 120

// position is how the title line of the reader names the line (from 0) at
// its top in a book of total lines: "[12%] [4/33]". It is worked out here,
// not taken from the program: the percentage is the share of the lines up
// to the top one, rounded down.
func position(line, total int) string {
	return fmt.Sprintf("[%d%%] [%d/%d]", (line+1)*100/total, line+1, total)
}

// readerFormat returns the description of a book and its text formatted for
// a width, as the program is expected to do it.
func readerFormat(t *testing.T, path string, width int, justify bool) (fb2text.BookInfo, []string) {
	t.Helper()
	info, parsed, err := fb2text.ParseBook(path, true)
	if err != nil {
		t.Fatalf("cannot parse %s: %v", path, err)
	}
	lines, err := fb2text.FormatBook(parsed, width, justify)
	if err != nil {
		t.Fatalf("cannot format %s for width %d: %v", path, width, err)
	}
	return info, lines
}

// openReader starts the program with a book from testdata and waits until
// its first line is at the top of the reader.
//
// It refuses a book that has a line wider than the reader at this size: the
// reader would cut such a line, and the tests that use this helper are about
// something else. The formatter makes none since #49;
// TestReaderWideLineIsNotCut is the test for that.
func openReader(t *testing.T, name string, opts readerOptions) *readerView {
	t.Helper()

	if opts.Cols == 0 {
		opts.Cols, opts.Rows = 80, 24
	}
	dir := t.TempDir()
	if opts.Conf != "" {
		readerConf(t, dir, opts.Conf)
	}

	r := &readerView{
		t:      t,
		Path:   Book(t, dir, name),
		Width:  opts.Cols - 2,
		Height: opts.Rows - 2,
	}
	r.Info, r.Lines = readerFormat(t, r.Path, r.Width, opts.Justify)
	for i, line := range r.Lines {
		if cellWidth(line) > r.Width {
			t.Fatalf("%s has a line wider than %d cells (line %d, %q), which the formatter does not make since #49",
				name, r.Width, i+1, line)
		}
	}

	r.Session = Start(t, Options{Cols: opts.Cols, Rows: opts.Rows, Dir: dir}, r.Path)
	r.WaitAt(0)
	return r
}

// Last is the number of the last line of the book, counted from 0.
func (r *readerView) Last() int {
	return len(r.Lines) - 1
}

// LastPage is the last position of the book, the line at its top that End
// shows (#112) and that no key scrolls past (#227): the end marker stands
// the default readerEndSpace above the bottom of the text.
func (r *readerView) LastPage() int {
	return lastPosition(len(r.Lines), r.Height, 1, defaultEndSpace)
}

// EndRow is the row of the text (from 0) the end marker is on at the last
// position of a book that scrolls: the default readerEndSpace above the
// bottom.
func (r *readerView) EndRow() int {
	return r.Height - 1 - endSpaceRows(r.Height, defaultEndSpace)
}

// defaultEndSpace is readerEndSpace when the settings do not give it.
const defaultEndSpace = 10

// endSpaceRows is how many rows readerEndSpace leaves empty below the end
// marker at the last position, as issue #227 counts them: percent of the
// rows of one page of text, rounded to the nearest row as readerClickArea
// rounds its bands (halves up), and one row at least above 0%.
func endSpaceRows(pageRows, percent int) int {
	if percent == 0 {
		return 0
	}
	return max(int(math.Round(float64(pageRows*percent)/100)), 1)
}

// lastPosition is the line at the top of the reader at the last position
// of a book of lines lines shown on pages pages of pageRows rows each: the
// end marker, endMarkerGap empty rows below the last line, stands
// endSpaceRows above the bottom of the last page. A book whose marker fits
// the screen does not scroll at all: its last position is its first line.
func lastPosition(lines, pageRows, pages, percent int) int {
	markerAtBottom := lines + endMarkerGap + 1 - pages*pageRows
	if markerAtBottom <= 0 {
		return 0
	}
	return markerAtBottom + endSpaceRows(pageRows, percent)
}

// HalfPage is how many lines d and u move: half of what the reader shows.
func (r *readerView) HalfPage() int {
	return max(r.Height/2, 1)
}

// Page is how many lines a page key moves: one less than the reader shows,
// so that the last visible line becomes the first.
func (r *readerView) Page() int {
	return r.Height - 1
}

// TitleAt returns the title line the window must have when the line (from 0)
// is at the top of the reader: 100% when the last line is on the screen.
func (r *readerView) TitleAt(line int) string {
	return testsupport.ReaderTitle(line, len(r.Lines), r.Height, r.Info.FirstName, r.Info.LastName, r.Info.Title)
}

// RowsAt returns the rows the reader must show when the line (from 0) is at
// its top, without trailing spaces: the text of the book from that line on,
// and the end marker below the last line.
func (r *readerView) RowsAt(line int) []string {
	rows := make([]string, r.Height)
	for i := range rows {
		switch n := line + i; {
		case n < len(r.Lines):
			rows[i] = strings.TrimRight(r.Lines[n], " ")
		case n == len(r.Lines)+endMarkerGap:
			rows[i] = strings.Repeat(" ", (r.Width-len(endMarker))/2) + endMarker
		}
	}
	return rows
}

// WaitAt waits until the reader shows the book from the line (from 0): the
// title line names that line and the text area holds exactly the rows that
// belong there. It returns the rows.
func (r *readerView) WaitAt(line int) []string {
	r.t.Helper()
	wantTitle, wantRows := r.TitleAt(line), r.RowsAt(line)

	deadline := time.Now().Add(waitTimeout)
	for {
		screen := r.Screen()
		title, rows := titleOf(screen), textOf(screen)
		if title == wantTitle && equalRows(rows, wantRows) {
			return rows
		}
		if time.Now().After(deadline) {
			r.t.Fatalf("the reader does not show line %d of %d.\ntitle: %q\n want: %q\ntext:\n%s\nwant:\n%s",
				line+1, len(r.Lines), title, wantTitle, frameRows(rows), frameRows(wantRows))
		}
		time.Sleep(pollInterval)
	}
}

func equalRows(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// frameRows prints rows for a failure message, with a bar at both ends so
// that spaces can be seen.
func frameRows(rows []string) string {
	var out strings.Builder
	for i, row := range rows {
		fmt.Fprintf(&out, "%3d |%s|\n", i+1, row)
	}
	return out.String()
}

// readerMouse sends a mouse report to the program, as a terminal does (SGR
// encoding, which the program asks for). col and row count from 1, the
// top left corner of the terminal is 1,1. button is 0 for the left, 1 for
// the middle and 2 for the right button, 64 and 65 for the wheel up and
// down. A release is sent after a button, as a click is both.
func readerMouse(s *Session, button, col, row int) {
	s.t.Helper()
	at := fmt.Sprintf("%d;%d;%d", button, col, row)
	s.Send("\x1b[<" + at + "M")
	if button < 64 {
		s.Send("\x1b[<" + at + "m")
	}
}

// readerMouseDrag sends the mouse reports of a drag with the left button:
// the button goes down at the first place (col, row; from 1), the mouse moves
// over the others with the button held, and the button is let go at the last
// one. A terminal reports a move as the button plus 32.
func readerMouseDrag(s *Session, path [][2]int) {
	s.t.Helper()
	for i, at := range path {
		button := 32
		if i == 0 {
			button = 0
		}
		s.Send(fmt.Sprintf("\x1b[<%d;%d;%dM", button, at[0], at[1]))
	}
	last := path[len(path)-1]
	s.Send(fmt.Sprintf("\x1b[<0;%d;%dm", last[0], last[1]))
}

// readerCell is the colour of one character on the screen: the numbers of
// the escape sequences that select the text and the background colour (31 is
// red text, 44 a blue background), or 39 and 49 for the terminal's own.
type readerCell struct {
	Char   rune
	Fg, Bg int
}

// readerCells returns the screen with the colour of every character, read
// from tmux with escape sequences.
func readerCells(s *Session) [][]readerCell {
	s.t.Helper()
	raw := strings.TrimRight(s.Colours(), "\n")

	var screen [][]readerCell
	fg, bg := 39, 49
	for _, line := range strings.Split(raw, "\n") {
		var cells []readerCell
		for len(line) > 0 {
			if strings.HasPrefix(line, "\x1b[") {
				end := strings.IndexByte(line, 'm')
				if end < 0 {
					s.t.Fatalf("an escape sequence that is not a colour: %q", line)
				}
				fg, bg = applySGR(s.t, line[2:end], fg, bg)
				line = line[end+1:]
				continue
			}
			c, size := utf8.DecodeRuneInString(line)
			cells = append(cells, readerCell{Char: c, Fg: fg, Bg: bg})
			line = line[size:]
		}
		screen = append(screen, cells)
	}
	return screen
}

// hasTextColours tells whether a cell of the text of the reader has the
// colours of the settings, fg on bg (39 and 49 are the terminal's own).
//
// The background is that of every cell of the text. The text colour is that
// of every cell that holds a character. A cell that holds none may have it
// or the terminal's own: the display does not write a space into each of
// those but has the terminal erase them, and a terminal keeps the background
// of an erased cell and, some of them, no text colour. No one can see the
// text colour of a cell without text (issue #110).
func (c readerCell) hasTextColours(fg, bg int) bool {
	if c.Bg != bg {
		return false
	}
	return c.Fg == fg || (c.Char == ' ' && c.Fg == 39)
}

// applySGR applies the parameters of one "select graphic rendition" escape
// sequence to the current colours. Colours from the 256 colour table that
// are among the first sixteen are turned into their classic numbers.
func applySGR(t *testing.T, params string, fg, bg int) (int, int) {
	t.Helper()
	if params == "" {
		return 39, 49
	}
	fields := strings.Split(params, ";")
	for i := 0; i < len(fields); i++ {
		n, err := strconv.Atoi(fields[i])
		if err != nil {
			t.Fatalf("an escape sequence that is not a colour: %q", params)
		}
		switch {
		case n == 0:
			fg, bg = 39, 49
		case n == 39 || (n >= 30 && n <= 37) || (n >= 90 && n <= 97):
			fg = n
		case n == 49 || (n >= 40 && n <= 47) || (n >= 100 && n <= 107):
			bg = n
		case (n == 38 || n == 48) && i+2 < len(fields) && fields[i+1] == "5":
			index, err := strconv.Atoi(fields[i+2])
			if err != nil {
				t.Fatalf("an escape sequence that is not a colour: %q", params)
			}
			base := n - 8 // 30 for text, 40 for the background
			if index >= 8 && index < 16 {
				base, index = base+60, index-8
			}
			if n == 38 {
				fg = base + index
			} else {
				bg = base + index
			}
			i += 2
		}
		// anything else (bold, underline, ...) is not a colour
	}
	return fg, bg
}

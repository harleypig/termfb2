package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/harleypig/termreader/internal/app"
	"github.com/harleypig/termreader/internal/common"
)

// Helpers for the tests of the library and of the question about a book.

// The library most of these tests use: five books, of which the one of the
// test, book.fb2, is the second in the file and the first in the list. Every
// column puts them in an order of its own. In the order the list has without
// sorting (author, title):
//
//	# Author            Title          Sequence  Genre    line  Added  file
//	1 Asimov, Isaac     Foundation     Trantor   sf       31    2023   book.fb2
//	2 Bronte, Charlotte Villette                 romance  62    2020   zzz.fb2
//	3 Dickens, Charles  Bleak House    Chancery  prose    0     2022   bleak.fb2
//	4 Tolstoy, Leo      Anna Karenina  Russia    drama    16    2024   anna.fb2
//	5 Tolstoy, Leo      War and Peace  Epics     history  6     2021   peace.fb2
//
// Bleak House has a book file, and so has the open book; the files of the
// others are there but empty, so they cannot be opened. A test that wants a
// book that is gone says so (bookOptions.gone). Foundation was added by an earlier version,
// which saved the time with the local offset; the others have it in UTC.
func standardLibrary() bookOptions {
	paragraphs := func(title string) []string {
		var out []string
		for i := 1; i <= standardBookLines; i++ {
			out = append(out, fmt.Sprintf("%s, paragraph %02d.", title, i))
		}
		return out
	}
	return bookOptions{
		first: "Isaac", last: "Asimov", title: "Foundation", paragraphs: paragraphs("Foundation"),
		records: []common.BookRecord{
			{FilePath: "peace.fb2", FirstName: "Leo", LastName: "Tolstoy", Title: "War and Peace", Sequence: "Epics", Genre: "history",
				LineLast: 6, Added: "2021-05-05T10:00:00Z"},
			{FilePath: "book.fb2", FirstName: "Isaac", LastName: "Asimov", Title: "Foundation", Sequence: "Trantor", Genre: "sf",
				LineLast: 31, Added: "2023-03-03T03:00:00-07:00"},
			{FilePath: "bleak.fb2", FirstName: "Charles", LastName: "Dickens", Title: "Bleak House", Sequence: "Chancery", Genre: "prose",
				LineLast: 0, Added: "2022-02-02T10:00:00Z"},
			{FilePath: "zzz.fb2", FirstName: "Charlotte", LastName: "Bronte", Title: "Villette", Genre: "romance",
				LineLast: 62, Added: "2020-04-04T10:00:00Z", Completed: "2020-06-06T10:00:00Z"},
			{FilePath: "anna.fb2", FirstName: "Leo", LastName: "Tolstoy", Title: "Anna Karenina", Sequence: "Russia", Genre: "drama",
				LineLast: 16, Added: "2024-01-01T10:00:00Z", Completed: "2019-09-09T10:00:00Z"},
		},
		others: []bookOptions{
			{file: "bleak.fb2", first: "Charles", last: "Dickens", title: "Bleak House", paragraphs: paragraphs("Bleak House")},
		},
	}
}

const (
	// standardBookLines is the number of lines of each book file of the
	// standard library at any width: a paragraph on each line, and no empty
	// line for the section that begins the book. It is the 63 lines a record
	// gets by default (writeRecords).
	standardBookLines = 63
	// The titles of the standard library in the order it has without
	// sorting.
	standardOrder = "Foundation, Villette, Bleak House, Anna Karenina, War and Peace"
	// The title of the reader for the book of the standard library that is
	// open, where it was left.
	standardReaderTitle = "[50%] [32/63] I.Asimov - Foundation"
)

// manyBooks returns a library of n books of one author with the titles
// "Tale 01", "Tale 02", ..., which is also the order of the list; the book
// of the test is the first.
func manyBooks(n int) bookOptions {
	o := bookOptions{first: "Anna", last: "Scribe", title: tale(1), paragraphs: []string{"One."}}
	for i := 1; i <= n; i++ {
		file := fmt.Sprintf("tale-%02d.fb2", i)
		if i == 1 {
			file = "book.fb2"
		}
		o.records = append(o.records, common.BookRecord{FilePath: file, FirstName: "Anna", LastName: "Scribe", Title: tale(i), Genre: "prose", LineTotal: 2})
	}
	return o
}

func tale(i int) string {
	return fmt.Sprintf("Tale %02d", i)
}

// tales returns the titles of the books first to last of manyBooks, as
// titles has them.
func tales(first, last int) string {
	var out []string
	for i := first; i <= last; i++ {
		out = append(out, tale(i))
	}
	return strings.Join(out, ", ")
}

// openLibrary opens a book in a display and then the library, with F2.
func openLibrary(t *testing.T, o bookOptions) *shown {
	t.Helper()
	s := openBook(t, o)
	s.press("F2")
	if !s.display.libraryOpen {
		t.Fatal("F2 did not open the library")
	}
	return s
}

// file returns the path of a file in the directory of the test.
func (s *shown) file(name string) string {
	return filepath.Join(filepath.Dir(s.path), name)
}

// shownTime returns a saved time as the library shows it on the machine that
// runs the test: the date and the time to the minute in its local time zone.
// The exact text in a given zone is the test of the app package.
func shownTime(t *testing.T, saved string) string {
	t.Helper()
	at, err := time.Parse(time.RFC3339, saved)
	if err != nil {
		t.Fatal(err)
	}
	return at.Local().Format("2006-01-02 15:04")
}

// underTable returns what the line under the table shows of a text in the
// size of the window now: its beginning, as much as the line holds. A test
// that expects the path of a book there needs it, because the temporary
// directory of a test may have a long name, and on macOS it does
// (/var/folders/<two levels>/T/ and then the name of the test): the whole
// path does not fit into 78 cells. cut, which the program draws the line
// with, has a test of its own.
func (s *shown) underTable(text string) string {
	text = app.ShortenPaths(text, s.display.statusWidth())
	head, _ := cut(text, s.display.statusWidth(), s.display.cells)
	return strings.TrimRight(head, " ")
}

// wideEnoughFor makes the window wide enough for the line under the table
// to hold a text whole, and some more, for a reason in front of it.
func (s *shown) wideEnoughFor(text string) {
	s.t.Helper()
	s.resize(max(250, len(text)+120), 30)
}

// status returns the line under the table of the library.
func (s *shown) status() string {
	text := s.text()
	return text[len(text)-1]
}

// rows returns the cells of the rows of the table that show a book, as the
// screen has them: the number of the row first, and not the scroll bar of
// the rows if the table has one.
func (s *shown) rows() [][]string {
	var rows [][]string
	text := s.text()
	for _, line := range text[2 : len(text)-2] {
		if !strings.Contains(line, tableColumn) {
			continue
		}
		rows = append(rows, s.tableCells(line))
	}
	return rows
}

// header returns the names of the columns that are on the screen, "#" first.
// The mark of the column the list is sorted by, which is at the right end of
// the column, follows its name here. A column of which only the line in
// front of it is on the screen has no name here.
func (s *shown) header() []string {
	names := s.tableCells(s.text()[0])
	if last := len(names) - 1; last > 0 && names[last] == "" {
		names = names[:last]
	}
	for i, name := range names {
		for _, mark := range []string{markAscending, markDescending} {
			if rest, marked := strings.CutSuffix(name, mark); marked {
				names[i] = strings.TrimSpace(rest) + mark
			}
		}
	}
	return names
}

// tableCells returns the cells of a row of the table, a line of text: its
// last character is left out if it belongs to the scroll bar of the rows.
func (s *shown) tableCells(line string) []string {
	if r := []rune(line); len(r) > 0 && s.display.layout().rowsBar {
		line = string(r[:len(r)-1])
	}
	cells := strings.Split(line, tableColumn)
	for i, cell := range cells {
		cells[i] = strings.TrimSpace(cell)
	}
	return cells
}

// column returns one column of the rows on the screen.
func (s *shown) column(col int) string {
	var cells []string
	for _, row := range s.rows() {
		if col < len(row) {
			cells = append(cells, row[col])
		}
	}
	return strings.Join(cells, ", ")
}

// titles returns the titles of the books on the screen, in a table that
// shows its first columns.
func (s *shown) titles() string {
	return s.column(2)
}

// numbers returns the numbers of the rows on the screen.
func (s *shown) numbers() string {
	return s.column(0)
}

// reversed returns what is drawn in reverse video on the screen: for every
// row of the screen that has such cells, in their order, the row and the
// text of the cells without the spaces around it.
func (s *shown) reversed() (rows []int, texts []string) {
	s.t.Helper()
	buf := s.laidOut()
	for y := range s.display.height {
		var text strings.Builder
		for x := range s.display.width {
			if cell := buf.CellAt(x, y); cell != nil && cell.Style.Attrs&uv.AttrReverse != 0 {
				text.WriteString(cell.Content)
			}
		}
		if text.Len() > 0 {
			rows = append(rows, y)
			texts = append(texts, strings.TrimSpace(text.String()))
		}
	}
	return rows, texts
}

// wantSelected fails the test unless the cell with this text is the selected
// one, in the row of the table with this number, and nothing else on the
// screen is in reverse video. The line under the table must show status.
func (s *shown) wantSelected(number, cell, status string) {
	s.t.Helper()
	rows, texts := s.reversed()
	if len(rows) != 1 || texts[0] != cell {
		s.t.Errorf("in reverse video: %q in the rows %v, want only the cell %q", texts, rows, cell)
		return
	}
	if got := s.tableCells(s.text()[rows[0]-1])[0]; got != number {
		s.t.Errorf("the selected cell %q is in row %q, want %q", cell, got, number)
	}
	if got := s.status(); got != status {
		s.t.Errorf("the line under the table is %q, want %q", got, status)
	}
}

// typeText types a text, a character at a time.
func (s *shown) typeText(text string) {
	s.t.Helper()
	for _, char := range text {
		s.press(string(char))
	}
}

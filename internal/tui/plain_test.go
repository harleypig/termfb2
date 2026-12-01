package tui

import (
	"strings"
	"testing"
	"unicode/utf8"

	ui "github.com/VladimirMarkelov/clui"
	"github.com/harleypig/termfb2/internal/app"
)

// Tests for the texts that are made to fit before clui gets them (issue
// #93). clui keeps the sizes and the texts of its widgets without a
// terminal; what is drawn is tested by the terminal tests.

// shownBy returns the text clui draws for a text it is given: the text
// without its colour tags.
func shownBy(text string) string {
	return ui.UnColorizeText(text)
}

func TestTitleWidth(t *testing.T) {
	tests := []struct {
		name    string
		buttons ui.ViewButton
		want    int
	}{
		// the two large windows of the program: the corners only
		{"no buttons", ui.ButtonDefault, 38},
		// "[■]" in the place of the right corner, and a cell before it
		{"close", ui.ButtonClose, 35},
		// "[■]" after the left corner, and a cell after it
		{"maximize", ui.ButtonMaximize, 34},
		{"maximize and bottom", ui.ButtonMaximize | ui.ButtonBottom, 33},
		{"all", ui.ButtonClose | ui.ButtonMaximize | ui.ButtonBottom, 30},
	}
	for _, tt := range tests {
		window := ui.CreateWindow(0, 0, 40, 10, "title")
		window.SetTitleButtons(tt.buttons)
		if got := titleWidth(window); got != tt.want {
			t.Errorf("%s: titleWidth = %d, want %d", tt.name, got, tt.want)
		}
	}
}

// The title of a window is kept as it is meant, and the window holds what
// clui must be given for it at the width the window has: made anew from the
// title every time, never from what the window held before.
func TestFitWindowTitle(t *testing.T) {
	const title = "[1%] [1/63] J.<c:red>Doe - Tags <b:blue> in <c:red>titles"
	controls := &ControlList{mainWindow: ui.CreateWindow(0, 0, 80, 24, "TermFB2")}
	fixWindow(controls.mainWindow, ui.ButtonDefault)

	check := func(width int, want string) {
		t.Helper()
		setSize(controls.mainWindow, width, 24)
		// as often as the window is drawn
		for range 3 {
			fitWindowTitle(controls.mainWindow, controls.readerTitle)
		}
		got := controls.mainWindow.Title()
		if got != app.PlainTitle(title, width-2) {
			t.Errorf("at %d columns the window holds %q, want %q", width, got, app.PlainTitle(title, width-2))
		}
		if shown := shownBy(got); shown != want {
			t.Errorf("at %d columns the title is %q, want %q", width, shown, want)
		}
	}

	setReaderTitle(controls, title)
	if controls.readerTitle != title {
		t.Errorf("the title that is kept is %q, want %q", controls.readerTitle, title)
	}
	check(80, title)
	check(utf8.RuneCountInString(title)+2, title)
	check(40, "[1%] [1/63] J.<c:red>Doe - Tags <b:...")
	check(30, "[1%] [1/63] J.<c:red>Doe ...")
	// wider again: nothing of the title was lost
	check(80, title)

	// another title takes the place of the first
	setReaderTitle(controls, "[3%] [2/63] J.Doe - <")
	if got, want := controls.mainWindow.Title(), "[3%] [2/63] J.Doe - <<c:>"; got != want {
		t.Errorf("the window holds %q, want %q", got, want)
	}
}

func TestSetLibraryTitle(t *testing.T) {
	controls := &ControlList{bookListWindow: ui.CreateWindow(0, 0, 40, 24, "Book list")}
	fixWindow(controls.bookListWindow, ui.ButtonDefault)

	setLibraryTitle(controls, app.LibraryTitle("<c:red>"))
	if got, want := controls.bookListWindow.Title(), "Book list [<<c:>c:red>]"; got != want {
		t.Errorf("the window holds %q, want %q", got, want)
	}
	if controls.libraryTitle != "Book list [<c:red>]" {
		t.Errorf("the title that is kept is %q", controls.libraryTitle)
	}

	setLibraryTitle(controls, app.LibraryTitle("<c:red><b:blue><t:green><f:yellow>"))
	if got, want := shownBy(controls.bookListWindow.Title()), "Book list [<c:red><b:blue><t:green>..."; got != want {
		t.Errorf("the title is %q, want %q", got, want)
	}
}

// The bottom line of the library shows the beginning of its text at the
// width it has, and follows the width: the text itself is kept.
func TestLibraryStatus(t *testing.T) {
	const text = "<c:red>A title that <b:blue>begins with a tag"
	controls := &ControlList{bookInfoDetail: ui.CreateLabel(nil, 78, 1, "", ui.Fixed)}

	check := func(width int, want string) {
		t.Helper()
		setSize(controls.bookInfoDetail, width, 1)
		for range 3 {
			fitLibraryStatus(controls)
		}
		got := controls.bookInfoDetail.Title()
		if got != app.PlainFit(text, width, ui.AlignLeft) {
			t.Errorf("at %d columns the line holds %q, want %q", width, got, app.PlainFit(text, width, ui.AlignLeft))
		}
		if shown := shownBy(got); shown != want {
			t.Errorf("at %d columns the line shows %q, want %q", width, shown, want)
		}
		// clui does not cut it again
		if _, drawn := ui.AlignColorizedText(got, width, ui.AlignLeft); drawn != got {
			t.Errorf("at %d columns clui writes %q anew as %q", width, got, drawn)
		}
	}

	setLibraryStatus(controls, text)
	if controls.libraryStatus != text {
		t.Errorf("the text that is kept is %q, want %q", controls.libraryStatus, text)
	}
	check(78, text)
	check(25, "<c:red>A title that <b:bl")
	check(7, "<c:red>")
	check(3, "<c:")
	check(78, text)

	setLibraryStatus(controls, "")
	if got := controls.bookInfoDetail.Title(); got != "" {
		t.Errorf("the empty line holds %q", got)
	}

	// before the dialog has its bottom line there is nothing to fit
	fitLibraryStatus(&ControlList{})
}

// newCellTable returns a table with the columns of the library that is
// width cells wide and has rows rows.
func newCellTable(width, rows int, lines, numbers bool) *ui.TableView {
	table := ui.CreateTableView(nil, minWidth, minHeight, 1)
	var columns []ui.Column
	for _, w := range []int{16, 25, 5, 9, 8, 20, 20, 100} {
		columns = append(columns, ui.Column{Title: "column", Width: w})
	}
	table.SetColumns(columns)
	table.SetShowLines(lines)
	table.SetShowRowNumber(numbers)
	table.SetRowCount(rows)
	setSize(table, width, 21)
	return table
}

// The width of a cell on the screen. The numbers are those of the screen:
// the terminal tests find the same cells there (in a terminal that is two
// columns wider than the table).
func TestCellWidth(t *testing.T) {
	tests := []struct {
		name           string
		width, rows    int
		lines, numbers bool
		// the widths of the columns, as far as they are on the screen
		want []int
	}{
		// 200 columns: #│16│25│5│9│8│20│20│ and 85 of the last column
		{"wide", 198, 4, true, true, []int{16, 25, 5, 9, 8, 20, 20, 85}},
		// 80 columns: #│16│25│5│9│8│ and 7 of the sixth column
		{"80 columns", 78, 4, true, true, []int{16, 25, 5, 9, 8, 7}},
		// 40 columns: #│16│ and 18 of the second column
		{"40 columns", 38, 4, true, true, []int{16, 18}},
		{"the smallest terminal", 25, 4, true, true, []int{16, 5}},
		// the second column ends where the table ends
		{"a column fits exactly", 45, 4, true, true, []int{16, 25}},
		{"one more", 46, 4, true, true, []int{16, 25}},
		{"the first cell of the next column", 47, 4, true, true, []int{16, 25, 1}},
		// two digits for the number of a row
		{"ten rows", 38, 10, true, true, []int{16, 17}},
		{"no rows", 38, 0, true, true, []int{16, 18}},
		{"no lines", 38, 4, false, true, []int{16, 20}},
		{"no numbers", 38, 4, true, false, []int{16, 20}},
		{"no numbers and no lines", 38, 4, false, false, []int{16, 21}},
	}
	for _, tt := range tests {
		table := newCellTable(tt.width, tt.rows, tt.lines, tt.numbers)
		for col := range table.Columns() {
			want := 0
			if col < len(tt.want) {
				want = tt.want[col]
			}
			if got := cellWidth(table, col); got != want {
				t.Errorf("%s: column %d is %d cells wide, want %d", tt.name, col+1, got, want)
			}
		}
		for _, col := range []int{-1, len(table.Columns())} {
			if got := cellWidth(table, col); got != 0 {
				t.Errorf("%s: column %d, which the table has not got, is %d cells wide", tt.name, col+1, got)
			}
		}
	}
}

// A table that is scrolled sideways: the columns are counted from the first
// one that is on the screen.
func TestCellWidthScrolled(t *testing.T) {
	table := newCellTable(38, 4, true, true)
	// clui v1.2.1 has no call that selects a given column, only one that
	// selects the last column for a number that is too large
	table.SetSelectedCol(len(table.Columns()))
	if first, _, _, _ := table.VisibleArea(); first != 7 {
		t.Fatalf("the table is scrolled to column %d, not to its last one", first+1)
	}
	// #│ and 35 of the 100 cells of the column; the last cell of the table
	// is the scroll bar
	if got := cellWidth(table, 7); got != 35 {
		t.Errorf("the last column is %d cells wide, want 35", got)
	}
}

// The text of a cell is what fits into the cell, with the tags out of clui's
// way; clui does not cut it again.
func TestLibraryCell(t *testing.T) {
	table := newCellTable(38, 4, true, true)
	tests := []struct {
		col   int
		align ui.Align
		text  string
		shown string
	}{
		{0, ui.AlignLeft, "<c:red>Lee, <b:blue>Ann", "<c:red>Lee, <b:b"},
		{0, ui.AlignLeft, "Doe, Jane", "Doe, Jane"},
		{1, ui.AlignLeft, "<c:red>A title that begins with a tag", "<c:red>A title tha"},
		{1, ui.AlignLeft, "Plain", "Plain"},
		{1, ui.AlignRight, "A title that ends with a tag<c:red>", " with a tag<c:red>"},
		// not on the screen
		{2, ui.AlignRight, "100%", ""},
	}
	for _, tt := range tests {
		got := libraryCell(table, tt.col, tt.align, tt.text)
		width := cellWidth(table, tt.col)
		if shown := shownBy(got); shown != tt.shown {
			t.Errorf("column %d, %q: the cell shows %q, want %q", tt.col+1, tt.text, shown, tt.shown)
		}
		if _, drawn := ui.AlignColorizedText(got, width, tt.align); drawn != got {
			t.Errorf("column %d, %q: clui writes %q anew as %q", tt.col+1, tt.text, got, drawn)
		}
		if !strings.Contains(tt.text, "<") && utf8.RuneCountInString(tt.text) <= width && got != tt.text {
			t.Errorf("column %d: the plain text %q that fits is handed on as %q", tt.col+1, tt.text, got)
		}
	}
}

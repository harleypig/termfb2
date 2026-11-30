package tui

import (
	"testing"
	"unicode/utf8"

	ui "github.com/VladimirMarkelov/clui"
	"github.com/harleypig/termfb2/internal/common"
	"github.com/harleypig/termfb2/internal/db"
	term "github.com/nsf/termbox-go"
)

// The reader widget keeps its lines and top line without a terminal, so the
// order of the calls in setReaderPosition can be tested. A widget is left at
// some line of a book and then given another book.
func TestSetReaderPosition(t *testing.T) {
	tests := []struct {
		name string
		// the book that is open and the line it is left at; 0 lines for a
		// reader that has not shown a book yet
		oldLines, oldTop int
		// the book to show and the line to show it from
		lines, position int
	}{
		{"first book", 0, 0, 200, 0},
		{"first book from the middle", 0, 0, 200, 120},
		{"first book from the last line", 0, 0, 200, 199},
		{"longer book", 100, 40, 300, 250},
		{"shorter book", 300, 250, 100, 40},
		{"shorter book than the line the old one is left at", 300, 250, 100, 99},
		{"same length", 200, 50, 200, 50},
		{"same length, another line", 200, 50, 200, 0},
		// clui: SetLineCount(n) does nothing if the top line is n
		{"as many lines as the line the old book is left at", 500, 200, 200, 10},
		{"as many lines as the line the old book is left at, from the beginning", 500, 200, 200, 0},
		{"as many lines as the line the old book is left at, from the last line", 500, 200, 200, 199},
		{"old book left at its last line", 201, 200, 200, 30},
		{"book of one line", 500, 1, 1, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reader := ui.CreateTextReader(nil, minWidth, minHeight, 1)
			if tt.oldLines > 0 {
				reader.SetLineCount(tt.oldLines)
				reader.SetTopLine(tt.oldTop)
				if reader.LineCount() != tt.oldLines || reader.TopLine() != tt.oldTop {
					t.Fatalf("setup: reader at %d of %d, want %d of %d",
						reader.TopLine(), reader.LineCount(), tt.oldTop, tt.oldLines)
				}
			}

			// what the callback reported last is what the title would show
			// if it were left to the callback
			lastTop, lastTotal := -1, -1
			reader.OnPositionChanged(func(topLine, totalLines int) {
				lastTop, lastTotal = topLine, totalLines
			})

			setReaderPosition(reader, tt.lines, tt.position)

			if reader.LineCount() != tt.lines || reader.TopLine() != tt.position {
				t.Errorf("reader at %d of %d, want %d of %d",
					reader.TopLine(), reader.LineCount(), tt.position, tt.lines)
			}
			if lastTop != tt.position || lastTotal != tt.lines {
				t.Errorf("last reported position = %d of %d, want %d of %d",
					lastTop, lastTotal, tt.position, tt.lines)
			}
		})
	}
}

// Pins the clui v1.2.1 behaviour that setReaderPosition works around. If
// this fails after a clui update, the workaround may not be needed anymore.
func TestReaderSetLineCountQuirk(t *testing.T) {
	reader := ui.CreateTextReader(nil, minWidth, minHeight, 1)
	reader.SetLineCount(500)
	reader.SetTopLine(200)

	reader.SetLineCount(200)

	if reader.LineCount() != 500 {
		t.Errorf("line count = %d, want 500: clui no longer ignores SetLineCount(n) at top line n",
			reader.LineCount())
	}
}

// The table keeps its row count and selection without a terminal.
func TestSetLibraryRowCount(t *testing.T) {
	tests := []struct {
		name            string
		rows, selected  int
		newRows         int
		wantSelectedRow int
	}{
		{"list gets shorter than the selection", 10, 9, 3, 2},
		{"last row deleted", 5, 4, 4, 3},
		{"selection still inside", 10, 2, 5, 2},
		{"list gets longer", 3, 2, 10, 2},
		{"list becomes empty", 4, 2, 0, -1},
		{"only row deleted", 1, 0, 0, -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			table := ui.CreateTableView(nil, minWidth, minHeight, 1)
			table.SetRowCount(tt.rows)
			// clui has no call that selects a given row, so the selection is
			// moved down with the arrow key
			for table.SelectedRow() < tt.selected {
				before := table.SelectedRow()
				table.ProcessEvent(ui.Event{Type: ui.EventKey, Key: term.KeyArrowDown})
				if table.SelectedRow() == before {
					t.Skipf("cannot move the selection without a terminal (stuck at %d)", before)
				}
			}

			setLibraryRowCount(table, tt.newRows)

			if got := table.RowCount(); got != tt.newRows {
				t.Errorf("row count = %d, want %d", got, tt.newRows)
			}
			if got := table.SelectedRow(); got != tt.wantSelectedRow {
				t.Errorf("selected row = %d, want %d", got, tt.wantSelectedRow)
			}
		})
	}
}

// A list that was empty has no selected row (-1), and clui leaves it so when
// the rows come back. setLibraryRowCount selects the first row then: without
// a selected row Enter and Delete do nothing.
func TestSetLibraryRowCountSelectsARowAgain(t *testing.T) {
	tests := []struct {
		name string
		// the row counts the table is given one after another
		counts          []int
		wantSelectedRow int
	}{
		{"library that is empty when the dialog opens", []int{0}, -1},
		{"filter matched nothing, then is cleared", []int{5, 0, 5}, 0},
		{"filter matched nothing, then one book", []int{5, 0, 1}, 0},
		{"empty twice", []int{5, 0, 0, 3}, 0},
		{"empty again", []int{5, 0, 5, 0}, -1},
		{"empty library that gets books", []int{0, 4}, 0},
		{"never empty", []int{5, 2, 5}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			table := ui.CreateTableView(nil, minWidth, minHeight, 1)
			// what the table reported last is what the bottom line would
			// show if it were left to the callback
			reported := -1
			table.OnSelectCell(func(col, row int) { reported = row })

			for _, count := range tt.counts {
				setLibraryRowCount(table, count)
			}

			last := tt.counts[len(tt.counts)-1]
			if got := table.RowCount(); got != last {
				t.Errorf("row count = %d, want %d", got, last)
			}
			if got := table.SelectedRow(); got != tt.wantSelectedRow {
				t.Errorf("selected row = %d, want %d", got, tt.wantSelectedRow)
			}
			if reported >= last && last > 0 {
				t.Errorf("the table reported the selection of row %d of %d", reported, last)
			}
		})
	}
}

// The row that is selected again is on the screen, also if the list was
// scrolled down before the filter emptied it.
func TestSetLibraryRowCountShowsTheRowItSelects(t *testing.T) {
	table := ui.CreateTableView(nil, minWidth, minHeight, 1)
	table.SetRowCount(40)
	for table.SelectedRow() < 30 {
		before := table.SelectedRow()
		table.ProcessEvent(ui.Event{Type: ui.EventKey, Key: term.KeyArrowDown})
		if table.SelectedRow() == before {
			t.Skipf("cannot move the selection without a terminal (stuck at %d)", before)
		}
	}
	if _, firstRow, _, _ := table.VisibleArea(); firstRow == 0 {
		t.Fatal("setup: the table did not scroll down with the selection")
	}

	setLibraryRowCount(table, 0)
	setLibraryRowCount(table, 40)

	if got := table.SelectedRow(); got != 0 {
		t.Errorf("selected row = %d, want 0", got)
	}
	if _, firstRow, _, _ := table.VisibleArea(); firstRow != 0 {
		t.Errorf("the first row on the screen is %d, want the selected row 0", firstRow)
	}
}

// Pins the clui v1.2.1 behaviour that setLibraryRowCount works around. If
// this fails after a clui update, SetSelectedRow may select the row it is
// given and the workaround may not be needed anymore.
func TestTableSetSelectedRowQuirk(t *testing.T) {
	table := ui.CreateTableView(nil, minWidth, minHeight, 1)
	table.SetRowCount(0)
	table.SetSelectedRow(table.SelectedRow())
	if table.SelectedRow() != -1 {
		t.Fatalf("setup: selected row = %d, want -1 for an empty table", table.SelectedRow())
	}

	table.SetRowCount(5)
	table.SetSelectedRow(0)

	if table.SelectedRow() != -1 {
		t.Errorf("selected row = %d, want -1: clui's SetSelectedRow now selects a row inside the list",
			table.SelectedRow())
	}
}

// The table draws the sort mark over the last character of a column header,
// so a column must be wider than its name to keep the name whole.
func TestLibraryColumnsHaveRoomForTheSortMark(t *testing.T) {
	library, err := db.InitDb(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	cols := libraryColumns(library)
	if len(cols) != 8 {
		t.Fatalf("%d columns, want 8", len(cols))
	}
	for _, c := range cols {
		if c.Width <= utf8.RuneCountInString(c.Title) {
			t.Errorf("column %q is %d wide: no room for the sort mark", c.Title, c.Width)
		}
		if c.Sort != ui.SortNone {
			t.Errorf("column %q has a sort mark in the default order", c.Title)
		}
	}
}

// The library keeps its order while the program runs; the columns of a
// dialog that is opened again carry the mark of that order.
func TestLibraryColumnsShowTheSortOrder(t *testing.T) {
	tests := []struct {
		name  string
		field string
		asc   bool
		// the title of the marked column, "" for none
		wantColumn string
		wantSort   ui.SortOrder
	}{
		{"default order", common.FIELD_AUTHOR, true, "", ui.SortNone},
		{"author descending", common.FIELD_AUTHOR, false, "Author", ui.SortDesc},
		{"title descending", common.FIELD_TITLE, false, "Title", ui.SortDesc},
		{"done ascending", common.FIELD_PERCENT, true, "Done", ui.SortAsc},
		{"sequence ascending", common.FIELD_SEQUENCE, true, "Sequence", ui.SortAsc},
		{"file path descending", common.FIELD_FILEPATH, false, "FilePath", ui.SortDesc},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			library, err := db.InitDb(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			library.SetSortMode(tt.field, tt.asc)

			for _, c := range libraryColumns(library) {
				want := ui.SortNone
				if c.Title == tt.wantColumn {
					want = tt.wantSort
				}
				if c.Sort != want {
					t.Errorf("column %q: sort mark %v, want %v", c.Title, c.Sort, want)
				}
			}
		})
	}
}

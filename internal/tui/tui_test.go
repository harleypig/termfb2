package tui

import (
	"testing"
	"unicode/utf8"

	ui "github.com/VladimirMarkelov/clui"
	"github.com/harleypig/termfb2/internal/app"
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

// tableTop returns the first row of the table that is on the screen.
func tableTop(table *ui.TableView) int {
	_, top, _, _ := table.VisibleArea()
	return top
}

// newTestTable returns a table of rows rows and the given height that was
// scrolled with the arrow keys: the selection went down to the row lowest
// and then up to the row selected. The table scrolls only as far as it must,
// so the first row on the screen is where going down left it, unless going
// up passed it.
func newTestTable(t *testing.T, height, rows, lowest, selected int) *ui.TableView {
	t.Helper()

	// as the dialog creates it; the window then gives it the height that is
	// left in the terminal, which is never less
	table := ui.CreateTableView(nil, minWidth, minHeight, 1)
	table.SetSize(minWidth, height)
	if _, got := table.Size(); got != height {
		t.Fatalf("setup: the table is %d rows high, want %d", got, height)
	}
	table.SetRowCount(rows)
	for _, step := range []struct {
		key  term.Key
		done func() bool
	}{
		{term.KeyArrowDown, func() bool { return table.SelectedRow() >= lowest }},
		{term.KeyArrowUp, func() bool { return table.SelectedRow() <= selected }},
	} {
		for !step.done() {
			before := table.SelectedRow()
			table.ProcessEvent(ui.Event{Type: ui.EventKey, Key: step.key})
			if table.SelectedRow() == before {
				t.Fatalf("setup: the selection is stuck at row %d", before)
			}
		}
	}
	if table.SelectedRow() != selected {
		t.Fatalf("setup: selected row = %d, want %d", table.SelectedRow(), selected)
	}
	return table
}

// Issue #78: a list that was scrolled down and then got shorter was drawn
// from the row it had been scrolled to, which the list no longer had, or
// without its first rows.
func TestSetLibraryRowCountScrollsToRowsOfTheList(t *testing.T) {
	// the table of the library in a terminal of 80x24, as in the issue
	const height = 21
	const page = height - tableFixedRows

	tests := []struct {
		name string
		// the list before, how far down the selection went and where it is
		rows, lowest, selected int
		// the first row on the screen before: to see that the setup is the
		// case that is meant
		top     int
		newRows int
		// the selected row and the first row on the screen afterwards
		wantSelected, wantTop int
	}{
		{"Page Down twice, then a filter that leaves nine", 45, 36, 36, 19, 9, 8, 0},
		{"filter that leaves one", 45, 36, 36, 19, 1, 0, 0},
		{"filter that leaves exactly a page", 45, 36, 36, 19, page, page - 1, 0},
		{"filter that leaves nothing", 45, 36, 36, 19, 0, -1, 0},
		{"last row of a list one longer than a page deleted", page + 1, page, page, 1, page, page - 1, 0},
		{"last row of a long list deleted", 45, 44, 44, 27, 44, 43, 26},
		{"shorter, but still longer than a page", 45, 44, 44, 27, 30, 29, 12},
		{"shorter list, selection still in it but above the last page", 45, 36, 20, 19, 30, 20, 12},
		{"row deleted in the middle of a scrolled list", 45, 36, 30, 19, 44, 30, 19},
		{"sorted: as many rows as before", 45, 36, 36, 19, 45, 36, 19},
		{"list gets longer", 30, 29, 29, 12, 45, 29, 12},
		{"not scrolled", 45, 5, 5, 0, 9, 5, 0},
		{"not scrolled, selection past the end", 45, 15, 15, 0, 9, 8, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			table := newTestTable(t, height, tt.rows, tt.lowest, tt.selected)
			if got := tableTop(table); got != tt.top {
				t.Fatalf("setup: the first row on the screen is %d, want %d", got, tt.top)
			}
			reported := -2
			table.OnSelectCell(func(col, row int) { reported = row })

			setLibraryRowCount(table, tt.newRows)

			if got := table.RowCount(); got != tt.newRows {
				t.Errorf("row count = %d, want %d", got, tt.newRows)
			}
			if got := table.SelectedRow(); got != tt.wantSelected {
				t.Errorf("selected row = %d, want %d", got, tt.wantSelected)
			}
			if got := tableTop(table); got != tt.wantTop {
				t.Errorf("the first row on the screen is %d, want %d", got, tt.wantTop)
			}
			// what the bottom line would show if it were left to the callback
			if reported != -2 && tt.newRows > 0 && reported != tt.wantSelected {
				t.Errorf("the table reported row %d last, want the selected row %d", reported, tt.wantSelected)
			}
		})
	}
}

// The filter of the issue typed and cleared again, and what the arrow keys do
// after it: the table is left in a state clui can go on with.
func TestSetLibraryRowCountFilterAndBack(t *testing.T) {
	const height = 21
	table := newTestTable(t, height, 45, 36, 36)

	setLibraryRowCount(table, 9)
	setLibraryRowCount(table, 45)

	if got := table.SelectedRow(); got != 8 {
		t.Errorf("selected row = %d, want 8", got)
	}
	if got := tableTop(table); got != 0 {
		t.Errorf("the first row on the screen is %d, want 0", got)
	}

	// down to the last row of the page and one further: the list scrolls by
	// one row
	for i := 0; i < 10; i++ {
		table.ProcessEvent(ui.Event{Type: ui.EventKey, Key: term.KeyArrowDown})
	}
	if got, top := table.SelectedRow(), tableTop(table); got != 18 || top != 1 {
		t.Errorf("after ten times Down: selected row %d, first row on the screen %d; want 18 and 1", got, top)
	}
}

// Every list the table can be left with, after every list it can come from:
// the table does what app.LibraryRows decides. That the decision is right is
// tested there.
func TestSetLibraryRowCountDoesWhatLibraryRowsDecides(t *testing.T) {
	const height = minHeight
	const page = height - tableFixedRows

	for rows := 0; rows <= 3*page; rows += 4 {
		for lowest := 0; lowest < max(rows, 1); lowest += 3 {
			for selected := lowest; selected >= 0; selected -= 5 {
				for newRows := 0; newRows <= 3*page+2; newRows++ {
					table := newTestTable(t, height, rows, lowest, selected)
					if rows == 0 {
						// as the dialog leaves a table without rows
						setLibraryRowCount(table, 0)
					}
					oldSelected, oldTop := table.SelectedRow(), tableTop(table)
					wantSelected, wantTop := app.LibraryRows(oldSelected, oldTop, newRows, page)

					setLibraryRowCount(table, newRows)

					if table.RowCount() != newRows || table.SelectedRow() != wantSelected || tableTop(table) != wantTop {
						t.Fatalf("%d rows, row %d selected, row %d first on the screen, then %d rows: "+
							"%d rows, selected row %d, first row on the screen %d; want selected row %d, first row %d",
							rows, oldSelected, oldTop, newRows,
							table.RowCount(), table.SelectedRow(), tableTop(table), wantSelected, wantTop)
					}
				}
			}
		}
	}
}

// A table that gets another height (the terminal was resized) is given the
// number of rows it has: a taller table shows the rows above the ones it
// showed, a shorter one keeps the selected row on the screen.
func TestSetLibraryRowCountAfterTheTableWasResized(t *testing.T) {
	tests := []struct {
		name string
		// a table of 21 rows height (18 books on the screen) with 45 books
		lowest, selected, top int
		newHeight             int
		wantTop               int
	}{
		{"taller than the list", 44, 44, 27, 60, 0},
		{"taller", 44, 44, 27, 33, 15},
		{"shorter, the selected row was the last one on the screen", 36, 36, 19, 14, 26},
		{"shorter, the selected row is still on the screen", 36, 20, 19, 14, 19},
		{"same height", 36, 36, 19, 21, 19},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			table := newTestTable(t, 21, 45, tt.lowest, tt.selected)
			if got := tableTop(table); got != tt.top {
				t.Fatalf("setup: the first row on the screen is %d, want %d", got, tt.top)
			}

			table.SetSize(minWidth, tt.newHeight)
			if _, got := table.Size(); got != tt.newHeight {
				t.Fatalf("setup: the table is %d rows high, want %d", got, tt.newHeight)
			}
			setLibraryRowCount(table, table.RowCount())

			if got := table.RowCount(); got != 45 {
				t.Errorf("row count = %d, want 45", got)
			}
			if got := table.SelectedRow(); got != tt.selected {
				t.Errorf("selected row = %d, want %d", got, tt.selected)
			}
			if got := tableTop(table); got != tt.wantTop {
				t.Errorf("the first row on the screen is %d, want %d", got, tt.wantTop)
			}
		})
	}
}

// Pins the clui v1.2.1 behaviour that setLibraryRowCount works around when
// it scrolls the table itself: a table that was scrolled down goes on showing
// the row it was scrolled to when all its rows would fit on the screen. If
// this fails after a clui update, scrollTableTo may not be needed anymore.
func TestTableKeepsItsFirstRowQuirk(t *testing.T) {
	table := newTestTable(t, 21, 45, 36, 36)
	if got := tableTop(table); got != 19 {
		t.Fatalf("setup: the first row on the screen is %d, want 19", got)
	}

	// as the dialog did it before: the selection is limited to the list
	table.SetRowCount(9)
	table.SetSelectedRow(table.SelectedRow())
	table.EnsureRowVisible()

	if table.SelectedRow() != 8 {
		t.Fatalf("selected row = %d, want 8", table.SelectedRow())
	}
	if got := tableTop(table); got != 19 {
		t.Errorf("the first row on the screen is %d, want 19 still: clui now scrolls a short list back", got)
	}
}

// selectTableRow relies on SetSelectedRow taking a row past the end for the
// last row, whatever was selected before.
func TestSelectTableRow(t *testing.T) {
	for _, from := range []int{-1, 0, 7, 44} {
		for _, row := range []int{-1, 0, 1, 7, 30, 44, 100} {
			table := ui.CreateTableView(nil, minWidth, minHeight, 1)
			table.SetRowCount(45)
			selectTableRow(table, from)
			if table.SelectedRow() != from {
				t.Fatalf("setup: selected row = %d, want %d", table.SelectedRow(), from)
			}

			selectTableRow(table, row)

			if got := table.SelectedRow(); got != row {
				t.Errorf("from row %d: selected row = %d, want %d", from, got, row)
			}
			if got := table.RowCount(); got != row+1 {
				t.Errorf("from row %d to row %d: row count = %d, want %d", from, row, got, row+1)
			}
		}
	}
}

// scrollTableTo from every row the table can be scrolled to, to every row.
func TestScrollTableTo(t *testing.T) {
	const height = minHeight
	const page = height - tableFixedRows
	const rows = 4 * page

	for from := 0; from <= rows-page; from++ {
		for to := 0; to <= rows-page; to++ {
			// the row that is selected when the table has been scrolled down
			// to from with the arrow keys
			lowest := from + page - 1
			if from == 0 {
				lowest = 0
			}
			table := newTestTable(t, height, rows, lowest, lowest)
			if got := tableTop(table); got != from {
				t.Fatalf("setup: the first row on the screen is %d, want %d", got, from)
			}

			scrollTableTo(table, to, page)

			if got := tableTop(table); got != to {
				t.Fatalf("from row %d: the first row on the screen is %d, want %d", from, got, to)
			}
		}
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

	cols := libraryColumns(app.LibrarySortMark(library))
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

			for _, c := range libraryColumns(app.LibrarySortMark(library)) {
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

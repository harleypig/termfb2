package tui

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/harleypig/termreader/internal/app"
	cf "github.com/harleypig/termreader/internal/config"
)

// The open list of the settings screen (#231): Enter on a setting with a
// fixed list of values - on and off, a choice, a colour, a value of
// readerTopLine, a number of ten values or fewer, so that the mouse can
// change it too - opens its values in a window over the screen, the value
// the setting has selected. Up and Down move, and in the grid of the
// colours Left and Right too; Enter or a click takes the selected value,
// which is the same change as stepping to it with Left and Right. Escape,
// or a click outside the window, closes it and changes nothing; the click
// after the one that opened it does nothing on the same cell, which is
// where the second click of a double click lands. Every
// other key does nothing while it is open, but F1, which shows its keys
// over it, and the keys that work everywhere.
//
// The colours open as a grid, as many columns as the width holds of the
// widest name, the others as one column. A value held in a form the list
// does not offer (a colour with bold, a text of readerEndMark of its own)
// is a row of its own above the others, marked with where it was set, and
// selected; the screen cannot change such a setting, so taking another
// value refuses as Left and Right do, with the same notice, and the list
// stays open.
//
//	║ ╔textColor═══════════════════════════════════╗ ║
//	║ ║ default  black   red    [green]  yellow    ║ ║
//	║ ║ blue     magenta cyan    white             ║ ║
//	║ ╚════════════════════════════════════════════╝ ║

// onOffValues are the values the open list offers for a setting that is on
// or off, and for a value of readerTopLine.
var onOffValues = []string{"on", "off"}

// valueList is the open list while open is set.
type valueList struct {
	open bool
	// values are the values offered, and grid tells that they are colours,
	// shown as a grid.
	values []string
	grid   bool
	// written is the value of the setting where it is none of values, as it
	// is written; empty for none. It is the first entry.
	written string
	// at is the selected entry and top the first row of entries on the
	// screen.
	at, top int
	// byClick tells that a click in column clickX of row clickY of the
	// terminal opened the list and that no click and no key came since: the
	// next click there is the second half of a double click, and does
	// nothing. Position only, not time: the update has no clock.
	byClick        bool
	clickX, clickY int
}

// entryOf returns the index in values of entry e, and false for the entry
// of the written value.
func (l valueList) entryOf(e int) (int, bool) {
	if l.written == "" {
		return e, true
	}
	return e - 1, e > 0
}

// settingValues returns the values the open list offers for a row of the
// settings screen, whether they are a grid, and false for a row that has no
// fixed list: a number of more than listedNumbers values, or readerTopLine
// in a form whose values are no rows.
func settingValues(s cf.Setting, item settingItem) (values []string, grid, ok bool) {
	switch {
	case item.name != "", s.Kind == cf.KindOnOff:
		return onOffValues, false, true
	case s.Kind == cf.KindChoice:
		return s.Choices, false, true
	case s.Kind == cf.KindColour:
		return s.Choices, true, true
	case s.Kind == cf.KindNumber:
		values, ok := numberValues(s)
		return values, false, ok
	}
	return nil, false, false
}

// listedNumbers is the most values a number setting takes for the open list
// to offer them: few enough that the mouse, which cannot type, picks one
// from a list a glance takes in.
const listedNumbers = 10

// numberValues returns every value a number setting takes, in order - 0
// where it means something below Min, then Min to Max - and false where
// they are more than listedNumbers or have no upper bound.
func numberValues(s cf.Setting) ([]string, bool) {
	if s.Max == 0 {
		return nil, false
	}
	var values []string
	if s.ZeroMeans != "" && s.Min > 0 {
		values = append(values, "0")
	}
	for n := s.Min; n <= s.Max; n++ {
		values = append(values, strconv.Itoa(n))
	}
	return values, len(values) <= listedNumbers
}

// rowValue returns the value of a row of the settings screen in the spelling
// of its open list: for a value of readerTopLine on or off.
func rowValue(s cf.Setting, item settingItem) string {
	if item.name == "" {
		return s.Value
	}
	if slices.Contains(strings.Fields(s.Value), item.name) {
		return "on"
	}
	return "off"
}

// valuesOpened returns the display after Enter on the settings screen: the
// open list of the selected row, its value selected, or for a row without
// a list what Enter did before there was one - the next value.
func (d display) valuesOpened() display {
	s, item := d.settings.selected()
	values, grid, ok := settingValues(s, item)
	if !ok {
		return d.settingStepped(1)
	}

	l := valueList{open: true, values: values, grid: grid}
	current := rowValue(s, item)
	if i := slices.Index(values, current); i >= 0 {
		l.at = i
	} else {
		l.written = current
	}
	d.settings.values = l
	return d.valuesFitted()
}

// valuesPressed returns the display after a key while the open list is
// open (the keys of app.ViewSettingValues).
func (d display) valuesPressed(key tea.Key) display {
	switch moveOf(key) {
	case moveLineUp:
		return d.valueMoved(-1, 0)
	case moveLineDown:
		return d.valueMoved(1, 0)
	case moveLeft:
		return d.valueMoved(0, -1)
	case moveRight:
		return d.valueMoved(0, 1)
	}

	switch known, _ := appKey(key); known {
	case app.KeyEnter:
		return d.valueTaken(d.settings.values.at)
	case app.KeyEscape:
		d.settings.values = valueList{}
	}
	return d
}

// valueMoved returns the display with the entry selected that is rows rows
// below and cols columns right of the selected one, in the rows the open
// list shows now: in a shorter row the last entry of it, and at an edge no
// move.
func (d display) valueMoved(rows, cols int) display {
	box := d.valuesLayout()
	at := d.settings.values.at
	r, c := box.place(at)
	if cols != 0 {
		c += cols
		if c < 0 || c >= len(box.lines[r]) {
			return d
		}
		d.settings.values.at = box.lines[r][c]
		return d.valuesFitted()
	}

	// the written value can have more than one row: they are passed over
	for r += rows; r >= 0 && r < len(box.lines); r += rows {
		if e := box.lines[r][min(c, len(box.lines[r])-1)]; e != at {
			d.settings.values.at = e
			return d.valuesFitted()
		}
	}
	return d
}

// valueTaken returns the display after entry e of the open list was taken:
// the list closed, and the setting given the value as Left and Right give
// it one. Where the screen cannot change the setting it is refused the same
// way, and the list stays open at its place (#160). The written value, or
// the value the row has, changes nothing.
func (d display) valueTaken(e int) display {
	s, item := d.settings.selected()
	l := d.settings.values
	i, ok := l.entryOf(e)
	if ok && !settingEditable(s) {
		return d.settingStepped(1)
	}
	d.settings.values = valueList{}

	if !ok {
		return d
	}
	value := l.values[i]
	switch {
	case value == rowValue(s, item):
		return d
	case item.name != "":
		// a value of readerTopLine has two values: the other one is the
		// next
		return d.settingStepped(1)
	}
	return d.settingSet(s.Name, value)
}

// valuesClicked returns the display after a click in column x of row y of
// the terminal while the open list is open: a click on an entry takes it,
// one elsewhere in its window does nothing, and one outside the window
// closes it and does nothing else. The first click after a click opened the
// list does nothing where it lands on the cell of that click.
func (d display) valuesClicked(x, y int) display {
	l := d.settings.values
	d.settings.values.byClick = false
	if l.byClick && x == l.clickX && y == l.clickY {
		return d
	}

	box := d.valuesLayout()
	if x < box.x || x >= box.x+box.width || y < box.y || y >= box.y+box.height {
		d.settings.values = valueList{}
		return d
	}
	if e, ok := box.entryAt(x, y); ok {
		return d.valueTaken(e)
	}
	return d
}

// valuesFitted returns the display with the open list scrolled so that its
// selected entry is on the screen.
func (d display) valuesFitted() display {
	d.settings.values.top = d.valuesLayout().top
	return d
}

// valuesBox is where the open list is on the screen.
type valuesBox struct {
	// x, y, width and height are the window, its frame included.
	x, y, width, height int
	// lines are the entries row by row: the written value alone, then the
	// values, cols of them in a row.
	lines [][]int
	// left is the column the first column of entries begins in, and cell the
	// width of a column of entries.
	left, cell int
	// top is the first row of lines on the screen, and rows how many are.
	top, rows int
	// written are the rows of the written value, the first rows of lines.
	written []string
}

// place returns the row of lines and the column in it of entry e.
func (b valuesBox) place(e int) (row, col int) {
	for r, line := range b.lines {
		if c := slices.Index(line, e); c >= 0 {
			return r, c
		}
	}
	return 0, 0
}

// entryAt returns the entry shown in column x of row y of the terminal, and
// false where there is none: the frame, or the room after the last entry of
// a row.
func (b valuesBox) entryAt(x, y int) (int, bool) {
	r := b.top + y - b.y - 1
	if y <= b.y || r >= b.top+b.rows || x <= b.x || x >= b.x+b.width-1 {
		return 0, false
	}
	line := b.lines[r]
	if len(line) == 1 {
		// the written value and an entry of one column take the whole row
		return line[0], true
	}
	if x < b.left {
		return 0, false
	}
	if c := (x - b.left) / b.cell; c < len(line) {
		return line[c], true
	}
	return 0, false
}

// writtenText returns how the open list shows the written value of the
// selected setting: the value and where it was set.
func (d display) writtenText() string {
	s, _ := d.settings.selected()
	return d.settings.values.written + " (" + notChangeableWhere(s) + ")"
}

// valuesLayout returns where the open list is: in the middle of the screen,
// inside the frame and the empty column at each side, as wide as its widest
// entry or the name of the setting and no wider than that room, and as high
// as its rows or the rows inside the frame, scrolled to show the selected
// entry. The grid has as many columns as the room holds of its widest name
// and a space at each side, the rows filled as evenly as they can be.
func (d display) valuesLayout() valuesBox {
	l := d.settings.values
	room := max(d.width-2-2*frameGap-2, 1)

	cell := 0
	for _, value := range l.values {
		cell = max(cell, cellsOf(value, d.cells)+2)
	}
	cols := 1
	if l.grid {
		most := max(room/cell, 1)
		rows := (len(l.values) + most - 1) / most
		cols = (len(l.values) + rows - 1) / rows
	}

	inner := cols * cell
	if l.written != "" {
		inner = max(inner, cellsOf(d.writtenText(), d.cells)+2)
	}
	inner = min(max(inner, cellsOf(d.valuesTitle(), d.cells)), room)
	if !l.grid {
		cell = inner
	}

	b := valuesBox{cell: cell}
	var lines [][]int
	off := 0
	if l.written != "" {
		// the value wrapped in rows of its own, the mark of where it was
		// set kept whole: nothing of it is cut where the room is narrow
		s, _ := d.settings.selected()
		units := append(strings.Fields(plain(l.written)), "("+notChangeableWhere(s)+")")
		b.written = wrapUnits(units, max(inner-2, 1), d.cells)
		for range b.written {
			lines = append(lines, []int{0})
		}
		off = 1
	}
	for i := 0; i < len(l.values); i += cols {
		var line []int
		for c := i; c < min(i+cols, len(l.values)); c++ {
			line = append(line, c+off)
		}
		lines = append(lines, line)
	}

	b.lines = lines
	b.rows = min(len(lines), max(d.height-4, 1))
	at, _ := b.place(l.at)
	b.top = max(min(l.top, at), at-b.rows+1)
	b.top = max(min(b.top, len(lines)-b.rows), 0)

	b.width, b.height = inner+2, b.rows+2
	b.x, b.y = (d.width-b.width)/2, (d.height-b.height)/2
	b.left = b.x + 1 + max(inner-cols*cell, 0)/2
	return b
}

// valuesTitle is the title of the window of the open list: the name of the
// setting, and for a value of readerTopLine the value.
func (d display) valuesTitle() string {
	s, item := d.settings.selected()
	if item.name != "" {
		return s.Name + " " + item.name
	}
	return s.Name
}

// drawValues draws the open list over the settings screen. The selected
// entry is in reverse video. A colour is drawn on its colour, with its name
// in black or white, whichever stands out from it (canvas.swatch), so that
// it reads whatever the colours of the terminal are; the selected one has
// the two the other way round, and brackets around its name, which show it
// even where reverse video looks like another colour.
func (d display) drawValues(screen *canvas) {
	b := d.valuesLayout()
	l := d.settings.values
	screen.fill(b.x, b.y, b.width, b.height, lookTerminal)
	screen.window(b.x, b.y, b.width, b.height, d.valuesTitle(), frameOnTop, false)

	inner := b.width - 2
	for row := range b.rows {
		y := b.y + 1 + row
		for c, e := range b.lines[b.top+row] {
			selected := e == l.at
			i, ok := l.entryOf(e)
			if !ok || !l.grid {
				look := lookTerminal
				if selected {
					look = lookSelected
				}
				text := ""
				if ok {
					text = l.values[i]
				} else {
					text = b.written[b.top+row]
				}
				screen.fill(b.x+1, y, inner, 1, look)
				screen.text(b.x+2, y, inner-2, shownTitle(text, inner-2, screen.count), look)
				continue
			}

			x := b.left + c*b.cell
			look := screen.swatch(cf.ColourName(i), selected)
			text := " " + l.values[i] + " "
			if selected {
				text = "[" + l.values[i] + "]"
			}
			screen.fill(x, y, b.cell, 1, look)
			screen.text(x, y, b.cell, text, look)
		}
	}

	// a list with more rows than it shows has a scroll bar, in the empty
	// column inside its right frame
	if b.rows < len(b.lines) {
		at, _ := b.place(l.at)
		screen.scrollBar(b.x+b.width-2, b.y+1, b.rows, true, at, len(b.lines))
	}

	// a refusal the list covers in the explanation is said in the list's
	// bottom frame instead
	if d.settings.notice.text() != "" && !d.noticeClear(b) {
		screen.text(b.x+1, b.y+b.height-1, inner, d.settings.notice.line(inner, screen.count), lookTerminal)
	}
}

// noticeClear tells whether the notice is shown whole in the explanation
// and the open list b covers none of its rows: the rows and the columns
// drawSettings gives the explanation, under the list or beside it, and the
// first rows of them, which are the notice's (settingsHelp).
func (d display) noticeClear(b valuesBox) bool {
	x, inner := d.buffered()
	top, rows := d.settingsListArea()
	width, y, room := inner, top+rows, d.height-2-rows
	if d.settingsBeside() {
		gap := len([]rune(settingsSeparator))
		x, width = x+d.settingsListWidth()+gap, inner-d.settingsListWidth()-gap
		y, room = top, rows
	}

	// the last row shown is cut and marked where the explanation goes on
	n := len(d.settings.notice.rows(width, d.cells))
	if n > room || n == room && len(d.settingsHelp(width)) > room {
		return false
	}
	return y+n <= b.y || y >= b.y+b.height || x+width <= b.x || x >= b.x+b.width
}

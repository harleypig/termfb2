package tui

import (
	"fmt"
	"math"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/harleypig/termreader/internal/app"
)

// The keys on the screen (issue #112), in two places, both made from the one
// list of the keys (app.KeysOf):
//
//   - the bottom line of the frame of every view names the key of the help
//     and the key that leaves the view, such as "F1 help  q quit"
//     (app.KeyHint);
//   - the help, which F1 opens in every view, and h in the reader: a
//     window that fills the terminal over the view, with the keys of that
//     view in two columns under a heading, the keys that work everywhere
//     under one of their own, and the version of the program last. What
//     does not fit scrolls. It shows the keys of one view, the one it was
//     opened in.
//
//	╔[1-15/27] Keys: Reader═══╗
//	║ Reader ──────────────── ║
//	║ Down, j    one line     ║
//	║            down         ║
//	║ Page Down, one page     ║
//	║ Space, f,  down         ║
//	║  ...                    ║
//	╚Esc close════════════════╝
//
// Nothing in it depends on colour: it is text in the terminal's own colours.

// help is the help while helpOpen is set.
type help struct {
	// view is the view whose keys are shown: the one the help was opened in.
	view app.KeyView
	// top is the first row of the list that is on the screen, from 0.
	top int
}

// keyView returns the view that has the keys now.
func (d display) keyView() app.KeyView {
	switch {
	case d.helpOpen:
		return app.ViewHelp
	case d.asking:
		return app.ViewQuestion
	case d.libraryOpen:
		return app.ViewLibrary
	case d.contentsOpen:
		return app.ViewContents
	case d.settingsOpen && d.settings.leaving:
		return app.ViewLeaveSettings
	case d.settingsOpen && d.settings.values.open:
		return app.ViewSettingValues
	case d.settingsOpen:
		return app.ViewSettings
	}
	return app.ViewReader
}

// openHelp returns the display with the help of the view that has the keys
// now, from its first row.
func (d display) openHelp() display {
	d.help = help{view: d.keyView()}
	d.helpOpen = true
	return d
}

// helpPressed returns the display after a key while the help is open. The
// keys with a name scroll it (app.ViewHelp lists them), Escape, F1 and q
// close it, and every other key does nothing: a key that is pressed to
// scroll or to leave does not do something else by mistake.
func (d display) helpPressed(key tea.Key) display {
	switch moveOf(key) {
	case moveLineUp:
		return d.helpScrolled(-1)
	case moveLineDown:
		return d.helpScrolled(1)
	case movePageUp:
		return d.helpScrolled(-d.helpPage())
	case movePageDown:
		return d.helpScrolled(d.helpPage())
	case moveHome:
		return d.helpScrolled(-len(d.helpRows()))
	case moveEnd:
		return d.helpScrolled(len(d.helpRows()))
	}

	if letter, _ := letterOf(key); isEscape(key) || isHelpKey(key, app.ViewHelp) || letter == 'q' {
		d.helpOpen = false
	}
	return d
}

// helpWheeled returns the display after a turn of the mouse wheel while the
// help is open: it scrolls by app.WheelLines rows.
func (d display) helpWheeled(button tea.MouseButton) display {
	switch button {
	case tea.MouseWheelUp:
		return d.helpScrolled(-app.WheelLines)
	case tea.MouseWheelDown:
		return d.helpScrolled(app.WheelLines)
	}
	return d
}

// helpScrolled returns the display with the help scrolled by a number of
// rows, down for a number above 0. It stops where the first row is at the
// top and where the last one is at the bottom.
func (d display) helpScrolled(rows int) display {
	d.help.top = min(max(d.help.top+rows, 0), d.helpLastTop())
	return d
}

// helpPage is how many rows a page key scrolls the help: one less than it
// shows, as in the reader.
func (d display) helpPage() int {
	return max(d.textRows()-1, 1)
}

// helpLastTop returns the first row on the screen when the help is scrolled
// to its end.
func (d display) helpLastTop() int {
	return max(len(d.helpRows())-d.textRows(), 0)
}

// helpRows returns the rows of the help as it is shown inside the frame and
// its empty columns (buffered).
func (d display) helpRows() []string {
	_, width := d.buffered()
	return helpText(app.KeyViewName(d.help.view), d.keysOf(d.help.view), app.VersionLine(), width, d.cells)
}

// helpText returns the rows of a help of width cells, in two groups (#231),
// each under a heading in the look of the groups of the settings screen
// (headingRow): the keys of the view named name, then the keys that work
// everywhere, the last app.EverywhereCount lines; both in the same two
// columns (keyRows). Then an empty row, and last the version, the line
// `-version` prints (app.VersionLine, issue #188). The version is added
// here and not to the list of the keys, which the README shows and which
// has no version.
func helpText(name string, lines []app.KeyHelp, version string, width int, cells ansi.Method) []string {
	keysWidth, gap := keyColumns(lines, width, cells)
	own := lines[:len(lines)-app.EverywhereCount()]
	rows := append([]string{headingRow(name, width)}, keyRowsIn(own, keysWidth, gap, width, cells)...)
	rows = append(rows, headingRow(app.EverywhereName, width))
	rows = append(rows, keyRowsIn(lines[len(own):], keysWidth, gap, width, cells)...)
	rows = append(rows, "")
	return append(rows, wrapUnits(strings.Fields(version), width, cells)...)
}

// keysOf returns the lines of the help of a view (app.KeysOf). The reader
// that leaves the mouse to the terminal has lines of its own for the mouse
// (app.KeysOfSelectingReader).
func (d display) keysOf(view app.KeyView) []app.KeyHelp {
	if view == app.ViewReader && d.mouseSelects {
		return app.KeysOfSelectingReader()
	}
	return app.KeysOf(view)
}

// keyRows lays out the lines of a help in rows of at most width cells: the
// keys in a column at the left, what they do at the right. A text that does
// not fit into its column goes on in the rows below; the keys are broken
// between two keys where they can.
func keyRows(lines []app.KeyHelp, width int, cells ansi.Method) []string {
	keysWidth, gap := keyColumns(lines, width, cells)
	return keyRowsIn(lines, keysWidth, gap, width, cells)
}

// keyColumns returns the width of the column of the keys of a help of
// width cells, and the gap after it.
func keyColumns(lines []app.KeyHelp, width int, cells ansi.Method) (keysWidth, gap int) {
	longest, longestWord := 0, 0
	for _, line := range lines {
		joined := strings.Join(line.Keys, ", ")
		longest = max(longest, cellsOf(joined, cells))
		for _, word := range strings.Fields(joined) {
			longestWord = max(longestWord, cellsOf(word, cells))
		}
	}
	// The keys get at most two fifths of the width: what they do is the
	// longer text. Where that is too narrow for a word of the keys, such as
	// Shift+drag in the smallest terminal, they get as much as the word
	// needs, up to half the width, so that no key is cut in two. A wider
	// window gets a wider gap between the columns.
	keysWidth = max(min(longest, width*2/5), min(longestWord, width/2), 1)
	gap = 1
	if width >= 40 {
		gap = 2
	}
	return keysWidth, gap
}

// keyRowsIn lays out the lines of a help as keyRows does, in a column of
// the keys keysWidth cells wide and gap cells before what they do.
func keyRowsIn(lines []app.KeyHelp, keysWidth, gap, width int, cells ansi.Method) []string {
	whatWidth := max(width-keysWidth-gap, 1)

	var rows []string
	for _, line := range lines {
		keys := make([]string, len(line.Keys))
		for i, key := range line.Keys {
			if i < len(line.Keys)-1 {
				key += ","
			}
			keys[i] = key
		}
		left := keyColumnRows(keys, keysWidth, cells)
		right := wrapUnits(strings.Fields(line.What), whatWidth, cells)

		for i := range max(len(left), len(right)) {
			var l, r string
			if i < len(left) {
				l = left[i]
			}
			if i < len(right) {
				r = right[i]
			}
			row := l + strings.Repeat(" ", max(keysWidth-cellsOf(l, cells), 0)+gap) + r
			rows = append(rows, strings.TrimRight(row, " "))
		}
	}
	return rows
}

// keyIndent is how far a key broken at its own spaces goes on in the rows
// below its first.
const keyIndent = 2

// keyColumnRows lays out keys in rows of at most width cells, as wrapUnits
// does, but for a key of one stroke repeated, such as Ctrl+Q Ctrl+Q, that
// does not fit a row: it starts a row of its own, and its rows after the
// first are indented by keyIndent where the strokes fit, so that the second
// stroke does not read as another key. A key whose words are a description,
// such as Click (P)review, wraps as wrapUnits has it.
func keyColumnRows(keys []string, width int, cells ansi.Method) []string {
	var rows, units []string
	for _, key := range keys {
		if cellsOf(key, cells) <= width || !repeatedStroke(key) {
			units = append(units, key)
			continue
		}
		rows = append(rows, wrapUnits(units, width, cells)...)
		units = nil

		pieces := wrapUnits(strings.Fields(key), width, cells)
		rows = append(rows, pieces[0])
		rest := strings.Fields(strings.Join(pieces[1:], " "))
		indent := keyIndent
		for _, stroke := range rest {
			if cellsOf(stroke, cells) > width-keyIndent {
				indent = 0
			}
		}
		for _, row := range wrapUnits(rest, width-indent, cells) {
			rows = append(rows, strings.Repeat(" ", indent)+row)
		}
	}
	return append(rows, wrapUnits(units, width, cells)...)
}

// repeatedStroke tells whether a key of the help is one stroke pressed more
// than once, such as Ctrl+Q Ctrl+Q; the comma that parts it from the next
// key does not count.
func repeatedStroke(key string) bool {
	strokes := strings.Fields(strings.TrimSuffix(key, ","))
	if len(strokes) < 2 {
		return false
	}
	for _, stroke := range strokes[1:] {
		if stroke != strokes[0] {
			return false
		}
	}
	return true
}

// wrapUnits joins units with a space into lines of at most width cells of
// the terminal, breaking between two units. A unit that is longer than a
// line is broken at its own spaces, and a word of it that is still too long
// is cut into pieces, never inside a character, and after a hyphen where
// the piece has one, as in a long version. cells is how the terminal
// counts.
func wrapUnits(units []string, width int, cells ansi.Method) []string {
	var lines []string
	line, used := "", 0
	add := func(unit string, w int) {
		switch {
		case line == "":
			line, used = unit, w
		case used+1+w <= width:
			line, used = line+" "+unit, used+1+w
		default:
			lines = append(lines, line)
			line, used = unit, w
		}
	}

	for _, unit := range units {
		if w := cellsOf(unit, cells); w <= width {
			add(unit, w)
			continue
		}
		for _, word := range strings.Fields(unit) {
			for w := cellsOf(word, cells); w > width; w = cellsOf(word, cells) {
				head, hw := cut(word, width, cells)
				if at := strings.LastIndex(head, "-"); at > 0 {
					head = head[:at+1]
					hw = cellsOf(head, cells)
				}
				if head == "" {
					// a character wider than the line goes on a line of its
					// own
					head, hw = ansi.FirstGraphemeCluster(word, cells)
				}
				add(head, hw)
				word = word[len(head):]
			}
			if word != "" {
				add(word, cellsOf(word, cells))
			}
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

// cellsOf returns the number of cells text takes in the terminal; cells is
// how the terminal counts.
func cellsOf(text string, cells ansi.Method) int {
	_, used := cut(text, math.MaxInt, cells)
	return used
}

// helpTitle returns the title of the help: whose keys it shows, and before
// that which of its rows are on the screen if not all of them fit, as the
// reader shows its place first. A title that is cut keeps the place.
func (d display) helpTitle() string {
	title := "Keys: " + app.KeyViewName(d.help.view)
	rows := len(d.helpRows())
	if shown := d.textRows(); rows > shown {
		title = fmt.Sprintf("[%d-%d/%d] %s", d.help.top+1, min(d.help.top+shown, rows), rows, title)
	}
	return title
}

// drawHelp draws the help over the whole screen.
func (d display) drawHelp(screen *canvas) {
	screen.fill(0, 0, d.width, d.height, lookTerminal)
	screen.window(0, 0, d.width, d.height, d.helpTitle(), frameOnTop, false)

	rows := d.helpRows()
	x, width := d.buffered()
	for row := range d.textRows() {
		if d.help.top+row < len(rows) {
			screen.text(x, 1+row, width, rows[d.help.top+row], lookTerminal)
		}
	}
}

// drawKeyHint draws in the bottom line of the frame, right after the corner,
// the keys of the view that has the keys that everybody needs first: the
// help, and how to leave (app.KeyHint).
//
// After the copy key it says instead that the text was sent: whether the
// terminal took it, the program cannot know. While the entry line of the
// search is open the line is that, and after a search it says where the
// search went round, or that it found nothing (issue #175). After a save
// from the settings screen it says where the settings were saved, or that
// the settings file was made (issue #168). After the key of the table of
// contents in a book that has none it says that (issue #166). Before any
// key, it says that the place the book opened at is a guess (issue #173).
// The order is that: the entry line, then what answers the last key, then
// the guessed place, which the first key clears in any case (update). The
// notices that answer a key go with the next key, so only one of them is
// ever due. The settings screen's line is its own (drawSettingsHint).
func (d display) drawKeyHint(screen *canvas) {
	room := d.width - 2
	hint := app.KeyHint(d.keyView())
	if d.keyView() == app.ViewSettings {
		// the label (P)review, or in the preview the way back (#231)
		d.drawSettingsHint(screen)
		return
	}
	if d.keyView() == app.ViewReader {
		switch {
		case d.search.entering:
			d.drawEntry(screen)
			return
		case d.search.notice != "":
			hint = d.search.notice
		case d.settingsNotice != pathNotice{}:
			screen.text(1, d.height-1, room, d.settingsNotice.line(room, screen.count), lookTerminal)
			return
		case d.copied:
			hint = copiedNotice
		case d.noContents:
			hint = noContentsNotice
		case d.book.placeNotice != "":
			hint = d.book.placeNotice
		}
	}
	screen.text(1, d.height-1, room, shownTitle(hint, room, screen.count), lookTerminal)
}

// copiedNotice is what the bottom line of the reader says after the copy
// key.
const copiedNotice = "text of the screen sent to the clipboard"

// noContentsNotice is what the bottom line of the reader says after the key
// of the table of contents in a book that has none.
const noContentsNotice = "this book has no table of contents"

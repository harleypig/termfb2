package app

import "strings"

// Key is a key of the keyboard, as far as the application gives it a
// meaning. The display tells which key was pressed in its own way; it
// translates that to a Key before it asks the application what the key does.
//
// The keys that only the display deals with - the arrow keys and the others
// that move through a text or a list - are not here.
type Key int

const (
	// KeyOther is every key the application has no use for.
	KeyOther Key = iota
	// KeyChar is a key that types a character, the space bar among them.
	// Which character it is comes along with the key.
	KeyChar
	// KeyBackspace is the key that takes back the last typed character.
	KeyBackspace
	// KeyCtrlU is Ctrl+U.
	KeyCtrlU
	// KeyEscape is the Escape key.
	KeyEscape
	// KeyEnter is the Enter key.
	KeyEnter
	// KeyF2 is the F2 key.
	KeyF2
)

// KeyView is a view of the program, as far as its keys go: each view has
// keys of its own (issue #112).
type KeyView int

const (
	// ViewReader is the reader, with the open book.
	ViewReader KeyView = iota
	// ViewLibrary is the library.
	ViewLibrary
	// ViewQuestion is the question whether to remove a book from the
	// library.
	ViewQuestion
	// ViewHelp is the help, which shows the keys of the view under it.
	ViewHelp
	// ViewContents is the table of contents of the open book (issue #166).
	ViewContents
	// ViewSettings is the settings screen (issue #168).
	ViewSettings
	// ViewSettingValues is the list of the values of a setting, open over
	// the settings screen (issue #231).
	ViewSettingValues
	// ViewLeaveSettings is the question what to do with the changes of the
	// settings screen when it is left.
	ViewLeaveSettings
)

// KeyViews are the views in the order the help on the command line lists
// them.
var KeyViews = []KeyView{ViewReader, ViewContents, ViewLibrary, ViewQuestion, ViewSettings, ViewSettingValues, ViewLeaveSettings, ViewHelp}

// KeyHelp is a line of the help: the keys that do one thing.
//
// How long What may be is held by two tests, and the smaller limit decides.
// In `termreader -h` a row is at most 79 columns and What starts at column
// 27 (TestKeysText). In the reader's help at 80 columns What is on one row
// beside the widest keys of the reader: 76 columns inside the frame, less
// those keys and a gap of two (TestHelpScreen, in internal/tui). The second
// is the smaller while the reader has keys as long as "Page Down, Space, f,
// Ctrl+F".
type KeyHelp struct {
	// Keys are the names of the keys as the help shows them, or of what is
	// done with the mouse.
	Keys []string
	// What is what the keys do.
	What string
	// Hint is the word the bottom line of the frame shows after the first
	// of the keys; empty if the line does not show these keys.
	Hint string
}

// EverywhereName is the heading of the keys that work in every view, in
// the help and on the command line.
const EverywhereName = "Everywhere"

// EverywhereCount returns how many lines at the end of KeysOf and of
// KeysOfSelectingReader are the keys that work everywhere: a help that
// shows them under a heading of their own splits the lines there.
func EverywhereCount() int {
	return len(everywhereKeys)
}

// The help of every view ends with the keys that work everywhere.
var everywhereKeys = []KeyHelp{
	{Keys: []string{"Ctrl+Q Ctrl+Q"}, What: "quit, from any view"},
	{Keys: []string{"Ctrl+L"}, What: "draw the screen again"},
}

// viewKeys are the keys of each view, without everywhereKeys. They are the
// one list of the keys: the help in the program, the hint in the bottom line
// of the frame and the help on the command line are made from it, and the
// tests of the display press every key of it.
var viewKeys = map[KeyView][]KeyHelp{
	ViewReader: {
		{Keys: []string{"Down", "j"}, What: "one line down"},
		{Keys: []string{"Up", "k"}, What: "one line up"},
		{Keys: []string{"Page Down", "Space", "f", "Ctrl+F"}, What: "one page down"},
		{Keys: []string{"Page Up", "b", "Ctrl+B"}, What: "one page up"},
		{Keys: []string{"d", "Ctrl+D"}, What: "half a page down"},
		{Keys: []string{"u", "Ctrl+U"}, What: "half a page up"},
		{Keys: []string{"Home", "g"}, What: "the first line"},
		{Keys: []string{"End", "G"}, What: "the last page"},
		{Keys: []string{"/"}, What: "search forward: type, then Enter"},
		{Keys: []string{"?"}, What: "search backward"},
		{Keys: []string{"n", "N"}, What: "the next match, the match before"},
		{Keys: []string{"Esc"}, What: "take the marks of the matches away"},
		{Keys: []string{"F2"}, What: "open the library"},
		{Keys: []string{"t"}, What: "show the table of contents"},
		{Keys: []string{"s"}, What: "open the settings"},
		{Keys: []string{"F1", "h"}, What: "show the keys", Hint: "help"},
		{Keys: []string{"c"}, What: "copy the text on the screen, without the frame"},
		{Keys: []string{"q"}, What: "quit", Hint: "quit"},
		{Keys: []string{"Wheel"}, What: "three lines up or down"},
		{Keys: []string{"Click"}, What: "top/bottom rows: a page up/down"},
		{Keys: []string{"Shift+drag"}, What: "select text in the terminal"},
	},
	ViewContents: {
		{Keys: []string{"Up", "Down"}, What: "the entry above, below"},
		{Keys: []string{"Page Up", "Page Down"}, What: "a page of entries up, down"},
		{Keys: []string{"Home", "End"}, What: "the first, the last entry"},
		{Keys: []string{"Enter"}, What: "go to the selected entry"},
		{Keys: []string{"F1"}, What: "show the keys", Hint: "help"},
		{Keys: []string{"Esc", "t"}, What: "close the table", Hint: "back"},
		{Keys: []string{"Wheel"}, What: "three entries up or down"},
		{Keys: []string{"Click"}, What: "go to the entry clicked"},
	},
	ViewLibrary: {
		{Keys: []string{"Up", "Down"}, What: "the row above, below"},
		{Keys: []string{"Page Up", "Page Down"}, What: "a page of rows up, down"},
		{Keys: []string{"Ctrl+Home", "Ctrl+End"}, What: "the first, the last row"},
		{Keys: []string{"Left", "Right"}, What: "the column before, after"},
		{Keys: []string{"Home", "End"}, What: "the first, the last column"},
		{Keys: []string{"Typing"}, What: "filter the list"},
		{Keys: []string{"Backspace"}, What: "take back a character of the filter"},
		{Keys: []string{"Ctrl+U"}, What: "clear the filter"},
		{Keys: []string{"Enter"}, What: "open the book of the row"},
		{Keys: []string{"Delete"}, What: "remove the book from the library, after a question"},
		{Keys: []string{"F4"}, What: "sort by the column: up, down, off"},
		{Keys: []string{"F1"}, What: "show the keys", Hint: "help"},
		{Keys: []string{"Esc", "F2"}, What: "close the library", Hint: "back"},
		{Keys: []string{"Wheel"}, What: "three rows up or down"},
		{Keys: []string{"Click"}, What: "select a cell; on the name of a column: sort"},
	},
	ViewQuestion: {
		{Keys: []string{"Tab", "Shift+Tab", "Up", "Down", "Left", "Right"}, What: "choose the other answer"},
		{Keys: []string{"Enter", "Space"}, What: "give the chosen answer"},
		{Keys: []string{"F1"}, What: "show the keys", Hint: "help"},
		{Keys: []string{"Esc"}, What: "cancel", Hint: "cancel"},
		{Keys: []string{"Click"}, What: "press a button; [■] cancels"},
	},
	ViewSettings: {
		{Keys: []string{"Up", "Down"}, What: "the setting above, below"},
		{Keys: []string{"Page Up", "Page Down"}, What: "a page of settings up, down"},
		{Keys: []string{"Home", "End"}, What: "the first, the last setting"},
		{Keys: []string{"Enter"}, What: "open the list of values; without one: the next value"},
		{Keys: []string{"Right"}, What: "the next value; on and off flip"},
		{Keys: []string{"Left"}, What: "the value before"},
		{Keys: []string{"Digits"}, What: "type a number, then Enter"},
		{Keys: []string{"p", "Click (P)review"}, What: "preview the changes; any key or click comes back"},
		{Keys: []string{"F1"}, What: "show the keys", Hint: "help"},
		{Keys: []string{"Esc"}, What: "leave; asks about the changes", Hint: "back"},
		{Keys: []string{"Wheel"}, What: "the setting above or below"},
		{Keys: []string{"Click"}, What: "select a setting; on the selected one: open its list"},
	},
	ViewSettingValues: {
		{Keys: []string{"Up", "Down"}, What: "the value above, below"},
		{Keys: []string{"Left", "Right"}, What: "in the grid of the colours: the value left, right"},
		{Keys: []string{"Enter"}, What: "take the selected value"},
		{Keys: []string{"F1"}, What: "show the keys", Hint: "help"},
		{Keys: []string{"Esc"}, What: "close; the setting stays as it was", Hint: "close"},
		{Keys: []string{"Click"}, What: "take a value; outside the list: close it"},
	},
	ViewLeaveSettings: {
		{Keys: []string{"Tab", "Shift+Tab", "Left", "Right"}, What: "choose another answer"},
		{Keys: []string{"Enter", "Space"}, What: "give the chosen answer"},
		{Keys: []string{"F1"}, What: "show the keys", Hint: "help"},
		{Keys: []string{"Esc"}, What: "back to the settings", Hint: "back"},
		{Keys: []string{"Click"}, What: "give the answer of a button"},
	},
	ViewHelp: {
		{Keys: []string{"Up", "Down", "Page Up", "Page Down", "Home", "End"}, What: "scroll the help"},
		{Keys: []string{"Esc", "F1", "q"}, What: "close the help", Hint: "close"},
		{Keys: []string{"Wheel"}, What: "scroll the help"},
	},
}

// KeysOf returns the lines of the help of a view: its own keys, and then
// those that work everywhere.
func KeysOf(view KeyView) []KeyHelp {
	own := viewKeys[view]
	return append(own[:len(own):len(own)], everywhereKeys...)
}

// pagingMouse is how many lines at the end of the keys of the reader in
// viewKeys are about the mouse the reader takes: the wheel, a click and the
// terminal's selection with Shift.
const pagingMouse = 3

// selectingMouse are the lines of the mouse of the reader that leaves the
// mouse to the terminal (readerMouse = select, issue #147).
var selectingMouse = []KeyHelp{
	{Keys: []string{"Wheel"}, What: "up or down, where the terminal sends it as arrow keys"},
	{Keys: []string{"Drag"}, What: "select text in the terminal"},
}

// KeysOfSelectingReader returns the lines of the help of the reader when it
// leaves the mouse to the terminal: those of KeysOf(ViewReader), with
// selectingMouse in the place of the lines of the mouse.
func KeysOfSelectingReader() []KeyHelp {
	own := viewKeys[ViewReader]
	keys := append(own[:len(own)-pagingMouse:len(own)-pagingMouse], selectingMouse...)
	return append(keys, everywhereKeys...)
}

// KeyViewName returns the name of a view as the help shows it: the question
// has the title of its window.
func KeyViewName(view KeyView) string {
	switch view {
	case ViewLibrary:
		return "Library"
	case ViewQuestion:
		return "Remove book"
	case ViewHelp:
		return "Help"
	case ViewContents:
		return "Contents"
	case ViewSettings:
		return "Settings"
	case ViewSettingValues:
		return "Values"
	case ViewLeaveSettings:
		return "Settings changed"
	}
	return "Reader"
}

// KeyHint returns what the bottom line of the frame of a view shows: the
// first key and the hint word of each line of its help that has one, such as
// "F1 help  q quit".
func KeyHint(view KeyView) string {
	return strings.Join(KeyHints(view), "  ")
}

// KeyHints returns the parts of KeyHint, one for each key it names, in its
// order: for a bottom line that has room for only some of them.
func KeyHints(view KeyView) []string {
	var parts []string
	for _, line := range KeysOf(view) {
		if line.Hint != "" {
			parts = append(parts, line.Keys[0]+" "+line.Hint)
		}
	}
	return parts
}

// KeysText returns the keys of every view as the help on the command line
// lists them: a heading for each view, and a line for each line of its help,
// the keys in a column of their own. The mouse of the reader with
// readerMouse = select follows the reader's keys, under a heading that
// names the lines it stands for. The keys that work everywhere are listed
// once, at the end.
func KeysText() string {
	var out strings.Builder
	write := func(heading string, lines []KeyHelp) {
		out.WriteString("\n" + heading + ":\n")
		for _, line := range lines {
			keys := strings.Join(line.Keys, ", ")
			if len(keys) > 22 {
				out.WriteString("  " + keys + "\n" + strings.Repeat(" ", 26) + line.What + "\n")
				continue
			}
			out.WriteString("  " + keys + strings.Repeat(" ", 24-len(keys)) + line.What + "\n")
		}
	}

	out.WriteString("\nKeys. A letter works in either case, but g and G, n and N.\n")
	for _, view := range KeyViews {
		write(KeyViewName(view), viewKeys[view])
		if view != ViewReader {
			continue
		}

		var paging []string
		for _, line := range viewKeys[view][len(viewKeys[view])-pagingMouse:] {
			paging = append(paging, line.Keys[0])
		}
		write(KeyViewName(view)+" with readerMouse=select, instead of "+strings.Join(paging, ", "), selectingMouse)
	}
	write(EverywhereName, everywhereKeys)

	return out.String()
}

package tui

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
	"github.com/harleypig/termreader/internal/app"
)

// What every view draws with: the frame of a window with its title, text
// that is safe to put on a screen, and the notice of a terminal that is too
// small for any view.

// The frame of the window that has the keys: a double line, with the title
// in its top line right after the corner.
const (
	frameTopLeft     = "╔"
	frameTopRight    = "╗"
	frameBottomLeft  = "╚"
	frameBottomRight = "╝"
	frameHorizontal  = "═"
	frameVertical    = "║"
)

// frame is the characters a frame is drawn with.
type frame struct {
	horizontal, vertical                       string
	topLeft, topRight, bottomLeft, bottomRight string
}

var (
	// frameOnTop is the frame of the window that has the keys.
	frameOnTop = frame{
		horizontal: frameHorizontal, vertical: frameVertical,
		topLeft: frameTopLeft, topRight: frameTopRight, bottomLeft: frameBottomLeft, bottomRight: frameBottomRight,
	}
	// frameBehind is the frame of a window that waits for the one on top of
	// it to be closed: a single line.
	frameBehind = frame{
		horizontal: "─", vertical: "│",
		topLeft: "┌", topRight: "┐", bottomLeft: "└", bottomRight: "┘",
	}
)

const (
	// titleEllipsis is the end of a title that is cut because it does not
	// fit into the top line of the frame.
	titleEllipsis = "..."

	// closeButton is in the top line of a window that can be closed with the
	// mouse, at its right end; a click on the middle of it closes the
	// window.
	closeButton = "[■]"

	// frameGap is the number of empty columns the table of contents, the
	// settings screen and the help keep between their frame and what they
	// show, at each side, as the text of the reader has its margin (#231).
	// It is fixed: readerMargin is about the text of a book.
	frameGap = 1
)

// buffered returns the columns the table of contents, the settings screen
// and the help show their rows in: the first one, and how many there are,
// inside the frame and its empty columns (frameGap).
func (d display) buffered() (x, width int) {
	return 1 + frameGap, max(d.width-2-2*frameGap, 0)
}

// plain returns text as it can be put on the screen: without the characters
// a terminal takes for a command and not for something to show. Each is
// replaced by a space, so that the text keeps its width.
//
// The text of a book, its title and the name of its author, the name of a
// file and what is typed into the filter of the library are whatever they
// are. An escape character in them would begin a command to the terminal -
// to move the cursor, to change a colour, to set the title of the window -
// and Bubble Tea reads the text it is given for such commands as well. Text
// that only looks like a command of another kind, such as "<c:red>", is text
// here and is shown as it is.
//
// A soft hyphen is left out (#160): the program counts it as no cell, as
// the text of a book leaves it out, while a terminal such as tmux gives it
// a column, which would push the rest of the row into the frame. So are a
// zero-width space and a byte order mark, which a terminal may give a
// column as well. The text of a book has none of the three to lose: its
// parsers leave them out, so a saved place counts the same characters.
func plain(text string) string {
	return strings.Map(func(r rune) rune {
		if r == softHyphen || r == zeroWidthSpace || r == byteOrderMark {
			return -1
		}
		return blank(r)
	}, text)
}

// The characters plain leaves out: U+00AD, U+200B and U+FEFF.
const (
	softHyphen     = rune(0xad)
	zeroWidthSpace = rune(0x200b)
	byteOrderMark  = rune(0xfeff)
)

// blanked returns text with every character a terminal takes for a command
// replaced by a space, as plain does, but with its soft hyphens kept: for
// text that is kept, such as what is typed into the entry line of the
// search, whose soft hyphen the search decides about.
func blanked(text string) string {
	return strings.Map(blank, text)
}

// blank returns a space for a character a terminal takes for a command,
// and the character otherwise.
func blank(r rune) rune {
	if unicode.IsControl(r) {
		return ' '
	}
	return r
}

// cut returns the beginning of text that fits into width cells of the
// terminal, and the number of cells it takes. A character that is two cells
// wide is left out if only one cell is left for it. cells is how the
// terminal counts.
func cut(text string, width int, cells ansi.Method) (head string, used int) {
	for at := 0; at < len(text); {
		cluster, w := ansi.FirstGraphemeCluster(text[at:], cells)
		if used+w > width {
			return text[:at], used
		}
		used += w
		at += len(cluster)
	}
	return text, used
}

// cutEnd returns the end of text that fits into width cells of the
// terminal, and the number of cells it takes; see cut.
func cutEnd(text string, width int, cells ansi.Method) (tail string, used int) {
	// the widths of the characters from the first one on, and where each
	// begins
	var starts, widths []int
	total := 0
	for at := 0; at < len(text); {
		cluster, w := ansi.FirstGraphemeCluster(text[at:], cells)
		starts, widths = append(starts, at), append(widths, w)
		total += w
		at += len(cluster)
	}

	first := 0
	for total > width && first < len(starts) {
		total -= widths[first]
		first++
	}
	if first == len(starts) {
		return "", 0
	}
	return text[starts[first]:], total
}

// shownTitle returns a title as the top line of a frame shows it if it has
// room for room cells: all of it, or its beginning and three dots.
func shownTitle(title string, room int, cells ansi.Method) string {
	title = plain(title)

	shown, _ := cut(title, room, cells)
	if shown == title {
		return title
	}
	if room < len(titleEllipsis) {
		// no room even for the dots
		return ""
	}
	shown, _ = cut(title, room-len(titleEllipsis), cells)
	return shown + titleEllipsis
}

// window draws the frame of a window of width x height cells whose top left
// corner is in column x of row y, with its title in the top line right after
// the corner. If closable is set the top line ends with the close button
// instead of the corner. What is inside the frame is left as it is.
func (c *canvas) window(x, y, width, height int, title string, lines frame, closable bool) {
	right, bottom := x+width-1, y+height-1

	c.run(x+1, y, width-2, lines.horizontal, false)
	c.run(x+1, bottom, width-2, lines.horizontal, false)
	c.run(x, y+1, height-2, lines.vertical, true)
	c.run(right, y+1, height-2, lines.vertical, true)
	c.set(x, y, lines.topLeft, 1, lookTerminal)
	c.set(right, y, lines.topRight, 1, lookTerminal)
	c.set(x, bottom, lines.bottomLeft, 1, lookTerminal)
	c.set(right, bottom, lines.bottomRight, 1, lookTerminal)

	room := width - 2
	if closable {
		room -= len([]rune(closeButton))
		c.text(right-2, y, 3, closeButton, lookTerminal)
	}
	c.text(x+1, y, room, shownTitle(title, room, c.count), lookTerminal)
}

// notice returns the screen of a terminal that is too small for the
// program: what app.TooSmallMessage says, broken into lines that fit and put
// in the middle of the terminal, and nothing else. In a terminal that is too
// small even for that, the beginning of it is shown.
func (d display) notice() string {
	lines := wrapWords(app.TooSmallMessage(d.width, d.height), d.width, d.height)

	rows := make([]string, 0, max(d.height, 0))
	for range (d.height - len(lines)) / 2 {
		rows = append(rows, "")
	}
	for _, line := range lines {
		rows = append(rows, strings.Repeat(" ", (d.width-len(line))/2)+line)
	}

	return strings.Join(rows, "\n")
}

// wrapWords breaks text into at most height lines of at most width
// characters, at spaces where it can. A word that is longer than a line is
// cut into pieces; what does not fit into the lines is left out. It is for
// text in which every character is one byte and one cell.
func wrapWords(text string, width, height int) []string {
	if width < 1 || height < 1 {
		return nil
	}

	var lines []string
	line := ""
	for _, word := range strings.Fields(text) {
		if line != "" && len(line)+1+len(word) <= width {
			line += " " + word
			continue
		}
		if line != "" {
			lines = append(lines, line)
		}
		for len(word) > width {
			lines = append(lines, word[:width])
			word = word[width:]
		}
		line = word
	}
	if line != "" {
		lines = append(lines, line)
	}

	if len(lines) > height {
		lines = lines[:height]
	}
	return lines
}

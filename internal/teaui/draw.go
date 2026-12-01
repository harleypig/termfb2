package teaui

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
	"github.com/harleypig/termfb2/internal/app"
)

// What the reader puts on the screen. Bubble Tea is given the whole screen
// as one text, a line for every row, each exactly as wide as the terminal;
// it works out itself what has to be sent to the terminal to show it.

// The frame around the reader: a double line, with the title in its top
// line right after the corner.
const (
	frameTopLeft     = "╔"
	frameTopRight    = "╗"
	frameBottomLeft  = "╚"
	frameBottomRight = "╝"
	frameHorizontal  = "═"
	frameVertical    = "║"
)

const (
	// endMarker is shown below the last line of a book, in the middle of
	// its row.
	endMarker = "--- THE END ---"
	// endMarkerGap is the number of empty rows between the last line of the
	// book and the marker.
	endMarkerGap = 5

	// titleEllipsis is the end of a title that is cut because it does not
	// fit into the top line of the frame.
	titleEllipsis = "..."
)

// plain returns text as it can be put on the screen: without the characters
// a terminal takes for a command and not for something to show. Each is
// replaced by a space, so that the text keeps its width.
//
// The text of a book, its title and the name of its author are whatever the
// file holds. An escape character in them would begin a command to the
// terminal - to move the cursor, to change a colour, to set the title of the
// window - and Bubble Tea reads the text it is given for such commands as
// well. Text that only looks like a command of another kind, such as
// "<c:red>", is text here and is shown as it is.
func plain(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text)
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

// fit returns text as exactly width cells: cut if it is wider, filled with
// spaces at its end if it is narrower.
func fit(text string, width int, cells ansi.Method) string {
	head, used := cut(text, width, cells)
	return head + strings.Repeat(" ", max(width-used, 0))
}

// titleLine returns the top line of the frame for a terminal that is width
// cells wide: the corner, the title, and the frame up to the other corner.
// A title that does not fit is cut and ends with three dots.
func titleLine(title string, width int, cells ansi.Method) string {
	room := width - 2
	title = plain(title)

	shown, used := cut(title, room, cells)
	if shown != title {
		shown, used = cut(title, room-len(titleEllipsis), cells)
		shown, used = shown+titleEllipsis, used+len(titleEllipsis)
		if used > room {
			// no room even for the dots
			shown, used = "", 0
		}
	}

	return frameTopLeft + shown + strings.Repeat(frameHorizontal, max(room-used, 0)) + frameTopRight
}

// screen returns the screen of the reader: the frame with the title, and in
// it the text of the book from the line the reader is at. It is for a
// terminal that is not too small (see notice).
func (r reader) screen() string {
	inner := r.width - 2

	rows := make([]string, 0, r.height)
	rows = append(rows, titleLine(r.title, r.width, r.cells))
	for row := 0; row < r.textRows(); row++ {
		// The colours of the settings are for the text and for all of its
		// rows, the empty ones as well; the frame keeps the terminal's.
		text := r.style.Styled(fit(r.textRow(row), inner, r.cells))
		rows = append(rows, frameVertical+text+frameVertical)
	}
	rows = append(rows, frameBottomLeft+strings.Repeat(frameHorizontal, max(inner, 0))+frameBottomRight)

	return strings.Join(rows, "\n")
}

// textRow returns what a row of the text shows, counted from 0: a line of
// the book; below the last line of the book nothing, and after endMarkerGap
// such rows the marker of the end, in the middle of its row.
func (r reader) textRow(row int) string {
	switch line := r.top + row; {
	case line < r.lines:
		return plain(r.session.BookLine(line))
	case line == r.lines+endMarkerGap:
		return strings.Repeat(" ", max(r.width-2-len(endMarker), 0)/2) + endMarker
	}
	return ""
}

// notice returns the screen of a terminal that is too small for the reader:
// what app.TooSmallMessage says, broken into lines that fit and put in the
// middle of the terminal, and nothing else. In a terminal that is too small
// even for that, the beginning of it is shown.
func (r reader) notice() string {
	lines := wrapWords(app.TooSmallMessage(r.width, r.height), r.width, r.height)

	rows := make([]string, 0, max(r.height, 0))
	for range (r.height - len(lines)) / 2 {
		rows = append(rows, "")
	}
	for _, line := range lines {
		rows = append(rows, strings.Repeat(" ", (r.width-len(line))/2)+line)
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

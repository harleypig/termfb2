package tui

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// What is drawn is drawn on a canvas: the cells of the terminal, each with a
// character and the way it looks. A view puts its frame, its texts and its
// lines on it cell by cell, a window that lies on top of another is drawn
// over it, and in the end the canvas is written out as the one text Bubble
// Tea is given: a line for every row, each exactly as wide as the terminal.
// Bubble Tea works out itself what has to be sent to the terminal to show it.

// look is the way a cell is drawn.
type look int

const (
	// lookTerminal is the terminal's own colours: nothing selects a colour.
	// It is the look of everything but what the other looks are for.
	lookTerminal look = iota
	// lookText is the look of the text of a book: the colours of the
	// settings (see textStyle). Without settings it is lookTerminal.
	lookText
	// lookSelected is the look of what has the focus: the selected cell of
	// the library, the chosen answer of a question. Reverse video is visible
	// whatever the colours of the terminal are.
	lookSelected
	// lookBookTitle is the look of the title of a book in a question about
	// it.
	lookBookTitle
	// lookMatch is the look of a match of the search in the text of a book
	// (issue #175): the colours of the text in reverse video, which is
	// visible whatever they are.
	lookMatch

	lookCount
)

// cell is a cell of the canvas.
type cell struct {
	// text is the character of the cell, with the marks that are drawn over
	// it. It is empty for the second cell of a character that is two cells
	// wide: that cell is drawn with the first one.
	text string
	look look
}

// canvas is the screen while it is drawn.
type canvas struct {
	width, height int
	// cells are the rows one after the other, from the top.
	cells []cell
	// count is how the terminal counts the cells of a character.
	count ansi.Method
	// styles are the looks as escape sequences. The style of lookTerminal
	// is none.
	styles [lookCount]ansi.Style
}

// newCanvas returns an empty canvas of width x height cells: every cell is
// a space in the terminal's own colours. text is the style of the text of a
// book, and count how the terminal counts the cells of a character.
func newCanvas(width, height int, count ansi.Method, text ansi.Style) *canvas {
	c := &canvas{width: max(width, 0), height: max(height, 0), count: count}
	c.cells = make([]cell, c.width*c.height)
	for i := range c.cells {
		c.cells[i].text = " "
	}

	c.styles[lookText] = text
	c.styles[lookSelected] = ansi.Style{}.Reverse(true)
	c.styles[lookBookTitle] = ansi.Style{}.Bold().ForegroundColor(ansi.Green)
	c.styles[lookMatch] = slices.Clone(text).Reverse(true)

	return c
}

// at returns the cell in column x of row y, both from 0, or nil if there is
// no such cell.
func (c *canvas) at(x, y int) *cell {
	if x < 0 || y < 0 || x >= c.width || y >= c.height {
		return nil
	}
	return &c.cells[y*c.width+x]
}

// set puts a character that is width cells wide at column x of row y. A
// character that does not fit on the canvas is left out. Of a wide character
// that is in the way only half would be left, so its other half is cleared.
func (c *canvas) set(x, y int, text string, width int, l look) {
	if width < 1 || x < 0 || x+width > c.width || c.at(x, y) == nil {
		return
	}

	if first := c.at(x, y); first.text == "" {
		c.at(x-1, y).text = " "
	}
	if after := c.at(x+width, y); after != nil && after.text == "" {
		after.text = " "
	}

	*c.at(x, y) = cell{text: text, look: l}
	for i := 1; i < width; i++ {
		*c.at(x+i, y) = cell{look: l}
	}
}

// text draws a text from column x of row y to the right, in at most width
// cells, and returns the number of cells it took. What does not fit is left
// out; a character of two cells is left out if only one cell is left for it.
// The text must have nothing in it that a terminal takes for a command (see
// plain).
func (c *canvas) text(x, y, width int, text string, l look) int {
	// the canvas ends where the terminal ends
	width = min(width, c.width-x)

	used := 0
	for len(text) > 0 {
		cluster, w := ansi.FirstGraphemeCluster(text, c.count)
		text = text[len(cluster):]

		if w == 0 {
			// a mark without a character of its own: it is drawn over the
			// character before it, if this text has drawn one
			if used > 0 {
				if before := c.at(x+used-1, y); before != nil && before.text != "" {
					before.text += cluster
				}
			}
			continue
		}
		if used+w > width {
			break
		}
		c.set(x+used, y, cluster, w, l)
		used += w
	}
	return used
}

// mark gives the cells of the characters of a text that marked says, one
// entry for each character (rune) of text, another look: text as text drew
// it at the same place in the same width, which mark walks the same way. A
// character drawn as one with the characters after it is marked if any of
// them is.
func (c *canvas) mark(x, y, width int, text string, marked []bool, l look) {
	width = min(width, c.width-x)

	used, char := 0, 0
	for len(text) > 0 {
		cluster, w := ansi.FirstGraphemeCluster(text, c.count)
		text = text[len(cluster):]
		chars := utf8.RuneCountInString(cluster)
		if used+w > width {
			return
		}

		on := false
		for k := char; k < char+chars && k < len(marked); k++ {
			on = on || marked[k]
		}
		for col := used; on && col < used+w; col++ {
			if cell := c.at(x+col, y); cell != nil {
				cell.look = l
			}
		}
		used, char = used+w, char+chars
	}
}

// fill clears a rectangle: every cell of it is a space with this look.
func (c *canvas) fill(x, y, width, height int, l look) {
	for row := y; row < y+height; row++ {
		for col := x; col < x+width; col++ {
			c.set(col, row, " ", 1, l)
		}
	}
}

// run draws the same character, which is one cell wide, count times: to the
// right from column x of row y, or downwards if down is set.
func (c *canvas) run(x, y, count int, char string, down bool) {
	for i := range count {
		if down {
			c.set(x, y+i, char, 1, lookTerminal)
		} else {
			c.set(x+i, y, char, 1, lookTerminal)
		}
	}
}

// String returns the canvas as the text Bubble Tea is given: the rows from
// the top, with a line break between them, and in every row the escape
// sequences that select the look of its cells where the look changes. A row
// ends in the terminal's own colours.
func (c *canvas) String() string {
	var out strings.Builder
	out.Grow(len(c.cells) + c.height)

	for y := range c.height {
		if y > 0 {
			out.WriteByte('\n')
		}

		current := lookTerminal
		for _, cell := range c.cells[y*c.width : (y+1)*c.width] {
			if cell.text == "" {
				continue
			}
			// a look without a style is the terminal's own
			l := cell.look
			if len(c.styles[l]) == 0 {
				l = lookTerminal
			}
			if l != current {
				if current != lookTerminal {
					out.WriteString(ansi.ResetStyle)
				}
				if l != lookTerminal {
					out.WriteString(c.styles[l].String())
				}
				current = l
			}
			out.WriteString(cell.text)
		}
		if current != lookTerminal {
			out.WriteString(ansi.ResetStyle)
		}
	}

	return out.String()
}

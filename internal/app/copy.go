package app

import "strings"

// ScreenText returns the text of the book on rows rows of the reader from
// the line top on, as the copy key copies it (issue #147): without the
// frame, and with the rows of one line of the book - a paragraph, a title -
// joined into one line again. The text is taken from the book, so that the
// spaces the formatting added to indent, centre or justify a row are not in
// it. A line of the book that begins above top or goes on below the last
// row is cut there: only what is on the screen is copied. The lines are
// separated by "\n"; a row without text, as between two sections, is an
// empty line. The rows below the last line of the book add nothing, and so
// do the lines of a box's frame (#172): of a note only its text is copied.
func (s *Session) ScreenText(top, rows int) string {
	top, end := max(top, 0), min(top+rows, len(s.lines))

	var out []string
	for first := top; first < end; {
		if s.lines[first].Frame.IsRule() {
			first++
			continue
		}
		next := first + 1
		for next < end && s.lines[next].Line == s.lines[first].Line {
			next++
		}
		out = append(out, s.linePart(first, next))
		first = next
	}
	return strings.Join(out, "\n")
}

// linePart returns the text of the rows from first up to next of s.lines,
// which are all of one line of the book, as that line has it.
func (s *Session) linePart(first, next int) string {
	line := s.lines[first].Line
	if line < 0 || line >= len(s.book.parsed) {
		return ""
	}
	text := []rune(s.book.parsed[line].Text)

	from, to := s.lines[first].Offset, len(text)
	if next < len(s.lines) && s.lines[next].Line == line {
		to = s.lines[next].Offset
	}
	from, to = min(max(from, 0), len(text)), min(max(to, 0), len(text))
	if from >= to {
		return ""
	}
	return strings.TrimSpace(string(text[from:to]))
}

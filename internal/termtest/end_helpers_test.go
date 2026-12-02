//go:build terminal

package termtest

import "fmt"

// A book is at its end when its last line is on the screen (issue #112):
// the title and the Done column of the library show 100% then, whatever the
// line at the top.

// positionIn is position for a reader that shows rows rows of text: 100%
// when the last line is on the screen.
func positionIn(line, total, rows int) string {
	if line+rows >= total {
		return fmt.Sprintf("[100%%] [%d/%d]", line+1, total)
	}
	return position(line, total)
}

// libraryDoneIn is libraryDone for a book saved by a reader that showed
// rows rows of text: 100% when the last line was on the screen.
func libraryDoneIn(lineLast, lineTotal, rows int) string {
	if lineLast+rows >= lineTotal {
		return "100%"
	}
	return libraryDone(lineLast, lineTotal)
}

package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/harleypig/termreader/internal/app"
	"github.com/harleypig/termreader/internal/testsupport"
)

// The books and the checks of the tests of boxes (#172).

// The characters of the frame of a box, built from their numbers: a single
// line.
var (
	boxTopLeft     = string(rune(0x250C))
	boxTopRight    = string(rune(0x2510))
	boxBottomLeft  = string(rune(0x2514))
	boxBottomRight = string(rune(0x2518))
	boxAcross      = string(rune(0x2500))
	boxSide        = string(rune(0x2502))
)

// boxTopOf and boxBottomOf return the top and the bottom line of a box
// width cells wide.
func boxTopOf(width int) string {
	return boxTopLeft + strings.Repeat(boxAcross, width-2) + boxTopRight
}

func boxBottomOf(width int) string {
	return boxBottomLeft + strings.Repeat(boxAcross, width-2) + boxBottomRight
}

// boxedRow returns a row of text inside a box width cells wide, for a text
// whose every character takes one cell: a side, a space, the text filled up
// with spaces, a space and a side.
func boxedRow(text string, width int) string {
	return boxSide + " " + text + strings.Repeat(" ", width-4-len([]rune(text))) + " " + boxSide
}

// boxNote returns an author's note of paragraphs as a block that is a box
// by its class alone: the book has no stylesheet.
func boxNote(paragraphs ...string) string {
	var b strings.Builder
	b.WriteString(`<div class="author-note">`)
	for _, p := range paragraphs {
		b.WriteString("<p>" + p + "</p>")
	}
	b.WriteString("</div>\n")
	return b.String()
}

// boxParagraphs returns n paragraphs as the body of a document, each
// "<what> NN." so that it fits into one row.
func boxParagraphs(what string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("%s %02d.", what, i+1)
	}
	return out
}

// boxEPUB returns an EPUB book of the documents with the bodies given, in
// that order, and no table of contents.
func boxEPUB(t *testing.T, bodies ...string) []byte {
	t.Helper()
	files := []testsupport.File{
		{Name: "mimetype", Content: []byte("application/epub+zip"), Stored: true},
		{Name: "META-INF/container.xml", Content: []byte(testsupport.Container("OEBPS/content.opf"))},
	}
	var manifest, spine strings.Builder
	for i, body := range bodies {
		name := fmt.Sprintf("doc%d.xhtml", i+1)
		files = append(files, testsupport.File{Name: "OEBPS/" + name, Content: []byte(testsupport.XHTML("Doc", body))})
		fmt.Fprintf(&manifest, `    <item id="d%d" href="%s" media-type="application/xhtml+xml"/>`+"\n", i+1, name)
		fmt.Fprintf(&spine, `    <itemref idref="d%d"/>`+"\n", i+1)
	}
	files = append(files, testsupport.File{Name: "OEBPS/content.opf", Content: []byte(testsupport.PackageFile(
		testsupport.OPFMetadata(testsupport.Book{Title: "Boxed", Authors: []testsupport.Author{{First: "Jane", Last: "Doe"}}}),
		manifest.String(), "", spine.String()))})
	return testsupport.ZipFiles(t, files)
}

// openBoxBook opens an EPUB book of the bodies in a display, the way
// openBook opens an FB2 book; the lines of shown are not set.
func openBoxBook(t *testing.T, o bookOptions, bodies ...string) *shown {
	t.Helper()
	if o.cols == 0 {
		o.cols, o.rows = 80, 24
	}
	o.file, o.fb2 = "book.epub", boxEPUB(t, bodies...)

	s := &shown{t: t}
	var book *app.Book
	s.conf, s.session, book = newSession(t, o)
	s.path = book.FileName

	view, err := s.session.Start(book, textWidth(o.cols), drawnRowsOf(o.cols, o.rows))
	if err != nil {
		t.Fatal(err)
	}
	s.display = newDisplay(s.conf, s.session, view, o.cols, o.rows)
	timer := saveTimer
	t.Cleanup(func() { saveTimer = timer })
	saveTimer = func(wait time.Duration) tea.Cmd {
		s.waits = append(s.waits, wait)
		return func() tea.Msg { return saveDue{} }
	}
	return s
}

// drawn returns the canvas the reader is drawn on now.
func (s *shown) drawn() *canvas {
	screen := newCanvas(s.display.width, s.display.height, s.display.cells, s.display.style)
	s.display.drawReader(screen)
	return screen
}

// cellsAt returns the characters of the cells of row y of a canvas from
// column x on, count of them, the second cell of a wide character as "".
func cellsAt(c *canvas, x, y, count int) []string {
	out := make([]string, 0, count)
	for col := x; col < x+count; col++ {
		if cell := c.at(col, y); cell != nil {
			out = append(out, cell.text)
		}
	}
	return out
}

// rowKind tells what a row of the text of a page is to a box, read from
// the canvas at the page's first and last column: "T" a top line, "B" a
// bottom line, "S" a row with both sides, "R" a line across the page, and
// "." anything else.
func rowKind(c *canvas, x, width, y int) string {
	first, last := c.at(x, y).text, c.at(x+width-1, y).text
	switch {
	case first == boxTopLeft && last == boxTopRight:
		return "T"
	case first == boxBottomLeft && last == boxBottomRight:
		return "B"
	case first == boxSide && last == boxSide:
		return "S"
	case first == boxAcross && last == boxAcross:
		return "R"
	}
	return "."
}

// pageKinds returns rowKind for every row of the text of a page.
func (s *shown) pageKinds(page int) string {
	c := s.drawn()
	var out strings.Builder
	for row := range s.display.textRows() {
		out.WriteString(rowKind(c, s.display.pageLeft(page), s.display.book.pageWidth, 1+row))
	}
	return out.String()
}

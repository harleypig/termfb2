//go:build terminal

package termtest

import (
	"encoding/base64"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// Boxes in the reader in a real terminal (#172): an author's note of an
// EPUB book in a frame of single lines, before a chapter's text, after it,
// and longer than a screen; with two pages; switched off; copied; found by
// the search.

// The characters of the frame of a box, built from their numbers.
var (
	framedTopLeft    = string(rune(0x250C))
	framedBottomLeft = string(rune(0x2514))
	framedAcross     = string(rune(0x2500))
	framedSide       = string(rune(0x2502))
)

// framedNote returns an author's note of paragraphs, a box by its class.
func framedNote(paragraphs ...string) string {
	return `<div class="author-note"><p>` + strings.Join(paragraphs, "</p><p>") + "</p></div>\n"
}

// framedLines returns n texts "<what> NN.", each one row at any width.
func framedLines(what string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("%s %02d.", what, i+1)
	}
	return out
}

// framedParagraphs returns framedLines as paragraphs of a body.
func framedParagraphs(what string, n int) string {
	return "<p>" + strings.Join(framedLines(what, n), "</p>\n<p>") + "</p>\n"
}

// framedBook writes the book of these tests in dir and returns its path:
// chapter one opens with a note, chapter two ends with one, and chapter
// three opens with a note of 60 rows, which runs over three screens of 24
// rows with its frame lines on the first and the third.
func framedBook(t *testing.T, dir string) string {
	t.Helper()
	bodies := []string{
		"<h1>Chapter One</h1>\n" + framedNote("NOTEBEFORE: thanks for reading.") + framedParagraphs("One", 30),
		"<h1>Chapter Two</h1>\n" + framedParagraphs("Two", 10) + framedNote("NOTEAFTER: a zebra came to visit."),
		"<h1>Chapter Three</h1>\n" + framedNote(framedLines("Long note", 60)...) + "<p>The end of the story.</p>\n",
	}
	files := []testsupport.File{
		{Name: "mimetype", Content: []byte("application/epub+zip"), Stored: true},
		{Name: "META-INF/container.xml", Content: []byte(testsupport.Container("OEBPS/content.opf"))},
	}
	var manifest, spine strings.Builder
	for i, body := range bodies {
		name := fmt.Sprintf("ch%d.xhtml", i+1)
		files = append(files, testsupport.File{Name: "OEBPS/" + name, Content: []byte(testsupport.XHTML("Chapter", body))})
		fmt.Fprintf(&manifest, `    <item id="c%d" href="%s" media-type="application/xhtml+xml"/>`+"\n", i+1, name)
		fmt.Fprintf(&spine, `    <itemref idref="c%d"/>`+"\n", i+1)
	}
	files = append(files, testsupport.File{Name: "OEBPS/content.opf", Content: []byte(testsupport.PackageFile(
		testsupport.OPFMetadata(testsupport.Book{Title: "Boxed", Authors: []testsupport.Author{{First: "Jane", Last: "Doe"}}}),
		manifest.String(), "", spine.String()))})
	return testsupport.WriteFile(t, filepath.Join(dir, "boxed.epub"), testsupport.ZipFiles(t, files))
}

// framedRow returns a row of text inside a box width cells wide.
func framedRow(text string, width int) string {
	return framedSide + " " + text + strings.Repeat(" ", width-4-len([]rune(text))) + " " + framedSide
}

// framedSearch searches for text and waits for its row at the top.
func framedSearch(s *Session, text string) []string {
	s.t.Helper()
	s.Press("/")
	s.Type(text)
	s.Press("Enter")
	return s.waitFor(text+" in the top row", func(screen []string) bool {
		rows := textOf(screen)
		return len(rows) > 0 && strings.Contains(rows[0], text)
	})
}

// At 80 columns: the note before the text of chapter one in its frame,
// the note after the text of chapter two found by the search and marked
// two cells in from the side, and c copying the screen without the frame.
//
// Goes red if the frame is not drawn or drawn in the wrong cells, if the
// mark of the match is not on the match's cells, or if a frame character
// is copied.
func TestReaderBoxesAt80Columns(t *testing.T) {
	dir := t.TempDir()
	s := StartProgram(t, ShellOptions{Options: Options{Dir: dir}}, binary, framedBook(t, dir))
	screen := s.WaitTitle("Boxed")
	rows := textOf(screen)
	top := framedTopLeft + strings.Repeat(framedAcross, 76) + string(rune(0x2510))
	want := []string{top, framedRow("  NOTEBEFORE: thanks for reading.", 78), framedBottomLeft + strings.Repeat(framedAcross, 76) + string(rune(0x2518)), "  One 01."}
	for i, w := range want {
		if rows[1+i] != w {
			t.Errorf("row %d is %q, want %q", 1+i, rows[1+i], w)
		}
	}

	// c copies the note's text and no frame
	const start = clipboardStart
	before := strings.Count(s.RawSoFar(), start)
	s.Press("c")
	s.WaitFor("sent to the clipboard")
	// the notice can be on the screen before the sequence written ahead of
	// it is in the file of RawSoFar (RawUntil)
	raw := s.RawUntil(clipboardDone(before))
	if n := strings.Count(raw, start) - before; n != 1 {
		t.Fatalf("c wrote %d clipboard sequences, want 1", n)
	}
	sequence := raw[strings.LastIndex(raw, start)+len(start):]
	end := strings.IndexAny(sequence, "\a\x1b")
	if end < 0 {
		t.Fatalf("the clipboard sequence does not end: %q", sequence)
	}
	data, err := base64.StdEncoding.DecodeString(sequence[:end])
	if err != nil {
		t.Fatal(err)
	}
	copied := string(data)
	if !strings.HasPrefix(copied, "Chapter One\nNOTEBEFORE: thanks for reading.\nOne 01.\n") {
		t.Errorf("c copies\n%s", copied)
	}
	for _, r := range copied {
		if r >= 0x2500 && r <= 0x257F {
			t.Errorf("c copies the frame character %q", r)
		}
	}

	// the search into the note after chapter two's text
	s.Press("Down")
	rows = textOf(framedSearch(s.Session, "zebra"))
	if !strings.HasPrefix(rows[0], framedSide+"   NOTEAFTER") || !strings.HasPrefix(rows[1], framedBottomLeft) {
		t.Errorf("the top rows are %q and %q, want the note and its bottom line", rows[0], rows[1])
	}
	waitMarked(t, s.Session, 1)
	line := s.LineColours(1)
	mark := strings.Index(line, "\x1b[7m")
	if got := stripSGR(line[:mark]); got != "║"+framedSide+"   NOTEAFTER: a " {
		t.Errorf("the mark begins after %q, want after the side, a space, the indent and \"NOTEAFTER: a \"", got)
	}
	if !strings.HasPrefix(stripSGR(line[mark:]), "zebra") {
		t.Errorf("the mark is on %q, want on zebra", stripSGR(line[mark:]))
	}
}

// stripSGR returns a line of LineColours without its escape sequences.
func stripSGR(line string) string {
	var out strings.Builder
	for i := 0; i < len(line); i++ {
		if line[i] == '\x1b' {
			for i < len(line) && line[i] != 'm' {
				i++
			}
			continue
		}
		out.WriteByte(line[i])
	}
	return out.String()
}

// A note longer than a screen is paged through: the first screen has its
// top line and no bottom line, the next one sides in every row and neither
// line, the last one the bottom line and the text after the note.
//
// Goes red if a top or a bottom line is drawn on a screen where the box
// goes on, or the sides are left out.
func TestReaderBoxLongerThanAScreen(t *testing.T) {
	dir := t.TempDir()
	s := Start(t, Options{Dir: dir}, framedBook(t, dir))
	s.WaitTitle("Boxed")
	rows := textOf(framedSearch(s, "Chapter Three"))
	if !strings.HasPrefix(rows[1], framedTopLeft) || !strings.HasPrefix(rows[21], framedSide) || strings.Contains(strings.Join(rows, "\n"), framedBottomLeft) {
		t.Errorf("the first screen of the note:\n%s", strings.Join(rows, "\n"))
	}

	s.Press("PageDown")
	screen := s.waitFor("the next screen", func(screen []string) bool {
		return !strings.Contains(textOf(screen)[0], "Chapter Three")
	})
	rows = textOf(screen)
	for i, row := range rows {
		if !strings.HasPrefix(row, framedSide) || !strings.HasSuffix(row, framedSide) {
			t.Errorf("row %d of the second screen is %q, want sides", i, row)
		}
	}

	s.Press("PageDown")
	screen = s.WaitFor("The end of the story.")
	joined := strings.Join(textOf(screen), "\n")
	if !strings.HasPrefix(textOf(screen)[0], framedSide) || strings.Contains(joined, framedTopLeft) || !strings.Contains(joined, framedBottomLeft) {
		t.Errorf("the last screen of the note:\n%s", joined)
	}
}

// At 200 columns, with two pages, the long note runs from the left page on
// at the top of the right one, with sides and no top line there.
//
// Goes red if the right page draws a top line where the box goes on, or
// no sides.
func TestReaderBoxOnTwoPages(t *testing.T) {
	dir := t.TempDir()
	s := Start(t, Options{Dir: dir, Cols: 200, Rows: 24}, framedBook(t, dir))
	s.WaitTitle("Boxed")
	rows := textOf(framedSearch(s, "Chapter Three"))
	if n := strings.Count(rows[1], framedTopLeft); n != 1 {
		t.Errorf("row 1 has %d top lines, want the left page's: %q", n, rows[1])
	}
	if n := strings.Count(rows[0], framedSide); n != 2 || strings.Contains(rows[0], framedTopLeft) {
		t.Errorf("row 0 is %q, want the sides of the note on the right page and no top line", rows[0])
	}
	if !strings.Contains(rows[0], "Chapter Three") {
		t.Errorf("row 0 is %q, want the heading on the left page", rows[0])
	}
}

// With readerBoxes = 0 nothing of a frame is drawn, and the note is a
// paragraph as any other, at the left edge of the page.
//
// Goes red if a box is drawn with the setting off.
func TestReaderBoxesOff(t *testing.T) {
	dir := t.TempDir()
	readerConf(t, dir, "readerBoxes = 0\n")
	s := Start(t, Options{Dir: dir}, framedBook(t, dir))
	rows := textOf(s.WaitTitle("Boxed"))
	if rows[1] != "  NOTEBEFORE: thanks for reading." || rows[2] != "  One 01." {
		t.Errorf("the rows are %q and %q, want the note and the text as paragraphs", rows[1], rows[2])
	}
	rows = textOf(framedSearch(s, "Chapter Three"))
	for i, row := range rows {
		if strings.ContainsAny(row, framedTopLeft+framedBottomLeft+framedAcross+framedSide) {
			t.Errorf("row %d has a frame with boxes off: %q", i, row)
		}
	}
}

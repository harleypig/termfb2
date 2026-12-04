//go:build terminal

package termtest

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// The table of contents of the kind of book its owner reads most (issue
// #166): an EPUB a browser extension makes of a web serial. An NCX and no
// navigation document; one document a chapter, about a hundred of them; the
// entries point at the documents, with no fragment; and many chapters open
// with an author's note, before the chapter's heading or after it.

// serialChapters is the number of chapters of serialBook.
const serialChapters = 100

// serialTitle is the title of chapter n in the book's table.
func serialTitle(n int) string { return fmt.Sprintf("Chapter %d - Part %d", n, n) }

// serialNote is the text of the author's note of chapter n: the first block
// of an odd chapter, ahead of its heading, and the block after the heading
// of an even one.
func serialNote(n int) string { return fmt.Sprintf("A/N %03d: thank you for reading.", n) }

// serialPara is the text of paragraph p of chapter n, which tells where it
// is: "C057-P12 ...".
func serialPara(t *testing.T, n, p int) string {
	return fmt.Sprintf("C%03d-P%02d %s", n, p, testsupport.Paragraph(t, testsupport.Latin, p))
}

// serialBook writes the book in dir and returns its path. It is built here,
// not by testsupport.EPUB, whose table always has a navigation document.
func serialBook(t *testing.T, dir string) string {
	t.Helper()
	files := []testsupport.File{
		{Name: "mimetype", Content: []byte("application/epub+zip"), Stored: true},
		{Name: "META-INF/container.xml", Content: []byte(testsupport.Container("OEBPS/content.opf"))},
	}
	var manifest, spine, points strings.Builder
	for n := 1; n <= serialChapters; n++ {
		var body strings.Builder
		heading := "<h1>" + serialTitle(n) + "</h1>\n"
		note := "<p><strong>" + serialNote(n) + "</strong></p>\n"
		if n%2 == 1 {
			body.WriteString(note + heading)
		} else {
			body.WriteString(heading + note)
		}
		for p := 1; p <= 30; p++ {
			body.WriteString("<p>" + serialPara(t, n, p) + "</p>\n")
		}
		name := fmt.Sprintf("chapter-%03d.xhtml", n)
		files = append(files, testsupport.File{Name: "OEBPS/" + name, Content: []byte(testsupport.XHTML(serialTitle(n), body.String()))})
		fmt.Fprintf(&manifest, `    <item id="c%d" href="%s" media-type="application/xhtml+xml"/>`+"\n", n, name)
		fmt.Fprintf(&spine, `    <itemref idref="c%d"/>`+"\n", n)
		fmt.Fprintf(&points, `    <navPoint id="np%d" playOrder="%d"><navLabel><text>%s</text></navLabel><content src="%s"/></navPoint>`+"\n",
			n, n, serialTitle(n), name)
	}
	manifest.WriteString(`    <item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>` + "\n")
	files = append(files,
		testsupport.File{Name: "OEBPS/toc.ncx", Content: []byte(`<?xml version="1.0" encoding="UTF-8"?>
<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1">
  <navMap>
` + points.String() + `  </navMap>
</ncx>
`)},
		testsupport.File{Name: "OEBPS/content.opf", Content: []byte(testsupport.PackageFile(
			testsupport.OPFMetadata(testsupport.Book{Title: "Serial", Authors: []testsupport.Author{{First: "Web", Last: "Author"}}}),
			manifest.String(), ` toc="ncx"`, spine.String()))})
	return testsupport.WriteFile(t, filepath.Join(dir, "serial.epub"), testsupport.ZipFiles(t, files))
}

// t lists every chapter in the order of the book; Enter on one puts its
// first line at the top, the author's note of an odd chapter and the
// heading of an even one; chapter in the line at the top follows the
// reader as it pages from one chapter into the next; and the book opens
// again in the chapter it was left in.
//
// It goes red if an entry of the NCX is lost or reordered (the list), if an
// entry without a fragment is placed anywhere but its document's first line
// (the top row after Enter), if the current entry lags or leads the text
// at a chapter's boundary (the paging loop), or if the saved place is not
// the one Enter went to (the second start).
func TestContentsOfAWebSerial(t *testing.T) {
	dir := t.TempDir()
	path := serialBook(t, dir)
	readerConf(t, dir, "readerTopLine = %{title}%( / %{chapter}%)\n")
	s := Start(t, Options{Dir: dir}, path)
	s.WaitTitle("Serial / " + serialTitle(1))

	// every entry, collected a page of the list at a time
	s.Press("t")
	s.WaitTitle(fmt.Sprintf("[1/%d] Contents", serialChapters))
	var listed []string
	for {
		screen := s.Screen()
		for _, row := range insideOf(t, screen) {
			// the scroll bar in the last column is no part of an entry
			row = strings.TrimRight(row, " ▲▼░■")
			if row != "" && !slices.Contains(listed, row) {
				listed = append(listed, row)
			}
		}
		if strings.HasPrefix(titleOf(screen), fmt.Sprintf("[%d/", serialChapters)) {
			break
		}
		before := titleOf(screen)
		s.Press("PageDown")
		s.waitFor("the selection to move from "+before, func(screen []string) bool {
			return titleOf(screen) != before
		})
	}
	var want []string
	for n := 1; n <= serialChapters; n++ {
		want = append(want, serialTitle(n))
	}
	// the bottom line of the frame is not a row of textOf, so nothing but
	// the entries is collected
	if !slices.Equal(listed, want) {
		t.Fatalf("the table lists\n%s\nwant the %d chapters in order", strings.Join(listed, "\n"), serialChapters)
	}

	// chapter 57, an odd one: its author's note is its first line
	s.Press("Home")
	s.WaitTitle(fmt.Sprintf("[1/%d] Contents", serialChapters))
	for range 56 {
		s.Press("Down")
	}
	s.WaitTitle(fmt.Sprintf("[57/%d] Contents", serialChapters))
	s.Press("Enter")
	waitTopRow(s, serialNote(57))
	s.WaitTitle("Serial / " + serialTitle(57))

	// paging into chapter 58: the top line names the chapter of the top row
	for steps := 0; ; steps++ {
		screen := s.Screen()
		top, title := textOf(screen)[0], titleOf(screen)
		in58 := strings.Contains(top, "C058-") || strings.Contains(top, serialTitle(58)) || strings.Contains(top, serialNote(58))
		if in58 {
			if !strings.Contains(title, serialTitle(58)) {
				t.Fatalf("the top row %q is chapter 58, the top line says %q", top, title)
			}
			break
		}
		if strings.Contains(top, "C057-") && !strings.Contains(title, serialTitle(57)) {
			t.Fatalf("the top row %q is chapter 57, the top line says %q", top, title)
		}
		if steps > 200 {
			t.Fatalf("chapter 58 never reached the top:\n%s", strings.Join(screen, "\n"))
		}
		s.Press("Down")
		s.waitFor("the reader to move from "+top, func(screen []string) bool {
			return len(textOf(screen)) > 0 && textOf(screen)[0] != top
		})
	}

	// chapter 60, an even one: its heading is its first line
	s.Press("t")
	s.WaitTitle(fmt.Sprintf("[58/%d] Contents", serialChapters))
	s.Press("Down", "Down")
	s.WaitTitle(fmt.Sprintf("[60/%d] Contents", serialChapters))
	s.Press("Enter")
	waitTopRow(s, serialTitle(60))
	s.WaitTitle("Serial / " + serialTitle(60))

	if code := s.Quit(); code != 0 {
		t.Fatalf("exit code = %d", code)
	}
	again := Start(t, Options{Dir: dir, ConfDir: s.ConfDir})
	waitTopRow(again, serialTitle(60))
	again.WaitTitle("Serial / " + serialTitle(60))
	again.Quit()
}

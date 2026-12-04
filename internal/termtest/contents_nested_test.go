//go:build terminal

package termtest

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// A nested table of an EPUB whose inner entries point into a document by a
// fragment, in the real program (issue #166). testsupport's builder points
// an inner entry at the document of the entry around it, with no fragment,
// so the book is written here: two parts, a document each, three scenes in
// each part, each scene's heading carrying the id its entry points at.

// nestedScene is the title of scene c of part p.
func nestedScene(p, c int) string { return fmt.Sprintf("Scene %d.%d", p, c) }

// nestedEPUB writes the book with its table as a navigation document (nav)
// or as an NCX file alone, and returns its path.
func nestedEPUB(t *testing.T, dir string, nav bool) string {
	t.Helper()
	files := []testsupport.File{
		{Name: "mimetype", Content: []byte("application/epub+zip"), Stored: true},
		{Name: "META-INF/container.xml", Content: []byte(testsupport.Container("OEBPS/content.opf"))},
	}
	var manifest, spine, list, points strings.Builder
	list.WriteString("<ol>\n")
	for p := 1; p <= 2; p++ {
		name := fmt.Sprintf("part%d.xhtml", p)
		var body strings.Builder
		fmt.Fprintf(&body, "<h1>Part %d</h1>\n", p)
		fmt.Fprintf(&list, `<li><a href="%s">Part %d</a><ol>`+"\n", name, p)
		fmt.Fprintf(&points, `<navPoint id="p%d"><navLabel><text>Part %d</text></navLabel><content src="%s"/>`+"\n", p, p, name)
		for c := 1; c <= 3; c++ {
			id := fmt.Sprintf("s%d-%d", p, c)
			fmt.Fprintf(&body, `<h2 id="%s">%s</h2>`+"\n", id, nestedScene(p, c))
			for i := 1; i <= 30; i++ {
				fmt.Fprintf(&body, "<p>S%d%d-%02d %s</p>\n", p, c, i, testsupport.Paragraph(t, testsupport.Latin, i))
			}
			fmt.Fprintf(&list, `<li><a href="%s#%s">%s</a></li>`+"\n", name, id, nestedScene(p, c))
			fmt.Fprintf(&points, `<navPoint id="%s"><navLabel><text>%s</text></navLabel><content src="%s#%s"/></navPoint>`+"\n",
				id, nestedScene(p, c), name, id)
		}
		list.WriteString("</ol></li>\n")
		points.WriteString("</navPoint>\n")
		files = append(files, testsupport.File{Name: "OEBPS/" + name, Content: []byte(testsupport.XHTML(name, body.String()))})
		fmt.Fprintf(&manifest, `<item id="part%d" href="%s" media-type="application/xhtml+xml"/>`+"\n", p, name)
		fmt.Fprintf(&spine, `<itemref idref="part%d"/>`+"\n", p)
	}
	list.WriteString("</ol>\n")
	spineAttr := ""
	if nav {
		doc := strings.Replace(testsupport.XHTML("Contents", `<nav epub:type="toc">`+"\n"+list.String()+"</nav>\n"),
			`<html xmlns="http://www.w3.org/1999/xhtml">`,
			`<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops">`, 1)
		files = append(files, testsupport.File{Name: "OEBPS/nav.xhtml", Content: []byte(doc)})
		manifest.WriteString(`<item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>` + "\n")
	} else {
		files = append(files, testsupport.File{Name: "OEBPS/toc.ncx", Content: []byte(`<?xml version="1.0" encoding="UTF-8"?>
<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1"><navMap>
` + points.String() + `</navMap></ncx>
`)})
		manifest.WriteString(`<item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>` + "\n")
		spineAttr = ` toc="ncx"`
	}
	files = append(files, testsupport.File{Name: "OEBPS/content.opf", Content: []byte(testsupport.PackageFile(
		testsupport.OPFMetadata(testsupport.Book{Title: "Nested"}), manifest.String(), spineAttr, spine.String()))})
	return testsupport.WriteFile(t, filepath.Join(dir, "nested.epub"), testsupport.ZipFiles(t, files))
}

// The table lists the parts and their scenes indented under them; Enter on
// an inner entry puts its heading, in the middle of its part's document, at
// the top, and chapter in the top line names it; the selection follows into
// the next scene as the reader pages on; the place survives a restart.
//
// It goes red if the fragment of an inner entry is not followed (the scene
// would open at its part's first line), if the nesting is lost (the
// indented rows), or if the current entry stays with the part rather than
// the scene inside it.
func TestContentsNestedEPUBWithFragments(t *testing.T) {
	for _, nav := range []bool{true, false} {
		name := map[bool]string{true: "nav", false: "ncx"}[nav]
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := nestedEPUB(t, dir, nav)
			readerConf(t, dir, "readerTopLine = %{title}%( / %{chapter}%)\n")
			s := Start(t, Options{Dir: dir}, path)
			s.WaitTitle("Nested / Part 1")

			s.Press("t")
			screen := s.WaitTitle("[1/8] Contents")
			want := []string{"Part 1", "  Scene 1.1", "  Scene 1.2", "  Scene 1.3", "Part 2", "  Scene 2.1", "  Scene 2.2", "  Scene 2.3"}
			rows := insideOf(t, screen)
			for i, w := range want {
				if rows[i] != w {
					t.Errorf("row %d is %q, want %q", i, rows[i], w)
				}
			}

			// Scene 2.2 is the seventh entry
			for range 6 {
				s.Press("Down")
			}
			s.WaitTitle("[7/8] Contents")
			s.Press("Enter")
			waitTopRow(s, nestedScene(2, 2))
			s.WaitTitle("Nested / " + nestedScene(2, 2))

			// a page on, still in the scene; the table opened again selects it
			s.Press("PageDown")
			waitTopRow(s, "S22-")
			s.WaitTitle("Nested / " + nestedScene(2, 2))
			s.Press("t")
			s.WaitTitle("[7/8] Contents")
			s.Press("Escape")

			if code := s.Quit(); code != 0 {
				t.Fatalf("exit code = %d", code)
			}
			again := Start(t, Options{Dir: dir, ConfDir: s.ConfDir})
			waitTopRow(again, "S22-")
			again.WaitTitle("Nested / " + nestedScene(2, 2))
			again.Quit()
		})
	}
}

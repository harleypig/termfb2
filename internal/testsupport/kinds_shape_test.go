package testsupport

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"strings"
	"testing"
)

// The kinds whose point is their shape: sections inside sections, sections
// without titles, and a table of contents (#160). TestKindsRead cannot see
// that shape, because it compares what the parser reads with Lines, and
// Lines are worked out from the same Book the file is: a nested book built
// flat, or an untitled one built with titles, changes both alike and stays
// green there. So this test reads the files themselves and pins their
// outline as a literal.
//
// Goes red if a kind is built flat (a section no longer inside its
// parent), if a heading moves to another level, if an untitled kind gains
// a title or a heading, or if the table of contents of epub-toc changes its
// entries, their nesting or where they point.
//
// Each section inside a chapter of epub-toc has an id, and both of its
// tables point at it, so that every entry of the table lands on its own
// heading (#160); before, the nested entries pointed at their chapter's
// file with no fragment, and the NCX listed the chapters only. What it does
// not cover: the text of the paragraphs (TestKindsRead and
// TestBookLines hold that), and the other kinds.
func TestKindsShape(t *testing.T) {
	for _, tt := range []struct {
		kind string
		// file is the file of the book whose outline is pinned: "" for an
		// FB2 book, a name in the archive for an EPUB
		file string
		want string
	}{
		{"fb2-nested", "", `
section
  title "Chapter One"
  section
    title "Part A"
  section
    title "Part B"
    section
      title "Part B.1"
section
  title "Chapter Two"
`},
		{"fb2-untitled-sections", "", `
section
section
`},
		{"epub-nested", "OEBPS/ch1.xhtml", `
h1 "Chapter One"
section
  h2 "Part A"
section
  h2 "Part B"
  section
    h3 "Part B.1"
`},
		{"epub-nested", "OEBPS/ch2.xhtml", `
h1 "Chapter Two"
`},
		{"epub-untitled-sections", "OEBPS/ch1.xhtml", ``},
		{"epub-untitled-sections", "OEBPS/ch2.xhtml", ``},
		{"epub-toc", "OEBPS/ch1.xhtml", `
h1 "Chapter One"
section
  h2 "Part A"
section
  h2 "Part B"
  section
    h3 "Part B.1"
`},
		{"epub-toc", "OEBPS/nav.xhtml", `
list
  entry ch1.xhtml "Chapter One"
  list
    entry ch1.xhtml#s1-1 "Part A"
    entry ch1.xhtml#s1-2 "Part B"
    list
      entry ch1.xhtml#s1-2-1 "Part B.1"
  entry ch2.xhtml "Chapter Two"
`},
		{"epub-toc", "OEBPS/toc.ncx", `
entry ch1.xhtml "Chapter One"
  entry ch1.xhtml#s1-1 "Part A"
  entry ch1.xhtml#s1-2 "Part B"
    entry ch1.xhtml#s1-2-1 "Part B.1"
entry ch2.xhtml "Chapter Two"
`},
	} {
		name := tt.kind
		if tt.file != "" {
			name += " " + tt.file
		}
		t.Run(name, func(t *testing.T) {
			data := BuildKind(t, tt.kind).Data
			if tt.file != "" {
				data = epubEntry(t, data, tt.file)
			}
			got := xmlOutline(t, data)
			if want := strings.TrimPrefix(tt.want, "\n"); got != want {
				t.Errorf("outline:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// The spine of epub-toc leaves out its two tables of contents: they are
// not read as text. Goes red if either is put in the spine.
func TestKindEPUBTOCNotInSpine(t *testing.T) {
	opf := string(epubEntry(t, BuildKind(t, "epub-toc").Data, "OEBPS/content.opf"))
	start, end := strings.Index(opf, "<spine"), strings.Index(opf, "</spine>")
	if start < 0 || end < start {
		t.Fatalf("no spine in content.opf:\n%s", opf)
	}
	spine := opf[start:end]
	// without these the test below would pass for a book that has no
	// tables of contents at all
	if !strings.Contains(spine, "<itemref") || !strings.Contains(opf, `id="nav"`) || !strings.Contains(opf, `id="ncx"`) {
		t.Fatalf("the spine lists nothing, or the manifest has no nav and ncx:\n%s", opf)
	}
	for _, id := range []string{`idref="nav"`, `idref="ncx"`} {
		if strings.Contains(spine, id) {
			t.Errorf("the spine has %s:\n%s", id, spine)
		}
	}
}

// epubEntry returns the file called name in the archive data.
func epubEntry(t *testing.T, data []byte, name string) []byte {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range r.File {
		names = append(names, f.Name)
		if f.Name != name {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		content, err := io.ReadAll(rc)
		if err != nil {
			t.Fatal(err)
		}
		return content
	}
	t.Fatalf("no %s in the archive; it has %q", name, names)
	return nil
}

// xmlOutline returns the outline of a book's file, a line for each part
// that gives it its shape, indented two spaces for each level it is inside:
//
//   - FB2: "section" for each <section>, and `title "…"` for its title;
//   - XHTML: "section" for each <div>, and `h2 "…"` for a heading;
//   - a navigation document: "list" for each <ol>, and `entry <href> "…"`
//     for each link in it;
//   - an NCX: `entry <src> "…"` for each <navPoint>, a point inside a
//     point one level in.
//
// A <body> is not a level, so a book's top sections are at the left.
func xmlOutline(t *testing.T, data []byte) string {
	t.Helper()
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = false
	d.Entity = xml.HTMLEntity

	var out strings.Builder
	depth := 0
	// what is being read: a title, a heading or a link, and its text
	var open, label string
	var text strings.Builder
	write := func(line string) {
		out.WriteString(strings.Repeat("  ", depth) + line + "\n")
	}
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("cannot read the file: %v", err)
		}
		switch tok := tok.(type) {
		case xml.StartElement:
			switch n := tok.Name.Local; n {
			case "section", "div":
				write("section")
				depth++
			case "ol":
				write("list")
				depth++
			case "title":
				// an FB2 section's title; the <title> of an XHTML head and
				// the docTitle of an NCX are not in a section
				if depth > 0 {
					open, label = n, "title"
					text.Reset()
				}
			case "h1", "h2", "h3", "h4", "h5", "h6":
				open, label = n, n
				text.Reset()
			case "a":
				open, label = n, "entry "+attr(tok, "href")
				text.Reset()
			case "navPoint":
				open = n
				text.Reset()
				depth++
			case "content":
				// a navigation point is written at its content, which
				// follows its label and comes before the points inside it,
				// at the level the point itself is at
				if open == "navPoint" {
					depth--
					write("entry " + attr(tok, "src") + " " + quoteSpace(text.String()))
					depth++
					open = ""
				}
			}
		case xml.CharData:
			if open != "" {
				text.Write(tok)
			}
		case xml.EndElement:
			switch n := tok.Name.Local; {
			case n == "section" || n == "div" || n == "ol" || n == "navPoint":
				depth--
			case n == open:
				write(label + " " + quoteSpace(text.String()))
				open = ""
			}
		}
	}

	return out.String()
}

// attr returns the value of the attribute name of an element, or "".
func attr(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// quoteSpace returns s quoted, its runs of white space made one space.
func quoteSpace(s string) string {
	return `"` + strings.Join(strings.Fields(s), " ") + `"`
}

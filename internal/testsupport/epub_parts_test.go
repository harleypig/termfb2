package testsupport

import (
	"encoding/xml"
	"strings"
	"testing"
)

// What the parts for hand-built EPUBs give. Goes red if a document is
// left out of the manifest or the spine, the spine reads them in another
// order, a file of the usual layout is renamed, reordered or compressed
// where it is to be stored, a body is lost, or the stylesheet link is put
// anywhere but the head. The EPUB reader's own tests then check what the
// reader makes of these files; this checks only that the files say what
// the parts promise.
func TestEPUBParts(t *testing.T) {
	t.Run("PackageOf", func(t *testing.T) {
		var pkg struct {
			Title    string `xml:"metadata>title"`
			Manifest []struct {
				ID   string `xml:"id,attr"`
				Href string `xml:"href,attr"`
				Type string `xml:"media-type,attr"`
			} `xml:"manifest>item"`
			Spine []struct {
				IDRef string `xml:"idref,attr"`
			} `xml:"spine>itemref"`
		}
		opf := PackageOf(`<dc:title>T</dc:title>`, "b.xhtml", "text/a.xhtml")
		if err := xml.Unmarshal([]byte(opf), &pkg); err != nil {
			t.Fatalf("not XML: %v\n%s", err, opf)
		}
		if pkg.Title != "T" || len(pkg.Manifest) != 2 || len(pkg.Spine) != 2 {
			t.Fatalf("package file: %+v", pkg)
		}
		for i, href := range []string{"b.xhtml", "text/a.xhtml"} {
			item := pkg.Manifest[i]
			if item.Href != href || item.Type != "application/xhtml+xml" || pkg.Spine[i].IDRef != item.ID {
				t.Errorf("document %d: item %+v, spine %+v, want %s read in place %d", i, item, pkg.Spine[i], href, i)
			}
		}
	})

	t.Run("OEBPSFiles", func(t *testing.T) {
		files := OEBPSFiles("<package/>", Text("ch1.xhtml", "one"), Text("img/p.png", "two"))
		want := []struct {
			name, content string
			stored        bool
		}{
			{"mimetype", "application/epub+zip", true},
			{"META-INF/container.xml", Container("OEBPS/content.opf"), false},
			{"OEBPS/content.opf", "<package/>", false},
			{"OEBPS/ch1.xhtml", "one", false},
			{"OEBPS/img/p.png", "two", false},
		}
		if len(files) != len(want) {
			t.Fatalf("%d files, want %d", len(files), len(want))
		}
		for i, w := range want {
			if f := files[i]; f.Name != w.name || string(f.Content) != w.content || f.Stored != w.stored {
				t.Errorf("file %d = %s stored=%v %q, want %s stored=%v %q", i, f.Name, f.Stored, f.Content, w.name, w.stored, w.content)
			}
		}
	})

	t.Run("OEBPS and Bodies are the files packed", func(t *testing.T) {
		if got, want := OEBPS(t, "<package/>", Text("a", "b")), ZipFiles(t, OEBPSFiles("<package/>", Text("a", "b"))); string(got) != string(want) {
			t.Error("OEBPS is not OEBPSFiles packed")
		}
		if got, want := Bodies(t, "", "<p>x</p>"), ZipFiles(t, BodiesFiles("", "<p>x</p>")); string(got) != string(want) {
			t.Error("Bodies is not BodiesFiles packed")
		}
	})

	t.Run("BodiesFiles", func(t *testing.T) {
		files := BodiesFiles(`<dc:title>T</dc:title>`, "<p>One.</p>", "<p>Two.</p>")
		if len(files) != 5 || files[3].Name != "OEBPS/ch1.xhtml" || files[4].Name != "OEBPS/ch2.xhtml" {
			t.Fatalf("files: %v", files)
		}
		for i, body := range []string{"<p>One.</p>", "<p>Two.</p>"} {
			if !strings.Contains(string(files[3+i].Content), "<body>\n"+body+"</body>") {
				t.Errorf("document %d lacks its body %s:\n%s", i+1, body, files[3+i].Content)
			}
		}
		if opf := string(files[2].Content); !strings.Contains(opf, `href="ch1.xhtml"`) || !strings.Contains(opf, `href="ch2.xhtml"`) {
			t.Errorf("package file does not name the documents:\n%s", opf)
		}
	})

	t.Run("Stylesheet", func(t *testing.T) {
		doc := Stylesheet(XHTML("", "<p>x</p>"), "s.css")
		link := `<link rel="stylesheet" href="s.css"/></head>`
		if strings.Count(doc, link) != 1 || strings.Index(doc, link) > strings.Index(doc, "<body>") {
			t.Errorf("no link in the head:\n%s", doc)
		}
	})

	t.Run("Text", func(t *testing.T) {
		if f := Text("a", "b"); f.Name != "a" || string(f.Content) != "b" || f.Stored {
			t.Errorf("Text = %+v", f)
		}
	})
}

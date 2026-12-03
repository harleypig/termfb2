package epub

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// The test book with a table of contents of its own (epub-toc) gives a
// table whose every entry lands on its own heading, a nested one too, from
// its navigation document and from its NCX file alike (#160). Red if the
// builder points a nested entry at its chapter's file again (Part A would
// land on "Chapter One"), or leaves the nested entries out of the NCX.
func TestContentsEPUBOfTheTOCKind(t *testing.T) {
	const want = "1 Chapter One\n2 Part A\n2 Part B\n3 Part B.1\n1 Chapter Two"
	built := testsupport.BuildKind(t, "epub-toc")
	// the same book, its navigation document no longer marked as one
	zr, err := zip.NewReader(bytes.NewReader(built.Data), int64(len(built.Data)))
	if err != nil {
		t.Fatal(err)
	}
	var entries []entry
	marked := false
	for _, f := range zr.File {
		data, err := readFile(f, 1<<20)
		if err != nil {
			t.Fatal(err)
		}
		content := string(data)
		if strings.Contains(content, `properties="nav"`) {
			content, marked = strings.Replace(content, `properties="nav"`, "", 1), true
		}
		entries = append(entries, entry{f.Name, content})
	}
	if !marked {
		t.Fatal("epub-toc has no navigation document")
	}
	withoutNav := zipOf(t, entries...)
	for name, data := range map[string][]byte{"navigation document": built.Data, "NCX file": withoutNav} {
		t.Run(name, func(t *testing.T) {
			lines, toc := contentsOf(t, data)
			var got []string
			for _, e := range toc {
				got = append(got, fmt.Sprintf("%d %s", e.Depth, e.Title))
				if text := lines[e.Line].Text; e.Offset != 0 || text != e.Title {
					t.Errorf("%q lands on %q at %d, want on its heading", e.Title, text, e.Offset)
				}
			}
			if s := strings.Join(got, "\n"); s != want {
				t.Errorf("table:\n%s\nwant:\n%s", s, want)
			}
		})
	}
}

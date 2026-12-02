package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/harleypig/termreader/internal/common"
	cf "github.com/harleypig/termreader/internal/config"
	"github.com/harleypig/termreader/internal/testsupport"
)

// The tests of a book whose file is made again with more or other text
// (issue #173): a web serial made into a book again for every chapter. The
// place it was left at is a place in its text, and it opens there.

// serial is a book of chapters, each a list of paragraphs, and paragraphs
// in front of the first chapter.
type serial struct {
	front    []string
	chapters [][]string
}

// paragraphsPerChapter is how many paragraphs a chapter of newSerial has.
const paragraphsPerChapter = 40

// serialParagraph returns a paragraph of a serial that is long enough to
// take two or three rows at a width of 60, and is the text of no other.
func serialParagraph(chapter, n int) string {
	return fmt.Sprintf("Chapter %d, paragraph %d: the words of this paragraph are its own, and they go on long enough to wrap.", chapter, n)
}

// newSerial returns a serial with this many chapters and a front page.
func newSerial(chapters int) serial {
	b := serial{front: []string{"A web serial, made into a book."}}
	for c := range chapters {
		b = b.withChapter(c + 1)
	}
	return b
}

// withChapter returns the serial with one chapter more at its end, the
// chapter numbered n.
func (b serial) withChapter(n int) serial {
	paragraphs := make([]string, paragraphsPerChapter)
	for i := range paragraphs {
		paragraphs[i] = serialParagraph(n, i+1)
	}
	b.chapters = append(append([][]string{}, b.chapters...), paragraphs)
	return b
}

// edited returns the serial with its chapters copied, for a change that
// does not touch the serial it was made from.
func (b serial) edited() serial {
	c := serial{front: append([]string{}, b.front...)}
	for _, ch := range b.chapters {
		c.chapters = append(c.chapters, append([]string{}, ch...))
	}
	return c
}

func (b serial) fb2() []byte {
	var body strings.Builder
	body.WriteString("<section>\n")
	for _, p := range b.front {
		fmt.Fprintf(&body, "<p>%s</p>\n", p)
	}
	body.WriteString("</section>\n")
	for i, ch := range b.chapters {
		fmt.Fprintf(&body, "<section><title><p>Chapter %d</p></title>\n", i+1)
		for _, p := range ch {
			fmt.Fprintf(&body, "<p>%s</p>\n", p)
		}
		body.WriteString("</section>\n")
	}
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<FictionBook xmlns="http://www.gribuser.ru/xml/fictionbook/2.0">
<description><title-info><author><last-name>Doe</last-name></author><book-title>Serial</book-title></title-info></description>
<body>
` + body.String() + `</body></FictionBook>
`)
}

func (b serial) epub(t *testing.T) []byte {
	t.Helper()
	var manifest, spine strings.Builder
	files := []string{"mimetype", "application/epub+zip", "META-INF/container.xml", epubContainer}

	var front strings.Builder
	for _, p := range b.front {
		fmt.Fprintf(&front, "<p>%s</p>", p)
	}
	docs := []string{front.String()}
	for i, ch := range b.chapters {
		var doc strings.Builder
		fmt.Fprintf(&doc, "<h1>Chapter %d</h1>", i+1)
		for _, p := range ch {
			fmt.Fprintf(&doc, "<p>%s</p>", p)
		}
		docs = append(docs, doc.String())
	}
	for i, doc := range docs {
		fmt.Fprintf(&manifest, `<item id="d%d" href="d%d.xhtml" media-type="application/xhtml+xml"/>`, i, i)
		fmt.Fprintf(&spine, `<itemref idref="d%d"/>`, i)
		files = append(files, fmt.Sprintf("OEBPS/d%d.xhtml", i), epubPage(doc))
	}
	opf := `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Serial</dc:title></metadata>
  <manifest>` + manifest.String() + `</manifest>
  <spine>` + spine.String() + `</spine>
</package>`
	files = append(files, "OEBPS/content.opf", opf)
	return testsupport.Zip(t, files...)
}

// write writes the serial as a book of the format, "FB2" or "EPUB", to
// path, with the time of the file set to at.
func (b serial) write(t *testing.T, format, path string, at time.Time) {
	t.Helper()
	content := b.fb2()
	if format == "EPUB" {
		content = b.epub(t)
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

// oldForm makes what was saved of the book the form an earlier version
// saved: the last file has three lines, and the library record no place,
// no AtEnd and nothing that came after them. Both are given the time at,
// the time they were saved.
func oldForm(t *testing.T, confDir string, at time.Time) {
	t.Helper()
	lastPath := filepath.Join(confDir, common.LASTFILE)
	data, err := os.ReadFile(lastPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitAfter(string(data), "\n")
	if err := os.WriteFile(lastPath, []byte(strings.Join(lines[:3], "")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(lastPath, at, at); err != nil {
		t.Fatal(err)
	}

	recordsDir := filepath.Join(confDir, common.DBFILE, common.DBCOLLECTION)
	entries, err := os.ReadDir(recordsDir)
	if err != nil {
		t.Fatal(err)
	}
	// the fields of a record of v0.8.0
	old := []string{"FilePath", "Id", "Added", "Completed", "LineLast", "LineTotal", "AtEnd", "FirstName", "LastName", "Title", "Sequence", "SequenceNumber", "Language", "Genre"}
	for _, e := range entries {
		path := filepath.Join(recordsDir, e.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var record map[string]any
		if err := json.Unmarshal(data, &record); err != nil {
			t.Fatal(err)
		}
		kept := map[string]any{}
		for _, k := range old {
			if v, ok := record[k]; ok {
				kept[k] = v
			}
		}
		data, err = json.MarshalIndent(kept, "", "\t")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
}

// stampOf returns the size and the time of a file as a saved place has
// them.
func stampOf(t *testing.T, path string) (int64, string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return common.FileStamp(info)
}

// grownCase is a book left at a place, then made again, then opened again.
type grownCase struct {
	// format is "FB2" or "EPUB"; form is "place" for what this version
	// saves and "line" for the line and number of lines of an earlier
	// version; from is "last" to open the book from the last file and
	// "library" to open it from its record.
	format, form, from string
	// at is where the book is left: "end" for its last screen, "middle".
	at string
	// change makes the book that replaces the one read.
	change string
}

// changes are the ways a serial is made again.
var changes = map[string]func(serial) serial{
	"same":          func(b serial) serial { return b },
	"chapter added": func(b serial) serial { return b.withChapter(len(b.chapters) + 1) },
	"paragraph added before": func(b serial) serial {
		c := b.withChapter(len(b.chapters) + 1).edited()
		c.front = append(c.front, "A note from the author, added to the front page.")
		return c
	},
	"paragraph removed before": func(b serial) serial {
		c := b.withChapter(len(b.chapters) + 1).edited()
		c.chapters[0] = c.chapters[0][1:]
		return c
	},
}

// grownRows is the number of rows of text the reader of these tests shows.
const grownRows = 20

// run leaves a serial of three chapters at the place of the case, makes it
// again, opens it again, and returns the text of the line at the top when it
// was left and when it is opened again, the session that opened it and what
// its reader showed first.
func (c grownCase) run(t *testing.T) (left, opened string, again *Session, view BookView) {
	t.Helper()
	confDir, path, left := c.leave(t)
	if c.from == "library" {
		other := sessionIn(t, confDir, true)
		if err := other.conf.SaveLastFileInfo(cf.LastFileInfo{File: sampleBookPath(t), Position: 1, Length: 7}); err != nil {
			t.Fatal(err)
		}
		again, view = startRows(t, confDir, path, grownRows)
	} else {
		again, view = startRows(t, confDir, "", grownRows)
	}
	return left, rowText(again, again.position), again, view
}

// leave leaves a serial of three chapters at the place of the case, read
// with the library on, and makes it again; it returns the directory of the
// configuration, the name of the book, and the text of the line at the top
// when it was left.
func (c grownCase) leave(t *testing.T) (confDir, path, left string) {
	t.Helper()
	_, confDir = newTestSession(t)
	path = filepath.Join(t.TempDir(), "serial."+strings.ToLower(c.format))
	before := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	book := newSerial(3)
	book.write(t, c.format, path, before)

	s, view := startRows(t, confDir, path, grownRows)
	line := view.Lines / 2
	if c.at == "end" {
		line = view.Lines - grownRows
	}
	s.ReaderMoved(line, view.Lines)
	left = rowText(s, line)
	if err := s.Finish(); err != nil {
		t.Fatalf("Finish: %v", err)
	}

	if c.form == "line" {
		oldForm(t, confDir, before.Add(time.Minute))
	}
	if c.change != "same" {
		changes[c.change](book).write(t, c.format, path, before.Add(time.Hour))
	}
	return confDir, path, left
}

// rowText tells where a line of the open book is in its text: the start of
// its paragraph, and the character of the paragraph the line begins at.
func rowText(s *Session, line int) string {
	row := s.lines[line]
	text := []rune(s.book.parsed[row.Line].Text)
	return fmt.Sprintf("%s [+%d]", string(text[:min(len(text), 24)]), row.Offset)
}

func (c grownCase) String() string {
	return fmt.Sprintf("%s, %s, from the %s, left at the %s, %s", c.format, c.form, c.from, c.at, c.change)
}

// A book read to its end, or to its middle, and made again with a chapter
// more opens at the text it was left at: with a place, at the place; with
// only a line and a number of lines, which is as near as an earlier version
// allows, at the same line, the width being the same.
func TestGrownBookOpensWhereItWasLeft(t *testing.T) {
	for _, format := range []string{"FB2", "EPUB"} {
		for _, form := range []string{"place", "line"} {
			for _, from := range []string{"last", "library"} {
				for _, at := range []string{"end", "middle"} {
					c := grownCase{format: format, form: form, from: from, at: at, change: "chapter added"}
					t.Run(c.String(), func(t *testing.T) {
						left, opened, _, _ := c.run(t)
						t.Logf("%s | left at %q | opened at %q", c, left, opened)
						if opened != left {
							t.Errorf("opened at %q, want %q", opened, left)
						}
					})
				}
			}
		}
	}
}

// A place stays on its text when a paragraph is added or removed before it.
func TestPlaceFollowsItsTextWhenTheBookChangesBeforeIt(t *testing.T) {
	for _, format := range []string{"FB2", "EPUB"} {
		for _, change := range []string{"paragraph added before", "paragraph removed before"} {
			for _, at := range []string{"end", "middle"} {
				c := grownCase{format: format, form: "place", from: "last", at: at, change: change}
				t.Run(c.String(), func(t *testing.T) {
					left, opened, _, _ := c.run(t)
					t.Logf("%s | left at %q | opened at %q", c, left, opened)
					if opened != left {
						t.Errorf("opened at %q, want %q", opened, left)
					}
				})
			}
		}
	}
}

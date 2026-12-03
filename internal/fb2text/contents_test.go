package fb2text

import (
	"fmt"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// fb2Contents parses an FB2 book and returns its lines and its table.
func fb2Contents(t *testing.T, data []byte) ([]Line, []ContentsEntry) {
	t.Helper()
	_, lines, toc, err := ParseBookContents(testsupport.TempFile(t, "book.fb2", data))
	if err != nil {
		t.Fatalf("ParseBookContents: %v", err)
	}
	return lines, toc
}

// fb2TOCText is a table as "depth title" lines, indented by depth.
func fb2TOCText(toc []ContentsEntry) string {
	var out []string
	for _, e := range toc {
		out = append(out, fmt.Sprintf("%s%d %s", strings.Repeat("  ", e.Depth-1), e.Depth, e.Title))
	}
	return strings.Join(out, "\n")
}

// checkPlaces checks that every entry points at the first line of its
// title, at its first character.
func checkPlaces(t *testing.T, lines []Line, toc []ContentsEntry) {
	t.Helper()
	for _, e := range toc {
		if e.Line < 0 || e.Line >= len(lines) {
			t.Errorf("entry %q points at line %d of %d", e.Title, e.Line, len(lines))
			continue
		}
		l := lines[e.Line]
		if l.Kind != Title || !strings.HasPrefix(e.Title, l.Text) || e.Offset != 0 {
			t.Errorf("entry %q points at %v, offset %d", e.Title, l, e.Offset)
		}
	}
}

func nestedFB2(t *testing.T) testsupport.Book {
	b := testsupport.SampleBook(t, testsupport.Latin)
	b.Sections[0].Sections = []testsupport.Section{
		{Title: "Part A", Paragraphs: []string{"a"}},
		{Title: "Part B", Paragraphs: []string{"b"}, Sections: []testsupport.Section{
			{Title: "Part B.1", Paragraphs: []string{"b1"}},
		}},
	}
	return b
}

func TestContentsFB2(t *testing.T) {
	untitledOuter := testsupport.SampleBook(t, testsupport.Latin)
	untitledOuter.Sections = []testsupport.Section{{Paragraphs: []string{"x"}, Sections: untitledOuter.Sections}}

	untitled := testsupport.SampleBook(t, testsupport.Latin)
	for i := range untitled.Sections {
		untitled.Sections[i].Title = ""
	}

	notes := testsupport.SampleBook(t, testsupport.Latin)
	notes.Notes = []testsupport.Section{{Title: "1", Paragraphs: []string{"A note."}}, {Title: "2", Paragraphs: []string{"Another."}}}

	tests := []struct {
		name string
		book testsupport.Book
		want string
	}{
		{"plain", testsupport.SampleBook(t, testsupport.Latin), "1 Chapter One\n1 Chapter Two"},
		{"nested three deep", nestedFB2(t), "1 Chapter One\n  2 Part A\n  2 Part B\n    3 Part B.1\n1 Chapter Two"},
		{"inside an untitled section", untitledOuter, "1 Chapter One\n1 Chapter Two"},
		{"no titles", untitled, ""},
		{"notes are no entries", notes, "1 Chapter One\n1 Chapter Two"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines, toc := fb2Contents(t, testsupport.FB2(t, tt.book))
			if got := fb2TOCText(toc); got != tt.want {
				t.Errorf("table:\n%s\nwant:\n%s", got, tt.want)
			}
			checkPlaces(t, lines, toc)
		})
	}
}

// A title of several lines is one entry, its lines joined with a space; the
// title of the body, of a poem and of an untitled section's first
// paragraph are none; an empty title gives no entry.
func TestContentsFB2Titles(t *testing.T) {
	book := `<?xml version="1.0" encoding="UTF-8"?>
<FictionBook xmlns="http://www.gribuser.ru/xml/fictionbook/2.0">
<description><title-info><book-title>B</book-title></title-info></description>
<body><title><p>The Book</p></title>
<section><title><p>Chapter 1</p><empty-line/><p>The   Storm</p></title><p>Text.</p>
<poem><title><p>A Poem</p></title><stanza><v>Line.</v></stanza></poem>
</section>
<section><title><p><emphasis> </emphasis></p></title><p>No title.</p></section>
<section><p>Untitled.</p><section><title><p>Inner</p></title><p>Text.</p></section></section>
</body>
<body name="notes"><section id="n1"><title><p>1</p></title><p>Note.</p></section></body>
</FictionBook>
`
	lines, toc := fb2Contents(t, []byte(book))
	if got, want := fb2TOCText(toc), "1 Chapter 1 The Storm\n1 Inner"; got != want {
		t.Errorf("table:\n%s\nwant:\n%s", got, want)
	}
	checkPlaces(t, lines, toc)
}

// A damaged book has the entries of what was read.
func TestContentsFB2Damaged(t *testing.T) {
	data := testsupport.FB2(t, testsupport.SampleBook(t, testsupport.Latin))
	cut := []byte(strings.Split(string(data), "Chapter Two")[0] + "Chapter Two</p></title><p>broken")
	_, lines, toc, err := ParseBookContents(testsupport.TempFile(t, "book.fb2", cut))
	if err == nil {
		t.Fatal("no error for a damaged book")
	}
	if got, want := fb2TOCText(toc), "1 Chapter One\n1 Chapter Two"; got != want {
		t.Errorf("table:\n%s\nwant:\n%s", got, want)
	}
	checkPlaces(t, lines, toc)
}

// ParseBook and ParseBookContents give the same lines.
func TestContentsFB2SameLines(t *testing.T) {
	file := testsupport.TempFile(t, "book.fb2", testsupport.FB2(t, nestedFB2(t)))
	_, plain, err := ParseBook(file, true)
	if err != nil {
		t.Fatal(err)
	}
	_, lines, _, err := ParseBookContents(file)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(plain) != fmt.Sprint(lines) {
		t.Errorf("lines differ:\n%v\n%v", plain, lines)
	}
}

package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/common"
	cf "github.com/harleypig/termreader/internal/config"
	"github.com/harleypig/termreader/internal/testsupport"
)

// The table of contents in the session (issue #166).

// chaptersBook writes an FB2 book with an untitled opening, then Chapter 1
// with Part 1.1 inside it, Chapter 2, and a short last chapter whose title
// looks like the pattern of the top line. Each paragraph is a line at any
// width the tests use.
func chaptersBook(t *testing.T) string {
	t.Helper()
	paras := func(name string, n int) string {
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, "<p>%s, paragraph %d.</p>\n", name, i+1)
		}
		return b.String()
	}
	content := `<?xml version="1.0" encoding="UTF-8"?>
<FictionBook xmlns="http://www.gribuser.ru/xml/fictionbook/2.0">
<description><title-info><author><last-name>Doe</last-name></author><book-title>Chapters</book-title></title-info></description>
<body>
<section>` + paras("Opening", 5) + `</section>
<section><title><p>Chapter 1</p></title>` + paras("One", 30) + `<section><title><p>Part 1.1</p></title>` + paras("One one", 10) + `</section></section>
<section><title><p>Chapter 2</p></title>` + paras("Two", 30) + `</section>
<section><title><p>%{title} 100%</p></title>` + paras("Last", 3) + `</section>
</body></FictionBook>
`
	path := filepath.Join(t.TempDir(), "chapters.fb2")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// rowWith returns the first row of the formatted book whose text holds s.
func rowWith(t *testing.T, s *Session, text string) int {
	t.Helper()
	for i, l := range s.lines {
		if strings.Contains(l.Text, text) {
			return i
		}
	}
	t.Fatalf("no row holds %q", text)
	return -1
}

func TestContentsOfABook(t *testing.T) {
	_, confDir := newTestSession(t)
	s, _ := startAt(t, confDir, chaptersBook(t), false, 100)

	var got []string
	for _, e := range s.Contents() {
		got = append(got, fmt.Sprintf("%d %s", e.Depth, e.Title))
	}
	if want := "1 Chapter 1|2 Part 1.1|1 Chapter 2|1 %{title} 100%"; strings.Join(got, "|") != want {
		t.Errorf("Contents = %v, want %s", got, want)
	}
}

// The entry the top line is in, at every kind of line, with one page and
// with two: the top of the left page counts.
func TestCurrentEntry(t *testing.T) {
	for _, tt := range []struct {
		name     string
		settings string
		width    int
	}{
		{"one page", "readerPages = one\n", 100},
		{"two pages", "readerPages = two\n", 198},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, confDir := newTestSession(t)
			writeSettings(t, confDir, tt.settings)
			s, view := startAt(t, confDir, chaptersBook(t), false, tt.width)
			if want := map[int]int{100: 1, 198: 2}[tt.width]; view.Pages != want {
				t.Fatalf("%d pages, want %d", view.Pages, want)
			}

			chapter1 := rowWith(t, s, "Chapter 1")
			at := func(row int) int {
				s.ReaderMoved(row, view.Lines)
				return s.CurrentEntry()
			}
			for _, c := range []struct {
				what string
				row  int
				want int
			}{
				{"the first line, before the first entry", 0, -1},
				{"the last line before the first entry", chapter1 - 2, -1},
				{"the empty row before a title", chapter1 - 1, 0},
				{"the title", chapter1, 0},
				{"between entries", rowWith(t, s, "One, paragraph 20."), 0},
				{"inside a nested entry", rowWith(t, s, "One one, paragraph 3."), 1},
				{"after the nested entry", rowWith(t, s, "Two, paragraph 1."), 2},
				{"the last line", view.Lines - 1, 3},
			} {
				if got := at(c.row); got != c.want {
					t.Errorf("%s (row %d): CurrentEntry = %d, want %d", c.what, c.row, got, c.want)
				}
			}
		})
	}
}

// Going to an entry puts its title at the top at every width, the left
// page with two, keeps it there after a resize, and is a move: the place
// is that of the entry and waits to be saved.
func TestGoToEntry(t *testing.T) {
	for _, width := range []int{60, 100, 198} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			_, confDir := newTestSession(t)
			writeSettings(t, confDir, "readerPages = auto\n")
			s, _ := startAt(t, confDir, chaptersBook(t), false, width)

			view := s.GoToEntry(2)
			if got := s.BookLine(view.Position); strings.TrimSpace(got) != "Chapter 2" {
				t.Errorf("the top line is %q, want Chapter 2", got)
			}
			if s.CurrentEntry() != 2 {
				t.Errorf("CurrentEntry = %d after going to 2", s.CurrentEntry())
			}
			if _, due := s.SaveWait(); !due {
				t.Error("going to an entry leaves nothing to save")
			}
			last := s.LastFileInfo()
			// the saved place carries the mark of its text (#173) as
			// after any move
			if want := s.book.toc.entries[2].place; last.Place == nil || last.Place.Paragraph != want.Paragraph ||
				last.Place.Offset != want.Offset || last.Place.Mark == "" || last.Position != view.Position {
				t.Errorf("saved %+v at %d, want the entry's place %+v at %d", last.Place, last.Position, s.book.toc.entries[2].place, view.Position)
			}

			for _, other := range []int{60, 100, 198} {
				resized := s.ReaderResized(other, 20)
				if got := s.BookLine(resized.Position); strings.TrimSpace(got) != "Chapter 2" {
					t.Errorf("at width %d the top line is %q, want Chapter 2", other, got)
				}
			}

			before := s.GoToEntry(1)
			for _, i := range []int{-1, len(s.Contents())} {
				if v := s.GoToEntry(i); v.Position != before.Position {
					t.Errorf("GoToEntry(%d) moved to %d from %d", i, v.Position, before.Position)
				}
			}
		})
	}
}

// An entry on the last screen: its title is at the top, the last line is
// on the screen, and the book is completed, as after a key that moved there.
func TestGoToEntryAtTheEnd(t *testing.T) {
	_, confDir := newTestSession(t)
	s, _ := startAt(t, confDir, chaptersBook(t), false, 100)

	view := s.GoToEntry(3)
	if !strings.Contains(s.BookLine(view.Position), "%{title} 100%") {
		t.Errorf("the top line is %q", s.BookLine(view.Position))
	}
	if !common.LastLineShown(view.Position, view.Lines, s.shownRows()) || !s.completed() {
		t.Errorf("at %d of %d the last line is not shown, or the book not completed", view.Position, view.Lines)
	}
	if !strings.HasPrefix(view.Title, "[100%]") {
		t.Errorf("the title is %q, want 100%%", view.Title)
	}
}

// chapter in the top line: in the plain list and in a pattern, gone before
// the first entry, following the reader, a resize and a move to an entry,
// and a title that looks like the pattern shown as it is written.
func TestTopLineChapter(t *testing.T) {
	for _, tt := range []struct {
		name, setting      string
		opening, chapter1  string
		chapter2, lastPart string
	}{
		{"plain", "percent chapter", "[1%]", "Chapter 1", "Chapter 2", "%{title} 100%"},
		{"pattern", "%{title}%( / %{chapter}%)", "Chapters", "Chapters / Chapter 1", "Chapters / Chapter 2", "Chapters / %{title} 100%"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, confDir := newTestSession(t)
			writeSettings(t, confDir, "readerPages = one\nreaderTopLine = "+tt.setting+"\n")
			s, view := startAt(t, confDir, chaptersBook(t), false, 100)
			if view.Title != tt.opening {
				t.Errorf("at the opening the title is %q, want %q", view.Title, tt.opening)
			}

			if got := s.ReaderMoved(rowWith(t, s, "Chapter 1"), view.Lines); !strings.HasSuffix(got, tt.chapter1) {
				t.Errorf("at Chapter 1 the title is %q, want it to end in %q", got, tt.chapter1)
			}
			if got := s.ReaderResized(60, 20).Title; !strings.HasSuffix(got, tt.chapter1) {
				t.Errorf("after a resize the title is %q", got)
			}
			if got := s.GoToEntry(2).Title; !strings.HasSuffix(got, tt.chapter2) {
				t.Errorf("after going to Chapter 2 the title is %q", got)
			}
			if got := s.GoToEntry(3).Title; !strings.HasSuffix(got, tt.lastPart) {
				t.Errorf("at the last chapter the title is %q, want %q at its end", got, tt.lastPart)
			}
		})
	}
}

// The default line has no chapter in it: a book with a table shows what
// ReaderTopLine, the line of earlier versions, shows.
func TestTopLineDefaultHasNoChapter(t *testing.T) {
	_, confDir := newTestSession(t)
	s, view := startAt(t, confDir, chaptersBook(t), false, 100)
	row := rowWith(t, s, "Chapter 2")
	got := s.ReaderMoved(row, view.Lines)
	if want := ReaderTopLine(cf.TopLine{}, row, view.Lines, s.shownRows(), s.book.Info); got != want || strings.Contains(got, "Chapter 2") {
		t.Errorf("the default line is %q, want %q", got, want)
	}
}

// A book without a table, in each format: no entries, no current entry, a
// move to an entry moves nothing, and the chapter is empty.
func TestNoContents(t *testing.T) {
	for _, kind := range []string{"fb2-untitled-sections", "epub-untitled-sections"} {
		t.Run(kind, func(t *testing.T) {
			built := testsupport.BuildKind(t, kind)
			path := testsupport.TempFile(t, built.Name, built.Data)
			_, confDir := newTestSession(t)
			writeSettings(t, confDir, "readerTopLine = %(<%{chapter}>%)title\n")
			s, view := startAt(t, confDir, path, false, 100)
			if len(s.Contents()) != 0 || s.CurrentEntry() != -1 {
				t.Errorf("Contents = %v, CurrentEntry = %d", s.Contents(), s.CurrentEntry())
			}
			if v := s.GoToEntry(0); v.Position != view.Position {
				t.Errorf("GoToEntry(0) moved to %d", v.Position)
			}
			if strings.Contains(view.Title, "<") {
				t.Errorf("the title is %q, with a chapter", view.Title)
			}
		})
	}
}

// longTOCBook writes an FB2 book of n chapters of two paragraphs each.
func longTOCBook(tb testing.TB, n int) string {
	tb.Helper()
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<FictionBook xmlns="http://www.gribuser.ru/xml/fictionbook/2.0">
<description><title-info><book-title>Long</book-title></title-info></description><body>`)
	for i := range n {
		fmt.Fprintf(&b, "<section><title><p>Chapter %d</p></title><p>First of %d.</p><p>Second of %d.</p></section>\n", i+1, i+1, i+1)
	}
	b.WriteString("</body></FictionBook>\n")
	path := filepath.Join(tb.TempDir(), "long.fb2")
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		tb.Fatal(err)
	}
	return path
}

// The cost of a table of 5000 entries: reading the book with it, and the
// move of a key with the chapter in the top line, which finds the current
// entry each time.
func BenchmarkReadBookLongTOC(b *testing.B) {
	path := longTOCBook(b, 5000)
	for b.Loop() {
		if _, err := ReadBook(path); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkReaderMovedLongTOC(b *testing.B) {
	path := longTOCBook(b, 5000)
	book, err := ReadBook(path)
	if err != nil {
		b.Fatal(err)
	}
	// The chapter is found at every move, whatever the setting shows.
	s := NewSession(&cf.Config{})
	view, err := s.Start(book, 100, 20)
	if err != nil {
		b.Fatal(err)
	}
	row := 0
	for b.Loop() {
		row = (row + 19) % view.Lines
		s.ReaderMoved(row, view.Lines)
	}
}

// An EPUB book read by ReadBook has the table of its NCX file.
func TestContentsOfAnEPUB(t *testing.T) {
	built := testsupport.BuildKind(t, "epub-toc")
	path := testsupport.TempFile(t, built.Name, built.Data)
	_, confDir := newTestSession(t)
	s, _ := startAt(t, confDir, path, false, 100)
	if len(s.Contents()) == 0 {
		t.Fatal("no table")
	}
	view := s.GoToEntry(len(s.Contents()) - 1)
	if got := strings.TrimSpace(s.BookLine(view.Position)); got != s.Contents()[len(s.Contents())-1].Title {
		t.Errorf("the top line is %q, want the title of the entry %q", got, s.Contents()[len(s.Contents())-1].Title)
	}
}

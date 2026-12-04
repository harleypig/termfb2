//go:build terminal

package termtest

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// The table of contents in the real program (issue #166): t shows it over
// the reader, Enter goes to an entry and the place is kept, and a book
// without one says so.

// contentsSections returns two parts with chapters in them and scenes in
// the last chapter: seven entries at three depths, each chapter and scene
// longer than a page.
func contentsSections(t *testing.T) []testsupport.Section {
	text := func(first int) []string {
		var paragraphs []string
		for i := range 30 {
			paragraphs = append(paragraphs, testsupport.Paragraph(t, testsupport.Latin, first+i))
		}
		return paragraphs
	}
	return []testsupport.Section{
		{Title: "Part One", Sections: []testsupport.Section{
			{Title: "Chapter 1", Paragraphs: text(1)},
			{Title: "Chapter 2", Paragraphs: text(31)},
		}},
		{Title: "Part Two", Sections: []testsupport.Section{
			{Title: "Chapter 3", Paragraphs: text(61)[:5], Sections: []testsupport.Section{
				{Title: "Scene A", Paragraphs: text(66)},
				{Title: "Scene B", Paragraphs: text(96)},
			}},
		}},
	}
}

// contentsBook writes a book of sections in a directory, as FB2 or, with a
// table of its own, as EPUB, and returns its path.
func contentsBook(t *testing.T, dir, name string, sections []testsupport.Section) string {
	t.Helper()
	b := testsupport.Book{
		Title: "Sections", Authors: []testsupport.Author{{First: "Jane", Last: "Doe"}}, Language: "en",
		Sections: sections, TOC: true,
	}
	data := testsupport.FB2(t, b)
	if strings.HasSuffix(name, ".epub") {
		data = testsupport.EPUB(t, b)
	}
	return testsupport.WriteFile(t, filepath.Join(dir, name), data)
}

// waitTopRow waits until the first row of the text holds a text.
func waitTopRow(s *Session, text string) {
	s.t.Helper()
	s.waitFor("the top row to hold "+text, func(screen []string) bool {
		rows := textOf(screen)
		return len(rows) > 0 && strings.Contains(rows[0], text)
	})
}

// flatSections returns n chapters of 30 paragraphs each: in an EPUB a
// document each, which its own table points at. (The builder's table points
// a nested entry at the document of the entry around it, so an EPUB of
// nested sections would place them all at its start.)
func flatSections(t *testing.T, n int) []testsupport.Section {
	var sections []testsupport.Section
	for c := 1; c <= n; c++ {
		var paragraphs []string
		for i := range 30 {
			paragraphs = append(paragraphs, testsupport.Paragraph(t, testsupport.Latin, 30*c+i))
		}
		sections = append(sections, testsupport.Section{Title: fmt.Sprintf("Chapter %d", c), Paragraphs: paragraphs})
	}
	return sections
}

// In an FB2 book with nested sections and in an EPUB book with a table of
// its own: t shows the table with the entry the reader is in selected, the
// entries indented by their depth; Enter goes to the chosen one, which
// stays at the top after a resize, and is where the book opens again. The
// table opened again selects it, and Escape leaves the reader there.
func TestContentsGoesToAChapter(t *testing.T) {
	for _, c := range []struct {
		name     string
		sections []testsupport.Section
		rows     []string
		downs    int
		chosen   string
	}{
		{"nested.fb2", contentsSections(t),
			[]string{"Part One", "  Chapter 1", "  Chapter 2", "Part Two", "  Chapter 3", "    Scene A", "    Scene B"}, 4, "Chapter 3"},
		{"flat.epub", flatSections(t, 5),
			[]string{"Chapter 1", "Chapter 2", "Chapter 3", "Chapter 4", "Chapter 5"}, 2, "Chapter 3"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			path := contentsBook(t, dir, c.name, c.sections)
			s := Start(t, Options{Dir: dir}, path)
			s.WaitFor(strings.TrimSpace(c.rows[0]))

			n := len(c.rows)
			s.Press("t")
			screen := s.WaitTitle(fmt.Sprintf("[1/%d] Contents", n))
			checkFrame(t, screen, 80, 24)
			rows := insideOf(t, screen)
			for i, want := range c.rows {
				if rows[i] != want {
					t.Errorf("row %d is %q, want %q", i, rows[i], want)
				}
			}

			for range c.downs {
				s.Press("Down")
			}
			chosen := fmt.Sprintf("[%d/%d] Contents", 1+c.downs, n)
			s.WaitTitle(chosen)
			s.Press("Enter")
			waitTopRow(s, c.chosen)

			s.Resize(120, 30)
			waitTopRow(s, c.chosen)
			s.Press("t")
			s.WaitTitle(chosen)
			s.Press("Escape")
			waitTopRow(s, c.chosen)

			if code := s.Quit(); code != 0 {
				t.Fatalf("exit code = %d", code)
			}
			again := Start(t, Options{Dir: dir, ConfDir: s.ConfDir})
			waitTopRow(again, c.chosen)
			again.Quit()
		})
	}
}

// A book without a table, in either format, opens nothing on t: the bottom
// line says so until the next key, and the reader stays where it was.
func TestContentsOfABookWithoutATable(t *testing.T) {
	for _, name := range []string{"plain.fb2", "plain.epub"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			var paragraphs []string
			for i := 1; i <= 40; i++ {
				paragraphs = append(paragraphs, testsupport.Paragraph(t, testsupport.Latin, i))
			}
			b := testsupport.Book{
				Title: "Plain", Authors: []testsupport.Author{{First: "Jane", Last: "Doe"}}, Language: "en",
				Sections: []testsupport.Section{{Paragraphs: paragraphs}},
			}
			data := testsupport.FB2(t, b)
			if strings.HasSuffix(name, ".epub") {
				data = testsupport.EPUB(t, b)
			}
			s := Start(t, Options{Dir: dir}, testsupport.WriteFile(t, filepath.Join(dir, name), data))
			s.WaitFor("1. The lamp")

			s.Press("Down", "t")
			screen := s.WaitFor("this book has no table of contents")
			if !strings.Contains(textOf(screen)[0], "2. The lamp") || strings.Contains(titleOf(screen), "Contents") {
				t.Errorf("the reader moved or a table opened:\n%s", strings.Join(screen, "\n"))
			}
			s.Press("Down")
			s.WaitGone("this book has no table of contents")
			waitTopRow(s, "3. The lamp")
			s.Quit()
		})
	}
}

// The mouse in the table: the wheel moves the selection, a click on an
// entry goes to it. The keys of the reader that are not the table's do
// nothing there: q does not quit, c copies nothing (the bottom line does
// not say so), F2 opens no library.
func TestContentsMouseAndOtherKeys(t *testing.T) {
	dir := t.TempDir()
	path := contentsBook(t, dir, "nested.fb2", contentsSections(t))
	s := Start(t, Options{Dir: dir}, path)
	s.WaitFor("Part One")

	s.Press("t")
	s.WaitTitle("[1/7] Contents")
	s.Press("q", "c", "F2", "j", "G")
	s.Press("Down")
	screen := s.WaitTitle("[2/7] Contents")
	if !s.Running() || strings.Contains(strings.Join(screen, "\n"), "clipboard") {
		t.Fatalf("a key of the reader acted in the table:\n%s", strings.Join(screen, "\n"))
	}

	readerMouse(s, 65, 20, 10)
	s.WaitTitle(fmt.Sprintf("[%d/7] Contents", 2+3))
	readerMouse(s, 64, 20, 10)
	s.WaitTitle("[2/7] Contents")

	// Scene A is the sixth entry: in the seventh row of the terminal
	readerMouse(s, 0, 20, 7)
	waitTopRow(s, "Scene A")
	s.Quit()
}

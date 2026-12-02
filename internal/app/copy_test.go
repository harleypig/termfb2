package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The text the copy key of the reader copies (issue #147).

// copyParagraph is a paragraph that takes several rows at the widths of
// these tests.
const copyParagraph = "The quick brown fox jumps over the lazy dog, and then it runs far away into the woods where nobody can see it."

// copyBook writes a book with a title, a long paragraph, a short one and a
// second section, and returns the name of its file.
func copyBook(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "copy.fb2")
	content := `<?xml version="1.0" encoding="UTF-8"?>
<FictionBook xmlns="http://www.gribuser.ru/xml/fictionbook/2.0">
<description><title-info><author><last-name>Doe</last-name></author><book-title>Copy</book-title></title-info></description>
<body><section><title><p>Chapter One</p></title>
<p>` + copyParagraph + `</p>
<p>Short.</p>
</section><section><p>Second section.</p></section></body></FictionBook>
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// copySession shows the book of copyBook in a reader width characters wide.
func copySession(t *testing.T, width int, justify bool) *Session {
	t.Helper()
	_, confDir := newTestSession(t)
	s := sessionIn(t, confDir, false)
	s.conf.Justify = justify
	book, err := ReadBook(s.ChooseBook(copyBook(t)))
	if err != nil {
		t.Fatalf("ReadBook: %v", err)
	}
	if _, err := s.Start(book, width, 20); err != nil {
		t.Fatalf("Start: %v", err)
	}
	return s
}

// The whole book on the screen: each line of the book is one line of the
// text, as the book has it - the rows of the paragraph joined with one
// space, without the indent, the centring or the spaces of justification.
func TestScreenTextJoinsTheRowsOfALine(t *testing.T) {
	for _, justify := range []bool{false, true} {
		s := copySession(t, 30, justify)
		if rows := s.rowsOfLine(s.lines[1].Line); rows < 3 {
			t.Fatalf("the paragraph takes %d rows at width 30, want several", rows)
		}

		got := s.ScreenText(0, len(s.lines)+10)
		want := "Chapter One\n" + copyParagraph + "\nShort.\n\nSecond section."
		if got != want {
			t.Errorf("justify %v: ScreenText = %q, want %q", justify, got, want)
		}
	}
}

// A line of the book that the screen shows in part is copied in part: from
// the row at the top, and up to the last row on the screen.
func TestScreenTextCopiesOnlyWhatIsOnTheScreen(t *testing.T) {
	s := copySession(t, 30, true)
	first := 2 // the second row of the paragraph, after the title
	if para := s.lines[1].Line; s.lines[first].Line != para || s.lines[first+1].Line != para || s.lines[first+2].Line != para {
		t.Fatalf("rows %d and %d are not of the paragraph: %+v", first, first+1, s.lines[:first+3])
	}

	got := s.ScreenText(first, 2)
	runes := []rune(copyParagraph)
	want := strings.TrimSpace(string(runes[s.lines[first].Offset:s.lines[first+2].Offset]))
	if got != want {
		t.Errorf("ScreenText(%d, 2) = %q, want %q", first, got, want)
	}
	if strings.Contains(got, "  ") {
		t.Errorf("ScreenText(%d, 2) = %q holds the spaces of justification", first, got)
	}
}

// rowsOfLine returns how many rows the line of the book takes.
func (s *Session) rowsOfLine(line int) int {
	n := 0
	for _, row := range s.lines {
		if row.Line == line {
			n++
		}
	}
	return n
}

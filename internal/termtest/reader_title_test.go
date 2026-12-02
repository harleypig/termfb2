//go:build terminal

package termtest

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

// The title line of the reading view (issue #58): percent read, the line at
// the top out of all lines, the author and the title of the book.

// Every move changes the title line, and the title line always names the
// line that is at the top of the reader. The book is walked from its first
// line to its last and back, one line at a time.
func TestReaderTitleFollowsEveryLine(t *testing.T) {
	// 82 columns: english.fb2 has 32 lines at this width.
	r := openReader(t, "english.fb2", readerOptions{Cols: 82, Rows: 24})
	total := len(r.Lines)
	if total != 32 {
		t.Fatalf("the book has %d lines, want 32", total)
	}

	// The numbers are worked out here, not taken from the program: the
	// percentage is the share of the lines up to the top one, rounded down.
	want := func(line int) string {
		return fmt.Sprintf("[%d%%] [%d/%d] J.Doe - The Golden Sample", (line+1)*100/total, line+1, total)
	}
	check := func(line int) {
		t.Helper()
		// WaitAt: the title is the one for this line and the first row of
		// the text is this line of the book.
		r.WaitAt(line)
		if got := r.Title(); got != want(line) {
			t.Errorf("at line %d the title is %q, want %q", line+1, got, want(line))
		}
	}

	check(0)
	for line := 1; line < total; line++ {
		r.Press("Down")
		check(line)
	}
	for line := total - 2; line >= 0; line-- {
		r.Press("Up")
		check(line)
	}

	// A few of them in plain text, as a reader sees them.
	for line, title := range map[int]string{
		0:  "[3%] [1/32] J.Doe - The Golden Sample",
		1:  "[6%] [2/32] J.Doe - The Golden Sample",
		16: "[53%] [17/32] J.Doe - The Golden Sample",
		30: "[96%] [31/32] J.Doe - The Golden Sample",
		31: "[100%] [32/32] J.Doe - The Golden Sample",
	} {
		if want(line) != title {
			t.Errorf("the test expects %q for line %d, want %q", want(line), line+1, title)
		}
	}
}

// The first line is [1/total]; only the last line is [100%].
func TestReaderTitleAtTheFirstAndTheLastLine(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{})
	if len(r.Lines) != longSampleLines {
		t.Fatalf("the book has %d lines, want %d", len(r.Lines), longSampleLines)
	}
	const book = " J.Doe - The Long Sample"
	last := longSampleLines - 1

	first := position(0, longSampleLines)
	if !strings.HasPrefix(first, "[0%] [1/") {
		t.Fatalf("the first line is %q, want it at 0%%", first)
	}
	r.WaitTitle(first + book)

	r.Press("End", "PageDown")
	end := position(last, longSampleLines)
	if !strings.HasPrefix(end, "[100%] ") {
		t.Fatalf("the last line is %q, want it at 100%%", end)
	}
	r.WaitTitle(end + book)
	r.WaitAt(r.Last())

	// one line before the end is not the end
	r.Press("Up")
	before := position(last-1, longSampleLines)
	if !strings.HasPrefix(before, "[99%] ") {
		t.Fatalf("the line before the last is %q, want it at 99%%", before)
	}
	r.WaitTitle(before + book)

	r.Press("Home")
	r.WaitTitle(first + book)
	r.WaitAt(0)
}

// The title after a page key is the one of the new first line, too.
func TestReaderTitleAfterPageKeys(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{})
	if len(r.Lines) != longSampleLines {
		t.Fatalf("the book has %d lines, want %d", len(r.Lines), longSampleLines)
	}

	r.Press("PageDown")
	r.WaitTitle(position(21, longSampleLines))
	r.WaitAt(21)
	r.Press("Space")
	r.WaitTitle(position(42, longSampleLines))
	r.WaitAt(42)
	r.Press("PageUp")
	r.WaitTitle(position(21, longSampleLines))
	r.WaitAt(21)
}

func TestReaderTitleNamesTheAuthorAndTheBook(t *testing.T) {
	tests := []struct {
		name, book, title string
	}{
		{"initial of the first name, last name and title", "english.fb2",
			"J.Doe - The Golden Sample"},
		{"last name only for an author without a first name", "reader-lastname.fb2",
			"Voltaire - A Book By One Name"},
		{"non-ASCII names are intact", "reader-cyrillic.fb2",
			"Л.Толстой - Война и мир"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			s := Start(t, Options{Dir: dir}, Book(t, dir, tt.book))
			s.WaitTitle(tt.title)

			// Nothing but the position is in front of it and nothing
			// after it.
			title := s.Title()
			position, rest, found := strings.Cut(title, "] [1/")
			if !found || !strings.HasPrefix(position, "[") {
				t.Fatalf("title = %q, want [percent] [1/total] author - title", title)
			}
			if _, name, _ := strings.Cut(rest, "] "); name != tt.title {
				t.Errorf("title = %q, want it to end with exactly %q", title, tt.title)
			}

			// The frame is whole: the title bar is as wide as the terminal.
			if width := utf8.RuneCountInString(s.Screen()[0]); width != 80 {
				t.Errorf("the title bar is %d characters wide, want 80:\n%s", width, s.Screen()[0])
			}
		})
	}
}

// A title that does not fit is cut and ends with three dots; the frame
// stays whole.
func TestReaderLongTitleDoesNotBreakTheFrame(t *testing.T) {
	const fullTitle = "A Title That Goes On And On A Title That Goes On And On"

	for _, size := range []struct{ cols, rows int }{{80, 24}, {60, 20}, {40, 17}} {
		t.Run(fmt.Sprintf("%dx%d", size.cols, size.rows), func(t *testing.T) {
			dir := t.TempDir()
			s := Start(t, Options{Dir: dir, Cols: size.cols, Rows: size.rows}, Book(t, dir, "reader-longtitle.fb2"))
			s.WaitFor("[1/")
			screen := s.WaitFor("The only paragraph")

			if len(screen) != size.rows {
				t.Fatalf("the screen has %d rows, want %d:\n%s", len(screen), size.rows, strings.Join(screen, "\n"))
			}
			top := screen[0]
			if utf8.RuneCountInString(top) != size.cols {
				t.Errorf("the title bar is %d characters wide, want %d", utf8.RuneCountInString(top), size.cols)
			}
			// the title starts with the percentage: "[50%] [1/2] J.Doe - ..."
			if !strings.HasPrefix(top, "╔[") || strings.HasPrefix(top, "╔[_") || !strings.Contains(top, "%] [1/") || !strings.Contains(top, "] J.Doe - A Title") {
				t.Errorf("the title bar does not start with the corner and the title: %q", top)
			}
			if !strings.HasSuffix(top, "...╗") {
				t.Errorf("the title bar does not end with three dots and the corner: %q", top)
			}
			// the 181 characters of the title cannot be there
			if strings.Contains(strings.Join(screen, "\n"), "And Then Stops") {
				t.Errorf("the end of the long title is on the screen:\n%s", strings.Join(screen, "\n"))
			}
			if size.cols < 80 && strings.Contains(top, fullTitle) {
				t.Errorf("more of the title than fits is in the title bar: %q", top)
			}

			// Every row below is a row of the frame, of the full width.
			for i, row := range screen[1 : len(screen)-1] {
				if utf8.RuneCountInString(row) != size.cols || !strings.HasPrefix(row, "║") || !strings.HasSuffix(row, "║") {
					t.Errorf("row %d is not a whole row of the frame: %q", i+2, row)
				}
			}
			// the bottom line has the keys of the help (#112)
			if bottom := screen[len(screen)-1]; utf8.RuneCountInString(bottom) != size.cols || !bottomBorder(bottom) {
				t.Errorf("the bottom of the frame is %q, want the bottom border", bottom)
			}

			if code := s.Quit(); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
		})
	}
}

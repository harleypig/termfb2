//go:build terminal

package termtest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// Text outside ASCII: Russian in UTF-8 and in windows-1251, East Asian wide
// characters, combining marks and emoji.
//
// How it is: text whose characters take one cell each (Russian) is right.
// Characters that take two cells, marks that are drawn over the character
// before them and emoji are drawn whole and in their place, and the frame
// stays whole. The formatter counts cells (issue #49), so a line of wide
// characters is no wider than the window.
//
// (Issue #72 is what these tests found with the UI library the program was
// first written with: after a kana, a fullwidth letter or an emoji the next
// character was lost, a combining mark got a cell of its own, parts of such
// lines stayed on the screen when the text was scrolled, and a line that was
// too wide pushed the border off the screen. Of that only the last is left,
// as the cut line.)

const russianBook = "platform-russian.fb2"

// The paragraphs of the Russian book.
const (
	russianParagraph1 = "Все счастливые семьи похожи друг на друга, каждая несчастливая семья несчастлива по-своему. Этот абзац достаточно длинный, чтобы его пришлось переносить при любой разумной ширине терминала."
	russianParagraph2 = "Второй абзац с выделенным и полужирным словом."
)

func TestRussianBook(t *testing.T) {
	for _, size := range []struct{ cols, rows int }{{80, 24}, {42, 24}} {
		dir := t.TempDir()
		book := Book(t, dir, russianBook)
		opts := Options{Dir: dir, Cols: size.cols, Rows: size.rows}
		s := Start(t, opts, book)

		// The title line: the author and the title. At 42 columns its 40
		// characters fill the title bar from corner to corner (a title
		// that does not fit: TestRussianTitleIsShortened). The frame is
		// whole: no line is shifted by a letter that was counted as two.
		_, lines := readerFormat(t, book, size.cols-2, false)
		title := positionIn(0, len(lines), size.rows-2) + " Л.Толстой - Образец текста"
		if size.cols == 42 {
			if want := "╔" + title + "╗"; s.waitFrame(title, size.cols, size.rows)[0] != want {
				t.Errorf("42 columns: the title bar is not %q", want)
			}
		}
		screen := s.waitFrame(title, size.cols, size.rows)
		if got := titleOf(screen); got != title {
			t.Errorf("%d columns: title = %q, want %q", size.cols, got, title)
		}

		// The letters are intact: the text on the screen is the text of the
		// book, whatever way it is wrapped.
		text := textOf(screen)
		want := "Образец текста Глава первая Короткий эпиграф. Автор эпиграфа " +
			russianParagraph1 + " " + russianParagraph2 + " Коротко. " + endMarker
		if got := words(text); got != want {
			t.Errorf("%d columns: the text on the screen is\n%s\nwant\n%s", size.cols, got, want)
		}
		// The titles are centred by characters, not by bytes.
		inner := size.cols - 2
		if want := strings.Repeat(" ", (inner-len("Образец текста")/2)/2) + "Образец текста"; text[0] != want {
			t.Errorf("%d columns: the title of the book is not centred: %q", size.cols, text[0])
		}
		if want := strings.Repeat(" ", (inner-len("Глава первая")/2)/2) + "Глава первая"; text[2] != want {
			t.Errorf("%d columns: the title of the chapter is not centred: %q", size.cols, text[2])
		}

		if code := s.Quit(); code != 0 {
			t.Errorf("exit code = %d, want 0", code)
		}

		// The library shows the author and the title.
		opts.ConfDir = s.ConfDir
		s = Start(t, opts, book)
		s.WaitTitle("[1/")
		s.Press("F2")
		screen = s.waitFrame("Book list []", size.cols, size.rows)
		if !strings.HasPrefix(screen[3], "║1│Толстой, Лев    │Образец текста") {
			t.Errorf("%d columns: the row of the book in the library is %q", size.cols, screen[3])
		}
		s.Press("Escape")
		s.waitFrame(title, size.cols, size.rows)
		if code := s.Quit(); code != 0 {
			t.Errorf("exit code = %d, want 0", code)
		}
	}
}

// A Russian title that does not fit into the title bar is shortened by
// characters, not by bytes: it ends with three dots at the corner, and the
// frame is whole.
func TestRussianTitleIsShortened(t *testing.T) {
	const cols, rows = 30, 24
	dir := t.TempDir()
	book := Book(t, dir, russianBook)

	// the title as the program makes it for the text at this width
	info, lines := readerFormat(t, book, cols-2, false)
	full := []rune(testsupport.ReaderTitle(0, len(lines), rows-2, info.FirstName, info.LastName, info.Title))
	if len(full) <= cols-2 || !strings.HasSuffix(string(full), "Л.Толстой - Образец текста") {
		t.Fatalf("the title %q is not a Russian title longer than %d characters", string(full), cols-2)
	}
	title := string(full[:cols-2-len("...")]) + "..."

	s := Start(t, Options{Dir: dir, Cols: cols, Rows: rows}, book)
	screen := s.waitFrame(title, cols, rows)
	if want := "╔" + title + "╗"; screen[0] != want {
		t.Errorf("the title bar is %q, want %q", screen[0], want)
	}
	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
}

// The placement of Russian text, whose letters take two bytes each and one
// cell. When the formatter measured widths in bytes (issue #49), at 80
// columns the epigraph started 15 columns too far left and the second
// paragraph, which fits into a line, lost its indent; at 40 columns the
// epigraph started at column 6 instead of 21.
func TestRussianTextPlacement(t *testing.T) {
	for _, cols := range []int{80, 40} {
		dir := t.TempDir()
		s := Start(t, Options{Dir: dir, Cols: cols, Rows: 24}, Book(t, dir, russianBook))
		text := textOf(s.waitFrame("[1/", cols, 24))
		inner := cols - 2

		// An epigraph is shifted right so that its longest line ends at the
		// right edge, and the name of its author starts under it.
		const epigraph, author = "Короткий эпиграф.", "Автор эпиграфа"
		indent := strings.Repeat(" ", inner-len([]rune(epigraph)))
		if text[3] != indent+epigraph {
			t.Errorf("%d columns: the epigraph is %q, want it to end at the right edge", cols, text[3])
		}
		if text[4] != indent+author {
			t.Errorf("%d columns: the author of the epigraph is %q, want it under the epigraph", cols, text[4])
		}

		// A paragraph starts with an indent of two spaces, also one that
		// fits into a single line.
		found := false
		for _, line := range text {
			if strings.Contains(line, "Второй абзац") {
				found = true
				if !strings.HasPrefix(line, "  Второй абзац") {
					t.Errorf("%d columns: the second paragraph has no indent: %q", cols, line)
				}
			}
		}
		if !found {
			t.Errorf("%d columns: the second paragraph is not on the screen:\n%s", cols, strings.Join(text, "\n"))
		}

		if code := s.Quit(); code != 0 {
			t.Errorf("exit code = %d, want 0", code)
		}
	}
}

// A book in windows-1251 looks exactly like the same book in UTF-8.
func TestWindows1251Book(t *testing.T) {
	dir := t.TempDir()
	utf8Book := Book(t, dir, russianBook)
	data, err := os.ReadFile(utf8Book)
	if err != nil {
		t.Fatal(err)
	}
	encoded := windows1251(t, data)
	if strings.Contains(string(encoded), "Толстой") {
		t.Fatal("the book is still UTF-8")
	}
	cp1251Book := filepath.Join(dir, "platform-russian-1251.fb2")
	if err := os.WriteFile(cp1251Book, encoded, 0o644); err != nil {
		t.Fatal(err)
	}

	reference := Start(t, Options{Dir: dir, ConfDir: filepath.Join(dir, "conf-utf8")}, utf8Book)
	want := reference.waitFrame("Л.Толстой - Образец текста", 80, 24)

	s := Start(t, Options{Dir: dir}, cp1251Book)
	got := s.waitFrame("[1/", 80, 24)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the screen of the windows-1251 book is\n%s\nwant that of the UTF-8 book:\n%s",
			strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stderr := s.Stderr(); stderr != "" {
		t.Errorf("standard error is not empty:\n%s", stderr)
	}

	// The library has the names as text, not as bytes of another encoding.
	s = Start(t, Options{Dir: dir, ConfDir: s.ConfDir}, cp1251Book)
	s.WaitTitle("Л.Толстой")
	s.Press("F2")
	screen := s.waitFrame("Book list []", 80, 24)
	if !strings.HasPrefix(screen[3], "║1│Толстой, Лев    │Образец текста") {
		t.Errorf("the row of the book in the library is %q", screen[3])
	}
}

// wideTexts are lines of text with characters that are not one cell wide.
var wideTexts = []struct {
	name string
	// paragraph is a paragraph of the book; in the window it must be that
	// text after the indent of a paragraph, every character whole and in
	// its place.
	paragraph string
}{
	{"chinese", "中文 abc 汉字."},
	{"japanese", "日本語 かな カナ."},
	{"fullwidth", "中文，中文。 Ａ end."},
	// e + combining acute accent, i + combining diaeresis, o + combining
	// circumflex: a mark belongs to the cell of its letter
	{"combining marks", "Cafe\u0301 nai\u0308ve o\u0302 end."},
	{"emoji", "Smile \U0001F600 rocket \U0001F680 end."},
}

// combiningMarks is the name of the one of wideTexts that the Windows
// console cannot show (windowsCombiningMarks).
const combiningMarks = "combining marks"

func wideBook(t *testing.T, dir string, paragraphs ...string) string {
	t.Helper()
	return writeBook(t, dir, "platform-wide.fb2", bookSource{
		First: "Jane", Last: "Doe", Title: "Wide", Heading: "Wide",
		// plain lines around the text: marks to see what moved
		Paragraphs: append(append([]string{"First plain line."}, paragraphs...), "Last plain line."),
	})
}

// Short lines with wide characters, combining marks and emoji do not break
// the frame: every line of the screen is as wide as the terminal and ends
// with the border.
func TestWideCharactersKeepTheFrame(t *testing.T) {
	for _, text := range wideTexts {
		t.Run(text.name, func(t *testing.T) {
			if text.name == combiningMarks {
				skipOnWindows(t, windowsCombiningMarks)
			}
			dir := t.TempDir()
			s := Start(t, Options{Dir: dir}, wideBook(t, dir, text.paragraph))
			screen := s.waitFrame("[1/", 80, 24)
			if got := titleOf(screen); got != positionIn(0, 5, goldenRows)+" J.Doe - Wide" {
				t.Errorf("title = %q", got)
			}
			if lines := textOf(screen); lines[2] != "  First plain line." || lines[4] != "  Last plain line." {
				t.Errorf("the plain lines around the text are not in their place:\n%s", strings.Join(screen, "\n"))
			}
			if code := s.Quit(); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
		})
	}
}

// The characters themselves are all on the screen, each in its place.
//
// (Issue #72: with the UI library the program was first written with that
// was so for Chinese only. The character after a kana, a fullwidth letter or
// an emoji was lost, because that library took such a character for one
// cell, and a combining mark got a cell of its own.)
func TestWideCharactersAreComplete(t *testing.T) {
	for _, text := range wideTexts {
		t.Run(text.name, func(t *testing.T) {
			if text.name == combiningMarks {
				skipOnWindows(t, windowsCombiningMarks)
			}

			dir := t.TempDir()
			s := Start(t, Options{Dir: dir}, wideBook(t, dir, text.paragraph))
			screen := s.waitFrame("[1/", 80, 24)
			if got, want := textOf(screen)[3], "  "+text.paragraph; got != want {
				t.Errorf("the line is %q, want %q", got, want)
			}
			if code := s.Quit(); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
		})
	}
}

// A paragraph of Chinese has no spaces; it is cut where a row is full,
// counting two cells for each character, so every character is on the
// screen and the frame stays whole. (It used to be wrapped by the number of
// its characters, issue #49, so its rows were twice as wide as the window
// and their ends were cut off at the frame. Issue #72: the border at the
// right used to be pushed off the screen as well.)
func TestWideCharactersLongParagraph(t *testing.T) {

	const paragraph = "这是一个很长的中文段落，没有任何空格，所以它必须在某个地方换行，否则它会超出窗口的右边框并且破坏整个界面的布局。"
	for _, cols := range []int{80, 40} {
		dir := t.TempDir()
		s := Start(t, Options{Dir: dir, Cols: cols, Rows: 24}, wideBook(t, dir, paragraph))
		s.WaitTitle("[1/")
		screen := s.Screen()
		checkFrame(t, screen, cols, 24)

		// Every character of the paragraph is on the screen, in order.
		got := strings.ReplaceAll(words(textOf(screen)), " ", "")
		if !strings.Contains(got, paragraph) {
			t.Errorf("%d columns: the paragraph is not whole on the screen:\n%s", cols, strings.Join(screen, "\n"))
		}
		if code := s.Quit(); code != 0 {
			t.Errorf("exit code = %d, want 0", code)
		}
	}
}

// Scrolling moves every line up by one and leaves nothing of the old lines
// behind. (Issue #72: with the UI library the program was first written
// with, parts of a line with wide characters stayed where they were.)
func TestWideCharactersScrolling(t *testing.T) {
	// one of the lines has combining marks, and lines with wide characters
	// are drawn over each other (windowsWideOverwritten)
	skipOnWindows(t, windowsCombiningMarks)

	// The texts three times over, so that the book is longer than the
	// window with its end mark: a book that fits does not scroll (#227).
	dir := t.TempDir()
	paragraphs := make([]string, 0, 3*len(wideTexts))
	for range 3 {
		for _, text := range wideTexts {
			paragraphs = append(paragraphs, text.paragraph)
		}
	}
	s := Start(t, Options{Dir: dir}, wideBook(t, dir, paragraphs...))
	// the heading, an empty line, the first plain line, the paragraphs, and
	// the last plain line
	last := len(paragraphs) + 3
	before := textOf(s.waitFrame(fmt.Sprintf("[1/%d]", last+1), 80, 24))

	s.Press("Down")
	after := textOf(s.waitFrame(fmt.Sprintf("[2/%d]", last+1), 80, 24))
	// every row of the window is the one that was below it, the empty rows
	// past the end of the book included
	for i := 0; i < len(after)-1; i++ {
		if after[i] != before[i+1] {
			t.Errorf("after one line down, line %d is %q, want the line that was below it: %q", i, after[i], before[i+1])
		}
	}
	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
}

// Wide characters in the names of the author and the book: the title line
// and the library show them and the frame stays whole.
func TestWideCharactersInTheTitle(t *testing.T) {
	skipOnWindows(t, windowsWideOverwritten)
	dir := t.TempDir()
	book := writeBook(t, dir, "platform-wide-title.fb2", bookSource{
		First: "伟", Last: "张", Title: "宽字符", Heading: "Plain heading",
		Paragraphs: []string{"A plain paragraph."},
	})
	s := Start(t, Options{Dir: dir}, book)
	screen := s.waitFrame("[1/", 80, 24)
	if got, want := titleOf(screen), positionIn(0, 3, goldenRows)+" 伟.张 - 宽字符"; got != want {
		t.Errorf("title = %q, want %q", got, want)
	}
	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}

	s = Start(t, Options{Dir: dir, ConfDir: s.ConfDir}, book)
	s.WaitTitle("[1/")
	s.Press("F2")
	s.WaitTitle("Book list []")
	screen = s.WaitFor("宽字符")
	if !strings.HasPrefix(screen[3], "║1│张, 伟") {
		t.Errorf("the row of the book in the library is %q", screen[3])
	}
	checkFrame(t, screen, 80, 24)
}

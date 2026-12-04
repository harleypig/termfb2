package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/harleypig/termreader/internal/app"
	cf "github.com/harleypig/termreader/internal/config"
	"github.com/harleypig/termreader/internal/testsupport"
)

// A book that was read in part says so where its text ends (issue #117): one
// empty row below its last line, the notice between "***" marks, wrapped to
// the width of the text, and the marker of the end below it.

const cutNotice = "The book is damaged and its text ends here: XML syntax error on line 7: unexpected EOF"

func TestReaderShowsTheNoticeOfADamagedBook(t *testing.T) {
	tests := []struct {
		name       string
		cols, rows int
		notice     []string
	}{
		{"wide", 80, 24, []string{
			"*** The book is damaged and its text ends here: XML syntax error on line 7:",
			"unexpected EOF ***",
		}},
		{"narrowest", app.MinTerminalWidth, app.MinTerminalHeight, []string{
			"*** The book is damaged",
			"and its text ends here:",
			"XML syntax error on line",
			"7: unexpected EOF ***",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := openBook(t, bookOptions{cols: tt.cols, rows: tt.rows, cut: true, paragraphs: []string{"One.", "Two."}})
			// the book fits with its notice and its marker: Page Down
			// leaves it at its first line (issue #227)
			s.press("PageDown")

			if got, want := s.title(), shortTitle(testsupport.ReaderTitle(0, len(s.lines), s.display.shownRows(), s.info.FirstName, s.info.LastName, s.info.Title), tt.cols-2); got != want {
				t.Errorf("title = %q, want %q: the notice is no line of the book", got, want)
			}

			var want []string
			for _, line := range s.lines {
				want = append(want, strings.TrimRight(line, " "))
			}
			want = append(want, "")
			want = append(want, tt.notice...)
			want = append(want, make([]string, endMarkerGap)...)
			want[len(want)-1] = strings.Repeat(" ", (tt.cols-2-len(endMarker))/2) + endMarker
			rows := s.text()
			if strings.Join(rows[:len(want)], "\n") != strings.Join(want, "\n") {
				t.Errorf("at the end the text is\n%s\nwant\n%s", strings.Join(rows, "\n"), strings.Join(want, "\n"))
			}
			for _, row := range rows {
				if w := ansi.StringWidth(row); w > tt.cols-2 {
					t.Errorf("the row %q is %d cells, wider than the text", row, w)
				}
			}
		})
	}
}

// The notice follows the width of the terminal, and the book keeps its
// lines (issue #13): the place in it stays.
func TestReaderNoticeFollowsTheWidth(t *testing.T) {
	s := openBook(t, bookOptions{cut: true, paragraphs: []string{"One.", "Two."}})
	s.press("PageDown")
	s.resize(40, 24)

	// the book fits: Page Down left it at its first line (issue #227)
	rows := s.text()
	if got := strings.Join(rows[3:6], " "); got != "*** "+cutNotice+" ***" {
		t.Errorf("the notice at 40 columns is %q", got)
	}
	if strings.TrimSpace(rows[0]) != "One." || s.session.LastFileInfo().Length != len(s.lines) {
		t.Errorf("after the resize the reader is at %q, %+v", rows[0], s.session.LastFileInfo())
	}
}

// End shows the last page of a damaged book with the notice on it: the
// marker of the end is below the notice, readerEndSpace (10%, two rows of
// 22) above the bottom (issue #227).
func TestReaderEndShowsTheNotice(t *testing.T) {
	paragraphs := make([]string, 40)
	for i := range paragraphs {
		paragraphs[i] = fmt.Sprintf("Paragraph %d.", i+1)
	}
	s := openBook(t, bookOptions{cut: true, paragraphs: paragraphs})
	s.press("End")

	rows := s.text()
	if marker := len(rows) - 1 - spaceRows(len(rows), 10); strings.TrimSpace(rows[marker]) != endMarker {
		t.Errorf("row %d after End is %q, want the marker of the end:\n%s", marker, rows[marker], strings.Join(rows, "\n"))
	}
	if !strings.Contains(strings.Join(rows, "\n"), noticeMark+" The book is damaged") {
		t.Errorf("End does not show the notice:\n%s", strings.Join(rows, "\n"))
	}
}

// A book that was read to its end has no notice.
func TestReaderWholeBookHasNoNotice(t *testing.T) {
	s := openBook(t, bookOptions{paragraphs: []string{"One.", "Two."}})
	s.press("PageDown")
	if strings.Contains(strings.Join(s.text(), "\n"), noticeMark) {
		t.Errorf("a whole book shows a notice:\n%s", strings.Join(s.text(), "\n"))
	}
	// the book fits: Page Down leaves it at its first line (issue #227)
	s.wantAt(0)
}

// The terminal's answer at the start (Mode 2027) changes how the notice is
// counted, and with its rows the last position, while the reader is held
// there with its place further on (#160): saved at readerEndSpace = 50 and
// opened at 0. The book is an EPUB whose second document is missing, and
// its notice names that document: a name of family emoji is fewer cells
// counted as one character each, so the notice gets shorter; a name of
// hearts with their emoji sign more, so it gets longer. Either way the
// reader goes to the new last position, and the place it was opened at is
// what is saved, not the line it was held at.
//
// Goes red if the answer only holds the reader again (heldAgain) without a
// new view from the session: with the longer notice the reader stays at the
// old held line, and the save writes that line instead of the place.
func TestReaderStartAnswerKeepsTheHeldPlace(t *testing.T) {
	family := string([]rune{0x1F468, 0x200D, 0x1F469, 0x200D, 0x1F467})
	heart := string([]rune{0x2764, 0xFE0F})
	for _, tt := range []struct{ name, unit string }{{"shorter", family}, {"longer", heart}} {
		t.Run(tt.name, func(t *testing.T) {
			start := damagedBookStarter(t, strings.Repeat(tt.unit, 60)+".xhtml", 80, 24)
			s := start("useDb = 1\nreaderEndSpace = 50\n")
			if !strings.Contains(s.display.book.notice, tt.unit) {
				t.Fatalf("the notice does not name the missing document: %q", s.display.book.notice)
			}
			s.press("End")
			// Finish tells that the book is damaged; the place is saved
			_ = s.session.Finish()
			again := start("useDb = 1\nreaderEndSpace = 0\n")
			placed := again.session.LastFileInfo().Place.Paragraph
			if again.display.book.top >= again.display.book.lines-1 || again.display.book.top != again.display.lastPageTop() {
				t.Fatalf("the reader is at line %d, not held at the last position %d", again.display.book.top, again.display.lastPageTop())
			}
			rows := len(again.display.noticeRows())

			again.send(tea.ModeReportMsg{Mode: ansi.ModeUnicodeCore, Value: ansi.ModeSet})
			if len(again.display.noticeRows()) == rows {
				t.Fatalf("the notice has %d rows both ways; the test needs another count", rows)
			}
			if top, last := again.display.book.top, again.display.lastPageTop(); top != last {
				t.Errorf("after the answer the reader is at line %d, want the new last position %d", top, last)
			}
			if got := again.session.LastFileInfo().Place.Paragraph; got != placed {
				t.Errorf("after the answer the place saved is paragraph %d, want %d where the book was opened", got, placed)
			}
		})
	}
}

// A damaged book whose notice is longer than the screen (#160): at 27x17 a
// notice naming a missing document of 60 family emoji takes more rows than
// the reader shows. End and Page Down stop with the book's last line at the
// top, never past it, and the book reopens there, read to the end.
//
// Goes red if the last position is left past the last line: the screen
// shows no line of the book, the title counts past the total, and the
// book reopens at its beginning.
func TestEndOfDamagedBookWithANoticeLongerThanTheScreen(t *testing.T) {
	family := string([]rune{0x1F468, 0x200D, 0x1F469, 0x200D, 0x1F467})
	for _, key := range []string{"End", "PageDown"} {
		t.Run(key, func(t *testing.T) {
			start := damagedBookStarter(t, strings.Repeat(family, 60)+".xhtml", 27, 17)
			s := start("useDb = 1\n")
			if notice := len(s.display.noticeRows()); notice+endMarkerGap+1 <= s.display.shownRows() {
				t.Fatalf("the notice has %d rows of %d shown; the test needs it longer than the screen", notice, s.display.shownRows())
			}
			for range s.display.book.lines {
				s.press(key)
			}
			lines := s.display.book.lines
			if top := s.display.book.top; top != lines-1 {
				t.Errorf("after %s the top line is %d, want the last line, %d", key, top, lines-1)
			}
			total := fmt.Sprint(lines)
			if title := s.title(); !strings.Contains(title, "[100%] ["+total+"/"+total+"]") {
				t.Errorf("after %s the title is %q, want [100%%] [%s/%s]", key, title, total, total)
			}
			_ = s.session.Finish()

			again := start("useDb = 1\n")
			if top := again.display.book.top; top != lines-1 {
				t.Errorf("reopened at line %d, want the last line, %d", top, lines-1)
			}
		})
	}
}

// damagedBookStarter writes an EPUB of longBookParagraphs paragraphs whose
// second document, named missing, is not in the file, and returns a start
// that runs the program on it as Run does, at cols x rows, with the
// settings file conf; openBook reads only FB2. The timer of the save while
// reading ends at once, as openBook has it.
func damagedBookStarter(t *testing.T, missing string, cols, rows int) func(conf string) *shown {
	t.Helper()
	paragraphs := make([]string, longBookParagraphs)
	for i := range paragraphs {
		paragraphs[i] = fmt.Sprintf("<p>Paragraph %03d of the long book.</p>", i+1)
	}
	epub := testsupport.ZipFiles(t, []testsupport.File{
		{Name: "mimetype", Content: []byte("application/epub+zip"), Stored: true},
		{Name: "META-INF/container.xml", Content: []byte(testsupport.Container("OEBPS/content.opf"))},
		{Name: "OEBPS/doc1.xhtml", Content: []byte(testsupport.XHTML("Doc", strings.Join(paragraphs, "\n")))},
		{Name: "OEBPS/content.opf", Content: []byte(testsupport.PackageFile(
			testsupport.OPFMetadata(testsupport.Book{Title: "Damaged", Authors: []testsupport.Author{{First: "Jane", Last: "Doe"}}}),
			`<item id="d1" href="doc1.xhtml" media-type="application/xhtml+xml"/>`+"\n"+
				`<item id="d2" href="`+missing+`" media-type="application/xhtml+xml"/>`,
			"", `<itemref idref="d1"/><itemref idref="d2"/>`))},
	})
	dir := t.TempDir()
	path := filepath.Join(dir, "book.epub")
	if err := os.WriteFile(path, epub, 0o644); err != nil {
		t.Fatal(err)
	}
	timer := saveTimer
	t.Cleanup(func() { saveTimer = timer })
	saveTimer = func(time.Duration) tea.Cmd { return func() tea.Msg { return saveDue{} } }
	return func(conf string) *shown {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "termreader.conf"), []byte(conf), 0o644); err != nil {
			t.Fatal(err)
		}
		c, err := cf.InitConfigIn(dir)
		if err != nil {
			t.Fatal(err)
		}
		unspaced(c)
		session := app.NewSession(c)
		book, err := app.ReadBook(session.ChooseBook(path))
		if err != nil {
			t.Fatal(err)
		}
		if err := session.OpenLibrary(); err != nil {
			t.Fatal(err)
		}
		d, err := startDisplay(c, session, book, cols, rows)
		if err != nil {
			t.Fatal(err)
		}
		return &shown{t: t, display: d, session: session, conf: c, path: path}
	}
}

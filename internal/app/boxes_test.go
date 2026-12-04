package app

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/common"
	cf "github.com/harleypig/termreader/internal/config"
	fbutils "github.com/harleypig/termreader/internal/fb2text"
	"github.com/harleypig/termreader/internal/testsupport"
)

// Boxes in the session (#172): the setting, and everything that counts rows
// or maps rows to places with the frames of a box among the rows.

// noteOf returns an author's note as WebToEpub writes it, holding text.
func noteOf(text string) string {
	return `<div class="author-note-card webToEpub-author-note"><div class="author-note-header">Author's note</div>` +
		`<div class="author-note"><p>` + text + `</p></div></div>`
}

// boxedEPUB writes an EPUB of two chapters with a table of contents (an NCX
// file that points at the documents): the first has a note after its
// heading, the second begins with a note and ends with one, which ends the
// book. The note of the first chapter holds the word "zebra", and nothing
// else does.
func boxedEPUB(t *testing.T) string {
	t.Helper()
	long := strings.Repeat("A paragraph of the story that wraps into rows. ", 12)
	chapter1 := `<h1>Chapter One</h1>` +
		noteOf("Thanks for reading; a zebra came to visit, and this note goes on long enough to wrap into several rows of a narrow page, quagga.") +
		`<p>` + long + `</p><p>` + long + `</p>`
	chapter2 := noteOf("This chapter begins with a note.") + `<h1>Chapter Two</h1><p>` + long + `</p>` +
		noteOf("And the book ends with one.")
	opf := `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Boxes</dc:title><dc:creator>Jane Doe</dc:creator></metadata>
  <manifest>
    <item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>
    <item id="ch1" href="ch1.xhtml" media-type="application/xhtml+xml"/>
    <item id="ch2" href="ch2.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine toc="ncx"><itemref idref="ch1"/><itemref idref="ch2"/></spine>
</package>`
	ncx := `<?xml version="1.0" encoding="UTF-8"?>
<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1"><navMap>
<navPoint id="n1"><navLabel><text>Chapter One</text></navLabel><content src="ch1.xhtml"/></navPoint>
<navPoint id="n2"><navLabel><text>Chapter Two</text></navLabel><content src="ch2.xhtml"/></navPoint>
</navMap></ncx>`
	return writeArchive(t, "boxes.epub",
		"mimetype", "application/epub+zip",
		"META-INF/container.xml", epubContainer,
		"OEBPS/content.opf", opf,
		"OEBPS/toc.ncx", ncx,
		"OEBPS/ch1.xhtml", epubPage(chapter1),
		"OEBPS/ch2.xhtml", epubPage(chapter2))
}

// boxSession starts a session on book in a reader width wide and 20 rows
// high, with the settings given.
func boxSession(t *testing.T, confDir, book, settings string, width int) (*Session, BookView) {
	t.Helper()
	writeSettings(t, confDir, "readerPages = one\n"+settings)
	return startAt(t, confDir, book, true, width)
}

// framesOf returns the indexes of the rows of the session that are lines
// of a frame.
func framesOf(s *Session) []int {
	var out []int
	for i, r := range s.lines {
		if r.Frame.IsRule() {
			out = append(out, i)
		}
	}
	return out
}

func TestBoxesInTheSession(t *testing.T) {
	_, confDir := newTestSession(t)
	s, view := boxSession(t, confDir, boxedEPUB(t), "", 60)
	if got := len(framesOf(s)); got != 6 {
		t.Fatalf("%d frame lines, want 6: three notes", got)
	}
	if last := s.lines[len(s.lines)-1]; last.Frame != fbutils.FrameBottom {
		t.Errorf("the last row is %+v, want the bottom of the last note", last)
	}
	if view.Lines != len(s.lines) {
		t.Errorf("the view counts %d lines, want every row, %d", view.Lines, len(s.lines))
	}
	for i := range s.lines {
		if row := s.BookRow(i); !reflect.DeepEqual(row, s.lines[i]) || s.BookLine(i) != row.Text {
			t.Errorf("BookRow(%d) = %+v, want %+v", i, row, s.lines[i])
		}
	}
	if !reflect.DeepEqual(s.BookRow(-1), fbutils.Row{}) || !reflect.DeepEqual(s.BookRow(len(s.lines)), fbutils.Row{}) {
		t.Error("a row outside the book is not empty")
	}
}

// With readerBoxes off the rows are those of the book without boxes, and
// the lines have the same text.
func TestBoxesOff(t *testing.T) {
	_, confDir := newTestSession(t)
	book := boxedEPUB(t)
	on, _ := boxSession(t, confDir, book, "", 60)
	off, _ := boxSession(t, confDir, book, "readerBoxes = 0\n", 60)
	if frames := framesOf(off); len(frames) != 0 {
		t.Fatalf("frame lines with boxes off: %v", frames)
	}
	if len(off.lines) != len(on.lines)-6 {
		t.Errorf("%d rows off, %d on: want six fewer, the frame lines", len(off.lines), len(on.lines))
	}
	for i := range on.book.parsed {
		if on.book.parsed[i].Text != off.book.parsed[i].Text {
			t.Errorf("line %d: %q on, %q off", i, on.book.parsed[i].Text, off.book.parsed[i].Text)
		}
	}
	plain, err := fbutils.FormatRows(fbutils.WithoutBoxes(on.book.parsed), 60, false)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(off.lines, plain) {
		t.Error("the rows with boxes off are not those of the book without boxes")
	}
}

// For every kind of test book, and the boxed book, the lines have the same
// text with boxes and without, and with boxes off no row has a frame or an
// indent. The kinds that are not read in tests (testsupport.NotRead) are
// left out.
func TestBoxesOffEveryKind(t *testing.T) {
	_, confDir := newTestSession(t)
	paths := map[string]string{"boxed": boxedEPUB(t)}
	for _, k := range testsupport.Kinds {
		if _, skip := testsupport.NotRead[k.Name]; !skip && k.Outcome != testsupport.Refused {
			paths[k.Name] = testsupport.TempFile(t, k.Name+"."+strings.ToLower(string(k.Format)), testsupport.BuildKind(t, k.Name).Data)
		}
	}
	boxed := 0
	for name, path := range paths {
		book, err := ReadBook(path)
		if err != nil {
			continue
		}
		if len(fbutils.WithoutBoxes(book.parsed)) > 0 && &fbutils.WithoutBoxes(book.parsed)[0] != &book.parsed[0] {
			boxed++
		}
		for _, width := range []int{20, 60} {
			writeSettings(t, confDir, "readerBoxes = off\n")
			s := sessionIn(t, confDir, false)
			if err := s.setBook(book, width); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			want, _ := fbutils.FormatRows(fbutils.WithoutBoxes(book.parsed), width, false)
			if !reflect.DeepEqual(s.lines, want) {
				t.Errorf("%s at %d: the rows with boxes off differ from the book without boxes", name, width)
			}
			// the session keeps the lines as parsed, for readerBoxes to be
			// switched on again; it shows them without boxes
			for i, l := range s.shownLines(s.book.parsed) {
				if l.Text != book.parsed[i].Text || l.Box != 0 {
					t.Errorf("%s: line %d is %v off, %v on", name, i, l, book.parsed[i])
				}
			}
		}
	}
	// the check reads a book with boxes: the boxed one
	if boxed == 0 {
		t.Error("no book has a box")
	}
}

// The place is never on a frame line, at any width: a move to a frame line
// keeps the place of the row of text next to it, which is where the book
// opens again.
func TestBoxesPlaceNotOnAFrame(t *testing.T) {
	_, confDir := newTestSession(t)
	s, _ := boxSession(t, confDir, boxedEPUB(t), "", 60)
	for _, width := range []int{60, 40, 24} {
		s.ReaderResized(width, 20)
		for _, row := range framesOf(s) {
			s.ReaderMoved(row, len(s.lines))
			at := fbutils.RowOf(s.lines, s.place.Paragraph, s.place.Offset)
			want := row + 1
			if !s.lines[row].Frame.IsRule() || s.lines[row].Frame == fbutils.FrameBottom {
				want = row - 1
			}
			if at != want || s.lines[at].Frame.IsRule() {
				t.Errorf("width %d: top at frame line %d holds %+v, the place of row %d; want row %d", width, row, s.place, at, want)
			}
		}
	}
}

// A place inside a note is the same text with boxes and without, after a
// resize, and when the setting changes between two starts: the saved place
// and its mark open at the same text, without a guess.
func TestBoxesPlaceAcrossTheSetting(t *testing.T) {
	for _, first := range []string{"", "readerBoxes = 0\n"} {
		t.Run(fmt.Sprintf("first %q", first), func(t *testing.T) {
			_, confDir := newTestSession(t)
			book := boxedEPUB(t)
			s, view := boxSession(t, confDir, book, first, 40)
			// the second row of text of the first note's paragraph
			row := -1
			for i, r := range s.lines {
				if r.Offset > 0 && strings.Contains(s.book.parsed[r.Line].Text, "zebra") {
					row = i
					break
				}
			}
			if row < 0 {
				t.Fatal("no row inside the note")
			}
			s.ReaderMoved(row, view.Lines)
			place := s.rowPlace(row)
			s.ReaderResized(60, 20)
			checkHolds(t, s, place, "resized")
			if err := s.Finish(); err != nil {
				t.Fatal(err)
			}

			second := "readerBoxes = 0\n"
			if first != "" {
				second = ""
			}
			again, view := boxSession(t, confDir, "", second, 40)
			checkHolds(t, again, place, "opened with the setting changed")
			if view.PlaceNotice != "" {
				t.Errorf("opened with a guess: %q", view.PlaceNotice)
			}
		})
	}
}

// The book ends with a note: its bottom line is the last row, and the book
// is read to its end when that row is on the screen.
func TestBoxesEndOfBook(t *testing.T) {
	_, confDir := newTestSession(t)
	s, view := boxSession(t, confDir, boxedEPUB(t), "", 60)
	if last := s.lines[view.Lines-1]; last.Frame != fbutils.FrameBottom {
		t.Fatalf("the last row of the book is %+v, want the bottom line of its last note", last)
	}
	rows := s.shownRows()
	s.ReaderMoved(view.Lines-rows-1, view.Lines)
	if s.completed() {
		t.Error("completed with the bottom line of the last note below the screen")
	}
	s.ReaderMoved(view.Lines-rows, view.Lines)
	if !s.completed() || !common.LastLineShown(s.position, s.length, rows) {
		t.Error("not completed with the bottom line of the last note on the screen")
	}
}

// The counters of the top line count the rows as shown, frame lines
// included.
func TestBoxesTopLineCounters(t *testing.T) {
	_, confDir := newTestSession(t)
	book := boxedEPUB(t)
	on, view := boxSession(t, confDir, book, "readerTopLine = lines\n", 60)
	title := on.ReaderMoved(10, view.Lines)
	if want := fmt.Sprintf("[11/%d]", len(on.lines)); title != want {
		t.Errorf("top line %q, want %q", title, want)
	}
	off, view := boxSession(t, confDir, book, "readerTopLine = lines\nreaderBoxes = 0\n", 60)
	if want := fmt.Sprintf("[11/%d]", len(on.lines)-6); off.ReaderMoved(10, view.Lines) != want {
		t.Errorf("top line without boxes %q, want %q", off.ReaderMoved(10, view.Lines), want)
	}
}

// A chapter that begins with a note: from the empty row of its section, the
// note's top line and its text on, the current entry is the chapter.
func TestBoxesCurrentEntry(t *testing.T) {
	_, confDir := newTestSession(t)
	s, view := boxSession(t, confDir, boxedEPUB(t), "", 60)
	if got := len(s.Contents()); got != 2 {
		t.Fatalf("%d entries, want 2", got)
	}
	top := framesOf(s)[2] // the top line of the note that begins chapter two
	if s.lines[top].Frame != fbutils.FrameTop || !s.isSectionRow(top-1) {
		t.Fatalf("row %d is %+v after %+v, want the top of chapter two's note after its section row", top, s.lines[top], s.lines[top-1])
	}
	for _, row := range []int{top - 1, top, top + 1, top + 3} {
		s.ReaderMoved(row, view.Lines)
		if got := s.CurrentEntry(); got != 1 {
			t.Errorf("top at row %d (%+v): entry %d, want 1", row, s.lines[row], got)
		}
	}
	s.ReaderMoved(top-2, view.Lines)
	if got := s.CurrentEntry(); got != 0 {
		t.Errorf("top at the row before chapter two: entry %d, want 0", got)
	}
	if got := s.GoToEntry(1).Position; got != top+1 {
		t.Errorf("going to chapter two shows row %d at the top, want the note's first row of text, %d", got, top+1)
	}
}

// A match inside a note: its row is a row of text in the frame, and its
// marks are where the word is in the row's text, which the display draws
// Indent cells to the right.
func TestBoxesSearch(t *testing.T) {
	_, confDir := newTestSession(t)
	s, _ := boxSession(t, confDir, boxedEPUB(t), "", 40)
	result := s.Search("zebra", false, 0)
	if result.Outcome != SearchFound {
		t.Fatalf("outcome %v", result.Outcome)
	}
	row := s.BookRow(result.Line)
	if row.Frame != fbutils.FrameText || row.Indent != fbutils.FrameIndent {
		t.Fatalf("the match is on %+v, want a row of text in a frame", row)
	}
	marks := s.SearchMarks(result.Line, 1)[0]
	text := []rune(row.Text)
	var marked []rune
	for i, m := range marks {
		if m {
			marked = append(marked, text[i])
		}
	}
	if string(marked) != "zebra" || !strings.Contains(row.Text, "zebra") {
		t.Errorf("marked %q in %q", string(marked), row.Text)
	}

	// "quagga", the note's last word, is on its last row, with the bottom
	// line below it. Searching on from that row does not find the match on
	// the top row again: it wraps round to it. Searching back from the
	// bottom line at the top finds it on the row above the screen.
	end := s.Search("quagga", false, 0)
	if end.Outcome != SearchFound || s.lines[end.Line+1].Frame != fbutils.FrameBottom {
		t.Fatalf("quagga found %+v, not on the note's last row", end)
	}
	if again := s.Search("", false, end.Line); again.Outcome != SearchWrapped || again.Line != end.Line {
		t.Errorf("searching on from row %d gave %+v, want the same match after wrapping", end.Line, again)
	}
	if back := s.Search("quagga", true, end.Line+1); back.Outcome != SearchFound || back.Line != end.Line {
		t.Errorf("searching back from the bottom line gave %+v, want row %d found", back, end.Line)
	}
}

// The copy key copies the note's text without its frame, from wherever the
// screen begins.
func TestBoxesScreenText(t *testing.T) {
	_, confDir := newTestSession(t)
	s, _ := boxSession(t, confDir, boxedEPUB(t), "", 40)
	frames := framesOf(s)
	top, bottom := frames[0], frames[1]
	got := s.ScreenText(top, bottom-top+1)
	want := "Author's note\nThanks for reading; a zebra came to visit, and this note goes on long enough to wrap into several rows of a narrow page, quagga."
	if got != want {
		t.Errorf("copied:\n%q\nwant:\n%q", got, want)
	}
	// the note's last row, with "quagga", is above the screen then
	if got := s.ScreenText(bottom, 2); strings.Contains(got, "quagga") || strings.HasPrefix(got, "\n") {
		t.Errorf("from the bottom line the copy is %q: the note's text or an empty line", got)
	}
}

// With two pages the rows of a box go on from the left page to the right
// one, and a capped page frames the box at its width.
func TestBoxesPagesAndCap(t *testing.T) {
	_, confDir := newTestSession(t)
	book := boxedEPUB(t)
	writeSettings(t, confDir, "readerPages = two\nreaderMaxWidth = 30\n")
	s, view := startAt(t, confDir, book, true, 200)
	if view.Pages != 2 || s.width != 30 {
		t.Fatalf("%d pages of %d, want 2 of 30", view.Pages, s.width)
	}
	frames := framesOf(s)
	rows := s.shownRows() / 2
	// the note that begins chapter two straddles the end of the left page
	top := frames[2] + 2 - rows
	if top < 0 {
		t.Fatalf("the note is on row %d, too near the start", frames[2])
	}
	s.ReaderMoved(top, view.Lines)
	left, right := s.lines[s.position+rows-1], s.lines[s.position+rows]
	if left.Frame != fbutils.FrameText || right.Frame != fbutils.FrameText {
		t.Errorf("rows %+v and %+v across the pages, want both inside the box", left, right)
	}
	for _, r := range s.lines {
		if r.Frame == fbutils.FrameText && len([]rune(r.Text)) > 30-2*fbutils.FrameIndent {
			t.Errorf("row %q is wider than the inside of a 30 column frame", r.Text)
		}
	}
}

// readerBoxes switched in the settings screen (#168) takes effect at once,
// both ways and as often as it is switched, with the same text at the top -
// here a row in the middle of a note - and the last search kept.
//
// Goes red if Configure does not format the book again when readerBoxes
// changes (the frames stay as they were), or the session keeps the lines
// without their boxes (switching on has no boxes to give back), or the line
// at the top is found otherwise than from the place.
func TestConfigureBoxes(t *testing.T) {
	for _, start := range []string{"", "readerBoxes = 0\n"} {
		t.Run(fmt.Sprintf("start %q", start), func(t *testing.T) {
			_, confDir := newTestSession(t)
			s, view := boxSession(t, confDir, boxedEPUB(t), start, 40)
			if found := s.Search("zebra", false, 0); found.Outcome != SearchFound {
				t.Fatalf("search: %+v", found)
			}
			row := -1
			for i, r := range s.lines {
				if r.Offset > 0 && strings.Contains(s.book.parsed[r.Line].Text, "zebra") {
					row = i
					break
				}
			}
			if row < 0 {
				t.Fatal("no row inside the note")
			}
			s.ReaderMoved(row, view.Lines)
			place := s.place
			s.moved = false

			values := []string{"off", "on", "off", "on"}
			if start != "" {
				values = []string{"on", "off", "on", "off"}
			}
			for _, value := range values {
				s.Configure(changed(t, s, cf.Change{Name: "readerBoxes", Value: value}), 40)
				want := 6
				if value == "off" {
					want = 0
				}
				if got := len(framesOf(s)); got != want {
					t.Errorf("readerBoxes %s: %d frame lines, want %d", value, got, want)
				}
				checkHolds(t, s, place, "readerBoxes "+value)
				if s.moved {
					t.Errorf("readerBoxes %s: counted as a move of the reader", value)
				}
				again := s.SearchAgain(false, 0)
				if again.Outcome == SearchNone || !strings.Contains(s.BookLine(again.Line), "zebra") {
					t.Errorf("readerBoxes %s: n found %+v %q, want the row with zebra", value, again, s.BookLine(again.Line))
				}
			}
		})
	}
}

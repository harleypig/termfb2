package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/common"
	cf "github.com/harleypig/termreader/internal/config"
)

// The tests of the place in a book that means the same text at every width
// (#118), and of the book formatted again when the reader changes its
// width (#13).

// unevenBook writes a book whose paragraphs wrap very differently: one
// long paragraph, then many short ones. The share of its lines that a place
// is at changes with the width, so a place found by proportion is not the
// same text at another width. It returns the name of the file.
func unevenBook(t *testing.T) string {
	t.Helper()
	var body strings.Builder
	body.WriteString("<p>" + strings.Repeat("A long paragraph that wraps into many rows. ", 60) + "</p>\n")
	for i := range 60 {
		fmt.Fprintf(&body, "<p>Short paragraph %d.</p>\n", i+1)
	}
	body.WriteString("<p>" + strings.Repeat("Another long one, at the end of the book. ", 40) + "</p>\n")

	path := filepath.Join(t.TempDir(), "uneven.fb2")
	content := `<?xml version="1.0" encoding="UTF-8"?>
<FictionBook xmlns="http://www.gribuser.ru/xml/fictionbook/2.0">
<description><title-info><author><last-name>Doe</last-name></author><book-title>Uneven</book-title></title-info></description>
<body><section>
` + body.String() + `</section></body></FictionBook>
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// startAt does what main and the display do to show a book, in a reader
// that is width characters wide and 20 rows high: see startSession.
func startAt(t *testing.T, confDir, argFile string, useDb bool, width int) (*Session, BookView) {
	t.Helper()
	s := sessionIn(t, confDir, useDb)
	book, err := ReadBook(s.ChooseBook(argFile))
	if err != nil {
		t.Fatalf("ReadBook: %v", err)
	}
	if err := s.OpenLibrary(); err != nil {
		t.Fatalf("OpenLibrary: %v", err)
	}
	view, err := s.Start(book, width, 20)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	return s, view
}

// checkHolds fails the test unless the line at the top of the session holds
// the place: it is a line of the same line of the book, and it begins at or
// before the place and the next line after it.
func checkHolds(t *testing.T, s *Session, place common.Place, what string) {
	t.Helper()
	top := s.position
	row := s.lines[top]
	next := len(s.lines) - 1
	if top < next {
		next = top + 1
	}
	if row.Line != place.Paragraph || row.Offset > place.Offset ||
		(next != top && s.lines[next].Line == place.Paragraph && s.lines[next].Offset <= place.Offset) {
		t.Errorf("%s: line %d at the top, %+v, does not hold the place %+v", what, top, row, place)
	}
}

// A place saved at one width opens at the same text at any other: in the
// last file, and in the library for a book that is not the last one.
func TestPlaceOpensAtTheSameTextAtAnotherWidth(t *testing.T) {
	widths := [][2]int{{70, 30}, {30, 70}, {45, 44}, {120, 25}}
	for _, useDb := range []bool{true, false} {
		for _, w := range widths {
			t.Run(fmt.Sprintf("library %v, width %d then %d", useDb, w[0], w[1]), func(t *testing.T) {
				_, confDir := newTestSession(t)
				book := unevenBook(t)

				first, view := startAt(t, confDir, book, useDb, w[0])
				// a line in the long first paragraph, a short one, and one in
				// the long last paragraph
				for _, line := range []int{view.Lines / 7, view.Lines / 2, view.Lines - 3} {
					first.ReaderMoved(line, view.Lines)
					place := first.rowPlace(line)
					if err := first.Finish(); err != nil {
						t.Fatalf("Finish: %v", err)
					}

					// the last file
					again, _ := startAt(t, confDir, "", useDb, w[1])
					checkHolds(t, again, place, "from the last file")
					if again.place != place {
						t.Errorf("from the last file: the place is %+v, want %+v", again.place, place)
					}

					if useDb {
						// the library: the last file names another book
						if err := again.conf.SaveLastFileInfo(cf.LastFileInfo{File: sampleBookPath(t), Position: 1, Length: 7}); err != nil {
							t.Fatal(err)
						}
						fromLibrary, _ := startAt(t, confDir, book, useDb, w[1])
						checkHolds(t, fromLibrary, place, "from the library")
					}

					first, view = startAt(t, confDir, book, useDb, w[0])
				}
			})
		}
	}
}

// A book opened from the library while another is read opens at the place
// its record has, at the width of the reader.
func TestLibraryBookOpensAtItsPlace(t *testing.T) {
	_, confDir := newTestSession(t)
	book := unevenBook(t)

	s, view := startAt(t, confDir, book, true, 80)
	line := view.Lines / 6
	s.ReaderMoved(line, view.Lines)
	place := s.rowPlace(line)
	if err := s.Finish(); err != nil {
		t.Fatal(err)
	}

	other, _ := startAt(t, confDir, sampleBookPath(t), true, 33)
	got := other.LibraryKey(KeyEnter, 0, rowOf(t, other, book), 33)
	if got.Book == nil {
		t.Fatalf("Enter on the book: %+v, want it shown", got)
	}
	checkHolds(t, other, place, "from the library")
	if got.Book.Position != other.position {
		t.Errorf("the reader shows line %d, the session is at %d", got.Book.Position, other.position)
	}
}

// The last file and the library record of an earlier version have a line
// and a number of lines and no place. They open where they did: by
// proportion, as ScalePosition has it.
func TestOldPlacesOpenWhereTheyDid(t *testing.T) {
	_, confDir := newTestSession(t)
	book := unevenBook(t)
	// the number of lines at width 40, to know where the old forms open
	probe, view := startAt(t, confDir, book, false, 40)
	lines := view.Lines
	if err := os.Remove(filepath.Join(probe.conf.Dir(), common.LASTFILE)); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}

	// a last file of three lines, as earlier versions wrote it
	lastPath := filepath.Join(confDir, common.LASTFILE)
	if err := os.WriteFile(lastPath, fmt.Appendf(nil, "%s\n%d\n%d\n", book, 30, 300), 0o644); err != nil {
		t.Fatal(err)
	}
	s, _ := startAt(t, confDir, "", false, 40)
	if want := ScalePosition(30, 300, lines); s.position != want {
		t.Errorf("old last file: line %d, want %d", s.position, want)
	}
	if s.place != s.rowPlace(s.position) {
		t.Errorf("old last file: the place is %+v, want that of the line, %+v", s.place, s.rowPlace(s.position))
	}

	// a library record without a place, as earlier versions wrote it
	recordsDir := filepath.Join(confDir, common.DBFILE, common.DBCOLLECTION)
	if err := os.MkdirAll(recordsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	record := fmt.Sprintf(`{
	"FilePath": %q,
	"Id": "00000000-0000-4000-8000-000000000001",
	"Added": "2020-01-02T03:04:05Z",
	"Completed": "",
	"LineLast": 50,
	"LineTotal": 200,
	"FirstName": "",
	"LastName": "Doe",
	"Title": "Uneven",
	"Sequence": "",
	"Language": "",
	"Genre": ""
}`, book)
	if err := os.WriteFile(filepath.Join(recordsDir, "00000000-0000-4000-8000-000000000001.json"), []byte(record), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lastPath, fmt.Appendf(nil, "%s\n1\n7\n", sampleBookPath(t)), 0o644); err != nil {
		t.Fatal(err)
	}
	s, _ = startAt(t, confDir, book, true, 40)
	if want := ScalePosition(50, 200, lines); s.position != want {
		t.Errorf("old library record: line %d, want %d", s.position, want)
	}

	// The next save writes the new form: the place beside the line. The
	// record is written when the place has moved.
	s.ReaderMoved(s.position+1, s.length)
	if err := s.Finish(); err != nil {
		t.Fatal(err)
	}
	if b, _ := s.library.BookByFilePath(book); b.Place == nil || *b.Place != *placeOf(s, s.position) {
		t.Errorf("record after the save: place %v, want %+v", b.Place, *placeOf(s, s.position))
	}
	if last := s.conf.ReadLastFileInfo(); last.Place == nil || *last.Place != *placeOf(s, s.position) {
		t.Errorf("last file after the save: place %v, want %+v", last.Place, *placeOf(s, s.position))
	}
}

// What this version saves still gives a line and a number of lines, at the
// width the book was read at, in the last file and in the library: the
// title and "Done" show them, and a version that knows no place reads them.
func TestSavedPlaceKeepsTheLine(t *testing.T) {
	_, confDir := newTestSession(t)
	book := unevenBook(t)
	s, view := startAt(t, confDir, book, true, 50)
	s.ReaderMoved(17, view.Lines)
	if err := s.Finish(); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filepath.Join(confDir, common.LASTFILE))
	if err != nil {
		t.Fatal(err)
	}
	place := placeOf(s, 17)
	if want := fmt.Sprintf("%s\n17\n%d\n%d\n%d\n%s\n%d\n%s\n", book, view.Lines, place.Paragraph, place.Offset, place.Mark, place.FileSize, place.FileTime); string(data) != want {
		t.Errorf("last file:\n%q\nwant\n%q", data, want)
	}
	if b, _ := s.library.BookByFilePath(book); b.LineLast != 17 || b.LineTotal != view.Lines {
		t.Errorf("library record at %d of %d, want 17 of %d", b.LineLast, b.LineTotal, view.Lines)
	}
}

// A place that is not in the book any more - its file has changed since the
// place was saved - opens at the nearest place that is.
func TestPlaceNotInTheBookIsClamped(t *testing.T) {
	_, confDir := newTestSession(t)
	book := unevenBook(t)
	s, view := startAt(t, confDir, book, false, 40)
	last := view.Lines - 1
	lastLine := s.lines[last].Line

	tests := []struct {
		name  string
		place common.Place
		want  int
	}{
		{"past the last paragraph", common.Place{Paragraph: lastLine + 50, Offset: 3}, last},
		{"past the end of its paragraph", common.Place{Paragraph: 0, Offset: 1 << 30}, s.position},
		{"a negative paragraph", common.Place{Paragraph: -4, Offset: 0}, 0},
	}
	// the last line of the first paragraph, which is the line of the book
	// after the start of the section
	tests[1].place.Paragraph = s.lines[0].Line
	for i, r := range s.lines {
		if r.Line != s.lines[0].Line {
			tests[1].want = i - 1
			break
		}
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			line, place := s.findPlace(&tt.place, 0, 0)
			if line != tt.want {
				t.Errorf("line %d, want %d", line, tt.want)
			}
			if place != s.rowPlace(line) {
				t.Errorf("place %+v, want that of the line found, %+v", place, s.rowPlace(line))
			}
		})
	}
}

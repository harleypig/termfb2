//go:build terminal

package termtest

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/harleypig/termreader/internal/app"
	"github.com/harleypig/termreader/internal/testsupport"
)

// Text that is shaped like a colour tag (issue #93).
//
// The UI library the program was first written with (clui) read "<c:red>"
// in a text it drew as "from here on the text is red", and the same with
// "t" or "f" for the text and "b" for the background: it showed nothing of
// the tag, and what followed had another colour. The text of a book, its
// title and its author, the name of a directory and what a user types into
// the filter of the library were not written for that library, and are not
// written for a terminal either. They must be on the screen as they are, in
// the colours of everything around them. The display that draws now knows
// no tags; these tests stay, as tests that text is text.

// tagBook is a book that a test writes itself, with what the library shows
// of a book.
type tagBook struct {
	First, Last, Title, Sequence, Genre string
	Paragraphs                          []string
}

// fb2 returns the book as an FB2 file. The text is written as XML asks for
// it: a "<" of the text is "&lt;" in the file.
func (b tagBook) fb2() string {
	x := html.EscapeString
	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	sb.WriteString(`<FictionBook xmlns="http://www.gribuser.ru/xml/fictionbook/2.0">` + "\n")
	fmt.Fprintf(&sb, "<description><title-info><genre>%s</genre><author><first-name>%s</first-name><last-name>%s</last-name></author><book-title>%s</book-title><lang>en</lang>",
		x(b.Genre), x(b.First), x(b.Last), x(b.Title))
	if b.Sequence != "" {
		fmt.Fprintf(&sb, `<sequence name="%s" number="1"/>`, x(b.Sequence))
	}
	sb.WriteString("</title-info></description>\n")
	fmt.Fprintf(&sb, "<body><title><p>%s %s</p><p>%s</p></title><section>\n", x(b.First), x(b.Last), x(b.Title))
	for _, p := range b.Paragraphs {
		fmt.Fprintf(&sb, "<p>%s</p>\n", x(p))
	}
	sb.WriteString("</section></body></FictionBook>\n")
	return sb.String()
}

// write writes the book into a directory and returns its path.
func (b tagBook) write(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(b.fb2()), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// tagParagraphs is a text about colour tags: every kind of tag, at the
// beginning, in the middle and at the end of a paragraph, tags of a colour
// that does not exist and of none, and a "<" that is no tag at all. The last
// paragraph has many lines, and tags all over them.
func tagParagraphs() []string {
	return []string{
		"Write <c:red> for red text, <b:blue> for a blue background.",
		"<t:green>A paragraph can begin with a tag and end with one<f:yellow>",
		"Not a colour <c:nosuch>, no colour <c:> and <b:>, two <c:bold><b:white>.",
		"Less a < b, more b > a, both <<c:red>>, never closed: <c:red",
		strings.TrimSpace(strings.Repeat("<c:red>red <b:blue>blue <t:>plain <f:bright green>text ", 12)),
	}
}

// tagTextBook is a book with colour tags in its text and a plain
// description.
func tagTextBook() tagBook {
	return tagBook{First: "Jane", Last: "Doe", Title: "Plain Title", Genre: "prose", Paragraphs: tagParagraphs()}
}

// tagTitleBook is a book with colour tags in everything the library shows
// of it.
func tagTitleBook() tagBook {
	return tagBook{
		First: "Jane", Last: "<c:red>Doe", Title: tagOpenTitle,
		Sequence: tagOpenSequence, Genre: tagOpenGenre,
		Paragraphs: []string{"The only paragraph of a book with tags in its title."},
	}
}

// What the library and the title line show of the book of tagTitleBook.
const (
	tagOpenAuthor   = "<c:red>Doe, Jane"
	tagOpenTitle    = "Tags <b:blue> in <c:red>titles"
	tagOpenSequence = "<t:green>S"
	// the Sequence column: tagBook.fb2 gives the book the number 1
	tagOpenSequenceShown = tagOpenSequence + " #1"
	tagOpenGenre         = "<f:x>sf"

	tagTitleBookTitle = "J.<c:red>Doe - " + tagOpenTitle
)

// tagReader starts the program with a book and returns the reading view the
// tests of the reader use, with the text the formatter makes of the book for
// the width of the terminal. It does not wait for the book.
func tagReader(t *testing.T, book tagBook, opts readerOptions) *readerView {
	t.Helper()
	if opts.Cols == 0 {
		opts.Cols, opts.Rows = 80, 24
	}
	dir := t.TempDir()
	if opts.Conf != "" {
		readerConf(t, dir, opts.Conf)
	}

	r := &readerView{t: t, Path: book.write(t, dir, "tags.fb2"), Width: opts.Cols - 2, Height: opts.Rows - 2}
	r.Info, r.Lines = readerFormat(t, r.Path, r.Width, opts.Justify)
	for i, line := range r.Lines {
		if cellWidth(line) > r.Width {
			t.Fatalf("the book has a line wider than %d cells (line %d, %q), which the formatter does not make since #49", r.Width, i+1, line)
		}
	}
	r.Session = Start(t, Options{Cols: opts.Cols, Rows: opts.Rows, Dir: dir}, r.Path)
	return r
}

// tagCheckColours fails the test if a character in the rows first to last of
// the screen (from 0) is not in the terminal's own colours. (Reverse video,
// which marks the selected cell of the library, is not a colour.)
func tagCheckColours(t *testing.T, s *Session, what string, first, last int) {
	t.Helper()
	screen := readerCells(s)
	for y := first; y <= last && y < len(screen); y++ {
		for x, cell := range screen[y] {
			if cell.Fg != 39 || cell.Bg != 49 {
				var row strings.Builder
				for _, c := range screen[y] {
					row.WriteRune(c.Char)
				}
				t.Errorf("%s: row %d, column %d (%q) has the colours %d on %d, want the terminal's own (39 on 49); the row is %q",
					what, y+1, x+1, cell.Char, cell.Fg, cell.Bg, row.String())
				return
			}
		}
	}
}

// tagTitleBar is the first line of a screen of cols columns whose window has
// this title: the title after the corner, the rest of the frame, or the
// beginning of a title that does not fit and three dots.
func tagTitleBar(title string, cols int) string {
	runes := []rune(title)
	if len(runes) > cols-2 {
		return "╔" + string(runes[:cols-5]) + "...╗"
	}
	return "╔" + title + strings.Repeat("═", cols-2-len(runes)) + "╗"
}

// The text of a book is on the screen with its tags, where the formatter
// put it, and in the colours of the reader.
func TestColourTagsInTheReaderText(t *testing.T) {
	for _, tt := range []struct {
		name, conf string
		justify    bool
	}{
		{"ragged", "", false},
		// justified lines are as wide as the reader: nothing of a line may
		// be cut off or moved to the next one because of its tags
		{"justified", "justify = 1\n", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := tagReader(t, tagTextBook(), readerOptions{Conf: tt.conf, Justify: tt.justify})
			if len(r.Lines) > r.Height {
				t.Fatalf("the book has %d lines, want it to fit into the %d of the reader", len(r.Lines), r.Height)
			}
			full := 0
			for _, line := range r.Lines {
				if utf8.RuneCountInString(line) == r.Width && strings.Contains(line, "<c:red>") {
					full++
				}
			}
			if tt.justify && full < 3 {
				t.Fatalf("%d lines with a tag are as wide as the reader, want 3 or more", full)
			}

			// every row is the line of the formatter
			rows := r.WaitAt(0)

			// and that is the text of the book, tags and all
			text := words(rows)
			for _, paragraph := range tagParagraphs() {
				if !strings.Contains(text, paragraph) {
					t.Errorf("the reader does not show the paragraph %q:\n%s", paragraph, frameRows(rows))
				}
			}
			tagCheckColours(t, r.Session, "the reader", 0, 23)

			// In a narrower terminal the text is formatted again for its
			// width (#13), tags and all, as the formatter makes it.
			for _, cols := range []int{79, 71, 64, 63, 62, 61, 60, 45} {
				r.Resize(cols, 24)
				_, want := readerFormat(t, r.Path, cols-2, tt.justify)
				want = want[:min(len(want), r.Height)]
				for i := range want {
					want[i] = strings.TrimRight(want[i], " ")
				}
				r.waitFor(fmt.Sprintf("the lines of the book formatted for %d characters:\n%s", cols-2, frameRows(want)), func(screen []string) bool {
					rows := textOf(screen)
					return len(rows) >= len(want) && equalRows(rows[:len(want)], want)
				})
				tagCheckColours(t, r.Session, fmt.Sprintf("the reader at %d columns", cols), 0, 23)
			}

			if code := r.Quit(); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
		})
	}
}

// The colours of the configuration are the colours of all of the text, also
// after a tag (for a cell without a character see hasTextColours).
func TestColourTagsInTheReaderTextWithColours(t *testing.T) {
	r := tagReader(t, tagTextBook(), readerOptions{Conf: "textColor = green\nbackColor = blue\n"})
	r.WaitAt(0)

	screen := readerCells(r.Session)
	for y := 1; y < len(screen)-1; y++ {
		for x := 1; x < len(screen[y])-1; x++ {
			if cell := screen[y][x]; !cell.hasTextColours(32, 44) {
				t.Fatalf("row %d, column %d (%q) has the colours %d on %d, want green on blue (32 on 44)",
					y+1, x+1, cell.Char, cell.Fg, cell.Bg)
			}
		}
	}
}

// The author and the title of the book are in the title line with their
// tags, and on the title page of the book.
func TestColourTagsInTheReaderTitle(t *testing.T) {
	r := tagReader(t, tagTitleBook(), readerOptions{})
	rows := r.WaitAt(0)

	if got, want := r.Title(), positionIn(0, len(r.Lines), r.Height)+" "+tagTitleBookTitle; got != want {
		t.Errorf("title = %q, want %q", got, want)
	}
	if got, want := strings.TrimSpace(rows[0]), "Jane <c:red>Doe"; got != want {
		t.Errorf("the author on the title page is %q, want %q", got, want)
	}
	if got, want := strings.TrimSpace(rows[1]), tagOpenTitle; got != want {
		t.Errorf("the title on the title page is %q, want %q", got, want)
	}
	if width := utf8.RuneCountInString(r.Screen()[0]); width != 80 {
		t.Errorf("the title bar is %d characters wide, want 80:\n%s", width, r.Screen()[0])
	}
	tagCheckColours(t, r.Session, "the reader", 0, 23)
}

// A title that does not fit is cut where the title bar ends, whatever is
// there: the beginning of a tag, its middle or its end. The terminal is made
// narrower by one column at a time, so the cut moves through the tags.
func TestColourTagsInALongReaderTitle(t *testing.T) {
	book := tagTitleBook()
	book.Title = strings.TrimSpace(strings.Repeat("<c:red>A <b:blue>long<t:> title <<f:x>> ", 6))
	dir := t.TempDir()
	path := book.write(t, dir, "tags.fb2")

	// the book is formatted again for every width (#13), so the title
	// counts the lines of that width
	s := Start(t, Options{Dir: dir}, path)
	for cols := 80; cols >= 50; cols-- {
		if cols < 80 {
			s.Resize(cols, 24)
		}
		info, lines := readerFormat(t, path, cols-2, false)
		want := tagTitleBar(app.ReaderPageTitle(0, len(lines), goldenRows, info), cols)
		if !strings.HasSuffix(want, "...╗") {
			t.Fatalf("the title fits into %d columns: %q", cols, want)
		}
		s.waitFor(fmt.Sprintf("the title bar %q at %d columns", want, cols), func(screen []string) bool {
			return len(screen) > 0 && screen[0] == want
		})
		tagCheckColours(t, s, fmt.Sprintf("the title bar at %d columns", cols), 0, 0)
	}
}

// An EPUB book: its text comes from another parser, and is drawn by the same
// reader.
func TestColourTagsInAnEPUB(t *testing.T) {
	x := html.EscapeString
	const title, heading, paragraph = "EPUB <c:red>tags", "Chapter <b:blue>One", "Write <c:red> for red text, <b:blue> for a blue background."

	files := epubFiles()
	for i := 0; i+1 < len(files); i += 2 {
		switch files[i] {
		case "OEBPS/content.opf":
			files[i+1] = strings.Replace(files[i+1], "The Terminal EPUB", x(title), 1)
			files[i+1] = strings.Replace(files[i+1], `opf:file-as="Doe, Jane">Jane Doe`, `opf:file-as="`+x("<t:green>Doe, Jane")+`">`+x("Jane <t:green>Doe"), 1)
		case "OEBPS/text/ch1.xhtml":
			files[i+1] = `<?xml version="1.0" encoding="UTF-8"?>
<html xmlns="http://www.w3.org/1999/xhtml"><head><title>Not shown</title></head>
<body><h1>` + x(heading) + `</h1><p>` + x(paragraph) + `</p><p>` + x("<t:green>The second paragraph.") + `</p></body></html>`
		}
	}
	if joined := strings.Join(files, "\n"); !strings.Contains(joined, x(title)) || !strings.Contains(joined, x("Jane <t:green>Doe")) {
		t.Fatal("the generated EPUB has not got the title and the author of this test")
	}

	dir := t.TempDir()
	s := Start(t, Options{Dir: dir}, epubWrite(t, dir, "tags.epub", files...))
	s.WaitFor("Chapter Two")

	if got, want := s.Title(), "J.<t:green>Doe - "+title; !strings.HasSuffix(got, "] "+want) {
		t.Errorf("title = %q, want it to end with %q", got, want)
	}
	text := s.Text()
	for i, want := range []string{
		strings.Repeat(" ", (78-len(heading))/2) + heading,
		"  " + paragraph,
		"  <t:green>The second paragraph.",
	} {
		if text[i] != want {
			t.Errorf("line %d of the text is %q, want %q", i+1, text[i], want)
		}
	}
	tagCheckColours(t, s, "the reader", 0, 23)
}

// tagLibrary is a library of four books, in the order of the table:
//
//	1  the book of tagTitleBook, which is open in the reader. Where the
//	   system lets a name have a "<" in it, it is in a directory with the
//	   name of a tag.
//	2  a record with a tag in every field, wider than its column in most of
//	   them, and with the name of a tag as a directory of its path. It has no
//	   book file: that is how the path of a book can be shaped like a tag on
//	   every system.
//	3  a record with a title that is wider than the terminal.
//	4  a book without tags.
type tagLibrary struct {
	*library
	// Open is the path of the first book, Gone the path of the second.
	Open, Gone string
}

const (
	tagGoneAuthor   = "<c:red>Lee, <b:blue>Ann"
	tagGoneTitle    = "<c:red>A title that begins with a tag"
	tagGoneSequence = "<t:green>Sequence"
	tagGoneGenre    = "<b:blue>"
)

// tagLongTitle is wider than any terminal of these tests.
var tagLongTitle = strings.TrimSpace(strings.Repeat("<c:red>A <b:blue>long<t:> title <<f:x>> ", 8))

func newTagLibrary(t *testing.T) *tagLibrary {
	t.Helper()
	lib := newLibrary(t,
		libBook{File: filepath.Join("<c:red>", "gone.fb2"), First: "<b:blue>Ann", Last: "<c:red>Lee",
			Title: tagGoneTitle, Sequence: tagGoneSequence, Genre: tagGoneGenre, NoFile: true},
		libBook{File: "long.fb2", First: "Bob", Last: "Long", Title: tagLongTitle, Genre: "prose", NoFile: true},
		libBook{File: "plain.fb2", First: "Carl", Last: "Plain", Title: "Plain", Genre: "prose"},
	)

	dir := lib.Dir
	if !onWindows {
		// Windows has no "<", ">" or ":" in the name of a file
		dir = filepath.Join(dir, "<b:blue>books")
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return &tagLibrary{
		library: lib,
		Open:    tagTitleBook().write(t, dir, "tags.fb2"),
		Gone:    lib.Path(filepath.Join("<c:red>", "gone.fb2")),
	}
}

// tagGoneMark and tagGoneStatus are what the table shows of the second book
// of newTagLibrary, whose file is gone (#37): the mark in front of the number
// of its row, and what the bottom line puts in front of the text of a cell.
// On Windows its path has a name the system does not take, which is not a
// file that does not exist: the program marks only a file that the system
// says does not exist, so that row has no mark there.
func tagGoneMark() string {
	if onWindows {
		return ""
	}
	return libMarkGone
}

func tagGoneStatus() string {
	if onWindows {
		return ""
	}
	return libStatusGone
}

// The titles of the library of newTagLibrary as a table that is wide enough
// shows them, in its order.
func tagLibraryTitles() string {
	return strings.Join([]string{cut(tagOpenTitle, 25), cut(tagGoneTitle, 25), cut(tagLongTitle, 25), "Plain"}, ", ")
}

// start runs the program on the first book and opens the library.
func (lib *tagLibrary) start(opts Options) (*Session, libraryView) {
	lib.t.Helper()
	opts.Dir, opts.ConfDir = lib.Dir, lib.ConfDir
	s := Start(lib.t, opts, lib.Open)
	s.WaitFor("The only paragraph")
	return s, s.OpenLibrary()
}

// The cells of the table show the text of the record with its tags, cut to
// the width of the column, in the colours of the table.
func TestColourTagsInTheLibraryTable(t *testing.T) {
	lib := newTagLibrary(t)
	s, v := lib.start(Options{Cols: 200, Rows: 24})

	if v.Titles() != tagLibraryTitles() {
		t.Fatalf("the library shows the titles %q, want %q", v.Titles(), tagLibraryTitles())
	}
	for i, want := range [][]string{
		// the open book fits the window: 100%, as in its title (issue #112)
		{"1", tagOpenAuthor, cut(tagOpenTitle, 25), "100%", tagOpenSequenceShown, tagOpenGenre},
		// the books of rows 2 and 3 have no file (see tagGoneMark)
		{tagGoneMark() + "2", cut(tagGoneAuthor, 16), cut(tagGoneTitle, 25), "1%", tagGoneSequence, tagGoneGenre},
		{libMarkGone + "3", "Long, Bob", cut(tagLongTitle, 25), "1%", "", "prose"},
		{"4", "Plain, Carl", "Plain", "1%", "", "prose"},
	} {
		row := v.Rows[i]
		if len(row) <= libColFilePath {
			t.Fatalf("row %d has %d cells, want all columns: %q", i+1, len(row), row)
		}
		for col, cell := range want {
			if row[col] != cell {
				t.Errorf("row %d, column %d is %q, want %q", i+1, col, row[col], cell)
			}
		}
	}
	// the path of a book: a directory with the name of a tag, as much of it
	// as the cell shows
	screen := s.Screen()
	for i, path := range []string{lib.Open, lib.Gone, lib.Path("long.fb2"), lib.Path("plain.fb2")} {
		if got, want := v.Rows[i][libColFilePath], libraryPathCell(screen, libColFilePath, path); got != want {
			t.Errorf("row %d has the path %q, want %q", i+1, got, want)
		}
	}
	if !strings.Contains(lib.Gone, "<c:red>") || onWindows == strings.Contains(lib.Open, "<b:blue>books") {
		t.Errorf("the paths of the test are not what it is about: %q, %q", lib.Open, lib.Gone)
	}
	tagCheckColours(t, s, "the library", 0, 23)

	s.LibraryQuit()
}

// The last column that is on the screen is cut where the table ends. The
// terminal is made narrower by one column at a time, so the cut moves
// through the tags of the titles; at 29 columns the title of the second book
// is cut right after the tag it begins with.
func TestColourTagsInACutLibraryColumn(t *testing.T) {
	lib := newTagLibrary(t)
	s, _ := lib.start(Options{Cols: 46, Rows: 24})

	for cols := 46; cols >= 27; cols-- {
		if cols < 46 {
			s.Resize(cols, 24)
		}
		// The frame, the number of the row with the cell for the mark of a
		// book that is gone, a line, the author and a line are in front of
		// the title; the frame after it. Four books have rows, so there is
		// no scroll bar of the rows (#113).
		width := cols - 22
		var want []string
		for _, title := range []string{tagOpenTitle, tagGoneTitle, tagLongTitle, "Plain"} {
			want = append(want, strings.TrimSpace(cut(title, min(width, 25))))
		}
		v := s.WaitLibrary(fmt.Sprintf("the titles %q at %d columns", want, cols), func(v libraryView) bool {
			return strings.Join(v.Column(libColTitle), "\n") == strings.Join(want, "\n")
		})
		if got, want := v.Column(libColAuthor), []string{tagOpenAuthor, cut(tagGoneAuthor, 16), "Long, Bob", "Plain, Carl"}; strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("at %d columns the authors are %q, want %q", cols, got, want)
		}
		tagCheckColours(t, s, fmt.Sprintf("the library at %d columns", cols), 0, 23)
	}

	s.LibraryQuit()
}

// tagTableCells cuts a line of the table (libraryLines) into its cells, as
// wide as they are on the screen.
func tagTableCells(line string) []string {
	return strings.Split(line, "│")
}

// tableProblem tells what is wrong with the table of the library on a
// screen, or returns "" if every cell that is on the screen, in whatever
// columns the table shows, has the text of its record: as much of it as the
// cell is wide on the screen, the end of it in the column that is aligned
// right, and spaces in the rest of the cell. added is when the first book
// was added to the library.
func (lib *tagLibrary) tableProblem(screen []string, added string) string {
	const colDone, colSequence = 2, 3
	names := []string{"Author", "Title", "Done", "Sequence", "Genre", "Added", "Completed", "FilePath"}
	records := [][]string{
		{tagOpenAuthor, tagOpenTitle, "100%", tagOpenSequenceShown, tagOpenGenre, testsupport.ShownTime(added), "", lib.Open},
		{tagGoneAuthor, tagGoneTitle, "1%", tagGoneSequence, tagGoneGenre, testsupport.ShownTime("2020-01-01T00:00:00Z"), "", lib.Gone},
		{"Long, Bob", tagLongTitle, "1%", "", "prose", testsupport.ShownTime("2020-01-01T00:00:00Z"), "", lib.Path("long.fb2")},
		{"Plain, Carl", "Plain", "1%", "", "prose", testsupport.ShownTime("2020-01-01T00:00:00Z"), "", lib.Path("plain.fb2")},
	}

	text := libraryLines(screen)
	if len(text) < 2+len(records) {
		return "there is no table on the screen"
	}
	header := tagTableCells(text[0])
	if len(header) < 2 {
		return fmt.Sprintf("the header has no columns: %q", text[0])
	}
	first := -1
	for i, name := range names {
		if cut(name, utf8.RuneCountInString(header[1])) == strings.TrimSpace(header[1]) {
			first = i
			break
		}
	}
	if first < 0 || first+len(header)-1 > len(names) {
		return fmt.Sprintf("the header does not begin with a column of the table: %q", text[0])
	}

	for r, record := range records {
		cells := tagTableCells(text[2+r])
		if len(cells) != len(header) {
			return fmt.Sprintf("row %d has %d cells, the header %d: %q", r+1, len(cells), len(header), text[2+r])
		}
		for k := 1; k < len(cells); k++ {
			col := first + k - 1
			width := utf8.RuneCountInString(cells[k])
			if utf8.RuneCountInString(header[k]) != width {
				return fmt.Sprintf("row %d: the cell %q is not as wide as its header %q", r+1, cells[k], header[k])
			}
			want := []rune(record[col])
			pad := strings.Repeat(" ", max(width-len(want), 0))
			switch {
			case col == colDone && len(want) > width:
				want = want[len(want)-width:]
			case col == colDone:
				want = []rune(pad + string(want))
			case col == colSequence:
				shown := libSequenceCell(string(want), width)
				want = []rune(shown + strings.Repeat(" ", max(width-utf8.RuneCountInString(shown), 0)))
			case len(want) > width:
				want = want[:width]
			default:
				want = []rune(string(want) + pad)
			}
			if cells[k] != string(want) {
				return fmt.Sprintf("row %d, column %s is %q, want %q", r+1, names[col], cells[k], string(want))
			}
		}
	}
	return ""
}

// Every cell of the table is right whatever columns are on the screen and
// wherever the table ends: the selected cell is moved through all columns
// and back, which scrolls the table sideways, in terminals of several
// widths.
func TestColourTagsInAScrolledLibraryTable(t *testing.T) {
	lib := newTagLibrary(t)
	s, _ := lib.start(Options{Cols: 62, Rows: 24})
	added := lib.Records()["tags.fb2"].Added
	if added == "" {
		t.Fatal("the book that is open has no record")
	}
	selected := []string{tagOpenAuthor, tagOpenTitle, "100%", tagOpenSequenceShown, tagOpenGenre, testsupport.ShownTime(added), "", lib.Open}

	col := 0
	check := func(cols int) {
		t.Helper()
		problem := ""
		deadline := time.Now().Add(waitTimeout)
		for {
			screen := s.Screen()
			v, ok := parseLibrary(screen)
			switch {
			case !ok:
				problem = "the library is not on the screen"
			case col == len(selected)-1 && v.Status != libPathStatus(selected[col], cols-2):
				problem = fmt.Sprintf("the bottom line is %q, want the path of the first row", v.Status)
			case col < len(selected)-1 && v.Status != strings.TrimSpace(cut(selected[col], cols-2)):
				problem = fmt.Sprintf("the bottom line is %q, want the text of column %d of the first row", v.Status, col+1)
			default:
				problem = lib.tableProblem(screen, added)
			}
			if problem == "" {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("at %d columns, with column %d selected: %s; screen:\n%s", cols, col+1, problem, strings.Join(screen, "\n"))
			}
			time.Sleep(pollInterval)
		}
		tagCheckColours(t, s, fmt.Sprintf("the library at %d columns with column %d selected", cols, col+1), 0, 23)
	}

	for i, cols := range []int{62, 47, 36, 30, 27} {
		if i > 0 {
			s.Resize(cols, 24)
		}
		check(cols)
		// to the last column, or back to the first one
		key, step := "Right", 1
		if col > 0 {
			key, step = "Left", -1
		}
		for range len(selected) - 1 {
			s.Press(key)
			col += step
			check(cols)
		}
	}

	s.LibraryQuit()
}

// What the user types into the filter is in the title of the dialog as it
// was typed. The filter is typed one character at a time: every beginning of
// a tag is a filter, and in a terminal of 40 columns the title is cut from
// the 28th character of the filter on.
func TestColourTagsInTheLibraryFilter(t *testing.T) {
	const cols = 40
	lib := newTagLibrary(t)
	s, _ := lib.start(Options{Cols: cols, Rows: 24})

	const filter = "<c:red><b:blue><t:green><f:yellow><c:>x"
	typed := ""
	for _, c := range filter {
		typed += string(c)
		s.Type(string(c))
		want := tagTitleBar("Book list ["+typed+"]", cols)
		s.waitFor(fmt.Sprintf("the title bar %q", want), func(screen []string) bool {
			return len(screen) > 0 && screen[0] == want
		})
		tagCheckColours(t, s, fmt.Sprintf("the library with the filter %q", typed), 0, 23)

		// the filter is used as it was typed, too: every beginning of
		// "<c:red>" is in three books, and nothing longer in any
		wantRows := 0
		if strings.HasPrefix("<c:red>", typed) {
			wantRows = 3
		}
		s.WaitLibrary(fmt.Sprintf("%d books for the filter %q", wantRows, typed), func(v libraryView) bool {
			return len(v.Rows) == wantRows
		})
	}
	if want := "╔Book list [<c:red><b:blue><t:green>...╗"; s.Screen()[0] != want {
		t.Errorf("the title bar is %q, want %q", s.Screen()[0], want)
	}

	s.Press("C-u")
	// the title has what is left of the line after the frame, the number
	// of the row with the mark of a book that is gone, the author and the
	// lines; the four books have rows, so there is no scroll bar of the rows
	// (#113)
	s.WaitLibraryFilter("", strings.Join([]string{cut(tagOpenTitle, cols-22), cut(tagGoneTitle, cols-22), cut(tagLongTitle, cols-22), "Plain"}, ", "))
	s.LibraryQuit()
}

// The bottom line shows the whole text of the selected cell with its tags,
// or as much of it as the line holds, also after the terminal got another
// size.
func TestColourTagsInTheLibraryBottomLine(t *testing.T) {
	lib := newTagLibrary(t)
	s, _ := lib.start(Options{})
	status := func(want string) {
		t.Helper()
		s.WaitLibraryStatus(want)
		tagCheckColours(t, s, fmt.Sprintf("the library with the bottom line %q", want), 0, 23)
	}

	status(tagOpenAuthor)
	s.Press("Right")
	status(tagOpenTitle)
	// the books of the next two rows have no file
	s.Press("Down")
	status(tagGoneStatus() + tagGoneTitle)

	// a text that is wider than the line
	s.Press("Down")
	status(cut(libStatusGone+tagLongTitle, 78))
	for _, cols := range []int{60, 59, 58, 57, 56, 55, 54, 53, 52, 80} {
		s.Resize(cols, 24)
		status(cut(libStatusGone+tagLongTitle, cols-2))
	}

	s.Press("Up", "Left")
	status(tagGoneStatus() + tagGoneAuthor)
	s.Press("Right", "Right", "Right")
	status(tagGoneStatus() + tagGoneSequence)
	s.Press("Right")
	status(tagGoneStatus() + tagGoneGenre)
	// a path is as long as the temporary directory makes it: the line
	// leaves out as many of its directories as it takes for its 78
	// characters
	s.Press("Right", "Right", "Right")
	status(libPathStatus(tagGoneStatus()+lib.Gone, 78))
	s.Press("Up")
	status(libPathStatus(lib.Open, 78))

	s.LibraryQuit()
}

// A message in the bottom line names a book by its title or by its file,
// tags and all.
func TestColourTagsInALibraryMessage(t *testing.T) {
	lib := newTagLibrary(t)
	s, _ := lib.start(Options{Cols: 200, Rows: 24})

	// the book that is open cannot be removed
	s.Press("DC")
	s.WaitLibraryStatus("'Tags <b:blue> in <c:red>titles' is open in the reader and cannot be removed from the library")
	tagCheckColours(t, s, "the library with a message about a title", 0, 23)

	// the book file of the second record is not there
	s.Press("Down", "Enter")
	v := s.WaitLibrary("the reason in the bottom line", func(v libraryView) bool {
		return strings.HasPrefix(v.Status, "cannot open book: ")
	})
	if !strings.HasSuffix(v.Status, " ("+lib.Gone+")") {
		t.Errorf("the bottom line is %q, want it to end with the name of the file, (%s)", v.Status, lib.Gone)
	}
	tagCheckColours(t, s, "the library with a message about a file", 0, 23)

	// In a line that is too short for the name of the file its directories
	// are left out from the front; what is left is there as it is. (If the
	// reason alone fills the line, as the one of Windows for such a name
	// does, the reason is shortened and the name without its directories is
	// whole.)
	reason := strings.TrimSuffix(v.Status, " ("+lib.Gone+")")
	// The message for the wide line goes first: it stays through a resize,
	// and what the narrower line shows of it could be taken for the new one.
	s.Press("Right")
	s.WaitLibrary("the selected cell in the bottom line", func(v libraryView) bool {
		return v.Status != "" && !strings.HasPrefix(v.Status, "cannot open book: ")
	})
	s.Resize(80, 24)
	s.waitFrame("Book list []", 80, 24)
	s.Press("Enter")
	v = s.WaitLibrary("the reason in a shorter bottom line", func(v libraryView) bool {
		return strings.HasPrefix(v.Status, "cannot open book") && utf8.RuneCountInString(v.Status) <= 78
	})
	if shortest := reason + " (gone.fb2)"; utf8.RuneCountInString(shortest) > 78 {
		if want := shortenedReason(reason, " (gone.fb2)", 78); v.Status != want {
			t.Errorf("the bottom line is %q, want %q", v.Status, want)
		}
	} else {
		shown := strings.TrimSuffix(strings.TrimPrefix(v.Status, reason+" ("), ")")
		if end := strings.TrimPrefix(shown, "..."); !strings.HasSuffix(end, "gone.fb2") || !strings.HasSuffix(lib.Gone, end) {
			t.Errorf("the bottom line names the file as %q, want the end of %q", shown, lib.Gone)
		}
		if !strings.Contains(shown, "<c:red>") {
			t.Errorf("the bottom line names the file as %q, want the directory <c:red> in it", shown)
		}
	}
	tagCheckColours(t, s, "the library with a shortened message about a file", 0, 23)

	s.LibraryQuit()
}

// shortenedReason returns the line of a book that cannot be opened, made of
// message ("cannot open book: REASON") and nameEnd (" (FILE)"), as a bottom
// line of width characters that is too short for both shows it: the reason
// is cut after the last word that leaves room for "..." and the name, with
// the punctuation after that word, and left out if fewer than 12 characters
// of it are left.
func shortenedReason(message, nameEnd string, width int) string {
	const start = "cannot open book"
	reason := strings.TrimPrefix(message, start+": ")
	room := width - utf8.RuneCountInString(start+": "+nameEnd) - len("...")

	kept := ""
	for i, r := range reason {
		if r == ' ' && utf8.RuneCountInString(reason[:i]) <= room {
			kept = reason[:i]
		}
	}
	kept = strings.TrimRight(kept, ",;:.")
	if utf8.RuneCountInString(kept) < 12 {
		return start + nameEnd
	}
	return start + ": " + kept + "..." + nameEnd
}

// The delete confirmation shows the title of the book with its tags, and in
// a colour of its own: that colour is a tag of the program, and still works.
func TestColourTagsInTheConfirmation(t *testing.T) {
	const title = "a <c:red> b < c <b:blue>d"
	lib := newLibrary(t,
		libBook{File: "tags.fb2", First: "Ann", Last: "Aaa", Title: title, NoFile: true},
		libBook{File: "plain.fb2", First: "Carl", Last: "Plain", Title: "Plain", Genre: "prose"},
	)
	s := lib.Start("plain.fb2", Options{})
	s.OpenLibrary()

	s.Press("DC")
	const question = "Information about book '" + title + "' will be"
	s.WaitFor("Remove book")
	s.WaitFor(question)

	found := false
	for _, cells := range readerCells(s) {
		var row strings.Builder
		for _, c := range cells {
			row.WriteRune(c.Char)
		}
		at := strings.Index(row.String(), question)
		if at < 0 {
			continue
		}
		found = true
		at = utf8.RuneCountInString(row.String()[:at])
		// the title and its quotes
		first := at + len("Information about book ")
		last := first + len(title) + 1
		for x := at; x < at+len(question); x++ {
			cell := cells[x]
			if cell.Char == ' ' {
				// the Windows console does not tell the text colour of
				// an empty cell
				continue
			}
			if inTitle := x >= first && x <= last; inTitle != (cell.Fg == 32) || (!inTitle && cell.Fg != 39) || cell.Bg != 49 {
				t.Fatalf("column %d (%q) of the question has the colours %d on %d; want the title with its quotes, columns %d to %d, in green (32) and the rest in the terminal's own colours",
					x+1, cell.Char, cell.Fg, cell.Bg, first+1, last+1)
			}
		}
	}
	if !found {
		t.Errorf("the question is not in one row of the screen:\n%s", strings.Join(s.Screen(), "\n"))
	}

	s.Press("Escape")
	s.WaitGone("Remove book")
	s.LibraryQuit()
}

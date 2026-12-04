//go:build terminal

package termtest

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/harleypig/termreader/internal/app"
	"github.com/harleypig/termreader/internal/common"
	"github.com/harleypig/termreader/internal/db"
	"golang.org/x/text/cases"
)

// Helpers for the tests of the library dialog (F2). Every test starts from a
// library that is written to disk before the program starts, so the list on
// the screen is known.

// libBook is one book of a prepared library: a book file and its record.
type libBook struct {
	// File is the name of the book file in the directory of the library. It
	// is also how the tests name the book.
	File string

	// What the FB2 file says about the book, and the record too.
	First, Last, Title, Sequence, Genre string
	// Language is the language of the book file and of the record; en if
	// empty. NoLanguage leaves it out of both: a book that gives none.
	Language   string
	NoLanguage bool
	// SeqNumber is the number of the book in its series; 1 if zero. It is in
	// the book file, and in the record only if NumberInRecord is set: without
	// it the record is one of a version that did not keep the number, and
	// gets it when its book is opened.
	SeqNumber      int
	NumberInRecord bool

	// The progress and the dates of the record. LineTotal 0 means "as many
	// lines as the book has" (libBookLines).
	LineLast, LineTotal int
	Added, Completed    string

	// NoFile leaves the book file out: a record of a book that has vanished.
	NoFile bool
}

// libBookParagraphs is the number of paragraphs of a generated book, and
// libBookLines the number of lines the reader shows for it at any width the
// tests use: the title page (author, title and an empty line) and then every
// paragraph on a line of its own.
const (
	libBookParagraphs = 60
	libBookLines      = libBookParagraphs + 3
)

// library is a prepared library on disk.
type library struct {
	t *testing.T
	// Dir holds the book files, ConfDir the settings and the records.
	Dir, ConfDir string
}

// newLibrary writes the book files and the records of a library. Without
// books nothing is written at all: the program has never run.
//
// The directory is not t.TempDir(): that has the name of the test in it, and
// the filter of the library looks at the whole path of a book, so the words
// of a test name would match every book. This one has only digits in its
// name. The temporary directory of the system can still have the words of a
// filter in its name; Session.LibraryShows takes that into account.
func newLibrary(t *testing.T, books ...libBook) *library {
	t.Helper()
	dir, err := os.MkdirTemp("", "tf-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })

	lib := &library{t: t, Dir: dir, ConfDir: filepath.Join(dir, "conf")}
	for i, b := range books {
		if b.LineTotal == 0 {
			b.LineTotal = libBookLines
		}
		if b.Added == "" {
			b.Added = "2020-01-01T00:00:00Z"
		}
		b.Language = b.language()
		if !b.NoFile {
			lib.AddFile(b)
		}

		id := fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1)
		record := libraryRecord{
			FilePath: lib.Path(b.File), Id: id,
			Added: b.Added, Completed: b.Completed,
			LineLast: b.LineLast, LineTotal: b.LineTotal,
			FirstName: b.First, LastName: b.Last, Title: b.Title,
			Sequence: b.Sequence, Language: b.Language, Genre: b.Genre,
		}
		if b.NumberInRecord && b.Sequence != "" {
			record.SequenceNumber = fmt.Sprint(max(b.SeqNumber, 1))
		}
		data, err := json.MarshalIndent(record, "", "\t")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(lib.recordsDir(), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(lib.recordsDir(), id+".json"), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return lib
}

// language returns the language the book gives (see libBook.Language).
func (b libBook) language() string {
	if b.NoLanguage {
		return ""
	}
	if b.Language == "" {
		return "en"
	}
	return b.Language
}

func (lib *library) recordsDir() string {
	return filepath.Join(lib.ConfDir, "book.db", "books")
}

// Path returns the full name of a book file of the library.
func (lib *library) Path(file string) string {
	return filepath.Join(lib.Dir, file)
}

// AddFile writes a book file without a record and returns its path.
func (lib *library) AddFile(b libBook) string {
	lib.t.Helper()
	if err := os.WriteFile(lib.Path(b.File), []byte(libraryFB2(b)), 0o644); err != nil {
		lib.t.Fatal(err)
	}
	return lib.Path(b.File)
}

// Start runs the program on a book file of the library, in a terminal of
// 80x24 unless the options say otherwise, and waits for the reader. The
// reader keeps to one page: the tests of the library run in terminals wide
// enough for two (#121), and the titles they wait for are those of one.
func (lib *library) Start(file string, opts Options) *Session {
	lib.t.Helper()
	opts.Dir, opts.ConfDir = lib.Dir, lib.ConfDir
	s := Start(lib.t, opts, "-o", "readerPages=one", lib.Path(file))
	s.WaitTitle("/" + fmt.Sprint(libBookLines) + "] ")
	return s
}

// libraryRecord is a record file of the library, with the fields in the
// order the program writes them.
type libraryRecord struct {
	FilePath  string
	Id        string
	Added     string
	Completed string
	LineLast  int
	LineTotal int
	FirstName string
	LastName  string
	Title     string
	Sequence  string
	// SequenceNumber is not written when it is empty, as the program does.
	SequenceNumber string `json:",omitempty"`
	Language       string
	Genre          string

	// fileName is the name of the record file.
	fileName string
}

// Records reads the records that are on disk now, by the file name of their
// book (the last part of FilePath).
func (lib *library) Records() map[string]libraryRecord {
	lib.t.Helper()
	records := map[string]libraryRecord{}
	entries, err := os.ReadDir(lib.recordsDir())
	if err != nil {
		return records
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(lib.recordsDir(), e.Name()))
		if err != nil {
			lib.t.Fatal(err)
		}
		var r libraryRecord
		if err := json.Unmarshal(data, &r); err != nil {
			lib.t.Fatalf("record %s: %v\n%s", e.Name(), err, data)
		}
		r.fileName = e.Name()
		records[filepath.Base(r.FilePath)] = r
	}
	return records
}

// RecordFiles returns the book file names the library has records for, in
// alphabetical order and joined with spaces.
func (lib *library) RecordFiles() string {
	lib.t.Helper()
	var names []string
	for name := range lib.Records() {
		names = append(names, name)
	}
	// few names: a simple sort keeps the imports short
	for i := range names {
		for j := i + 1; j < len(names); j++ {
			if names[j] < names[i] {
				names[i], names[j] = names[j], names[i]
			}
		}
	}
	return strings.Join(names, " ")
}

// libraryFB2 generates a small FB2 book: a title page and libBookParagraphs
// short paragraphs, each of which fits on one line of the terminal together
// with its indent, also in the smallest terminal, so that the book has
// libBookLines lines.
func libraryFB2(b libBook) string {
	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<FictionBook xmlns="http://www.gribuser.ru/xml/fictionbook/2.0">
  <description>
    <title-info>
`)
	fmt.Fprintf(&sb, "      <genre>%s</genre>\n", b.Genre)
	fmt.Fprintf(&sb, "      <author><first-name>%s</first-name><last-name>%s</last-name></author>\n", b.First, b.Last)
	fmt.Fprintf(&sb, "      <book-title>%s</book-title>\n", b.Title)
	if language := b.language(); language != "" {
		fmt.Fprintf(&sb, "      <lang>%s</lang>\n", language)
	}
	if b.Sequence != "" {
		fmt.Fprintf(&sb, "      <sequence name=\"%s\" number=\"%d\"/>\n", b.Sequence, max(b.SeqNumber, 1))
	}
	sb.WriteString("    </title-info>\n  </description>\n  <body>\n")
	fmt.Fprintf(&sb, "    <title><p>%s %s</p><p>%s</p></title>\n    <section>\n", b.First, b.Last, b.Title)
	for i := 1; i <= libBookParagraphs; i++ {
		fmt.Fprintf(&sb, "      <p>%s, part %d.</p>\n", b.Title, i)
	}
	sb.WriteString("    </section>\n  </body>\n</FictionBook>\n")
	return sb.String()
}

// libraryDone is the text of the Done column for a record: the line the book
// was left at (from 0 in the record, counted from 1 here) as a percentage of
// its lines, rounded down. It is the percent of the reader's title; see
// TestLibraryDoneAgreesWithReader.
func libraryDone(lineLast, lineTotal int) string {
	return fmt.Sprintf("%d%%", (lineLast+1)*100/lineTotal)
}

// The columns of the library table, as indexes into a row of libraryView.
// They hold only while the table is not scrolled sideways.
const (
	libColNumber = iota
	libColAuthor
	libColTitle
	libColDone
	libColSequence
	libColGenre
	libColLanguage
	libColAdded
	libColCompleted
	libColFilePath
)

// libWideCols is a terminal wide enough for every column of the table in
// full, whichever is selected: their widths and the lines between them, as
// the program has them, and ten cells for the numbers of the rows with the
// line after them, the scroll bar of the rows and the frame, with room to
// spare.
var libWideCols = func() int {
	columns := app.LibraryColumns()
	width := len(columns) - 1
	for _, column := range columns {
		width += column.Width
	}
	return width + 10
}()

// libTitleWidth is the width of the Title column, as the program has it.
var libTitleWidth = app.LibraryColumns()[slices.IndexFunc(app.LibraryColumns(), func(c app.LibraryColumn) bool {
	return c.Field == common.FIELD_TITLE
})].Width

// libSequenceCell returns what a cell of the Sequence column that is width
// characters wide shows of a text: the text if it fits; if not, the
// beginning of the name of the series, "…" and the number, which is kept
// whole (#36). The number is what follows the last " #"; the texts of the
// tests have no " #" in a name. If the number alone fills the cell, the cell
// shows as much of the end of the text as fits.
func libSequenceCell(text string, width int) string {
	runes := []rune(text)
	if len(runes) <= width {
		return text
	}
	at := strings.LastIndex(text, " #")
	if at < 0 {
		return string(runes[:width])
	}
	end := []rune(text[at:])
	head := width - len(end) - 1
	if head < 1 {
		return string(runes[len(runes)-width:])
	}
	return strings.TrimRight(string([]rune(text[:at])[:head]), " ") + "…" + string(end)
}

// What the table shows of a book whose file is gone (#37): the mark in front
// of the number of its row, and what the bottom line puts in front of the
// text of a cell of that row.
const (
	libMarkGone   = "!"
	libStatusGone = "[file not found] "
)

// libPathStatus returns what the line under the table, width cells wide,
// shows of a text with a path in it: the path without as many of its
// directories as it takes, as the program shortens it (app.ShortenPaths),
// and of that as much as the line holds.
func libPathStatus(text string, width int) string {
	return cut(app.ShortenPaths(text, width), width)
}

// The marks the table draws at the right end of the header of a sorted column.
const (
	libMarkAscending  = "▲"
	libMarkDescending = "▼"
)

// libraryView is the library dialog as it is on the screen.
type libraryView struct {
	// Title is the title of the dialog: "Book list [filter]".
	Title string
	// Header holds the column headers that are visible, the "#" first.
	Header []string
	// Rows holds the cells of every visible book, the row number first.
	// A text that is wider than its column is cut by the program.
	Rows [][]string
	// Status is the line at the bottom: the full text of the selected cell,
	// or a message.
	Status string
}

// libraryLines returns the lines of the library inside its frame, the table
// and the line under it, as wide as the screen has them: without the scroll
// bar of the rows if the table has one (#113), so that every line of the
// table ends with its last cell.
//
// The bar, if it is there, is the last character of every line of the
// table; under the names of the columns it is the track or the mark, where a
// table without it has its line. The names alone do not tell: the mark of a
// column sorted in ascending order looks like the arrow of the bar.
func libraryLines(screen []string) []string {
	if len(screen) < 3 {
		return nil
	}
	lines := make([]string, 0, len(screen)-2)
	for _, line := range screen[1 : len(screen)-1] {
		line = strings.TrimPrefix(line, "║")
		lines = append(lines, strings.TrimSuffix(line, "║"))
	}
	if len(lines) < 2 || strings.HasSuffix(strings.TrimRight(lines[1], " "), "─") {
		return lines
	}
	for i := range lines[:len(lines)-1] {
		if r := []rune(lines[i]); len(r) > 0 {
			lines[i] = string(r[:len(r)-1])
		}
	}
	return lines
}

// libraryCells cuts a line of the table (libraryLines) into its cells.
func libraryCells(line string) []string {
	cells := strings.Split(line, "│")
	for i, c := range cells {
		cells[i] = strings.TrimSpace(c)
	}
	return cells
}

// parseLibrary reads the library dialog from a screen. ok is false if the
// dialog is not on the screen, or not on top of it.
func parseLibrary(screen []string) (view libraryView, ok bool) {
	// only the window on top has a double frame
	if len(screen) == 0 || !strings.HasPrefix(screen[0], "╔") {
		return view, false
	}
	title := titleOf(screen)
	if !strings.HasPrefix(title, "Book list [") {
		return view, false
	}
	// header, line, books..., the scroll bar of the columns if the table
	// has it, status
	text := libraryLines(screen)
	if len(text) < 4 || !strings.HasPrefix(text[1], "─") {
		return view, false
	}
	view.Title = title
	view.Header = libraryCells(text[0])
	// a column of which only the line in front of it is on the screen
	if last := len(view.Header) - 1; last > 0 && view.Header[last] == "" {
		view.Header = view.Header[:last]
	}
	// the scroll bar of the columns has no line between two columns
	for _, line := range text[2 : len(text)-1] {
		if strings.Contains(line, "│") {
			view.Rows = append(view.Rows, libraryCells(line))
		}
	}
	view.Status = strings.TrimSpace(text[len(text)-1])
	return view, true
}

// Column returns one column of the visible books (see the libCol constants).
func (v libraryView) Column(col int) []string {
	var cells []string
	for _, row := range v.Rows {
		if col < len(row) {
			cells = append(cells, row[col])
		} else {
			cells = append(cells, "")
		}
	}
	return cells
}

// Titles returns the Title column joined with ", ": the books in the order
// of the screen. It is "" for an empty list.
func (v libraryView) Titles() string {
	return strings.Join(v.Column(libColTitle), ", ")
}

// Row returns the cells of the book with this title, or nil.
func (v libraryView) Row(title string) []string {
	for _, row := range v.Rows {
		if libColTitle < len(row) && row[libColTitle] == title {
			return row
		}
	}
	return nil
}

// WaitLibrary waits until the library dialog is on top of the screen and ok,
// if it is not nil, holds for it.
func (s *Session) WaitLibrary(what string, ok func(v libraryView) bool) libraryView {
	s.t.Helper()
	var view libraryView
	s.waitFor("the library: "+what, func(screen []string) bool {
		v, parsed := parseLibrary(screen)
		if !parsed || (ok != nil && !ok(v)) {
			return false
		}
		view = v
		return true
	})
	return view
}

// OpenLibrary presses F2 in the reader and waits for the dialog.
func (s *Session) OpenLibrary() libraryView {
	s.t.Helper()
	s.Press("F2")
	return s.WaitLibrary("open", nil)
}

// WaitLibraryTitles waits until the Title column of the library shows
// exactly these books in this order (see libraryView.Titles and
// Session.LibraryShows).
func (s *Session) WaitLibraryTitles(want string) libraryView {
	s.t.Helper()
	return s.WaitLibrary(fmt.Sprintf("the titles %q", want), func(v libraryView) bool {
		return s.LibraryShows(v, want)
	})
}

// LibraryShows reports whether the library on the screen shows the books of
// want, in this order (see libraryView.Titles), and no others.
//
// With a filter, it also takes the books whose path holds the filter, which
// the program must show too. The filter looks at the whole path of a book
// (issue #59), and the path begins with the temporary directory of the
// system, whose name the test does not choose: the test writes want for the
// books its words are in, and the name of that directory can hold a filter
// of a test ("le" is in "harleypig"). Such a book has the place in the list
// that the order of the library gives it (libraryOrder). Where there is
// none, this is the exact comparison.
func (s *Session) LibraryShows(v libraryView, want string) bool {
	filter := strings.TrimSuffix(strings.TrimPrefix(v.Title, "Book list ["), "]")
	if filter == "" {
		return v.Titles() == want
	}

	split := func(titles string) []string {
		if titles == "" {
			return nil
		}
		return strings.Split(titles, ", ")
	}
	wanted := split(want)
	required := map[string]bool{}
	for _, title := range wanted {
		required[title] = true
	}
	// letter case folded fully, as the filter of the program folds it
	fold := cases.Fold()
	lib := &library{t: s.t, Dir: s.Dir, ConfDir: s.ConfDir}
	for _, r := range lib.Records() {
		if strings.Contains(fold.String(r.FilePath), fold.String(filter)) {
			// as the Title column shows it
			required[cut(r.Title, libTitleWidth)] = true
		}
	}

	shown := split(v.Titles())
	var inOrder []string
	for i, title := range shown {
		if !required[title] || slices.Contains(shown[:i], title) {
			return false
		}
		if slices.Contains(wanted, title) {
			inOrder = append(inOrder, title)
		}
	}
	if len(shown) != len(required) || strings.Join(inOrder, ", ") != want {
		return false
	}
	return len(required) == len(wanted) || v.Titles() == s.libraryOrder(v, filter)
}

// libraryOrder returns the titles of the books the library shows with this
// filter, in the order it shows them in, sorted as the header of the view
// says: read from the records on disk by the library code of the program
// (db.FileDb). Only the place of a book that LibraryShows cannot know from
// the words of the test is taken from it.
func (s *Session) libraryOrder(v libraryView, filter string) string {
	s.t.Helper()
	d, err := db.InitDb(s.ConfDir)
	var skipped *db.SkippedRecordsError
	if err != nil && !errors.As(err, &skipped) {
		s.t.Fatal(err)
	}

	field, asc := common.FIELD_AUTHOR, true
	for _, name := range v.Header {
		for _, column := range app.LibraryColumns() {
			switch name {
			case column.Title + libMarkAscending:
				field, asc = column.Field, true
			case column.Title + libMarkDescending:
				field, asc = column.Field, false
			}
		}
	}
	d.SetSortMode(field, asc)
	d.SetFilter(filter)

	var titles []string
	for _, b := range d.FilteredBooks() {
		titles = append(titles, cut(b.Title, libTitleWidth))
	}
	return strings.Join(titles, ", ")
}

// libraryCellWidths returns how wide each cell of the header of the library
// table is on the screen: the most that a cell of that column shows.
func libraryCellWidths(screen []string) []int {
	text := libraryLines(screen)
	if len(text) == 0 {
		return nil
	}
	var widths []int
	for _, cell := range tagTableCells(text[0]) {
		widths = append(widths, utf8.RuneCountInString(cell))
	}
	return widths
}

// libraryPathCell returns what the cell of the visible column col shows of
// path on the screen: the path, cut where the cell ends. The path of a book
// begins with the temporary directory of the system, which can be long (on
// macOS it always is), so where it is cut is not known before.
func libraryPathCell(screen []string, col int, path string) string {
	if widths := libraryCellWidths(screen); col < len(widths) {
		return cut(path, widths[col])
	}
	return path
}

// WaitLibraryStatus waits until the bottom line of the library is this.
func (s *Session) WaitLibraryStatus(want string) libraryView {
	s.t.Helper()
	return s.WaitLibrary(fmt.Sprintf("the bottom line %q", want), func(v libraryView) bool {
		return v.Status == want
	})
}

// WaitLibraryFilter waits until the library shows this filter in its title
// and exactly these books (see libraryView.Titles and Session.LibraryShows).
func (s *Session) WaitLibraryFilter(filter, titles string) libraryView {
	s.t.Helper()
	want := "Book list [" + filter + "]"
	return s.WaitLibrary(fmt.Sprintf("the title %q and the books %q", want, titles), func(v libraryView) bool {
		return v.Title == want && s.LibraryShows(v, titles)
	})
}

var librarySGR = regexp.MustCompile("\x1b\\[[0-9;]*m")
var libraryReverse = regexp.MustCompile("\x1b\\[(?:[0-9;]*;)?7m")

// LibrarySelected finds the selected cell of the library table: the program
// draws it in reverse video, which the plain text of the screen does not
// show. It returns the number of its row as it is on the screen and its text
// (cut to the column); ok is false if no cell is selected. It must not be
// used while the confirmation dialog is open: the button that has the focus
// is in reverse video as well.
func (s *Session) LibrarySelected() (row, cell string, ok bool) {
	s.t.Helper()
	for _, line := range strings.Split(s.Colours(), "\n") {
		loc := libraryReverse.FindStringIndex(line)
		if loc == nil {
			continue
		}
		cell = line[loc[1]:]
		if end := strings.Index(cell, "\x1b["); end >= 0 {
			cell = cell[:end]
		}
		plain := strings.TrimLeft(librarySGR.ReplaceAllString(line, ""), "║")
		return strings.TrimSpace(strings.Split(plain, "│")[0]), strings.TrimSpace(cell), true
	}
	return "", "", false
}

// WaitLibrarySelected waits until the selected cell is in this row of the
// screen and has this text.
func (s *Session) WaitLibrarySelected(wantRow, wantCell string) {
	s.t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for {
		row, cell, ok := s.LibrarySelected()
		if ok && row == wantRow && cell == wantCell {
			return
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("selected cell = row %q %q (selected: %v), want row %q %q; screen:\n%s",
				row, cell, ok, wantRow, wantCell, strings.Join(s.Screen(), "\n"))
		}
		time.Sleep(pollInterval)
	}
}

// librarySettle is how long a test watches the screen to see that something
// did NOT happen.
const librarySettle = 400 * time.Millisecond

// LibraryUnchanged fails the test if, for a short while, the program ends or
// the screen becomes different from before.
//
// A key that changes nothing writes nothing to the terminal: the display
// sends only what differs from what is on the screen.
func (s *Session) LibraryUnchanged(before []string) {
	s.t.Helper()
	want := strings.Join(before, "\n")
	deadline := time.Now().Add(librarySettle)
	for time.Now().Before(deadline) {
		if !s.Running() {
			s.t.Fatalf("the program ended; standard error:\n%s", s.Stderr())
		}
		if now := strings.Join(s.Screen(), "\n"); now != want {
			s.t.Fatalf("the screen changed; it was:\n%s\nand is now:\n%s", want, now)
		}
		time.Sleep(pollInterval)
	}
}

// WaitLibraryScreen waits until the screen is exactly as it was before.
func (s *Session) WaitLibraryScreen(before []string) {
	s.t.Helper()
	want := strings.Join(before, "\n")
	s.waitFor("the screen to be as it was:\n"+want, func(screen []string) bool {
		return strings.Join(screen, "\n") == want
	})
}

// LibraryQuit ends the program and checks that it ended well and silently.
func (s *Session) LibraryQuit() {
	s.t.Helper()
	if code := s.Quit(); code != 0 {
		s.t.Errorf("exit code = %d, want 0", code)
	}
	if stderr := s.Stderr(); stderr != "" {
		s.t.Errorf("standard error is not empty:\n%s", stderr)
	}
}

// libraryStandardBooks is the library most tests use. The books are chosen
// so that every column puts them in an order of its own, and so that the
// filter tests have a word that is in one field of one book only. All words
// start with a capital letter or all with a small one within a column:
// sorting is by bytes (issue #37).
//
// In the default order (author, title, sequence):
//
//	# Author            Title          Sequence  Genre    Lang            line  Added  Completed  file
//	1 Asimov, Isaac     Foundation     Trantor   sf       en              31    2023              found.fb2
//	2 Bronte, Charlotte Villette                 romance  fr              62    2020   2020       zzz.fb2
//	3 Dickens, Charles  Bleak House    Chancery  prose    en-GB-oxendict  0     2022              bleak.fb2
//	4 Tolstoy, Leo      Anna Karenina  Russia    drama    ru              16    2024   2019       anna.fb2
//	5 Tolstoy, Leo      War and Peace  Epics     history                  6     2021              peace.fb2
//
// Foundation was added by an earlier version, which saved the time with the
// local offset; the others have it in UTC. War and Peace gives no language.
func libraryStandardBooks() []libBook {
	return []libBook{
		{File: "peace.fb2", First: "Leo", Last: "Tolstoy", Title: "War and Peace", Sequence: "Epics", Genre: "history",
			NoLanguage: true, LineLast: 6, Added: "2021-05-05T10:00:00Z"},
		{File: "found.fb2", First: "Isaac", Last: "Asimov", Title: "Foundation", Sequence: "Trantor", Genre: "sf",
			LineLast: 31, Added: "2023-03-03T03:00:00-07:00"},
		{File: "bleak.fb2", First: "Charles", Last: "Dickens", Title: "Bleak House", Sequence: "Chancery", Genre: "prose",
			Language: "en-GB-oxendict", LineLast: 0, Added: "2022-02-02T10:00:00Z"},
		{File: "zzz.fb2", First: "Charlotte", Last: "Bronte", Title: "Villette", Sequence: "", Genre: "romance",
			Language: "fr", LineLast: libBookLines - 1, Added: "2020-04-04T10:00:00Z", Completed: "2020-06-06T10:00:00Z"},
		{File: "anna.fb2", First: "Leo", Last: "Tolstoy", Title: "Anna Karenina", Sequence: "Russia", Genre: "drama",
			Language: "ru", LineLast: 16, Added: "2024-01-01T10:00:00Z", Completed: "2019-09-09T10:00:00Z"},
	}
}

const (
	// The titles of the standard library in the default order.
	libraryStandardOrder = "Foundation, Villette, Bleak House, Anna Karenina, War and Peace"
	// The record files of the standard library (see library.RecordFiles).
	libraryStandardFiles = "anna.fb2 bleak.fb2 found.fb2 peace.fb2 zzz.fb2"

	// The title of the reader for books of the standard library at the
	// position of their record.
	libraryFoundationTitle = "[50%] [32/63] I.Asimov - Foundation"
	libraryAnnaTitle       = "[26%] [17/63] L.Tolstoy - Anna Karenina"
	libraryBleakTitle      = "[1%] [1/63] C.Dickens - Bleak House"
)

// libraryVilletteTitle is the title of the reader for Villette in a terminal
// of 80x24: its record is at its last line, past the last position of the
// book, so the reader opens it at the last position (#227).
var libraryVilletteTitle = positionIn(lastPosition(libBookLines, goldenRows, 1, defaultEndSpace), libBookLines, goldenRows) +
	" C.Bronte - Villette"

// libraryExtraBook is a book that is not in the standard library: the one to
// read when the open book must be new to the library. It is added to the
// library when it is opened, between Dickens and Tolstoy in the default
// order.
func libraryExtraBook() libBook {
	return libBook{File: "extra.fb2", First: "Mary", Last: "Shelley", Title: "Frankenstein", Genre: "horror"}
}

// startStandardLibrary starts the program on Foundation of the standard
// library and opens the library dialog.
func startStandardLibrary(t *testing.T, opts Options) (*library, *Session) {
	t.Helper()
	lib := newLibrary(t, libraryStandardBooks()...)
	s := lib.Start("found.fb2", opts)
	s.WaitTitle(libraryFoundationTitle)
	if v := s.OpenLibrary(); v.Titles() != libraryStandardOrder {
		t.Fatalf("the library shows %q, want %q", v.Titles(), libraryStandardOrder)
	}
	return lib, s
}

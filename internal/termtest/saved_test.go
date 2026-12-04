//go:build terminal

package termtest

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/harleypig/termreader/internal/fb2text"
	"github.com/harleypig/termreader/internal/testsupport"
)

// What the reader leaves on disk: the last file and the library.

// expectRecentTime checks that a time stamp of a library record is a time
// that fits this test run.
func expectRecentTime(t *testing.T, what, stamp string, notBefore time.Time) {
	t.Helper()
	at, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		t.Errorf("%s = %q, want a time like 2006-01-02T15:04:05Z07:00", what, stamp)
		return
	}
	// the time stamp has no fractions of a second
	if at.Before(notBefore.Add(-time.Second)) || at.After(time.Now().Add(time.Second)) {
		t.Errorf("%s = %s, want a time during this test, which started at %s", what, stamp, notBefore.Format(time.RFC3339))
	}
}

func TestSavedLastFileAndLibraryRecord(t *testing.T) {
	started := time.Now()
	dir := t.TempDir()
	book := Book(t, dir, "english.fb2")
	s := Start(t, Options{Dir: dir}, book)
	s.WaitTitle(sampleTitle)
	s.Press("Down", "Down", "Down")
	s.WaitTitle(position(3, goldenLines))
	if code := s.Quit(); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}

	// The last file: the book, the line at the top of the window counted
	// from 0, the number of lines, and the place in the book (#118).
	data, err := os.ReadFile(filepath.Join(s.ConfDir, "last"))
	if err != nil {
		t.Fatal(err)
	}
	if want := goldenLastFile(t, book, 3); string(data) != want {
		t.Errorf("last file = %q, want %q", data, want)
	}

	// The library record: the same position, and the description of the
	// book.
	record := OnlySavedRecord(t, s.ConfDir)
	want := SavedRecord{
		FilePath: book, LineLast: 3, LineTotal: goldenLines,
		FirstName: "Jane", LastName: "Doe", Title: "The Golden Sample",
		Sequence: "Samples", Language: "en", Genre: "sf_history",
		// compared apart
		Id: record.Id, Added: record.Added,
	}
	if record != want {
		t.Errorf("library record =\n%+v, want\n%+v", record, want)
	}
	if record.Id == "" {
		t.Errorf("the library record has no ID")
	}
	expectRecentTime(t, "Added", record.Added, started)

	// Nothing else is left behind: no temporary files, no settings file but
	// the one Start wrote, as Start wrote it.
	if data, err := os.ReadFile(filepath.Join(s.ConfDir, "termreader.conf")); err != nil || string(data) != unspacedConf {
		t.Errorf("the settings file Start wrote = %q (%v), want %q", data, err, unspacedConf)
	}
	for _, d := range []string{s.ConfDir, filepath.Join(s.ConfDir, "book.db"), filepath.Join(s.ConfDir, "book.db", "books")} {
		entries, err := os.ReadDir(d)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if name := e.Name(); name != "last" && name != "book.db" && name != "books" && name != record.Id+".json" &&
				(d != s.ConfDir || name != "termreader.conf") {
				t.Errorf("unexpected file %s in %s", name, d)
			}
		}
	}
}

func TestSavedWithTheLibraryOff(t *testing.T) {
	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf")
	book := Book(t, dir, "english.fb2")
	testsupport.WriteFile(t, filepath.Join(confDir, "termreader.conf"), []byte("# no library\nuseDb = 0\n"))

	s := Start(t, Options{Dir: dir, ConfDir: confDir}, book)
	s.WaitTitle(sampleTitle)

	// F2 does nothing: the next key still goes to the reader, and no
	// library is on the screen.
	s.Press("F2", "Down", "Down")
	screen := strings.Join(s.WaitTitle(goldenTitle(2)), "\n")
	if strings.Contains(screen, "Book list") || strings.Contains(screen, "FilePath") {
		t.Errorf("F2 opened the library although it is off:\n%s", screen)
	}

	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stderr := s.Stderr(); stderr != "" {
		t.Errorf("standard error is not empty:\n%s", stderr)
	}
	if gotBook, line, total := s.LastFile(); gotBook != book || line != 2 || total != goldenLines {
		t.Errorf("last file = %q %d/%d, want %q 2/%d", gotBook, line, total, book, goldenLines)
	}
	if records := s.LibraryRecords(); len(records) != 0 {
		t.Errorf("library records = %v, want none: the library is off", records)
	}
	expectNoDir(t, filepath.Join(confDir, "book.db"))

	// The last file alone brings the reader back to the line.
	again := Start(t, Options{Dir: dir, ConfDir: confDir})
	again.WaitTitle(goldenTitle(2))
	if code := again.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	expectNoDir(t, filepath.Join(confDir, "book.db"))
}

// With the library off, a library that is there from earlier is not touched.
func TestSavedWithTheLibraryOffKeepsAnOldLibrary(t *testing.T) {
	dir := t.TempDir()
	book := Book(t, dir, "english.fb2")

	first := Start(t, Options{Dir: dir}, book)
	first.WaitTitle(sampleTitle)
	first.Press("Down")
	first.WaitTitle(goldenPosition(1))
	if code := first.Quit(); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	before := OnlySavedRecord(t, first.ConfDir)

	testsupport.WriteFile(t, filepath.Join(first.ConfDir, "termreader.conf"), []byte("useDb = 0\n"))
	second := Start(t, Options{Dir: dir, ConfDir: first.ConfDir})
	second.WaitTitle(goldenPosition(1))
	second.Press("Down", "Down")
	second.WaitTitle(goldenPosition(3))
	if code := second.Quit(); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}

	if _, line, _ := second.LastFile(); line != 3 {
		t.Errorf("line in the last file = %d, want 3", line)
	}
	if after := OnlySavedRecord(t, first.ConfDir); after != before {
		t.Errorf("the library record changed although the library is off:\n%+v, was\n%+v", after, before)
	}
}

func TestSavedCompletedIsSetAtTheLastLine(t *testing.T) {
	started := time.Now()
	dir := t.TempDir()
	book := Book(t, dir, "english.fb2")

	// Not at the end: the last line is one row below the screen, so the
	// book is not completed.
	before := goldenLines - goldenRows - 1
	first := Start(t, Options{Dir: dir}, book)
	first.WaitTitle(sampleTitle)
	for range before {
		first.Press("Down")
	}
	first.WaitTitle(goldenTitle(before))
	if code := first.Quit(); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if record := OnlySavedRecord(t, first.ConfDir); record.Completed != "" {
		t.Errorf("Completed = %q at line %d of %d, want it empty", record.Completed, before+1, goldenLines)
	}

	// End shows the last page (#112, #227): the last line is on the screen,
	// the book is completed, and the line saved is the one at the top.
	lastPage := goldenLastPosition
	second := Start(t, Options{Dir: dir, ConfDir: first.ConfDir})
	second.WaitTitle(goldenTitle(before))
	second.Press("End")
	second.WaitTitle(goldenTitle(lastPage))
	if code := second.Quit(); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	record := OnlySavedRecord(t, first.ConfDir)
	if record.LineLast != lastPage || record.LineTotal != goldenLines {
		t.Errorf("library record is at %d/%d, want %d/%d", record.LineLast, record.LineTotal, lastPage, goldenLines)
	}
	expectRecentTime(t, "Completed", record.Completed, started)
	completed := record.Completed

	// Reading it again does not change when it was completed.
	third := Start(t, Options{Dir: dir, ConfDir: first.ConfDir})
	third.WaitTitle(goldenTitle(lastPage))
	third.Press("Home")
	third.WaitTitle(goldenPosition(0))
	if code := third.Quit(); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if record := OnlySavedRecord(t, first.ConfDir); record.Completed != completed || record.LineLast != 0 {
		t.Errorf("after going back to the beginning: Completed = %q, line %d; want %q, line 0",
			record.Completed, record.LineLast, completed)
	}
}

// A book that is read to its last line the first time it is opened is
// completed as well.
func TestSavedCompletedIsSetOnTheFirstRun(t *testing.T) {
	started := time.Now()
	dir := t.TempDir()
	s := Start(t, Options{Dir: dir}, Book(t, dir, "english.fb2"))
	s.WaitTitle(sampleTitle)
	s.Press("End")
	s.WaitTitle(goldenTitle(goldenLastPosition))
	if code := s.Quit(); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}

	record := OnlySavedRecord(t, s.ConfDir)
	if record.LineLast != goldenLastPosition || record.LineTotal != goldenLines {
		t.Errorf("library record is at %d/%d, want %d/%d", record.LineLast, record.LineTotal, goldenLastPosition, goldenLines)
	}
	expectRecentTime(t, "Completed", record.Completed, started)
}

func TestSavedOtherSpellingOfThePathIsTheSameBook(t *testing.T) {
	dir := t.TempDir()
	book := Book(t, dir, "english.fb2")
	confDir := filepath.Join(dir, "conf")
	if err := os.Mkdir(filepath.Join(dir, "shelf"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Each run opens the book under another spelling of its path, finds it
	// at the line of the run before, and reads one line on.
	spellings := []struct {
		name string
		line string // the shell command line
	}{
		{"the full name", shellLine(binary, book)},
		{"through another directory", shellLine(binary, filepath.Join(dir, "shelf")+"/../english.fb2")},
		{"with doubled separators and dots", shellLine(binary, dir+"//.//english.fb2")},
		{"relative to the current directory", inDir(dir, shellLine(binary, "english.fb2"))},
		{"relative, from below", inDir(filepath.Join(dir, "shelf"), shellLine(binary, "../english.fb2"))},
		{"no name at all: the last book", shellLine(binary)},
	}
	for i, spelling := range spellings {
		s := StartShell(t, ShellOptions{Options: Options{Dir: dir, ConfDir: confDir}}, spelling.line)
		s.WaitTitle(goldenPosition(i) + " J.Doe - The Golden Sample")
		s.Press("Down")
		s.WaitTitle(goldenPosition(i + 1))
		if code := s.Quit(); code != 0 {
			t.Fatalf("%s: exit code = %d, want 0", spelling.name, code)
		}

		if gotBook, line, _ := s.LastFile(); gotBook != book || line != i+1 {
			t.Errorf("%s: last file = %q at line %d, want %q at line %d", spelling.name, gotBook, line, book, i+1)
		}
		records := SavedRecords(t, confDir)
		if len(records) != 1 {
			t.Fatalf("%s: the library has %d records, want one: %+v", spelling.name, len(records), records)
		}
		if records[0].FilePath != book || records[0].LineLast != i+1 {
			t.Errorf("%s: library record = %q at line %d, want %q at line %d",
				spelling.name, records[0].FilePath, records[0].LineLast, book, i+1)
		}
	}
}

// expectScaled checks the title of a book that was left at the line
// savedLine of savedTotal (counted from 0) and is opened again at another
// width: it is at the corresponding place and not at the same line number.
func expectScaled(t *testing.T, s *Session, savedLine, savedTotal int) (line, total int) {
	t.Helper()
	line, total = TitlePosition(t, s.Title())
	line-- // counted from 0, as it is saved
	if total == savedTotal {
		t.Fatalf("the book has %d lines at both widths; the test needs another number", total)
	}
	// the first line stays the first and the last the last; the lines
	// between are spread evenly
	if want := savedLine * (total - 1) / (savedTotal - 1); line != want {
		t.Errorf("the book opens at line %d of %d, want line %d: the place of line %d of %d",
			line, total, want, savedLine, savedTotal)
	}
	if line == savedLine {
		t.Errorf("the book opens at the same line number, %d, although it has %d lines now and had %d",
			line, total, savedTotal)
	}
	return line, total
}

func TestSavedPositionAtAnotherWidth(t *testing.T) {
	// The place the book is left at in the 80 column terminal. Scaled to
	// the lines of the book at 40 columns it is the same line of the book,
	// which the test sees.
	const savedPlace, savedText = 3, "A short epigraph."

	t.Run("the last book", func(t *testing.T) {
		dir := t.TempDir()
		book := Book(t, dir, "english.fb2")

		wide := Start(t, Options{Dir: dir}, book)
		wide.WaitTitle(sampleTitle)
		wide.Press("Down", "Down", "Down")
		wide.WaitTitle(goldenPosition(savedPlace))
		if got := strings.TrimSpace(wide.Text()[0]); got != savedText {
			t.Fatalf("line %d of the book at 80 columns = %q, want %q", savedPlace+1, got, savedText)
		}
		if code := wide.Quit(); code != 0 {
			t.Fatalf("exit code = %d, want 0", code)
		}

		narrow := Start(t, Options{Dir: dir, ConfDir: wide.ConfDir, Cols: 40, Rows: 24})
		narrow.WaitTitle("/44]")
		line, total := expectScaled(t, narrow, savedPlace, goldenLines)
		// In this book the place is exactly the same line.
		if got := strings.TrimSpace(narrow.Text()[0]); got != savedText {
			t.Errorf("first line of text at 40 columns = %q, want the line the book was left at, %q", got, savedText)
		}

		// What is saved now is the position in the book as it is now.
		if code := narrow.Quit(); code != 0 {
			t.Fatalf("exit code = %d, want 0", code)
		}
		if gotBook, gotLine, gotTotal := narrow.LastFile(); gotBook != book || gotLine != line || gotTotal != total {
			t.Errorf("last file = %q %d/%d, want %q %d/%d", gotBook, gotLine, gotTotal, book, line, total)
		}
		if record := OnlySavedRecord(t, narrow.ConfDir); record.LineLast != line || record.LineTotal != total {
			t.Errorf("library record is at %d/%d, want %d/%d", record.LineLast, record.LineTotal, line, total)
		}
	})

	t.Run("a book from the library", func(t *testing.T) {
		dir := t.TempDir()
		book := Book(t, dir, "english.fb2")
		other := PutBook(t, "english.fb2", filepath.Join(dir, "other.fb2"))

		wide := Start(t, Options{Dir: dir}, book)
		wide.WaitTitle(sampleTitle)
		wide.Press("Down", "Down", "Down")
		wide.WaitTitle(goldenPosition(savedPlace))
		if code := wide.Quit(); code != 0 {
			t.Fatalf("exit code = %d, want 0", code)
		}

		// Another book becomes the last one, so that the position of the
		// first can only come from its library record.
		between := Start(t, Options{Dir: dir, ConfDir: wide.ConfDir}, other)
		between.WaitTitle(sampleTitle)
		if code := between.Quit(); code != 0 {
			t.Fatalf("exit code = %d, want 0", code)
		}
		if gotBook, _, _ := between.LastFile(); gotBook != other {
			t.Fatalf("last file names %q, want %q", gotBook, other)
		}

		narrow := Start(t, Options{Dir: dir, ConfDir: wide.ConfDir, Cols: 40, Rows: 24}, book)
		narrow.WaitTitle("/44]")
		expectScaled(t, narrow, savedPlace, goldenLines)
		if got := strings.TrimSpace(narrow.Text()[0]); got != savedText {
			t.Errorf("first line of text at 40 columns = %q, want the line the book was left at, %q", got, savedText)
		}
		if code := narrow.Quit(); code != 0 {
			t.Fatalf("exit code = %d, want 0", code)
		}
	})

	t.Run("the end stays the end", func(t *testing.T) {
		dir := t.TempDir()
		book := Book(t, dir, "english.fb2")

		wide := Start(t, Options{Dir: dir}, book)
		wide.WaitTitle(sampleTitle)
		wide.Press("End")
		wide.WaitTitle(goldenPosition(goldenLastPosition))
		if code := wide.Quit(); code != 0 {
			t.Fatalf("exit code = %d, want 0", code)
		}

		// At 40 columns the book has 44 lines: it opens with its last line
		// on the screen (100%), and not past its last position there (#227).
		narrow := Start(t, Options{Dir: dir, ConfDir: wide.ConfDir, Cols: 40, Rows: 24})
		narrow.WaitTitle("[100%] [")
		line, total := TitlePosition(t, narrow.Title())
		if last := lastPosition(44, goldenRows, 1, defaultEndSpace); total != 44 || line-1 > last {
			t.Errorf("at 40 columns the book opens at line %d of %d, want 44 lines and no line past %d", line, total, last+1)
		}
		if code := narrow.Quit(); code != 0 {
			t.Fatalf("exit code = %d, want 0", code)
		}
	})
}

func TestSavedLibraryThatCannotBeWritten(t *testing.T) {
	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf")
	books := filepath.Join(confDir, "book.db", "books")
	book := Book(t, dir, "english.fb2")
	if err := os.MkdirAll(books, 0o755); err != nil {
		t.Fatal(err)
	}
	testsupport.ReadOnlyDir(t, books)

	// The program still runs: the book is shown, it can be read, and the
	// library opens, empty.
	s := Start(t, Options{Dir: dir, ConfDir: confDir}, book)
	s.WaitTitle(sampleTitle)
	s.Press("Down", "Down")
	s.WaitTitle(goldenPosition(2))
	s.Press("F2")
	s.WaitTitle("Book list []")
	s.Press("Escape")
	s.WaitTitle(goldenPosition(2) + " J.Doe - The Golden Sample")

	// The failed save is reported at exit.
	if code := s.Quit(); code != 1 {
		t.Errorf("exit code = %d, want 1: the progress was not saved to the library", code)
	}
	stderr := s.Stderr()
	if !strings.HasPrefix(stderr, "termreader: cannot add "+book+" to the library: ") ||
		!strings.HasSuffix(stderr, accessDenied+"\n") || strings.Count(stderr, "\n") != 1 {
		t.Errorf("standard error = %q, want one line that says that %s could not be added to the library, and why", stderr, book)
	}
	if records := s.LibraryRecords(); len(records) != 0 {
		t.Errorf("the library has files although it cannot be written: %v", records)
	}

	// What could be saved was saved: the last file brings the reader back.
	if gotBook, line, total := s.LastFile(); gotBook != book || line != 2 || total != goldenLines {
		t.Errorf("last file = %q %d/%d, want %q 2/%d", gotBook, line, total, book, goldenLines)
	}
	again := Start(t, Options{Dir: dir, ConfDir: confDir})
	again.WaitTitle(goldenPosition(2) + " J.Doe - The Golden Sample")
	if code := again.Quit(); code != 1 {
		t.Errorf("exit code of the second run = %d, want 1: the library still cannot be written", code)
	}
}

// The other half of a failed save: the library can be written, the last
// file cannot.
func TestSavedLastFileThatCannotBeWritten(t *testing.T) {
	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf")
	book := Book(t, dir, "english.fb2")
	if err := os.MkdirAll(filepath.Join(confDir, "book.db", "books"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Start cannot write the settings file into a directory that is read
	// only, so it is written first
	pinUnspaced(t, confDir)
	testsupport.ReadOnlyDir(t, confDir)

	s := Start(t, Options{Dir: dir, ConfDir: confDir}, book)
	s.WaitTitle(sampleTitle)
	s.Press("Down", "Down")
	s.WaitTitle(goldenPosition(2))

	if code := s.Quit(); code != 1 {
		t.Errorf("exit code = %d, want 1: the last book was not saved", code)
	}
	stderr := s.Stderr()
	if !strings.HasPrefix(stderr, "termreader: cannot save the last opened book: ") ||
		!strings.HasSuffix(stderr, accessDenied+"\n") || strings.Count(stderr, "\n") != 1 {
		t.Errorf("standard error = %q, want one line that says that the last opened book could not be saved, and why", stderr)
	}
	if _, err := os.Stat(filepath.Join(confDir, "last")); err == nil {
		t.Errorf("there is a last file although its directory cannot be written")
	}

	// What could be saved was saved: the library has the position.
	if record := OnlySavedRecord(t, confDir); record.FilePath != book || record.LineLast != 2 || record.LineTotal != goldenLines {
		t.Errorf("library record = %q %d/%d, want %q 2/%d", record.FilePath, record.LineLast, record.LineTotal, book, goldenLines)
	}
}

// goldenLastFile returns what the last file holds for the sample book left
// at line (from 0) in a terminal of 80x24: the book, the line, the number of
// lines, and the paragraph and the offset in it where the line begins
// (#118), worked out from the formatter; then the mark of the place, and the
// size and the time of the book's file (#173).
func goldenLastFile(t *testing.T, book string, line int) string {
	t.Helper()
	_, parsed, err := fb2text.ParseBook(book, true)
	if err != nil {
		t.Fatalf("cannot parse %s: %v", book, err)
	}
	rows, err := fb2text.FormatRows(parsed, 78, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != goldenLines {
		t.Fatalf("the sample book has %d lines at 80x24, want %d", len(rows), goldenLines)
	}
	info, err := os.Stat(book)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%s\n%d\n%d\n%d\n%d\n%s\n%d\n%s\n", book, line, goldenLines, rows[line].Line, rows[line].Offset,
		goldenMark(parsed, rows[line].Line), info.Size(), info.ModTime().UTC().Format(time.RFC3339Nano))
}

// goldenMark returns the mark of a place at a line of a parsed book, as the
// reader saves it (#173), worked out here from its definition rather than
// taken from the reader: the fingerprints of the line, of the nearest line
// before it with text and of the nearest after it, joined by dots. A
// fingerprint is the first 8 bytes of the SHA-256 of the text with every run
// of white space one space and none at the ends, in hex; empty for no text.
func goldenMark(lines []fb2text.Line, line int) string {
	mark := func(text string) string {
		normal := strings.Join(strings.Fields(text), " ")
		if normal == "" {
			return ""
		}
		sum := sha256.Sum256([]byte(normal))
		return hex.EncodeToString(sum[:8])
	}

	var before, after string
	for i := line - 1; i >= 0 && before == ""; i-- {
		before = mark(lines[i].Text)
	}
	for i := line + 1; i < len(lines) && after == ""; i++ {
		after = mark(lines[i].Text)
	}
	return mark(lines[line].Text) + "." + before + "." + after
}

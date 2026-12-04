//go:build terminal

package termtest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/harleypig/termreader/internal/testsupport"
)

// A book whose file is made again with a chapter more (issue #173), through
// the program itself: the guard that knows a changed file, and the notice
// that says a place is a guess, reached the way a reader reaches them - with
// no book named (the last file), with the book named, from the library, with
// the library switched off, with a library that cannot be written - and
// "-add" of a book whose file has changed.

// grownNotice is the start of what the bottom line says for a place that is
// a guess; the whole of it is app.GuessNotice, which the package does not
// import.
const grownNotice = "this book has changed since it was read"

// grownFB2 returns a serial of this many chapters as an FB2 book: a contents
// page with a line for each chapter, then the chapters, each of 30
// paragraphs short enough for one row at 80 columns, so that every row of
// the reader is the text of no other row.
func grownFB2(chapters int) string {
	var body strings.Builder
	body.WriteString("<section><p>Contents</p>")
	for c := 1; c <= chapters; c++ {
		fmt.Fprintf(&body, "<p>Chapter %d</p>", c)
	}
	body.WriteString("</section>\n")
	for c := 1; c <= chapters; c++ {
		fmt.Fprintf(&body, "<section><title><p>Chapter %d</p></title>", c)
		for p := 1; p <= 30; p++ {
			fmt.Fprintf(&body, "<p>Chapter %d, paragraph %d.</p>", c, p)
		}
		body.WriteString("</section>\n")
	}
	return `<?xml version="1.0" encoding="UTF-8"?>
<FictionBook xmlns="http://www.gribuser.ru/xml/fictionbook/2.0">
<description><title-info><author><last-name>Writer</last-name></author><book-title>Serial</book-title></title-info></description>
<body>` + body.String() + "</body></FictionBook>\n"
}

// writeAt writes a file and gives it the time at.
func writeAt(t *testing.T, path, content string, at time.Time) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

// toOldForm makes what was saved the form v0.8.0 saved: the last file of
// three lines, the records with only the fields of v0.8.0 (no place, no
// AtEnd), all of them with the time at.
func toOldForm(t *testing.T, confDir string, at time.Time) {
	t.Helper()
	last := filepath.Join(confDir, "last")
	data, err := os.ReadFile(last)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitAfter(string(data), "\n")
	writeAt(t, last, strings.Join(lines[:3], ""), at)

	records := filepath.Join(confDir, "book.db", "books")
	entries, _ := os.ReadDir(records)
	old := []string{"FilePath", "Id", "Added", "Completed", "LineLast", "LineTotal", "FirstName", "LastName", "Title", "Sequence", "Language", "Genre"}
	for _, e := range entries {
		path := filepath.Join(records, e.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var record map[string]any
		if err := json.Unmarshal(data, &record); err != nil {
			t.Fatal(err)
		}
		for k := range record {
			if !slices.Contains(old, k) {
				delete(record, k)
			}
		}
		data, err = json.MarshalIndent(record, "", "\t")
		if err != nil {
			t.Fatal(err)
		}
		writeAt(t, path, string(data), at)
	}
}

// recordContents returns the content of every record of the library, by the
// name of its file.
func recordContents(t *testing.T, confDir string) map[string][]byte {
	t.Helper()
	dir := filepath.Join(confDir, "book.db", "books")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files[e.Name()] = data
	}
	return files
}

// grownSetup reads a serial of three chapters to its end, keeps what was
// saved in the form of this version ("place") or of v0.8.0 ("line"), and
// makes the book again with a fourth chapter and its contents line. If
// other is set, another book is opened after the serial, so that the last
// file names that one. args are put before every book named. It returns the
// options to start the program again with, the serial's name and the first
// row of text it was left at.
func grownSetup(t *testing.T, form string, other bool, args ...string) (opts Options, serial, otherBook, left string) {
	t.Helper()
	dir := t.TempDir()
	opts = Options{Dir: dir, ConfDir: filepath.Join(dir, "conf")}
	serial = filepath.Join(dir, "serial.fb2")
	otherBook = Book(t, dir, "english.fb2")
	start := time.Now().Add(-3 * time.Hour).Truncate(time.Second)
	writeAt(t, serial, grownFB2(3), start)

	s := Start(t, opts, append(slices.Clone(args), serial)...)
	s.WaitTitle("Serial")
	s.Press("End")
	s.WaitTitle("[100%]")
	left = s.Text()[0]
	if code := s.Quit(); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}

	if other {
		s = Start(t, opts, append(slices.Clone(args), otherBook)...)
		s.WaitTitle(sampleTitle)
		if code := s.Quit(); code != 0 {
			t.Fatalf("exit code = %d, want 0", code)
		}
	}

	if form == "line" {
		toOldForm(t, opts.ConfDir, start.Add(time.Hour))
	}
	writeAt(t, serial, grownFB2(4), start.Add(2*time.Hour))
	return opts, serial, otherBook, left
}

// Goes red if, through the program, a grown book does not open where it
// was left - at the row it was left at for a place of this version, within
// the one row the contents line adds for a place of v0.8.0 - in any way it
// can be opened; or if the bottom line does not say that a place of v0.8.0
// is a guess, or says it of a place of this version; or if the records of
// the read-only library change, or those of the same route with a library
// that can be written do not. Each route is a state
// of the entry point the guard is reached from: restorePosition's two paths
// (the last file, and a library record of a book named that the last file
// does not name), prepareLibraryBook (the library), the last file alone
// (useDb off), and a library whose records cannot be written.
func TestGrownBookThroughTheProgram(t *testing.T) {
	for _, form := range []string{"place", "line"} {
		for _, route := range []string{"last file", "named", "library", "no library", "read-only library"} {
			t.Run(form+", "+route, func(t *testing.T) {
				var args []string
				if route == "no library" {
					args = []string{"-o", "useDb=0"}
				}
				other := route == "named" || route == "library" || route == "read-only library"
				opts, serial, _, left := grownSetup(t, form, other, args...)
				if route == "read-only library" {
					testsupport.ReadOnlyDir(t, filepath.Join(opts.ConfDir, "book.db", "books"))
				}
				var records map[string][]byte
				if route == "named" || route == "read-only library" {
					records = recordContents(t, opts.ConfDir)
				}

				var s *Session
				switch route {
				case "named", "read-only library":
					s = Start(t, opts, append(args, serial)...)
				case "library":
					s = Start(t, opts)
					s.WaitTitle(sampleTitle)
					s.Press("F2")
					s.WaitFor("Book list")
					s.Type("serial")
					s.WaitGone(sampleTitle)
					s.Press("Enter")
				default:
					s = Start(t, opts, args...)
				}
				screen := s.WaitTitle("Serial")
				rows, bottom := textOf(screen), screen[len(screen)-1]

				if form == "place" {
					if rows[0] != left {
						t.Errorf("opened at %q, want %q; screen:\n%s", rows[0], left, s.dump())
					}
					if strings.Contains(bottom, grownNotice) {
						t.Errorf("the bottom line is %q: a place with a mark is not a guess", bottom)
					}
				} else {
					if rows[0] != left && rows[1] != left {
						t.Errorf("opened with %q at the top, want %q within one row of it; screen:\n%s", rows[0], left, s.dump())
					}
					if !strings.Contains(bottom, grownNotice) {
						t.Errorf("the bottom line is %q, want it to say %q", bottom, grownNotice)
					}
				}
				s.Quit()

				// The read-only route has to be one: the program wrote no
				// record there, where the same route with a library it can
				// write ("named") writes the grown book's record. Without
				// the second half the first would also hold for a program
				// that never writes a record on this route.
				switch route {
				case "read-only library":
					if !maps.EqualFunc(recordContents(t, opts.ConfDir), records, bytes.Equal) {
						t.Error("the records of the library changed although it could not be written")
					}
				case "named":
					if maps.EqualFunc(recordContents(t, opts.ConfDir), records, bytes.Equal) {
						t.Error("the records of the library did not change: the read-only route cannot show that a write failed")
					}
				}
			})
		}
	}
}

// Goes red if "-add" of a book that is in the library already, whose file
// has changed since it was read to its end, writes its record (it is to be
// left byte for byte: "-add" does not read the book, and what it would
// write - a place at the start of a book - is worse than what is there), or
// if the library then shows the book as read to its end.
func TestGrownBookAddedAgain(t *testing.T) {
	opts, serial, otherBook, _ := grownSetup(t, "place", false)
	before := recordContents(t, opts.ConfDir)

	s := Start(t, opts, "-add", serial)
	if code := s.WaitExit(); code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr: %s", code, s.Stderr())
	}
	after := recordContents(t, opts.ConfDir)
	if len(after) != len(before) {
		t.Fatalf("%d records after -add, want %d", len(after), len(before))
	}
	for name, data := range before {
		if !bytes.Equal(after[name], data) {
			t.Errorf("record %s was written by -add:\n%s\nwant\n%s", name, after[name], data)
		}
	}

	s = Start(t, opts, otherBook)
	s.WaitTitle(sampleTitle)
	s.Press("F2")
	screen := s.WaitFor("Book list")
	for _, row := range screen {
		if strings.Contains(row, "Serial") && strings.Contains(row, "100%") {
			t.Errorf("the library shows the grown book as read to its end: %q", row)
		}
	}
	s.Quit()
}

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// The command line's -add (issue #162): what it says and its exit codes.
// The books it adds and the records it makes are tested in internal/app
// (add_test.go).

// addDir makes a directory with two books, one below the other, and a
// file that is no book, and returns it.
func addDir(t *testing.T, dir string) string {
	t.Helper()
	books := filepath.Join(dir, "books")
	sampleBook(t, books)
	testsupport.WriteFile(t, filepath.Join(books, "more", "second.fb2"), readSample(t))
	testsupport.WriteFile(t, filepath.Join(books, "more", "notes.txt"), []byte("Just some notes.\n"))
	return books
}

// summary is the last line -add writes.
func summary(added, present, unreadable string) string {
	return "termreader: " + added + " added, " + present + " already in the library, " + unreadable + " could not be read\n"
}

// Goes red if a run with -add starts the reader, says anything for a book
// that was added, or ends with another code than the issue gives: 0 when
// the library was written, also when a file could not be read; 1 when a
// name does not exist.
func TestRunAdd(t *testing.T) {
	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf")
	books := addDir(t, dir)
	notes := filepath.Join(books, "more", "notes.txt")
	missing := filepath.Join(dir, "nosuch")
	cut := testsupport.WriteFile(t, filepath.Join(dir, "cut.fb2"), []byte(`<FictionBook><description>`+
		`<title-info><book-title>Cut</book-title></title-info></description><body><p>First.</p><p>Sec`))
	// below a directory: an archive whose book cannot be unpacked is told
	// and counted, one whose only file is no book is passed over
	packed := filepath.Join(dir, "packed")
	unpackable := testsupport.WriteFile(t, filepath.Join(packed, "book.zip"),
		testsupport.UnknownMethodZip(t, "book.fb2", string(readSample(t))))
	testsupport.WriteFile(t, filepath.Join(packed, "notes.zip"), testsupport.UnknownMethodZip(t, "readme.txt", "Nothing.\n"))

	steps := []struct {
		name   string
		args   []string
		code   int
		stderr string
	}{
		{"a directory", []string{books}, 0, summary("2", "0", "0")},
		{"the same again", []string{books}, 0, summary("0", "2", "0")},
		{"a file that is no book, named", []string{notes}, 0,
			"termreader: cannot add " + notes + ": no FB2 text found\n" + summary("0", "0", "1")},
		{"a name that does not exist", []string{missing, books}, exitError,
			"termreader: cannot add " + missing + ": " + osReason(t, missing) + "\n" + summary("0", "2", "1")},
		{"a damaged book", []string{cut}, 0,
			"termreader: the book " + cut + " is damaged and its text ends early: XML syntax error on line 1: unexpected EOF\n" +
				summary("1", "0", "0")},
		{"a directory with an archive that cannot be unpacked", []string{packed}, 0,
			"termreader: cannot add " + unpackable + ": zip: unsupported compression algorithm\n" + summary("0", "0", "1")},
	}
	for _, step := range steps {
		code, stderr, ui := runWith(t, nil, append([]string{"-config-dir", confDir, "-add"}, step.args...)...)
		if code != step.code {
			t.Errorf("%s: exit code = %d, want %d", step.name, code, step.code)
		}
		if stderr != step.stderr {
			t.Errorf("%s: standard error = %q, want %q", step.name, stderr, step.stderr)
		}
		if ui.started {
			t.Errorf("%s: the UI was started", step.name)
		}
	}

	// The books are in the library the next time the reader starts.
	records, err := filepath.Glob(filepath.Join(confDir, "book.db", "books", "*.json"))
	if err != nil || len(records) != 3 {
		t.Errorf("records %v, %v; want three", records, err)
	}
}

// Goes red if -add without a name, or with the library switched off, does
// anything but say so and end with the code of a wrong option.
func TestRunAddUsage(t *testing.T) {
	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf")
	books := addDir(t, dir)

	tests := []struct {
		name   string
		args   []string
		stderr string
	}{
		{"nothing to add", []string{"-config-dir", confDir, "-add"},
			"termreader: -add needs a book or a directory to add\n\n" + usageText},
		{"library switched off", []string{"-config-dir", confDir, "-o", "useDb=0", "-add", books},
			"termreader: cannot add books: the library is off (useDb)\n"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			code, stderr, ui := runWith(t, nil, test.args...)
			if code != exitUsage || stderr != test.stderr || ui.started {
				t.Errorf("exit code %d, standard error %q, UI started %v; want %d, %q and no UI",
					code, stderr, ui.started, exitUsage, test.stderr)
			}
		})
	}
	if _, err := os.Stat(filepath.Join(confDir, "book.db")); !os.IsNotExist(err) {
		t.Errorf("a library was made (%v)", err)
	}
}

// Goes red if a library that cannot be written, or read, ends with 0.
func TestRunAddLibraryFails(t *testing.T) {
	t.Run("cannot be read", func(t *testing.T) {
		dir := t.TempDir()
		confDir := filepath.Join(dir, "conf")
		books := addDir(t, dir)
		testsupport.WriteFile(t, filepath.Join(confDir, "book.db"), []byte("not a directory"))

		code, stderr, ui := runWith(t, nil, "-config-dir", confDir, "-add", books)
		if code != exitError || !strings.HasPrefix(stderr, "termreader: cannot read the library: ") ||
			!strings.HasSuffix(stderr, summary("0", "0", "0")) || ui.started {
			t.Errorf("exit code %d, standard error %q; want %d, the library not read", code, stderr, exitError)
		}
	})

	t.Run("cannot be written", func(t *testing.T) {
		dir := t.TempDir()
		confDir := filepath.Join(dir, "conf")
		books := addDir(t, dir)
		libDir := filepath.Join(confDir, "book.db", "books")
		if err := os.MkdirAll(libDir, 0o755); err != nil {
			t.Fatal(err)
		}
		testsupport.ReadOnlyDir(t, libDir)

		code, stderr, ui := runWith(t, nil, "-config-dir", confDir, "-add", books)
		want := "termreader: cannot add " + filepath.Join(books, "more", "second.fb2") + " to the library: cannot write to " +
			libDir + ": " + testsupport.WriteRefused(t, libDir) + "\n" + summary("0", "0", "0")
		if code != exitError || stderr != want || ui.started {
			t.Errorf("exit code %d, standard error %q; want %d, %q", code, stderr, exitError, want)
		}
	})
}

//go:build terminal

package termtest

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// How the reader starts: which book it opens, what it says when it cannot,
// and where it keeps its files.

// goldenLines is the number of lines of english.fb2, the sample book, in
// the reader of a terminal of 80x24. The titles and places of the tests that
// read it at that size are worked out from it, so that a change of the
// formatter that moves its lines is this one edit.
const goldenLines = 33

// goldenTitle is the title line of the reader at line (from 0) of the
// sample book in a terminal of 80x24.
func goldenTitle(line int) string {
	return goldenPlace(line) + " J.Doe - The Golden Sample"
}

// goldenRows is the number of rows of text of the reader in a terminal of
// 80x24.
const goldenRows = 22

// goldenLastPosition is the last position of the sample book in a terminal
// of 80x24, where End goes and no key scrolls past (#227).
var goldenLastPosition = lastPosition(goldenLines, goldenRows, 1, defaultEndSpace)

// goldenPlace is how the title line names line (from 0) of the sample book
// in a terminal of 80x24: "[12%] [4/33]", and 100% when the last line is on
// the screen.
func goldenPlace(line int) string {
	return positionIn(line, goldenLines, goldenRows)
}

// goldenPosition is how the title line names line (from 0) of the sample
// book in a terminal of 80x24, without the percentage: "[4/34]".
func goldenPosition(line int) string {
	return fmt.Sprintf("[%d/%d]", line+1, goldenLines)
}

// The title of the sample book at its first line in a terminal of 80x24.
var sampleTitle = goldenTitle(0)

// expectNothingSaved checks that a start that failed left no files behind.
func expectNothingSaved(t *testing.T, confDir string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(confDir, "last")); err == nil {
		t.Errorf("a last file was written although no book was opened")
	}
	if records := SavedRecords(t, confDir); len(records) != 0 {
		t.Errorf("the library has records although no book was opened: %+v", records)
	}
}

// expectNoDir checks that the program did not create or use a directory.
func expectNoDir(t *testing.T, dir string) {
	t.Helper()
	if entries, err := os.ReadDir(dir); err == nil {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("%s was created, with %v in it; nothing should be written there", dir, names)
	}
}

func TestStartupBookFromCommandLine(t *testing.T) {
	dir := t.TempDir()
	book := Book(t, dir, "english.fb2")
	s := StartProgram(t, ShellOptions{Options: Options{Dir: dir}}, binary, book)

	// The title line: percent read, line of total, initial and last name of
	// the author, title of the book.
	s.WaitTitle(sampleTitle)
	if got := s.Title(); got != sampleTitle {
		t.Errorf("title = %q, want %q", got, sampleTitle)
	}

	// The first lines of the text, from the top of the window.
	text := s.Text()
	if got := strings.TrimSpace(text[0]); got != "Jane Doe" {
		t.Errorf("first line of text = %q, want %q", got, "Jane Doe")
	}
	if got := strings.TrimSpace(text[1]); !strings.HasPrefix(got, "The Golden Sample: a title that is rather longer") {
		t.Errorf("second line of text = %q, want the long title of the book", got)
	}
	joined := strings.Join(text, "\n")
	for _, want := range []string{"A short epigraph.", "Chapter One", "The quick brown fox jumps over the lazy dog"} {
		if !strings.Contains(joined, want) {
			t.Errorf("%q is not on the first screen:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "An annotation that is not part of the text") {
		t.Errorf("the annotation is shown as text:\n%s", joined)
	}

	// The UI is on the alternate screen. This is also what shows that the
	// tests which expect no UI at all can tell the difference.
	s.ExpectUIShown()

	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
}

func TestStartupWithoutArgumentReopensLastBook(t *testing.T) {
	dir := t.TempDir()
	book := Book(t, dir, "english.fb2")

	first := Start(t, Options{Dir: dir}, book)
	first.WaitTitle(sampleTitle)
	first.Press("Down", "Down", "Down", "Down", "Down")
	first.WaitTitle(goldenTitle(5))
	topLine := first.Text()[0]
	if code := first.Quit(); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}

	// No argument: the same book, at the line it was left at.
	second := Start(t, Options{Dir: dir, ConfDir: first.ConfDir})
	second.WaitTitle(goldenTitle(5))
	if got := second.Text()[0]; got != topLine {
		t.Errorf("first line of text = %q, want the line the book was left at: %q", got, topLine)
	}
	if code := second.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if gotBook, line, total := second.LastFile(); gotBook != book || line != 5 || total != goldenLines {
		t.Errorf("last file = %q %d/%d, want %q 5/%d", gotBook, line, total, book, goldenLines)
	}
}

func TestStartupWithoutArgumentAndNothingSaved(t *testing.T) {
	s := StartProgram(t, ShellOptions{}, binary)

	s.ExpectCleanFailure(2, "termreader: no book to open", "Usage: termreader [-config-dir DIR] [-o NAME=VALUE]... [BOOK]")
	expectNothingSaved(t, s.ConfDir)
	s.ExpectTerminalGivenBack()
}

// The last book is gone: that is an error like a missing book on the command
// line, and what was saved for the book stays.
func TestStartupWithoutArgumentAndLastBookGone(t *testing.T) {
	dir := t.TempDir()
	book := Book(t, dir, "english.fb2")

	first := Start(t, Options{Dir: dir}, book)
	first.WaitTitle(sampleTitle)
	first.Press("Down")
	first.WaitTitle(goldenPosition(1))
	if code := first.Quit(); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if err := os.Remove(book); err != nil {
		t.Fatal(err)
	}

	second := StartProgram(t, ShellOptions{Options: Options{Dir: dir, ConfDir: first.ConfDir}}, binary)
	second.ExpectCleanFailure(1, "cannot open book "+book, noSuchFile)
	if gotBook, line, total := second.LastFile(); gotBook != book || line != 1 || total != goldenLines {
		t.Errorf("last file = %q %d/%d, want it unchanged: %q 1/%d", gotBook, line, total, book, goldenLines)
	}
}

// A book that cannot be opened is reported before the UI starts. The screen
// after the program ended cannot show that: a UI started and left again
// takes its frame with it. So ExpectCleanFailure reads what the program
// wrote to the terminal as well (ExpectNoUI): in tmux no escape sequence at
// all, on Windows no frame of a window. Goes red if the UI is started for a
// moment before the error, which the screen alone let pass.
func TestStartupFileThatCannotBeOpened(t *testing.T) {
	tests := []struct {
		name   string
		make   func(t *testing.T, dir string) string
		reason string
	}{
		{
			name: "missing file",
			make: func(t *testing.T, dir string) string {
				return filepath.Join(dir, "no-such-book.fb2")
			},
			reason: noSuchFile,
		},
		{
			name: "directory",
			make: func(t *testing.T, dir string) string {
				path := filepath.Join(dir, "a-directory.fb2")
				if err := os.Mkdir(path, 0o755); err != nil {
					t.Fatal(err)
				}
				return path
			},
			reason: "it is a directory",
		},
		{
			name: "unreadable file",
			make: func(t *testing.T, dir string) string {
				SkipIfRoot(t)
				path := Book(t, dir, "english.fb2")
				if err := os.Chmod(path, 0); err != nil {
					t.Fatal(err)
				}
				return path
			},
			reason: "permission denied",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			path := test.make(t, dir)
			s := StartProgram(t, ShellOptions{Options: Options{Dir: dir}}, binary, path)

			s.ExpectCleanFailure(1, "termreader: cannot open book "+path+": "+test.reason)
			if lines := strings.Count(s.Stderr(), "\n"); lines != 1 {
				t.Errorf("the message has %d lines, want one:\n%s", lines, s.Stderr())
			}
			expectNothingSaved(t, s.ConfDir)
		})
	}
}

func TestStartupFileThatIsNotABook(t *testing.T) {
	tests := []struct {
		name   string
		make   func(t *testing.T, dir string) string
		reason string
	}{
		{
			name: "text file",
			make: func(t *testing.T, dir string) string {
				return testsupport.WriteFile(t, filepath.Join(dir, "notes.txt"), []byte("Just some notes.\nNot a book.\n"))
			},
			reason: "no FB2 text found",
		},
		{
			name: "empty file",
			make: func(t *testing.T, dir string) string {
				return testsupport.WriteFile(t, filepath.Join(dir, "empty.fb2"), nil)
			},
			reason: "no FB2 text found",
		},
		{
			name: "other XML",
			make: func(t *testing.T, dir string) string {
				return testsupport.WriteFile(t, filepath.Join(dir, "page.fb2"),
					[]byte(`<?xml version="1.0"?><html><body><p>A web page.</p></body></html>`))
			},
			reason: "no FB2 text found",
		},
		{
			name: "archive without a book",
			make: func(t *testing.T, dir string) string {
				return PutZip(t, filepath.Join(dir, "papers.zip"),
					"readme.txt", "Nothing to read here.\n", "cover.jpg", "not a picture either")
			},
			reason: "the archive holds no .fb2 file",
		},
		{
			name: "damaged book with no text",
			make: func(t *testing.T, dir string) string {
				// cut off inside the description, before any text
				book := TestdataText(t, "english.fb2")
				return testsupport.WriteFile(t, filepath.Join(dir, "damaged.fb2"),
					[]byte(book[:strings.Index(book, "</book-title>")]))
			},
			reason: "the book is damaged",
		},
		{
			name: "damaged archive",
			make: func(t *testing.T, dir string) string {
				whole, err := os.ReadFile(PutGzip(t, filepath.Join(dir, "whole.fb2.gz"), TestdataText(t, "english.fb2")))
				if err != nil {
					t.Fatal(err)
				}
				// only the header of the gzip file and a few bytes
				return testsupport.WriteFile(t, filepath.Join(dir, "cut.fb2.gz"), whole[:20])
			},
			reason: "the book is damaged",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			path := test.make(t, dir)
			s := StartProgram(t, ShellOptions{Options: Options{Dir: dir}}, binary, path)

			// Since #50 the book is read before the UI starts, so the
			// terminal is not touched at all; the screen is clean.
			s.ExpectCleanFailure(1, "termreader: cannot open book "+path+": "+test.reason)
			if lines := strings.Count(s.Stderr(), "\n"); lines != 1 {
				t.Errorf("the message has %d lines, want one:\n%s", lines, s.Stderr())
			}
			expectNothingSaved(t, s.ConfDir)
			s.ExpectTerminalGivenBack()
		})
	}
}

// A file that is not a book does not cost the place in the book that was
// read before.
func TestStartupFileThatIsNotABookKeepsWhatWasSaved(t *testing.T) {
	dir := t.TempDir()
	book := Book(t, dir, "english.fb2")

	first := Start(t, Options{Dir: dir}, book)
	first.WaitTitle(sampleTitle)
	first.Press("Down", "Down")
	first.WaitTitle(goldenPosition(2))
	if code := first.Quit(); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}

	notes := testsupport.WriteFile(t, filepath.Join(dir, "notes.txt"), []byte("Not a book.\n"))
	second := StartProgram(t, ShellOptions{Options: Options{Dir: dir, ConfDir: first.ConfDir}}, binary, notes)
	second.ExpectCleanFailure(1, "cannot open book "+notes)

	if gotBook, line, total := second.LastFile(); gotBook != book || line != 2 || total != goldenLines {
		t.Errorf("last file = %q %d/%d, want it unchanged: %q 2/%d", gotBook, line, total, book, goldenLines)
	}
	if record := OnlySavedRecord(t, second.ConfDir); record.FilePath != book || record.LineLast != 2 {
		t.Errorf("library record = %+v, want it unchanged: %q at line 2", record, book)
	}
}

func TestStartupPlainZippedAndGzippedBooksOpen(t *testing.T) {
	tests := []struct {
		name string
		make func(t *testing.T, dir string) string
	}{
		{"plain", func(t *testing.T, dir string) string {
			return Book(t, dir, "english.fb2")
		}},
		{"zipped", func(t *testing.T, dir string) string {
			return PutZip(t, filepath.Join(dir, "english.fb2.zip"), "english.fb2", TestdataText(t, "english.fb2"))
		}},
		{"zipped, the book is not the first file", func(t *testing.T, dir string) string {
			return PutZip(t, filepath.Join(dir, "english.zip"),
				"readme.txt", "Read the book.\n", "books/ENGLISH.FB2", TestdataText(t, "english.fb2"))
		}},
		{"gzipped", func(t *testing.T, dir string) string {
			return PutGzip(t, filepath.Join(dir, "english.fb2.gz"), TestdataText(t, "english.fb2"))
		}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			path := test.make(t, dir)
			s := Start(t, Options{Dir: dir}, path)

			s.WaitTitle(sampleTitle)
			if got := s.Title(); got != sampleTitle {
				t.Errorf("title = %q, want %q", got, sampleTitle)
			}
			text := s.Text()
			if got := strings.TrimSpace(text[0]); got != "Jane Doe" {
				t.Errorf("first line of text = %q, want %q", got, "Jane Doe")
			}
			if joined := strings.Join(text, "\n"); !strings.Contains(joined, "The quick brown fox jumps over the lazy dog") {
				t.Errorf("the beginning of the book is not on the screen:\n%s", joined)
			}

			if code := s.Quit(); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if stderr := s.Stderr(); stderr != "" {
				t.Errorf("standard error is not empty:\n%s", stderr)
			}
			// It is the packed file that is remembered, not what was in it.
			if gotBook, line, total := s.LastFile(); gotBook != path || line != 0 || total != goldenLines {
				t.Errorf("last file = %q %d/%d, want %q 0/%d", gotBook, line, total, path, goldenLines)
			}
			if record := OnlySavedRecord(t, s.ConfDir); record.FilePath != path || record.Title != "The Golden Sample" {
				t.Errorf("library record = %+v, want %q, The Golden Sample", record, path)
			}
		})
	}
}

// readAndQuit opens a book, reads on by three lines and closes the program.
func readAndQuit(t *testing.T, s *Session) {
	t.Helper()
	s.WaitTitle(sampleTitle)
	s.Press("Down", "Down", "Down")
	s.WaitTitle(position(3, goldenLines))
	if code := s.Quit(); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if stderr := s.Stderr(); stderr != "" {
		t.Errorf("standard error is not empty:\n%s", stderr)
	}
}

// expectSavedIn checks that the last file and the one library record are in
// a directory, for the book under the given name and at the fourth line.
func expectSavedIn(t *testing.T, confDir, storedName string) {
	t.Helper()
	s := &Session{t: t, ConfDir: confDir}
	if gotBook, line, total := s.LastFile(); gotBook != storedName || line != 3 || total != goldenLines {
		t.Errorf("last file in %s = %q %d/%d, want %q 3/%d", confDir, gotBook, line, total, storedName, goldenLines)
	}
	record := OnlySavedRecord(t, confDir)
	if record.FilePath != storedName || record.LineLast != 3 || record.LineTotal != goldenLines {
		t.Errorf("library record in %s = %q %d/%d, want %q 3/%d",
			confDir, record.FilePath, record.LineLast, record.LineTotal, storedName, goldenLines)
	}
}

// systemSettingsBase is the system's directory for settings
// (os.UserConfigDir) of a program started with the environment of the
// tests below: the variables of the system set to directories in system,
// and the home directory home.
func systemSettingsBase(system, home string) string {
	switch runtime.GOOS {
	case "windows":
		return filepath.Join(system, "AppData")
	case "darwin":
		return filepath.Join(home, "Library", "Application Support")
	}
	return filepath.Join(system, "XDG_CONFIG_HOME")
}

func TestStartupConfigDir(t *testing.T) {
	t.Run("TERMREADER_CONFIG_DIR", func(t *testing.T) {
		dir := t.TempDir()
		home := filepath.Join(dir, "home")
		envDir := filepath.Join(dir, "from-env")
		book := Book(t, dir, "english.fb2")

		// Start sets TERMREADER_CONFIG_DIR to ConfDir.
		s := Start(t, Options{Dir: dir, ConfDir: envDir, Env: []string{"HOME=" + home}}, book)
		readAndQuit(t, s)

		expectSavedIn(t, envDir, book)
		expectNoDir(t, filepath.Join(home, ".rionnag"))
	})

	t.Run("-config-dir wins over TERMREADER_CONFIG_DIR", func(t *testing.T) {
		dir := t.TempDir()
		home := filepath.Join(dir, "home")
		envDir := filepath.Join(dir, "from-env")
		optionDir := filepath.Join(dir, "from-option")
		book := Book(t, dir, "english.fb2")

		// the settings are read from optionDir, and envDir must stay empty
		pinUnspaced(t, optionDir)
		s := Start(t, Options{Dir: dir, ConfDir: envDir, Env: []string{"HOME=" + home}, Spaced: true},
			"-config-dir", optionDir, book)
		readAndQuit(t, s)

		expectSavedIn(t, optionDir, book)
		expectNoDir(t, envDir)
		expectNoDir(t, filepath.Join(home, ".rionnag"))
	})

	t.Run("-config-dir relative to the current directory", func(t *testing.T) {
		dir := t.TempDir()
		home := filepath.Join(dir, "home")
		book := Book(t, dir, "english.fb2")

		pinUnspaced(t, filepath.Join(dir, "settings", "here"))
		s := StartShell(t, ShellOptions{Options: Options{Dir: dir, Env: []string{"HOME=" + home, "TERMREADER_CONFIG_DIR="}, Spaced: true}},
			inDir(dir, shellLine(binary, "-config-dir", "settings/here", "english.fb2")))
		readAndQuit(t, s.Session)

		expectSavedIn(t, filepath.Join(dir, "settings", "here"), book)
		expectNoDir(t, filepath.Join(home, ".rionnag"))
	})

	t.Run("neither, an earlier installation: .rionnag/termfb2 in the home directory", func(t *testing.T) {
		dir := t.TempDir()
		home := filepath.Join(dir, "home")
		oldDir := filepath.Join(home, ".rionnag", "termfb2")
		if err := os.MkdirAll(oldDir, 0o755); err != nil {
			t.Fatal(err)
		}
		book := Book(t, dir, "english.fb2")

		// An empty TERMREADER_CONFIG_DIR is the same as none. (On Windows the
		// home directory is USERPROFILE.)
		pinUnspaced(t, oldDir)
		s := Start(t, Options{Dir: dir, Env: []string{"HOME=" + home, "USERPROFILE=" + home, "TERMREADER_CONFIG_DIR="}, Spaced: true}, book)
		readAndQuit(t, s)

		expectSavedIn(t, oldDir, book)
		expectNoDir(t, s.ConfDir)
	})

	t.Run("neither, a new installation: the system's directory for data", func(t *testing.T) {
		dir := t.TempDir()
		home := filepath.Join(dir, "home")
		system := filepath.Join(dir, "system")
		book := Book(t, dir, "english.fb2")

		env := []string{"HOME=" + home, "USERPROFILE=" + home, "TERMREADER_CONFIG_DIR="}
		for _, name := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "AppData", "LocalAppData"} {
			env = append(env, name+"="+filepath.Join(system, name))
		}
		dataDir := filepath.Join(system, "XDG_DATA_HOME", "termreader")
		switch runtime.GOOS {
		case "windows":
			dataDir = filepath.Join(system, "LocalAppData", "termreader")
		case "darwin":
			dataDir = filepath.Join(home, "Library", "Application Support", "termreader")
		}

		// the settings are read from the system's directory for settings,
		// and s.ConfDir must not be made
		pinUnspaced(t, filepath.Join(systemSettingsBase(system, home), "termreader"))
		s := Start(t, Options{Dir: dir, Env: env, Spaced: true}, book)
		readAndQuit(t, s)

		expectSavedIn(t, dataDir, book)
		expectNoDir(t, filepath.Join(home, ".rionnag"))
		expectNoDir(t, s.ConfDir)
	})

	t.Run("neither, an installation from before the rename: termfb2 in the system's directory for data", func(t *testing.T) {
		dir := t.TempDir()
		home := filepath.Join(dir, "home")
		system := filepath.Join(dir, "system")
		book := Book(t, dir, "english.fb2")

		env := []string{"HOME=" + home, "USERPROFILE=" + home, "TERMREADER_CONFIG_DIR="}
		for _, name := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "AppData", "LocalAppData"} {
			env = append(env, name+"="+filepath.Join(system, name))
		}
		dataBase := filepath.Join(system, "XDG_DATA_HOME")
		switch runtime.GOOS {
		case "windows":
			dataBase = filepath.Join(system, "LocalAppData")
		case "darwin":
			dataBase = filepath.Join(home, "Library", "Application Support")
		}
		oldDir := filepath.Join(dataBase, "termfb2")
		if err := os.MkdirAll(oldDir, 0o755); err != nil {
			t.Fatal(err)
		}

		// the settings are read from termreader in the system's directory
		// for settings, or from oldDir where that directory is the one for
		// data as well (macOS), since only termfb2 is there then
		settings := filepath.Join(systemSettingsBase(system, home), "termreader")
		if runtime.GOOS == "darwin" {
			settings = oldDir
		}
		pinUnspaced(t, settings)
		s := Start(t, Options{Dir: dir, Env: env, Spaced: true}, book)
		readAndQuit(t, s)

		expectSavedIn(t, oldDir, book)
		expectNoDir(t, filepath.Join(dataBase, "termreader"))
		expectNoDir(t, filepath.Join(home, ".rionnag"))
	})

	t.Run("the settings are read from it", func(t *testing.T) {
		dir := t.TempDir()
		optionDir := filepath.Join(dir, "from-option")
		book := Book(t, dir, "english.fb2")
		// justify = 1 spreads the words of a full line over the whole width
		testsupport.WriteFile(t, filepath.Join(optionDir, "termreader.conf"), []byte("justify = 1\n"))

		justified := Start(t, Options{Dir: dir}, "-config-dir", optionDir, book)
		justified.WaitTitle("The Golden Sample")
		plain := Start(t, Options{Dir: dir}, book)
		plain.WaitTitle("The Golden Sample")

		if a, b := strings.Join(justified.Text(), "\n"), strings.Join(plain.Text(), "\n"); a == b {
			t.Errorf("the text is the same with and without \"justify = 1\" in the configuration directory:\n%s", a)
		}
		justified.Quit()
		plain.Quit()
	})
}

func TestStartupPortableMode(t *testing.T) {
	// portable returns a directory with a copy of the program and a
	// configuration file next to it, and the options to run that copy:
	// nothing names a configuration directory, and the home directory is an
	// empty one (on Windows the home directory is USERPROFILE).
	portable := func(t *testing.T) (dir, program, home string, opts ShellOptions) {
		t.Helper()
		top := t.TempDir()
		dir = filepath.Join(top, "portable")
		home = filepath.Join(top, "home")
		program = CopyBinary(t, dir)
		testsupport.WriteFile(t, filepath.Join(dir, "termreader.conf"), []byte("# kept next to the program\n"))
		pinUnspaced(t, dir)
		opts = ShellOptions{Options: Options{
			Dir: dir, ConfDir: dir,
			Env: []string{"TERMREADER_CONFIG_DIR=", "HOME=" + home, "USERPROFILE=" + home},
		}}
		return dir, program, home, opts
	}

	t.Run("everything is kept next to the program", func(t *testing.T) {
		dir, program, home, opts := portable(t)
		book := PutBook(t, "english.fb2", filepath.Join(dir, "books", "english.fb2"))

		s := StartProgram(t, opts, program, book)
		readAndQuit(t, s.Session)

		// The book is inside the directory: stored by its relative name.
		expectSavedIn(t, dir, "books/english.fb2")
		expectNoDir(t, filepath.Join(home, ".rionnag"))
	})

	t.Run("the relative name is relative to the program", func(t *testing.T) {
		dir, program, home, opts := portable(t)
		book := PutBook(t, "english.fb2", filepath.Join(dir, "books", "english.fb2"))
		elsewhere := t.TempDir()

		s := StartProgram(t, opts, program, book)
		readAndQuit(t, s.Session)

		// Started from another directory and without a book: the last book
		// is found, although its stored name is relative.
		s = StartShell(t, opts, inDir(elsewhere, shellLine(program)))
		s.WaitTitle(goldenTitle(3))
		s.Press("Down")
		s.WaitTitle(goldenPosition(4))
		if code := s.Quit(); code != 0 {
			t.Fatalf("exit code = %d, want 0", code)
		}
		if gotBook, line, total := s.LastFile(); gotBook != "books/english.fb2" || line != 4 || total != goldenLines {
			t.Errorf("last file = %q %d/%d, want \"books/english.fb2\" 4/%d", gotBook, line, total, goldenLines)
		}
		if record := OnlySavedRecord(t, dir); record.FilePath != "books/english.fb2" || record.LineLast != 4 {
			t.Errorf("library record = %q at %d, want one record, \"books/english.fb2\" at 4", record.FilePath, record.LineLast)
		}
		expectNoDir(t, filepath.Join(home, ".rionnag"))
		expectNoDir(t, filepath.Join(elsewhere, "books"))
	})

	t.Run("the directory can be moved", func(t *testing.T) {
		dir, program, _, opts := portable(t)
		book := PutBook(t, "english.fb2", filepath.Join(dir, "books", "english.fb2"))

		s := StartProgram(t, opts, program, book)
		readAndQuit(t, s.Session)

		moved := filepath.Join(filepath.Dir(dir), "moved")
		if err := os.Rename(dir, moved); err != nil {
			t.Fatal(err)
		}
		opts.Dir, opts.ConfDir = moved, moved
		s = StartProgram(t, opts, filepath.Join(moved, filepath.Base(program)))
		s.WaitTitle(goldenTitle(3))
		if code := s.Quit(); code != 0 {
			t.Fatalf("exit code = %d, want 0", code)
		}
		expectSavedIn(t, moved, "books/english.fb2")
	})

	t.Run("a book outside the directory keeps its full name", func(t *testing.T) {
		dir, program, home, opts := portable(t)
		book := Book(t, t.TempDir(), "english.fb2")

		s := StartProgram(t, opts, program, book)
		readAndQuit(t, s.Session)

		expectSavedIn(t, dir, book)
		expectNoDir(t, filepath.Join(home, ".rionnag"))
	})

	t.Run("a configuration directory that is asked for wins", func(t *testing.T) {
		dir, program, home, opts := portable(t)
		book := PutBook(t, "english.fb2", filepath.Join(dir, "books", "english.fb2"))
		optionDir := filepath.Join(t.TempDir(), "from-option")

		pinUnspaced(t, optionDir)
		s := StartProgram(t, opts, program, "-config-dir", optionDir, book)
		readAndQuit(t, s.Session)

		// Not portable any more: the full name of the book, and nothing is
		// written next to the program.
		expectSavedIn(t, optionDir, book)
		expectNothingSaved(t, dir)
		expectNoDir(t, filepath.Join(home, ".rionnag"))
	})

	t.Run("without the configuration file it is not portable", func(t *testing.T) {
		dir, program, home, opts := portable(t)
		if err := os.Remove(filepath.Join(dir, "termreader.conf")); err != nil {
			t.Fatal(err)
		}
		// an earlier installation in the home directory, so that what is
		// saved has one place to be looked for
		oldDir := filepath.Join(home, ".rionnag", "termfb2")
		if err := os.MkdirAll(oldDir, 0o755); err != nil {
			t.Fatal(err)
		}
		book := PutBook(t, "english.fb2", filepath.Join(dir, "books", "english.fb2"))

		// the settings are read from oldDir now, and dir must not get a
		// settings file back
		pinUnspaced(t, oldDir)
		opts.Spaced = true
		s := StartProgram(t, opts, program, book)
		readAndQuit(t, s.Session)

		expectSavedIn(t, oldDir, book)
		expectNothingSaved(t, dir)
	})
}

// On Windows earlier versions took the home directory from HOME where it was
// set, as Git Bash does, and from USERPROFILE otherwise; now it is always
// USERPROFILE. With a HOME that holds settings or a library of an earlier
// version, the program says once, after the UI, that they are not read any
// more. On the other systems HOME is the home directory: what is there is
// the earlier installation, which is used, and there is no note.
func TestStartupNoteAboutAnotherHome(t *testing.T) {
	dir := t.TempDir()
	home := filepath.Join(dir, "home")
	profile := filepath.Join(dir, "profile")
	system := filepath.Join(dir, "system")
	oldDir := filepath.Join(home, ".rionnag", "termfb2")
	if err := os.MkdirAll(oldDir, 0o755); err != nil {
		t.Fatal(err)
	}
	book := Book(t, dir, "english.fb2")
	env := []string{"HOME=" + home, "USERPROFILE=" + profile, "TERMREADER_CONFIG_DIR="}
	for _, name := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "AppData", "LocalAppData"} {
		env = append(env, name+"="+filepath.Join(system, name))
	}

	const note = "termreader: note: settings or a library of an earlier version are in "
	for run, wantNote := range []bool{onWindows, false} {
		s := Start(t, Options{Dir: dir, Env: env}, book)
		s.WaitTitle("The Golden Sample")
		if screen := strings.Join(s.Screen(), "\n"); strings.Contains(screen, "termreader:") {
			t.Errorf("run %d: the note is drawn into the UI:\n%s", run+1, screen)
		}
		if code := s.Quit(); code != 0 {
			t.Errorf("run %d: exit code = %d, want 0", run+1, code)
		}

		stderr := s.Stderr()
		if !wantNote {
			if stderr != "" {
				t.Errorf("run %d: standard error = %q, want nothing", run+1, stderr)
			}
			continue
		}
		if !strings.HasPrefix(stderr, note+oldDir+", but this version uses ") ||
			!strings.HasSuffix(stderr, "This note is shown once.\n") || strings.Count(stderr, "\n") != 1 {
			t.Errorf("run %d: standard error = %q, want one line %q ... %q",
				run+1, stderr, note+oldDir+", but this version uses ", "This note is shown once.")
		}
	}

	if onWindows {
		// nothing is read from or written to the old place
		expectNothingSaved(t, oldDir)
	} else if record := OnlySavedRecord(t, oldDir); record.FilePath != book {
		t.Errorf("library record in %s = %+v, want the book %q", oldDir, record, book)
	}
}

// Standard input or output that is redirected does not stop the reader as
// long as there is a terminal: it draws on the terminal itself and reads the
// keys from it, the way a pager does at the end of a pipe. Nothing of the UI
// goes into the redirected output. Only without any terminal there is an
// error; see TestStartupWithoutATerminal.
//
// On Windows the shell is cmd.exe, and its pipe goes to sort, which writes
// what it reads, sorted. TestStartupRedirectedInAConsole adds the mouse and
// a resize there.
func TestStartupRedirectedInATerminal(t *testing.T) {
	tests := []struct {
		name     string
		redirect func(out string) string
	}{
		{"output to a file", func(out string) string { return outputTo(out) }},
		{"output to a pipe", func(out string) string { return pipeTo(out) }},
		{"input from the null device", func(out string) string { return " <" + nullDevice }},
		{"input from a file", func(out string) string { return inputFrom(out + ".in") }},
		{"input and output", func(out string) string { return " <" + nullDevice + outputTo(out) }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			book := Book(t, dir, "english.fb2")
			out := filepath.Join(dir, "output")
			testsupport.WriteFile(t, out+".in", []byte("jjjj\n"))

			s := StartShell(t, ShellOptions{Options: Options{Dir: dir}}, shellLine(binary, book)+test.redirect(out))
			s.WaitTitle(sampleTitle)
			s.Press("Down")
			s.WaitTitle(goldenPosition(1))
			s.Press("C-q", "C-q")
			if code := s.WaitExit(); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if stderr := s.Stderr(); stderr != "" {
				t.Errorf("standard error is not empty:\n%s", stderr)
			}
			if data, err := os.ReadFile(out); err == nil && len(data) != 0 {
				t.Errorf("%d bytes of the UI went into the redirected output: %q...", len(data), data[:min(len(data), 60)])
			}
			if _, line, _ := s.LastFile(); line != 1 {
				t.Errorf("line in the last file = %d, want 1", line)
			}
			s.ExpectTerminalGivenBack()
		})
	}
}

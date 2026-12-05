package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/app"
	cf "github.com/harleypig/termreader/internal/config"
	"github.com/harleypig/termreader/internal/db"

	"github.com/harleypig/termreader/internal/testsupport"
)

// How the program starts and ends: run with a fake UI, so that no terminal
// is needed. The messages and exit codes are the command-line interface of
// the program, so they are compared exactly.

// fakeUI stands in for tui.Run. It records what it was started with and
// returns err.
type fakeUI struct {
	started bool
	conf    *cf.Config
	session *app.Session
	book    *app.Book
	err     error
}

func (ui *fakeUI) run(conf *cf.Config, session *app.Session, book *app.Book) error {
	ui.started = true
	ui.conf = conf
	ui.session = session
	ui.book = book
	return ui.err
}

// runWith runs the program with args and a fake UI that returns uiErr. A
// test that does not give -config-dir clears TERMREADER_CONFIG_DIR first.
func runWith(t *testing.T, uiErr error, args ...string) (code int, stderr string, ui *fakeUI) {
	t.Helper()
	ui = &fakeUI{err: uiErr}
	var out bytes.Buffer
	code = run(args, &out, ui.run)
	return code, out.String(), ui
}

// sampleBook copies a book into dir and returns its path.
func sampleBook(t *testing.T, dir string) string {
	t.Helper()
	return testsupport.WriteFile(t, filepath.Join(dir, "sample.fb2"), readSample(t))
}

func readSample(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "internal", "app", "testdata", "sample.fb2"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// osReason is the text the operating system gives for path, as it is shown
// in a message about a book.
func osReason(t *testing.T, path string) string {
	t.Helper()
	_, err := os.Open(path)
	var pathErr *fs.PathError
	if !errors.As(err, &pathErr) {
		t.Fatalf("opening %s: %v, want an error of the operating system", path, err)
	}
	return pathErr.Err.Error()
}

func TestRunUsage(t *testing.T) {
	tests := []struct {
		name   string
		args   []string
		code   int
		stderr string
	}{
		// help lists the keys after the usage (#112)
		{"-h", []string{"-h"}, 0, usageText + app.KeysText()},
		{"-help", []string{"-help"}, 0, usageText + app.KeysText()},
		{"unknown flag", []string{"-x", "book.fb2"}, exitUsage, "flag provided but not defined: -x\n" + usageText},
		{"-config-dir without a value", []string{"-config-dir"}, exitUsage,
			"flag needs an argument: -config-dir\n" + usageText},
		{"too many arguments", []string{"a.fb2", "b.fb2"}, exitUsage,
			"termreader: too many arguments: only one book can be opened\n\n" + usageText},
		{"a flag after the book", []string{"a.fb2", "-config-dir", "dir"}, exitUsage,
			"termreader: too many arguments: only one book can be opened\n\n" + usageText},
		{"no argument and no last book", []string{"-config-dir", "@empty"}, exitUsage,
			"termreader: no book to open\n\n" + usageText},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			args := append([]string(nil), test.args...)
			for i, arg := range args {
				if arg == "@empty" {
					args[i] = t.TempDir()
				}
			}

			code, stderr, ui := runWith(t, nil, args...)
			if code != test.code {
				t.Errorf("exit code = %d, want %d", code, test.code)
			}
			if stderr != test.stderr {
				t.Errorf("standard error = %q, want %q", stderr, test.stderr)
			}
			if ui.started {
				t.Errorf("the UI was started")
			}
		})
	}
}

func TestRunBookCannotBeRead(t *testing.T) {
	tests := []struct {
		name string
		// make returns the argument and the book named in the message
		make   func(t *testing.T, dir, confDir string) (arg, book string)
		reason func(t *testing.T, book string) string
		// the reason is only the start of the message: the rest is the
		// error of the XML parser
		startOnly bool
	}{
		{
			name: "missing file",
			make: func(t *testing.T, dir, _ string) (string, string) {
				path := filepath.Join(dir, "no-such-book.fb2")
				return path, path
			},
			reason: osReason,
		},
		{
			name: "directory",
			make: func(t *testing.T, dir, _ string) (string, string) {
				path := filepath.Join(dir, "a-directory.fb2")
				if err := os.Mkdir(path, 0o755); err != nil {
					t.Fatal(err)
				}
				return path, path
			},
			reason: func(*testing.T, string) string { return "it is a directory" },
		},
		{
			name: "unreadable file",
			make: func(t *testing.T, dir, _ string) (string, string) {
				if runtime.GOOS == "windows" || os.Geteuid() == 0 {
					t.Skip("a file cannot be made unreadable here")
				}
				path := sampleBook(t, dir)
				if err := os.Chmod(path, 0); err != nil {
					t.Fatal(err)
				}
				return path, path
			},
			reason: osReason,
		},
		{
			name: "text file",
			make: func(t *testing.T, dir, _ string) (string, string) {
				path := testsupport.WriteFile(t, filepath.Join(dir, "notes.txt"), []byte("Just some notes.\nNot a book.\n"))
				return path, path
			},
			reason: func(*testing.T, string) string { return "no FB2 text found" },
		},
		{
			name: "PDF document",
			make: func(t *testing.T, dir, _ string) (string, string) {
				path := testsupport.WriteFile(t, filepath.Join(dir, "paper.pdf"), []byte("%PDF-1.7\n"))
				return path, path
			},
			reason: func(*testing.T, string) string { return "it is a PDF document; termreader reads FB2 and EPUB books" },
		},
		{
			name: "archive without a book",
			make: func(t *testing.T, dir, _ string) (string, string) {
				var packed bytes.Buffer
				w := zip.NewWriter(&packed)
				f, err := w.Create("readme.txt")
				if err != nil {
					t.Fatal(err)
				}
				if _, err := f.Write([]byte("Nothing to read here.\n")); err != nil {
					t.Fatal(err)
				}
				if err := w.Close(); err != nil {
					t.Fatal(err)
				}
				path := testsupport.WriteFile(t, filepath.Join(dir, "papers.zip"), packed.Bytes())
				return path, path
			},
			reason: func(*testing.T, string) string {
				return "the archive holds no .fb2 file and is not an EPUB book"
			},
		},
		{
			name: "damaged book without text",
			make: func(t *testing.T, dir, _ string) (string, string) {
				// cut off inside the description, before any text
				book := string(readSample(t))
				path := testsupport.WriteFile(t, filepath.Join(dir, "damaged.fb2"), []byte(book[:strings.Index(book, "</book-title>")]))
				return path, path
			},
			reason:    func(*testing.T, string) string { return "the book is damaged: " },
			startOnly: true,
		},
		{
			name: "last book gone",
			make: func(t *testing.T, dir, confDir string) (string, string) {
				path := filepath.Join(dir, "last.fb2")
				conf := mustInitConfigIn(t, confDir)
				if err := conf.SaveLastFileInfo(cf.LastFileInfo{File: path, Length: 1}); err != nil {
					t.Fatal(err)
				}
				return "", path
			},
			reason: osReason,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			confDir := filepath.Join(dir, "conf")
			arg, book := test.make(t, dir, confDir)
			args := []string{"-config-dir", confDir}
			if arg != "" {
				args = append(args, arg)
			}

			code, stderr, ui := runWith(t, nil, args...)
			if code != exitError {
				t.Errorf("exit code = %d, want %d", code, exitError)
			}
			want := "termreader: cannot open book " + book + ": " + test.reason(t, book)
			if test.startOnly {
				if !strings.HasPrefix(stderr, want) || strings.Count(stderr, "\n") != 1 || !strings.HasSuffix(stderr, "\n") {
					t.Errorf("standard error = %q, want one line that starts with %q", stderr, want)
				}
			} else if stderr != want+"\n" {
				t.Errorf("standard error = %q, want %q", stderr, want+"\n")
			}
			if ui.started {
				t.Errorf("the UI was started")
			}
		})
	}
}

func TestRunOpensTheBook(t *testing.T) {
	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf")
	book := sampleBook(t, dir)

	code, stderr, ui := runWith(t, nil, "-config-dir", confDir, book)
	if code != 0 || stderr != "" {
		t.Errorf("exit code %d, standard error %q; want 0 and nothing", code, stderr)
	}
	if !ui.started {
		t.Fatal("the UI was not started")
	}
	if ui.book.FileName != book || ui.book.Info.Title == "" {
		t.Errorf("the UI was given %q titled %q, want %q with its title", ui.book.FileName, ui.book.Info.Title, book)
	}

	// Without an argument the last book is opened.
	conf := mustInitConfigIn(t, confDir)
	if err := conf.SaveLastFileInfo(cf.LastFileInfo{File: book, Length: 1}); err != nil {
		t.Fatal(err)
	}
	code, stderr, ui = runWith(t, nil, "-config-dir", confDir)
	if code != 0 || stderr != "" || !ui.started || ui.book.FileName != book {
		t.Errorf("without an argument: exit code %d, standard error %q, UI started %v; want 0, nothing and %q shown",
			code, stderr, ui.started, book)
	}
}

func TestRunRelativeNames(t *testing.T) {
	dir := t.TempDir()
	sampleBook(t, dir)
	t.Chdir(dir)

	code, stderr, ui := runWith(t, nil, "-config-dir", filepath.Join("settings", "here"), "sample.fb2")
	if code != 0 || stderr != "" || !ui.started {
		t.Fatalf("exit code %d, standard error %q, UI started %v; want 0, nothing and the UI", code, stderr, ui.started)
	}

	// t.Chdir sets the directory as the program sees it, which can differ in
	// spelling from dir (a symbolic link in the temporary directory).
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(wd, "sample.fb2"); ui.book.FileName != want {
		t.Errorf("book = %q, want %q", ui.book.FileName, want)
	}
	if want := filepath.Join(wd, "settings", "here"); ui.conf.Dir() != want {
		t.Errorf("configuration directory = %q, want %q", ui.conf.Dir(), want)
	}
}

func TestRunConfigDir(t *testing.T) {
	tests := []struct {
		name   string
		option bool
		env    bool
		want   string // "option" or "env"
	}{
		{"-config-dir", true, false, "option"},
		{"TERMREADER_CONFIG_DIR", false, true, "env"},
		{"-config-dir wins over TERMREADER_CONFIG_DIR", true, true, "option"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			book := sampleBook(t, dir)
			dirs := map[string]string{"option": filepath.Join(dir, "option"), "env": filepath.Join(dir, "env")}

			t.Setenv(cf.ConfigDirEnv, "")
			if test.env {
				t.Setenv(cf.ConfigDirEnv, dirs["env"])
			}
			var args []string
			if test.option {
				args = append(args, "-config-dir", dirs["option"])
			}

			code, stderr, ui := runWith(t, nil, append(args, book)...)
			if code != 0 || stderr != "" || !ui.started {
				t.Fatalf("exit code %d, standard error %q, UI started %v; want 0, nothing and the UI",
					code, stderr, ui.started)
			}
			if got := ui.conf.Dir(); got != dirs[test.want] {
				t.Errorf("configuration directory = %q, want %q", got, dirs[test.want])
			}
		})
	}
}

func TestRunConfigDirCannotBeFound(t *testing.T) {
	// No home directory and no current directory, on every system.
	homeErr := errors.New("$HOME is not defined")
	cwdErr := errors.New("getwd: no such file or directory")
	t.Cleanup(cf.SetNoHomeDir(t.TempDir(), homeErr, cwdErr))
	t.Setenv(cf.ConfigDirEnv, "")

	code, stderr, ui := runWith(t, nil, filepath.Join(t.TempDir(), "book.fb2"))
	if code != exitError {
		t.Errorf("exit code = %d, want %d", code, exitError)
	}
	want := fmt.Sprintf("termreader: cannot find a directory for the settings: no home directory (%v) "+
		"and no current directory (%v); use -config-dir or %s\n", homeErr, cwdErr, cf.ConfigDirEnv)
	if stderr != want {
		t.Errorf("standard error = %q, want %q", stderr, want)
	}
	if ui.started {
		t.Errorf("the UI was started")
	}
}

func TestRunLibraryCannotBeRead(t *testing.T) {
	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf")
	book := sampleBook(t, dir)
	// a file where the directory of the library should be
	if err := os.MkdirAll(confDir, 0o755); err != nil {
		t.Fatal(err)
	}
	testsupport.WriteFile(t, filepath.Join(confDir, "book.db"), []byte("not a directory"))

	code, stderr, ui := runWith(t, nil, "-config-dir", confDir, book)
	if code != exitError {
		t.Errorf("exit code = %d, want %d", code, exitError)
	}
	libDir := filepath.Join(confDir, "book.db", "books")
	if !strings.HasPrefix(stderr, "termreader: cannot read the library: ") || !strings.Contains(stderr, libDir) ||
		strings.Count(stderr, "\n") != 1 || !strings.HasSuffix(stderr, "\n") {
		t.Errorf("standard error = %q, want one line about the library in %s", stderr, libDir)
	}
	if ui.started {
		t.Errorf("the UI was started")
	}
}

func TestRunEnd(t *testing.T) {
	saveErr := errors.New("cannot save the last file: disk full")
	noTerminal := fmt.Errorf("%w: %w", app.ErrNoTerminal, errors.New("no terminal to draw on"))
	// A damaged book was shown: that is told, and is no failure (issue #117).
	damagedBook := &app.DamagedBookError{FileName: "cut.fb2", Err: errors.New("unexpected EOF")}
	otherBook := &app.DamagedBookError{FileName: "other.fb2", Err: errors.New("unexpected EOF")}
	damagedMsg := "termreader: the book cut.fb2 is damaged and its text ends early: unexpected EOF\n"
	notMoved := &app.TidyLibraryError{Err: errors.New("cannot move the library record of old.fb2 to /books/old.fb2: read-only")}
	notMovedMsg := "termreader: cannot move the library record of old.fb2 to /books/old.fb2: read-only"

	tests := []struct {
		name     string
		uiErr    error
		damaged  bool // a damaged record in the library
		code     int
		stderr   string // @warning is the warning about the damaged record
		startsUI bool
	}{
		{"closed", nil, false, 0, "", true},
		{"save error", saveErr, false, exitError, "termreader: cannot save the last file: disk full\n", true},
		{"no terminal", noTerminal, false, exitError,
			"termreader: cannot start the terminal UI: no terminal to draw on\n", true},
		{"skipped library records", nil, true, 0, "@warning", true},
		{"skipped library records and a save error", saveErr, true, exitError,
			"@warning" + "termreader: cannot save the last file: disk full\n", true},
		{"damaged book", damagedBook, false, 0, damagedMsg, true},
		{"two damaged books", app.JoinErrors(damagedBook, otherBook), false, 0,
			"termreader: the book cut.fb2 is damaged and its text ends early: unexpected EOF; " +
				"the book other.fb2 is damaged and its text ends early: unexpected EOF\n", true},
		{"damaged book and a save error", app.JoinErrors(damagedBook, saveErr), false, exitError,
			"termreader: the book cut.fb2 is damaged and its text ends early: unexpected EOF; " +
				"cannot save the last file: disk full\n", true},
		// A record left under its old name is told, and is no failure either.
		{"record left under its old name", notMoved, false, 0, notMovedMsg + "\n", true},
		{"record left under its old name and a damaged book", app.JoinErrors(notMoved, damagedBook), false, 0,
			notMovedMsg + "; the book cut.fb2 is damaged and its text ends early: unexpected EOF\n", true},
		{"record left under its old name and a save error", app.JoinErrors(notMoved, saveErr), false, exitError,
			notMovedMsg + "; cannot save the last file: disk full\n", true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			confDir := filepath.Join(dir, "conf")
			book := sampleBook(t, dir)
			libDir := filepath.Join(confDir, "book.db", "books")
			if test.damaged {
				if err := os.MkdirAll(libDir, 0o755); err != nil {
					t.Fatal(err)
				}
				testsupport.WriteFile(t, filepath.Join(libDir, "corrupt.json"), []byte("{not json"))
			}

			code, stderr, ui := runWith(t, test.uiErr, "-config-dir", confDir, book)
			if code != test.code {
				t.Errorf("exit code = %d, want %d", code, test.code)
			}
			warning := (&db.SkippedRecordsError{Dir: libDir, Files: []string{"corrupt.json"}}).Error()
			want := strings.ReplaceAll(test.stderr, "@warning", "termreader: warning: "+warning+"\n")
			if stderr != want {
				t.Errorf("standard error = %q, want %q", stderr, want)
			}
			if ui.started != test.startsUI {
				t.Errorf("UI started = %v, want %v", ui.started, test.startsUI)
			}
		})
	}
}

// TestRunEnd hands run a made-up error. Here the error is the one the real
// session makes, as tui.Run makes it (app.JoinErrors of nothing shown and
// Session.Finish), from a library whose records cannot be written and that
// holds the record of the book under an old spelling of its name: the
// record cannot be moved when the library is opened, nor when the book is
// saved. Left where it was, the book has nothing to save and the run ends
// with 0 (issue #152, item 6); moved, its place cannot be saved and the run
// ends with 1.
//
// Goes red if a failure to move the record fails the run (exit 1 when the
// book was left), and if onlyNotices takes a failure to save the place for
// a notice (exit 0 when it was moved). Only the records are read-only: the
// file of the last book is written all the same, so no other failure
// stands in for these.
//
// The records are made read-only by testsupport.ReadOnlyDir, which works
// on Windows too (an entry of the directory's access control list); only
// the administrator of another system skips the test.
func TestRunEndWithTheLibraryReadOnly(t *testing.T) {
	for _, test := range []struct {
		name    string
		records int
		move    bool
		code    int
	}{
		{"book left where it was", 1, false, 0},
		{"book moved", 1, true, exitError},
		// The two cannot be merged when the library opens, nor one of them
		// moved when the book is saved: two messages, and no failure in
		// either (issue #152).
		{"two records, book left where it was", 2, false, 0},
		{"two records, book moved", 2, true, exitError},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			confDir := filepath.Join(dir, "conf")
			book := sampleBook(t, dir)
			libDir := filepath.Join(confDir, "book.db", "books")
			ui := func(move bool) func(*cf.Config, *app.Session, *app.Book) error {
				return func(_ *cf.Config, s *app.Session, b *app.Book) error {
					view, err := s.Start(b, 60, 10)
					if err != nil {
						return err
					}
					if move {
						s.ReaderMoved(view.Position+1, view.Lines)
					}
					return app.JoinErrors(nil, s.Finish())
				}
			}

			// a first run puts the book into the library under its stored name
			var out bytes.Buffer
			if code := run([]string{"-config-dir", confDir, book}, &out, ui(false)); code != 0 {
				t.Fatalf("first run: exit code %d, standard error %q", code, out.String())
			}
			records, err := filepath.Glob(filepath.Join(libDir, "*.json"))
			if err != nil || len(records) != 1 {
				t.Fatalf("records after the first run: %v, %v; want one", records, err)
			}
			data, err := os.ReadFile(records[0])
			if err != nil {
				t.Fatal(err)
			}
			var rec map[string]any
			if err := json.Unmarshal(data, &rec); err != nil {
				t.Fatal(err)
			}
			stored, _ := rec["FilePath"].(string)
			if stored == "" {
				t.Fatalf("the record has no FilePath: %s", data)
			}
			// the same file under a name an earlier version could have saved
			rec["FilePath"] = filepath.Dir(stored) + string(filepath.Separator) + "." +
				string(filepath.Separator) + filepath.Base(stored)
			if data, err = json.Marshal(rec); err != nil {
				t.Fatal(err)
			}
			testsupport.WriteFile(t, records[0], data)
			if test.records == 2 {
				// a second record of the file under another such name
				rec["Id"] = "second-record"
				rec["FilePath"] = filepath.Dir(stored) + string(filepath.Separator) + "." +
					string(filepath.Separator) + "." + string(filepath.Separator) + filepath.Base(stored)
				if data, err = json.Marshal(rec); err != nil {
					t.Fatal(err)
				}
				testsupport.WriteFile(t, filepath.Join(libDir, "second-record.json"), data)
			}

			testsupport.ReadOnlyDir(t, libDir)

			out.Reset()
			code := run([]string{"-config-dir", confDir, book}, &out, ui(test.move))
			if code != test.code {
				t.Errorf("exit code = %d, want %d; standard error %q", code, test.code, out.String())
			}
			if !strings.Contains(out.String(), "cannot move the library record of") {
				t.Errorf("standard error = %q, want the record that was not moved told", out.String())
			}
			if test.records == 2 && !strings.Contains(out.String(), "cannot merge the library records of") {
				t.Errorf("standard error = %q, want the records that were not merged told", out.String())
			}
		})
	}
}

func TestRunOldHomeNotice(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("HOME differs from the home directory only on Windows")
	}
	oldHome := t.TempDir()
	if err := os.MkdirAll(filepath.Join(oldHome, ".rionnag", "termfb2"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("HOME", oldHome)
	// a new installation: the system's directories, not the runner's
	t.Setenv("AppData", t.TempDir())
	t.Setenv("LocalAppData", t.TempDir())
	t.Setenv(cf.ConfigDirEnv, "")
	book := sampleBook(t, t.TempDir())

	// After the UI, and after an error of the UI as well.
	code, stderr, ui := runWith(t, errors.New("cannot save"), book)
	if code != exitError || !ui.started {
		t.Errorf("exit code %d, UI started %v; want %d and the UI", code, ui.started, exitError)
	}
	lines := strings.Split(strings.TrimSuffix(stderr, "\n"), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "termreader: note: ") || !strings.Contains(lines[0], oldHome) ||
		lines[1] != "termreader: cannot save" {
		t.Errorf("standard error = %q, want the note and then the error", stderr)
	}

	// Once only.
	code, stderr, _ = runWith(t, nil, book)
	if code != 0 || stderr != "" {
		t.Errorf("second start: exit code %d, standard error %q; want 0 and nothing", code, stderr)
	}
}

// A configuration file with problems is told about after the UI has
// closed, once: the UI hides whatever is written before it starts, and
// brings it back when it closes. The program runs and the exit code does
// not change.
func TestRunConfigProblems(t *testing.T) {
	saveErr := errors.New("cannot save the last file: disk full")

	tests := []struct {
		name   string
		config string
		uiErr  error
		code   int
		// what is written after the UI; @file is the configuration file
		after string
	}{
		{"clean configuration", "useDb = 0\njustify = 1\n", nil, 0, ""},
		{
			"problems", "textColour = red\njustify = yes\n", nil, 0,
			"termreader: @file:1: unknown option \"textColour\"; the options are useDb, textColor, backColor, justify, readerMouse, readerClickArea, readerPages, readerMaxWidth, readerParagraphSpace, readerMargin, readerTopLine, readerSearch, readerBookStyles, readerBoxes, readerStyles, readerEndMark and readerEndSpace\n" +
				"termreader: @file:2: justify = \"yes\" is not on or off; use 1, on or true, or 0, off or false. It stays off\n",
		},
		{
			"problems and an error of the UI", "backColor = purple\n", saveErr, exitError,
			"termreader: @file:1: backColor: \"purple\" is not a colour, bold, bright, underline or reverse; backColor stays as it was\n" +
				"termreader: cannot save the last file: disk full\n",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			confDir := filepath.Join(dir, "conf")
			book := sampleBook(t, dir)
			if err := os.MkdirAll(confDir, 0o755); err != nil {
				t.Fatal(err)
			}
			file := testsupport.WriteFile(t, filepath.Join(confDir, "termreader.conf"), []byte(test.config))

			var out bytes.Buffer
			atStart := "@not started"
			startUI := func(*cf.Config, *app.Session, *app.Book) error {
				atStart = out.String()
				return test.uiErr
			}
			code := run([]string{"-config-dir", confDir, book}, &out, startUI)

			if code != test.code {
				t.Errorf("exit code = %d, want %d", code, test.code)
			}
			if atStart != "" {
				t.Errorf("before the UI: %q, want nothing", atStart)
			}
			if want := strings.ReplaceAll(test.after, "@file", file); out.String() != want {
				t.Errorf("after the UI: %q, want %q", out.String(), want)
			}
		})
	}
}

// A problem in the configuration is told about also when the program stops
// before the UI, before the error.
func TestRunConfigProblemsBeforeAnError(t *testing.T) {
	confDir := t.TempDir()
	file := testsupport.WriteFile(t, filepath.Join(confDir, "termreader.conf"), []byte("useDb = maybe\n"))

	code, stderr, ui := runWith(t, nil, "-config-dir", confDir)
	want := "termreader: " + file + ":1: useDb = \"maybe\" is not on or off; use 1, on or true, or 0, off or false. It stays on\n" +
		"termreader: no book to open\n\n" + usageText
	if code != exitUsage || stderr != want || ui.started {
		t.Errorf("exit code %d, UI started %v, standard error %q; want %d, no UI and %q", code, ui.started, stderr, exitUsage, want)
	}
}

// -o sets an option over the configuration file; it can be given more than
// once. A bad one is an error of the command line.
func TestRunOptionFlag(t *testing.T) {
	tests := []struct {
		name    string
		opts    []string
		justify bool
		text    cf.Colour
		code    int
		stderr  string
	}{
		{"none", nil, false, cf.Colour{Name: cf.ColourRed}, 0, ""},
		{"wins over the file", []string{"-o", "justify=1", "-o", "textColor=green"},
			true, cf.Colour{Name: cf.ColourGreen}, 0, ""},
		{"the last one wins", []string{"-o", "justify=1", "-o", "justify=0"}, false, cf.Colour{Name: cf.ColourRed}, 0, ""},
		{"unknown option", []string{"-o", "justfy=1"}, false, cf.Colour{}, exitUsage,
			"termreader: -o justfy=1: unknown option \"justfy\"; the options are useDb, textColor, backColor, justify, readerMouse, readerClickArea, readerPages, readerMaxWidth, readerParagraphSpace, readerMargin, readerTopLine, readerSearch, readerBookStyles, readerBoxes, readerStyles, readerEndMark and readerEndSpace\n\n" + usageText},
		{"bad value", []string{"-o", "justify=1", "-o", "useDb=no"}, false, cf.Colour{}, exitUsage,
			"termreader: -o useDb=no: useDb = \"no\" is not on or off; use 1, on or true, or 0, off or false\n\n" + usageText},
		{"readerClickArea out of range", []string{"-o", "readerClickArea=51"}, false, cf.Colour{}, exitUsage,
			"termreader: -o readerClickArea=51: readerClickArea = \"51\" is not a number from 0 to 50\n\n" + usageText},
		{"readerClickArea no number", []string{"-o", "readerClickArea=half"}, false, cf.Colour{}, exitUsage,
			"termreader: -o readerClickArea=half: readerClickArea = \"half\" is not a number from 0 to 50\n\n" + usageText},
		{"readerEndMark a text", []string{"-o", "readerEndMark=* * *"}, false, cf.Colour{Name: cf.ColourRed}, 0, ""},
		{"readerEndMark empty", []string{"-o", "readerEndMark="}, false, cf.Colour{}, exitUsage,
			"termreader: -o readerEndMark=: readerEndMark = \"\" is empty; use on, off or the text to show\n\n" + usageText},
		{"readerEndSpace out of range", []string{"-o", "readerEndSpace=51"}, false, cf.Colour{}, exitUsage,
			"termreader: -o readerEndSpace=51: readerEndSpace = \"51\" is not a number from 0 to 50\n\n" + usageText},
		{"readerEndSpace no number", []string{"-o", "readerEndSpace=tenth"}, false, cf.Colour{}, exitUsage,
			"termreader: -o readerEndSpace=tenth: readerEndSpace = \"tenth\" is not a number from 0 to 50\n\n" + usageText},
		{"not an option", []string{"-o", "justify"}, false, cf.Colour{}, exitUsage,
			"termreader: -o justify: \"justify\" is not an option: an option is name=value\n\n" + usageText},
		{"no value", []string{"-o"}, false, cf.Colour{}, exitUsage, "flag needs an argument: -o\n" + usageText},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			confDir := filepath.Join(dir, "conf")
			book := sampleBook(t, dir)
			if err := os.MkdirAll(confDir, 0o755); err != nil {
				t.Fatal(err)
			}
			testsupport.WriteFile(t, filepath.Join(confDir, "termreader.conf"), []byte("justify = 0\ntextColor = red\n"))

			args := append([]string{"-config-dir", confDir}, test.opts...)
			if test.name != "no value" {
				args = append(args, book)
			}
			code, stderr, ui := runWith(t, nil, args...)
			if code != test.code || stderr != test.stderr {
				t.Errorf("exit code %d, standard error %q; want %d and %q", code, stderr, test.code, test.stderr)
			}
			if test.code != 0 {
				if ui.started {
					t.Errorf("the UI was started")
				}
				return
			}
			if !ui.started {
				t.Fatal("the UI was not started")
			}
			if ui.conf.Justify != test.justify || ui.conf.TextColor != test.text {
				t.Errorf("justify %v, text colour %+v; want %v and %+v", ui.conf.Justify, ui.conf.TextColor, test.justify, test.text)
			}
			if want := map[bool]string{true: "* * *", false: cf.DefaultEndMark}[test.name == "readerEndMark a text"]; ui.conf.EndMark.Text() != want {
				t.Errorf("the end mark is %q, want %q", ui.conf.EndMark.Text(), want)
			}
		})
	}
}

// -o useDb=0 turns the library off for this start.
func TestRunOptionFlagUseDb(t *testing.T) {
	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf")
	book := sampleBook(t, dir)

	code, stderr, ui := runWith(t, nil, "-config-dir", confDir, "-o", "useDb=0", book)
	if code != 0 || stderr != "" || !ui.started || ui.conf.UseDb {
		t.Errorf("exit code %d, standard error %q, UI started %v, useDb %v; want 0, nothing, the UI and false",
			code, stderr, ui.started, ui.conf.UseDb)
	}
}

// A book that cannot be read at all is refused before the UI starts, damaged
// or not, with the exit code of a failure (issue #117 changes nothing here).
func TestRunDamagedBookWithoutText(t *testing.T) {
	dir := t.TempDir()
	book := testsupport.WriteFile(t, filepath.Join(dir, "early.fb2"), []byte(`<FictionBook><description><title-info><book-title>Brok`))
	code, stderr, ui := runWith(t, nil, "-config-dir", filepath.Join(dir, "conf"), book)
	if code != exitError || ui.started || !strings.Contains(stderr, "the book is damaged") {
		t.Errorf("exit code %d, UI started %v, standard error %q; want %d, no UI and the damage", code, ui.started, stderr, exitError)
	}
}

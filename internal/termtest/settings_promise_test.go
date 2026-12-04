//go:build terminal

package termtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/harleypig/termreader"
	"github.com/harleypig/termreader/internal/fb2text"
)

// The promise of the settings screen (issue #168) on the file a person
// wrote, through the real program: whatever the program does to the
// settings file, everything in it that was not changed stays byte for byte,
// and it never writes the file unless Save was chosen. The unit tests of the
// writer (internal/config) show each form of line on its own; these show it
// through the key presses a reader makes, the start that reads the file and
// the way the program ends.

// settingsOldTime is the modification time a settings file is given before
// the program starts, far enough back that a rewrite with the same bytes
// still shows as a new time.
var settingsOldTime = time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)

// agedSettingsConf writes text as the settings file in confDir, named name,
// with settingsOldTime as its modification time.
func agedSettingsConf(t *testing.T, confDir, name, text string) string {
	t.Helper()
	if err := os.MkdirAll(confDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(confDir, name)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, settingsOldTime, settingsOldTime); err != nil {
		t.Fatal(err)
	}
	return path
}

// settingsUntouched fails unless the settings file at path holds want, still
// has settingsOldTime, and nothing beside it is a temporary file of the
// writer or a second settings file.
//
// Goes red on a write with the same bytes (the time), a write with other
// bytes, a new file left beside it by a save that was cut short (any name
// ending in .tmp), or a termreader.conf made beside an old termfb2.conf.
func settingsUntouched(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("cannot read the settings file: %v", err)
	}
	if string(data) != want {
		t.Errorf("the settings file = %q, want it as it was, %q", data, want)
	}
	if info, err := os.Stat(path); err != nil {
		t.Fatal(err)
	} else if !info.ModTime().Equal(settingsOldTime) {
		t.Errorf("the settings file was written: its time is %v, want %v", info.ModTime(), settingsOldTime)
	}
	settingsNothingBeside(t, path)
}

// settingsNothingBeside fails if the directory of the settings file at path
// holds a temporary file or a settings file other than path.
func settingsNothingBeside(t *testing.T, path string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasSuffix(name, ".tmp") ||
			(strings.Contains(name, ".conf") && name != filepath.Base(path)) {
			t.Errorf("beside the settings file there is %s", name)
		}
	}
}

// settingsChangeJustify opens the settings screen and switches justify with
// Right, waiting for the row to say it was changed.
func settingsChangeJustify(s *Session, to string) {
	s.t.Helper()
	openSettingsScreen(s)
	settingsSelect(s, settingsRowJustify)
	s.Press("Right")
	waitSettingsRow(s, "justify", to, "changed here")
}

// Every way out of the screen and the program that is not Save, with a
// change pending, leaves the settings file as it was: its bytes, its time,
// and nothing beside it.
//
// Goes red if Drop, This run, the keys q and Ctrl+C on the screen, or
// Ctrl+Q twice on the screen or on its question write the file at all.
func TestSettingsNotWrittenUnlessSaved(t *testing.T) {
	const conf = "# mine\r\njustify = 0\r\n"
	ways := []struct {
		name  string
		leave func(s *Session)
	}{
		{"Escape, Drop, then quit", func(s *Session) {
			settingsScreenAnswer(s, 2)
			s.Quit()
		}},
		{"Escape, This run, then quit", func(s *Session) {
			settingsScreenAnswer(s, 1)
			s.Quit()
		}},
		{"Escape, Escape on the question, then quit", func(s *Session) {
			s.Press("Escape")
			s.WaitFor("Settings changed")
			s.Press("Escape")
			s.WaitGone("Settings changed")
			s.WaitFor(settingsScreenTitle)
			s.Quit()
		}},
		{"q and Ctrl+C on the screen, then quit", func(s *Session) {
			s.Press("q", "C-c")
			// the keys are handled in order: once Down has moved the
			// selection, q and Ctrl+C were handled and changed nothing
			s.Press("Down")
			waitSettingsRow(s, "justify", "on", "changed here")
			if !s.Running() {
				s.t.Fatal("q or Ctrl+C on the settings screen ended the program")
			}
			s.Quit()
		}},
		{"Ctrl+Q twice on the screen", func(s *Session) {
			s.Quit()
		}},
		{"Ctrl+Q twice on the question", func(s *Session) {
			s.Press("Escape")
			s.WaitFor("Settings changed")
			s.Quit()
		}},
	}
	for _, way := range ways {
		t.Run(way.name, func(t *testing.T) {
			dir := t.TempDir()
			confDir := filepath.Join(dir, "conf")
			path := agedSettingsConf(t, confDir, "termreader.conf", conf)
			s := Start(t, Options{Dir: dir, ConfDir: confDir, Spaced: true}, settingsScreenBook(t, dir))
			s.WaitTitle("Settings Sample")

			settingsChangeJustify(s, "on")
			way.leave(s)
			if s.Running() {
				t.Fatal("the program did not end")
			}
			settingsUntouched(t, path, conf)
		})
	}
}

// Save through the real program, from files a person might really have:
// one setting, justify, is changed on the screen and saved, and the file
// afterwards is the file before with that one line changed, every other
// byte as it was. want is written out in full, so a test cannot agree with
// the writer by computing what the writer computes.
//
// Goes red if a save changes any byte but the value of justify on the line
// the reader obeys: a byte order mark lost, a line end changed, a comment,
// a blank line or a line the reader does not know changed or moved, the
// old file name passed over for a new file, or the new line added where an
// existing or commented-out one should have taken it.
func TestSettingsSaveKeepsEveryOtherByte(t *testing.T) {
	// A Windows checkout made before .gitattributes kept the example's LF
	// lines gives the embedded example CRLF line ends; the cases below write
	// their own line ends, so they start from the example with LF.
	plainExample := strings.ReplaceAll(termreader.ConfigExample, "\r\n", "\n")
	example := strings.NewReplacer(
		"\n#readerPages = one\n", "\nreaderPages = one\n## two pages make my eyes hurt\n",
		"\n#justify = 1\n", "\n## I like ragged lines\njustify = 0\n",
	).Replace(plainExample)
	exampleWant := strings.Replace(example, "\njustify = 0\n", "\njustify = 1\n", 1)
	if example == plainExample || exampleWant == example {
		t.Fatal("the example has not the lines this test switches on")
	}
	bom := string([]byte{0xef, 0xbb, 0xbf})

	files := []struct {
		// shown is what the screen shows for justify before the change.
		name, file, before, want, shown string
	}{
		{"the example with options switched on and comments added", "termreader.conf",
			example, exampleWant, "off"},
		{"Windows line ends", "termreader.conf",
			"## mine\r\n\r\nreaderPages = one\r\njustify = false\r\nnoSuchOption = 3\r\n",
			"## mine\r\n\r\nreaderPages = one\r\njustify = true\r\nnoSuchOption = 3\r\n", "off"},
		{"a byte order mark on the line of the option", "termreader.conf",
			bom + "justify = off\n# after\n",
			bom + "justify = on\n# after\n", "off"},
		{"a byte order mark and Windows line ends", "termreader.conf",
			bom + "# mine\r\njustify = 0\r\n",
			bom + "# mine\r\njustify = 1\r\n", "off"},
		{"the option twice: the line the reader obeys", "termreader.conf",
			"justify = 1\n# I changed my mind\njustify = 0\n",
			"justify = 1\n# I changed my mind\njustify = 1\n", "off"},
		{"a tab between name and value", "termreader.conf",
			"justify\t=\t0\t\n",
			"justify\t=\t1\t\n", "off"},
		{"the old file name termfb2.conf", "termfb2.conf",
			"# from termfb2\njustify = 0\n",
			"# from termfb2\njustify = 1\n", "off"},
		{"no option at all", "termreader.conf",
			"# only my words\n\n## and more\n",
			"# only my words\n\n## and more\njustify = on\n", "off"},
		{"an empty file", "termreader.conf",
			"",
			"justify = on\n", "off"},
		{"no line end on the last line", "termreader.conf",
			"# mine\r\njustify = 0",
			"# mine\r\njustify = 1", "off"},
		// No value can hold #, and the example says there are no comments at
		// the end of a line: the reader takes "1 # mine" for a wrong value
		// and goes by the default. The value is what Save replaces, the
		// words after # with it, as the line is then the one the reader
		// obeys.
		{"a comment after the value", "termreader.conf",
			"# mine\njustify = 1 # mine\n",
			"# mine\njustify = on\n", "off"},
	}
	for _, f := range files {
		t.Run(f.name, func(t *testing.T) {
			dir := t.TempDir()
			confDir := filepath.Join(dir, "conf")
			path := agedSettingsConf(t, confDir, f.file, f.before)
			s := Start(t, Options{Dir: dir, ConfDir: confDir, Spaced: true}, settingsScreenBook(t, dir))
			s.WaitTitle("Settings Sample")

			// The start read the file as the test says it does: a test of a
			// file the reader did not read the line of would prove nothing.
			openSettingsScreen(s)
			s.waitFor("justify = "+f.shown, func(screen []string) bool {
				for _, line := range screen {
					if n, v, _ := settingsScreenRow(line); n == "justify" {
						return v == f.shown
					}
				}
				return false
			})
			settingsSelect(s, settingsRowJustify)
			s.Press("Right")
			waitSettingsRow(s, "justify", "on", "changed here")
			settingsScreenAnswer(s, 0)
			waitBottomLine(s, "╚", settingsScreenNotice("settings saved to", path, 80))
			if got := readSettingsScreenConf(t, path); got != f.want {
				t.Errorf("after the save the file is\n%q\nwant\n%q", got, f.want)
			}
			settingsNothingBeside(t, path)
			if code := s.Quit(); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
		})
	}
}

// Two readers open on one settings file. Each saves a different setting,
// and the file holds both; then each saves the same setting, and the one
// saved last is in the file with nothing else lost. An editor that saves
// the file between the screen opening and Save keeps its line.
//
// Goes red if a save writes back the file as the program read it at its
// start or when the screen opened (the other reader's line, or the
// editor's, lost), or if a save changes more than its own line.
func TestSettingsTwoReadersOneFile(t *testing.T) {
	const conf = "# shared\njustify = 0\nreaderMaxWidth = 70\n"
	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf")
	path := agedSettingsConf(t, confDir, "termreader.conf", conf)
	dirA, dirB := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	for _, d := range []string{dirA, dirB} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	a := Start(t, Options{Dir: dirA, ConfDir: confDir, Spaced: true}, settingsScreenBook(t, dirA))
	b := Start(t, Options{Dir: dirB, ConfDir: confDir, Spaced: true}, settingsScreenBook(t, dirB))
	a.WaitTitle("Settings Sample")
	b.WaitTitle("Settings Sample")

	// a different setting in each, both screens open before either saves
	settingsChangeJustify(a, "on")
	openSettingsScreen(b)
	settingsSelect(b, settingsRowMaxWidth)
	b.Press("Right")
	waitSettingsRow(b, "readerMaxWidth", "80", "changed here")
	settingsScreenAnswer(a, 0)
	settingsScreenAnswer(b, 0)
	const both = "# shared\njustify = 1\nreaderMaxWidth = 80\n"
	if got := readSettingsScreenConf(t, path); got != both {
		t.Fatalf("after two saves of two settings the file is %q, want %q", got, both)
	}

	// The same setting in each: the last save is the one in the file. b
	// never read a's justify, nor a b's width: each saves only what it
	// changed, so neither puts back the value it started with.
	settingsChangeJustify(b, "on")
	settingsChangeJustify(a, "off")
	settingsScreenAnswer(b, 0)
	settingsScreenAnswer(a, 0)
	const last = "# shared\njustify = 0\nreaderMaxWidth = 80\n"
	if got := readSettingsScreenConf(t, path); got != last {
		t.Fatalf("after the second two saves the file is %q, want %q", got, last)
	}

	// an editor saves the file while the screen is open
	openSettingsScreen(a)
	edited := last + "## added in an editor\nreaderPages = two\n"
	if err := os.WriteFile(path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	settingsSelect(a, settingsRowJustify)
	a.Press("Right")
	settingsScreenAnswer(a, 0)
	want := strings.Replace(edited, "justify = 0", "justify = 1", 1)
	if got := readSettingsScreenConf(t, path); got != want {
		t.Errorf("a save after an edit meanwhile gives %q, want %q", got, want)
	}
	settingsNothingBeside(t, path)
}

// Drop puts the reader back exactly as it was before the screen opened: in
// the middle of the book, a search kept with its mark on the screen, every
// setting from the colours to the width of a page changed while the screen
// covers the reader, and then dropped. The whole screen and its colours are compared, not only
// the rows of text.
//
// Goes red if Drop leaves any setting of the screen in force (a colour, the
// justification, two pages, the width), loses the search or its mark, or
// moves the place in the book.
func TestSettingsDropPutsTheWholeScreenBack(t *testing.T) {
	s, book, _ := settingsScreenStart(t, "")
	wide := settingsScreenFormat(t, book, settingsScreenWidth, false)
	s.Press("/")
	s.Type("Paragraph 05")
	s.Press("Enter")
	s.Press("Down", "Down")
	waitReaderRows(s, "two rows past the match", wide, settingsDropTop(t, wide)+2)
	before, colours := strings.Join(s.Screen(), "\n"), s.Colours()

	openSettingsScreen(s)
	// every row from textColor to readerMaxWidth one step on
	for range settingsRowMaxWidth {
		s.Press("Down", "Right")
	}
	waitSettingsRow(s, "readerMaxWidth", "20", "changed here")
	if s.Colours() == colours {
		t.Fatal("the changes on the settings screen changed no colour: the test cannot see a colour left in force")
	}
	settingsScreenAnswer(s, 2)
	s.waitFor("the screen as before the settings", func(screen []string) bool {
		return strings.Join(screen, "\n") == before && s.Colours() == colours
	})
}

// settingsDropTop returns the row of the book that begins paragraph 5, where
// a search for it puts the top.
func settingsDropTop(t *testing.T, rows []fb2text.Row) int {
	t.Helper()
	for i, row := range rows {
		if strings.HasPrefix(strings.TrimSpace(row.Text), "Paragraph 05 (") {
			return i
		}
	}
	t.Fatal("no row of the book begins paragraph 5")
	return -1
}

// The places the settings can live, without the directory the tests
// otherwise give: -config-dir, and under a home directory of the test an
// earlier installation (.rionnag/termfb2) and the standard directories. The
// screen saves to the file this start reads, makes it there when there is
// none, and a start with -paths afterwards names that file.
//
// Goes red if a save goes anywhere but the directory this start reads its
// settings from, or makes a second settings file elsewhere.
func TestSettingsSaveWhereTheSettingsAre(t *testing.T) {
	if noWrap != "" {
		t.Skip("the home directory of the Windows console is not set by HOME")
	}
	places := []struct {
		name    string
		confDir func(home string) string
		args    func(home string) []string
		file    string
		made    bool
	}{
		{"-config-dir, no file yet", func(h string) string { return filepath.Join(h, "given") },
			func(h string) []string { return []string{"-config-dir", filepath.Join(h, "given")} }, "termreader.conf", true},
		{"an earlier installation", func(h string) string { return filepath.Join(h, ".rionnag", "termfb2") },
			func(string) []string { return nil }, "termfb2.conf", false},
		{"the standard directory, no file yet", func(h string) string { return filepath.Join(h, "xdgconf", "termreader") },
			func(string) []string { return nil }, "termreader.conf", true},
	}
	for _, p := range places {
		t.Run(p.name, func(t *testing.T) {
			dir := t.TempDir()
			home := filepath.Join(dir, "home")
			confDir := p.confDir(home)
			path := filepath.Join(confDir, p.file)
			if !p.made {
				agedSettingsConf(t, confDir, p.file, "justify = 0\n")
			} else if err := os.MkdirAll(home, 0o755); err != nil {
				t.Fatal(err)
			}
			env := []string{
				"TERMREADER_CONFIG_DIR=", "TERMFB2_CONFIG_DIR=",
				"HOME=" + home,
				"XDG_CONFIG_HOME=" + filepath.Join(home, "xdgconf"),
				"XDG_DATA_HOME=" + filepath.Join(home, "xdgdata"),
			}
			book := settingsScreenBook(t, dir)
			s := Start(t, Options{Dir: dir, ConfDir: confDir, Env: env, Spaced: true}, append(p.args(home), book)...)
			s.WaitTitle("Settings Sample")

			settingsChangeJustify(s, "on")
			settingsScreenAnswer(s, 0)
			words := "settings saved to"
			if p.made {
				words = "settings file made:"
			}
			waitBottomLine(s, "╚", settingsScreenNotice(words, path, 80))
			if got := readSettingsScreenConf(t, path); !strings.Contains(got, "\njustify = 1\n") &&
				!strings.HasPrefix(got, "justify = 1\n") {
				t.Errorf("the file at %s does not have justify switched on:\n%s", path, got)
			}
			settingsNothingBeside(t, path)
			s.Quit()

			// -paths of a start with the same environment names that file
			sp := Start(t, Options{Dir: dir, ConfDir: confDir, Env: env, Spaced: true}, append(p.args(home), "-paths")...)
			sp.WaitExit()
			if out := strings.Join(sp.Screen(), ""); !strings.Contains(withoutSpace(out), withoutSpace(path)) {
				t.Errorf("-paths does not name %s:\n%s", path, strings.Join(sp.Screen(), "\n"))
			}
		})
	}
}

package config

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/harleypig/termreader"
	"github.com/harleypig/termreader/internal/common"
)

// bom is the byte order mark, from its bytes, so that no test source holds
// an invisible character.
var bom = string([]byte{0xef, 0xbb, 0xbf})

// lineEdit is what a write should do to a file: replace line Line, from 0,
// with Text, keeping its line end; or with Line -1 add Added, line end and
// all, at the end.
type lineEdit struct {
	Line  int
	Text  string
	Added string
}

// assertOnlyLineChanged fails unless after is before with edit and nothing
// else: every other byte, the line ends included, the same. When a line is
// added, the last line before it may only gain a line end.
func assertOnlyLineChanged(t *testing.T, before, after []byte, edit lineEdit) {
	t.Helper()
	old := bytes.SplitAfter(before, []byte("\n"))
	got := bytes.SplitAfter(after, []byte("\n"))
	if len(old[len(old)-1]) == 0 {
		old = old[:len(old)-1]
	}
	if len(got[len(got)-1]) == 0 {
		got = got[:len(got)-1]
	}

	if edit.Line < 0 {
		if len(got) != len(old)+1 {
			t.Fatalf("%d lines, want %d with one added:\nbefore %q\nafter  %q", len(got), len(old)+1, before, after)
		}
		for i, line := range old {
			gained := i == len(old)-1 && !bytes.HasSuffix(line, []byte("\n")) &&
				bytes.HasPrefix(got[i], line) && (len(got[i])-len(line) <= 2) && bytes.HasSuffix(got[i], []byte("\n"))
			if !bytes.Equal(line, got[i]) && !gained {
				t.Errorf("line %d: %q, want %q as it was", i+1, got[i], line)
			}
		}
		if string(got[len(old)]) != edit.Added {
			t.Errorf("the line added is %q, want %q", got[len(old)], edit.Added)
		}
		return
	}

	if len(got) != len(old) {
		t.Fatalf("%d lines, want %d:\nbefore %q\nafter  %q", len(got), len(old), before, after)
	}
	for i, line := range old {
		if i != edit.Line {
			if !bytes.Equal(line, got[i]) {
				t.Errorf("line %d: %q, want %q as it was", i+1, got[i], line)
			}
			continue
		}
		end := line[len(bytes.TrimRight(line, "\r\n")):]
		if want := append([]byte(edit.Text), end...); !bytes.Equal(got[i], want) {
			t.Errorf("line %d: %q, want %q", i+1, got[i], want)
		}
	}
}

// saveInto writes content as the settings file of a new directory, saves
// changes into it, and returns the configuration, the bytes before and
// after.
func saveInto(t *testing.T, content string, changes ...Change) (*Config, []byte, []byte) {
	t.Helper()
	dir := t.TempDir()
	writeConfig(t, dir, content)
	conf := mustInitConfigIn(t, dir)
	if _, _, err := conf.SaveSettings(changes); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	after, err := os.ReadFile(filepath.Join(dir, common.CONFIGFILE))
	if err != nil {
		t.Fatal(err)
	}
	return conf, []byte(content), after
}

// Only the changed line differs, over files of every kind, and the reader
// reads the result with the problems it had before and the new value.
func TestSaveSettingsOnlyThisLine(t *testing.T) {
	long := strings.Repeat("x", 10000)
	tests := []struct {
		name    string
		content string
		change  Change
		edit    lineEdit
	}{
		{"comments and lines that are not options",
			"## mine\n# justify = 1\nfoo bar\nunknown = 3\n\nreaderPages = one\n// x\n",
			Change{"readerPages", "two"}, lineEdit{Line: 5, Text: "readerPages = two"}},
		{"byte order mark", bom + "readerPages = one\n# c\n",
			Change{"readerPages", "two"}, lineEdit{Line: 0, Text: bom + "readerPages = two"}},
		{"Windows line ends", "a = b\r\nreaderPages=one\r\n# c\r\n",
			Change{"readerPages", "two"}, lineEdit{Line: 1, Text: "readerPages=two"}},
		{"mixed line ends", "# x\r\nreaderPages = one\n# y\r\n",
			Change{"readerPages", "two"}, lineEdit{Line: 1, Text: "readerPages = two"}},
		{"no last line end", "# c\nreaderPages = one",
			Change{"readerPages", "two"}, lineEdit{Line: 1, Text: "readerPages = two"}},
		{"spaces kept", "\t readerPages  =   one \t\n",
			Change{"readerPages", "two"}, lineEdit{Line: 0, Text: "\t readerPages  =   two \t"}},
		{"name spelling kept", "READERPAGES=One\n",
			Change{"readerPages", "two"}, lineEdit{Line: 0, Text: "READERPAGES=two"}},
		{"an option twice: the last line", "readerPages = one\n# c\nreaderPages = two\n",
			Change{"readerPages", "auto"}, lineEdit{Line: 2, Text: "readerPages = auto"}},
		{"an option twice, the last value wrong", "readerPages = one\nreaderPages = three\n",
			Change{"readerPages", "auto"}, lineEdit{Line: 1, Text: "readerPages = auto"}},
		{"commented out twice: the last", "#readerPages = one\nx\n# readerPages = two\n",
			Change{"readerPages", "auto"}, lineEdit{Line: 2, Text: "readerPages = auto"}},
		{"commented out and indented", "  #readerPages = one\n",
			Change{"readerPages", "auto"}, lineEdit{Line: 0, Text: "  readerPages = auto"}},
		{"explanation is not switched on", "## readerPages = one\n",
			Change{"readerPages", "two"}, lineEdit{Line: -1, Added: "readerPages = two\n"}},
		{"a very long line", long + "\nreaderPages = one\n" + long + "\n",
			Change{"readerPages", "two"}, lineEdit{Line: 1, Text: "readerPages = two"}},
		{"on and off keep their spelling", "justify = TRUE\n",
			Change{"justify", "off"}, lineEdit{Line: 0, Text: "justify = false"}},
		{"an empty value", "readerMaxWidth =\n",
			Change{"readerMaxWidth", "80"}, lineEdit{Line: 0, Text: "readerMaxWidth = 80"}},
		{"a # after the value is part of the value", "readerPages = one # mine\n",
			Change{"readerPages", "two"}, lineEdit{Line: 0, Text: "readerPages = two"}},
		{"added at the end", "# c\n",
			Change{"readerPages", "two"}, lineEdit{Line: -1, Added: "readerPages = two\n"}},
		{"added, no last line end", "# c",
			Change{"readerPages", "two"}, lineEdit{Line: -1, Added: "readerPages = two"}},
		{"added, Windows line ends", "# c\r\n",
			Change{"readerPages", "two"}, lineEdit{Line: -1, Added: "readerPages = two\r\n"}},
		{"added, Windows line ends, no last", "# b\r\n# c",
			Change{"readerPages", "two"}, lineEdit{Line: -1, Added: "readerPages = two"}},
		{"added to an empty file", "",
			Change{"readerPages", "two"}, lineEdit{Line: -1, Added: "readerPages = two\n"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conf, before, after := saveInto(t, tt.content, tt.change)
			if tt.content == "" {
				if string(after) != tt.edit.Added {
					t.Errorf("got %q, want %q", after, tt.edit.Added)
				}
			} else {
				assertOnlyLineChanged(t, before, after, tt.edit)
			}

			if tt.name == "added, Windows line ends, no last" && !bytes.HasPrefix(after, []byte("# b\r\n# c\r\n")) {
				t.Errorf("the last line gained %q, want the file's own line end", after)
			}

			// no new problem; one on the changed line is gone
			reread := mustInitConfigIn(t, conf.settingsPath)
			had := map[string]bool{}
			for _, p := range conf.Problems() {
				had[p.String()] = true
			}
			for _, p := range reread.Problems() {
				if !had[p.String()] {
					t.Errorf("a new problem: %v", p)
				}
			}
			row, _ := findRow(tt.change.Name)
			if want, _ := row.plain(tt.change.Value); row.value(reread) != want {
				t.Errorf("the reader reads %s = %q, want %q", row.name, row.value(reread), want)
			}
		})
	}
}

// Goes red if a save refuses a file with a line too long for the reader,
// changes such a line, takes one for the option's line or for its
// commented-out line, or leaves a file the reader then reads otherwise
// than the save meant. The reader reads past such a line (#160), so the
// writer keeps it byte for byte and sets the option on another line.
func TestSaveSettingsLineTooLongForTheReader(t *testing.T) {
	long := strings.Repeat("x", 70000)
	longOption := padTo("readerPages = one", maxSettingsLine+1)
	tests := []struct{ name, content, want string }{
		{"before the option's line", long + "\nreaderPages = one\n", long + "\nreaderPages = two\n"},
		{"the option's line itself", longOption + "\n", longOption + "\nreaderPages = two\n"},
		{"commented out", "#" + longOption + "\n", "#" + longOption + "\nreaderPages = two\n"},
		{"exactly the bound is changed", padTo("readerPages = one", maxSettingsLine) + "\n",
			padTo("readerPages = two", maxSettingsLine) + "\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, tt.content)
			conf := &Config{settingsPath: dir}

			if _, _, err := conf.SaveSettings([]Change{{"readerPages", "two"}}); err != nil {
				t.Fatalf("SaveSettings: %v", err)
			}
			if data, _ := os.ReadFile(filepath.Join(dir, common.CONFIGFILE)); string(data) != tt.want {
				t.Errorf("the file is %d bytes, want %d", len(data), len(tt.want))
			}
			if got := mustInitConfigIn(t, dir).Pages; got != PagesTwo {
				t.Errorf("the reader reads readerPages %v from the saved file, want two", pagesValues[got])
			}
		})
	}
}

// exampleValues are the plain values tried for each kind of setting.
func exampleValues(row settingRow) []string {
	switch row.kind {
	case KindOnOff:
		return onOffChoices
	case KindNumber:
		if row.max > 0 {
			return []string{strconv.Itoa(row.min), strconv.Itoa(row.max)}
		}
		return []string{"0", "20", "80", "500"}
	case KindNames:
		return append(TopLineNames(), DefaultTopLine, "title author", "pages lines percent author title")
	}
	return row.choices
}

// The example file, with each setting of the list set to each of its values
// in turn: the option's commented line is switched on and nothing else
// changes, and the reader reads that setting and no other, with no
// problems.
func TestSaveSettingsIntoTheExample(t *testing.T) {
	example := []byte(termreader.ConfigExample)
	lines := strings.Split(termreader.ConfigExample, "\n")

	for _, row := range settingRows {
		commentedAt := -1
		for i, line := range lines {
			if strings.HasPrefix(line, "#"+row.name+" =") {
				commentedAt = i
			}
		}
		if commentedAt < 0 {
			t.Fatalf("the example has no line #%s = ...", row.name)
		}
		oldValue := strings.TrimSpace(strings.SplitN(lines[commentedAt], "=", 2)[1])

		for _, value := range exampleValues(row) {
			t.Run(row.name+"="+value, func(t *testing.T) {
				_, before, after := saveInto(t, termreader.ConfigExample, Change{row.name, value})
				if !bytes.Equal(before, example) {
					t.Fatal("saveInto did not start from the example")
				}

				written := value
				if row.kind == KindOnOff {
					written = spelledLike(oldValue, value == "on")
				}
				assertOnlyLineChanged(t, before, after, lineEdit{Line: commentedAt, Text: row.name + " = " + written})

				dir := t.TempDir()
				if err := os.WriteFile(filepath.Join(dir, common.CONFIGFILE), after, 0o644); err != nil {
					t.Fatal(err)
				}
				reread := mustInitConfigIn(t, dir)
				if p := reread.Problems(); len(p) != 0 {
					t.Errorf("problems: %v", p)
				}
				for _, s := range reread.Settings() {
					want, source := s.Default, SourceDefault
					if s.Name == row.name {
						want, source = value, SourceFile
					} else if v, ok := coupledValue(row.name, value, s.Name); ok {
						// not in the file, it follows the one that is
						want = v
						if v != s.Default {
							source = SourceLinked
						}
					}
					if s.Value != want || s.Source != source {
						t.Errorf("%s = %q from %v, want %q from %v", s.Name, s.Value, s.Source, want, source)
					}
				}
			})
		}
	}
}

// No file yet: it is made from the example, then changed, and the path
// told. The directory is made where it was not there at start.
func TestSaveSettingsNoFileYet(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new", "termreader")
	conf := mustInitConfigIn(t, dir)

	path, created, err := conf.SaveSettings([]Change{{"justify", "on"}})
	if err != nil || !created || path != filepath.Join(dir, common.CONFIGFILE) {
		t.Fatalf("SaveSettings = %q, %v, %v; want %s made", path, created, err, filepath.Join(dir, common.CONFIGFILE))
	}
	after, _ := os.ReadFile(path)
	at := strings.Index(termreader.ConfigExample, "#justify = 1")
	line := strings.Count(termreader.ConfigExample[:at], "\n")
	assertOnlyLineChanged(t, []byte(termreader.ConfigExample), after, lineEdit{Line: line, Text: "justify = 1"})

	if _, created, err := conf.SaveSettings([]Change{{"justify", "off"}}); err != nil || created {
		t.Errorf("the second save: created %v, %v; want the file changed", created, err)
	}
}

// A file under the old name stays under it.
func TestSaveSettingsOldFileName(t *testing.T) {
	dir := t.TempDir()
	content := "# old\nreaderPages = one\n"
	if err := os.WriteFile(filepath.Join(dir, common.OLDCONFIGFILE), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	conf := mustInitConfigIn(t, dir)

	path, created, err := conf.SaveSettings([]Change{{"readerPages", "two"}})
	if err != nil || created || filepath.Base(path) != common.OLDCONFIGFILE {
		t.Fatalf("SaveSettings = %q, %v, %v; want %s changed", path, created, err, common.OLDCONFIGFILE)
	}
	after, _ := os.ReadFile(path)
	assertOnlyLineChanged(t, []byte(content), after, lineEdit{Line: 1, Text: "readerPages = two"})
	if exists(filepath.Join(dir, common.CONFIGFILE)) {
		t.Errorf("%s was made", common.CONFIGFILE)
	}
}

// assertSaveFails checks that a save into conf fails with the path of the
// file in the error, and leaves dir with the names and the file content it
// had.
func assertSaveFails(t *testing.T, conf *Config, dir string) {
	t.Helper()
	listing := func() (names []string, content string) {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			names = append(names, e.Name())
		}
		data, _ := os.ReadFile(filepath.Join(dir, common.CONFIGFILE))
		return names, string(data)
	}
	namesBefore, contentBefore := listing()

	path, _, err := conf.SaveSettings([]Change{{"readerPages", "two"}})
	var writeErr *SettingsWriteError
	if !errors.As(err, &writeErr) || writeErr.Path != path || !strings.Contains(err.Error(), path) {
		t.Errorf("err = %v, want a *SettingsWriteError with the path %s", err, path)
	}

	namesAfter, contentAfter := listing()
	if strings.Join(namesAfter, "|") != strings.Join(namesBefore, "|") || contentAfter != contentBefore {
		t.Errorf("changed: %v %q, was %v %q", namesAfter, contentAfter, namesBefore, contentBefore)
	}
}

func TestSaveSettingsCannotWrite(t *testing.T) {
	t.Run("a read-only file", func(t *testing.T) {
		dir := t.TempDir()
		writeConfig(t, dir, "readerPages = one\n")
		file := filepath.Join(dir, common.CONFIGFILE)
		if err := os.Chmod(file, 0o444); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(file, 0o644) })
		assertSaveFails(t, mustInitConfigIn(t, dir), dir)
	})

	t.Run("a directory that is gone", func(t *testing.T) {
		parent := t.TempDir()
		dir := filepath.Join(parent, "conf")
		writeConfig(t, dir, "readerPages = one\n")
		conf := mustInitConfigIn(t, dir)
		if err := os.RemoveAll(dir); err != nil {
			t.Fatal(err)
		}
		assertSaveFails(t, conf, parent)
		if exists(dir) {
			t.Error("the directory was made again")
		}
	})

	t.Run("a file in the way of the directory", func(t *testing.T) {
		parent := t.TempDir()
		if err := os.WriteFile(filepath.Join(parent, "file"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		assertSaveFails(t, &Config{settingsPath: filepath.Join(parent, "file", "conf")}, parent)
	})

	t.Run("the new file cannot be moved into place", func(t *testing.T) {
		dir := t.TempDir()
		writeConfig(t, dir, "readerPages = one\n")
		saved := renameFile
		renameFile = func(string, string) error { return fs.ErrPermission }
		t.Cleanup(func() { renameFile = saved })
		assertSaveFails(t, mustInitConfigIn(t, dir), dir)
	})

	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		return
	}
	t.Run("a directory without the right to write", func(t *testing.T) {
		dir := t.TempDir()
		writeConfig(t, dir, "readerPages = one\n")
		if err := os.Chmod(dir, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(dir, 0o755) })
		assertSaveFails(t, mustInitConfigIn(t, dir), dir)
	})
}

// The file is read at the moment of writing: an edit made to it since the
// start is kept, and a value edited on the changed line meanwhile is
// replaced, the rest of that line kept.
func TestSaveSettingsKeepsAnEditSinceTheStart(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, "justify = 1\nreaderPages = one\n")
	conf := mustInitConfigIn(t, dir)

	edited := "# added by hand\njustify = 1\nreaderMouse = select\nreaderPages =  two  \n"
	writeConfig(t, dir, edited)

	if _, _, err := conf.SaveSettings([]Change{{"justify", "off"}, {"readerPages", "auto"}}); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(filepath.Join(dir, common.CONFIGFILE))
	if want := "# added by hand\njustify = 0\nreaderMouse = select\nreaderPages =  auto  \n"; string(after) != want {
		t.Errorf("got %q, want %q", after, want)
	}
}

// A value given with -o for this start is not written; only the changes
// are.
func TestSaveSettingsCommandLineValueNotWritten(t *testing.T) {
	dir := t.TempDir()
	content := "# mine\n#justify = 1\nreaderPages = one\n"
	writeConfig(t, dir, content)
	conf := mustInitConfigIn(t, dir)
	if err := conf.SetOption("justify=1"); err != nil {
		t.Fatal(err)
	}

	if _, _, err := conf.SaveSettings([]Change{{"readerPages", "two"}}); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(filepath.Join(dir, common.CONFIGFILE))
	assertOnlyLineChanged(t, []byte(content), after, lineEdit{Line: 2, Text: "readerPages = two"})
	for _, s := range conf.Settings() {
		if s.Name == "justify" && (s.Source != SourceCommandLine || s.Value != "on") {
			t.Errorf("justify: %+v, want on from the command line", s)
		}
	}
}

// A settings file that is a symbolic link is written through: the link
// stays and the file it leads to changes.
func TestSaveSettingsThroughASymbolicLink(t *testing.T) {
	dir, elsewhere := t.TempDir(), t.TempDir()
	target := filepath.Join(elsewhere, "dotfiles.conf")
	content := "readerPages = one\n"
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, common.CONFIGFILE)
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("no symbolic link here: %v", err)
	}

	if _, _, err := mustInitConfigIn(t, dir).SaveSettings([]Change{{"readerPages", "two"}}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&fs.ModeSymlink == 0 {
		t.Errorf("the link was replaced: %v, %v", info, err)
	}
	after, _ := os.ReadFile(target)
	assertOnlyLineChanged(t, []byte(content), after, lineEdit{Line: 0, Text: "readerPages = two"})
	if entries, _ := os.ReadDir(elsewhere); len(entries) != 1 {
		t.Errorf("%d files beside the target, want it alone", len(entries))
	}
}

func TestSaveSettingsKeepsPermissionBits(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows keeps only a read-only bit")
	}
	for _, mode := range []fs.FileMode{0o600, 0o640, 0o664} {
		dir := t.TempDir()
		file := filepath.Join(dir, common.CONFIGFILE)
		writeConfig(t, dir, "readerPages = one\n")
		if err := os.Chmod(file, mode); err != nil {
			t.Fatal(err)
		}
		if _, _, err := mustInitConfigIn(t, dir).SaveSettings([]Change{{"readerPages", "two"}}); err != nil {
			t.Fatal(err)
		}
		if info, err := os.Stat(file); err != nil || info.Mode().Perm() != mode {
			t.Errorf("mode %v after the save (%v), want %v", info.Mode().Perm(), err, mode)
		}
	}
}

// Two saves at once: the file is whole afterwards, the result of one of
// them or of both one after the other, and no file is left beside it.
func TestSaveSettingsTwoWritersAtOnce(t *testing.T) {
	base := "# mine\nreaderPages = one\njustify = 0\n"
	results := map[string]bool{
		"# mine\nreaderPages = two\njustify = 0\n": true,
		"# mine\nreaderPages = one\njustify = 1\n": true,
		"# mine\nreaderPages = two\njustify = 1\n": true,
	}

	for range 50 {
		dir := t.TempDir()
		writeConfig(t, dir, base)
		first, second := mustInitConfigIn(t, dir), mustInitConfigIn(t, dir)

		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i, save := range []func() error{
			func() error { _, _, err := first.SaveSettings([]Change{{"readerPages", "two"}}); return err },
			func() error { _, _, err := second.SaveSettings([]Change{{"justify", "on"}}); return err },
		} {
			wg.Go(func() { errs[i] = save() })
		}
		wg.Wait()

		if errs[0] != nil || errs[1] != nil {
			t.Fatalf("two saves at once: %v", errs)
		}
		after, _ := os.ReadFile(filepath.Join(dir, common.CONFIGFILE))
		if !results[string(after)] {
			t.Fatalf("after two saves at once: %q (%v)", after, errs)
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 1 {
			t.Fatalf("%d files in the directory, want the settings alone", len(entries))
		}
	}
}

// A rename refused with one of renameInUse, as Windows refuses one while
// another save has the file open, is tried again for renameRetryFor; any
// other error is not, and on a system other than Windows no error is.
//
// Goes red if a save fails on a refusal that ends within the bound, if a
// refusal that lasts past it is not told as before with nothing left beside
// the file and the file unchanged, or if another error, or any error on a
// system other than Windows, is tried again.
func TestSaveSettingsRenameRefusedWhileInUse(t *testing.T) {
	inUse := errors.New("in use by another process")
	// refuse makes renameFile refuse with refusal its first refusals times
	// and then rename; it returns the count of calls.
	refuse := func(t *testing.T, refusals int, refusal error) *int {
		calls := 0
		saved := renameFile
		renameFile = func(from, to string) error {
			calls++
			if calls <= refusals {
				return &os.LinkError{Op: "rename", Old: from, New: to, Err: refusal}
			}
			return os.Rename(from, to)
		}
		t.Cleanup(func() { renameFile = saved })
		return &calls
	}
	inUseIs := func(t *testing.T, errs ...error) {
		saved := renameInUse
		renameInUse = errs
		t.Cleanup(func() { renameInUse = saved })
	}
	savesTwo := func(t *testing.T, conf *Config, dir string) {
		t.Helper()
		if _, _, err := conf.SaveSettings([]Change{{"readerPages", "two"}}); err != nil {
			t.Fatalf("save: %v", err)
		}
		if got, _ := os.ReadFile(filepath.Join(dir, common.CONFIGFILE)); string(got) != "readerPages = two\n" {
			t.Errorf("file %q after the save", got)
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 1 {
			t.Errorf("%d files in the directory, want the settings alone", len(entries))
		}
	}

	t.Run("refused a few times, then free", func(t *testing.T) {
		dir := t.TempDir()
		writeConfig(t, dir, "readerPages = one\n")
		inUseIs(t, inUse)
		calls := refuse(t, 3, inUse)
		savesTwo(t, mustInitConfigIn(t, dir), dir)
		if *calls != 4 {
			t.Errorf("%d renames, want 4", *calls)
		}
	})

	t.Run("refused for longer than the bound", func(t *testing.T) {
		dir := t.TempDir()
		writeConfig(t, dir, "readerPages = one\n")
		inUseIs(t, inUse)
		saved := renameRetryFor
		renameRetryFor = 30 * time.Millisecond
		t.Cleanup(func() { renameRetryFor = saved })
		calls := refuse(t, 1<<30, inUse)

		start := time.Now()
		assertSaveFails(t, mustInitConfigIn(t, dir), dir)
		// The waits double, so the tries take about half the bound or more;
		// a quarter keeps the check off that edge.
		if *calls < 2 || time.Since(start) < renameRetryFor/4 {
			t.Errorf("%d renames in %v, want more than one for about %v", *calls, time.Since(start), renameRetryFor)
		}
		_, _, err := mustInitConfigIn(t, dir).SaveSettings([]Change{{"readerPages", "two"}})
		if !errors.Is(err, inUse) || !strings.HasSuffix(err.Error(), inUse.Error()+"; the file is not changed") {
			t.Errorf("err = %v, want the refusal and that the file is not changed", err)
		}
	})

	t.Run("another error", func(t *testing.T) {
		dir := t.TempDir()
		writeConfig(t, dir, "readerPages = one\n")
		inUseIs(t, inUse)
		calls := refuse(t, 1, fs.ErrPermission)
		assertSaveFails(t, mustInitConfigIn(t, dir), dir)
		if *calls != 1 {
			t.Errorf("%d renames, want 1", *calls)
		}
	})

	t.Run("the errors of this system", func(t *testing.T) {
		dir := t.TempDir()
		writeConfig(t, dir, "readerPages = one\n")
		conf := mustInitConfigIn(t, dir)
		// ERROR_ACCESS_DENIED and ERROR_SHARING_VIOLATION on Windows; EIO
		// and EPIPE elsewhere, which are not tried again.
		accessDenied, sharingViolation := syscall.Errno(5), syscall.Errno(32)
		if runtime.GOOS != "windows" {
			calls := refuse(t, 1, accessDenied)
			assertSaveFails(t, conf, dir)
			if *calls != 1 {
				t.Errorf("%d renames, want 1", *calls)
			}
			return
		}

		calls := 0
		saved := renameFile
		renameFile = func(from, to string) error {
			calls++
			switch calls {
			case 1:
				return &os.LinkError{Op: "rename", Old: from, New: to, Err: accessDenied}
			case 2:
				return &os.LinkError{Op: "rename", Old: from, New: to, Err: sharingViolation}
			}
			return os.Rename(from, to)
		}
		t.Cleanup(func() { renameFile = saved })
		savesTwo(t, conf, dir)
		if calls != 3 {
			t.Errorf("%d renames, want 3", calls)
		}
	})
}

// The read of a save is tried again as the rename is (#160): Windows can
// refuse to open the file while another process replaces it.
//
// Goes red if a save fails on a refused read that ends within the bound,
// if a refusal that lasts is not told with the file unchanged, if another
// error is tried again, or if, on a system other than Windows, the errors
// Windows refuses with are tried again.
func TestSaveSettingsReadRefusedWhileInUse(t *testing.T) {
	inUse := errors.New("in use by another process")
	// refuse makes readFile refuse with refusal its first refusals times
	// and then read; it returns the count of calls.
	refuse := func(t *testing.T, refusals int, refusal error) *int {
		calls := 0
		saved := readFile
		readFile = func(path string) ([]byte, error) {
			calls++
			if calls <= refusals {
				return nil, &fs.PathError{Op: "open", Path: path, Err: refusal}
			}
			return os.ReadFile(path)
		}
		t.Cleanup(func() { readFile = saved })
		return &calls
	}
	inUseIs := func(t *testing.T, errs ...error) {
		saved := renameInUse
		renameInUse = errs
		t.Cleanup(func() { renameInUse = saved })
	}
	start := func(t *testing.T) (*Config, string) {
		dir := t.TempDir()
		writeConfig(t, dir, "readerPages = one\n")
		return mustInitConfigIn(t, dir), dir
	}

	t.Run("refused a few times, then free", func(t *testing.T) {
		conf, dir := start(t)
		inUseIs(t, inUse)
		calls := refuse(t, 3, inUse)
		if _, _, err := conf.SaveSettings([]Change{{"readerPages", "two"}}); err != nil {
			t.Fatalf("save: %v", err)
		}
		if got, _ := os.ReadFile(filepath.Join(dir, common.CONFIGFILE)); string(got) != "readerPages = two\n" || *calls != 4 {
			t.Errorf("file %q after %d reads; want readerPages = two after 4", got, *calls)
		}
	})

	t.Run("refused for longer than the bound", func(t *testing.T) {
		conf, dir := start(t)
		inUseIs(t, inUse)
		saved := renameRetryFor
		renameRetryFor = 30 * time.Millisecond
		t.Cleanup(func() { renameRetryFor = saved })
		// Refused until a second has gone, far past the bound, so that a
		// loop that ignores the bound fails here instead of hanging.
		calls, began := 0, time.Now()
		readFile = func(path string) ([]byte, error) {
			calls++
			if time.Since(began) < time.Second {
				return nil, &fs.PathError{Op: "open", Path: path, Err: inUse}
			}
			return os.ReadFile(path)
		}
		t.Cleanup(func() { readFile = readSettingsFile })

		_, _, err := conf.SaveSettings([]Change{{"readerPages", "two"}})
		var writeErr *SettingsWriteError
		if !errors.As(err, &writeErr) || !errors.Is(err, inUse) || calls < 2 {
			t.Errorf("err = %v after %d reads in %v; want the refusal, after more than one, within the bound",
				err, calls, time.Since(began))
		}
		if got, _ := os.ReadFile(filepath.Join(dir, common.CONFIGFILE)); string(got) != "readerPages = one\n" {
			t.Errorf("file %q, want it unchanged", got)
		}
	})

	t.Run("the read after the file is made", func(t *testing.T) {
		dir := t.TempDir()
		conf := mustInitConfigIn(t, dir)
		inUseIs(t, inUse)
		// the first read finds no file; the read of the file just made is
		// refused twice
		calls := 0
		readFile = func(path string) ([]byte, error) {
			calls++
			if calls == 2 || calls == 3 {
				return nil, &fs.PathError{Op: "open", Path: path, Err: inUse}
			}
			return os.ReadFile(path)
		}
		t.Cleanup(func() { readFile = readSettingsFile })

		_, created, err := conf.SaveSettings([]Change{{"readerPages", "two"}})
		got, _ := os.ReadFile(filepath.Join(dir, common.CONFIGFILE))
		if err != nil || !created || calls != 4 || !strings.Contains(string(got), "\nreaderPages = two") {
			t.Errorf("err = %v, created %v, %d reads; want the file made and saved after 4", err, created, calls)
		}
	})

	t.Run("another error, or this system's errors elsewhere", func(t *testing.T) {
		others := []error{fs.ErrPermission}
		if runtime.GOOS != "windows" {
			others = append(others, syscall.Errno(5), syscall.Errno(32))
		}
		for _, other := range others {
			conf, _ := start(t)
			calls := refuse(t, 1, other)
			if _, _, err := conf.SaveSettings([]Change{{"readerPages", "two"}}); !errors.Is(err, other) || *calls != 1 {
				t.Errorf("%v: err = %v after %d reads; want the error after 1", other, err, *calls)
			}
		}
	})
}

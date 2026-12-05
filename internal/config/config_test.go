package config

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/common"
)

// systemDirs gives the test a directory of the executable and a home
// directory of its own, through SetSystemDirs, and clears ConfigDirEnv: the
// directories of the user who runs the tests are not looked at, and no file
// is written next to the test binary.
func systemDirs(t *testing.T) (binDir, home string) {
	t.Helper()
	binDir, home = t.TempDir(), t.TempDir()
	t.Cleanup(SetSystemDirs(binDir, home))
	t.Setenv(ConfigDirEnv, "")
	return binDir, home
}

func writeConfig(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, common.CONFIGFILE), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReadOptionsDefaults(t *testing.T) {
	conf := &Config{settingsPath: t.TempDir()}
	conf.readOptions()

	if !conf.UseDb {
		t.Error("UseDb = false, want true by default")
	}
	if conf.Justify {
		t.Error("Justify = true, want false by default")
	}
	if conf.TextColor != (Colour{}) || conf.BackColor != (Colour{}) {
		t.Errorf("colors = %+v/%+v, want the terminal's own colours", conf.TextColor, conf.BackColor)
	}
}

func TestReadOptions(t *testing.T) {
	type want struct {
		useDb, justify bool
		text, back     Colour
	}
	defaults := want{useDb: true}

	tests := []struct {
		name    string
		content string
		want    want
	}{
		{"empty file", "", defaults},
		{
			"all options",
			"useDb = 0\ntextColor = white\nbackColor = black\njustify = 1\n",
			want{useDb: false, justify: true, text: Colour{Name: ColourWhite}, back: Colour{Name: ColourBlack}},
		},
		{
			"no spaces and CRLF line endings",
			"useDb=0\r\njustify=1\r\ntextColor=red\r\n",
			want{useDb: false, justify: true, text: Colour{Name: ColourRed}},
		},
		{
			"keys are case-insensitive",
			"USEDB = 0\nJustify = on\nTEXTCOLOR = green\n",
			want{useDb: false, justify: true, text: Colour{Name: ColourGreen}},
		},
		{
			"boolean spellings",
			"useDb = TRUE\njustify = true\n",
			want{useDb: true, justify: true},
		},
		{
			"unrecognised boolean keeps the default",
			"useDb = yes\njustify = yes\n",
			defaults,
		},
		{
			"comments, unknown keys and malformed lines are ignored",
			"# useDb = 0\n// justify = 1\nunknown = 1\njust some text\n\n",
			defaults,
		},
		{
			"example file as shipped changes nothing",
			"## save information about all books to database\n#useDb = 0\n#textColor = white\n#backColor = black\n#justify = 1",
			defaults,
		},
		{
			"last value wins",
			"justify = 1\njustify = 0\n",
			defaults,
		},
		{
			"color modifiers",
			"textColor = bold red\nbackColor = default\n",
			want{useDb: true, text: Colour{Name: ColourRed, Bold: true}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, tt.content)
			conf := &Config{settingsPath: dir}
			conf.readOptions()

			got := want{conf.UseDb, conf.Justify, conf.TextColor, conf.BackColor}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestLastFileInfoRoundTrip(t *testing.T) {
	// The directory does not exist yet: saving must create it.
	dir := filepath.Join(t.TempDir(), "nested", "conf")
	bookPath := filepath.Join("some dir", "книга.fb2")

	saved := &Config{confPath: dir}
	if err := saved.SaveLastFileInfo(LastFileInfo{File: bookPath, Position: 123, Length: 4567}); err != nil {
		t.Fatalf("SaveLastFileInfo: %v", err)
	}
	// The format of the file is fixed: older versions must read it too.
	data, err := os.ReadFile(filepath.Join(dir, common.LASTFILE))
	if want := bookPath + "\n123\n4567\n"; err != nil || string(data) != want {
		t.Errorf("last file = %q (error %v), want %q", data, err, want)
	}

	loaded := (&Config{confPath: dir}).ReadLastFileInfo()

	if loaded.File != bookPath || loaded.Position != 123 || loaded.Length != 4567 {
		t.Errorf("loaded %q %d/%d, want %q 123/4567",
			loaded.File, loaded.Position, loaded.Length, bookPath)
	}
}

// The place of the book (#118) is written after the three lines earlier
// versions write, which they still read, and is read back. A last file
// without it, or with lines that are not a place, has no place; the three
// lines before are read all the same.
func TestLastFileInfoPlace(t *testing.T) {
	dir := t.TempDir()
	conf := &Config{confPath: dir}
	place := &common.Place{Paragraph: 42, Offset: 1234}
	if err := conf.SaveLastFileInfo(LastFileInfo{File: "book.fb2", Position: 7, Length: 300, Place: place}); err != nil {
		t.Fatalf("SaveLastFileInfo: %v", err)
	}
	lastPath := filepath.Join(dir, common.LASTFILE)
	if data, err := os.ReadFile(lastPath); err != nil || string(data) != "book.fb2\n7\n300\n42\n1234\n" {
		t.Errorf("last file = %q (error %v), want the place after the three lines", data, err)
	}
	if got := conf.ReadLastFileInfo(); got.Position != 7 || got.Length != 300 || got.Place == nil || *got.Place != *place {
		t.Errorf("read back %+v (place %v), want 7/300 at %+v", got, got.Place, *place)
	}

	for _, content := range []string{
		"book.fb2\n7\n300\n",
		"book.fb2\n7\n300\n42\n",
		"book.fb2\n7\n300\n42\nx\n",
		"book.fb2\n7\n300\n-1\n5\n",
		"book.fb2\n7\n300\n4\n-5\n",
	} {
		if err := os.WriteFile(lastPath, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := conf.ReadLastFileInfo(); got.File != "book.fb2" || got.Position != 7 || got.Length != 300 || got.Place != nil {
			t.Errorf("%q: read %+v (place %v), want book.fb2 at 7/300 without a place", content, got, got.Place)
		}
	}
}

func TestSaveLastFileInfoSkipsWhenNoBook(t *testing.T) {
	tests := []struct {
		name string
		last LastFileInfo
	}{
		{"no file name", LastFileInfo{Position: 1, Length: 10}},
		{"empty book", LastFileInfo{File: "book.fb2"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			conf := Config{confPath: dir}
			if err := conf.SaveLastFileInfo(tt.last); err != nil {
				t.Errorf("SaveLastFileInfo: %v", err)
			}
			if _, err := os.Stat(filepath.Join(dir, common.LASTFILE)); !os.IsNotExist(err) {
				t.Errorf("last file was written (stat error: %v), want no file", err)
			}
		})
	}
}

func TestReadLastFileInfo(t *testing.T) {
	tests := []struct {
		name     string
		content  *string
		wantFile string
		wantPos  int
		wantLen  int
	}{
		{"missing file", nil, "", 0, 0},
		{"empty file", ptr(""), "", 0, 0},
		{"file name only", ptr("book.fb2\n"), "book.fb2", 0, 0},
		{"surrounding whitespace", ptr("  book.fb2  \n 12 \n 34 \n"), "book.fb2", 12, 34},
		{"non-numeric position and length", ptr("book.fb2\nabc\nxyz\n"), "book.fb2", 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if tt.content != nil {
				if err := os.WriteFile(filepath.Join(dir, common.LASTFILE), []byte(*tt.content), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			// Nothing is left from before even when nothing can be read: the
			// result is a value of its own.
			conf := &Config{confPath: dir}
			last := conf.ReadLastFileInfo()

			if last.File != tt.wantFile || last.Position != tt.wantPos || last.Length != tt.wantLen {
				t.Errorf("got %q %d/%d, want %q %d/%d",
					last.File, last.Position, last.Length,
					tt.wantFile, tt.wantPos, tt.wantLen)
			}
		})
	}
}

func ptr(s string) *string { return &s }

// The tests below go through the home directory lookup, so they also cover
// whichever dependency provides it.

func TestInitConfigUsesHomeDirectory(t *testing.T) {
	_, home := systemDirs(t)
	confDir := filepath.Join(home, common.VENDOR, common.OLDAPPNAME)
	writeConfig(t, confDir, "justify = 1\nuseDb = 0\n")

	conf := mustInitConfigIn(t, "")

	if conf.Portable {
		t.Error("Portable = true, want false when no config sits next to the executable")
	}
	if conf.confPath != confDir {
		t.Errorf("confPath = %q, want %q", conf.confPath, confDir)
	}
	if !conf.Justify || conf.UseDb {
		t.Errorf("Justify=%v UseDb=%v, want true/false from the config in the home directory",
			conf.Justify, conf.UseDb)
	}
}

func TestInitConfigRestoresLastFile(t *testing.T) {
	_, home := systemDirs(t)
	confDir := filepath.Join(home, common.VENDOR, common.OLDAPPNAME)
	saved := &Config{confPath: confDir}
	saved.SaveLastFileInfo(LastFileInfo{File: "book.fb2", Position: 5, Length: 50})

	conf := mustInitConfigIn(t, "")
	last := conf.ReadLastFileInfo()
	if last.File != "book.fb2" || last.Position != 5 || last.Length != 50 {
		t.Errorf("got %q %d/%d, want %q 5/50", last.File, last.Position, last.Length, "book.fb2")
	}
}

// Reading the options must not discard the last book: both files are read
// through the configuration of InitConfigIn and the order must not matter.
func TestInitConfigRestoresLastFileWithOptions(t *testing.T) {
	_, home := systemDirs(t)
	confDir := filepath.Join(home, common.VENDOR, common.OLDAPPNAME)
	writeConfig(t, confDir, "justify = 1\nuseDb = 0\n")
	saved := &Config{confPath: confDir}
	saved.SaveLastFileInfo(LastFileInfo{File: "book.fb2", Position: 5, Length: 50})

	conf := mustInitConfigIn(t, "")
	last := conf.ReadLastFileInfo()
	if last.File != "book.fb2" || last.Position != 5 || last.Length != 50 {
		t.Errorf("got %q %d/%d, want %q 5/50", last.File, last.Position, last.Length, "book.fb2")
	}
	if !conf.Justify || conf.UseDb {
		t.Errorf("Justify=%v UseDb=%v, want true/false from the config file", conf.Justify, conf.UseDb)
	}
}

func TestInitConfigWithoutLastFile(t *testing.T) {
	systemDirs(t)

	conf := mustInitConfigIn(t, "")
	last := conf.ReadLastFileInfo()
	if last.File != "" || last.Position != 0 || last.Length != 0 {
		t.Errorf("got %q %d/%d, want no last book", last.File, last.Position, last.Length)
	}
}

func TestInitConfigPortable(t *testing.T) {
	// A configuration file next to the executable switches to portable mode.
	binDir, _ := systemDirs(t)
	writeConfig(t, binDir, "justify = 1\n")

	conf := mustInitConfigIn(t, "")

	if !conf.Portable {
		t.Error("Portable = false, want true with a config next to the executable")
	}
	if conf.BinPath != binDir || conf.confPath != binDir {
		t.Errorf("BinPath = %q, confPath = %q, want both %q", conf.BinPath, conf.confPath, binDir)
	}
	if !conf.Justify {
		t.Error("the portable configuration file was not read")
	}
}

func TestInitConfigWithoutHomeDirectory(t *testing.T) {
	// Without a home directory the current directory is used instead.
	systemDirs(t)
	cwd := t.TempDir()
	swap(t, &userHomeDir, func() (string, error) { return "", errors.New("no home here") })
	swap(t, &getwd, func() (string, error) { return cwd, nil })

	conf := mustInitConfigIn(t, "")

	if want := filepath.Join(cwd, common.VENDOR, common.APPNAME); conf.confPath != want {
		t.Errorf("confPath = %q, want %q", conf.confPath, want)
	}
}

func TestSaveLastFileInfoWhenDirectoryCannotBeCreated(t *testing.T) {
	// The configuration directory is below a regular file.
	notADir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notADir, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	conf := &Config{confPath: filepath.Join(notADir, "conf")}
	last := LastFileInfo{File: "book.fb2", Position: 1, Length: 10}
	err := conf.SaveLastFileInfo(last)
	if err == nil {
		t.Fatal("saving into a directory that cannot be created returned no error")
	}
	if msg := err.Error(); !strings.Contains(msg, "cannot save the last opened book") || strings.Contains(msg, "\n") {
		t.Errorf("error = %q, want one line that says what was not saved", msg)
	}
	// The failed save leaves the state in memory as it was.
	if last.File != "book.fb2" || last.Position != 1 || last.Length != 10 {
		t.Errorf("state after a failed save = %q %d/%d, want book.fb2 1/10",
			last.File, last.Position, last.Length)
	}

	loaded := (&Config{confPath: conf.confPath}).ReadLastFileInfo()
	if loaded.File != "" {
		t.Errorf("read back %q from a directory that cannot exist", loaded.File)
	}

	// With no book open nothing is written, so nothing can fail.
	if err := (&Config{confPath: conf.confPath}).SaveLastFileInfo(LastFileInfo{}); err != nil {
		t.Errorf("saving without a book: %v", err)
	}
}

func TestSaveLastFileInfoWhenFileCannotBeWritten(t *testing.T) {
	// The directory is fine, but a directory sits where the file must go.
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, common.LASTFILE), 0o755); err != nil {
		t.Fatal(err)
	}

	conf := &Config{confPath: dir}
	if err := conf.SaveLastFileInfo(LastFileInfo{File: "book.fb2", Position: 1, Length: 10}); err == nil {
		t.Error("saving over a directory returned no error")
	}
	if _, err := os.Stat(filepath.Join(dir, common.LASTFILE+".tmp")); !os.IsNotExist(err) {
		t.Errorf("the temporary file was left behind (stat error: %v)", err)
	}
}

func TestSaveLastFileInfoReplacesTheOldFile(t *testing.T) {
	dir := t.TempDir()
	first := &Config{confPath: dir}
	if err := first.SaveLastFileInfo(LastFileInfo{File: "first.fb2", Position: 1, Length: 10}); err != nil {
		t.Fatal(err)
	}
	second := &Config{confPath: dir}
	if err := second.SaveLastFileInfo(LastFileInfo{File: "second.fb2", Position: 2, Length: 20}); err != nil {
		t.Fatal(err)
	}

	loaded := (&Config{confPath: dir}).ReadLastFileInfo()
	if loaded.File != "second.fb2" || loaded.Position != 2 || loaded.Length != 20 {
		t.Errorf("read back %q %d/%d, want second.fb2 2/20", loaded.File, loaded.Position, loaded.Length)
	}

	// Only the file itself is left: the write goes through a temporary file.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != common.LASTFILE {
		t.Errorf("directory holds %d entries, want only %q", len(entries), common.LASTFILE)
	}
}

func TestInitConfigInGivenDirectory(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, "justify = 1\n")
	saved := &Config{confPath: dir}
	if err := saved.SaveLastFileInfo(LastFileInfo{File: "book.fb2", Position: 3, Length: 30}); err != nil {
		t.Fatal(err)
	}

	conf := mustInitConfigIn(t, dir)

	if conf.confPath != dir || conf.Portable {
		t.Errorf("confPath = %q, Portable = %v; want %q, false", conf.confPath, conf.Portable, dir)
	}
	if last := conf.ReadLastFileInfo(); !conf.Justify || last.File != "book.fb2" || last.Position != 3 {
		t.Errorf("settings and last book were not read from the given directory: %+v, %+v", conf, last)
	}
	if conf.OldHomeNotice() != "" {
		t.Error("a note about the old home directory is given for a directory that was asked for")
	}
}

func TestInitConfigInRelativeDirectory(t *testing.T) {
	parent := t.TempDir()
	t.Chdir(parent)
	// the current directory can be reported through a link or a short name
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	conf := mustInitConfigIn(t, filepath.Join("a", "..", "conf"))

	if want := filepath.Join(cwd, "conf"); conf.confPath != want {
		t.Errorf("confPath = %q, want %q", conf.confPath, want)
	}
}

func TestInitConfigDirectoryFromEnvironment(t *testing.T) {
	envDir := t.TempDir()
	writeConfig(t, envDir, "justify = 1\n")
	t.Setenv(ConfigDirEnv, envDir)

	conf := mustInitConfigIn(t, "")
	if conf.confPath != envDir || !conf.Justify || conf.Portable {
		t.Errorf("confPath = %q, Justify = %v, Portable = %v; want %q, true, false",
			conf.confPath, conf.Justify, conf.Portable, envDir)
	}

	// The directory given to InitConfigIn (the -config-dir option) wins.
	optDir := t.TempDir()
	conf = mustInitConfigIn(t, optDir)
	if conf.confPath != optDir || conf.Justify {
		t.Errorf("confPath = %q, Justify = %v; want %q, false", conf.confPath, conf.Justify, optDir)
	}
}

func TestInitConfigGivenDirectoryWinsOverPortable(t *testing.T) {
	binDir, _ := systemDirs(t)
	writeConfig(t, binDir, "justify = 1\n")

	dir := t.TempDir()
	conf := mustInitConfigIn(t, dir)

	if conf.Portable || conf.confPath != dir || conf.Justify {
		t.Errorf("Portable = %v, confPath = %q, Justify = %v; want false, %q, false",
			conf.Portable, conf.confPath, conf.Justify, dir)
	}
}

func TestOldHomeConfigDir(t *testing.T) {
	userHome := t.TempDir()
	confPath := filepath.Join(userHome, common.VENDOR, common.OLDAPPNAME)

	otherHome := t.TempDir()
	oldPath := filepath.Join(otherHome, common.VENDOR, common.OLDAPPNAME)
	if err := os.MkdirAll(oldPath, 0o755); err != nil {
		t.Fatal(err)
	}
	emptyHome := t.TempDir()
	fileHome := t.TempDir()
	if err := os.MkdirAll(filepath.Join(fileHome, common.VENDOR), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fileHome, common.VENDOR, common.OLDAPPNAME), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		goos    string
		homeEnv string
		want    string
	}{
		{"another HOME with data", "windows", otherHome, oldPath},
		{"HOME is not set", "windows", "", ""},
		{"HOME is the profile directory", "windows", userHome, ""},
		{"HOME is the profile directory in another letter case", "windows", strings.ToUpper(userHome), ""},
		{"another HOME without data", "windows", emptyHome, ""},
		{"a file where the old directory would be", "windows", fileHome, ""},
		{"Linux: HOME is the home directory", "linux", otherHome, ""},
		{"macOS: HOME is the home directory", "darwin", otherHome, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := oldHomeConfigDir(tt.goos, tt.homeEnv, confPath); got != tt.want {
				t.Errorf("oldHomeConfigDir() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestOldHomeNoticeIsShownOnce(t *testing.T) {
	// the configuration directory does not exist yet, as on a first run
	confDir := filepath.Join(t.TempDir(), common.VENDOR, common.OLDAPPNAME)
	oldDir := filepath.Join(t.TempDir(), common.VENDOR, common.OLDAPPNAME)

	conf := &Config{confPath: confDir}
	if got := conf.OldHomeNotice(); got != "" {
		t.Errorf("note without an old directory: %q", got)
	}

	conf.oldHomePath = oldDir
	notice := conf.OldHomeNotice()
	for _, want := range []string{oldDir, confDir, ConfigDirEnv, "-config-dir"} {
		if !strings.Contains(notice, want) {
			t.Errorf("note %q does not mention %q", notice, want)
		}
	}
	if strings.Contains(notice, "\n") {
		t.Errorf("note is not a single line: %q", notice)
	}

	// Asking does not count as showing.
	if conf.OldHomeNotice() == "" {
		t.Error("note disappeared before it was recorded as shown")
	}

	if err := conf.OldHomeNoticeShown(); err != nil {
		t.Fatal(err)
	}
	if got := conf.OldHomeNotice(); got != "" {
		t.Errorf("note is given again after it was shown: %q", got)
	}
	again := &Config{confPath: confDir, oldHomePath: oldDir}
	if got := again.OldHomeNotice(); got != "" {
		t.Errorf("note is given again on the next run: %q", got)
	}
}

func TestOldHomeNoticeShownWhenDirectoryCannotBeCreated(t *testing.T) {
	notADir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notADir, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	conf := &Config{confPath: filepath.Join(notADir, "conf"), oldHomePath: t.TempDir()}

	if err := conf.OldHomeNoticeShown(); err == nil {
		t.Error("no error although the note could not be recorded")
	}
	if conf.OldHomeNotice() == "" {
		t.Error("note is not given again although it could not be recorded")
	}
}

func TestInitConfigDetectsOldHomeOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("HOME differs from the home directory only on Windows")
	}
	oldHome := t.TempDir()
	if err := os.MkdirAll(filepath.Join(oldHome, common.VENDOR, common.OLDAPPNAME), 0o755); err != nil {
		t.Fatal(err)
	}
	profile := t.TempDir()
	t.Setenv("USERPROFILE", profile)
	t.Setenv("HOME", oldHome)
	t.Setenv(ConfigDirEnv, "")
	// an installation below USERPROFILE, so that the system's directories
	// of a new one are not looked at
	if err := os.MkdirAll(filepath.Join(profile, common.VENDOR, common.OLDAPPNAME), 0o755); err != nil {
		t.Fatal(err)
	}

	conf := mustInitConfigIn(t, "")

	if want := filepath.Join(profile, common.VENDOR, common.OLDAPPNAME); conf.confPath != want {
		t.Errorf("confPath = %q, want %q below USERPROFILE", conf.confPath, want)
	}
	if !strings.Contains(conf.OldHomeNotice(), oldHome) {
		t.Errorf("note %q does not name the directory below HOME", conf.OldHomeNotice())
	}
}

func mustInitConfigIn(t *testing.T, dir string) *Config {
	t.Helper()
	conf, err := InitConfigIn(dir)
	if err != nil {
		t.Fatalf("InitConfigIn: %v", err)
	}
	return conf
}

// What InitConfigIn tells about a configuration file that has lines it does
// not use. The options are read as they always were; a problem only says so.
func TestInitConfigProblems(t *testing.T) {
	tests := []struct {
		name    string
		content string
		// the problems, without the name of the file in front
		want []string
	}{
		{"empty file", "", nil},
		{
			"clean file",
			"# a comment\n// another one\n  # an indented comment\n\t#useDb = 1\n \t// justify = 0\n\n  \t\nuseDb = 0\ntextColor = bold red\nbackColor=default\r\nJUSTIFY = Off\n" +
				"textColor = green+underline+bold\nbackColor = white | reverse\nuseDb = false\njustify = TRUE\n",
			nil,
		},
		{
			"unknown option",
			"useDb = 1\ntextColour = red\n",
			[]string{`2: unknown option "textColour"; the options are useDb, textColor, backColor, justify, readerMouse, readerClickArea, readerPages, readerMaxWidth, readerParagraphSpace, readerMargin, readerTopLine, readerSearch, readerBookStyles, readerBoxes, readerStyles, readerEndMark and readerEndSpace`},
		},
		{
			"value that is not on or off",
			"justify = yes\nuseDb = 2\nuseDb =\n",
			[]string{
				`1: justify = "yes" is not on or off; use 1, on or true, or 0, off or false. It stays off`,
				`2: useDb = "2" is not on or off; use 1, on or true, or 0, off or false. It stays on`,
				`3: useDb = "" is not on or off; use 1, on or true, or 0, off or false. It stays on`,
			},
		},
		{
			"value that is not a colour",
			"textColor = purple\nbackColor = bold red+underline\nbackColor = red ++ blinking\ntextColor = +\n",
			[]string{
				`1: textColor: "purple" is not a colour, bold, bright, underline or reverse; textColor stays as it was`,
				`2: backColor: "bold red" is not a colour, bold, bright, underline or reverse, so it is left out` +
					` (only one of +, | and space separates the words of a value)`,
				`3: backColor: "blinking" is not a colour, bold, bright, underline or reverse, so it is left out`,
				`4: textColor = "+" names no colour; textColor stays as it was`,
			},
		},
		{
			"line that is not an option",
			"just some text\n= 1\nuseDb\n",
			[]string{
				`1: "just some text" is not an option: an option is name = value, and a comment starts with # or /`,
				`2: "= 1" is not an option: an option is name = value, and a comment starts with # or /`,
				`3: "useDb" is not an option: an option is name = value, and a comment starts with # or /`,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, tt.content)
			file := filepath.Join(dir, common.CONFIGFILE)

			var got []string
			for _, p := range mustInitConfigIn(t, dir).Problems() {
				got = append(got, p.String())
			}
			var want []string
			for _, w := range tt.want {
				want = append(want, file+":"+w)
			}
			if strings.Join(got, "\n") != strings.Join(want, "\n") {
				t.Errorf("problems:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		})
	}
}

// A bad value is told about; the option keeps what it had.
func TestInitConfigProblemsKeepTheValues(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, "useDb = yes\njustify = 1\ntextColor = purple red\nbackColor = nothing\nnoSuchOption = 1\n")

	conf := mustInitConfigIn(t, dir)
	if !conf.UseDb || !conf.Justify || conf.TextColor != (Colour{Name: ColourRed}) || conf.BackColor != (Colour{}) {
		t.Errorf("options = useDb %v, justify %v, text %+v, back %+v; want true, true, red and the terminal's own colour",
			conf.UseDb, conf.Justify, conf.TextColor, conf.BackColor)
	}
	if n := len(conf.Problems()); n != 4 {
		t.Errorf("%d problems, want 4: %v", n, conf.Problems())
	}
}

// The example configuration that comes with the program has no problems,
// as it is and with every option in it switched on.
func TestInitConfigExampleFileHasNoProblems(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "termreader.conf.example"))
	if err != nil {
		t.Fatal(err)
	}
	var uncommented []string
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "#") && strings.Contains(line, "=") && !strings.HasPrefix(line, "##") {
			line = strings.TrimPrefix(line, "#")
		}
		uncommented = append(uncommented, line)
	}

	for name, content := range map[string]string{"as shipped": string(data), "uncommented": strings.Join(uncommented, "\n")} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, content)
			conf := mustInitConfigIn(t, dir)
			if problems := conf.Problems(); len(problems) != 0 {
				t.Errorf("problems in the example file: %v\n"+
					"A line with a single # and an = is taken for an option that is commented out; "+
					"a line of explanation starts with ##, as the header of the file says.", problems)
			}
			// the options were read, so the lines were looked at
			if name == "uncommented" && (conf.UseDb || !conf.Justify || conf.TextColor.Name != ColourWhite) {
				t.Errorf("the uncommented options were not read: %+v", conf)
			}
		})
	}
}

// Without a configuration file there is nothing to tell. A file that is
// there but cannot be read is told about.
func TestInitConfigProblemsWhenFileCannotBeRead(t *testing.T) {
	if got := mustInitConfigIn(t, t.TempDir()).Problems(); len(got) != 0 {
		t.Errorf("without a file: problems %v, want none", got)
	}

	dir := t.TempDir()
	file := filepath.Join(dir, common.CONFIGFILE)
	if err := os.Mkdir(file, 0o755); err != nil {
		t.Fatal(err)
	}
	// some systems open a directory and fail to read it, so the line can be
	// named or not
	got := mustInitConfigIn(t, dir).Problems()
	if len(got) != 1 || got[0].File != file || !strings.HasPrefix(got[0].Text, "cannot read the settings: ") {
		t.Errorf("a directory as the file: problems %v, want one that %s cannot be read", got, file)
	}

	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		dir = t.TempDir()
		writeConfig(t, dir, "justify = 1\n")
		file = filepath.Join(dir, common.CONFIGFILE)
		if err := os.Chmod(file, 0); err != nil {
			t.Fatal(err)
		}
		got = mustInitConfigIn(t, dir).Problems()
		want := file + ": cannot read the settings: "
		if len(got) != 1 || !strings.HasPrefix(got[0].String(), want) {
			t.Errorf("an unreadable file: problems %v, want one that starts with %q", got, want)
		}
	}
}

// padTo returns line with spaces after it up to n bytes.
func padTo(line string, n int) string {
	return line + strings.Repeat(" ", n-len(line))
}

// Goes red if a line of more than maxSettingsLine bytes stops the reading
// (#160: the options after it were not read), is not reported with its
// number, or is read; if a comment that long is reported; or if a line of
// exactly maxSettingsLine bytes, "\r" included, is not read.
func TestInitConfigLongLine(t *testing.T) {
	long := strings.Repeat("x", 70000)
	tests := []struct {
		name, content string
		problems      []string // "line: text"
		check         func(*Config) bool
	}{
		{"the options after it are read", "justify = 1\n" + long + "\nuseDb = 0\nbogus = 1\n",
			[]string{"2: the line is longer than 64 KiB and is not read", `4: unknown option "bogus"`},
			func(c *Config) bool { return c.Justify && !c.UseDb }},
		{"an option that long is not read", padTo("useDb = 0", maxSettingsLine+1) + "\n",
			[]string{"1: the line is longer than 64 KiB and is not read"},
			func(c *Config) bool { return c.UseDb }},
		{"a long last line without a line end", "useDb = 0\n" + long,
			[]string{"2: the line is longer than 64 KiB and is not read"},
			func(c *Config) bool { return !c.UseDb }},
		{"a comment that long is a comment", "#" + long + "\n" + "/" + long + "\nuseDb = 0\n",
			nil, func(c *Config) bool { return !c.UseDb }},
		{"exactly the bound is read", padTo("useDb = 0", maxSettingsLine) + "\n" +
			padTo("justify = 1", maxSettingsLine-1) + "\r\n",
			nil, func(c *Config) bool { return !c.UseDb && c.Justify }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, tt.content)
			conf := mustInitConfigIn(t, dir)

			var got []string
			for _, p := range conf.Problems() {
				text, _, _ := strings.Cut(p.Text, ";")
				got = append(got, fmt.Sprintf("%d: %s", p.Line, text))
			}
			if !slices.Equal(got, tt.problems) {
				t.Errorf("problems %q, want %q", got, tt.problems)
			}
			if !tt.check(conf) {
				t.Errorf("the options were not read as they should be: useDb %v, justify %v", conf.UseDb, conf.Justify)
			}
		})
	}
}

// endlessLine is a reader of n bytes of x without a line end, which it
// does not hold.
type endlessLine struct{ n int }

func (r *endlessLine) Read(p []byte) (int, error) {
	if r.n == 0 {
		return 0, io.EOF
	}
	k := min(len(p), r.n)
	for i := range p[:k] {
		p[i] = 'x'
	}
	r.n -= k
	return k, nil
}

// Goes red if reading a line of 64 MiB takes more than 4 MiB of memory:
// the reader holds only the first maxSettingsLine bytes of a line.
func TestEachSettingsLineBoundsMemory(t *testing.T) {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)

	var lines int
	var longs []bool
	n, err := eachSettingsLine(&endlessLine{n: 64 << 20}, func(_ int, text string, long bool) {
		lines++
		longs = append(longs, long && len(text) <= maxSettingsLine+1)
	})

	runtime.ReadMemStats(&after)
	if n != 1 || err != nil || lines != 1 || !longs[0] {
		t.Fatalf("eachSettingsLine = %d, %v, lines %d, long %v; want 1 long line", n, err, lines, longs)
	}
	if used := after.TotalAlloc - before.TotalAlloc; used > 4<<20 {
		t.Errorf("reading a line of 64 MiB took %d bytes", used)
	}
}

// An option given as "name=value" is read as a line of the configuration
// file and wins over it. What is wrong with it is an error.
func TestSetOption(t *testing.T) {
	type want struct {
		useDb, justify bool
		text, back     Colour
	}
	// the file sets every option, so that each test shows what wins
	file := "useDb = 1\njustify = 0\ntextColor = red\nbackColor = blue\n"
	fromFile := want{useDb: true, text: Colour{Name: ColourRed}, back: Colour{Name: ColourBlue}}

	tests := []struct {
		name string
		opts []string
		want want
		err  string
	}{
		{"none", nil, fromFile, ""},
		{"on or off", []string{"useDb=0", "JUSTIFY = on"},
			want{justify: true, text: Colour{Name: ColourRed}, back: Colour{Name: ColourBlue}}, ""},
		{"colours", []string{"textColor=bold green", "backcolor=default"},
			want{useDb: true, text: Colour{Name: ColourGreen, Bold: true}}, ""},
		{"the last one wins", []string{"justify=1", "justify=0"}, fromFile, ""},
		{"unknown option", []string{"justfy=1"}, fromFile,
			`unknown option "justfy"; the options are useDb, textColor, backColor, justify, readerMouse, readerClickArea, readerPages, readerMaxWidth, readerParagraphSpace, readerMargin, readerTopLine, readerSearch, readerBookStyles, readerBoxes, readerStyles, readerEndMark and readerEndSpace`},
		{"value that is not on or off", []string{"useDb=no"}, fromFile,
			`useDb = "no" is not on or off; use 1, on or true, or 0, off or false`},
		{"two words that are not colours", []string{"textColor=pink+blinking"}, fromFile,
			`textColor: "pink" is not a colour, bold, bright, underline or reverse; ` +
				`textColor: "blinking" is not a colour, bold, bright, underline or reverse`},
		{"no colour", []string{"backColor=+"}, fromFile, `backColor = "+" names no colour`},
		{"no =", []string{"justify"}, fromFile,
			`"justify" is not an option: an option is name=value`},
		{"empty", []string{""}, fromFile, `"" is not an option: an option is name=value`},
		{"a comment", []string{"# justify=1"}, fromFile, `"# justify=1" is not an option: an option is name=value`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, file)
			conf := mustInitConfigIn(t, dir)

			var errs []string
			for _, opt := range tt.opts {
				if err := conf.SetOption(opt); err != nil {
					errs = append(errs, err.Error())
				}
			}
			if got := strings.Join(errs, "\n"); got != tt.err {
				t.Errorf("errors = %q, want %q", got, tt.err)
			}
			if tt.err != "" {
				return
			}
			got := want{conf.UseDb, conf.Justify, conf.TextColor, conf.BackColor}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
			if len(conf.Problems()) != 0 {
				t.Errorf("problems %v, want none: the file has none", conf.Problems())
			}
		})
	}
}

// A file that starts with a byte order mark, as some editors on Windows
// write one, is read as without it.
func TestInitConfigByteOrderMark(t *testing.T) {
	for name, content := range map[string]string{
		"without a mark": "useDb = 0\njustify = 1\n",
		"with a mark":    "\ufeffuseDb = 0\njustify = 1\n",
		"mark and CRLF":  "\ufeffuseDb = 0\r\njustify = 1\r\n",
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, content)
			conf := mustInitConfigIn(t, dir)
			if conf.UseDb || !conf.Justify {
				t.Errorf("useDb %v, justify %v; want false and true", conf.UseDb, conf.Justify)
			}
			if p := conf.Problems(); len(p) != 0 {
				t.Errorf("problems %v, want none", p)
			}
		})
	}

	// only at the start of the file
	dir := t.TempDir()
	writeConfig(t, dir, "justify = 1\n\ufeffuseDb = 0\n")
	if p := mustInitConfigIn(t, dir).Problems(); len(p) != 1 || p[0].Line != 2 {
		t.Errorf("a mark on line 2: problems %v, want one on line 2", p)
	}
}

// A value an option does not take changes nothing: the option keeps its
// default, or what an earlier line or -o set it to.
func TestBadValueKeepsTheOption(t *testing.T) {
	type want struct {
		useDb, justify bool
		text, back     Colour
	}
	defaults := want{useDb: true}

	tests := []struct {
		name    string
		content string
		opt     string // a bad -o after the file, if not empty
		want    want
	}{
		{"useDb, default on", "useDb = yes\n", "", defaults},
		{"justify, default off", "justify = yes\n", "", defaults},
		{"useDb set off before", "useDb = 0\nuseDb = maybe\n", "", want{}},
		{"justify set on before", "justify = 1\njustify = maybe\n", "", want{useDb: true, justify: true}},
		{"colour set before", "textColor = red\ntextColor = purple\n", "",
			want{useDb: true, text: Colour{Name: ColourRed}}},
		{"colour set before, value without a word", "backColor = blue\nbackColor = +\n", "",
			want{useDb: true, back: Colour{Name: ColourBlue}}},
		{"a known word is used, the others left out", "textColor = red\ntextColor = purple bold\n", "",
			want{useDb: true, text: Colour{Bold: true}}},
		{"-o with a bad value", "justify = 1\nuseDb = 0\n", "justify=maybe", want{justify: true}},
		{"-o with a bad colour", "textColor = red\n", "textColor=purple", want{useDb: true, text: Colour{Name: ColourRed}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, tt.content)
			conf := mustInitConfigIn(t, dir)
			if tt.opt != "" {
				if err := conf.SetOption(tt.opt); err == nil {
					t.Errorf("SetOption(%q) = nil, want an error", tt.opt)
				}
			}

			got := want{conf.UseDb, conf.Justify, conf.TextColor, conf.BackColor}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

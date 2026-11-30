package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	term "github.com/nsf/termbox-go"

	"github.com/harleypig/termfb2/internal/common"
	"github.com/harleypig/termfb2/internal/db"
)

// testHome is a fake home directory shared by the whole package. It is set
// once because home directory lookups may be cached for the process lifetime.
var testHome string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "termfb2-home-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	testHome = dir
	os.Setenv("HOME", dir)
	os.Setenv("USERPROFILE", dir)

	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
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
	conf := &Config{confPath: t.TempDir()}
	conf.readOptions()

	if !conf.UseDb {
		t.Error("UseDb = false, want true by default")
	}
	if conf.Justify {
		t.Error("Justify = true, want false by default")
	}
	if conf.TextColor != term.ColorDefault || conf.BackColor != term.ColorDefault {
		t.Errorf("colors = %v/%v, want ColorDefault", conf.TextColor, conf.BackColor)
	}
}

func TestReadOptions(t *testing.T) {
	type want struct {
		useDb, justify bool
		text, back     term.Attribute
	}
	defaults := want{useDb: true, text: term.ColorDefault, back: term.ColorDefault}

	tests := []struct {
		name    string
		content string
		want    want
	}{
		{"empty file", "", defaults},
		{
			"all options",
			"useDb = 0\ntextColor = white\nbackColor = black\njustify = 1\n",
			want{useDb: false, justify: true, text: term.ColorWhite, back: term.ColorBlack},
		},
		{
			"no spaces and CRLF line endings",
			"useDb=0\r\njustify=1\r\ntextColor=red\r\n",
			want{useDb: false, justify: true, text: term.ColorRed, back: term.ColorDefault},
		},
		{
			"keys are case-insensitive",
			"USEDB = 0\nJustify = on\nTEXTCOLOR = green\n",
			want{useDb: false, justify: true, text: term.ColorGreen, back: term.ColorDefault},
		},
		{
			"boolean spellings",
			"useDb = TRUE\njustify = true\n",
			want{useDb: true, justify: true, text: term.ColorDefault, back: term.ColorDefault},
		},
		{
			"unrecognised boolean is false",
			"useDb = yes\njustify = yes\n",
			want{useDb: false, justify: false, text: term.ColorDefault, back: term.ColorDefault},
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
			want{useDb: true, text: term.ColorRed | term.AttrBold, back: term.ColorDefault},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, tt.content)
			conf := &Config{confPath: dir}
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

	saved := &Config{confPath: dir, LastFile: bookPath, LastPosition: 123, LastLength: 4567}
	if err := saved.SaveLastFileInfo(); err != nil {
		t.Fatalf("SaveLastFileInfo: %v", err)
	}
	// The format of the file is fixed: older versions must read it too.
	data, err := os.ReadFile(filepath.Join(dir, common.LASTFILE))
	if want := bookPath + "\n123\n4567\n"; err != nil || string(data) != want {
		t.Errorf("last file = %q (error %v), want %q", data, err, want)
	}

	loaded := &Config{confPath: dir}
	loaded.ReadLastFileInfo()

	if loaded.LastFile != bookPath || loaded.LastPosition != 123 || loaded.LastLength != 4567 {
		t.Errorf("loaded %q %d/%d, want %q 123/4567",
			loaded.LastFile, loaded.LastPosition, loaded.LastLength, bookPath)
	}
}

func TestSaveLastFileInfoSkipsWhenNoBook(t *testing.T) {
	tests := []struct {
		name string
		conf Config
	}{
		{"no file name", Config{LastPosition: 1, LastLength: 10}},
		{"empty book", Config{LastFile: "book.fb2"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			tt.conf.confPath = dir
			if err := tt.conf.SaveLastFileInfo(); err != nil {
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

			// Stale values must be cleared even when nothing can be read.
			conf := &Config{confPath: dir, LastFile: "stale", LastPosition: 9, LastLength: 9}
			conf.ReadLastFileInfo()

			if conf.LastFile != tt.wantFile || conf.LastPosition != tt.wantPos || conf.LastLength != tt.wantLen {
				t.Errorf("got %q %d/%d, want %q %d/%d",
					conf.LastFile, conf.LastPosition, conf.LastLength,
					tt.wantFile, tt.wantPos, tt.wantLen)
			}
		})
	}
}

func ptr(s string) *string { return &s }

// The tests below go through the home directory lookup, so they also cover
// whichever dependency provides it.

func TestInitConfigUsesHomeDirectory(t *testing.T) {
	confDir := filepath.Join(testHome, common.VENDOR, common.APPNAME)
	writeConfig(t, confDir, "justify = 1\nuseDb = 0\n")
	t.Cleanup(func() { os.Remove(filepath.Join(confDir, common.CONFIGFILE)) })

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
	confDir := filepath.Join(testHome, common.VENDOR, common.APPNAME)
	saved := &Config{confPath: confDir, LastFile: "book.fb2", LastPosition: 5, LastLength: 50}
	saved.SaveLastFileInfo()
	t.Cleanup(func() { os.Remove(filepath.Join(confDir, common.LASTFILE)) })

	conf := mustInitConfigIn(t, "")
	if conf.LastFile != "book.fb2" || conf.LastPosition != 5 || conf.LastLength != 50 {
		t.Errorf("got %q %d/%d, want %q 5/50", conf.LastFile, conf.LastPosition, conf.LastLength, "book.fb2")
	}
}

// Reading the options must not discard the last book: both files are read by
// InitConfig and the order must not matter.
func TestInitConfigRestoresLastFileWithOptions(t *testing.T) {
	confDir := filepath.Join(testHome, common.VENDOR, common.APPNAME)
	writeConfig(t, confDir, "justify = 1\nuseDb = 0\n")
	saved := &Config{confPath: confDir, LastFile: "book.fb2", LastPosition: 5, LastLength: 50}
	saved.SaveLastFileInfo()
	t.Cleanup(func() {
		os.Remove(filepath.Join(confDir, common.CONFIGFILE))
		os.Remove(filepath.Join(confDir, common.LASTFILE))
	})

	conf := mustInitConfigIn(t, "")
	if conf.LastFile != "book.fb2" || conf.LastPosition != 5 || conf.LastLength != 50 {
		t.Errorf("got %q %d/%d, want %q 5/50", conf.LastFile, conf.LastPosition, conf.LastLength, "book.fb2")
	}
	if !conf.Justify || conf.UseDb {
		t.Errorf("Justify=%v UseDb=%v, want true/false from the config file", conf.Justify, conf.UseDb)
	}
}

func TestInitConfigWithoutLastFile(t *testing.T) {
	confDir := filepath.Join(testHome, common.VENDOR, common.APPNAME)
	if _, err := os.Stat(filepath.Join(confDir, common.LASTFILE)); !os.IsNotExist(err) {
		t.Fatalf("a last file is left over from another test (stat error: %v)", err)
	}

	conf := mustInitConfigIn(t, "")
	if conf.LastFile != "" || conf.LastPosition != 0 || conf.LastLength != 0 {
		t.Errorf("got %q %d/%d, want no last book", conf.LastFile, conf.LastPosition, conf.LastLength)
	}
}

func TestInitDatabase(t *testing.T) {
	conf := &Config{confPath: t.TempDir(), UseDb: false}
	if err := conf.InitDatabase(); err != nil {
		t.Errorf("InitDatabase with the library off: %v", err)
	}
	if conf.DbDriver != nil {
		t.Error("DbDriver was created although UseDb is false")
	}

	conf.UseDb = true
	if err := conf.InitDatabase(); err != nil {
		t.Errorf("InitDatabase of a new library: %v", err)
	}
	if conf.DbDriver == nil {
		t.Fatal("DbDriver is nil although UseDb is true")
	}
	if n := len(conf.DbDriver.FilteredBooks()); n != 0 {
		t.Errorf("new database has %d books, want 0", n)
	}
}

func TestInitConfigPortable(t *testing.T) {
	// A configuration file next to the executable switches to portable mode.
	// Here the executable is the test binary.
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binDir := filepath.Dir(exe)
	confFile := filepath.Join(binDir, common.CONFIGFILE)
	if err := os.WriteFile(confFile, []byte("justify = 1\n"), 0o644); err != nil {
		t.Skipf("cannot write next to the test binary: %v", err)
	}
	t.Cleanup(func() { os.Remove(confFile) })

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
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	if _, err := os.UserHomeDir(); err == nil {
		t.Skip("this platform reports a home directory without HOME or USERPROFILE")
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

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

	conf := &Config{confPath: filepath.Join(notADir, "conf"), LastFile: "book.fb2", LastPosition: 1, LastLength: 10}
	err := conf.SaveLastFileInfo()
	if err == nil {
		t.Fatal("saving into a directory that cannot be created returned no error")
	}
	if msg := err.Error(); !strings.Contains(msg, "cannot save the last opened book") || strings.Contains(msg, "\n") {
		t.Errorf("error = %q, want one line that says what was not saved", msg)
	}
	// The failed save leaves the state in memory as it was.
	if conf.LastFile != "book.fb2" || conf.LastPosition != 1 || conf.LastLength != 10 {
		t.Errorf("state after a failed save = %q %d/%d, want book.fb2 1/10",
			conf.LastFile, conf.LastPosition, conf.LastLength)
	}

	loaded := &Config{confPath: conf.confPath}
	loaded.ReadLastFileInfo()
	if loaded.LastFile != "" {
		t.Errorf("read back %q from a directory that cannot exist", loaded.LastFile)
	}

	// With no book open nothing is written, so nothing can fail.
	if err := (&Config{confPath: conf.confPath}).SaveLastFileInfo(); err != nil {
		t.Errorf("saving without a book: %v", err)
	}
}

func TestSaveLastFileInfoWhenFileCannotBeWritten(t *testing.T) {
	// The directory is fine, but a directory sits where the file must go.
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, common.LASTFILE), 0o755); err != nil {
		t.Fatal(err)
	}

	conf := &Config{confPath: dir, LastFile: "book.fb2", LastPosition: 1, LastLength: 10}
	if err := conf.SaveLastFileInfo(); err == nil {
		t.Error("saving over a directory returned no error")
	}
	if _, err := os.Stat(filepath.Join(dir, common.LASTFILE+".tmp")); !os.IsNotExist(err) {
		t.Errorf("the temporary file was left behind (stat error: %v)", err)
	}
}

func TestSaveLastFileInfoReplacesTheOldFile(t *testing.T) {
	dir := t.TempDir()
	first := &Config{confPath: dir, LastFile: "first.fb2", LastPosition: 1, LastLength: 10}
	if err := first.SaveLastFileInfo(); err != nil {
		t.Fatal(err)
	}
	second := &Config{confPath: dir, LastFile: "second.fb2", LastPosition: 2, LastLength: 20}
	if err := second.SaveLastFileInfo(); err != nil {
		t.Fatal(err)
	}

	loaded := &Config{confPath: dir}
	loaded.ReadLastFileInfo()
	if loaded.LastFile != "second.fb2" || loaded.LastPosition != 2 || loaded.LastLength != 20 {
		t.Errorf("read back %q %d/%d, want second.fb2 2/20", loaded.LastFile, loaded.LastPosition, loaded.LastLength)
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

func TestInitDatabaseReportsDamagedLibrary(t *testing.T) {
	booksDir := filepath.Join(t.TempDir(), "conf", common.DBFILE, common.DBCOLLECTION)
	if err := os.MkdirAll(booksDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(booksDir, "corrupt.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	confDir := filepath.Dir(filepath.Dir(booksDir))

	// A damaged record is a warning: the library is there to be used.
	conf := &Config{confPath: confDir, UseDb: true}
	var skipped *db.SkippedRecordsError
	if err := conf.InitDatabase(); !errors.As(err, &skipped) {
		t.Errorf("InitDatabase error = %v, want a *db.SkippedRecordsError", err)
	}
	if conf.DbDriver == nil {
		t.Fatal("DbDriver is nil next to a damaged record")
	}
	if n := len(conf.DbDriver.FilteredBooks()); n != 0 {
		t.Errorf("library has %d books, want 0", n)
	}

	// A library that cannot be read at all is a failure: a file is where the
	// directory of the records must be.
	if err := os.RemoveAll(booksDir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(booksDir, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	conf = &Config{confPath: confDir, UseDb: true}
	if err := conf.InitDatabase(); err == nil || errors.As(err, &skipped) {
		t.Errorf("InitDatabase error = %v, want a failure to read the library", err)
	}

	// With the library off its state does not matter.
	conf = &Config{confPath: confDir, UseDb: false}
	if err := conf.InitDatabase(); err != nil || conf.DbDriver != nil {
		t.Errorf("library off: error %v, DbDriver %v; want neither", err, conf.DbDriver)
	}
}

func TestInitConfigInGivenDirectory(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, "justify = 1\n")
	saved := &Config{confPath: dir, LastFile: "book.fb2", LastPosition: 3, LastLength: 30}
	if err := saved.SaveLastFileInfo(); err != nil {
		t.Fatal(err)
	}

	conf := mustInitConfigIn(t, dir)

	if conf.confPath != dir || conf.Portable {
		t.Errorf("confPath = %q, Portable = %v; want %q, false", conf.confPath, conf.Portable, dir)
	}
	if !conf.Justify || conf.LastFile != "book.fb2" || conf.LastPosition != 3 {
		t.Errorf("settings and last book were not read from the given directory: %+v", conf)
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
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	confFile := filepath.Join(filepath.Dir(exe), common.CONFIGFILE)
	if err := os.WriteFile(confFile, []byte("justify = 1\n"), 0o644); err != nil {
		t.Skipf("cannot write next to the test binary: %v", err)
	}
	t.Cleanup(func() { os.Remove(confFile) })

	dir := t.TempDir()
	conf := mustInitConfigIn(t, dir)

	if conf.Portable || conf.confPath != dir || conf.Justify {
		t.Errorf("Portable = %v, confPath = %q, Justify = %v; want false, %q, false",
			conf.Portable, conf.confPath, conf.Justify, dir)
	}
}

func TestOldHomeConfigDir(t *testing.T) {
	userHome := t.TempDir()
	confPath := filepath.Join(userHome, common.VENDOR, common.APPNAME)

	otherHome := t.TempDir()
	oldPath := filepath.Join(otherHome, common.VENDOR, common.APPNAME)
	if err := os.MkdirAll(oldPath, 0o755); err != nil {
		t.Fatal(err)
	}
	emptyHome := t.TempDir()
	fileHome := t.TempDir()
	if err := os.MkdirAll(filepath.Join(fileHome, common.VENDOR), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fileHome, common.VENDOR, common.APPNAME), nil, 0o644); err != nil {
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
	confDir := filepath.Join(t.TempDir(), common.VENDOR, common.APPNAME)
	oldDir := filepath.Join(t.TempDir(), common.VENDOR, common.APPNAME)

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
	if err := os.MkdirAll(filepath.Join(oldHome, common.VENDOR, common.APPNAME), 0o755); err != nil {
		t.Fatal(err)
	}
	profile := t.TempDir()
	t.Setenv("USERPROFILE", profile)
	t.Setenv("HOME", oldHome)

	conf := mustInitConfigIn(t, "")

	if want := filepath.Join(profile, common.VENDOR, common.APPNAME); conf.confPath != want {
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

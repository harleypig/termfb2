package config

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	term "github.com/nsf/termbox-go"

	"github.com/harleypig/termfb2/internal/common"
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
	saved.SaveLastFileInfo()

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
			tt.conf.SaveLastFileInfo()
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

	conf := InitConfig()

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

	conf := InitConfig()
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

	conf := InitConfig()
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

	conf := InitConfig()
	if conf.LastFile != "" || conf.LastPosition != 0 || conf.LastLength != 0 {
		t.Errorf("got %q %d/%d, want no last book", conf.LastFile, conf.LastPosition, conf.LastLength)
	}
}

func TestInitDatabase(t *testing.T) {
	conf := &Config{confPath: t.TempDir(), UseDb: false}
	conf.InitDatabase()
	if conf.DbDriver != nil {
		t.Error("DbDriver was created although UseDb is false")
	}

	conf.UseDb = true
	conf.InitDatabase()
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

	conf := InitConfig()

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

	conf := InitConfig()

	if want := filepath.Join(cwd, common.VENDOR, common.APPNAME); conf.confPath != want {
		t.Errorf("confPath = %q, want %q", conf.confPath, want)
	}
}

func TestSaveLastFileInfoWhenDirectoryCannotBeCreated(t *testing.T) {
	// The configuration directory is below a regular file. Saving must not
	// panic; reporting the failure is issue #6.
	notADir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notADir, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	conf := &Config{confPath: filepath.Join(notADir, "conf"), LastFile: "book.fb2", LastPosition: 1, LastLength: 10}
	conf.SaveLastFileInfo()

	loaded := &Config{confPath: conf.confPath}
	loaded.ReadLastFileInfo()
	if loaded.LastFile != "" {
		t.Errorf("read back %q from a directory that cannot exist", loaded.LastFile)
	}
}

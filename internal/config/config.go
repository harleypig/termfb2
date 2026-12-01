package config

import (
	"bufio"
	"fmt"
	"github.com/harleypig/termfb2/internal/common"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// ConfigDirEnv is the environment variable that names the directory of the
// settings, the last opened book and the library.
const ConfigDirEnv = "TERMFB2_CONFIG_DIR"

// oldHomeNoticeFile marks, in the configuration directory, that the notice
// about data in another home directory has been shown.
const oldHomeNoticeFile = "old-home-notice"

// The system calls detectPaths makes, variables so that a test can make
// them fail.
var (
	executable  = os.Executable
	userHomeDir = os.UserHomeDir
	getwd       = os.Getwd
)

// Config is the settings of the program and the places of its files. What
// the program does while it runs - the book that is open, where it is read,
// the library - is not here: that is the session of package app.
type Config struct {
	// directory of the settings, the last opened book and the library; see
	// Dir
	confPath string
	// directory an earlier version used on Windows, if it differs from
	// confPath and exists; see OldHomeNotice
	oldHomePath string

	// BinPath is the directory of the executable, empty if it is not known.
	BinPath string
	// Portable tells that the settings are next to the executable; a book
	// inside its directory tree is then stored by a relative name.
	Portable bool

	// BackColor and TextColor are the colours of the text of a book.
	BackColor Colour
	TextColor Colour
	// Justify tells that the text of a book is aligned at both sides.
	Justify bool
	// UseDb tells that the library is on.
	UseDb bool
}

// LastFileInfo is what the "last file" holds: the book that was open when
// the program was closed, and where it was left.
type LastFileInfo struct {
	// File is the name the book is stored under; empty if there is none.
	File string
	// Position is the line that was at the top of the reader, from 0, and
	// Length the number of lines the book had at the width it was read at.
	Position int
	Length   int
}

// InitConfigIn reads the configuration. The directory of the settings, the
// last opened book and the library is, in this order:
//
//   - configDir, if it is not empty (the -config-dir option);
//   - the directory named by the environment variable TERMFB2_CONFIG_DIR;
//   - the directory of the executable, if it holds a configuration file
//     (portable mode);
//   - .rionnag/termfb2 in the home directory of the user.
//
// An error means that no directory could be determined; the configuration is
// not usable then.
func InitConfigIn(configDir string) (*Config, error) {
	conf := new(Config)

	if err := conf.detectPaths(configDir); err != nil {
		return nil, err
	}
	conf.readOptions()

	return conf, nil
}

func (conf *Config) detectPaths(configDir string) error {
	// Without the path of the executable BinPath stays empty: there is no
	// portable mode then, and nothing is looked for in the current directory
	// by mistake.
	if execName, err := executable(); err == nil {
		conf.BinPath = filepath.Dir(execName)
	}

	if configDir == "" {
		configDir = os.Getenv(ConfigDirEnv)
	}
	if configDir != "" {
		// A directory that is asked for wins over portable mode, and book
		// names are not stored relative to the executable.
		if absDir, err := filepath.Abs(configDir); err == nil {
			configDir = absDir
		}
		conf.confPath = filepath.Clean(configDir)
		conf.Portable = false
		return nil
	}

	if conf.BinPath != "" {
		cfile := filepath.Join(conf.BinPath, common.CONFIGFILE)
		if _, err := os.Stat(cfile); err == nil || !os.IsNotExist(err) {
			conf.confPath = conf.BinPath
			conf.Portable = true
			return nil
		}
	}

	hd, homeerr := userHomeDir()
	if homeerr != nil {
		var cwderr error
		hd, cwderr = getwd()
		if cwderr != nil {
			return fmt.Errorf("cannot find a directory for the settings: no home directory (%v) and no current directory (%v); use -config-dir or %s",
				homeerr, cwderr, ConfigDirEnv)
		}
	}
	conf.confPath = filepath.Join(hd, common.VENDOR, common.APPNAME)
	conf.Portable = false
	conf.oldHomePath = oldHomeConfigDir(runtime.GOOS, os.Getenv("HOME"), conf.confPath)

	return nil
}

// oldHomeConfigDir returns the configuration directory that earlier versions
// used on Windows when it is not the current one, confPath, and exists.
//
// Earlier versions looked for the home directory in the HOME environment
// variable first and in USERPROFILE only without it. Shells like Git Bash
// set HOME, cmd and PowerShell do not, so with a HOME that differs from
// USERPROFILE there was one configuration and library per kind of shell.
// Now USERPROFILE is used everywhere, and what was saved below HOME is no
// longer read. On other systems HOME is the home directory, then and now.
func oldHomeConfigDir(goos, homeEnv, confPath string) string {
	if goos != "windows" || homeEnv == "" {
		return ""
	}

	oldPath := filepath.Join(homeEnv, common.VENDOR, common.APPNAME)
	if absPath, err := filepath.Abs(oldPath); err == nil {
		oldPath = absPath
	}
	if strings.EqualFold(oldPath, filepath.Clean(confPath)) {
		return ""
	}
	if stat, err := os.Stat(oldPath); err != nil || !stat.IsDir() {
		return ""
	}

	return oldPath
}

// OldHomeNotice returns a note for the user if settings or a library of an
// earlier version are in a directory that is not read any more (see
// oldHomeConfigDir), and an empty string otherwise. Nothing is copied or
// merged: the same book can have a different position in each place. After
// OldHomeNoticeShown the note is not returned again.
func (conf *Config) OldHomeNotice() string {
	if conf.oldHomePath == "" {
		return ""
	}
	if _, err := os.Stat(filepath.Join(conf.confPath, oldHomeNoticeFile)); err == nil {
		return ""
	}

	return fmt.Sprintf("settings or a library of an earlier version are in %s, but this version uses %s. "+
		"Copy the files across to keep them, or set %s (or use -config-dir) to go on using the old place. "+
		"This note is shown once.", conf.oldHomePath, conf.confPath, ConfigDirEnv)
}

// OldHomeNoticeShown records that the user has seen the note of
// OldHomeNotice.
func (conf *Config) OldHomeNoticeShown() error {
	if err := os.MkdirAll(conf.confPath, 0755); err != nil {
		return err
	}

	text := fmt.Sprintln("The note about", conf.oldHomePath, "has been shown.")
	return os.WriteFile(filepath.Join(conf.confPath, oldHomeNoticeFile), []byte(text), 0644)
}

// Dir returns the directory of the settings, the last opened book and the
// library.
func (conf *Config) Dir() string {
	return conf.confPath
}

// ReadLastFileInfo reads the "last file": the book that was open when the
// program was closed, and where it was left. What is not there, or is not
// the number it should be, is empty or 0; without the file all of it is.
func (conf *Config) ReadLastFileInfo() LastFileInfo {
	var last LastFileInfo

	file, err := os.Open(filepath.Join(conf.confPath, common.LASTFILE))
	if err != nil {
		return last
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	ok := scanner.Scan()
	if ok {
		last.File = strings.TrimSpace(scanner.Text())
	}
	ok = scanner.Scan()
	if ok {
		if n, err := strconv.Atoi(strings.TrimSpace(scanner.Text())); err == nil {
			last.Position = n
		}
	}
	ok = scanner.Scan()
	if ok {
		if n, err := strconv.Atoi(strings.TrimSpace(scanner.Text())); err == nil {
			last.Length = n
		}
	}

	return last
}

// SaveLastFileInfo writes the name and the position of the open book to the
// "last file", from which the next start restores them. It writes nothing,
// and returns nil, if no book is open: last has no name or no lines.
func (conf *Config) SaveLastFileInfo(last LastFileInfo) error {
	if last.File == "" || last.Length == 0 {
		return nil
	}

	if err := os.MkdirAll(conf.confPath, 0755); err != nil {
		return fmt.Errorf("cannot save the last opened book: %w", err)
	}

	content := fmt.Sprintf("%v\n%v\n%v\n", last.File, last.Position, last.Length)
	// Written to a temporary file that then replaces the old one, so that an
	// interrupted write cannot leave a truncated file behind. 0666 is the
	// mode os.Create gives a new file.
	lastPath := filepath.Join(conf.confPath, common.LASTFILE)
	tmpPath := lastPath + ".tmp"
	if err := os.WriteFile(tmpPath, []byte(content), 0666); err != nil {
		return fmt.Errorf("cannot save the last opened book: %w", err)
	}
	if err := os.Rename(tmpPath, lastPath); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("cannot save the last opened book: %w", err)
	}
	return nil
}

// parseBool reports whether an option value switches the option on. Anything
// other than "1", "on" or "true" (in any letter case) is off.
func parseBool(value string) bool {
	return value == "1" || strings.EqualFold(value, "on") || strings.EqualFold(value, "true")
}

func (conf *Config) readOptions() {
	conf.BackColor = Colour{}
	conf.TextColor = Colour{}
	conf.UseDb = true

	file, err := os.Open(filepath.Join(conf.confPath, common.CONFIGFILE))
	if err != nil {
		return
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "#") || strings.HasPrefix(line, "/") {
			continue
		}

		items := strings.SplitN(line, "=", 2)
		if len(items) != 2 {
			continue
		}

		name := strings.TrimSpace(items[0])
		value := strings.TrimSpace(items[1])

		if strings.EqualFold(name, "useDb") {
			conf.UseDb = parseBool(value)
		} else if strings.EqualFold(name, "textColor") {
			conf.TextColor = ParseColour(value)
		} else if strings.EqualFold(name, "backColor") {
			conf.BackColor = ParseColour(value)
		} else if strings.EqualFold(name, "justify") {
			conf.Justify = parseBool(value)
		}
	}
}

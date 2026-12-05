package config

import (
	"bufio"
	"errors"
	"fmt"
	"github.com/harleypig/termreader"
	"github.com/harleypig/termreader/internal/common"
	"github.com/harleypig/termreader/internal/fb2text"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// ConfigDirEnv is the environment variable that names the directory of the
// settings, the last opened book and the library.
const ConfigDirEnv = "TERMREADER_CONFIG_DIR"

// OldConfigDirEnv is the name ConfigDirEnv had before the program was
// renamed from termfb2. It is read only when ConfigDirEnv is not set at all.
const OldConfigDirEnv = "TERMFB2_CONFIG_DIR"

// oldHomeNoticeFile marks, in the configuration directory, that the notice
// about data in another home directory has been shown.
const oldHomeNoticeFile = "old-home-notice"

// The system calls detectPaths makes, variables so that a test can make
// them fail.
var (
	executable    = os.Executable
	userHomeDir   = os.UserHomeDir
	getwd         = os.Getwd
	userConfigDir = os.UserConfigDir
	userDataDir   = func(home string) (string, error) { return systemDataDir(runtime.GOOS, os.Getenv, home) }
)

// SetSystemDirs is for tests, of this package and of others: until the
// function it returns is called, the configuration takes binDir for the
// directory of the executable and home for the home directory, and a new
// installation keeps its settings in home/system/config and its data in
// home/system/data. No environment variable is read or changed for these,
// so a test needs neither its own HOME nor a file next to the test binary.
// It changes variables of this package, so a test that calls it cannot run
// in parallel with another test that starts a configuration.
func SetSystemDirs(binDir, home string) (restore func()) {
	savedExe, savedHome, savedConfig, savedData := executable, userHomeDir, userConfigDir, userDataDir
	executable = func() (string, error) { return filepath.Join(binDir, common.APPNAME), nil }
	userHomeDir = func() (string, error) { return home, nil }
	userConfigDir = func() (string, error) { return filepath.Join(home, "system", "config"), nil }
	userDataDir = func(string) (string, error) { return filepath.Join(home, "system", "data"), nil }
	return func() {
		executable, userHomeDir, userConfigDir, userDataDir = savedExe, savedHome, savedConfig, savedData
	}
}

// SetNoHomeDir is for tests, of this package and of others: until the
// function it returns is called, the configuration takes binDir for the
// directory of the executable, as SetSystemDirs does, and finds neither a
// home directory nor a current directory: asking for them gives homeErr
// and cwdErr. No environment variable and no current directory is changed
// for this. Like SetSystemDirs, it cannot be used by tests that run in
// parallel.
func SetNoHomeDir(binDir string, homeErr, cwdErr error) (restore func()) {
	restoreDirs := SetSystemDirs(binDir, "")
	savedHome, savedWd := userHomeDir, getwd
	userHomeDir = func() (string, error) { return "", homeErr }
	getwd = func() (string, error) { return "", cwdErr }
	return func() {
		userHomeDir, getwd = savedHome, savedWd
		restoreDirs()
	}
}

// Config is the settings of the program and the places of its files. What
// the program does while it runs - the book that is open, where it is read,
// the library - is not here: that is the session of package app.
type Config struct {
	// directory of the last opened book and the library; see Dir
	confPath string
	// directory of the settings file; see SettingsDir
	settingsPath string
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
	// MouseSelects tells that the reader leaves the mouse to the terminal,
	// so that a plain drag selects text (readerMouse = select, issue #147);
	// the program then takes only the wheel, where the terminal sends it as
	// arrow keys. Off, the reader takes the mouse: a click turns the page.
	MouseSelects bool
	// ClickArea is the height of each band of the reader where a click
	// turns the page, in percent of the terminal's height (readerClickArea,
	// issue #225), 0 to MaxClickArea: the top band turns back, the bottom
	// band on, and a click between them does nothing. 0 is no band.
	ClickArea int
	// Pages is how many pages side by side the reader shows (readerPages,
	// issue #121).
	Pages Pages
	// MaxPageWidth is the greatest width of a page of the reader, in
	// characters (readerMaxWidth, issue #163); 0 for no limit.
	MaxPageWidth int
	// ParagraphSpace is the number of empty rows between two paragraphs in
	// the reader (readerParagraphSpace, issue #187), 0 to MaxParagraphSpace.
	ParagraphSpace int
	// Margin is the number of empty columns between the frame and the text
	// of the reader, on each side of a page, and between a box's side and
	// its text (readerMargin, issue #187), 0 to MaxMargin.
	Margin int
	// TopLine is what the line at the top of the reader shows
	// (readerTopLine, issue #165); the zero value is the default line.
	TopLine TopLine
	// SearchRegexp tells that what is typed into the search of the reader is
	// a regular expression (readerSearch = regexp, issue #175); off, it is
	// plain text.
	SearchRegexp bool
	// NoBoxes tells that the reader shows no boxes (readerBoxes = off,
	// issue #172): an author's note of an EPUB book runs on as ordinary
	// text. Off, which is the default, such a block is shown in a frame.
	// It is the boxes part of BookStyles, which readerBoxes and
	// readerBookStyles both set.
	NoBoxes bool
	// BookStyles is what the reader takes from a book's own styles
	// (readerBookStyles, issue #190); the zero value is on, every part
	// that is built. boxesInFile and bookStylesInFile tell that a line of
	// the settings file set readerBoxes and readerBookStyles, so that a
	// later line that disagrees about boxes is reported.
	BookStyles                    BookStyles
	boxesInFile, bookStylesInFile bool
	// Styles is how the reader shows italic, bold and the other styles of
	// a book's text (readerStyles, issue #191); the zero value is on, with
	// the default looks.
	Styles Styles
	// EndMark is what the reader shows below the last line of a book
	// (readerEndMark, issue #227); the zero value is on, DefaultEndMark.
	EndMark EndMark
	// EndSpace is how much of a page's rows of text stays empty below the
	// end line when the book is at its end, in percent (readerEndSpace,
	// issue #227), 0 to MaxEndSpace; 0 puts the end line in the last row.
	EndSpace int
	// UseDb tells that the library is on.
	UseDb bool

	// problems found in the configuration file; see Problems
	problems []Problem
	// settingsUnread tells that the configuration file is there and could
	// not be read; see SettingsUnread
	settingsUnread bool
	// fileSet are the options, by their names in settingRows, that a line
	// of the configuration file set at start; see Settings
	fileSet map[string]bool
	// overrides are the options, by name in lower case, set over the file:
	// with -o, or kept for this run only; see Settings
	overrides map[string]Source
	// settingsDirFound tells that SettingsDir was there at start; see
	// SaveSettings
	settingsDirFound bool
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
	// Place is where the book was left, the same at every width; nil in a
	// last file written before the place was kept, which holds only
	// Position and Length.
	Place *common.Place

	// _ makes == on a LastFileInfo fail to compile: with Place a pointer,
	// == compares addresses, and two records of the same place read apart
	// would differ. Compare the fields, or with reflect.DeepEqual.
	_ [0]func()
}

// InitConfigIn finds the directories of the program (see detectPaths) and
// reads the settings. An error means that no directory could be determined;
// the configuration is not usable then.
func InitConfigIn(configDir string) (*Config, error) {
	conf := new(Config)

	if err := conf.detectPaths(configDir); err != nil {
		return nil, err
	}
	conf.problems = conf.readOptions()
	conf.settingsDirFound = exists(conf.settingsPath)

	return conf, nil
}

// detectPaths finds the directory of the settings and the directory of the
// last opened book and the library. The first of these that applies wins:
//
//  1. configDir, the -config-dir option, and then the directory named by
//     the environment variable TERMREADER_CONFIG_DIR, or by
//     TERMFB2_CONFIG_DIR if that one is not set: all in that directory.
//  2. Portable mode: a termreader.conf or a termfb2.conf beside the
//     executable. All in the directory of the executable.
//  3. An installation of an earlier version: .rionnag/termfb2 in the home
//     directory exists. It is used for all, as before; nothing is moved.
//  4. A new installation: the settings in termreader in the user's directory
//     for settings (os.UserConfigDir), the rest in termreader in the user's
//     directory for data (see systemDataDir).
//
// Wherever a directory named termreader is looked for, one named termfb2
// that an earlier version made is used in its place when only that one is
// there (see renamedDir); nothing is moved or copied.
//
// Without a home directory .rionnag/termreader in the current directory is
// used for all, and so it is where the system has no directory for
// settings or for data.
func (conf *Config) detectPaths(configDir string) error {
	// Without the path of the executable BinPath stays empty: there is no
	// portable mode then, and nothing is looked for in the current directory
	// by mistake.
	if execName, err := executable(); err == nil {
		conf.BinPath = filepath.Dir(execName)
	}

	if configDir == "" {
		env, set := os.LookupEnv(ConfigDirEnv)
		if !set {
			env = os.Getenv(OldConfigDirEnv)
		}
		configDir = env
	}
	if configDir != "" {
		// A directory that is asked for wins over portable mode, and book
		// names are not stored relative to the executable.
		if absDir, err := filepath.Abs(configDir); err == nil {
			configDir = absDir
		}
		conf.setDir(filepath.Clean(configDir))
		return nil
	}

	if conf.BinPath != "" && (exists(filepath.Join(conf.BinPath, common.CONFIGFILE)) ||
		exists(filepath.Join(conf.BinPath, common.OLDCONFIGFILE))) {
		conf.setDir(conf.BinPath)
		conf.Portable = true
		return nil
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
	oldDir := renamedDir(filepath.Join(hd, common.VENDOR))
	conf.oldHomePath = oldHomeConfigDir(runtime.GOOS, os.Getenv("HOME"), oldDir)
	conf.setDir(oldDir)
	if homeerr != nil || exists(oldDir) {
		return nil
	}

	settingsBase, err := userConfigDir()
	if err != nil {
		return nil
	}
	dataBase, err := userDataDir(hd)
	if err != nil {
		return nil
	}
	conf.settingsPath = renamedDir(settingsBase)
	conf.confPath = renamedDir(dataBase)

	return nil
}

// renamedDir returns the program's directory in base: termreader, or the
// termfb2 that a version from before the rename made, if only that one
// exists.
func renamedDir(base string) string {
	return renamed(base, common.APPNAME, common.OLDAPPNAME)
}

// renamed returns base/name, or base/oldName if only that one exists.
func renamed(base, name, oldName string) string {
	path := filepath.Join(base, name)
	if oldPath := filepath.Join(base, oldName); !exists(path) && exists(oldPath) {
		return oldPath
	}
	return path
}

// setDir puts the settings, the last opened book and the library in dir.
func (conf *Config) setDir(dir string) {
	conf.confPath = dir
	conf.settingsPath = dir
}

// exists reports whether path is there. A path that cannot be looked at
// counts as there, so that it is not passed over and something else used.
func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil || !os.IsNotExist(err)
}

// systemDataDir returns the directory for the data of the user's programs
// on the system goos, with getenv for the environment and home the home
// directory: %LocalAppData% on Windows, Library/Application Support in the
// home directory on macOS, lib in it on Plan 9, and elsewhere
// $XDG_DATA_HOME, or .local/share in the home directory if that is not set
// or is not an absolute path (the XDG Base Directory Specification).
func systemDataDir(goos string, getenv func(string) string, home string) (string, error) {
	switch goos {
	case "windows":
		dir := getenv("LocalAppData")
		if dir == "" {
			return "", errors.New("%LocalAppData% is not set")
		}
		return dir, nil
	case "darwin", "ios":
		return filepath.Join(home, "Library", "Application Support"), nil
	case "plan9":
		return filepath.Join(home, "lib"), nil
	}

	if dir := getenv("XDG_DATA_HOME"); filepath.IsAbs(dir) {
		return dir, nil
	}
	return filepath.Join(home, ".local", "share"), nil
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

	oldPath := filepath.Join(homeEnv, common.VENDOR, common.OLDAPPNAME)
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

	inUse := conf.confPath
	if conf.settingsPath != conf.confPath {
		inUse = conf.settingsPath + " and " + conf.confPath
	}
	return fmt.Sprintf("settings or a library of an earlier version are in %s, but this version uses %s. "+
		"Copy the files across to keep them, or set %s (or use -config-dir) to go on using the old place. "+
		"This note is shown once.", conf.oldHomePath, inUse, ConfigDirEnv)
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

// Dir returns the directory of the last opened book and the library.
func (conf *Config) Dir() string {
	return conf.confPath
}

// SettingsDir returns the directory of the settings file. It is Dir, but
// for a new installation that is in the system's directories.
func (conf *Config) SettingsDir() string {
	return conf.settingsPath
}

// SettingsFile returns the path the settings are read from: termreader.conf
// in SettingsDir, or the termfb2.conf of an earlier version where only that
// one is there. The file need not exist.
func (conf *Config) SettingsFile() string {
	return renamed(conf.settingsPath, common.CONFIGFILE, common.OLDCONFIGFILE)
}

// SettingsFileExistsError is what WriteSettingsFile returns when there is a
// settings file already. It matches fs.ErrExist.
type SettingsFileExistsError struct {
	// Path is the file that is there, under the new name or the old one.
	Path string
	// Target is what Path leads to when it is a symbolic link that leads
	// nowhere (see LinkNowhere); empty otherwise.
	Target string
	// Loop tells that Path is a loop of symbolic links (see LinkLoop).
	Loop bool
}

// Error names the file and says that it is not changed.
func (e *SettingsFileExistsError) Error() string {
	switch {
	case e.Target != "":
		return "the settings file " + e.Path + " is " + LinkNowhereText(e.Target) + "; it is left as it is"
	case e.Loop:
		return "the settings file " + e.Path + " is " + LinkLoopText + "; it is left as it is"
	}
	return "the settings file " + e.Path + " is there already; it is left as it is"
}

// LinkNowhere reports whether path is a symbolic link that leads to nothing,
// itself or through other links, and returns the name that is not there:
// the target as path names it, or, past a link to another link, the last
// link's target with that link's directory in front of a relative one, as
// it is read from there and not from path's directory.
func LinkNowhere(path string) (target string, ok bool) {
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		return "", false
	}

	target, end := followLinks(path)
	return target, end == linkNowhere
}

// LinkLoop reports whether path is a symbolic link that leads round to a
// link it passed, itself or through other links, and so to no file.
func LinkLoop(path string) bool {
	if _, err := os.Stat(path); err == nil || errors.Is(err, fs.ErrNotExist) {
		return false
	}

	_, end := followLinks(path)
	return end == linkLoop
}

// LinkLoopText says of a loop of links what it is, in the words both -paths
// and -write-config use.
const LinkLoopText = "a loop of links, which leads to no file"

// linkEnd is where followLinks ends.
type linkEnd int

const (
	// linkElsewhere - at something that is there, or that cannot be read.
	linkElsewhere linkEnd = iota
	// linkNowhere - at a name that is not there.
	linkNowhere
	// linkLoop - past as many links as Linux follows before it stops.
	linkLoop
)

// followLinks follows the symbolic links from path and tells where they
// end; at linkNowhere it returns the name that is not there, as LinkNowhere
// describes it.
func followLinks(path string) (target string, end linkEnd) {
	// 40 links is where Linux stops following; a loop is never left.
	link := path
	for range 40 {
		next, err := os.Readlink(link)
		if err != nil {
			return "", linkElsewhere
		}

		// The directory is resolved first: Join cleans ".." by the name, and
		// the system reads it from where a linked directory really is.
		resolved := next
		if !filepath.IsAbs(next) {
			dir := filepath.Dir(link)
			if real, err := filepath.EvalSymlinks(dir); err == nil {
				dir = real
			}
			resolved = filepath.Join(dir, next)
		}
		if link == path {
			target = next
		} else {
			target = resolved
		}

		info, err := os.Lstat(resolved)
		if errors.Is(err, fs.ErrNotExist) {
			return target, linkNowhere
		}
		if err != nil || info.Mode()&fs.ModeSymlink == 0 {
			return "", linkElsewhere
		}
		link = resolved
	}
	return "", linkLoop
}

// LinkNowhereText says of a link that leads nowhere what it is, in the
// words both -paths and -write-config use: "a link to TARGET, which does
// not exist".
func LinkNowhereText(target string) string {
	return "a link to " + target + ", which does not exist"
}

// Is makes errors.Is(err, fs.ErrExist) true.
func (e *SettingsFileExistsError) Is(target error) bool {
	return target == fs.ErrExist
}

// WriteSettingsFile makes the settings file where this configuration reads
// it, in SettingsDir, with the text of termreader.conf.example: every option
// commented out, so the file changes nothing until it is edited. The
// directory is made if it is not there. It returns the path of the file.
//
// A file that is there, under the new name or the old one, is never touched:
// the error is then a *SettingsFileExistsError with the path of that file.
// Any other error names the path it is about.
func (conf *Config) WriteSettingsFile() (string, error) {
	path := conf.SettingsFile()

	if err := os.MkdirAll(conf.settingsPath, 0755); err != nil {
		return path, fmt.Errorf("cannot write the settings file %s: %w", path, err)
	}

	// O_EXCL is what keeps a file that is there from being overwritten,
	// under either name: SettingsFile names the old one where only it is
	// there. 0666 is the mode os.Create gives a new file.
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0666)
	if errors.Is(err, fs.ErrExist) {
		// A link that leads nowhere is refused too, as O_EXCL refuses it:
		// writing through it would make a file wherever it points.
		target, _ := LinkNowhere(path)
		return path, &SettingsFileExistsError{Path: path, Target: target, Loop: LinkLoop(path)}
	}

	if err != nil {
		return path, fmt.Errorf("cannot write the settings file %s: %w", path, err)
	}

	_, err = file.WriteString(termreader.ConfigExample)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}

	if err != nil {
		// a file cut short would be read as the settings
		os.Remove(path)
		return path, fmt.Errorf("cannot write the settings file %s: %w", path, err)
	}

	return path, nil
}

// ReadLastFileInfo reads the "last file": the book that was open when the
// program was closed, and where it was left. What is not there, or is not
// the number it should be, is empty or 0; without the file all of it is.
// The place is read from the fourth and the fifth line, the paragraph and
// the offset, and is nil unless both are numbers that are not negative; its
// mark from the sixth, if there is one, and the size and the time of the
// file of the book from the seventh and the eighth, if the size is a number
// that is not negative.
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

	var place [2]int
	for i := range place {
		if !scanner.Scan() {
			return last
		}
		n, err := strconv.Atoi(strings.TrimSpace(scanner.Text()))
		if err != nil || n < 0 {
			return last
		}
		place[i] = n
	}
	last.Place = &common.Place{Paragraph: place[0], Offset: place[1]}
	if scanner.Scan() {
		last.Place.Mark = strings.TrimSpace(scanner.Text())
	}
	if scanner.Scan() {
		size, err := strconv.ParseInt(strings.TrimSpace(scanner.Text()), 10, 64)
		if scanner.Scan() && err == nil && size >= 0 {
			last.Place.FileSize, last.Place.FileTime = size, strings.TrimSpace(scanner.Text())
		}
	}

	return last
}

// SaveLastFileInfo writes the name and the position of the open book to the
// "last file", from which the next start restores them. It writes nothing,
// and returns nil, if no book is open: last has no name or no lines.
//
// The file has a line each for the name, the line and the number of lines,
// as it had before the place was kept, and then, if last has a place, one
// for its paragraph and one for its offset, and if it has a mark or the size
// and the time of the file of the book, one each for those three: a version
// that reads three lines, or five, still reads the file.
func (conf *Config) SaveLastFileInfo(last LastFileInfo) error {
	if last.File == "" || last.Length == 0 {
		return nil
	}

	if err := os.MkdirAll(conf.confPath, 0755); err != nil {
		return fmt.Errorf("cannot save the last opened book: %w", err)
	}

	content := fmt.Sprintf("%v\n%v\n%v\n", last.File, last.Position, last.Length)
	if last.Place != nil {
		content += fmt.Sprintf("%v\n%v\n", last.Place.Paragraph, last.Place.Offset)
		if last.Place.Mark != "" || last.Place.Stamped() {
			content += fmt.Sprintf("%v\n%v\n%v\n", last.Place.Mark, last.Place.FileSize, last.Place.FileTime)
		}
	}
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

// boolValues are the values an option that is on or off takes, in any
// letter case, and whether each is on.
var boolValues = map[string]bool{
	"1": true, "on": true, "true": true,
	"0": false, "off": false, "false": false,
}

// parseBool reports whether an option value switches the option on, and
// whether it is one of boolValues. Anything else is off, as it always was.
func parseBool(value string) (on, ok bool) {
	on, ok = boolValues[strings.ToLower(value)]
	return on, ok
}

// notAnOption is what is wrong with a line that is neither an option nor a
// comment.
const notAnOption = "is not an option: an option is name = value, and a comment starts with # or /"

// readOptions reads the configuration file and returns what it found wrong
// in it. Without a file every option has its default and nothing is wrong.
func (conf *Config) readOptions() []Problem {
	conf.BackColor = Colour{}
	conf.TextColor = Colour{}
	conf.MouseSelects = false
	conf.ClickArea = DefaultClickArea
	conf.Pages = PagesAuto
	conf.MaxPageWidth = 0
	conf.ParagraphSpace = DefaultParagraphSpace
	conf.Margin = DefaultMargin
	conf.TopLine = TopLine{}
	conf.SearchRegexp = false
	conf.NoBoxes = false
	conf.BookStyles = BookStyles{}
	conf.boxesInFile, conf.bookStylesInFile = false, false
	conf.Styles = Styles{}
	conf.EndMark = EndMark{}
	conf.EndSpace = DefaultEndSpace
	conf.UseDb = true
	conf.settingsUnread = false
	conf.fileSet = map[string]bool{}

	path := renamed(conf.settingsPath, common.CONFIGFILE, common.OLDCONFIGFILE)
	file, err := openWhenFree(path)
	if os.IsNotExist(err) {
		return nil
	}

	if err != nil {
		conf.settingsUnread = true
		return []Problem{{File: path, Text: fmt.Sprintf("cannot read the settings: %v", err)}}
	}
	defer file.Close()

	var problems []Problem
	unlisted := 0
	report := func(line int, format string, args ...any) {
		if len(problems) == maxProblems {
			unlisted++
			return
		}
		problems = append(problems, Problem{File: path, Line: line, Text: fmt.Sprintf(format, args...)})
	}

	lines, err := eachSettingsLine(file, func(lineNo int, line string, long bool) {
		if lineNo == 1 {
			// some editors on Windows start the file with a byte order mark
			line = strings.TrimPrefix(line, "\ufeff")
		}
		trimmed := strings.TrimSpace(line)
		// No value can hold # or /, but a comment is only a whole line: one
		// syntax for comments is enough.
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "/") {
			return
		}

		if long {
			report(lineNo, "the line is longer than %d KiB and is not read", maxSettingsLine/1024)
			return
		}

		wrong := false
		lineReport := func(format string, args ...any) {
			wrong = true
			report(lineNo, format, args...)
		}
		if !conf.setOption(line, lineReport, true) {
			report(lineNo, "%q %s", shortened(trimmed), notAnOption)
			return
		}
		// As Settings finds it in the file now: a line whose value the
		// reader takes whole (settingsText.obeyed).
		if row, ok := findRow(strings.TrimSpace(strings.SplitN(line, "=", 2)[0])); ok && !wrong {
			conf.fileSet[row.name] = true
		}
	})

	if unlisted > 0 {
		problems = append(problems, Problem{File: path, Text: unlistedText(unlisted)})
	}
	if err != nil {
		conf.settingsUnread = true
		problems = append(problems, Problem{File: path, Line: lines + 1, Text: fmt.Sprintf("cannot read the settings: %v", err)})
	}

	return problems
}

// maxProblems is the most problems of the configuration file that are
// listed; the rest are counted (unlistedText). A file of a million wrong
// lines would print a line for each to the terminal.
const maxProblems = 50

// unlistedText says that n more problems are not listed.
func unlistedText(n int) string {
	if n == 1 {
		return "1 more problem is not listed"
	}
	return fmt.Sprintf("%d more problems are not listed", n)
}

// maxQuoted is the most characters of a line a message quotes.
const maxQuoted = 60

// shortened returns s cut to its first maxQuoted characters, with "…" after
// them where it was cut: a line can be 64 KiB long (maxSettingsLine).
func shortened(s string) string {
	n := 0
	for i := range s {
		if n == maxQuoted {
			return s[:i] + "…"
		}
		n++
	}
	return s
}

// maxSettingsLine is the most bytes of a line of the settings file, its line
// end aside, that are read: the bound bufio.Scanner gave the reader before.
// The writer keeps a longer line as it is (settingsText.find).
const maxSettingsLine = bufio.MaxScanTokenSize

// eachSettingsLine calls line for each line of r, numbered from 1, without
// its "\n" or "\r\n", as bufio.ScanLines splits them. A line of more than
// maxSettingsLine bytes is read past: line gets its first bytes and long,
// and no more than that is held. It returns the number of lines read, and
// an error of r that stopped the reading after them.
func eachSettingsLine(r io.Reader, line func(lineNo int, text string, long bool)) (int, error) {
	in := bufio.NewReaderSize(r, maxSettingsLine+1)
	n := 0
	for {
		chunk, err := in.ReadSlice('\n')
		text := string(chunk)
		long := false
		for errors.Is(err, bufio.ErrBufferFull) {
			long = true
			_, err = in.ReadSlice('\n')
		}

		if err != nil && !errors.Is(err, io.EOF) {
			return n, err
		}
		if text == "" {
			return n, nil
		}

		n++
		text = strings.TrimSuffix(text, "\n")
		line(n, strings.TrimSuffix(text, "\r"), long)
		if err != nil {
			return n, nil
		}
	}
}

// setOption reads line, "name = value", and sets the option it names; what
// is wrong with the value goes to report, and with it how the value is read
// if fromFile, as the program then goes on. It returns false, and sets
// nothing, if line is not of that form.
func (conf *Config) setOption(line string, report func(string, ...any), fromFile bool) bool {
	items := strings.SplitN(line, "=", 2)
	name := strings.TrimSpace(items[0])
	if len(items) != 2 || name == "" {
		return false
	}

	value := strings.TrimSpace(items[1])

	for _, opt := range readerOptions {
		if strings.EqualFold(name, opt.name) {
			opt.set(conf, report, opt.name, value, fromFile)
			return true
		}
	}

	report("unknown option %q; the options are %s", name, optionNames())
	return true
}

// readerOption is an option of the settings file: its name, as the example
// spells it, and what reads a value of it into conf (see setOption for
// report and fromFile).
type readerOption struct {
	name string
	set  func(conf *Config, report func(string, ...any), name, value string, fromFile bool)
}

// readerOptions are the options the reader takes, in the order the message
// for an unknown option names them. An option is added to the reader here
// and nowhere else in this file; TestReaderOptionsEverywhere goes red while
// the example file or the settings list lacks it.
var readerOptions = []readerOption{
	{"useDb", func(c *Config, r func(string, ...any), n, v string, f bool) { c.UseDb = readBool(r, n, v, c.UseDb, f) }},
	{"textColor", func(c *Config, r func(string, ...any), n, v string, f bool) {
		c.TextColor = readColour(r, n, v, c.TextColor, f)
	}},
	{"backColor", func(c *Config, r func(string, ...any), n, v string, f bool) {
		c.BackColor = readColour(r, n, v, c.BackColor, f)
	}},
	{"justify", func(c *Config, r func(string, ...any), n, v string, f bool) {
		c.Justify = readBool(r, n, v, c.Justify, f)
	}},
	{"readerMouse", func(c *Config, r func(string, ...any), _, v string, f bool) {
		c.MouseSelects = readMouse(r, v, c.MouseSelects, f)
	}},
	{"readerClickArea", func(c *Config, r func(string, ...any), n, v string, f bool) {
		c.ClickArea = readCount(r, n, v, c.ClickArea, MaxClickArea, f)
	}},
	{"readerPages", func(c *Config, r func(string, ...any), _, v string, f bool) { c.Pages = readPages(r, v, c.Pages, f) }},
	{"readerMaxWidth", func(c *Config, r func(string, ...any), _, v string, f bool) {
		c.MaxPageWidth = readMaxWidth(r, v, c.MaxPageWidth, f)
	}},
	{"readerParagraphSpace", func(c *Config, r func(string, ...any), n, v string, f bool) {
		c.ParagraphSpace = readCount(r, n, v, c.ParagraphSpace, MaxParagraphSpace, f)
	}},
	{"readerMargin", func(c *Config, r func(string, ...any), n, v string, f bool) {
		c.Margin = readCount(r, n, v, c.Margin, MaxMargin, f)
	}},
	{"readerTopLine", func(c *Config, r func(string, ...any), _, v string, f bool) {
		c.TopLine = readTopLine(r, v, c.TopLine, f)
	}},
	{"readerSearch", func(c *Config, r func(string, ...any), _, v string, f bool) {
		c.SearchRegexp = readSearch(r, v, c.SearchRegexp, f)
	}},
	{"readerBookStyles", func(c *Config, r func(string, ...any), _, v string, f bool) { c.setBookStyles(r, v, f) }},
	{"readerBoxes", func(c *Config, r func(string, ...any), n, v string, f bool) { c.setBoxes(r, n, v, f) }},
	{"readerStyles", func(c *Config, r func(string, ...any), _, v string, f bool) {
		c.Styles = readStyles(r, v, c.Styles, f)
	}},
	{"readerEndMark", func(c *Config, r func(string, ...any), _, v string, f bool) {
		c.EndMark = readEndMark(r, v, c.EndMark, f)
	}},
	{"readerEndSpace", func(c *Config, r func(string, ...any), n, v string, f bool) {
		c.EndSpace = readCount(r, n, v, c.EndSpace, MaxEndSpace, f)
	}},
}

// optionNames returns the names of readerOptions as a sentence: "a, b and
// c".
func optionNames() string {
	names := make([]string, len(readerOptions))
	for i, opt := range readerOptions {
		names[i] = opt.name
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// readBool reads the value of an option that is on or off, and reports a
// value that is neither. Such a value changes nothing: old, what the option
// was, is returned. See setOption for fromFile.
func readBool(report func(string, ...any), name, value string, old, fromFile bool) bool {
	on, ok := parseBool(value)
	if ok {
		return on
	}

	stays := ""
	if fromFile {
		stays = ". It stays off"
		if old {
			stays = ". It stays on"
		}
	}
	report("%s = %q is not on or off; use 1, on or true, or 0, off or false%s", name, value, stays)
	return old
}

// mouseValues are the values of readerMouse, in any letter case, and
// whether each leaves the mouse to the terminal.
var mouseValues = map[string]bool{"select": true, "page": false}

// readMouse reads the value of readerMouse, and reports a value that is
// neither select nor page. Such a value changes nothing: old, what the
// option was, is returned. See setOption for fromFile.
func readMouse(report func(string, ...any), value string, old, fromFile bool) bool {
	if selects, ok := mouseValues[strings.ToLower(value)]; ok {
		return selects
	}

	stays := ""
	if fromFile {
		stays = ". It stays page"
		if old {
			stays = ". It stays select"
		}
	}
	report("readerMouse = %q is neither select nor page%s", value, stays)
	return old
}

// searchValues are the values of readerSearch, in any letter case, and
// whether each makes what is typed a regular expression.
var searchValues = map[string]bool{"text": false, "regexp": true}

// readSearch reads the value of readerSearch, and reports a value that is
// neither text nor regexp. Such a value changes nothing: old, what the
// option was, is returned. See setOption for fromFile.
func readSearch(report func(string, ...any), value string, old, fromFile bool) bool {
	if regexp, ok := searchValues[strings.ToLower(value)]; ok {
		return regexp
	}

	stays := ""
	if fromFile {
		stays = ". It stays text"
		if old {
			stays = ". It stays regexp"
		}
	}
	report("readerSearch = %q is neither text nor regexp%s", value, stays)
	return old
}

// Pages is how many pages side by side the reader shows: the value of
// readerPages.
type Pages int

const (
	// PagesAuto - two pages where the text of the reader is wide enough for
	// them to be easy to read, one page elsewhere. The default.
	PagesAuto Pages = iota
	// PagesOne - one page, however wide the terminal is.
	PagesOne
	// PagesTwo - two pages wherever both fit.
	PagesTwo
)

// pagesValues are the values of readerPages, in the order of Pages.
var pagesValues = []string{"auto", "one", "two"}

// readPages reads the value of readerPages, in any letter case, and reports
// a value that is none of auto, one and two. Such a value changes nothing:
// old, what the option was, is returned. See setOption for fromFile.
func readPages(report func(string, ...any), value string, old Pages, fromFile bool) Pages {
	for pages, name := range pagesValues {
		if strings.EqualFold(value, name) {
			return Pages(pages)
		}
	}

	stays := ""
	if fromFile {
		stays = ". It stays " + pagesValues[old]
	}
	report("readerPages = %q is none of auto, one and two%s", value, stays)
	return old
}

// readMaxWidth reads the value of readerMaxWidth: a width of at least
// fb2text.MinWidth, the narrowest the book can be formatted for, or 0 or
// nothing for no limit. Any other value is reported and changes nothing:
// old, what the option was, is returned. See setOption for fromFile.
func readMaxWidth(report func(string, ...any), value string, old int, fromFile bool) int {
	if value == "" {
		return 0
	}

	if width, err := strconv.Atoi(value); err == nil && (width == 0 || width >= fb2text.MinWidth) {
		return width
	}

	stays := ""
	if fromFile {
		stays = fmt.Sprintf(". It stays %d", old)
		if old == 0 {
			stays += ", no limit"
		}
	}
	report("readerMaxWidth = %q is neither 0 nor a width of %d or more%s", value, fb2text.MinWidth, stays)
	return old
}

// The bounds and defaults of readerClickArea, readerParagraphSpace,
// readerMargin and readerEndSpace.
const (
	MaxClickArea          = 50
	DefaultClickArea      = 10
	MaxEndSpace           = 50
	DefaultEndSpace       = 10
	MaxParagraphSpace     = 2
	DefaultParagraphSpace = 1
	MaxMargin             = 4
	DefaultMargin         = 1
)

// readCount reads the value of an option that is a number from 0 to most,
// and reports any other value. Such a value changes nothing: old, what the
// option was, is returned. See setOption for fromFile.
func readCount(report func(string, ...any), name, value string, old, most int, fromFile bool) int {
	if n, err := strconv.Atoi(value); err == nil && n >= 0 && n <= most {
		return n
	}

	stays := ""
	if fromFile {
		stays = fmt.Sprintf(". It stays %d", old)
	}
	report("%s = %q is not a number from 0 to %d%s", name, value, most, stays)
	return old
}

// readColour reads the value of a colour option, and reports each word of
// it that is left out, or a value that names nothing. A value without a word
// it knows changes nothing: old, what the option was, is returned. See
// setOption for fromFile.
func readColour(report func(string, ...any), name, value string, old Colour, fromFile bool) Colour {
	colour, unknown, known := parseColourWords(value)

	leftOut, stays := "", ""
	if fromFile {
		leftOut, stays = ", so it is left out", "; "+name+" stays as it was"
		if !known {
			leftOut = ""
		}
	}

	for _, word := range unknown {
		hint := ""
		if strings.ContainsAny(word, " |+") {
			hint = " (only one of +, | and space separates the words of a value)"
		}
		tail := ""
		if !known {
			tail = stays
		}
		report("%s: %q is not a colour, bold, bright, underline or reverse%s%s%s", name, word, leftOut, hint, tail)
	}
	if !known && len(unknown) == 0 {
		report("%s = %q names no colour%s", name, value, stays)
	}

	if !known {
		return old
	}
	return colour
}

// Problem is a line of the configuration file that is not used as it is
// written: an option that is not known, a value that is not one the option
// takes, a line that is neither an option nor a comment. It is a warning
// only; the program runs with what it could read.
type Problem struct {
	// File is the path of the configuration file.
	File string
	// Line is the number of the line, from 1; 0 if the problem is with the
	// whole file.
	Line int
	// Text says what is wrong.
	Text string
}

// String returns the problem as "file:line: text", or "file: text" if it
// is not on one line.
func (p Problem) String() string {
	if p.Line == 0 {
		return fmt.Sprintf("%s: %s", p.File, p.Text)
	}
	return fmt.Sprintf("%s:%d: %s", p.File, p.Line, p.Text)
}

// Problems returns what InitConfigIn found wrong in the configuration file,
// in the order of the lines.
func (conf *Config) Problems() []Problem {
	return conf.problems
}

// SettingsUnread tells whether InitConfigIn found the configuration file
// there and could not read it, whole or in part: its options then have
// their defaults, though the file may set others. A file that is not there
// is read as one that sets nothing, and this is false for it.
func (conf *Config) SettingsUnread() bool {
	return conf.settingsUnread
}

// SetOption reads opt as a line of the configuration file, "name = value",
// and sets the option it names over what the file says.
// An option the file sets wrongly is a warning, but one given this way is an
// error, after which the program does not go on.
func (conf *Config) SetOption(opt string) error {
	var problems []string
	report := func(format string, args ...any) {
		problems = append(problems, fmt.Sprintf(format, args...))
	}

	name := strings.TrimSpace(strings.SplitN(opt, "=", 2)[0])
	other, before := conf.linkedValue(name)
	trimmed := strings.TrimSpace(opt)
	if strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "/") || !conf.setOption(opt, report, false) {
		return fmt.Errorf("%q is not an option: an option is name=value", trimmed)
	}
	if problems != nil {
		return errors.New(strings.Join(problems, "; "))
	}

	if conf.overrides == nil {
		conf.overrides = map[string]Source{}
	}
	conf.overrides[strings.ToLower(name)] = SourceCommandLine
	// the other of readerBookStyles and readerBoxes, changed by this one,
	// follows it unless it is given with -o itself
	if _, after := conf.linkedValue(name); after != before && conf.overrides[strings.ToLower(other)] != SourceCommandLine {
		conf.overrides[strings.ToLower(other)] = SourceLinked
	}
	return nil
}

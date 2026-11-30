package config

import (
	"bufio"
	"fmt"
	ui "github.com/VladimirMarkelov/clui"
	fbutils "github.com/VladimirMarkelov/fb2text"
	"github.com/harleypig/termfb2/internal/common"
	"github.com/harleypig/termfb2/internal/db"
	term "github.com/nsf/termbox-go"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Config struct {
	confPath string

	BinPath   string
	Portable  bool
	BackColor term.Attribute
	TextColor term.Attribute
	Justify   bool

	// info about last opened book
	// lastPosition and lastLength are used in case of DB is off
	LastFile     string
	LastPosition int
	LastLength   int

	Lines []string

	UseDb    bool
	DbDriver common.BookDb

	Info fbutils.BookInfo
}

func InitConfig() *Config {
	conf := new(Config)

	conf.detectPaths()
	conf.readOptions()
	conf.ReadLastFileInfo()

	return conf
}

func (conf *Config) detectPaths() {
	hd, homeerr := os.UserHomeDir()
	if homeerr != nil {
		hd, homeerr = os.Getwd()
		if homeerr != nil {
			panic("Failed to get both user and current directory")
		}
	}

	execName, _ := os.Executable()
	conf.BinPath = filepath.Dir(execName)

	cfile := filepath.Join(conf.BinPath, common.CONFIGFILE)
	if _, err := os.Stat(cfile); os.IsNotExist(err) {
		conf.confPath = filepath.Join(hd, common.VENDOR, common.APPNAME)
		conf.Portable = false
	} else {
		conf.confPath = conf.BinPath
		conf.Portable = true
	}
}

func (conf *Config) ReadLastFileInfo() {
	conf.LastFile = ""
	conf.LastPosition = 0
	conf.LastLength = 0

	file, err := os.Open(filepath.Join(conf.confPath, common.LASTFILE))
	if err != nil {
		return
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	ok := scanner.Scan()
	if ok {
		conf.LastFile = strings.TrimSpace(scanner.Text())
	}
	ok = scanner.Scan()
	if ok {
		if n, err := strconv.Atoi(strings.TrimSpace(scanner.Text())); err == nil {
			conf.LastPosition = n
		} else {
			conf.LastPosition = 0
		}
	}
	ok = scanner.Scan()
	if ok {
		if n, err := strconv.Atoi(strings.TrimSpace(scanner.Text())); err == nil {
			conf.LastLength = n
		} else {
			conf.LastLength = 0
		}
	}
}

// SaveLastFileInfo writes the name and the position of the open book to the
// "last file", from which the next start restores them. It writes nothing,
// and returns nil, if no book is open.
func (conf *Config) SaveLastFileInfo() error {
	if conf.LastFile == "" || conf.LastLength == 0 {
		return nil
	}

	if err := os.MkdirAll(conf.confPath, 0755); err != nil {
		return fmt.Errorf("cannot save the last opened book: %w", err)
	}

	content := fmt.Sprintf("%v\n%v\n%v\n", conf.LastFile, conf.LastPosition, conf.LastLength)
	// 0666 is the mode os.Create gives a new file
	if err := os.WriteFile(filepath.Join(conf.confPath, common.LASTFILE), []byte(content), 0666); err != nil {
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
	conf.BackColor = term.ColorDefault
	conf.TextColor = term.ColorDefault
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
			conf.TextColor = ui.StringToColor(value)
		} else if strings.EqualFold(name, "backColor") {
			conf.BackColor = ui.StringToColor(value)
		} else if strings.EqualFold(name, "justify") {
			conf.Justify = parseBool(value)
		}
	}
}

// InitDatabase opens the library and reads it, if the library is on. The
// error is the one of db.InitDb: a *db.SkippedRecordsError is a warning and
// leaves a usable library in DbDriver.
func (conf *Config) InitDatabase() error {
	if !conf.UseDb {
		return nil
	}

	library, err := db.InitDb(conf.confPath)
	conf.DbDriver = library
	return err
}

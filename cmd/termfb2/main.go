package main

import (
	"flag"
	"github.com/harleypig/termfb2/internal/app"
	cf "github.com/harleypig/termfb2/internal/config"
	"github.com/harleypig/termfb2/internal/tui"
	"os"
)

// getFilenameFromArgs looks for a file name in the argument list and
// generates a full path for the book if the path is not absolute
func getFilenameFromArgs(conf *cf.Config) string {
	flag.Parse()

	currDir, _ := os.Getwd()

	return app.ResolveBookPath(flag.Arg(0), currDir, conf.BinPath)
}

func main() {
	conf := cf.InitConfig()

	// read the last book file name from the configuration file
	// in case of argument list is empty
	fileName, lastFileConf := app.ChooseBook(conf, getFilenameFromArgs(conf))

	// read book database if it is ON
	if conf.UseDb {
		conf.InitDatabase()
		conf.DbDriver.ReadDatabase()
	}

	tui.Run(conf, fileName, lastFileConf)
}

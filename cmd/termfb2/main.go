package main

import (
	"errors"
	"flag"
	"fmt"
	"github.com/harleypig/termfb2/internal/app"
	cf "github.com/harleypig/termfb2/internal/config"
	"github.com/harleypig/termfb2/internal/tui"
	"io"
	"os"
)

const (
	exitError = 1
	exitUsage = 2
)

const usageText = `Usage: termfb2 [book.fb2 | book.zip]

Opens an FB2 book in the terminal. Without an argument the last opened
book is opened again.
`

// getFilenameFromArgs looks for a file name in the argument list and
// generates a full path for the book if the path is not absolute
func getFilenameFromArgs(conf *cf.Config) string {
	flag.Parse()

	currDir, _ := os.Getwd()

	return app.ResolveBookPath(flag.Arg(0), currDir, conf.BinPath)
}

// reportError writes the message for a start-up error and returns the exit
// code of the application: the usage text if there is no book to open, the
// error itself otherwise.
func reportError(w io.Writer, err error) int {
	if errors.Is(err, app.ErrNoBook) {
		fmt.Fprint(w, "termfb2: no book to open\n\n", usageText)
		return exitUsage
	}

	fmt.Fprintf(w, "termfb2: %v\n", err)
	return exitError
}

func main() {
	flag.Usage = func() {
		fmt.Fprint(flag.CommandLine.Output(), usageText)
	}

	conf := cf.InitConfig()

	// read the last book file name from the configuration file
	// in case of argument list is empty
	fileName, lastFileConf := app.ChooseBook(conf, getFilenameFromArgs(conf))

	// stop before the terminal UI starts if there is nothing to show
	if err := app.CheckBookFile(fileName); err != nil {
		os.Exit(reportError(os.Stderr, err))
	}

	// read book database if it is ON
	if conf.UseDb {
		conf.InitDatabase()
		conf.DbDriver.ReadDatabase()
	}

	// the terminal is restored when Run returns
	if err := tui.Run(conf, fileName, lastFileConf); err != nil {
		os.Exit(reportError(os.Stderr, err))
	}
}

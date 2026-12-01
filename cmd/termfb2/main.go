package main

import (
	"errors"
	"flag"
	"fmt"
	"github.com/harleypig/termfb2/internal/app"
	cf "github.com/harleypig/termfb2/internal/config"
	"github.com/harleypig/termfb2/internal/db"
	"github.com/harleypig/termfb2/internal/teaui"
	"github.com/harleypig/termfb2/internal/tui"
	"io"
	"os"
)

const (
	exitError = 1
	exitUsage = 2
)

const usageText = `Usage: termfb2 [-config-dir DIR] [BOOK]

Opens an FB2 or EPUB book in the terminal: book.fb2, also packed with zip
or gzip, or book.epub. What a file is is told from its content, not from
its name. Without an argument the last opened book is opened again.

  -config-dir DIR
        keep the settings, the last opened book and the library in DIR.
        The environment variable TERMFB2_CONFIG_DIR does the same; the
        option wins if both are given.
`

var configDir = flag.String("config-dir", "", "directory of the settings, the last opened book and the library")

// displayEnv names the environment variable that chooses the display, the
// part of the program that draws on the terminal: with the value "tea" the
// one that is being written with Bubble Tea (internal/teaui), with any other
// value or none the one the program always had (internal/tui).
//
// It is there only while the new display is not complete (issue #19), so
// that both can be run and tested; it is not for users and not in the
// documentation. It goes away, with the old display, in the last stage of
// that issue.
const displayEnv = "TERMFB2_UI"

// display returns the function that shows a book for a value of displayEnv.
// Both displays are started the same way and return the same errors; see
// tui.Run.
func display(name string) func(*cf.Config, *app.Session, *app.Book) error {
	if name == "tea" {
		return teaui.Run
	}
	return tui.Run
}

// showOldHomeNotice tells the user, once, that data of an earlier version is
// in a directory that is not read any more. If it cannot be recorded that the
// note was shown, it is simply shown again next time.
func showOldHomeNotice(w io.Writer, conf *cf.Config) {
	notice := conf.OldHomeNotice()
	if notice == "" {
		return
	}

	fmt.Fprintln(w, "termfb2: note:", notice)
	conf.OldHomeNoticeShown()
}

// getFilenameFromArgs looks for a file name in the argument list and
// generates a full path for the book if the path is not absolute
func getFilenameFromArgs() string {
	flag.Parse()

	return app.ResolveBookPath(flag.Arg(0))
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

	flag.Parse()
	conf, err := cf.InitConfigIn(*configDir)
	if err != nil {
		os.Exit(reportError(os.Stderr, err))
	}

	// the session reads the last book file name, for the case that the
	// argument list is empty
	session := app.NewSession(conf)
	fileName := session.ChooseBook(getFilenameFromArgs())

	// read the book before the terminal UI starts: a file that is missing or
	// is not a book is reported without touching the terminal
	book, err := app.ReadBook(fileName)
	if err != nil {
		os.Exit(reportError(os.Stderr, err))
	}

	// read book database if it is ON
	warning, err := libraryWarning(session.OpenLibrary())
	if err != nil {
		os.Exit(reportError(os.Stderr, err))
	}

	// the terminal is restored when the display returns
	err = display(os.Getenv(displayEnv))(conf, session, book)

	// shown after the UI has closed, so that the UI does not draw over it
	if warning != nil {
		fmt.Fprintf(os.Stderr, "termfb2: warning: %v\n", warning)
	}
	showOldHomeNotice(os.Stderr, conf)
	if err != nil {
		os.Exit(reportError(os.Stderr, err))
	}
}

// libraryWarning sorts the result of opening the library. Records that were
// skipped because they are damaged are a warning: the rest of the library is
// loaded and the application can run. Anything else stops the start-up.
func libraryWarning(err error) (warning, fatal error) {
	var skipped *db.SkippedRecordsError
	if errors.As(err, &skipped) {
		return err, nil
	}
	return nil, err
}

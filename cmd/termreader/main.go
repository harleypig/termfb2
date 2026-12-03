package main

import (
	"errors"
	"flag"
	"fmt"
	"github.com/harleypig/termreader/internal/app"
	cf "github.com/harleypig/termreader/internal/config"
	"github.com/harleypig/termreader/internal/db"
	"github.com/harleypig/termreader/internal/tui"
	"io"
	"os"
	"time"
)

const (
	exitError = 1
	exitUsage = 2
)

const usageText = `Usage: termreader [-config-dir DIR] [-o NAME=VALUE]... [BOOK]
       termreader [-config-dir DIR] [-o NAME=VALUE]... -add FILE|DIR...

Opens an FB2 or EPUB book in the terminal: book.fb2, also packed with zip
or gzip, or book.epub. What a file is is told from its content, not from
its name. Without an argument the last opened book is opened again.

  -add  add the books named, and every book below the directories named,
        to the library without opening them, and end. A book that is in
        the library already is left as it is. One line at the end says
        how many books were added.
  -config-dir DIR
        keep the settings, the last opened book and the library in DIR.
        The environment variable TERMREADER_CONFIG_DIR does the same; the
        option wins if both are given.
  -o NAME=VALUE
        set an option of the settings file for this start, over what the
        file says: -o useDb=0, -o justify=1, -o "textColor=bold white".
        It can be given more than once.
`

// showOldHomeNotice tells the user, once, that data of an earlier version is
// in a directory that is not read any more. If it cannot be recorded that the
// note was shown, it is simply shown again next time.
func showOldHomeNotice(w io.Writer, conf *cf.Config) {
	notice := conf.OldHomeNotice()
	if notice == "" {
		return
	}

	fmt.Fprintln(w, "termreader: note:", notice)
	conf.OldHomeNoticeShown()
}

// showConfigProblems writes a line for each problem found in the
// configuration file. They are warnings: the program runs with what could be
// read.
func showConfigProblems(w io.Writer, conf *cf.Config) {
	for _, problem := range conf.Problems() {
		fmt.Fprintf(w, "termreader: %v\n", problem)
	}
}

// reportError writes the message for a start-up error and returns the exit
// code of the application: the usage text if there is no book to open, the
// error itself otherwise.
func reportError(w io.Writer, err error) int {
	if errors.Is(err, app.ErrNoBook) {
		fmt.Fprint(w, "termreader: no book to open\n\n", usageText)
		return exitUsage
	}

	fmt.Fprintf(w, "termreader: %v\n", err)
	return exitError
}

func main() {
	os.Exit(run(os.Args[1:], os.Stderr, tui.Run))
}

// run starts the application with the command-line arguments args, without
// the name of the program, and returns its exit code. Messages are written
// to stderr. startUI shows the book; it is tui.Run, and something else in a
// test, which has no terminal.
func run(args []string, stderr io.Writer, startUI func(*cf.Config, *app.Session, *app.Book) error) int {
	flags := flag.NewFlagSet("termreader", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprint(stderr, usageText)
	}
	configDir := flags.String("config-dir", "", "directory of the settings, the last opened book and the library")
	add := flags.Bool("add", false, "add books to the library without opening them")
	var options []string
	flags.Func("o", "an option of the settings, NAME=VALUE", func(opt string) error {
		options = append(options, opt)
		return nil
	})

	// The flag package has written the message and the usage text already.
	// Asked for help, the keys follow, from the list the program shows them
	// from (#112); a usage error shows the usage only.
	err := flags.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(stderr, app.KeysText())
		return 0
	}

	if err != nil {
		return exitUsage
	}

	if *add && flags.NArg() == 0 {
		fmt.Fprint(stderr, "termreader: -add needs a book or a directory to add\n\n", usageText)
		return exitUsage
	}

	if !*add && flags.NArg() > 1 {
		fmt.Fprint(stderr, "termreader: too many arguments: only one book can be opened\n\n", usageText)
		return exitUsage
	}

	conf, err := cf.InitConfigIn(*configDir)
	if err != nil {
		return reportError(stderr, err)
	}

	for _, opt := range options {
		if err := conf.SetOption(opt); err != nil {
			showConfigProblems(stderr, conf)
			fmt.Fprintf(stderr, "termreader: -o %s: %v\n\n%s", opt, err, usageText)
			return exitUsage
		}
	}

	if *add {
		return runAdd(stderr, conf, flags.Args())
	}

	// The problems in the configuration are written once, as the program
	// ends: after the UI, which would hide them and then bring back what was
	// on the screen before it, or before an error that keeps it from starting.
	stop := func(err error) int {
		showConfigProblems(stderr, conf)
		return reportError(stderr, err)
	}

	// the session reads the last book file name, for the case that the
	// argument list is empty
	session := app.NewSession(conf)
	fileName := session.ChooseBook(app.ResolveBookPath(flags.Arg(0)))

	// read the book before the terminal UI starts: a file that is missing or
	// is not a book is reported without touching the terminal
	book, err := app.ReadBook(fileName)
	if err != nil {
		return stop(err)
	}

	// read book database if it is ON
	warning, err := libraryWarning(session.OpenLibrary())
	if err != nil {
		return stop(err)
	}

	// SCRATCH BREAK (#160, reverted): the warning written while the UI is up
	if warning != nil && os.Getenv("TERMREADER_BREAK") != "" {
		go func() {
			time.Sleep(300 * time.Millisecond)
			fmt.Fprintf(stderr, "termreader: warning: %v\n", warning)
		}()
	}

	// the terminal is restored when the display returns
	err = startUI(conf, session, book)

	// shown after the UI has closed, so that the UI does not draw over it
	showConfigProblems(stderr, conf)
	if warning != nil && os.Getenv("TERMREADER_BREAK") != "during" {
		fmt.Fprintf(stderr, "termreader: warning: %v\n", warning)
	}
	showOldHomeNotice(stderr, conf)
	if err != nil {
		code := reportError(stderr, err)
		if onlyNotices(err) {
			// the message is for the reader, not a failure
			return 0
		}
		return code
	}
	return 0
}

// runAdd adds the books of paths to the library and returns the exit code:
// 0 when the library was written, also when some files could not be read;
// 1 when it could not be read or written, or a name does not exist; 2 when
// the library is off. Nothing is said for a book that was added: a line for
// each file that was not, and one at the end with the counts.
func runAdd(stderr io.Writer, conf *cf.Config, paths []string) int {
	if !conf.UseDb {
		showConfigProblems(stderr, conf)
		fmt.Fprintln(stderr, "termreader: cannot add books: the library is off (useDb)")
		return exitUsage
	}

	counts, err := app.AddBooks(conf, paths, func(problem error) {
		var skipped *db.SkippedRecordsError
		if errors.As(problem, &skipped) {
			fmt.Fprintf(stderr, "termreader: warning: %v\n", problem)
			return
		}
		fmt.Fprintf(stderr, "termreader: %v\n", problem)
	})
	if err != nil {
		fmt.Fprintf(stderr, "termreader: %v\n", err)
	}

	fmt.Fprintf(stderr, "termreader: %d added, %d already in the library, %d could not be read\n",
		counts.Added, counts.Present, counts.Unreadable)
	showConfigProblems(stderr, conf)
	showOldHomeNotice(stderr, conf)

	if err != nil || counts.Missing > 0 {
		return exitError
	}
	return 0
}

// onlyNotices tells whether every part of an error of the UI is no failure:
// a book that was shown in part only (*app.DamagedBookError, issue #117), or
// a record of the library that was left under its old name
// (*app.TidyLibraryError).
func onlyNotices(err error) bool {
	parts := []error{err}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		parts = joined.Unwrap()
	}
	for _, part := range parts {
		var damaged *app.DamagedBookError
		var tidy *app.TidyLibraryError
		if !errors.As(part, &damaged) && !errors.As(part, &tidy) {
			return false
		}
	}
	return true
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

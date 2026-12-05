package main

import (
	"errors"
	"flag"
	"fmt"
	"github.com/harleypig/termreader/internal/app"
	"github.com/harleypig/termreader/internal/common"
	cf "github.com/harleypig/termreader/internal/config"
	"github.com/harleypig/termreader/internal/db"
	"github.com/harleypig/termreader/internal/tui"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	exitError = 1
	exitUsage = 2
)

const usageText = `Usage: termreader [-config-dir DIR] [-o NAME=VALUE]... [BOOK]
       termreader [-config-dir DIR] [-o NAME=VALUE]... -show-passed-over [BOOK]
       termreader [-config-dir DIR] [-o NAME=VALUE]... -add FILE|DIR...
       termreader [-config-dir DIR] [-o NAME=VALUE]... -write-config | -paths
       termreader -styles BOOK
       termreader -version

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
  -paths
        show where the settings file, the library and the last opened
        book are, whether each is there, and whether the reader is
        portable, and end. Nothing is written.
  -show-passed-over
        when an EPUB book opens, the first one and those opened from the
        library, say on the bottom line of the reader what of its
        stylesheets was passed over and why, until the next key: the
        first part, and how many there are if more. -styles prints them
        all. For this start only: it is no setting. Nothing is said for
        a book with nothing passed over.
  -styles BOOK
        print what the book asks its text to look like, and end. First
        the looks, numbered, each with how many lines use it and where
        it comes from (an EPUB book's from its stylesheets, an FB2
        book's from its tags); then what was passed over and why; then
        the lines that have a look. A run of lines of one look is one
        entry ("lines 7-8: block ..."); a line with stretches of another
        look is written in full, each stretch with its look. The reader
        shows the looks of stretches (readerBookStyles); the rest is not
        shown yet.
  -version
        print which version of termreader this is, and end. The help
        (F1) shows the same line last.
  -write-config
        write the settings file where the reader reads it, with every
        option explained and switched off, print its path and end. A
        settings file that is there already is never changed.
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
	os.Exit(runTo(os.Args[1:], os.Stdout, os.Stderr, tui.Run))
}

// run is runTo with the standard output of the process.
func run(args []string, stderr io.Writer, startUI func(*cf.Config, *app.Session, *app.Book) error) int {
	return runTo(args, os.Stdout, stderr, startUI)
}

// runTo starts the application with the command-line arguments args,
// without the name of the program, and returns its exit code. Messages are
// written to stderr; stdout gets only what -version, -write-config and
// -paths print, so that it can be handed on. startUI shows the book; it is
// tui.Run, and something else in a test, which has no terminal.
func runTo(args []string, stdout, stderr io.Writer, startUI func(*cf.Config, *app.Session, *app.Book) error) int {
	flags := flag.NewFlagSet("termreader", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprint(stderr, usageText)
	}
	configDir := flags.String("config-dir", "", "directory of the settings, the last opened book and the library")
	add := flags.Bool("add", false, "add books to the library without opening them")
	writeConfig := flags.Bool("write-config", false, "write the settings file where it is read")
	paths := flags.Bool("paths", false, "show where the files are")
	styles := flags.Bool("styles", false, "print the styles of a book")
	showPassedOver := flags.Bool("show-passed-over", false, "say what of a book's stylesheets was passed over")
	version := flags.Bool("version", false, "print the version")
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

	var ending []string
	for _, option := range []struct {
		name  string
		given bool
	}{{"-version", *version}, {"-write-config", *writeConfig}, {"-paths", *paths}} {
		if option.given {
			ending = append(ending, option.name)
		}
	}
	if wrong := endingOptionsMisuse(ending, *add, flags.NArg()); wrong != "" {
		fmt.Fprint(stderr, "termreader: ", wrong, "\n\n", usageText)
		return exitUsage
	}

	// -show-passed-over is said in the reader, which none of these opens
	if *showPassedOver {
		if *add {
			ending = append(ending, "-add")
		}
		if *styles {
			ending = append(ending, "-styles")
		}
		if len(ending) > 0 {
			fmt.Fprint(stderr, "termreader: -show-passed-over and ", ending[0], " cannot be given together\n\n", usageText)
			return exitUsage
		}
	}

	// before the settings are read: the version needs none of them
	if *version {
		fmt.Fprintln(stdout, app.VersionLine())
		return 0
	}

	// nor does the printout of a book's styles
	if *styles {
		if *add || flags.NArg() != 1 {
			fmt.Fprint(stderr, "termreader: -styles takes one book, and nothing else\n\n", usageText)
			return exitUsage
		}
		if err := app.WriteStyles(stdout, flags.Arg(0)); err != nil {
			return reportError(stderr, err)
		}
		return 0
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

	if *writeConfig {
		return runWriteConfig(stdout, stderr, conf)
	}

	if *paths {
		showPaths(stdout, conf)
		return 0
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
	if *showPassedOver {
		session.TellPassedOver()
	}
	fileName := session.ChooseBook(app.ResolveBookPath(flags.Arg(0)))

	// read the book before the terminal UI starts: a file that is missing,
	// is not a book, or is one of nothing but the start of a section is
	// reported without touching the terminal; with the looks part of
	// readerBookStyles on, or -show-passed-over, an EPUB book is read with
	// its styles
	book, err := app.ReadBookLooks(fileName, session.ReadsForm())
	if err == nil {
		err = session.CheckRows(book)
	}
	if err != nil {
		return stop(err)
	}

	// read book database if it is ON
	warning, err := libraryWarning(session.OpenLibrary())
	if err != nil {
		return stop(err)
	}

	// the terminal is restored when the display returns
	err = startUI(conf, session, book)

	// shown after the UI has closed, so that the UI does not draw over it
	showConfigProblems(stderr, conf)
	if warning != nil {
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

// endingOptionsMisuse returns what is wrong when -version, -write-config or
// -paths, each a run that does one thing and ends, is given with something
// it cannot go with: another of them, -add, or books (nargs of them). given
// holds the names of those that were given. It returns "" when nothing is.
func endingOptionsMisuse(given []string, add bool, nargs int) string {
	switch {
	case len(given) == 0:
		return ""
	case len(given) > 1:
		return given[0] + " and " + given[1] + " cannot be given together"
	case add:
		return given[0] + " and -add cannot be given together"
	case nargs > 0:
		return given[0] + " takes no book"
	}
	return ""
}

// runWriteConfig writes the settings file of conf and returns the exit
// code: 0 when it was written, its path alone on a line of stdout; 1 when a
// settings file is there already, which is left as it is, or it cannot be
// written.
func runWriteConfig(stdout, stderr io.Writer, conf *cf.Config) int {
	path, err := conf.WriteSettingsFile()
	if err != nil {
		fmt.Fprintf(stderr, "termreader: %v\n", err)
		return exitError
	}

	fmt.Fprintln(stdout, path)
	return 0
}

// showPaths writes to w where the files of conf are, whether each is there,
// and whether the run is portable. It writes no file.
func showPaths(w io.Writer, conf *cf.Config) {
	state := func(path string) string {
		_, err := os.Stat(path)
		if target, ok := cf.LinkNowhere(path); ok {
			return cf.LinkNowhereText(target)
		}

		if cf.LinkLoop(path) {
			return cf.LinkLoopText
		}

		if errors.Is(err, fs.ErrNotExist) {
			return "does not exist"
		}

		if err != nil {
			return fmt.Sprintf("cannot be looked at: %v", err)
		}
		return "exists"
	}

	library := filepath.Join(conf.Dir(), common.DBFILE)
	libraryState := state(library)
	if !conf.UseDb {
		libraryState += "; the library is off (useDb)"
	}
	last := filepath.Join(conf.Dir(), common.LASTFILE)

	portable := "no"
	if conf.Portable {
		portable = "yes"
	}

	// The library is a directory; the settings file must be a file, and a
	// directory there, or a link to one, cannot be read as the settings.
	settings := conf.SettingsFile()
	settingsState := state(settings)
	if info, err := os.Stat(settings); err == nil && info.IsDir() {
		settingsState = "a directory, which cannot be read as the settings"
	}
	fmt.Fprintf(w, "settings file:    %s (%s)\n", settings, settingsState)
	fmt.Fprintf(w, "library:          %s (%s)\n", library, libraryState)
	fmt.Fprintf(w, "last opened book: %s (%s)\n", last, state(last))
	fmt.Fprintf(w, "portable:         %s\n", portable)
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

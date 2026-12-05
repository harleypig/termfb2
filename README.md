# termreader
termreader is a simple FB2 and EPUB reader for terminals. The reader does not support all FB2 and EPUB features, but it lets you quickly open and read any FB2 or EPUB file without running a graphical desktop - all you need is a terminal (on Linux and macOS) or cmd (on Windows).

termreader is its own project, based on [termfb2][termfb2] by Vladimir Markelov. The work here started from that code in 2026 and has gone its own way since, reading EPUB as well as FB2 and taking the name termreader from version 0.8.1; up to version 0.8.0 it was called termfb2 here too. What changed is listed in [CHANGELOG.md](CHANGELOG.md).

A demo of termreader in action (the application is in portable mode with changed text and background colors):

<img src="./images/termreader_in_action.gif" alt="termreader in action">


# Features and limitations
## Features
* Does not need any external libraries or a GUI to open an FB2 or EPUB file
* The application tells what a file is from its content, whatever its name is. An FB2 file can be plain, packed with zip or packed with gzip; it is unpacked automatically before reading. A zip file that is not an EPUB book is read as a packed FB2 book: the book is the first file in it whose name ends in `.fb2`. So `book.fb2.zip`, `book.zip` or any other name works, as long as the file inside is named `*.fb2`
* An FB2 book does not have to be in UTF-8: the reader uses the encoding the first line of the file declares, for example `<?xml version="1.0" encoding="windows-1251"?>`
* Remembers the last opened file and the position in it (this always works and does not depend on the library). A book is the last opened file as soon as it is opened, from the command line or from the library, at the place it opens at, so a place saved earlier is kept rather than set back to the start; after that the place is saved while you read, at most 30 seconds after you last moved, and again when the reader closes - also when the terminal window is closed under it on Linux and macOS
* Optional (enabled by default) library - a book is added to the library as soon as it is opened, and books or whole directories can be added without opening them (`-add`, see *Adding books to the library*). The library stores the following information about every book: author, title, sequence (the name of the series and the number of the book in it, if the book gives one; a book that was in the library before the number was kept gets it the next time it is opened), genre, language, date added, date completed (shown to the minute in the local time zone), the last saved position in the book (so you can read a few books in turns and continue every time from the line you stopped at), and the file path (in portable mode, if the book is in the directory of the executable or in one of its sub-directories, the path is relative to that directory, so the whole directory can be moved; in any other case the path is absolute). The Lang column of the list shows the language as the book gives it (`en`, `de-DE`), and is empty for a book that gives none
* A book is completed when its last line is on the screen: the title and the library show 100%, and the date is saved as Completed. A book that fits the window shows 100% in both as soon as it is open, but is completed only once a key has moved, or tried to move, in it. A book whose file has changed since its place was saved - made again with a new chapter, for example - is not shown as completed: its Done column shows how far its place is, 99% at the most, and it is not sorted with the finished books until it is opened again. The date it was completed stays
* The library has a simple lookup: an incremental filter. Just start typing inside the library and the book list is filtered as you type. You do not need to choose a column to filter by - the application looks for the typed text in the author's first and last name, the title, the sequence with its number (as "Foundation #2"), the genre and the file path at the same time, but not in the language, whose short codes would match almost every book. Upper and lower case letters are the same to the filter
* A book whose file is gone stays in the library, marked with `!` before its row number; the line under the list starts with `[file not found]` for it. Remove it with Delete if you no longer want it
* When the library opens, records that older versions saved under another spelling of a book's path are renamed to the current form, and two records of one book are merged into one, without asking. If the library cannot be written, the records stay as they are and the reason is printed when the reader closes
* Press `s` in the reader for the settings screen: it takes the whole screen and lists every setting with its value and where the value comes from, in groups (Library; Colours and styles; Page; Mouse; Search), each under a heading that the selection passes over. The explanation of the selected setting stands under the list, or, in a terminal wide enough for the list and 30 columns more (104 columns), beside it; in both places it is the same text, and where it does not fit, its last row ends in `...`. The rest of a setting's explanation, which is about writing it in the file, is under *The settings file* below. Right and Left step the selected setting to its next value and the one before. Enter on a setting with a fixed list of values (on and off, a choice, a colour, each value of `readerTopLine`, a number with ten values or fewer, such as `readerMargin`) opens the list over the screen with the current value selected: Up and Down move, Enter or a click takes a value, and Escape or a click outside the list closes it and leaves the setting as it was. The colours open as a grid of their names, each drawn on its own colour, where all four arrows move. A value written in the file in a form the list does not offer is its first row, marked `(set in the file)`; it is changed only in the file. On a number Right and Left step it and digits type one; Enter on a number with more than ten values (`readerClickArea`, `readerEndSpace`, `readerMaxWidth`) gives it its next value. A click on a setting selects it and changes nothing; a click on the setting already selected opens its list, and does nothing on a number with more than ten values, which only the keyboard changes. The second click of a double click does not take a value from the list it opened. A change takes effect at once; to see it, press `p` or click `(P)review your changes` in the bottom line (`(P)review` in a narrow terminal), which shows the reader with the changes so far, and any key or click comes back to the setting you were on without doing anything else. On leaving, the settings screen asks whether to save the changes to the settings file, keep them for this run only, or drop them. A setting written in the file in its expressive form (a pattern in `readerTopLine`, a list of looks in `readerStyles`) is shown there but changed only in the file. The settings file is the full way to set things, and you edit it by hand: `termreader -write-config` makes it where the reader reads it, with every option explained and switched off, and *The settings file* below lists the options. `-o NAME=VALUE` on the command line sets an option for one start
* The reader is not portable by default: it keeps its files in the user's directories (see *Files used and created by the application* below). To make it portable, create a file named termreader.conf (it can be empty) in the same directory as the executable before you start the reader. Where the file is makes the reader portable, not what is in it
* Two ways of displaying the text: with and without justification. For examples of how both modes look, please see the images in the [fb2text repository](https://github.com/VladimirMarkelov/fb2text). The first line of a paragraph is indented by two spaces, an empty row separates two paragraphs, and the text stands one empty column in from the frame on each side; `readerParagraphSpace` and `readerMargin` change both (see *The settings file* below). Wide characters (Chinese, Japanese, Korean) take two columns. When the environment variable `RUNEWIDTH_EASTASIAN` is true (`1`, `t`, `true`), characters of ambiguous width, such as Cyrillic and Greek letters and many symbols, take two columns, in the text of a book as on the rest of the screen; set it only if your terminal draws them two columns wide
* When the text is scrolled by a page up or down, the last or first visible line is kept on the screen to make reading more comfortable
* The columns of the library show short text, but if you select a cell, the line under the list shows its full value
* F1 shows the keys of the view you are in, and the bottom line of the frame says so
* The text follows the terminal: when the terminal is resized, the open book is formatted again for the new width and the text that was at the top of the reader stays at the top. The place in a book is saved as a paragraph and a position in it, so a book opened again in a terminal of another width opens at the same text. The place also keeps a short fingerprint of the paragraph it is in and of the paragraphs around it (not their text), so a book whose file is made again - a serial with a new chapter, a corrected paragraph, a paragraph added or removed before the place - opens at the text it was left at. A place saved by version 0.8.0 or earlier is only a line and a number of lines: in a book whose file has changed since, it opens at the same line, and the bottom line says, until the first key, that the place is a guess
* A table of contents: `t` in the reader lists the entries of the book's table, each indented by how deep it is nested, with the one you are in selected; Enter goes to the selected entry, putting its first line at the top, and Escape or `t` closes the list where you were. An EPUB book's own table is used (its navigation document, else its NCX file); an FB2 book's table is made from the titles of its sections, and so is an EPUB book's that has none, from its headings. A book with neither has no table, and `t` says so in the bottom line
* Mouse support: the mouse wheel scrolls the text in the reader, and a click near the top or the bottom of the window turns the page (a tenth of the window's height each, by default: see **readerClickArea** below); a click between them does nothing, so a click that only brings the window forward keeps your place; in the library the wheel moves the selection and a click selects a cell or sorts by a column; in the table of contents the wheel moves the selection and a click goes to an entry (see *Hotkeys* below). Hold Shift while you drag to select text in the terminal, or set `readerMouse=select` to select with a plain drag (see *Copying text* below)
* Copy the text on the screen with `c`: the reader sends it to the terminal's clipboard without the frame, each paragraph on one line (see *Copying text* below)
* Author's notes in a box: in an EPUB book made from a web serial, an author's note, and any block the book's stylesheet draws a border around, is shown in a frame of single lines as wide as the page, with its text the margin in from each side (`readerMargin`, one column at least). A note longer than the screen goes on at the top of the next screen, and from the left page to the right one, with its sides and without a new top line. `c` copies the note's text without the frame, and the search finds text in it as anywhere else. Set `readerBoxes=0` to show the text without boxes (see **readerBoxes** below)
* The styles of the text: italic, bold, bold italic, underlined, struck through and fixed-width text (FB2's **emphasis**, **strong**, **strikethrough** and **code**; EPUB's **em**, **i**, **b**, **strong**, **u**, **s**, **del**, **ins**, **code** and its kin, and **cite**) each look different from plain text and from each other, as far as the terminal can show them. The text stays the same: the place in the book, the search and `c`, which copies plain text, are as they are without the styles, and a match of the search is shown in reverse video over a style. Set `readerStyles=off` for plain text, or say how each kind looks (see **readerStyles** below)
* The looks an EPUB book's own styles ask for: where its stylesheets, or the `style` attribute of an element, make a stretch of text italic or upright, bold or not bold, underlined, struck through, fixed-width (where the first font family they name is a fixed-width one: `"Courier New", monospace` is, `Georgia, monospace` is not), in small capitals, or in capitals, small letters or capitalised words, the reader draws it so, over the looks its tags give it. Small capitals are drawn in capitals, letter for letter, with a look of their own that is plain by default (`smallcaps` in **readerStyles**); a letter whose capital is not one character of the same width, such as `ß`, is drawn as it is written. Only the drawing changes: the place in the book, the search and `c` see the letters the book has. A line shows at most 1024 stretches of a look of their own, and the rest of such a line takes the look of the line. An FB2 book, and an EPUB book without a stylesheet or a `style` attribute, look as before. Set `readerBookStyles=boxes` for the looks of the tags alone with the boxes, or `readerBookStyles=off` for neither (see **readerBookStyles** below)
* Two pages side by side in a very wide terminal, like an open book: when the text of the reader is at least 160 columns wide, the text runs down the left page and on at the top of the right one, with four empty columns between them. A page key moves by both pages and keeps the last line of the right page as the first line of the left one; a line key moves the text by one line through both pages; a click turns the pages in the same rows at the top and the bottom as with one page; `c` copies both pages. The place in the book is the line at the top of the left page, and means the same text with one page and with two. Set `readerPages=one` to keep one page, or `readerPages=two` to have two in any terminal they fit in, and `readerMaxWidth` to keep each page from growing wider than a number of columns, in the middle of the window (see **readerPages** and **readerMaxWidth** below)

## Limitations
* No colors of the book's own: the text has the colors of **textColor** and **backColor**, and the color **readerStyles** gives a kind of text, if any; a color the book itself gives its text is not shown
* Footnotes are not links. The reader reads the text of every FB2 **body** section, so the notes, which most books keep in a second body, are shown after the end of the book, and a footnote mark like [1] stays where it is in the text
* Of an EPUB book only the text is shown, with the looks its tags and its styles give it (see **readerStyles** and **readerBookStyles** below): no images, no fonts or colors, and no tables as tables. Of the book's stylesheets two things are shown: the looks of stretches of text (italic, bold, underlined and the rest above), and a block they draw a border around, such as an author's note, in a box (see **readerBoxes** below). Overline, colours, sizes and the layout of blocks are not shown yet; `termreader -styles` prints all of what the book asks its text to look like (see *What a book asks its text to look like* below), and `-show-passed-over` says in the reader what of its stylesheets was passed over. EPUB books with DRM cannot be read
* Only FB2 and EPUB books are supported. A PDF, DjVu or Kindle (MOBI, AZW) file is recognised and the reader says what it is instead of opening it
* An FB2 book of more than 256 MiB, unpacked, is read only up to that size, and the reader says so (see *Troubleshooting*)
* The terminal must be at least 27 columns wide and 17 lines high. In a smaller terminal the reader shows a notice that says so instead of its windows, and goes on when the terminal is made large enough
* The reader does not use the `TERM` environment variable to learn what the terminal can do. It draws with the escape sequences that today's terminals have in common, whatever `TERM` names. It makes one effort: on Linux and macOS it does not start if `TERM` is `dumb` or not set. Beyond that terminal types are not supported and not checked, because different environments set and handle `TERM` differently; in a terminal that does not understand those sequences the screen may look wrong

# Building
You need Go 1.26 or later, the version `go.mod` names. The project is built and tested with the latest Go release, so that is the safest one to use. Then:

```sh
git clone https://github.com/harleypig/termreader.git
cd termreader
go build ./cmd/termreader
```

This makes the executable `termreader` (`termreader.exe` on Windows) in the current directory. `go install ./cmd/termreader` puts it in your Go bin directory instead.

Without a clone, Go can build and install the latest release in your Go bin directory:

```sh
go install github.com/harleypig/termreader/cmd/termreader@latest
```

`termreader -version` says which build you have. A build installed that way names its release; a build from a clone names its commit. A build made with `go run`, or in a git worktree, carries no version, and says `termreader (unknown version)`.

The fuzz tests run once a week (Monday) and can be started by hand: the `Fuzz` workflow runs each fuzz test of the parsers, the formatter, the colour settings and the position and path maths for five minutes each. The seeds of every fuzz test run with each `go test`. To run one locally, name it and its package, for example:

```sh
go test -run '^$' -fuzz '^FuzzParseBook$' -fuzztime 60s -fuzzminimizetime 0 ./internal/fb2text
```

`-fuzzminimizetime 0` keeps the fuzzer from spending its time making each new input smaller. An input that fails is written to `testdata/fuzz/<test name>/` in the package.

To run the tests as CI does, use `go test -race -shuffle=on ./...`; the terminal tests need tmux and run with `scripts/terminal-tests.sh`, which takes `go test` flags such as `-run TestLibrary` and never uses a cached result. On Windows, in Git Bash, the script runs the Linux build in tmux in the Windows Subsystem for Linux, or with `console` the Windows build in a pseudo-console, which is `go test -tags terminal ./internal/termtest`. `scripts/ci/clean-run.sh` runs the tests so that one that writes outside its temporary directories (into the home directory or next to the test binary) fails, and `GOARCH=386 go vet ./...` checks that the tests build for 32 bits. The `Test` job of a pull request shows the coverage of each package beside that of the default branch and marks a package whose coverage went down; that does not fail the check. A helper that the tests of more than one package use lives in `internal/testsupport`, and `scripts/ci/duplicate-helpers.sh` finds one that is defined twice.

The tests build their books when they run, one of each kind in `internal/testsupport` (`go test -v -run TestKindsList ./internal/testsupport` lists them). To write them to files, to open one by hand or to take one as the seed of a fuzz test, name a directory by its absolute path: `TERMREADER_WRITE_KINDS=/tmp/books go test -run TestWriteKinds ./internal/testsupport` writes each kind to `/tmp/books/<kind>/`, and `-run 'TestWriteKinds/^fb2-cut'` picks kinds by name. The tests that read a book of 256 MiB, the largest that is read, take a minute and a half under the race detector, and run only with `TERMREADER_TEST_LARGE_BOOKS=1`, as the weekly cross-platform run sets it.

To run the cheap checks of CI on each commit (gofmt, `go vet`, `GOARCH=386 go vet ./...`, `go vet -tags terminal ./internal/termtest`, `go mod verify` when `go.mod` or `go.sum` changes, `go mod tidy -diff`, the helpers check, conflict markers, large files, YAML, and secrets such as keys and tokens in the files of the commit), install [pre-commit](https://pre-commit.com/) and run `pre-commit install` once in your clone; `pre-commit run --all-files` runs them by hand. They also refuse a commit made on `master`, which changes only through a pull request; on `master` itself, `SKIP=no-commit-to-branch pre-commit run --all-files` runs the rest.

Besides pre-commit, the checks need Go, and bash with `xargs`, `tar` and `mktemp` on the path; the secret scanner, gitleaks, is built with Go the first time the checks run. gofmt reads only the files git tracks, and so does the helpers check where it looks for a helper defined twice, but `go vet`, `go mod tidy -diff` and the helpers check's look at the imports read the working tree: a Go file you have not added can make them refuse a commit that CI would pass, so add it or move it out of the tree. The tests, staticcheck, govulncheck and the terminal tests are left to CI.

To try a build by hand, give every start a directory of its own with `-config-dir`, for example `./termreader -config-dir /tmp/termreader-try book.fb2`, or set `TERMREADER_CONFIG_DIR`. Otherwise the run reads and writes your own settings, last book and library. Setting `XDG_CONFIG_HOME` or `XDG_DATA_HOME` does not keep it apart: where `.rionnag/termreader` or `.rionnag/termfb2` is in your home directory from an earlier version, that directory is used ahead of the system's directories (see *Files used and created by the application*). A termreader.conf beside the executable makes the run portable, so with one at the root of your clone, a build made there by `go build ./cmd/termreader` keeps its settings, last book and library in the clone; `-config-dir` and the environment variable still win over it. The terminal tests set `TERMREADER_CONFIG_DIR` for every start.

`.gitattributes` marks `CHANGELOG.md` with `merge=union`, so a local `git merge` or `git rebase` keeps the lines that two branches added at the same place instead of stopping at a conflict. Look at the result before you commit it: the kept lines come in the order of the two sides, yours first in a merge, which is not always the order the changes were made in, and a line that both branches edited is kept twice, once as each edited it. GitHub may not use the rule, so a pull request can still show a conflict in `CHANGELOG.md`; merge the default branch into it locally, and the rule does the rest.

# Application arguments
```
termreader [-config-dir DIR] [-o NAME=VALUE]... [BOOK]
termreader [-config-dir DIR] [-o NAME=VALUE]... -show-passed-over [BOOK]
termreader [-config-dir DIR] [-o NAME=VALUE]... -add FILE|DIR...
termreader [-config-dir DIR] [-o NAME=VALUE]... -write-config | -paths
termreader -styles BOOK
termreader -version
```

The reader takes a book file name and these options:

* `-add` adds books to the library without opening them, and ends; see *Adding books to the library* below
* `-write-config` writes the settings file where the reader reads it and ends; `-paths` shows where the reader's files are and ends. See *Making the settings file, and where the files are* below
* `-styles BOOK` prints what the book asks its text to look like and ends; the reader shows the looks of stretches of an EPUB book's text and its boxes, not the rest yet. See *What a book asks its text to look like* below
* `-show-passed-over` opens the book as the reader does, and when an EPUB book opens (the first one, and each one opened from the library) the bottom line says once, until the next key, what of its stylesheets was passed over and why: the count first, then the first of them, such as `styles: 2 passed over, first: OEBPS/cascade.css: 2 selectors of kinds not r...`; `-styles` prints them all. It says so with `readerBookStyles=off` too, and says nothing for a book with nothing passed over or for an FB2 book. Where the bottom line has to say that the place the book opened at is a guess, that is said instead. It is for this start only and is no setting: neither the settings file nor `-o` takes it. Given with `-add`, `-paths`, `-write-config`, `-version` or `-styles` it shows the usage text and ends with exit code 2
* `-version` (or `--version`) prints which version of termreader this is on one line of standard output, such as `termreader v0.9.0`, and ends with exit code 0. It needs no terminal and reads no settings file; given with a book, `-add`, `-paths`, `-write-config` or `-show-passed-over` it shows the usage text and ends with exit code 2. A build from a clone adds its commit, the commit's date and `modified` when the tree had changes (a file git does not track counts), and a build that carries no version says `termreader (unknown version)` (see *Building*). The same line is the last line of the help (F1)

* `-config-dir DIR` keeps the settings, the last opened book and the library in DIR (see *Files used and created by the application* below)
* `-o NAME=VALUE` sets an option of the settings file for this start, over what the file says: `-o useDb=0`, `-o justify=1`, `-o "textColor=bold white"`. It can be given more than once. An option that does not exist, or a value the option does not take, shows the message and the usage text and ends the reader with exit code 2

`-h` shows the usage text and every key. Only one book can be given, and the options must come before it: a second book, or an option written after the book, shows the usage text and ends the reader with exit code 2. If you start the reader without a file name, it opens the last opened book again, where you left it; if there is no last opened book, it shows the usage text. If you give a file name, the application does the following: first it checks if it is the file that was opened last - in this case it restores the position saved with the last opened book. If it is not the last opened book, the application looks for the book in the library and takes the position from there. If both ways fail, the reader opens the book from the beginning. A book that cannot be opened - a file that is not there, a directory, a file that cannot be read, or one that is not a book the reader can show - is reported before the terminal is touched, with one line on standard error that names the file by its full path, such as `termreader: cannot open book /home/me/novel.pdf: it is a PDF document; termreader reads FB2 and EPUB books`, and the reader ends with exit code 1.

## Adding books to the library

A book gets into the library when it is opened, or with `-add`, which adds books without opening them:

```
termreader -add ~/books novel.fb2
```

* Every file named, and every file below a directory named, at any depth, is looked at. What a book is, is told from the content of a file, as when it is opened, not from its name. Below a directory, a file that is not a book (a picture, a PDF, a text file) is passed over without a word; a file named on the command line that is not a book is reported. A zip file with an `.fb2` file in it counts as a book, also where the reader cannot unpack it. Symbolic links to files are followed, symbolic links to directories are not
* A book that is in the library already is left as it is: its place, its dates and its record are not changed, and the file is not read again, so adding the same directory again is quick
* A new book is in the library at its first line, not completed, as if it had been opened and closed at once
* The reader does not start, and no terminal is needed. Nothing is printed for a book that is added. A file that looks like a book but cannot be read (damaged without any text, protected with DRM, packed in a way the reader cannot unpack, not readable) gets a line with the reason; a book that can be read in part is added and gets a line saying so, as when it is opened. One line at the end gives the counts: `termreader: 12 added, 3 already in the library, 1 could not be read`. All of it goes to standard error, like every other message of the reader
* Exit code 0 when the library was written, also when some files could not be read; 1 when the library cannot be read or written (the adding stops there) or a name given does not exist; 2 when the library is switched off (`useDb=0`) or no name is given
* `-config-dir`, the environment variable and portable mode apply as for any start: the books go into the library that the reader would use, and in portable mode a book below the directory of the executable is stored by its relative path
* A reader that is running while books are added keeps the list it read when it started; the books added are in its list the next time it starts. Nothing it saves is lost, because every book has its own file in the library

## Making the settings file, and where the files are

```
termreader -write-config
termreader -paths
```

* `-write-config` writes termreader.conf where this start of the reader reads it: `-config-dir`, the environment variable and the other places of *Files used and created by the application* apply. The file is the example of the version that wrote it: every option is commented out and explained, so it changes nothing until you edit it. The directory is made if it is not there
* It never changes a file that is there: if termreader.conf, or termfb2.conf of an earlier version, is in that directory, it names the file, leaves it as it is and ends with exit code 1. A termreader.conf that is a symbolic link to a file that is not there is left as it is too, and called "a link to …, which does not exist", here and by `-paths`; so is a loop of symbolic links, called "a loop of links, which leads to no file". A directory that cannot be made or written to gets a message with the path, and exit code 1
* It does not write the file beside the executable, which would make the reader portable, unless that directory is asked for with `-config-dir` or the environment variable
* It prints the path of the file it wrote alone on a line of standard output, so you can open it at once: `vi "$(termreader -write-config)"`
* `-paths` prints, on standard output, the settings file, the library and the file of the last opened book that this start would use, whether each exists, and whether the reader is portable. It writes nothing. For example:

```
settings file:    /home/me/.config/termreader/termreader.conf (does not exist)
library:          /home/me/.local/share/termreader/book.db (exists)
last opened book: /home/me/.local/share/termreader/last (exists)
portable:         no
```

* Neither starts the reader; neither can be given with the other, with `-add` or with a book (exit code 2). With the library switched off, `-paths` says so on the line of the library; where a directory stands in the settings file's place, it says "a directory, which cannot be read as the settings"

## What a book asks its text to look like

```
termreader -styles book.epub
```

* `-styles` prints, on standard output, what the book asks its text to look like, and ends. **The reader shows part of it**: of an EPUB book's styles, the looks of stretches of text and the boxes (see **readerBookStyles** below); overline, colours, sizes and the layout of blocks are not shown yet
* First the looks: each distinct look the book gives its text, numbered, with how many lines use it and where it comes from: a rule of a stylesheet, by its selector and the stylesheet's name (a class such as `.radio`, an element such as `p`, or both, such as `blockquote.letter`), the `style` attribute of an element (`style attribute`), or the reader's own base for a tag (`base: em`). An FB2 book has no stylesheet: its looks come from its tags through the same base (`base: emphasised`, `base: strong`)
* Then what was passed over, and why, or `Passed over: nothing`; for example a stylesheet the book links that is not in it, one larger than 1 MiB, the stylesheets past 16 MiB for one book, selectors of kinds not read yet (an id, a child or sibling, an attribute, a pseudo-class or pseudo-element), a loop of `@import`, a line with more than 1024 stretches of a look of their own
* Then the lines that have a look; a line here is a paragraph or a title of the book's text, not a row of the screen, and a line with no look is left out. A run of lines of one look is one entry (`lines 7-8: block ...`); a line with stretches of another look is written in full, each stretch with its look and, where its tag asks for something else, what the tag asks for (`mark: italic`)
* A file that is not a book is refused as the reader refuses it, with one line on standard error and exit code 1. It needs no terminal and reads no settings file, so `-config-dir` and `-o` change nothing in it. It takes one book and nothing else: without a book, with a second one or with `-add`, `-paths`, `-write-config` or `-version` it shows the usage text and ends with exit code 2

The start of what it prints for a short test book of this project, and its last line with stretches:

```
Styles of book.epub (EPUB)

Looks: 10
  style 1 (1 line): italic
    from: base: em
  style 2 (2 lines): centred
    from: base: h1
  style 3 (1 line): upright
    from: base: i, blockquote.letter i (OEBPS/example.css)
...
Passed over: nothing

Lines:
...
line 12 "Thanks for reading! Ping."
     block: indent 1em, space above 0, space below 0, left 0, right 0, border all sides 1px solid, padding 0.5em [style 10]
     "Ping.": colour #33aa77, face monospace [style 5]
```

# Hotkeys
`termreader -h` prints this list, and F1 shows the part of it for the view you are in; both are made from one list in the program:

```
Keys. A letter works in either case, but g and G, n and N.

Reader:
  Down, j                 one line down
  Up, k                   one line up
  Page Down, Space, f, Ctrl+F
                          one page down
  Page Up, b, Ctrl+B      one page up
  d, Ctrl+D               half a page down
  u, Ctrl+U               half a page up
  Home, g                 the first line
  End, G                  the last page
  /                       search forward: type, then Enter
  ?                       search backward
  n, N                    the next match, the match before
  Esc                     take the marks of the matches away
  F2                      open the library
  t                       show the table of contents
  s                       open the settings
  F1, h                   show the keys
  c                       copy the text on the screen, without the frame
  q                       quit
  Wheel                   three lines up or down
  Click                   top/bottom rows: a page up/down
  Shift+drag              select text in the terminal

Reader with readerMouse=select, instead of Wheel, Click, Shift+drag:
  Wheel                   up or down, where the terminal sends it as arrow keys
  Drag                    select text in the terminal

Contents:
  Up, Down                the entry above, below
  Page Up, Page Down      a page of entries up, down
  Home, End               the first, the last entry
  Enter                   go to the selected entry
  F1                      show the keys
  Esc, t                  close the table
  Wheel                   three entries up or down
  Click                   go to the entry clicked

Library:
  Up, Down                the row above, below
  Page Up, Page Down      a page of rows up, down
  Ctrl+Home, Ctrl+End     the first, the last row
  Left, Right             the column before, after
  Home, End               the first, the last column
  Typing                  filter the list
  Backspace               take back a character of the filter
  Ctrl+U                  clear the filter
  Enter                   open the book of the row
  Delete                  remove the book from the library, after a question
  F4                      sort by the column: up, down, off
  F1                      show the keys
  Esc, F2                 close the library
  Wheel                   three rows up or down
  Click                   select a cell; on the name of a column: sort

Remove book:
  Tab, Shift+Tab, Up, Down, Left, Right
                          choose the other answer
  Enter, Space            give the chosen answer
  F1                      show the keys
  Esc                     cancel
  Click                   press a button; [■] cancels

Settings:
  Up, Down                the setting above, below
  Page Up, Page Down      a page of settings up, down
  Home, End               the first, the last setting
  Enter                   open the list of values; without one: the next value
  Right                   the next value; on and off flip
  Left                    the value before
  Digits                  type a number, then Enter
  p, Click (P)review      preview the changes; any key or click comes back
  F1                      show the keys
  Esc                     leave; asks about the changes
  Wheel                   the setting above or below
  Click                   select a setting; on the selected one: open its list

Values:
  Up, Down                the value above, below
  Left, Right             in the grid of the colours: the value left, right
  Enter                   take the selected value
  F1                      show the keys
  Esc                     close; the setting stays as it was
  Click                   take a value; outside the list: close it

Settings changed:
  Tab, Shift+Tab, Left, Right
                          choose another answer
  Enter, Space            give the chosen answer
  F1                      show the keys
  Esc                     back to the settings
  Click                   give the answer of a button

Help:
  Up, Down, Page Up, Page Down, Home, End
                          scroll the help
  Esc, F1, q              close the help
  Wheel                   scroll the help

Everywhere:
  Ctrl+Q Ctrl+Q           quit, from any view
  Ctrl+L                  draw the screen again
```

A few things the list does not say:

* Ctrl+Q has to be pressed twice. Any other key after the first Ctrl+Q takes it back; Escape takes it back and does nothing else
* A key pressed with Alt counts as Escape followed by that key. A character typed with AltGr is typed as it is
* F2 saves the place in the book, for the next start and in the library, before the library is shown, so the book's row shows how much is read, and the book is marked completed if its last line is on the screen (a book that fits the window only once a key has moved, or tried to move, in it)
* F4 sorts every column by its own value: Sequence by the name of the series and then by the number of the book in it (2 before 10), FilePath by the path to the file, Added and Completed by time (a book without that date comes first in ascending order). Text is sorted without regard to letter case. A marker in the column header shows the order: ▲ for ascending, ▼ for descending. If sorting is off, the default order is used: by author, title and sequence
* Pasted text goes into the filter of the library as well, and into the line of a search
* `/` and `?` open a line in the bottom of the frame for what to find; Backspace and Ctrl+U edit it as in the filter of the library, Enter searches, and Escape closes it without a search. While the line is open, a click and the wheel do not move the book. `?` opened the help in earlier versions; until something is typed, its line says that the help is F1 (`h` opens it too, outside the line). Enter on an empty line searches again for the last text, and so does a line of nothing but characters that cannot be seen, such as a pasted soft hyphen, unless `readerSearch=regexp`. The search looks at the whole text of the book, the notes of an FB2 book included, and a phrase is found where the screen breaks it over two rows. Letter case does not matter, also beyond English: `strasse` finds `Straße`; and an accented letter is found however the book writes it, as one character or as a letter and a combining mark. The row with the beginning of the match becomes the top row (of the left page with two pages); forward the search begins at the row after the top one and backward at the row before it, so `n` and `N` always move on. Past the end of the book it goes on from the start, and before the start from the end, and the bottom line says so; text that is not in the book is told there and the place does not change. The matches on the screen are shown in reverse video until Escape; `c` copies the text without them. Going to a match saves the place like any other move. Set `readerSearch=regexp` to search with a regular expression (see **readerSearch** below)
* Delete removes only the information about the book from the library; the file itself is not deleted. The book that is open in the reader cannot be removed. In the question, **Cancel** is chosen at first
* The table of contents covers the reader. Its title line says which entry is selected of how many, as `[5/12] Contents`. An entry nested five levels deep or deeper is indented as far as one five levels deep (ten columns), and a title too long for the row ends in `…`. Enter on the entry you are in already puts its first line at the top, and moves the text if you had read on. The other keys of the reader (`q`, `c`, F2, the letters that move the text) do nothing while the table is shown. It takes the mouse also with `readerMouse=select`, as the library does. With two pages, the entry you are in is the one at the top of the left page
* In the library and in the table of contents a click on a scroll bar moves the selection. A scroll bar is shown only while there is something to scroll: the one at the right while some books have no row on the screen, the one at the bottom while some columns are not on the screen in full

With `readerMouse=select` the reader's help (F1) lists the two lines of the mouse under *Reader with readerMouse=select* above instead of the last three lines of the reader; `termreader -h` lists both.

# Copying text
`c` in the reader copies the lines of the book that are on the screen: without the frame, and with the rows of a paragraph joined into one line. The reader sends the text to the terminal with the clipboard escape sequence (OSC 52) and says in the bottom line that it was sent. Whether it arrived, the reader cannot know: not every terminal lets a program write the clipboard, and some ask first or need it switched on in their settings. In tmux, `set -g set-clipboard on` passes the text on to the terminal tmux runs in, and the text is in tmux's paste buffer as well.

To select text with the mouse instead, hold Shift while you drag, or set `readerMouse=select`, which leaves the mouse in the reader to the terminal: a plain drag selects, as in other programs, and a click no longer turns the page. Either way the terminal's own selection copies what is on the screen, the frame included, and the frame of a box (see **readerBoxes**) too. With `readerMouse=select` the wheel scrolls the reader only where the terminal turns it into arrow keys on the full screen of a program that has not asked for the mouse ("alternate scroll"). Many terminals do so; the reader asks a terminal that has the mode switched off to switch it on while the reader runs. tmux does not do it: there the wheel does nothing in the reader with `readerMouse=select` unless tmux is told to send the arrow keys, for example with these lines in `~/.tmux.conf`, which leave every other program as it was:

```
bind -n WheelUpPane if -F '#{&&:#{alternate_on},#{==:#{mouse_standard_flag}#{mouse_button_flag}#{mouse_any_flag},000}}' { send-keys -N 3 Up } { if -F '#{||:#{alternate_on},#{pane_in_mode},#{mouse_any_flag}}' { send-keys -M } { copy-mode -e } }
bind -n WheelDownPane if -F '#{&&:#{alternate_on},#{==:#{mouse_standard_flag}#{mouse_button_flag}#{mouse_any_flag},000}}' { send-keys -N 3 Down } { send-keys -M }
```

In a terminal where the wheel does not scroll with `readerMouse=select`, leave the option out: the reader then takes the mouse, and the wheel scrolls in every terminal.

# Troubleshooting
* A line marked `***` where the text ends - the book is damaged, or larger than 256 MiB. Of an FB2 book the reader shows the text up to the damage; of an EPUB book it shows every part it can read, so the missing part may be anywhere. The line says why, and the same message is printed when the reader closes
* Book does not open - the reader says 'it is a PDF document; termreader reads FB2 and EPUB books' (or a DjVu document, or a Kindle book). The file is not in a format the reader supports: it opens FB2 (plain, zipped or gzipped) and EPUB without DRM
* The reader shows only 'Terminal too small' - the terminal window is smaller than 27 columns by 17 lines, which the reader and the library dialog need. Make the window larger and the reader goes on where it was
* Messages like `termreader: .../termreader.conf:4: ...` after the reader closes - that line of the settings file is not used as written; the message says why and what the reader did instead

# Files used and created by the application
`termreader -paths` shows where they are for a start of the reader. The reader looks for the place of its files in this order and takes the first that applies:

1. `-config-dir DIR`, then the environment variable `TERMREADER_CONFIG_DIR`: all files in that directory. The option wins if both are given
2. Portable mode, a termreader.conf beside the executable: all files in the directory of the executable
3. `.rionnag/termreader` in the user home directory, if it exists, else `.rionnag/termfb2` there, if that exists (where earlier versions kept everything): all files in it
4. Otherwise the system's directories for the user. The settings file is in `termreader` in the directory for settings, and the last opened book and the library are in `termreader` in the directory for data:

| System | Settings (termreader.conf) | Data (last, book.db) |
|---|---|---|
| Linux, BSD | `$XDG_CONFIG_HOME/termreader`, or `~/.config/termreader` | `$XDG_DATA_HOME/termreader`, or `~/.local/share/termreader` |
| Windows | `%AppData%\termreader` | `%LocalAppData%\termreader` |
| macOS | `~/Library/Application Support/termreader` | `~/Library/Application Support/termreader` |

Nothing is moved from `.rionnag/termreader` or `.rionnag/termfb2` to the system's directories.

Up to version 0.8.0 the program was called termfb2, and its files are still found under that name. Nothing is moved, copied or deleted: each old name is read in place where the new one is not there, and where both are there the new one is used.

* `TERMFB2_CONFIG_DIR` is read when `TERMREADER_CONFIG_DIR` is not set at all (an empty `TERMREADER_CONFIG_DIR` counts as set)
* a termfb2.conf beside the executable makes the reader portable too
* a directory `termfb2` in the system's directory for settings or for data is used where there is no `termreader` beside it; each of the two is looked at on its own
* in the directory of the settings, termfb2.conf is read where there is no termreader.conf

On Windows the home directory is the one in `USERPROFILE`, whatever shell the reader is started from. Earlier versions used the `HOME` variable first, which shells like Git Bash set, so a shell with a different `HOME` had its own settings and library. If such a directory exists, the reader says so once when it closes; nothing is copied or merged automatically.

The files:

* file **last** (data) - the name of the last opened book and the position in it
* sub-directory **book.db/books/** (data) - the library, one file per book. The directory is created only if the library is enabled (see **useDb** below)
* file **old-home-notice** (data) - on Windows only: it records that the note about the old `HOME` directory has been shown, so that it is shown once
* optional file **termreader.conf** (settings) - the settings file, below

# The settings file
termreader.conf does not exist by default: `termreader -write-config` makes it from [termreader.conf.example](termreader.conf.example), with every option commented out and explained (see *Making the settings file, and where the files are* above). The application writes it only when asked to: `-write-config` never changes a file that is there, and a save from the settings screen (`s` in the reader) changes only the lines of the options you changed there, and of **readerBookStyles** or **readerBoxes** where the other of the two was changed (see **readerBookStyles**), so everything else in the file is kept byte for byte. A save refuses a file larger than 16 MiB: the screen says so, the file is not changed, and the changes are kept for this run.

The file may start with a byte order mark. Each option is a line `name = value`; spaces around the name and the value do not matter, and option names can be written in upper or lower case. A line whose first character other than spaces or tabs is `#` or `/` is a comment; there are no comments at the end of a line. A line that is not used as written - an option that does not exist, a value the option does not take, a line that is neither an option nor a comment - is reported on standard error, with its line number, after the reader closes. The first 50 such problems are listed and one more line counts the rest (`2 more problems are not listed`), and a line that is no option is quoted to its first 60 characters, then `…`; the reader runs with what it could read, and the exit code does not change. A value an option does not take changes nothing: the option keeps its default, or what an earlier line set it to.

The options, in the order the program lists them:

* **useDb** - use the library to keep information about all read books. It is enabled by default; disable it with `useDb=0`. For this option and for **justify**, `1`, `on` and `true` mean on, and `0`, `off` and `false` mean off
* **textColor** - the color of the text in the reader (the library dialog is not affected by this option). The default value is `default`, which means 'use the default text color of the terminal', so the reader looks right in a light and in a dark terminal. Everything around the text, and the library dialog, always use the default colors of the terminal. Available colors are: black, red, green, yellow, blue, magenta, cyan and white. You can make a color brighter by adding `bold` or `bright` before or after the color name, and you can add `underline`, and `reverse`, which swaps the text and the background colors. Separate the words with spaces, with `+` or with `|`. A word that is not one of these is left out. Examples of correct colors: `textColor=red`, `textColor=white bright`, `textColor=bold red`, `textColor=green+bright`
* **backColor** - the color of the background in the reader. The default value is `default`: the default background color of the terminal. The two options are independent: if only one is set, the other color stays the terminal's. Please read the details in the **textColor** section. With `bold` or `bright` the background is the lighter variant of the color, on every system
* **justify** - display justified or uneven lines. The default value is 0 - justification is disabled; `justify=1` enables it
* **readerMouse** - what the mouse does in the reader: `page` (the default) - the reader takes the mouse, a click near the top or the bottom turns the page (see **readerClickArea**) and the wheel scrolls; `select` - the reader leaves the mouse to the terminal, so that a plain drag selects text, and the wheel scrolls only where the terminal sends arrow keys for it (see *Copying text* above). The library takes the mouse either way
* **readerClickArea** - where a click turns the page in the reader: the height of a band at the top of the window and of one at the bottom, in percent of the window's height, a whole number from `0` to `50`, `10` by default. A click in the top band is a page up and one in the bottom band a page down, anywhere across the row, the title line and the frame's bottom row included, with one page and with two; a click between the bands does nothing and leaves the screen as it was, notices included, so a click that only brings the window forward (in a console window such as PowerShell or `cmd.exe` the whole window is text) keeps your place. Each band is the percent of the window's rows rounded to the nearest row, and one row at least above `0`: in 24 rows `10` makes the bands 2 rows each, in 50 rows 5. `0` - a click never turns the page; `50` - every row does, the upper half up and the lower half down. The wheel scrolls anywhere in the window whatever the value. It has no effect with `readerMouse=select`. Example: `readerClickArea=20`
* **readerPages** - how many pages the reader shows side by side: `auto` (the default) - two pages when the text of the reader is at least 160 columns wide, so that each page is about as wide as the text in a terminal of 80 columns, and one page below that; `one` - always one page; `two` - two pages wherever each can be at least 25 columns wide, the width of the text in the narrowest terminal the reader runs in, and one page in a narrower terminal. With two pages, a book that ends on the left page above its last row shows the line of its end (`--- END OF FILE ---`, see **readerEndMark**) on that page, after five empty rows below the last line or in the page's last row where they do not fit, and the right page stays empty; End shows the marker on the right page, the space of **readerEndSpace** above its bottom
* **readerMaxWidth** - the greatest width of a page in the reader, in columns: a number of 20 or more. `0`, or no value, means no limit, which is the default. A page that would be wider is narrowed to this width and set in the middle of the window, with empty margins at both sides (where one column is left over, it goes to the right margin); two pages are set in the middle together, with the four columns between them as before. Whether `readerPages=auto` shows two pages still depends on the width of the window, not on this option. The title line and the frame keep the whole width. The width counts the text, not the margins of **readerMargin**, which stay outside it. Example: `readerMaxWidth=80`
* **readerParagraphSpace** - the number of empty rows between two paragraphs in the reader: `0`, `1` (the default) or `2`. `0` shows the paragraphs one under the other, told apart only by the indent of their first line. No space is added next to a title, an epigraph, a subtitle, a poem, an empty line the book has, or the start of a section, between the lines of a poem (its stanzas too, which the reader does not tell apart yet) or of a paragraph that a line break splits, between a quotation and its author, between two items of one list in an EPUB book (a nested list's items too; two paragraphs of one item keep their row, as do the rows above and below a list and between two lists), nor where a box begins or ends: those rows are as they are with `0`. A row of space holds no text of the book: the place in the book is never on one, `c` copies the same text with the space and without, and a search never stops in one; the counters of the line at the top count the rows as shown. Example: `readerParagraphSpace=0`
* **readerMargin** - the number of empty columns between the frame of the reader and the text, on both sides of every page, and between the side of a box and its text: `0` to `4`, `1` by default. `0` sets the text against the frame; a box keeps one column inside its sides at `0`. With two pages each page has its margins, and the four columns between the pages stay. In a terminal too narrow for the margin and a page of 20 columns the margin gives way before the text does: in the narrowest terminal, 27 columns, a margin of 1 leaves a page of 23 columns, and a larger margin is made 2. Example: `readerMargin=0`
* **readerTopLine** - what the line at the top of the reader shows, in one of two forms.

  The plain form is a list of names, in order, separated by spaces or commas: `percent` - how much is read, `[35%]`; `lines` - the line at the top of the text out of all lines at this width, `[56/160]`; `pages` - the screen you are on out of all screens at this size, `[5/12]`, where a screen is what one press of a page key moves (both pages, with two, less the one line the key keeps) and the last screen is the one at the end of the book, where no key scrolls further (see **readerEndSpace**), so the percent can reach 100 a few rows before it; `author` - the author, `J.Doe`; `title` - the title; `chapter` - the title of the entry of the book's table of contents that the line at the top of the text is in (the innermost one), which is empty for a book without a table and before its first entry. The parts are separated by a space, a part the book has no value for (no author) is left out, and `author` directly followed by `title` is joined to it with ` - ` when the book has both, so that a book without an author shows its title alone. The default is `percent lines author title`, which gives `[35%] [56/160] J.Doe - The Golden Sample`; an empty value shows nothing. Example: `readerTopLine=pages title`.

  A value with a `%` in it is the pattern form, written as the status line of vim is: `%{title}` is a value (the same names, without brackets: `%{percent}` is `35`), `%%` is a percent sign, any other text is shown as it is, and `%(` and `%)` make a group that is left out when it holds a value and every value in it is empty, so that a book without an author does not leave a stray separator. Vim's colours, widths and alignment are not part of it. A value loses the spaces at its ends, so a space at the start or the end of the line is written in a group with no value in it, which is always shown: `readerTopLine=%( %)%{title}%( %)` shows ` The Golden Sample `. Examples: `readerTopLine=%{title} (%{percent}%%)`, and `readerTopLine=%(%{author}: %)%{title} - page %{pages}`, which shows `J.Doe: The Golden Sample - page 5/12`, and `The Golden Sample - page 5/12` for a book without an author; `readerTopLine=%{title}%( / %{chapter}%)` shows `The Golden Sample / Chapter 3`, and the title alone before the first chapter. A name the reader does not know, or a `%{` or `%(` that is not closed, is reported with the character it is at, and the line stays the default. A line too long for the window is cut at its right end, so the last part gives way first.

  On the command line, put the option in quotes: `termreader -o 'readerTopLine=%{title} [%{percent}%%]' book.fb2`. Those single quotes work in a POSIX shell and in PowerShell; at the prompt of Windows' `cmd.exe` use double quotes, `termreader -o "readerTopLine=%{title} [%{percent}%%]" book.fb2`, and in a `.bat` file, which reads `%%` as one `%`, write every `%` twice: `termreader -o "readerTopLine=%%{title} [%%{percent}%%%%]" book.fb2`
* **readerSearch** - what a search in the reader (`/` and `?`) looks for: `text` (the default) - the text as typed, with letter case folded fully, so that `ß` matches `SS`, and with an accented letter matching it whether it is written as one character or as a letter and a combining mark; `regexp` - a regular expression in the syntax of Go's `regexp` package (RE2), with letter case ignored a character for a character, so there `ß` does not match `SS`.

  A regular expression is used as typed, as changing it would change what some patterns mean: an accented letter typed as one character does not find it written with a combining mark, nor the other way round, and a character that cannot be seen stays in it, so a word pasted with a soft hyphen in it is not found (the book's text has none; the plain search leaves such characters out of what is typed). That syntax has no backreferences and runs in time linear in the text, so no pattern can make a search hang on a large book. A pattern that is not a regular expression is reported in the bottom line, and nothing moves.

  With either value a match lies within one paragraph (or one line of a title, or one note), whatever rows the screen breaks it into: in a regular expression `^` and `$` are the beginning and the end of the paragraph, and nothing reaches into the next one. A match must hold at least one character: a pattern that matches only empty text, such as `x*` where there is no `x`, finds nothing. Example: `readerSearch=regexp`
* **readerBookStyles** - what the reader takes from an EPUB book's own styles, its stylesheets and the `style` attributes of its elements: `looks` - the looks of stretches of text (italic or upright, bold or not, underlined, struck through, fixed-width, small capitals, and letters drawn in capitals, small letters or capitalised words; see *Features* above), and `boxes` - an author's note, or a block the stylesheet draws a border around, in a box (see **readerBoxes**). `on` (the default) takes both; `off` takes neither, so the text has the looks of its tags alone (see **readerStyles**) and no boxes; a list of the parts, separated by spaces or commas, takes those: `readerBookStyles=looks` takes the looks without the boxes. `on` and `off` take the same values as **useDb**. Two more parts, `layout` and `hidden`, are not built yet, and a value that names one is refused. An FB2 book has no styles of its own, so the setting changes nothing in it. **readerBoxes** is another name for the boxes part: where the file sets both, the line read later counts, and a later line that disagrees about boxes is reported. On the settings screen, where one of the two changes the other, the other's row says `follows readerBookStyles` or `follows readerBoxes`, and saving either one brings the other's lines in the file into agreement about boxes, each in its own spelling (`readerBoxes = true` becomes `readerBoxes = false` when `readerBookStyles` is saved as `off`)
* **readerBoxes** - whether the reader shows a block of an EPUB book in a box, as an author's note of a book made from a web serial: a block that the book's own stylesheet gives a border on all four sides, and a block with a class that common tools give an author's note (`webToEpub-author-note`, `author-note`) where the stylesheet says nothing of its border. The box is a frame of single lines as wide as the page, the text the margin of **readerMargin** in from each side, one column at least; on a page narrower than 20 columns plus the sides and the margins (24 with a margin of 1) it is a line above and a line below the block, without sides. It is on by default; `readerBoxes=0` switches it off, and the text is then shown as it is without boxes, in the same places. It takes the same values as **useDb**. It is another name for the boxes part of **readerBookStyles**: where the file sets both, the line read later counts, and a later line that disagrees about boxes is reported
* **readerStyles** - how the reader shows the styles of a book's text, in one of two forms.

  The plain form is on (the default) or off, and takes the same values as **useDb**: on, italic text is shown in italics, bold in bold, bold italic in both, underlined text underlined, struck text struck through, fixed-width text (code) dim, and small capitals plain, as far as the terminal can show them; off, all of the text is plain, as in earlier versions, and no letters are drawn in capitals.

  A value with a `:` in it is the expressive form: a list of `kind:look`, separated by spaces or commas. The kinds are `italic`, `bold`, `bolditalic` (text that is both; by default the looks of italic and bold together), `underline`, `struck`, `fixed` and `smallcaps` (small capitals an EPUB book's styles ask for, drawn in capitals letter for letter whatever their look). A look is one or more of `bold`, `dim`, `italic`, `underline`, `strike` and a color of the text (one of the eight colors of **textColor**, without `bold` or `bright`, or `default`), joined by `+`; `plain` shows the kind as plain text. A kind left out keeps its default. A look is drawn over the colors of **textColor** and **backColor**: a color in it changes the color of the text only.

  A terminal or a font without italics shows italic text plain, which loses the thoughts an author marks that way: there, give italic another look. GNU screen shows italic text in reverse video, the look of a match of the search, and struck text plain; there, `readerStyles=italic:underline+cyan struck:red` keeps each kind apart. Examples: `readerStyles=off` for plain text, and for a terminal without italics `readerStyles=italic:underline+cyan, fixed:plain`; on the command line, `termreader -o "readerStyles=italic:underline+cyan bold:yellow" book.fb2`
* **readerEndMark** - the line the reader shows below the last line of a book, five empty rows down, in the middle of the page and in the colors of the text: `on` (the default) shows `--- END OF FILE ---`; `off` shows nothing, and the row stays empty; any other value is the text to show, as it is written, without dashes added: `readerEndMark=* * *` shows `* * *`. `on` and `off` take the same values as **useDb**. To show one of those words itself, or a text with spaces at its ends, put the text in double quotes: `readerEndMark="off"` shows `off`, and `readerEndMark="  fin  "` keeps its spaces; the quotes are taken off only where the value starts and ends with one, and no other option reads quotes. An empty value is reported, and the option keeps what it had. A text wider than the page is cut to it with three dots, as a long title is, and a character a terminal would take for a command is shown as a space. The line is no part of the book: a search does not find it, `c` does not copy it, and where the book is scrolled to, the counters of the line at the top, the percent and whether the book is read to its end are the same whatever the option says. The settings screen switches `on` and `off`; a text of your own is shown there and changed only in the file. On the command line, quote a text with spaces: `termreader -o "readerEndMark=* * *" book.fb2`
* **readerEndSpace** - where the end of a book stops in the reader: how much of a page's rows of text stays empty below the line of **readerEndMark** when the book is at its end, in percent, a whole number from `0` to `50`, `10` by default. The end of a book is one place: no line key, page key, half-page key, turn of the wheel or click scrolls the text further, End goes exactly there, and a search, an entry of the table of contents, a place saved further on and a terminal made taller all stop there too; a match or an entry in the last screen is shown on that screen rather than at its top, and after an entry there the chapter of the line at the top (`chapter` in **readerTopLine**, and the entry the table of contents opens at) is that entry until the text moves. The space is the percent of a page's rows of text (the window without the title line and the frame's bottom row) rounded to the nearest row, and one row at least above `0`: in 24 rows `10` leaves 2 rows below the line, in 50 rows 5. The space is cut where it would take the book's last line off the screen, as below a damaged book's notice in a small terminal at a large value: at the end the last line of the book is always on the screen, in its top row at the highest, even where the notice is longer than the screen. `0` puts the line in the last row of the text. With two pages the space is counted on the page the line is on. A book that fits the window with its line does not scroll at all, whatever the value, and the place is the same with `readerEndMark=off`, where the row of the line stays empty. The counter of screens in the line at the top (`pages` in **readerTopLine**) reaches its last screen there; the percent is 100, and the book read to its end, as soon as its last line is on the screen, which can be a few rows before. Example: `readerEndSpace=0`

# Where termreader is going
Where the project is heading, and what is proposed for the way there, is written down in [docs/GOAL.md](docs/GOAL.md).

[termfb2]: https://github.com/VladimirMarkelov/termfb2

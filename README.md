# Termfb2
It is a simple FB2 and EPUB reader for terminals. The reader does not support all FB2 and EPUB features, but it lets you quickly open and read any FB2 or EPUB file without running a graphical desktop - all you need is a terminal (on Linux and macOS) or cmd (on Windows).

This is a maintained fork of [VladimirMarkelov/termfb2][upstream]. What changed here is listed in the [changelog](changelog).

A demo of termfb2 in action (the application is in portable mode with changed text and background colors):

<img src="./images/termfb2_in_action.gif" alt="TermFB2 in action">


# Features and limitations
## Features
* Does not need any external libraries or a GUI to open an FB2 or EPUB file
* The application tells what a file is from its content, whatever its name is. An FB2 file can be plain, packed with zip or packed with gzip; it is unpacked automatically before reading. A zip file that is not an EPUB book is read as a packed FB2 book: the book is the first file in it whose name ends in `.fb2`. So `book.fb2.zip`, `book.zip` or any other name works, as long as the file inside is named `*.fb2`
* An FB2 book does not have to be in UTF-8: the reader uses the encoding the first line of the file declares, for example `<?xml version="1.0" encoding="windows-1251"?>`
* Remembers the last opened file and the position in it (this always works and does not depend on the library)
* Optional (enabled by default) library - a book is added to the library as soon as it is opened. The library stores the following information about every book: author, title, sequence (the name of the series and the number of the book in it, if the book gives one; a book that was in the library before the number was kept gets it the next time it is opened), genre, language, date added, date completed (shown to the minute in the local time zone), the last saved position in the book (so you can read a few books in turns and continue every time from the line you stopped at), and the file path (in portable mode, if the book is in the directory of the executable or in one of its sub-directories, the path is relative to that directory, so the whole directory can be moved; in any other case the path is absolute)
* The library has a simple lookup: an incremental filter. Just start typing inside the library and the book list is filtered as you type. You do not need to choose a column to filter by - the application looks for the typed text in the author's first and last name, the title, the sequence with its number (as "Foundation #2"), the genre and the file path at the same time. Upper and lower case letters are the same to the filter
* The reader does not have settings inside the application, but there is a configuration file you edit by hand (please see [termfb2.conf.example](termfb2.conf.example) as an example). The application reads it at start but never writes anything to it, so you can edit it as you wish and all changes are kept. The syntax is simple: a line that starts with `#` or `/` is a comment, every other line is in **key=value** format. Spaces around the key and the value do not matter, and a line the reader does not understand is skipped
* The reader is not portable by default: it reads its configuration from, and writes its library to, the directory ".rionnag/termfb2" in the user home directory. To make it portable, create a file named termfb2.conf (it can be empty) in the same directory as the executable before you start the reader. Where the file is makes the reader portable, not what is in it
* Two ways of displaying the text: with and without justification. For examples of how both modes look, please see the images in the [fb2text repository](https://github.com/VladimirMarkelov/fb2text)
* When the text is scrolled by a page up or down, the last or first visible line is kept on the screen to make reading more comfortable
* The columns of the library show short text, but if you select a cell, the line under the list shows its full value
* Mouse support: the mouse wheel and a click scroll the text in the reader; in the library a click selects a cell or sorts by a column (see *Hotkeys* below)

## Limitations
* No colors (besides the text color and the background color, which can be changed in termfb2.conf). The reader understands FB2 tags like **strong** and **emphasis** but shows their text as plain text
* Footnotes are not links. The reader reads the text of every FB2 **body** section, so the notes, which most books keep in a second body, are shown after the end of the book, and a footnote mark like [1] stays where it is in the text
* Of an EPUB book only the text is shown: no images, styles or tables as tables, and its table of contents is not used for navigation. EPUB books with DRM cannot be read
* Only FB2 and EPUB books are supported. A PDF, DjVu or Kindle (MOBI, AZW) file is recognised and the reader says what it is instead of opening it
* An FB2 book of more than 256 MiB, unpacked, is read only up to that size
* No search available in reading mode yet
* Dynamic console resizing is not fully supported: the application windows use the new terminal size, but if a book is already open, its text is not reformatted for the new width. The book must be reopened to fit it to the new terminal width
* The terminal must be at least 27 columns wide and 17 lines high. In a smaller terminal the reader shows a notice that says so instead of its windows, and goes on when the terminal is made large enough
* The reader does not use the `TERM` environment variable to learn what the terminal can do. It draws with the escape sequences that today's terminals have in common, whatever `TERM` names. It makes one effort: on Linux and macOS it does not start if `TERM` is `dumb` or not set. Beyond that terminal types are not supported and not checked, because different environments set and handle `TERM` differently; in a terminal that does not understand those sequences the screen may look wrong

# Building
You need Go 1.26 or later, the version `go.mod` names. The project is built and tested with the latest Go release, so that is the safest one to use. Then:

```sh
git clone https://github.com/harleypig/termfb2.git
cd termfb2
go build ./cmd/termfb2
```

This makes the executable `termfb2` (`termfb2.exe` on Windows) in the current directory. `go install ./cmd/termfb2` puts it in your Go bin directory instead.

The fuzz tests run once a week (Monday) and can be started by hand: the `Fuzz` workflow runs seven fuzz tests of the parsers, the formatter and the position and path maths for five minutes each. The seeds of every fuzz test run with each `go test`. To run one locally, name it and its package, for example:

```sh
go test -run '^$' -fuzz '^FuzzParseBook$' -fuzztime 60s -fuzzminimizetime 0 ./internal/fb2text
```

`-fuzzminimizetime 0` keeps the fuzzer from spending its time making each new input smaller. An input that fails is written to `testdata/fuzz/<test name>/` in the package.

# Application arguments
```
termfb2 [-config-dir DIR] [BOOK]
```

The reader takes a book file name and one option, `-config-dir DIR` (see *Files used and created by the application* below); `-h` shows the usage text. Only one book can be given, and the option must come before it: a second book, or an option written after the book, shows the usage text and ends the reader with exit code 2. If you start the reader without a file name, it opens the last opened book again, where you left it; if there is no last opened book, it shows the usage text. If you give a file name, the application does the following: first it checks if it is the file that was opened last - in this case it restores the position saved with the last opened book. If it is not the last opened book, the application looks for the book in the library and takes the position from there. If both ways fail, the reader opens the book from the beginning.

# Hotkeys
## Global hotkeys
* Ctrl+Q, then Ctrl+Q again - close the application. Any other key after the first Ctrl+Q takes it back; Escape takes it back and does nothing else
* A key pressed with Alt counts as Escape followed by that key. A character typed with AltGr is typed as it is
## Reader mode
* Arrow Down or J - scrolls one line down
* Arrow Up or K - scrolls one line up
* Page Up or U - scrolls one page up
* Space or Page Down or D - scrolls one page down
* Home - goes to the beginning of the book
* End - goes to the end of the book
* Mouse wheel - scrolls three lines up or down
* Left mouse button - scrolls one page down if the lower half of the text is clicked, one page up if the upper half is
* F2 - opens the book library (if it is enabled). The place in the book is saved to the library first, so the book's row shows how much is read, and the book is marked completed if you are at its end

The letters work in upper and lower case.
## Library dialog
* Escape - closes the library (F2 does not close it)
* Enter - opens the selected book
* Arrow Up and Arrow Down - select the row above or below
* Page Up and Page Down - move the selection one page up or down
* Arrow Left and Arrow Right - select the column before or after
* Home and End - select the first or the last column
* F4 - sorts the book list by the selected column (pressing the key again changes the mode in a cycle: ascending, descending, off - a marker in the column header shows the current mode). Every column sorts by its own value: Sequence by the name of the series and then by the number of the book in it (2 before 10; the column is narrow, so select a cell to see the number in the line under the list), FilePath by the path to the file, Added and Completed by time (a book without that date comes first in ascending order). Text is sorted without regard to letter case. If sorting is off, the default order is used: by author, title and sequence
* Any printable character - incremental filter; the current filter is shown in the dialog title. Pasted text goes into the filter as well
* Backspace - erases the last letter of the filter if the filter is not empty
* Ctrl+U - clears the whole filter
* Delete - asks whether to remove the information about the selected book from the library (the file itself is not deleted). The book that is currently open in the reader cannot be removed
* Left mouse button - a click on a cell selects it; a click on a column header sorts by that column, as F4 does; a click on a scroll bar moves the selection
## Remove book question
* Tab, Shift+Tab, Arrow Up or Arrow Down - choose the other button. **Cancel** is chosen at first
* Enter or Space - press the chosen button
* Escape - cancel
* Left mouse button - a click on a button presses it; a click on the close button at the end of the title cancels

# Troubleshooting
* The book ends too early - the FB2 file is damaged at that place (its XML is broken). The reader shows the text up to there and does not say so
* Book does not open - the reader says 'it is a PDF document; termfb2 reads FB2 and EPUB books' (or a DjVu document, or a Kindle book). The file is not in a format the reader supports: it opens FB2 (plain, zipped or gzipped) and EPUB without DRM
* The reader shows only 'Terminal too small' - the terminal window is smaller than 27 columns by 17 lines, which the reader and the library dialog need. Make the window larger and the reader goes on where it was

# Files used and created by the application
The reader keeps all its files in one directory:

* normally, the directory ".rionnag/termfb2" in the user home directory;
* in portable mode (a termfb2.conf file next to the executable), the directory of the executable itself.

To keep everything in a directory of your choice, start the reader with `-config-dir DIR` or set the environment variable `TERMFB2_CONFIG_DIR`. The option wins if both are given, and either one wins over portable mode. The settings, the last opened book and the library are then read from and written to that directory.

On Windows the home directory is the one in `USERPROFILE`, whatever shell the reader is started from. Earlier versions used the `HOME` variable first, which shells like Git Bash set, so a shell with a different `HOME` had its own settings and library. If such a directory exists, the reader says so once when it closes; nothing is copied or merged automatically.

The files, with their paths in the default place:

* file **~/.rionnag/termfb2/last** - the name of the last opened book and the position in it
* sub-directory **~/.rionnag/termfb2/book.db/books/** - the library, one file per book. The directory is created only if the library is enabled (see the configuration file below)
* file **~/.rionnag/termfb2/old-home-notice** - on Windows only: it records that the note about the old `HOME` directory has been shown, so that it is shown once
* optional file **~/.rionnag/termfb2/termfb2.conf** - the configuration file. It does not exist by default (use termfb2.conf.example as an example). The application only reads it and never writes to it. Option names can be written in upper or lower case. At this moment there are 4 options:
  - **useDb** - use the library to keep information about all read books. It is enabled by default; disable it with `useDb=0`. For this option and for **justify**, `1`, `on` and `true` mean on, and any other value means off
  - **textColor** - the color of the text in the reader (the library dialog is not affected by this option). The default value is `default`, which means 'use the default text color of the terminal', so the reader looks right in a light and in a dark terminal. Everything around the text, and the library dialog, always use the default colors of the terminal. Available colors are: black, red, green, yellow, blue, magenta, cyan and white. You can make a color brighter by adding `bold` or `bright` before or after the color name, and you can add `underline`, and `reverse`, which swaps the text and the background colors. Separate the words with spaces, with `+` or with `|`. Examples of correct colors: `textColor=red`, `textColor=white bright`, `textColor=bold red`, `textColor=green+bright`
  - **backColor** - the color of the background in the reader. The default value is `default`: the default background color of the terminal. The two options are independent: if only one is set, the other color stays the terminal's. Please read the details in the **textColor** section. With `bold` or `bright` the background is the lighter variant of the color, on every system
  - **justify** - display justified or uneven lines. The default value is 0 - justification is disabled; `justify=1` enables it

[upstream]: https://github.com/VladimirMarkelov/termfb2

# Termfb2
It a simple FB2 and EPUB reader for terminals. The reader does not support all FB2 and EPUB features but it allows to quickly open and read any FB2 or EPUB file without running graphical DE - all you need is terminal(in Linux) or cmd(in Windows).
A demo of termfb in action (the application is in portable mode with changed text and background colors):

<img src="./images/termfb2_in_action.gif" alt="TermFB2 in action">


# Features and limitations
## Features
* Does not requires any external libraries or GUI to open FB2 or EPUB file
* The application detects if FB2 file is zipped and unpacks it automatically before reading. An EPUB file is recognised by its content, whatever its name is
* Remembers last opened file and position in it (it works always and does not depend on library)
* Optional (enabled by default) library - a book is added to the library automatically after opening the book. The library stores the following information about every book: author, title, sequence, genre, language, date added, date completed, the last saved position in the book (so you can read a few book in turns and continue every time from the line you stopped the last time), file path (in portable mode, if the book is somewhere in the directory or sub-directory where executable file is then the path is relative to that directory, so the whole directory can be moved; in any other case the path is absolute)
* The library has simple lookup: incremental filter. Just start typing inside the library and the book list is automatically filtered. You do not need to choose what column to use for filtering - the application looks for the entered text at the same time in columns author, title, sequence, and file path
* The reader does not have settings inside the application but there is a manually editable configuration file (please see termfb2.conf.example as an example). The application reads it at start but never writes anything to it. So you can edit it as you wish and all changes are kept. Configuration file syntax is very simple: lines that starts with # is a comment line, otherwise it must be in **key=value** format
* The reader is not portable by default and writes database and reads configuration from "user home directory"/.rionnag/termfb2. But you can convert it to portable version by creating a configuration file (it can be empty file) termfb2.conf in the same directory where the executable is before launching the reader
* Two ways of displaying the text: with and without justification. Examples of how both modes look like, please, see images here: ![text justification](https://github.com/VladimirMarkelov/fb2text)
* When the text is scrolled by page up/down then the last/first visible line is kept to make reading more comfortable
* In the library columns show short text but if you select any cell then in the statusbar you can see the full value of the column

## Limitations
* Only UTF8 FB2 books are supported
* No colors (besides text color and background color that can be changed by editing termfb.com). The reader understands FB2 tags like **strong** and **emphasis** but does not do anything in this version
* Footnotes are not supported yet. The reader stops reading FB2 file at the end of the first **body** section
* Of an EPUB book only the text is shown: no images, styles or tables as tables, and its table of contents is not used for navigation. EPUB books with DRM cannot be read
* Only FB2 and EPUB books are supported. A PDF, DjVu or Kindle (MOBI, AZW) file is recognised and the reader says what it is instead of opening it
* No search available in reading mode yet
* Dynamic console resizing is not fully supported: application windows use the new terminal size but if a book is already opened its text is not reformatted to use the new width. So the book must be reopened to fit it to the new terminal width
* The terminal must be at least 27 columns wide and 17 lines high. In a smaller terminal the reader shows a notice that says so instead of its windows, and goes on when the terminal is made large enough
* The reader does not use the `TERM` environment variable to learn what the terminal can do. It draws with the escape sequences that today's terminals have in common, whatever `TERM` names. It makes one effort: on Linux and macOS it does not start if `TERM` is `dumb` or not set. Beyond that terminal types are not supported and not checked, because different environments set and handle `TERM` differently; in a terminal that does not understand those sequences the screen may look wrong

# Application arguments
At this moment the reader does not have any command line arguments except file name. If you start the reader without arguments then it reads the last opened book information and opens that book. If you provide a file name then the application do the following: at first it checks if it is the same file that was opened the last - in this case it restores the position from the last info file, if it is not the last opened book then the application looks for the book in the library and tried to retrieve position information from the database. If both ways fail then the reader opens the book from the beginning.

# Hotkeys
## Global hotkeys
* CtrlQ + CtrlQ - close application
## Reader mode
* Arrow Down or J - scrolls line down
* Arrow Up or K - scrolls line up
* Page Up or U - scrolls page up
* Space or Page Down or D - scrolls page down
* Mouse wheel - scrolls three lines up or down
* Left mouse button - scrolls page down if the lower half of the text is clicked, page up if the upper half is
* F2 - opens the book library (if it is enabled)
## Library dialog
* Escape - closes the library
* Enter - opens the selected book
* F4 - sorts the book list by the selected column (multiple pressing the key changes the mode in a cycle: ascending, descending, off - column marker in column header shows the current mode). Every column sorts by its own value: Sequence by the name of the series, FilePath by the path to the file. If sort mode is off then the default sorting is used: by author, title and sequence
* Any printable character - incremental filter, the current filter is displayed in dialog title
* Backspace - erase the last filter letter if filter is not empty
* Ctrl+U - clear the whole filter
* Delete - after you confirm the action (choose a button with TAB key and press it with Enter or Space; by default **Cancel** button is selected, and Escape cancels as well) delete information about selected book from the library (the file is not deleted). The book that is currently open in the reader cannot be deleted

# Troubleshooting
* Book does not open - the reader shows only '--- THE END ---'. Check if the FB2 file is in UTF-8 encoding(I got that issue on files with 'windows-1252' encoding)
* Book does not open - the reader says 'it is a PDF document; termfb2 reads FB2 and EPUB books' (or a DjVu document, or a Kindle book). The file is not in a format the reader supports: it opens FB2 (plain, zipped or gzipped) and EPUB without DRM
* The reader shows only 'Terminal too small' - the terminal window is smaller than 27 columns by 17 lines, which the reader and the library dialog need. Make the window larger and the reader goes on where it was

# Files used and created by the application
Note: if application is in portable mode then all files are created inside the directory where the executable is. Otherwise all directories and files are created in a user home directory.

To keep everything in a directory of your choice, start the reader with `-config-dir DIR` or set the environment variable `TERMFB2_CONFIG_DIR`. The option wins if both are given, and either one wins over portable mode. The settings, the last opened book and the library are then read from and written to that directory.

On Windows the home directory is the one in `USERPROFILE`, whatever shell the reader is started from. Earlier versions used the `HOME` variable first, which shells like Git Bash set, so a shell with a different `HOME` had its own settings and library. If such a directory exists, the reader says so once when it closes; nothing is copied or merged automatically.

* sub-directory ".rionnag" - the application keeps everything inside it
* file **.rionnag/last** - name of the last opened book and position in it
* sub-directory **.rionnag/book.db/books/** - a book database, one book - one file. The directory is created only if a database is enabled (see information about configuration file below)
* optional file that does not exist by default (use termfb2.conf.example as an example file) **.rionnag/termfb2.conf** - configuration file. The application only reads it and never writes to it. At this moment there are 4 options available:
- **useDb** - use database to keep information about all read books. It is enabled by default(useDb=1), disable it by setting useDb to 0
- **textColor** - a color of text in the reader (library dialog is not affected by this option). Default value is 'default' that means 'use the default text color of the terminal', so the reader looks right in a light and in a dark terminal. Everything around the text, and the library dialog, always use the default colors of the terminal. Available colors are: black, yellow, red, green, blue, magenta, cyan, and white. And you can intensify color by adding 'bold' or 'bright' to color (before or after color name). Examples of correct colors: "textColor=red", "textColor=while bright", "textColor="bold red", "textColor=green+bright"
- **backColor** - a color of background in the reader. Default value is 'default': the default background color of the terminal. The two options are independent: if only one is set, the other color stays the terminal's. Please read details in **textColor** section. With 'bold' or 'bright' the background is the lighter variant of the color, on every system
- **justify** - display justified or uneven lines. Default value is 0 - justification is disabled

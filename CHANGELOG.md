# Changelog

The newest version first; the lines of a version in the order the changes were made. Each line starts with a mark: `[+]` something new, `[*]` something changed or fixed, `[-]` something removed.

## Unreleased

- [*] Settings screen: where the settings file now says another value, the explanation says so before the setting's help, so that a narrow terminal shows it too, and a row too narrow for `the file now says red` says `file: red`
- [*] Settings screen: a line taken out of the settings file since the reader started is told as a changed line is (`the file now says default`); before, the row showed the value this reader runs with and no note, as though it were the default
- [*] Settings screen: a control character in a value the settings file now says is shown as a space in the row's note; before, it reached the terminal
- [*] Settings screen: while a number is typed the bottom line has no `(P)review` label, since `p` and a click on it do nothing then; before, the label was drawn and did nothing
- [+] Settings screen: an open list with more rows than the screen shows has a scroll bar inside its right frame; before, nothing marked the values hidden below a long written value
- [*] Settings screen: taking another value from the open list of a setting written in a form the screen cannot change says so and leaves the list open where it was; before, it closed the list. A click on the selected `readerTopLine` row in its pattern form says why nothing changes, as Enter does; before, it did nothing
- [*] Settings screen: the `...` that ends a cut explanation stands after a whole word, and in place of a full stop that ends the row; before, it could fall inside a word, or follow a full stop as four dots
- [*] `termreader -h` lists the reader's mouse with `readerMouse=select` as well, after the reader's keys; before, only the reader's help showed it
- [*] A book that reads but has nothing to show, such as a cut FB2 book with a section begun and no text, is refused before the terminal is set up, as a file that is no book is; before, it was refused only after the terminal was set up
- [*] Settings screen: the explanations of `useDb`, `readerBoxes`, `readerStyles` and `readerEndMark` no longer speak to someone editing the file; how to write the values in the file is in the settings file's own text, after the first paragraph
- [*] Of the lines of the settings file that are not used as written, the first 50 are listed after the reader closes, and one more line counts the rest; a line that is no option is quoted to its first 60 characters. Before, every one was listed, and a line was quoted whole
- [*] A save from the settings screen refuses a settings file larger than 16 MiB and says so, leaving the file as it is; before, it read the whole file into memory twice over. The settings screen reads a file of any size line by line, as the start does
- [*] On Windows, the read of the settings file at start and the settings screen's are tried again for up to 2 seconds while another program holds the file, as a save's read is; before, the start reported that it could not read the settings
- [*] `-paths` says of a termreader.conf that is a directory, or a link to one, that it cannot be read as the settings; before, it said "exists". A termreader.conf that is a loop of links is called "a loop of links, which leads to no file" by `-paths` and `-write-config`; before, `-write-config` said it was there already
- [*] Settings screen: a value this reader took from the settings file still says it comes from the file when the file cannot be read any more; before, it showed as the default
- [*] In `readerStyles`, a kind with no look before the next one, as in `italic: bold:yellow`, is reported as "the look of italic is missing"; before, the message called `bold:yellow` a look it did not know
- [*] Help: in a terminal too narrow for `Ctrl+Q Ctrl+Q` on one row, its second stroke goes on in the row below indented; before, the two rows began with `Ctrl+Q` alike and read as the same key listed twice
- [*] Reader: at the end of a damaged book whose notice and `readerEndSpace` together take more rows than the screen has, the space is cut so that the book's last line stays in the top row; before, in the smallest terminal at 50%, End showed the notice and the marker with no line of the book
- [*] Reader: a damaged book held at its end with its place further on, whose notice gets longer once the terminal says how it counts emoji, keeps that place; before, the reader stayed a line short of the end and the next save wrote that line instead
- [*] Reader: a damaged book whose notice alone takes more rows than the screen has stops at its end with the last line in the top row, and opens there again; before, End and Page Down went past the last line, the title counted past the total, and the book reopened at its beginning
- [*] A zero-width space or a byte order mark in a title, a list or another line the program draws is left out, as a soft hyphen is, so that a terminal that gives it a column cannot push the rest of the row into the frame
- [*] Settings screen: the explanation of `readerEndMark` says that a text of your own is set in the settings file or with `-o`, where it said the screen switches between on and off, which read oddly on that screen
- [*] A book opened from the library, or from the command line, is the last book at once, at the place it opens at; before, until the first save, the last book was still the one read before, so a program that ended without closing reopened that one
- [*] Reader: the items of a list in an EPUB stand directly under each other, a nested list's too, where `readerParagraphSpace` put a row of space between every two; the rows before and after the list, between two lists and between two paragraphs of one item stay
- [*] Settings screen: the explanation of `readerParagraphSpace` says that no space is added between the items of a list
- [+] `termreader -styles BOOK` prints what a book asks its text to look like: the looks its stylesheets give (an FB2 book's come from its tags), where each comes from, what was passed over and why, and which lines use each look
- [+] Setting `readerBookStyles`: `on` (the default), `off`, or a list of the parts of a book's own styles to take, `boxes` and `looks`; `readerBoxes` is another name for its boxes part
- [+] Reader: with the looks part of `readerBookStyles` on, the stretches of an EPUB book's text take the looks its stylesheets and style attributes ask for: italic or upright, bold or not, underline, line-through, fixed-width, and small capitals and changed letters drawn letter for letter (`ß` stays `ß`); a book without a stylesheet, and every FB2 book, looks as before
- [+] `readerStyles` has a kind `smallcaps`, for small capitals a book's styles ask for, plain by default
- [+] `termreader -show-passed-over BOOK`: when an EPUB book opens, the first one and those opened from the library, the reader's bottom line says until the next key what of its stylesheets was passed over and why (the first part, and how many there are), also with `readerBookStyles` off; it is for that start only and no setting

## 0.12.0 (2026-12-04)

- [*] The table of contents, the settings screen and the help keep one empty column inside their frame at each side, as the text of the reader does by default; theirs stays one whatever `readerMargin` says. The settings screen's title line is `Settings` alone, without the count of its rows
- [*] The settings screen takes the whole screen; before, it covered the lower half and the reader showed above it
- [+] Settings screen: `p`, or a click on `(P)review your changes` in its bottom line (`(P)review` in a narrow terminal), shows the reader with the changes so far; any key or click comes back to the setting you were on and does nothing else, but for Ctrl+Q, which also counts as the first of the two that quit from any view. The preview only shows: nothing is saved, kept or dropped by it
- [*] The settings screen lists its settings in groups, each under a heading the selection passes over: Library; Colours and styles; Page; Mouse; Search. The help shows the keys of its view under a heading of the view's name, and the keys that work everywhere under one of their own
- [+] Settings screen: Page Up and Page Down move the selection by a page, Home and End to the first and the last setting
- [*] Settings screen: in a terminal of 104 columns or more the explanation of the selected setting stands beside the list, the same text as under it; narrower, it stays under the list. In both places an explanation that does not fit its rows ends in `...`; before, the explanation under the list was cut without a mark
- [+] Settings screen: Enter on a setting with a fixed list of values (on and off, a choice, a colour, a value of `readerTopLine`, a number with ten values or fewer such as `readerMargin`) opens the list over the screen, the current value selected; Up and Down move, Enter or a click takes a value, Escape or a click outside closes it unchanged. The colours open as a grid of their names, each on its own colour, where all four arrows move. A value written in the file in another form is shown as its first row and changed only in the file. With the list closed, Left and Right still step the value and digits still type a number. Before, Enter gave every setting its next value, as Right does; it still does so on a number with more than ten values
- [*] Settings screen: a click on a setting selects it and changes nothing; before, a click on the setting already selected stepped its value. A click on the selected setting now opens its list, and the second click of a double click takes nothing from it; on a number with more than ten values it does nothing, and the keyboard changes that number

## 0.11.0 (2026-12-03)

- [*] Reader: a click turns the page only near the top or the bottom of the window, in a band a tenth of its height each (the title line and the frame's bottom row included, one page or two); a click between them does nothing and leaves the screen as it was, notices included. A click that only brings the window forward, in a console window such as PowerShell or `cmd.exe` where the whole window is text, no longer moves the text. Before, a click in the upper half turned back and one in the lower half on, and with two pages a click on the left page back and on the right page on
- [+] Reader: `readerClickArea` sets the height of each band in percent of the window, 0 to 50, default 10; 0 - a click never turns the page, 50 - every row does, as the halves of 0.10.0. It is on the settings screen and takes `-o`, and has no effect with `readerMouse = select`
- [*] Reader: the line below the last line of a book reads `--- END OF FILE ---`; before, `--- THE END ---`
- [+] Reader: `readerEndMark` turns that line off (`off`) or sets its text (any other value, in double quotes to show the word `on` or `off` or spaces at its ends); where the book scrolls to, the counters and the percent are the same with any value. It is on the settings screen and takes `-o`
- [*] Reader: no key scrolls past the end of a book any more: the line keys, the page keys, half a page, the wheel and a click stop where End goes, and so do a search, the table of contents, a place saved further on and a terminal made taller; a book that fits the window with its end line does not scroll at all. The counter of screens in the line at the top reaches its last screen there. Before, every key but End scrolled on until the last line of the book was alone at the top
- [+] Reader: `readerEndSpace` sets how much of a page's rows stays empty below the line of `readerEndMark` when the book is at its end, in percent, 0 to 50, default 10 (2 rows in a terminal of 24); 0 puts the line in the last row. It is on the settings screen and takes `-o`

## 0.10.0 (2026-12-03)

- [*] Library: Remove removes the book its question named. In 0.9.0 and before, when the rows of a list sorted by Done moved while the question was open (a save of the open book that fell due then), Remove deleted the library's record of whichever book was in that row by then, which could be the open book or another; now it removes the named book, or nothing when that book is no longer in the list, and the line under the table says so
- [*] The project is no longer a fork of termfb2 on GitHub but a repository of its own, still based on termfb2 and crediting its author, Vladimir Markelov, in the README and the licence; nothing in the program changes
- [+] `-version` (or `--version`) prints which version of termreader this is and ends, without a terminal and without reading the settings file; the help (F1) shows the same line last. A build from a clone adds its commit and date, and `modified` for a changed tree
- [*] Library: a click on the line at the right edge of the table, after the last column shown, selects that column; before, it selected the next column, which no cell showed, and moved the table to it
- [*] Library: the selected column stays on the screen in full when the scroll bar at the right appears after a resize or a change of the filter; before, it could lose its last cell until the selection moved
- [*] Library: the selection stays on its book when the rows move under it: after a book fails to open or cannot be removed (a list sorted by Done can move when the look at the book files ends late), and when a save of the open book moves the rows while the library is shown, the line under the table then showing that book; before, the selection stayed on the row and so landed on another book, which Delete then asked about
- [*] Library: two records under the very same file name, which a reader running beside `-add` can leave, are merged into one when the library opens, as records under two spellings of one name already were; before, both stayed and the book had two rows
- [*] The line at the top of the reader shows the title alone for a book without an author; before, the default line put a stray ` - ` in front of it. The same holds wherever `author` directly precedes `title` in `readerTopLine`
- [*] A `readerTopLine` that is refused says what to do: a word of a plain list that is no name (`title - author`) is told that text between the values needs the pattern form, as in `%{title} - %{author}`, and `%{ title }` is told that the spaces in the braces are the fault
- [+] Reader: an empty row between two paragraphs (`readerParagraphSpace`, 0 to 2, default 1) and an empty column between the frame and the text on each side of every page, and between a box's side and its text (`readerMargin`, 0 to 4, default 1); both are in the settings screen. No row is added next to a title, an epigraph, a subtitle, a poem, an empty line of the book or the start of a section, between the lines of a poem or of a paragraph split by a line break, between a quotation and its author, nor where a box begins or ends. A row of space holds no place, is not copied and is never found by a search, so a place saved with one value opens at the same text with another. This changes how every book looks: for the look of 0.9.0 set both to 0, in the settings file (`readerParagraphSpace = 0`, `readerMargin = 0`) or on the settings screen
- [*] Reader: a search for nothing but characters that cannot be seen (a pasted soft hyphen or zero-width space) searches again for the last text, as an empty line does; before, it replaced the last search and said `not found:` with nothing after it
- [*] Reader: while the line of a search is open, a click on the text and the mouse wheel no longer move the book
- [*] Reader: a notice in the bottom line (of a search, of the copy key, of a guessed place) stays up through Ctrl+L, which draws the same screen again, and through Shift or Ctrl pressed alone, which some terminals report as keys
- [+] Reader: the empty line that `?` opens for a backward search reads "the help is F1 - search backward", and only "the help is F1" where the whole does not fit, for whoever presses `?` for the help as in earlier versions
- [*] Reader: a search finds an accented letter however it is written, as one character or as a letter and a combining mark, whichever way it is typed; before, each form found only itself. With `readerSearch = regexp` the pattern is still used as written
- [*] A `termreader.conf` that is a symbolic link to a file that is not there is called "a link to …, which does not exist" by both `-paths` and `-write-config`; before, `-paths` said it does not exist and `-write-config` that it is there already. `-write-config` still leaves it as it is and ends with exit code 1, and a save from the settings screen says the same instead of "no such file or directory". Through a link to another link, the name that is not there is the one named
- [*] A line of more than 64 KiB in the settings file is reported with its number ("the line is longer than 64 KiB and is not read") and the reading goes on after it; before, the reading stopped there, the options after it were not read, and a save from the settings screen was refused. A comment that long is a comment, and a save keeps such a line as it is
- [*] A save from the settings screen removes the `.termreader.conf.NUMBER.tmp` that an earlier save left beside the file when it was killed before it finished, once that file is more than 10 minutes old; a younger one may be another running reader's in the middle of its save, and is left
- [*] Windows: a save from the settings screen tries the read of the settings file again for up to two seconds when Windows refuses it while another process replaces the file, as it already did for the move of the new file into place
- [*] EPUB: the title, author, language, genre and series of a book leave out soft hyphens, zero-width spaces and control characters, as those of an FB2 book do
- [*] EPUB: a reference with a query (`style.css?v=2`) finds its file, for a document of the book, a stylesheet, a link, a picture and an entry of the table of contents alike; before, such a link led nowhere and such a stylesheet drew no box
- [*] EPUB: a book whose table of contents cannot be used, made of its headings instead, no longer gets the heading of its own contents page ("Contents") as an entry
- [*] EPUB: a table cell whose text begins with a paragraph or another block, after a cell with text, starts its line with `| `, so that it reads as the next cell and not as more of the one before. This changes the text of those lines: a place saved in such a line by an earlier version opens on the same line, but where the line runs over several rows it can open one row before the saved one, once and without a notice
- [*] EPUB: the stylesheets of a book are read up to 16 MiB together; a book that links more makes no box from the stylesheets past that, and opens as before otherwise
- [+] Reader: italic, bold, bold italic, underlined, struck and fixed-width text each have a look of their own (`readerStyles`, on by default and in the settings screen; `readerStyles = off` gives the plain text of before). Its expressive form says how each kind looks, as `readerStyles = italic:underline+cyan, fixed:plain`. The place, the search and the copy key see the same text either way, and a match of the search is in reverse video over a style
- [*] Settings screen: the help of `textColor` names only the colors the screen offers; that the settings file also takes bold, bright, underline and reverse is said in a paragraph of its own there
- [*] Settings screen: where another running reader has saved the settings file since this one started, a setting still shows the value this reader runs with, and says what the file now says (`the file now says red`) in place of `from the file`; before, it said `from the file` for a value the file no longer had
- [*] Settings screen: the notice of a save that went wrong says the changes are kept for this run only where they are, and that the file is not changed only where it is not
- [*] Settings screen: a path too long for a row of the screen's notice is cut to the room after the words before it, so the notice of a file that cannot be saved takes a row less
- [*] The help, the settings screen and its question wrap text by the cells of the terminal, so a row of two-cell characters is no longer wider than the screen
- [*] A soft hyphen typed or pasted into the line of a search or the filter of the library, or in any other text the program draws, is drawn as nothing; before, a terminal that gives it a column (tmux does) showed the frame one cell off. The search still gets it as typed, and the filter of the library leaves it out, pasted or typed as a key, as the text of a book does; before, one typed as a key went into the filter, which then found no title with the word it was typed in
- [*] Help: a version too long for a row, as a build from a clone has, is broken after a hyphen in it, not in the middle of a number
- [*] Library: opening it with F2 saves the place in the open book for the next start as well, and that save counts as the save while reading; before, only the library's row was saved then, and the save while reading wrote the same place again 30 seconds after the last move, with the library open. A save at F2 that fails is still tried again then
- [*] An FB2 book with thousands of emphasis tags nested in one another and thousands of paragraphs inside them is read in a time that grows with its length; before, every paragraph cost the depth of the emphasis around it, and such a book took seconds to open
- [*] `-add` of a directory counts and names a zip archive whose `.fb2` file is packed in a way termreader cannot unpack with the books that could not be read, as it does when that archive is named; before, such an archive was passed over in silence as no book

## 0.9.0 (2026-12-02)

- [+] Settings screen: s in the reader lists the plain settings with their values and where each comes from, shows a change at once in the reader behind it, and on leaving asks whether to save the changes to the settings file, keep them for this run only, or drop them
- [*] Saving from the settings screen changes only the lines of the options you changed; everything else in the file is kept byte for byte, and a file that cannot be written is said with its path, the changes kept for the run
- [+] An author's note in an EPUB book, and any block the book's stylesheet draws a border around, is shown in a box of single lines, on one page or two and across the end of a screen; c copies its text without the frame, and readerBoxes=0 switches boxes off

## 0.8.1 (2026-12-02)

- [*] The program is called termreader, not termfb2: the command, the Go module `github.com/harleypig/termreader`, the settings file termreader.conf, the directories `termreader` in the system's directories for settings and for data, and the environment variable `TERMREADER_CONFIG_DIR`. The files of termfb2 are still found where there is nothing under the new name, and nothing is moved, copied or deleted: `TERMFB2_CONFIG_DIR` when `TERMREADER_CONFIG_DIR` is not set, a termfb2.conf beside the executable for portable mode, termfb2.conf in the directory of the settings, and the directories `termfb2` in the system's directories; `.rionnag/termfb2` in the home directory is used as before
- [*] Library: a scroll bar is shown only while there is something to scroll - the one at the right while some books have no row, the one at the bottom while some columns are not on the screen in full - and the table takes the row or the column of a bar that is not shown
- [*] The place in a book is saved as a paragraph and a position in it, so it means the same text at every width: a book opened in a terminal of another width opens at the text it was left at, where before the line was found by proportion and moved a little. The last opened book and the library records of earlier versions are still read, by proportion, and get the new form the next time they are saved
- [*] The open book is formatted again when the terminal changes its width, and the text that was at the top of the reader stays there; before, the text kept the old width until the book was opened again. A reader started in a terminal below the minimum size gets the width of the terminal once it is made large enough
- [+] Reader: `c` copies the text on the screen to the terminal's clipboard (OSC 52), without the frame and with each paragraph on one line; the bottom line says it was sent
- [+] Setting `readerMouse = select` (or `-o readerMouse=select`): the reader leaves the mouse to the terminal, so a plain drag selects text; a click no longer turns the page and the wheel scrolls where the terminal sends arrow keys for it. The default `page` keeps today's mouse
- [*] The reader's help lists `c`, and with `readerMouse = select` a plain drag in place of the click and Shift+drag
- [*] The library marks a column sorted in ascending order with ▲ and in descending order with ▼
- [*] A long path in the line under the library keeps the name of its file: directories are left out from the front
- [*] A column selected in the library is shown in full where the screen has room for it; before, it could lose its last cell
- [*] A library record whose file name Windows rejects is marked as not found
- [*] A library record that cannot be moved to its new name is still reported, but the exit code is 0 when nothing else failed, also for a book with two such records
- [*] A book over the size limit says it is too large to be read whole, not that it is damaged
- [*] The library filter ignores letter case fully: ß matches SS
- [*] An FB2 book drops soft hyphens, zero-width spaces and control characters, as an EPUB book does
- [*] A very long paragraph in an FB2 book no longer takes seconds to read
- [*] Ctrl+D and Ctrl+U move half a page in the reader, as d and u do; in the library Ctrl+U still clears the filter
- [+] Reader: two pages side by side, like an open book, when the text is at least 160 columns wide. The text runs down the left page and on at the top of the right one. A page key moves by both pages, a click on the left page turns back and on the right page turns on, `c` copies both pages, and the place in the book is the same with one page and with two
- [+] Setting `readerPages = auto | one | two` (or `-o readerPages=…`). `auto`, the default, shows two pages from 160 columns of text; `one` always shows one page; `two` shows two wherever both fit
- [*] In a terminal too small to show the book, the reader no longer counts the hidden text as read: the title no longer reaches 100% because of it, and closing there no longer marks the book as read to its end or completed
- [+] Setting `readerMaxWidth = <columns>` (or `-o readerMaxWidth=…`) caps the width of a page in the reader: a page that would be wider is set in the middle of the window, and two pages are set there together with the gap between them as before; a click in a margin is a click on the page next to it. `0` or no value means no limit (the default); a value below 20, or one that is not a number, is reported and changes nothing. With two pages in an odd width, a click in the one spare column right of the right page now turns the page on; before, it did nothing
- [+] The library shows the language of each book in a Lang column after Genre, as the book gives it (en, de-DE; for an EPUB book its first language); a longer value is whole in the line under the table, a book without one shows an empty cell, the column sorts, and the filter does not look in it
- [+] `termreader -add FILE|DIR...` adds books, and every book below a directory, to the library without opening them. A book already in the library under its file name is left as it is and not read, a file below a directory that is no book is passed over, and one line at the end says how many books were added, were in the library already and could not be read
- [+] Setting `readerTopLine = <what>` (or `-o readerTopLine=…`) chooses what the line at the top of the reader shows: a plain list of `percent`, `lines`, `pages`, `author` and `title` in any order, separated by spaces or commas (`readerTopLine = pages title`), or a pattern written like vim's status line (`%{title}` is a value, `%%` a percent sign, and `%(` … `%)` a group that is left out when its values are empty). Without the setting the line is as before. A name it does not know, or a `%{` or `%(` that is not closed, is reported with the character it is at and changes nothing
- [+] `termreader -write-config` writes the settings file where the reader reads it, with every option explained and switched off, prints its path, and never changes a settings file that is there
- [+] `termreader -paths` shows where the settings file, the library and the last opened book are, whether each exists, and whether the reader is portable
- [+] Reader: a page counter for the top line, `pages`: the screen you are on out of all screens at this size, where a screen is one press of a page key; it reaches its last screen when the percent reaches 100
- [+] Reader: search in the text of the book. `/` searches forward and `?` backward, typed in the bottom line (Backspace and Ctrl+U edit it, Enter searches, Escape leaves); `n` goes to the next match and `N` to the one before. The row of the match becomes the top row, and Enter on an empty line searches again for the last text
- [+] Searching ignores letter case fully (`strasse` finds `Straße`), finds a phrase the screen breaks over two rows, shows the matches on the screen in reverse video until Escape, and says in the bottom line when it went round the end of the book or found nothing; a soft hyphen or zero-width space in a pasted word does not stop a match
- [+] Setting `readerSearch = text | regexp` (or `-o readerSearch=…`): `regexp` searches with a regular expression (Go's RE2, letter case ignored a character at a time); `text`, the default, searches for the text as typed. A pattern that is not a regular expression is reported in the bottom line and nothing moves
- [*] `?` no longer opens the help in the reader, as it searches backward now; F1 and h still open it
- [*] A book whose file was made again with more text (a web serial with a new chapter) opens where it was left, not in the new chapter; also when a paragraph was added or removed before that place
- [*] The library no longer shows 100% for a book whose file has changed since it was read to its end; it shows how far its place is, and does not sort it as finished, until it is opened again
- [*] A place saved by v0.8.0 or earlier in a book whose file has changed opens at the same line, not by proportion, and the bottom line says the place is a guess
- [+] Reader: t shows the book's table of contents over the reader, entries indented by depth and the current one selected; Up/Down, Page Up/Down, Home/End and the wheel move, Enter or a click goes to the entry, Escape or t closes it, and a book without a table says so in the bottom line
- [+] The chapter you are in can be shown in the line at the top of the reader: the name chapter in readerTopLine. It is empty for a book without a table, and not in the default line.
- [*] The reader's help shows `n` and `N` on one line, so that all of it fits a terminal of 24 rows
- [*] The bottom line's word that the place a book opened at is a guess is no longer lost to a key, paste or click while the terminal is too small to show it: it is there when the terminal is made large enough, until the first key after that

## 0.8.0 (2026-12-02)

- [*] The program builds with a current Go release as a Go module; `go install` works from this fork
- [*] FB2: a book in another encoding than UTF-8 is read in the encoding its first line declares, and the text of every body is read, so the notes follow the book; before, only UTF-8 and only the first body were read
- [*] The last opened book and its place are restored when the reader is started without a book; before, a place was kept only in the library
- [*] Library: a book's new progress, a new book and a removed book show in the list at once, not after a restart
- [*] Library: Backspace works in every terminal, a space can be typed into the filter, Ctrl+U clears the filter, the filter matches the genre, and every column sorts by its own value
- [*] A missing, unreadable or broken book is reported before the terminal is used; the reader no longer crashes on it
- [*] A saved place is scaled to the width of the terminal also for a book from the library, not only for the last opened book
- [*] When the library or the last opened book cannot be saved, the reader says so when it closes; a damaged library record is skipped with a warning instead of stopping the reader
- [*] A book has one name in the library whatever path it was opened by; in portable mode a book below the program's directory is stored by a relative path
- [*] Library: the book that is open in the reader cannot be removed; before, its removal was undone when the reader closed
- [+] `-config-dir DIR` and the environment variable `TERMFB2_CONFIG_DIR` keep the settings, the last opened book and the library in a directory of your choice
- [*] Windows: the home directory is the one in `USERPROFILE` in every shell; settings and a library below another `HOME` are named once when the reader closes
- [+] FB2 books packed with gzip are read
- [*] Started without a terminal, the reader says so and ends with exit code 1 instead of crashing
- [*] FB2: the text around a footnote link or another tag inside a paragraph stays in its paragraph
- [*] Library: the line under the table follows the selection, also after a filter, a sort or a removal; the sort mark is kept; Escape in the question about removing a book cancels it
- [*] A book is in the library from the moment it is opened; the reader and the library show the same percent, and a finished book reaches 100% and is marked Completed
- [+] Reader: the mouse wheel scrolls three lines
- [*] A terminal smaller than 27x17 shows a notice instead of cut windows; the reader goes on when the terminal is made larger
- [*] The colors are the terminal's own unless textColor or backColor set them
- [+] EPUB books are read (the text only, and not with DRM); a PDF, DjVu or Kindle file is named as what it is instead of being opened
- [*] Library: the question about removing a book is laid out for the size of the terminal when it is shown, and follows a resize
- [*] Text like `{{name}}` or `<c:red>` in a book, a title, a path or the filter is shown as it is
- [*] Library: a list that was scrolled down and then got shorter still shows its rows
- [*] Windows console: no crash at exit in a very small console; an error fits the line under the library
- [*] FB2: no stray spaces around a paragraph, no empty lines from tags without text, and nothing from the description in the text of the book
- [*] FB2: a book is described by its first author and its first genre, and by its own series, not the publisher's
- [*] Library: if the chosen book cannot be read and the open one could not be saved either, both are told
- [*] The terminal UI is drawn with Bubble Tea; CLUI and termbox-go are not used any more
- [*] Japanese, fullwidth and emoji characters and combining marks are shown whole and in their place
- [*] Windows: the window follows the console also when it is resized several times at once
- [*] The window commands of CLUI (Ctrl+W, Ctrl+S, Ctrl+P and a second key) are gone
- [*] A TERM that is not known does not stop the reader any more; only 'dumb' and no TERM do
- [*] 'bold' or 'bright' in backColor gives the lighter color on every system, not only on Windows
- [*] Library: pasted text goes into the filter and cannot open a book
- [*] Library: a button of the question about removing a book is pressed only by a click on the button itself
- [*] FB2: a book with HTML entities such as `&nbsp;` or `&mdash;` is read to its end; a book of more than 256 MiB, unpacked, is read only up to that size
- [*] More than one book on the command line is a usage error (exit code 2); before, all but the first were ignored. An option must come before the book
- [*] Library: the times are saved in UTC and sorted by time; text columns are sorted without regard to letter case, and by the letters of each alphabet rather than by their bytes
- [*] Library: Added and Completed show a short local date and time (2026-11-30 18:14) that fits the column
- [*] Linux and macOS: closing the terminal window saves the place in the book
- [*] Library: a character typed with AltGr goes into the filter also on a terminal that reports keys in Win32 input mode; before, it closed the library there
- [*] Library: F2 saves the place of the open book first, so its row shows where it is read (Done, and Completed at the end); a long reason in the line under the table is shortened so that the file name stays whole
- [+] The number of a book in its series is read from FB2 and EPUB and kept in the library (shown as "Foundation #2" in the line under the table); the Sequence column sorts by name and then by number (2 before 10), and the filter matches that text. A book already in the library gets its number the next time it is opened
- [*] Unknown options, values an option does not take and lines that are not options in termfb2.conf are told about on standard error, with the file and the line, after the reader closes; the reader still starts
- [*] A comment line in termfb2.conf may be indented with spaces or tabs
- [+] `-o NAME=VALUE` sets an option of termfb2.conf for one start, over what the file says; it can be given more than once. A bad one is a usage error (exit code 2)
- [*] Library: records that older versions saved under another spelling of a book's path are renamed to the current form when the library opens, and two records of one book are merged into one (furthest place, earliest Added, any Completed, the series number of either); a saved place no longer turns negative for a book of more than 2^61 lines
- [*] A new installation keeps termfb2.conf in the system's directory for settings (`~/.config/termfb2`, `%AppData%\termfb2`) and the last opened book and the library in its directory for data (`~/.local/share/termfb2`, `%LocalAppData%\termfb2`; `~/Library/Application Support/termfb2` on macOS for both); an installation that has `~/.rionnag/termfb2` keeps using it for all
- [*] A termfb2.conf that starts with a byte order mark is read whole; before, its first option was not
- [*] An option in termfb2.conf with a value it does not take keeps what it was (its default, or an earlier line); before, an on/off option was read as off and a color became the terminal's own
- [*] The text of a book is never wider than the window: widths are counted in terminal cells, so Russian, Chinese and combining marks are placed right; a paragraph always starts with its indent and is stretched only when justification is on; an empty line is empty; a book that starts with a section has no empty first line
- [*] The place in the book is saved while reading, at most 30 seconds after a move, so that it is kept when the program is killed or the power goes
- [*] A damaged book, or one larger than 256 MiB, says so in a line marked `***` where its text ends, and again after the reader closes; the exit code stays 0
- [*] Library: the Sequence column is wide enough for the series and its number ("Foundation #2"); a long name is cut before the number. A book whose file is gone is marked with "!" before its row number and stays in the list; the line under the table says "[file not found]"
- [+] F1 shows the keys of the view, and the bottom line of the frame names it ("F1 help  q quit"); in the reader ? and h as well; `termfb2 -h` lists all the keys
- [+] Reader: q quits; f, b, Ctrl+F and Ctrl+B move a page; g goes to the first line and G to the last page; Ctrl+L draws the screen again
- [*] Reader: d and u move half a page, as in less and vi (they moved a page); End shows the last page, not the last line alone at the top
- [*] A book is at its end when its last line is on the screen: the title and the library show 100%, and the book is completed when its place is saved; a book that fits the window is completed once a key has moved or tried to move in it
- [+] Library: Ctrl+Home and Ctrl+End go to the first and the last row; the wheel moves the selection; F2 closes the library; Left and Right choose the answer of the remove question
- [*] The usage line names `-o`
- [*] The question about removing a book shows a title of Chinese or other wide characters whole; with `RUNEWIDTH_EASTASIAN=1` the text of a book is laid out as wide as the screen counts it, not cut at the frame
- [*] Library: a book that fits the window shows 100% in "Done" as soon as it is open, as the title does; it is still completed only once a key has moved or tried to move in it

## 0.7 (2022-09-08)

- [*] Fix compatibility with the latest CLUI library
- [*] Allow lower windows size (40x20 terminal window works fine)

## 0.6 (2017-07-15)

- [+] First working version

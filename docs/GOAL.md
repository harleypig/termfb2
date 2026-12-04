# Where termreader is going

This document holds the long-term goal of termreader: what is decided, what is proposed, and what is still open. It is a working document. The owner marks it up, and it changes as decisions are made. Nothing in it is a promise of a date. The three kinds of statement are kept apart: **Decided** sections hold what the owner has decided, **Proposed** sections hold what we suggest and he has not yet accepted, and **Open questions** hold what is still to be studied. A claim about another standard or tool names its source and the date it was read (see *Sources* at the end); a claim that could not be checked says so where it stands.

The goal and everything below were laid out on 2026-12-03.

# The goal

**Don't replace calibre, replace your use of it.**

calibre is a large program for keeping a library of e-books. termreader does not try to become it. It takes over the things one person actually uses such a program for, piece by piece and not all at once, in the hope that others like it enough to use it too. The reader was the basics; it is done enough to read books every day.

# Decided

These are the owner's decisions.

* **The reader keeps working.** First and foremost, termreader must go on opening and reading books as it does today. No step below may break that.
* **Clean room.** To build a feature that another program has, we look at what the feature does, by using the program and reading its documentation, and write it our own way. We do not read its source code.
* **Configurable, and ready out of the box.** Nearly everything can be set, yet someone who just wants to read books needs to set nothing.
* **A simple settings screen.** The settings screen stays simple, with the settings grouped in areas, and an advanced part that just lists the settings fields. No time is spent making the advanced part pretty. Which areas there are is a proposal (see *Settings screen areas* below).
* **Plugins.** Everything goes through the plugin framework except the handling of the configuration. This boundary probably needs refining (see *Open questions*). A plugin can define its own options. A plugin can take the place of one of the plugins that come with termreader: someone who thinks their way of reading EPUB books is better can replace ours.
* **Scope.** What the goal covers, because these are the things the owner uses the other program for:
  * keeping the library of books;
  * fetching a book's metadata (its title, authors, series, cover and so on) from sources on the network;
  * serving books over the network, so that a reading app on another device can get them;
  * converting a downloaded book that is not an EPUB into one.

  What is not in scope is listed under *Out of scope*.
* **The terminal app is one front end.** Decided on 2026-12-03. The terminal reader is core to the project, but it is only a presentation layer, and the project is built to be as modular as possible.
  * **It can be replaced.** A user may replace it; someone who wants to write their own terminal reader is welcome to. The same seam serves a graphical front end and a web front end later.
  * **What a front end receives.** A front end receives the book's structured text, its stylesheet and configuration. It knows nothing of files or formats. The part below it knows nothing of terminals.
  * **Layout is the front end's**, guided by the stylesheet. In the owner's words: "the creator of the stylesheet is defining how they want it to appear. The code should try to honor the stylesheet, but we make no guaruntees, especially where we don't control the code."
  * **Reading state belongs below the front end**: the place in a book, whether it is completed, and the dates. So reading can stop in one front end and go on in another.
* **How decisions are made.** We lay out what we think; the owner comments or picks another route. A proposal below becomes a decision only when he says so.

# Proposed

None of this is accepted yet. Each item is a suggestion for the owner to take, change or turn down.

## Order of the work

1. **A real library** (see *The library* below).
2. **The plugin framework**, lifted from the seams that exist by then: reading a format, the library's store, a source of metadata. The idea is to build the framework from working parts instead of designing it in the abstract first. **The owner has questioned this step's place in the order and asked for more study**; it is not settled where it goes.
3. **Fetching metadata**, as the first plugins that use the network.
4. **Serving books with OPDS**, the catalogue format that reading apps already speak. A server shares its protocol with #194 - browsing an online catalogue (OPDS), so the two can share the code that reads and writes catalogues.
5. **Conversion, kept narrow**: into EPUB only, and only from the formats the owner actually meets.

## The library

Today the library is a directory of small JSON files, one per book (`book.db/books/`, kept by `internal/db`). Each record holds the book's file path, the place it is read to, the dates it was added and completed, and what the reader took from the book when it was opened: the author, the title, the series and the number in it, the genre and the language.

The proposal is to grow these into records of **books** rather than of files:

* a record holds the title, the authors (more than one), the series and the number in it, tags, identifiers (an ISBN, for instance), a cover, and **which files are that book**, since one book may be kept in several formats;
* the files stay where they are: the library indexes them, and never moves or renames a file unless asked to;
* early on, a **read-only import from an existing calibre library**, so that the two can be used side by side while termreader takes over.

What the fields of a record are called is the subject of the first open question.

## Built-in parsers register like plugins

The FB2 and EPUB parsers stay compiled into the program, but they register through the same interface an outside plugin uses. So the interface is used from the first day, and a plugin that replaces a parser replaces it in exactly the place ours sits.

## Plugins are off until enabled

Each plugin stays off until the user turns it on, because a plugin is code that can read the library.

## The loader is outside plugins

Like the handling of the configuration, the part that loads plugins is not itself a plugin: something has to decide which plugins load before any of them runs.

## What a parser promises

A plugin that replaces a parser inherits a contract. A saved place in a book is tied to the text the parser hands on, so a different parser may move saved places. The reader already follows a place by its text (a fingerprint of the paragraph and its neighbours), which helps, but the contract must say what a parser promises. The standing rule it builds on is #195 - parsers hand on what the book says, the caller decides what to show.

## Settings screen areas

The grouping in areas is decided; these areas are a proposal. A first grouping of the settings that exist today (from `termreader.conf.example`):

| Area | Settings |
|---|---|
| Library | `useDb` |
| Colours and styles | `textColor`, `backColor`, `readerStyles`, `readerBoxes`, `readerEndMark` |
| Page | `justify`, `readerPages`, `readerMaxWidth`, `readerParagraphSpace`, `readerMargin`, `readerTopLine`, `readerEndSpace` |
| Mouse | `readerMouse`, `readerClickArea` |
| Search | `readerSearch` |

The advanced part lists every setting, each with its field, in one list.

## How a place in a book is recorded

The owner asked, on 2026-12-03: "how about just recording the text at the top left of the screen as the current position?", and then: "Maybe a special case of if the end of file is in the display area, don't change the current position ?"

A saved place is already the paragraph at the top of the screen, with a fingerprint of its text. Only in one case is the top of the screen not where the reader is: at the end of a book, where the text cannot scroll far enough. There the reader follows his special case with one refinement (#228 - the end of a book): a screen that was held at the end does not change the place, and a key that really moves the text does, even with the end still on the screen.

The proposal is that, for the part below the front ends (see *The terminal app is one front end* under *Decided*), a place is only about the text: this paragraph, this many characters in, with the fingerprint. No line number of one front end's layout is kept beside it; a record holds one today, as a fallback. The paragraph alone is not fine enough, because a long paragraph fills a small screen several times.

# Open questions

The owner raised each of these on 2026-12-03, to be studied. Each says what is known and what is not.

## 1. An existing way of recording a library of books

**The question.** Is there an existing format we could use a subset of, so that we build on something whose bugs have already been beaten out? Formats for librarians exist, and they probably record far more detail than we want.

**What is known** (checked against each standard's own pages; see *Sources*):

* **Dublin Core** is a small, general vocabulary. Its core, the Dublin Core Metadata Element Set, has fifteen terms: contributor, coverage, creator, date, description, format, identifier, language, publisher, relation, rights, source, subject, title and type.
* **An EPUB's package document** (the OPF file) records the book's metadata as Dublin Core elements. EPUB 3.3 requires at least one `dc:identifier`, `dc:title` and `dc:language`, and allows the other Dublin Core elements. It adds a way to say that a book belongs to a series: a `meta` element with the property `belongs-to-collection`, refined by `collection-type` (for instance `series`) and `group-position` (the book's number in it).
* **OPDS** catalogues are Atom feeds over HTTP, and the OPDS 1.2 specification encourages catalogues to carry Dublin Core terms "whenever appropriate".
* **MARC** is the Library of Congress's family of formats for bibliographic records, and **BIBFRAME** is its newer model built on linked data. Both are made for libraries.
* **ONIX for Books** is the book trade's standard for product information, made for publishers and sellers.
* **schema.org** has a `Book` type, with properties such as `isbn`, `bookFormat`, `bookEdition` and `numberOfPages`.

**Not checked:** how much detail MARC, BIBFRAME and ONIX hold compared with Dublin Core was not measured; "far more detailed" is a judgement from their stated purpose, not a count of fields.

**The proposal that follows.** Use Dublin Core, as an EPUB's package document uses it, as the vocabulary of a book's record, with EPUB 3's collection properties for series. The reader already parses the title, creator, language and subject of a package document, and its series (`internal/epub`); a server would emit the same terms in its OPDS feeds; and it is the small subset the question asks for. Fields Dublin Core does not name, such as a cover or which files make up a book, would be our own.

## 2. How plugins run

**What a plugin is here.** A plugin is a piece that does one job behind an agreed interface: read a format, fetch metadata, convert a book. termreader calls the interface; it does not need to know how the plugin does the job. That is what lets someone replace one of ours.

**The ways one can run in a Go program.** There are four.

* **Compiled in.** The plugin is Go code built into the program. It is the fastest and simplest way, but installing a plugin means rebuilding termreader.
* **A separate program.** The plugin is a program of its own. termreader starts it and the two talk over its standard input and output. A plugin can be written in any language, and a crash in it does not take the reader down. termreader has to be able to start another program.
* **A WebAssembly module.** The plugin is compiled to WebAssembly and run inside termreader by a runtime written in Go. The module reaches only what termreader gives it.
* **An embedded scripting language.** The plugin is a script that an interpreter inside termreader runs. Nothing to compile, but the plugin is limited to that language and to what termreader exposes to it.

| | To install a plugin | The plugin's author needs | Where it runs | What it can reach |
|---|---|---|---|---|
| Compiled in | rebuild termreader | Go | wherever termreader runs | everything termreader can |
| Separate program | put the program in place | any language | only where a program may start another (see below) | everything the user can |
| WebAssembly module | put the file in place | a compiler that targets WebAssembly | wherever termreader runs (see below) | only what termreader hands it |
| Scripting language | put the script in place | that language | wherever termreader runs | only what termreader exposes |

**The owner's requirement:** a plugin is expected to run wherever Go can run. Will talking between processes work in all those places?

**What is known** (see *Sources*):

* Go builds for many systems: Linux, the BSDs, macOS, Windows, illumos, Solaris, AIX and Plan 9 on desktops and servers, and also Android, iOS, WebAssembly in a browser (`js/wasm`) and WebAssembly under WASI (`wasip1/wasm`). `go tool dist list` prints the full list for the installed Go.
* In a browser and under WASI, Go's standard library cannot start another program at all: starting a process returns "not implemented" (`ENOSYS`) in Go 1.26's `syscall` package for `js` and `wasip1`.
* On iOS, Go's own test code notes that starting a program "might return a permission error" on real devices.
* On Android, Go's test code assumes starting a program works. Android itself, from Android 10, does not let an app run files from its writable home directory, which is where a downloaded plugin program would land.
* So a separate program works on the desktop and server systems, does not work in a browser, under WASI or (in practice) on iOS, and is restricted on Android.
* A WebAssembly runtime written in pure Go, with no C code, keeps Go's cross-compilation. The one checked has an interpreter with no code specific to any system, "therefore … can be used for any compilation target available for Go". By default it gives a module no access to files. A module can call only the functions the runtime hands it, so it reaches the network only if termreader gives it a way to.

**Not checked:** whether the runtime itself builds and runs on `js/wasm` and `wasip1/wasm` (a WebAssembly runtime inside WebAssembly), and on iOS and Android, was not tried. Its project tests Linux, macOS, Windows and several BSDs and Unixes. That a module has no network unless given one follows from how WebAssembly modules call out, as above; the runtime's documentation was not found saying it in so many words.

**Where it stands.** The earlier proposal was separate programs. The owner's requirement, that a plugin run wherever Go runs, weighs toward WebAssembly, which also answers the trust question: a plugin cannot read the library or the network unless termreader hands it access. The price is that a plugin's author needs a compiler that targets WebAssembly. **This is not decided.**

## 3. Where "not a plugin" ends

Decided: the handling of the configuration is not a plugin. Proposed: the loader is not one either. Open: whether anything else must sit outside plugins, such as the reader's screen, the library's store, or the code that saves a place in a book, and how a plugin's own options reach the configuration without the configuration handling knowing about each plugin.

Partly answered on 2026-12-03 (see *The terminal app is one front end* under *Decided*): the reader's screen is one front end, which a user may replace, and the code that saves a place in a book sits below the front ends, not in one of them. Whether either of them is a plugin is still open.

## 4. Storage

**Proposed:** SQLite, through a driver written in pure Go. That driver describes itself as a "CGo-free port" of SQLite, so building termreader would still need no C compiler. It is said to add roughly 10 MB to the program; **that size was not measured here.**

**The alternative:** stay with files, as today, and accept a limit on how large a library can grow before it is slow. Where that limit is has not been measured.

**Open:** which of the two.

## 5. One program or several, and the name

Open: one program with subcommands (a `serve` command, for instance) or a reader and a server as two programs. Either way the name "termreader" fits a server badly.

# Out of scope

* Sending books to and syncing with reading devices.
* Downloading news.
* An editor for the inside of a book.

The last two were not asked for; they come in only if the owner asks.

# How this document changes

A proposal moves to *Decided* when the owner says so, with the date it was decided. An open question moves to *Proposed* when it has been studied and we have a suggestion, or straight to *Decided* when the owner settles it. What is turned down is removed, or moved to *Out of scope* if it should not be suggested again.

# Sources

Each was read on 2026-12-03.

* EPUB 3.3, W3C Recommendation 13 January 2026: <https://www.w3.org/TR/epub-33/>, the `metadata` element (required `dc:identifier`, `dc:title`, `dc:language`; the optional Dublin Core elements) and the `belongs-to-collection`, `collection-type` and `group-position` properties.
* DCMI Metadata Terms: <https://www.dublincore.org/specifications/dublin-core/dcmi-terms/>, the fifteen terms of the Dublin Core Metadata Element Set.
* OPDS Catalog 1.2: <https://specs.opds.io/opds-1.2>, its introduction (Atom and HTTP) and *Relationship Between Atom and Dublin Core Metadata*.
* MARC Standards, Library of Congress: <https://www.loc.gov/marc/>.
* BIBFRAME, Library of Congress: <https://www.loc.gov/bibframe/>.
* ONIX for Books, EDItEUR: <https://www.editeur.org/8/ONIX/>.
* schema.org `Book`: <https://schema.org/Book>.
* Go 1.26.8: `go tool dist list`; `src/syscall/syscall_js.go` and `src/syscall/syscall_wasip1.go` (`StartProcess` returns `ENOSYS`); `src/internal/testenv/exec.go` (`tryExec`, on iOS and Android).
* Installing Go from source, its list of systems: <https://go.dev/doc/install/source>.
* Android 10 behaviour changes, *Removed execute permission for app home directory*: <https://developer.android.com/about/versions/10/behavior-changes-10>.
* A WebAssembly runtime written in Go: <https://github.com/tetratelabs/wazero/blob/f534ce28f525a3b596b34fd7888cf3c8602f226f/README.md> (the interpreter and the systems tested) and `config.go` at the same commit (`WithFSConfig`: "By default, no file access is allowed").
* A SQLite driver written in Go, v1.64.0: <https://pkg.go.dev/modernc.org/sqlite>.

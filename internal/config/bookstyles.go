package config

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// What the reader takes from a book's own styles (readerBookStyles, issue
// #190): the stylesheet of an EPUB book, and the looks every book's tags
// have. The setting has two forms:
//
//   - the plain form, on or off as every on/off option is written: on, the
//     default, takes every part that is built; off takes none, so a book
//     shows its text in the looks of its tags alone (readerStyles) and
//     without boxes.
//   - the expressive form, a list of the parts to take, separated by spaces
//     or commas: boxes (an author's note in a frame, as readerBoxes) and
//     looks (the looks of stretches of text: slant, weight, lines,
//     fixed-width face, small capitals and changed letters). layout and
//     hidden are the parts still to be built, and are refused with a
//     message that says so, so that a list never names a part that does
//     nothing.
//
// readerBoxes is another name for the boxes part: on or off, it takes or
// leaves the boxes and keeps the rest of readerBookStyles as it is. Of the
// two, the line read last counts, as of an option written twice; where
// the file writes both and they disagree about boxes, the later line is
// reported.

// bookStyleParts are the parts of a book's styles the reader takes, in the
// order the setting writes them; bookStylesUnbuilt those still to be built.
var (
	bookStyleParts    = []string{"boxes", "looks"}
	bookStylesUnbuilt = []string{"layout", "hidden"}
)

// bookStylesChoices are the values the settings screen steps through.
var bookStylesChoices = append([]string{"on", "off"}, bookStyleParts...)

// BookStyles is the value of readerBookStyles. The zero value is the
// default: on, every part that is built taken.
type BookStyles struct {
	// text is the value as it was written, where it is a list the screen
	// cannot step to; "" otherwise.
	text             string
	noBoxes, noLooks bool
}

// Boxes tells whether an author's note is shown in a frame.
func (b BookStyles) Boxes() bool {
	return !b.noBoxes
}

// Looks tells whether the looks of stretches of text come from the book's
// styles (the normal form) rather than from its tags alone.
func (b BookStyles) Looks() bool {
	return !b.noLooks
}

// withBoxes returns b with boxes taken or not, written in the form the
// screen steps through.
func (b BookStyles) withBoxes(on bool) BookStyles {
	b.noBoxes, b.text = !on, ""
	return b
}

// bookStylesText returns the value of readerBookStyles for the list of
// settings: on, off, or the one part taken, else the list as written.
func bookStylesText(b BookStyles) string {
	switch {
	case b.text != "":
		return b.text
	case !b.noBoxes && !b.noLooks:
		return "on"
	case b.noBoxes && b.noLooks:
		return "off"
	case b.noLooks:
		return "boxes"
	}
	return "looks"
}

// parseBookStyles reads a value of readerBookStyles, and returns what is
// wrong with it, or "".
func parseBookStyles(value string) (BookStyles, string) {
	if on, ok := parseBool(value); ok {
		return BookStyles{noBoxes: !on, noLooks: !on}, ""
	}

	parts := strings.FieldsFunc(strings.ToLower(value), func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
	if len(parts) == 0 {
		return BookStyles{}, "is empty; use on, off, or the parts to take: " + nameList(bookStyleParts)
	}
	taken := map[string]bool{}
	for _, p := range parts {
		switch {
		case slices.Contains(bookStylesUnbuilt, p):
			return BookStyles{}, fmt.Sprintf("%s is not built yet; the parts that are built are %s", p, nameList(bookStyleParts))
		case !slices.Contains(bookStyleParts, p):
			return BookStyles{}, fmt.Sprintf("%q is not on or off nor one of %s", p, nameList(bookStyleParts))
		}
		taken[p] = true
	}
	b := BookStyles{noBoxes: !taken["boxes"], noLooks: !taken["looks"]}
	if text := bookStylesText(b); !strings.EqualFold(strings.TrimSpace(value), text) {
		b.text = strings.TrimSpace(value)
	}
	return b, ""
}

// readBookStyles reads the value of readerBookStyles and reports what is
// wrong with it. A wrong value changes nothing: old, what the option was,
// is returned. See setOption for fromFile.
func readBookStyles(report func(string, ...any), value string, old BookStyles, fromFile bool) (BookStyles, bool) {
	b, problem := parseBookStyles(value)
	if problem == "" {
		return b, true
	}
	stays := ""
	if fromFile {
		stays = fmt.Sprintf(". It stays %q", bookStylesText(old))
	}
	report("readerBookStyles = %q: %s%s", value, problem, stays)
	return old, false
}

// setBookStyles sets readerBookStyles, and reports a line of the file that
// disagrees about boxes with a readerBoxes line above it.
func (c *Config) setBookStyles(report func(string, ...any), value string, fromFile bool) {
	b, ok := readBookStyles(report, value, c.BookStyles, fromFile)
	if !ok {
		return
	}
	if fromFile && c.boxesInFile && b.Boxes() != c.BookStyles.Boxes() {
		report("readerBookStyles = %q disagrees with readerBoxes above about boxes: the later line counts, so boxes are %s",
			value, onOff(b.Boxes()))
	}
	c.BookStyles, c.NoBoxes = b, b.noBoxes
	c.bookStylesInFile = c.bookStylesInFile || fromFile
}

// setBoxes sets readerBoxes, the boxes part of readerBookStyles, and
// reports a line of the file that disagrees with a readerBookStyles line
// above it.
func (c *Config) setBoxes(report func(string, ...any), name, value string, fromFile bool) {
	on, ok := parseBool(value)
	if !ok {
		readBool(report, name, value, c.BookStyles.Boxes(), fromFile)
		return
	}
	if fromFile && c.bookStylesInFile && on != c.BookStyles.Boxes() {
		report("%s = %q disagrees with readerBookStyles above about boxes: the later line counts, so boxes are %s",
			name, value, onOff(on))
	}
	if on != c.BookStyles.Boxes() {
		c.BookStyles = c.BookStyles.withBoxes(on)
	}
	c.NoBoxes = !on
	c.boxesInFile = c.boxesInFile || fromFile
}

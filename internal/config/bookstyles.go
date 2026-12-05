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

// linkedTo returns the other of readerBookStyles and readerBoxes, whose
// boxes part is the same, for one of them; "" for any other name.
func linkedTo(name string) string {
	switch {
	case strings.EqualFold(name, "readerBookStyles"):
		return "readerBoxes"
	case strings.EqualFold(name, "readerBoxes"):
		return "readerBookStyles"
	}
	return ""
}

// linkedValue returns the setting linked to name (linkedTo) and its value
// as c runs with it; "" for both where there is none.
func (c *Config) linkedValue(name string) (other, value string) {
	other = linkedTo(name)
	if row, ok := findRow(other); ok {
		value = row.value(c)
	}
	return other, value
}

// agreeAboutBoxes brings every line of the file that sets readerBookStyles
// or readerBoxes into agreement about boxes with value, just saved for row,
// so that the next start runs with what was saved and reports no line that
// disagrees. Only the value of such a line changes, and only its boxes
// part: readerBoxes is set on or off in its own spelling, readerBookStyles
// takes or leaves boxes in the form it is written in. No line is added; a
// commented-out line, a line too long for the reader and a value the reader
// refuses are left as they are. Any other row changes nothing.
func (t *settingsText) agreeAboutBoxes(row settingRow, value string) {
	var boxes bool
	switch {
	case strings.EqualFold(row.name, "readerBookStyles"):
		b, _ := parseBookStyles(value)
		boxes = b.Boxes()
	case strings.EqualFold(row.name, "readerBoxes"):
		boxes, _ = parseBool(value)
	default:
		return
	}

	stylesRow, _ := findRow("readerBookStyles")
	boxesRow, _ := findRow("readerBoxes")
	for i := range t.lines {
		body, mark := t.body(i)
		name, ok := optionName(body)
		if !ok || t.lines[i].long {
			continue
		}

		old := t.value(i)
		switch {
		case strings.EqualFold(name, boxesRow.name):
			if on, ok := parseBool(old); ok && on != boxes {
				t.lines[i].text = mark + withValue(boxesRow, body, onOff(boxes))
			}
		case strings.EqualFold(name, stylesRow.name):
			if b, problem := parseBookStyles(old); problem == "" && b.Boxes() != boxes {
				t.lines[i].text = mark + withValue(stylesRow, body, bookStylesWithBoxes(old, b, boxes))
			}
		}
	}
}

// bookStylesWithBoxes returns value, of which b is what it says, with
// boxes taken or left: a form the screen steps through as the one it steps
// to, on or off in the spelling of value; a list written by hand with the
// word boxes added at its end or taken out, its other words and separators
// kept.
func bookStylesWithBoxes(value string, b BookStyles, boxes bool) string {
	if b.text == "" {
		text := bookStylesText(b.withBoxes(boxes))
		if _, spelled := parseBool(value); spelled && (text == "on" || text == "off") {
			return spelledLike(value, text == "on")
		}
		return text
	}

	// words and separators alternate: words[i] follows seps[i], seps[0]
	// being empty as the value has no spaces around it
	var words, seps []string
	isSep := func(r rune) bool { return r == ',' || unicode.IsSpace(r) }
	for rest := value; rest != ""; {
		word := strings.IndexFunc(rest, func(r rune) bool { return !isSep(r) })
		if word < 0 {
			break
		}
		end := strings.IndexFunc(rest[word:], isSep)
		if end < 0 {
			end = len(rest) - word
		}
		seps, words = append(seps, rest[:word]), append(words, rest[word:word+end])
		rest = rest[word+end:]
	}

	if boxes {
		switch {
		case isSep(rune(value[len(value)-1])):
			return value + bookStyleParts[0]
		case len(seps) > 1:
			return value + seps[1] + bookStyleParts[0]
		}
		return value + " " + bookStyleParts[0]
	}

	var kept strings.Builder
	for i, word := range words {
		if strings.EqualFold(word, bookStyleParts[0]) {
			continue
		}
		if kept.Len() > 0 {
			kept.WriteString(seps[i])
		}
		kept.WriteString(word)
	}
	if kept.Len() == 0 {
		return bookStylesText(BookStyles{noBoxes: true, noLooks: true})
	}
	return kept.String()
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

package fb2text

import "strings"

// ContentsEntry is an entry of the table of contents of a book (issue #166):
// a title, how deep it is nested, and the place in the text it points at.
// The place is a line of the book as the parser returned it and a character
// of that line, counted in runes from 0, as in Row: the same at every width,
// so RowOf finds the row of an entry at any width.
type ContentsEntry struct {
	// Title is the title as it is shown: the text of the book with every
	// run of white space squeezed into one space. It is never empty, and
	// it is not shortened, however long it is.
	Title string
	// Depth is 1 for an entry at the top of the table, 2 for one inside it,
	// and so on, without gaps: an entry is one deeper than the nearest
	// entry it is inside.
	Depth int
	// Line and Offset are the place the entry points at.
	Line, Offset int
}

// contentsBuilder collects the table of contents of an FB2 book while
// ParseBook reads it: an entry for every <section> with a title that is not
// empty, in the bodies without a name. A body with a name holds notes or
// comments (name="notes" in the standard), which are no part of the table.
// A section without a title gives no entry, and the sections inside it are
// nested in the entry around it.
type contentsBuilder struct {
	entries []ContentsEntry
	// counted tells that the body being read gives entries.
	counted bool
	// open has one value for every open section, the innermost last: true
	// once it has given an entry.
	open []bool
	// inTitle is set while the title of the innermost section is read;
	// title is its lines so far, and line the first of them.
	inTitle bool
	title   []string
	line    int
}

func (b *contentsBuilder) startBody(named bool) {
	b.counted = !named
}

func (b *contentsBuilder) startSection() {
	b.open = append(b.open, false)
}

func (b *contentsBuilder) endSection() {
	if len(b.open) > 0 {
		b.open = b.open[:len(b.open)-1]
	}
}

// startTitle is called for a <title> directly inside a section.
func (b *contentsBuilder) startTitle() {
	if b.counted && len(b.open) > 0 && !b.open[len(b.open)-1] {
		b.inTitle, b.title = true, nil
	}
}

// titleLine is called for a line of a title: the line at index line of
// the book.
func (b *contentsBuilder) titleLine(line int, text string) {
	if !b.inTitle {
		return
	}
	if len(b.title) == 0 {
		b.line = line
	}
	b.title = append(b.title, text)
}

// endTitle is called at the end of a title directly inside a section. The
// lines of a title of several lines are joined with a space.
func (b *contentsBuilder) endTitle() {
	if !b.inTitle {
		return
	}
	b.inTitle = false
	title := strings.Join(b.title, " ")
	if title == "" {
		return
	}

	depth := 1
	for _, titled := range b.open[:len(b.open)-1] {
		if titled {
			depth++
		}
	}
	b.open[len(b.open)-1] = true
	b.entries = append(b.entries, ContentsEntry{Title: title, Depth: depth, Line: b.line})
}

// ParseBookContents is ParseBook with the text, and returns the table of
// contents of the book as well: an entry for every section with a title, in
// the order of the text, pointing at the first line of its title. The notes
// and comments of a book, in a <body> with a name, give no entries. A book
// without such sections has no table. With a *DamagedError the table holds
// the entries of what was read.
func ParseBookContents(fileName string) (BookInfo, []Line, []ContentsEntry, error) {
	var b contentsBuilder
	info, lines, err := parseBook(fileName, true, &b)
	return info, lines, b.entries, err
}

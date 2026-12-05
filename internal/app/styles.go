package app

import (
	"cmp"
	"slices"
	"unicode"

	cf "github.com/harleypig/termreader/internal/config"
	fbutils "github.com/harleypig/termreader/internal/fb2text"
)

// The styles of a book's text (#191): the parsers hand on every mark the
// book puts on its text (fbutils.Mark), the rows carry them
// (fbutils.Row.Marks), and the reader decides here what each is shown as.
// markStyles is that decision, as data; readerStyles (cf.Styles) says how
// each kind looks; TextStyles gives the display the looks of a row, so the
// display holds no kind of its own.

// markStyles is the kind of text each kind of mark is shown as. A kind of
// mark that is not here is shown as plain text:
//
//   - Subscript and Superscript: a terminal cannot raise or lower text, and
//     a look of its own would make "H2O" read as a voice of its own.
//   - Small: a terminal has no smaller face; small print reads as text.
//   - Highlighted: the look a highlight would take, reverse video, is how
//     the matches of a search are shown.
//   - Styled, FB2's named <style>: a name says that the text is different,
//     not how. It is the FB2 counterpart of a class of an EPUB, and is to
//     get one of the spare looks the styles of a stylesheet get, the same
//     look for the same name through the book (#191, with #190).
var markStyles = map[fbutils.MarkKind]cf.StyleKind{
	fbutils.Emphasised: cf.StyleItalic,
	fbutils.Italic:     cf.StyleItalic,
	fbutils.Cited:      cf.StyleItalic,
	fbutils.Strong:     cf.StyleBold,
	fbutils.Bold:       cf.StyleBold,
	fbutils.Underlined: cf.StyleUnderline,
	fbutils.Inserted:   cf.StyleUnderline,
	fbutils.Struck:     cf.StyleStruck,
	fbutils.Deleted:    cf.StyleStruck,
	fbutils.Code:       cf.StyleFixed,
}

// MarkStyle returns the kind of text a kind of mark is shown as, and false
// for a kind that is shown as plain text.
func MarkStyle(kind fbutils.MarkKind) (cf.StyleKind, bool) {
	style, ok := markStyles[kind]
	return style, ok
}

// Styled is a stretch of a row of the book drawn in a look of its own: the
// characters (runes) of the row's text, as BookRow and BookLine give it,
// from Start up to, not including, End. A character's cell is the row's
// Indent plus the cells of the characters before it, as for SearchMarks.
// Letters says how the stretch's letters are drawn (looks.go); the text
// is never changed.
type Styled struct {
	Start, End int
	Look       cf.Look
	Letters    Letters
	// MidWord tells, of a stretch of LettersTitle at the start of a row,
	// that the row goes on with a word broken at the end of the row above,
	// so that its first letter does not start a word.
	MidWord bool
}

// InWord tells whether a character before a letter keeps the letter in
// the same word, for LettersTitle: a letter, a digit, a mark, or an
// apostrophe ("don't" is one word). After a hyphen a word starts.
func InWord(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '\'' || r == '’'
}

// midWord tells whether row begins inside a word of its line: a character
// that keeps a word going (InWord) stands in the line right before the
// row's first character.
func (s *Session) midWord(row fbutils.Row) bool {
	if row.Offset <= 0 || row.Line < 0 || row.Line >= len(s.book.parsed) {
		return false
	}
	k := 0
	for _, r := range s.book.parsed[row.Line].Text {
		if k == row.Offset-1 {
			return InWord(r)
		}
		k++
	}
	return false
}

// TextStyles returns the stretches of rows rows of the book, from top on,
// that are drawn in a look of their own (readerStyles): for each row its
// stretches in order, none overlapping and none plain but where its letters
// are drawn changed, each in the look of every mark on it put together, or
// for the marks of a book's styles in the look its style is shown as
// (looks.go); nil for a row without one, and nil as a whole while
// readerStyles is off. Where text is both italic and bold it
// takes the look of bolditalic in place of the two. A row of the margin
// (an indent, the spaces that centre a title) carries none, and a space
// the formatting added inside a stretch to justify the row is in it.
//
// A search's mark is drawn over a style: the display draws a match in
// reverse video whatever its look.
func (s *Session) TextStyles(top, rows int) [][]Styled {
	if !s.conf.Styles.On() {
		return nil
	}

	top, end := max(top, 0), min(top+rows, len(s.lines))
	if top >= end {
		return nil
	}
	styles := make([][]Styled, end-top)
	for row := top; row < end; row++ {
		marks := s.lines[row].Marks
		if len(marks) > 0 && marks[0].Look != 0 {
			shown := rowFormStyles(marks, s.conf.Styles, s.book.shownAs)
			if len(shown) > 0 && shown[0].Start == 0 && shown[0].Letters == LettersTitle {
				shown[0].MidWord = s.midWord(s.lines[row])
			}
			styles[row-top] = shown
			continue
		}
		styles[row-top] = rowStyles(marks, s.conf.Styles)
	}
	return styles
}

// rowStyles returns the stretches of a row whose marks are marks, as
// TextStyles gives them, with the looks of styles.
func rowStyles(marks []fbutils.RowMark, styles cf.Styles) []Styled {
	// where each mark that is shown begins and ends, in the order of the
	// row: one pass over them then knows how many marks of each kind are
	// open between two of these places
	var edges []styleEdge
	for _, m := range marks {
		if style, ok := markStyles[m.Kind]; ok && m.Start < m.End {
			edges = append(edges, styleEdge{m.Start, style, 1}, styleEdge{m.End, style, -1})
		}
	}
	if len(edges) == 0 {
		return nil
	}
	slices.SortFunc(edges, func(a, b styleEdge) int { return cmp.Compare(a.at, b.at) })

	var open [32]int
	var out []Styled
	for i := 0; i < len(edges); {
		start := edges[i].at
		for i < len(edges) && edges[i].at == start {
			open[edges[i].kind] += edges[i].delta
			i++
		}
		if i == len(edges) {
			break
		}
		end := edges[i].at
		var kinds styleSet
		for kind, n := range open {
			if n > 0 {
				kinds = kinds.with(cf.StyleKind(kind))
			}
		}

		look := lookOf(kinds, styles)
		if look.Plain() {
			continue
		}
		if n := len(out); n > 0 && out[n-1].End == start && out[n-1].Look == look {
			out[n-1].End = end
			continue
		}
		out = append(out, Styled{Start: start, End: end, Look: look})
	}
	return out
}

// styleEdge is where a mark of a kind of text begins (delta 1) or ends
// (delta -1) in a row.
type styleEdge struct {
	at    int
	kind  cf.StyleKind
	delta int
}

// allStyles is every kind of text.
var allStyles = cf.StyleKinds()

// styleSet is a set of kinds of text, a bit for each.
type styleSet uint32

// with returns the set with kind in it.
func (s styleSet) with(kind cf.StyleKind) styleSet {
	return s | 1<<kind
}

// has tells whether kind is in the set.
func (s styleSet) has(kind cf.StyleKind) bool {
	return s&(1<<kind) != 0
}

// lookOf returns the look of text of the kinds in kinds: the looks of all
// of them together, bolditalic's in place of italic's and bold's where it
// is both.
func lookOf(kinds styleSet, styles cf.Styles) cf.Look {
	if kinds.has(cf.StyleItalic) && kinds.has(cf.StyleBold) {
		kinds = (kinds &^ (1<<cf.StyleItalic | 1<<cf.StyleBold)).with(cf.StyleBoldItalic)
	}

	var look cf.Look
	for _, kind := range allStyles {
		if kinds.has(kind) {
			look = look.With(styles.Look(kind))
		}
	}
	return look
}

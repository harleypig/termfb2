package app

import (
	"errors"
	"regexp"
	"regexp/syntax"
	"strings"
	"unicode/utf8"

	fbutils "github.com/harleypig/termreader/internal/fb2text"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// Search in the text of the open book (issue #175). What is searched is the
// text of the lines of the book as the parser gave them, never the rows of
// the screen, so a phrase that the screen breaks over two rows is found, and
// a match is the same at every width. A match is a part of one line - a
// paragraph, a line of a title, a note - as characters from Start up to End;
// a search does not reach across two lines.
//
// Plain text, the default, matches with letter case folded fully, as the
// filter of the library does: ß matches SS; and a letter with its accent in
// one character matches the same letter written with a combining mark. With
// readerSearch = regexp what is typed is a regular expression of Go's regexp
// package, which runs in time linear in the text and has no backreferences;
// its letter case is ignored as that package does it, a character for a
// character, so there ß does not match SS, and the pattern and the book are
// matched as they are written, as normalising a pattern would change what
// some patterns mean (a class such as [é]). A match must have at least one character: one of no
// characters, which a pattern such as x* finds everywhere, is none.

// SearchOutcome is what a search found.
type SearchOutcome int

const (
	// SearchFound - a match was found on the way from the place the reader
	// is at; Line is the line of the reader that holds its beginning.
	SearchFound SearchOutcome = iota
	// SearchWrapped - the way to one end of the book had no match, and one
	// was found from the other end on; Line holds it.
	SearchWrapped
	// SearchNotFound - the book has no match at all; nothing moves.
	SearchNotFound
	// SearchBadPattern - what was typed is no regular expression; Err says
	// why and nothing moves. Only with readerSearch = regexp.
	SearchBadPattern
	// SearchNone - there is nothing to search for again: no search has been
	// made yet.
	SearchNone
)

// SearchResult is what Search and SearchAgain found.
type SearchResult struct {
	Outcome SearchOutcome
	// Line is the line of the formatted book that holds the beginning of the
	// match, for SearchFound and SearchWrapped.
	Line int
	// Backward tells which way the search went.
	Backward bool
	// Text is what was searched for.
	Text string
	// Err is why the pattern is wrong, for SearchBadPattern.
	Err error
}

// lastSearch is the search n and N repeat: what was searched for and which
// way. It is kept while the program runs, for every book, and is not saved.
type lastSearch struct {
	text     string
	backward bool
	set      bool
	// match finds what text matches in the book whose first line of is;
	// nil until it is made.
	match matcher
	of    *fbutils.Line
}

// lastMatch returns the matcher of the last search for the open book. A
// matcher holds the lines of the book it was made for, so after another
// book is opened it is made again for that one.
func (s *Session) lastMatch() matcher {
	if len(s.book.parsed) > 0 && s.search.of != &s.book.parsed[0] {
		// the text was a valid pattern when it was kept, and Configure
		// drops it when readerSearch changes and it is not one any more
		if match, err := s.newMatcher(s.search.text); err == nil {
			s.search.match, s.search.of = match, &s.book.parsed[0]
		}
	}
	return s.search.match
}

// Search searches the book for text, forward or backward from the line top
// at the top of the reader, and returns what it found; it moves nothing.
// Forward it begins with the line after top, backward with the line before
// it, so that a search always goes on from what is at the top. Where the
// way to the end has no match, the search goes on from the other end of the
// book (SearchWrapped).
//
// Empty text searches again for the text of the last search, in the way
// given now; so does a plain text of nothing but invisible characters, which
// would find nothing. The text and the way are kept for SearchAgain, also
// when nothing was found; a wrong pattern is not kept.
func (s *Session) Search(text string, backward bool, top int) SearchResult {
	if text == "" || !s.conf.SearchRegexp && visible(text) == "" {
		if !s.search.set {
			return SearchResult{Outcome: SearchNone, Backward: backward}
		}
		s.search.backward = backward
		return s.runSearch(s.search.backward, top)
	}

	match, err := s.newMatcher(text)
	if err != nil {
		return SearchResult{Outcome: SearchBadPattern, Backward: backward, Text: text, Err: err}
	}
	s.search = lastSearch{text: text, backward: backward, set: true, match: match}
	if len(s.book.parsed) > 0 {
		s.search.of = &s.book.parsed[0]
	}
	return s.runSearch(backward, top)
}

// SearchAgain repeats the last search from the line top: in its own way, or
// in the other way if reverse is set (n and N). Without a last search it
// returns SearchNone.
func (s *Session) SearchAgain(reverse bool, top int) SearchResult {
	if !s.search.set {
		return SearchResult{Outcome: SearchNone, Backward: reverse}
	}
	return s.runSearch(s.search.backward != reverse, top)
}

// runSearch runs the last search from the line top, the way backward says.
func (s *Session) runSearch(backward bool, top int) SearchResult {
	result := SearchResult{Outcome: SearchNotFound, Backward: backward, Text: s.search.text}
	if len(s.lines) == 0 {
		return result
	}

	var line, start int
	var outcome SearchOutcome
	if backward {
		from, offset := s.rowPlace(top).Paragraph, s.lines[min(max(top, 0), len(s.lines)-1)].Offset
		if top >= 0 && top < len(s.lines) && belowBox(s.lines[top].Frame) {
			// the last row of the box is above the screen: its text counts
			from, offset = s.placeAfterBox(top)
		}
		line, start, outcome = s.findBackward(s.lastMatch(), from, offset)
	} else {
		from, offset := len(s.book.parsed), 0
		if next := s.pastBoxEnd(top + 1); next >= 0 && next < len(s.lines) {
			from, offset = s.lines[next].Line, s.lines[next].Offset
		}
		line, start, outcome = s.findForward(s.lastMatch(), from, offset)
	}

	result.Outcome = outcome
	if outcome == SearchFound || outcome == SearchWrapped {
		result.Line = fbutils.RowOf(s.lines, line, start)
	}
	return result
}

// findForward returns the first match that begins at or after the
// character offset of line from, as its line and its first character, or
// the first of the book if there is none that far.
func (s *Session) findForward(m matcher, from, offset int) (line, start int, outcome SearchOutcome) {
	for p := max(from, 0); p < len(s.book.parsed); p++ {
		for _, found := range m.all(p) {
			if p > from || found[0] >= offset {
				return p, found[0], SearchFound
			}
		}
	}
	for p := 0; p < len(s.book.parsed) && p <= from; p++ {
		if found := m.all(p); len(found) > 0 {
			return p, found[0][0], SearchWrapped
		}
	}
	return 0, 0, SearchNotFound
}

// findBackward returns the last match that begins before the character
// offset of line from, as its line and its first character, or the last of
// the book if there is none that far.
func (s *Session) findBackward(m matcher, from, offset int) (line, start int, outcome SearchOutcome) {
	for p := min(from, len(s.book.parsed)-1); p >= 0; p-- {
		found := m.all(p)
		for k := len(found) - 1; k >= 0; k-- {
			if p < from || found[k][0] < offset {
				return p, found[k][0], SearchFound
			}
		}
	}
	for p := len(s.book.parsed) - 1; p >= 0 && p >= from; p-- {
		if found := m.all(p); len(found) > 0 {
			return p, found[len(found)-1][0], SearchWrapped
		}
	}
	return 0, 0, SearchNotFound
}

// SearchMarks returns which characters of the rows the reader shows are
// part of a match of the last search: for each of rows lines from top on,
// one entry for each character of its text (BookLine), true where it is in
// a match; nil for a row without a match, and nil as a whole while there is
// no last search. A space the formatting added inside a match, to justify a
// row, is marked with it; the spaces before the first word of a row, which
// indent or centre it, are not. A match that begins above top or goes on
// below the last row is marked as far as it is on the screen.
func (s *Session) SearchMarks(top, rows int) [][]bool {
	if !s.search.set {
		return nil
	}

	top, end := max(top, 0), min(top+rows, len(s.lines))
	marks := make([][]bool, max(end-top, 0))
	var text []rune
	var found [][2]int
	match := s.lastMatch()
	line := -1
	for row := top; row < end; row++ {
		if r := s.lines[row]; r.Line != line {
			line = r.Line
			found = match.all(line)
			if len(found) > 0 {
				text = []rune(s.book.parsed[line].Text)
			}
		}
		if len(found) > 0 {
			marks[row-top] = rowMarks(s.lines[row], text, found)
		}
	}
	return marks
}

// rowMarks returns which characters of the text of row are part of one of
// the matches found in text, the text of its line.
func rowMarks(row fbutils.Row, text []rune, found [][2]int) []bool {
	chars := rowChars(row, text)
	inMatch := func(char int) bool {
		for _, f := range found {
			if char >= f[0] && char < f[1] {
				return true
			}
		}
		return false
	}

	marks := make([]bool, len(chars))
	any := false
	for i, char := range chars {
		if char >= 0 && inMatch(char) {
			marks[i], any = true, true
		}
	}
	if !any {
		return nil
	}

	// a space the formatting added between two marked characters of one
	// match is marked with them
	for i := range chars {
		if chars[i] >= 0 {
			continue
		}
		before, after := -1, -1
		for k := i - 1; k >= 0 && before < 0; k-- {
			before = chars[k]
		}
		for k := i + 1; k < len(chars) && after < 0; k++ {
			after = chars[k]
		}
		if before < 0 || after < 0 {
			continue
		}
		for _, f := range found {
			if before >= f[0] && after < f[1] {
				marks[i] = true
			}
		}
	}
	return marks
}

// rowChars returns for each character of the text of row the character of
// text, the text of its line, that it shows, or -1 for a space the
// formatting added: to indent, centre or shift the row, or to justify it.
// The row shows the text from its Offset on as it is, but for those spaces
// and for the spaces where a row ends, which are in no row.
func rowChars(row fbutils.Row, text []rune) []int {
	shown := []rune(row.Text)
	chars := make([]int, len(shown))
	at := row.Offset
	for i, r := range shown {
		chars[i] = -1
		if at < len(text) && text[at] == r {
			chars[i] = at
			at++
			continue
		}
		if r == ' ' {
			continue
		}
		for at < len(text) && text[at] == ' ' {
			at++
		}
		if at < len(text) && text[at] == r {
			chars[i] = at
			at++
		}
	}
	return chars
}

// SearchRegexpError is a pattern that is no regular expression: what is
// wrong with it, without the name of the package.
type SearchRegexpError struct {
	err error
}

func (e *SearchRegexpError) Error() string {
	var syn *syntax.Error
	if errors.As(e.err, &syn) {
		return syn.Code.String() + ": `" + syn.Expr + "`"
	}
	return e.err.Error()
}

func (e *SearchRegexpError) Unwrap() error { return e.err }

// matcher finds the matches of a search in a line of the book.
type matcher interface {
	// all returns the matches in line p of the book, in order, as the
	// characters each begins and ends at; none for a line outside the book.
	all(p int) [][2]int
}

// newMatcher returns the matcher of text in the book of the session: a
// regular expression with readerSearch = regexp, plain text otherwise.
func (s *Session) newMatcher(text string) (matcher, error) {
	if s.conf.SearchRegexp {
		// compiled once without the flag, so that the error names the
		// pattern as it was typed
		if _, err := regexp.Compile(text); err != nil {
			return nil, &SearchRegexpError{err: err}
		}
		re, err := regexp.Compile("(?i)" + text)
		if err != nil {
			return nil, &SearchRegexpError{err: err}
		}
		return &regexpMatcher{lines: s.book.parsed, re: re}, nil
	}
	return &textMatcher{folded: s.foldedBook(), lines: s.book.parsed, fold: &s.fold, needle: s.fold.text(visible(text))}, nil
}

// visible returns text without the characters the parser leaves out of a
// book (a soft hyphen, a zero-width space), as text copied from elsewhere
// can hold them.
func visible(text string) string {
	return strings.Map(func(r rune) rune {
		if fbutils.Invisible(r) {
			return -1
		}
		return r
	}, text)
}

// regexpMatcher matches a regular expression.
type regexpMatcher struct {
	lines []fbutils.Line
	re    *regexp.Regexp
}

func (m *regexpMatcher) all(p int) [][2]int {
	if p < 0 || p >= len(m.lines) {
		return nil
	}
	text := m.lines[p].Text
	var found [][2]int
	chars, counted := 0, 0
	for _, f := range m.re.FindAllStringIndex(text, -1) {
		if f[1] == f[0] {
			continue
		}
		chars += utf8.RuneCountInString(text[counted:f[0]])
		start := chars
		chars += utf8.RuneCountInString(text[f[0]:f[1]])
		counted = f[1]
		found = append(found, [2]int{start, chars})
	}
	return found
}

// textMatcher matches plain text with letter case folded.
type textMatcher struct {
	// folded are the lines of the book with their letter case folded
	// (runeFolder), lines the lines themselves, and fold what folded them.
	folded []string
	lines  []fbutils.Line
	fold   *runeFolder
	needle string
}

func (m *textMatcher) all(p int) [][2]int {
	if p < 0 || p >= len(m.folded) || m.needle == "" || !strings.Contains(m.folded[p], m.needle) {
		return nil
	}

	// where each byte of the folded text comes from in the line
	origin := m.fold.origins(m.lines[p].Text)
	var found [][2]int
	for at := 0; ; {
		k := strings.Index(m.folded[p][at:], m.needle)
		if k < 0 {
			return found
		}
		first, last := at+k, at+k+len(m.needle)-1
		found = append(found, [2]int{origin[first].from, origin[last].to})
		// the next match begins after the character this one ends in, so
		// that one character is one place: s in ß, which folds to ss, is
		// one match
		at = last + 1
		for at < len(origin) && origin[at] == origin[last] {
			at++
		}
	}
}

// foldedBook returns the lines of the open book with their letter case
// folded, made once for each book the session opens.
func (s *Session) foldedBook() []string {
	parsed := s.book.parsed
	if len(parsed) > 0 && len(s.folded) == len(parsed) && s.foldedOf == &parsed[0] {
		return s.folded
	}
	s.folded = make([]string, len(parsed))
	for i, line := range parsed {
		s.folded[i] = s.fold.text(line.Text)
	}
	if len(parsed) > 0 {
		s.foldedOf = &parsed[0]
	}
	return s.folded
}

// runeFolder folds the letter case of a text fully, a character at a time,
// so that every byte of the result comes from one character of the text:
// ß is ss, as cases.Fold has it. Its zero value is ready to use. It keeps
// the characters beyond ASCII it has folded, and is for one goroutine.
//
// The text is put in normalisation form C first (#160), so that a letter
// written as one character with its accent and the same letter written as
// a letter and a combining mark fold alike: é is é either way. A letter and
// the marks that combine with it are one unit then, and a byte of the result
// comes from the whole unit (origin).
type runeFolder struct {
	caser cases.Caser
	done  map[rune]string
}

// origin is where a byte of folded text comes from: the characters of the
// text from from up to to, a letter with the marks that combine with it, or
// one character.
type origin struct{ from, to int }

// text returns text in normalisation form C with its letter case folded.
func (f *runeFolder) text(text string) string {
	var out strings.Builder
	out.Grow(len(text))
	units(text, func(normal []byte, _, _ int) {
		for _, r := range string(normal) {
			out.WriteString(f.rune(r))
		}
	})
	return out.String()
}

// origins returns for each byte of f.text(text) the characters of text it
// comes from, counted from 0.
func (f *runeFolder) origins(text string) []origin {
	origins := make([]origin, 0, len(text))
	units(text, func(normal []byte, from, to int) {
		for _, r := range string(normal) {
			for range len(f.rune(r)) {
				origins = append(origins, origin{from, to})
			}
		}
	})
	return origins
}

// units calls each for the units of text in order, a letter with the marks
// that combine with it or one character: with the unit in normalisation
// form C, and the characters of text it is, from from up to to.
func units(text string, each func(normal []byte, from, to int)) {
	var it norm.Iter
	it.InitString(norm.NFC, text)
	char, at := 0, 0
	for !it.Done() {
		normal := it.Next()
		next := it.Pos()
		chars := utf8.RuneCountInString(text[at:next])
		each(normal, char, char+chars)
		char, at = char+chars, next
	}
}

// rune returns a character with its letter case folded.
func (f *runeFolder) rune(r rune) string {
	if r < utf8.RuneSelf {
		return asciiFold[r]
	}
	if folded, ok := f.done[r]; ok {
		return folded
	}
	if f.done == nil {
		f.caser, f.done = cases.Fold(), map[rune]string{}
	}
	folded := f.caser.String(string(r))
	f.done[r] = folded
	return folded
}

// asciiFold are the ASCII characters folded.
var asciiFold = func() (table [utf8.RuneSelf]string) {
	for r := range rune(utf8.RuneSelf) {
		table[r] = string(r)
		if r >= 'A' && r <= 'Z' {
			table[r] = string(r + 'a' - 'A')
		}
	}
	return table
}()

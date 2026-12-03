package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	cf "github.com/harleypig/termreader/internal/config"
	fbutils "github.com/harleypig/termreader/internal/fb2text"
)

// The search in the text of the book (issue #175), as the session does it.

// searchSession returns a session with a book of these lines, formatted for
// width, as a reader would show it.
func searchSession(t *testing.T, lines []fbutils.Line, width int, justify, regexp bool) *Session {
	t.Helper()
	rows, err := fbutils.FormatRows(lines, width, justify)
	if err != nil {
		t.Fatal(err)
	}
	return &Session{
		conf:  cf.Config{Justify: justify, SearchRegexp: regexp},
		book:  Book{parsed: lines},
		lines: rows,
	}
}

// The folded text and where each of its bytes comes from: ß is two bytes
// of ss from one character, and a character of two bytes folds to two.
//
// Goes red if the origins count bytes of the text rather than characters,
// or do not follow a fold that is longer than its character.
func TestRuneFolder(t *testing.T) {
	var f runeFolder
	text := "Aß Я"
	if got := f.text(text); got != "ass я" {
		t.Errorf("folded %q = %q, want %q", text, got, "ass я")
	}
	want := []origin{{0, 1}, {1, 2}, {1, 2}, {2, 3}, {3, 4}, {3, 4}}
	if got := f.origins(text); !slices.Equal(got, want) {
		t.Errorf("origins of %q = %v, want %v", text, got, want)
	}
}

// A letter with its accent in one character and the same letter written as
// a letter and a combining mark are found by each other, as plain text; the
// match covers the letter with its mark, and a match after them begins at
// the right character. A regular expression is matched as written (#160).
//
// Goes red if the text or what is typed is not normalised (é and e with a
// combining acute do not find each other), or if the end of a match is
// taken from the first character of a unit (the mark is left out of it).
func TestSearchCombiningMarks(t *testing.T) {
	// written as numbers: the two forms look the same here
	composed, decomposed := "caf"+string(rune(0xe9)), "cafe"+string(rune(0x301))
	s := searchSession(t, paragraphs(composed+" one", decomposed+" two", "q"+string(rune(0x301))+"x"), 40, false, false)
	for _, tt := range []struct {
		name, text string
		line       int
		want       [][2]int
	}{
		{"composed finds composed", composed, 0, [][2]int{{0, 4}}},
		{"composed finds decomposed", composed, 1, [][2]int{{0, 5}}},
		{"decomposed finds composed", decomposed, 0, [][2]int{{0, 4}}},
		{"decomposed finds decomposed", decomposed, 1, [][2]int{{0, 5}}},
		{"capital finds decomposed", "CAF" + string(rune(0xc9)), 1, [][2]int{{0, 5}}},
		{"after the mark", "two", 1, [][2]int{{6, 9}}},
		{"no composed form: the mark goes with the letter", "q", 2, [][2]int{{0, 2}}},
	} {
		m, err := s.newMatcher(tt.text)
		if err != nil {
			t.Fatal(err)
		}
		if got := m.all(tt.line); !slices.Equal(got, tt.want) {
			t.Errorf("%s: %+q in line %d: %v, want %v", tt.name, tt.text, tt.line, got, tt.want)
		}
	}

	// the marks are on the characters: the decomposed word is marked
	// with its mark
	s.Search(composed, false, 0)
	marks := s.SearchMarks(1, 1)
	if len(marks) != 1 || slices.Index(marks[0], true) < 0 {
		t.Fatalf("the marks of the decomposed word: %v", marks)
	}
	row, first := []rune(s.lines[1].Text), slices.Index(marks[0], true)
	if got := string(row[first : first+strings.Count(fmt.Sprint(marks[0]), "true")]); got != decomposed {
		t.Errorf("the marked characters of the row are %+q, want %+q", got, decomposed)
	}

	re := searchSession(t, paragraphs(composed, decomposed), 40, false, true)
	if got := re.Search(composed, false, 0); got.Outcome != SearchWrapped || got.Line != 0 {
		t.Errorf("composed as a regular expression: %+v, want only line 0, gone round", got)
	}
}

// What each character of a row shows: the indent of a paragraph, the
// spaces of justification, the centring of a title, and the spaces where a
// row ends, which are in no row, are no character of the line.
//
// Goes red if an added space is taken for a character of the line, or the
// characters after it are counted wrongly.
func TestRowChars(t *testing.T) {
	text := []rune("one two  three")
	for _, tt := range []struct {
		name string
		row  fbutils.Row
		want []int
	}{
		{"indented", fbutils.Row{Text: "  one", Offset: 0}, []int{-1, -1, 0, 1, 2}},
		{"justified", fbutils.Row{Text: "one   two", Offset: 0}, []int{0, 1, 2, 3, -1, -1, 4, 5, 6}},
		{"after the end of a row", fbutils.Row{Text: "three", Offset: 7}, []int{9, 10, 11, 12, 13}},
		{"centred", fbutils.Row{Text: "  one two", Offset: 0}, []int{-1, -1, 0, 1, 2, 3, 4, 5, 6}},
	} {
		if got := rowChars(tt.row, text); !slices.Equal(got, tt.want) {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}

	// a line that begins with more spaces than the indent: the first row
	// begins at offset 0, and its word after them
	lead := []rune("   one")
	if got, want := rowChars(fbutils.Row{Text: "  one"}, lead), []int{0, 1, 3, 4, 5}; !slices.Equal(got, want) {
		t.Errorf("leading spaces: %v, want %v", got, want)
	}
}

// The search from the last row of the book goes round to the start, and
// backward from the first row round to the end; a book with one match that
// is at the top finds it again, as having gone round.
//
// Goes red if a search from either end of the book finds nothing.
func TestSearchFromTheEnds(t *testing.T) {
	s := searchSession(t, paragraphs("alpha", "beta", "gamma", "alpha again"), 40, false, false)
	if got := s.Search("alpha", false, 3); got.Outcome != SearchWrapped || got.Line != 0 {
		t.Errorf("forward from the last row: %+v, want line 0 gone round", got)
	}
	if got := s.Search("alpha", true, 0); got.Outcome != SearchWrapped || got.Line != 3 {
		t.Errorf("backward from the first row: %+v, want line 3 gone round", got)
	}
	if got := s.Search("gamma", false, 2); got.Outcome != SearchWrapped || got.Line != 2 {
		t.Errorf("the one match at the top: %+v, want line 2 gone round", got)
	}
	if got := s.Search("delta", false, 1); got.Outcome != SearchNotFound {
		t.Errorf("text not in the book: %+v", got)
	}
}

// The characters the parser leaves out of a book - a soft hyphen, a
// zero-width space, a byte order mark - are left out of what is searched
// for as well, so a word copied from elsewhere with them in it is found,
// and the text kept is the text as typed. A text of nothing but them is an
// empty entry (TestSearchOnlyInvisibleIsEmpty); a regular expression keeps
// them (TestSearchRegexpKeepsInvisibleCharacters,
// TestSearchRegexpOnlyInvisibleIsAPattern).
//
// Goes red if what is typed is folded with them in it (fbutils.Invisible
// not applied to the needle): the book never holds them, so nothing would
// be found.
func TestSearchLeavesOutInvisibleCharacters(t *testing.T) {
	s := searchSession(t, paragraphs("one", "a softhyphen here", "three"), 40, false, false)
	// written as numbers, as the characters themselves cannot be seen here
	shy, zwsp, bom := string(rune(0xad)), string(rune(0x200b)), string(rune(0xfeff))
	for _, typed := range []string{"soft" + shy + "hyphen", "soft" + zwsp + "hy" + bom + "phen", "SOFT" + shy + "HYPHEN"} {
		got := s.Search(typed, false, 0)
		if got.Outcome != SearchFound || got.Line != 1 {
			t.Errorf("%+q: %+v, want line 1", typed, got)
		}
		if got.Text != typed {
			t.Errorf("%+q: the text kept is %+q, want it as typed", typed, got.Text)
		}
	}
}

// A plain text of nothing but invisible characters is an empty entry: it
// searches again for the last text, in the way given now, and keeps that
// text; before any search there is nothing to search for again (#160).
//
// Goes red if such a text is taken as text to search for: it replaces the
// last search and finds nothing, with nothing to say after "not found:".
func TestSearchOnlyInvisibleIsEmpty(t *testing.T) {
	s := searchSession(t, paragraphs("one", "two", "one again"), 40, false, false)
	shy, zwsp := string(rune(0xad)), string(rune(0x200b))

	if got := s.Search(shy+zwsp, false, 0); got.Outcome != SearchNone {
		t.Errorf("before any search: %+v, want nothing to search for again", got)
	}

	s.Search("one", false, 0)
	got := s.Search(shy, true, 2)
	if got.Outcome != SearchFound || got.Line != 0 || got.Text != "one" || !got.Backward {
		t.Errorf("after a search for one: %+v, want one again backward, at line 0", got)
	}
	if again := s.SearchAgain(false, 0); again.Text != "one" || !again.Backward {
		t.Errorf("n after it: %+v, want the search for one, backward", again)
	}
}

// A regular expression of nothing but characters the parser leaves out of a
// book is a pattern, used as typed like any other
// (TestSearchRegexpKeepsInvisibleCharacters), not an empty entry: it is told
// as not found and does not search again for the last text. Only the plain
// search takes it as empty (TestSearchOnlyInvisibleIsEmpty, #160).
//
// Goes red if Search takes such a pattern as an empty entry whatever
// readerSearch is (the test of visible without its readerSearch condition):
// it finds "one" again instead of being told as not found.
func TestSearchRegexpOnlyInvisibleIsAPattern(t *testing.T) {
	s := searchSession(t, paragraphs("one", "two", "one again"), 40, false, true)
	// written as a number: the character cannot be seen here
	shy := string(rune(0xad))

	s.Search("one", false, 0)
	if got := s.Search(shy, false, 0); got.Outcome != SearchNotFound || got.Text != shy {
		t.Errorf("a soft hyphen alone as a regular expression: %+v, want not found, as typed", got)
	}
}

// One character is one place: a search for one letter of what a character
// folds to (s of ß, which is ss; f of ﬃ, which is ffi) finds that character
// once, and the matches before and after it are still found (#160).
//
// Goes red if the next match is looked for from the next byte of the folded
// text: the second s of ß is a second match on the same character.
func TestSearchOneMatchForAFoldedCharacter(t *testing.T) {
	s := searchSession(t, paragraphs("Straße s", "eﬃe"), 40, false, false)
	for _, tt := range []struct {
		text string
		line int
		want [][2]int
	}{
		{"s", 0, [][2]int{{0, 1}, {4, 5}, {7, 8}}},
		{"f", 1, [][2]int{{1, 2}}},
		{"ss", 0, [][2]int{{4, 5}}},
		{"e", 1, [][2]int{{0, 1}, {2, 3}}},
	} {
		m, err := s.newMatcher(tt.text)
		if err != nil {
			t.Fatal(err)
		}
		if got := m.all(tt.line); !slices.Equal(got, tt.want) {
			t.Errorf("%q in line %d: %v, want %v", tt.text, tt.line, got, tt.want)
		}
	}
}

// A match in a line that the screen shows in several rows puts the row of
// its beginning at the top, and is marked in every row it is in, the space
// of the break not being in any.
//
// Goes red if the row is taken from the beginning of the line, or the marks
// stop at the end of the first row.
func TestSearchMarksOverRows(t *testing.T) {
	// at 30 columns the first row of the paragraph ends with eeee
	s := searchSession(t, paragraphs("first", "aaaa bbbb cccc dddd eeee ffff gggg"), 30, true, false)
	phrase, row := "EEEE FFFF", 1
	if !strings.HasSuffix(s.lines[1].Text, "eeee") || !strings.HasPrefix(s.lines[2].Text, "ffff") {
		t.Fatalf("the rows are %q", texts(s.lines))
	}

	got := s.Search(phrase, false, 0)
	if got.Outcome != SearchFound || got.Line != row {
		t.Fatalf("Search(%q) = %+v, want line %d", phrase, got, row)
	}
	marks := s.SearchMarks(row, 2)
	marked := func(i int) string {
		var out []rune
		for k, r := range []rune(s.lines[row+i].Text) {
			if marks[i][k] {
				out = append(out, r)
			}
		}
		return string(out)
	}
	if first, second := marked(0), marked(1); first+" "+second != strings.ToLower(phrase) {
		t.Errorf("marked %q and %q, want %q", first, second, phrase)
	}
}

// A regular expression's error names the pattern as typed, without the
// flag that ignores letter case, and the wrong pattern is not kept for n.
//
// Goes red if the error names (?i), or a wrong pattern replaces the last
// search.
func TestSearchBadPattern(t *testing.T) {
	s := searchSession(t, paragraphs("one", "two (a", "three"), 40, false, true)
	s.Search("t", false, 0)
	got := s.Search("(a", false, 0)
	var bad *SearchRegexpError
	if got.Outcome != SearchBadPattern || !errors.As(got.Err, &bad) || got.Err.Error() != "missing closing ): `(a`" {
		t.Fatalf("Search((a) = %+v", got)
	}
	if again := s.SearchAgain(false, 1); again.Outcome != SearchFound || again.Text != "t" || again.Line != 2 {
		t.Errorf("n after a wrong pattern: %+v, want the search before it", again)
	}
}

// Every match of no characters is skipped, also next to one that has
// characters, and a regular expression ignores letter case.
//
// Goes red if an empty match is returned or stops the search.
func TestSearchRegexpEmptyMatches(t *testing.T) {
	s := searchSession(t, paragraphs("xx yy Xx"), 40, false, true)
	m, err := s.newMatcher("x*")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := m.all(0), [][2]int{{0, 2}, {6, 8}}; !slices.Equal(got, want) {
		t.Errorf("x* matches %v, want %v", got, want)
	}
}

// bigBook returns the lines of a book of about size bytes, of paragraphs
// of Latin and Cyrillic words.
func bigBook(size int) []fbutils.Line {
	var lines []fbutils.Line
	total := 0
	for i := 0; total < size; i++ {
		text := fmt.Sprintf("Paragraph %d. The quick brown fox jumps over the lazy dog; Съешь же ещё этих мягких французских булок, да выпей чаю. ", i) + strings.Repeat("Lorem ipsum dolor sit amet. ", 10)
		lines = append(lines, fbutils.Line{Kind: fbutils.Paragraph, Text: text})
		total += len(text)
	}
	return lines
}

// A search that finds nothing in a book of several megabytes is not felt:
// the folding of the book is done once for it, and the search after it is
// a look through folded text. The measurement is logged; the bound is wide,
// so that a slow machine under the race detector does not fail it, and is
// there to catch a search that folds the book every time over and over.
func TestSearchLargeBook(t *testing.T) {
	lines := bigBook(5 << 20)
	s := &Session{book: Book{parsed: lines}, lines: []fbutils.Row{{Line: 0}}}

	start := time.Now()
	if got := s.Search("no such text", false, 0); got.Outcome != SearchNotFound {
		t.Fatalf("Search = %+v", got)
	}
	first := time.Since(start)
	start = time.Now()
	s.Search("", false, 0)
	again := time.Since(start)
	start = time.Now()
	s.Search("БУЛКИ НЕТ", false, 0)
	other := time.Since(start)
	t.Logf("%d lines, about 5 MB: the first search %v, the same again %v, other text %v", len(lines), first, again, other)
	if again > 2*time.Second || other > 2*time.Second {
		t.Errorf("a search after the first took %v and %v", again, other)
	}
}

// BenchmarkSearchNotFound measures a search through a book of 5 MB that
// finds nothing, after the first one has folded the book.
func BenchmarkSearchNotFound(b *testing.B) {
	s := &Session{book: Book{parsed: bigBook(5 << 20)}, lines: []fbutils.Row{{Line: 0}}}
	s.Search("no such text", false, 0)
	for b.Loop() {
		s.Search("", false, 0)
	}
}

// BenchmarkSearchRegexpNotFound is the same with readerSearch = regexp, for
// a pattern of plain words and for one that matches no characters
// everywhere, the slowest kind.
func BenchmarkSearchRegexpNotFound(b *testing.B) {
	for _, pattern := range []string{"no such text", "%*"} {
		b.Run(pattern, func(b *testing.B) {
			s := &Session{conf: cf.Config{SearchRegexp: true}, book: Book{parsed: bigBook(5 << 20)}, lines: []fbutils.Row{{Line: 0}}}
			s.Search(pattern, false, 0)
			for b.Loop() {
				s.Search("", false, 0)
			}
		})
	}
}

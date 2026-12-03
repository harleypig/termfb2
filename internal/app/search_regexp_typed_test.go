package app

import "testing"

// With readerSearch = regexp the pattern is used as typed: the characters
// the parser leaves out of a book (fbutils.Invisible) are left out of a
// plain text that is searched for (TestSearchLeavesOutInvisibleCharacters),
// and not out of a regular expression, where taking one away changes what
// the pattern means (#175).
//
// Goes red if the filter for those characters is applied before the branch
// for a regular expression: the word with a soft hyphen in it is found
// then, and "[" soft hyphen "]" becomes "[]", which is no pattern.
func TestSearchRegexpKeepsInvisibleCharacters(t *testing.T) {
	s := searchSession(t, paragraphs("one", "a softhyphen here", "three"), 40, false, true)
	// written as a number, as the character itself cannot be seen here
	shy := string(rune(0xad))

	for _, typed := range []string{"soft" + shy + "hyphen", "[" + shy + "]"} {
		got := s.Search(typed, false, 0)
		if got.Outcome != SearchNotFound || got.Err != nil {
			t.Errorf("%+q as a regular expression: %+v, want not found: the book holds no soft hyphen", typed, got)
		}
		if got.Text != typed {
			t.Errorf("%+q: the text kept is %+q, want it as typed", typed, got.Text)
		}
	}

	// the same book finds the word without the soft hyphen, so the miss
	// above is the character, not the word
	if got := s.Search("soft"+"hyphen", false, 0); got.Outcome != SearchFound || got.Line != 1 {
		t.Errorf("softhyphen as a regular expression: %+v, want line 1", got)
	}
}

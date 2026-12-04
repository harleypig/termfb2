package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// shy is a soft hyphen, built from its number.
var shy = string(rune(0xad))

// A zero-width space and a byte order mark in a line the program draws -
// a title, a cell of the library, a notice - are drawn as nothing (#160),
// as a soft hyphen is: a terminal may give either a column the program does
// not count. The text of a book has neither: its parsers leave them out.
//
// Goes red if plain lets either through.
func TestZeroWidthSpaceAndByteOrderMarkAreDrawnAsNothing(t *testing.T) {
	zwsp, bom := string(rune(0x200b)), string(rune(0xfeff))
	if got := plain(bom + "zero" + zwsp + "width"); got != "zerowidth" {
		t.Errorf("plain gives %q, want zerowidth", got)
	}
}

// A soft hyphen typed or pasted into a line the program draws is drawn as
// nothing (#160): the program counts it as no cell, and a terminal that
// gives it a column would push the rest of the row into the frame. The
// search keeps it in what was typed, and decides about it itself.
//
// Goes red if plain lets a soft hyphen through to the screen, if the entry
// line or the filter of the library shows one, or if the entry line drops
// it from what the search is given.
func TestSoftHyphenIsDrawnAsNothing(t *testing.T) {
	if got := plain("soft" + shy + "hyphen" + string(rune(27))); got != "softhyphen " {
		t.Errorf("plain gives %q", got)
	}

	s := readerAt(t)
	s.press("/")
	s.typeText("so" + shy + "ft")
	if got := s.bottomText(); got != "/soft" {
		t.Errorf("the entry line is %q, want /soft", got)
	}
	if s.display.search.typed != "so"+shy+"ft" {
		t.Errorf("the search is given %q, want the soft hyphen kept", s.display.search.typed)
	}

	l := openLibrary(t, standardLibrary())
	l.typeText("a" + shy + "b")
	if strings.Contains(strings.Join(l.screen(), "\n"), shy) {
		t.Errorf("the library shows a soft hyphen:\n%s", strings.Join(l.screen(), "\n"))
	}

	// A paste gives the filter the word without it, so a soft hyphen pasted
	// inside a word finds what the word does: the screen alone would not
	// tell, as plain leaves it out of the title of the window either way.
	l = openLibrary(t, standardLibrary())
	l.send(tea.PasteStartMsg{}, tea.PasteMsg{Content: "Ble" + shy + "ak"}, tea.PasteEndMsg{})
	if got := l.display.session.LibraryList(); got.Title != "Book list [Bleak]" || got.Books != 1 {
		t.Errorf("with a soft hyphen in Bleak the filter is %q and finds %d books, want Bleak and 1", got.Title, got.Books)
	}

	// Typed as keys, one character at a time, it is left out the same way
	// (#160 - a soft hyphen typed as a key). Red if libraryTyped hands key
	// text to the filter without plain: the filter holds Ble, the soft
	// hyphen and ak, and finds no book.
	l = openLibrary(t, standardLibrary())
	l.typeText("Ble" + shy + "ak")
	if got := l.display.session.LibraryList(); got.Title != "Book list [Bleak]" || got.Books != 1 {
		t.Errorf("with a soft hyphen typed in Bleak the filter is %q and finds %d books, want Bleak and 1", got.Title, got.Books)
	}
}

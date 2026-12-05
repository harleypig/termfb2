//go:build terminal

package termtest

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// The looks of a book's own styles in a real terminal (#190, step 2): small
// capitals and an underline from a stylesheet and a style attribute, the
// setting off, and the notice of -show-passed-over.

// styleBook writes the test book of a kind of testsupport into dir and
// returns its path.
func styleBook(t *testing.T, dir, kind string) string {
	t.Helper()
	return testsupport.WriteFile(t, filepath.Join(dir, kind+".epub"), testsupport.BuildKind(t, kind).Data)
}

// seenAttrs are the attributes a test can read from the screen: all of them,
// but those the emulator of the Windows console does not keep.
func seenAttrs() int {
	if onWindows {
		return consoleAttrs
	}
	return ^0
}

// checkAttrs fails the test unless every character of text, the first
// place it is on the screen, has the attributes want, of those seen.
func checkAttrs(t *testing.T, s *Session, screen [][]styledCell, what, text string, want int) {
	t.Helper()
	attrs, ok := attrsOf(screen, text)
	if !ok {
		t.Fatalf("%s: %q is not on the screen:\n%s", what, text, strings.Join(s.Screen(), "\n"))
	}
	seen := seenAttrs()
	for i, a := range attrs {
		if a&seen != want&seen {
			t.Errorf("%s: character %d of %q is %s, want %s", what, i, text, attrString(a&seen), attrString(want&seen))
		}
	}
}

// The worked example of #190: the <b> of the letter is small capitals at
// normal weight by its stylesheet (Standard Ebooks' rule), so it is drawn
// in capitals and italic as the letter is, not bold; the <i> inside is
// upright by the stylesheet, so plain. The book's letters are not changed:
// the last book is the same text whatever is drawn.
//
// Goes red if the program reads the book without its styles (the tags'
// looks: "last night" bold and in small letters, "Demeter" italic), or
// draws small capitals as written.
func TestReaderSmallCapitalsFromAStylesheet(t *testing.T) {
	dir := t.TempDir()
	s := Start(t, Options{Cols: 80, Rows: 24, Dir: dir}, styleBook(t, dir, "epub-style-example"))
	s.WaitFor("LAST NIGHT")
	screen := styledLines(s)
	checkAttrs(t, s, screen, "small capitals", "LAST NIGHT", attrItalic)
	checkAttrs(t, s, screen, "upright inside italic", "Demeter", 0)
	checkAttrs(t, s, screen, "the letter", "Dear Mina, the ", attrItalic)
}

// An underline and a line-through from a style attribute on a <span>, as
// WebToEpub writes them, on their words alone.
//
// Goes red if the style attribute is not read, or its stretch is drawn on
// the wrong cells.
func TestReaderUnderlineFromAStyleAttribute(t *testing.T) {
	dir := t.TempDir()
	s := Start(t, Options{Cols: 80, Rows: 24, Dir: dir}, styleBook(t, dir, "epub-style-looks"))
	s.WaitFor("marked")
	screen := styledLines(s)
	const line = "A marked and a gone word."
	attrs, ok := attrsOf(screen, line)
	if !ok {
		t.Fatalf("%q is not on the screen:\n%s", line, strings.Join(s.Screen(), "\n"))
	}
	seen := seenAttrs()
	for i, a := range attrs {
		want := 0
		switch {
		case i >= strings.Index(line, "marked") && i < strings.Index(line, " and"):
			want = attrUnderline
		case i >= strings.Index(line, "gone") && i < strings.Index(line, " word"):
			want = attrStrike
		}
		if a&seen != want&seen {
			t.Errorf("character %d of %q is %s, want %s", i, line, attrString(a&seen), attrString(want&seen))
		}
	}
}

// With readerBookStyles off the same book shows the looks of its tags, as
// before step 2: "last night" bold and in its own letters, "Demeter"
// italic, the letter plain.
//
// Goes red if the program shows the looks of the book's styles whatever
// the setting says.
func TestReaderBookStylesOff(t *testing.T) {
	dir := t.TempDir()
	readerConf(t, dir, "readerBookStyles = off\n")
	s := Start(t, Options{Cols: 80, Rows: 24, Dir: dir}, styleBook(t, dir, "epub-style-example"))
	s.WaitFor("last night")
	screen := styledLines(s)
	checkAttrs(t, s, screen, "bold", "last night", attrBold)
	checkAttrs(t, s, screen, "italic", "Demeter", attrItalic)
	checkAttrs(t, s, screen, "the letter", "Dear Mina, the ", 0)
	if text := strings.Join(s.Screen(), "\n"); strings.Contains(text, "LAST NIGHT") {
		t.Errorf("small capitals are drawn with the setting off:\n%s", text)
	}
}

// -show-passed-over: the book with a missing stylesheet and selectors not
// read says so on the bottom line as it opens, the count first, and the
// line goes with the next key; at 27 columns the count is still there.
// Without the option nothing is said.
//
// Goes red if the option does not reach the reader, if the notice stays
// after a key, or if it is said without the option.
func TestReaderShowPassedOver(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {27, 17}} {
		dir := t.TempDir()
		s := Start(t, Options{Cols: size[0], Rows: size[1], Dir: dir}, "-show-passed-over", styleBook(t, dir, "epub-style-cascade"))
		screen := s.WaitFor("styles: 2 passed over")
		if last := screen[len(screen)-1]; !strings.Contains(last, "styles: 2 passed over") {
			t.Errorf("%dx%d: the notice is not on the bottom line: %q", size[0], size[1], last)
		}
		if size[0] == 80 && !strings.Contains(screen[len(screen)-1], "OEBPS/cascade.css: 2 selectors") {
			t.Errorf("80x24: the bottom line does not name the first part: %q", screen[len(screen)-1])
		}
		s.Press("Down")
		s.WaitGone("passed over")
		s.Quit()
	}

	dir := t.TempDir()
	s := Start(t, Options{Cols: 80, Rows: 24, Dir: dir}, styleBook(t, dir, "epub-style-cascade"))
	screen := s.WaitFor("One two three.")
	if text := strings.Join(screen, "\n"); strings.Contains(text, "passed over") {
		t.Errorf("without the option the reader says:\n%s", text)
	}
}

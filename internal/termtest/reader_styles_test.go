//go:build terminal

package termtest

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/harleypig/termreader/internal/testsupport"
)

// The styles of the text in a real terminal (#191): each kind in its look,
// as the terminal reports the attributes of its cells; a search's mark over
// a style; readerStyles off.

// The attributes of a cell, as the parameters of an escape sequence select
// them.
const (
	attrBold = 1 << iota
	attrDim
	attrItalic
	attrUnderline
	attrReverse
	attrStrike
)

// attrNames names the attributes for a message.
var attrNames = []struct {
	bit  int
	name string
}{{attrBold, "bold"}, {attrDim, "dim"}, {attrItalic, "italic"}, {attrUnderline, "underline"}, {attrReverse, "reverse"}, {attrStrike, "strike"}}

// attrString writes a set of attributes for a message.
func attrString(attrs int) string {
	var words []string
	for _, a := range attrNames {
		if attrs&a.bit != 0 {
			words = append(words, a.name)
		}
	}
	if len(words) == 0 {
		return "plain"
	}
	return strings.Join(words, "+")
}

// consoleAttrs are the attributes the terminal of the tests on Windows
// keeps of a cell (Colours in terminal_windows_test.go): its emulator keeps
// no dim and no struck text, so whether the console host hands those on is
// read from what it writes (consoleSGR).
const consoleAttrs = attrBold | attrItalic | attrUnderline | attrReverse

// styledCell is a character on the screen with its attributes.
type styledCell struct {
	Char  rune
	Attrs int
}

// styledLines returns the lines of the screen with the attributes of every
// character, read from Colours.
func styledLines(s *Session) [][]styledCell {
	s.t.Helper()
	var screen [][]styledCell
	attrs := 0
	for _, line := range strings.Split(strings.TrimRight(s.Colours(), "\n"), "\n") {
		var cells []styledCell
		for len(line) > 0 {
			if strings.HasPrefix(line, "\x1b[") {
				end := strings.IndexByte(line, 'm')
				if end < 0 {
					s.t.Fatalf("an escape sequence that selects nothing: %q", line)
				}
				attrs = applyAttrs(line[2:end], attrs)
				line = line[end+1:]
				continue
			}
			c, size := utf8.DecodeRuneInString(line)
			cells = append(cells, styledCell{Char: c, Attrs: attrs})
			line = line[size:]
		}
		screen = append(screen, cells)
	}
	return screen
}

// applyAttrs applies the parameters of one "select graphic rendition"
// escape sequence to a set of attributes. Colours are skipped.
func applyAttrs(params string, attrs int) int {
	fields := strings.Split(params, ";")
	for i := 0; i < len(fields); i++ {
		n, _ := strconv.Atoi(fields[i])
		switch n {
		case 0:
			attrs = 0
		case 1:
			attrs |= attrBold
		case 2:
			attrs |= attrDim
		case 3:
			attrs |= attrItalic
		case 4:
			attrs |= attrUnderline
		case 7:
			attrs |= attrReverse
		case 9:
			attrs |= attrStrike
		case 22:
			attrs &^= attrBold | attrDim
		case 23:
			attrs &^= attrItalic
		case 24:
			attrs &^= attrUnderline
		case 27:
			attrs &^= attrReverse
		case 29:
			attrs &^= attrStrike
		case 38, 48:
			// a colour of the 256 or of the 16 million: its numbers follow
			if i+1 < len(fields) && fields[i+1] == "5" {
				i += 2
			} else if i+1 < len(fields) && fields[i+1] == "2" {
				i += 4
			}
		}
	}
	return attrs
}

// attrsOf returns the attributes of the characters of the first place text
// is on the screen, one for each character, and false where it is not.
func attrsOf(screen [][]styledCell, text string) ([]int, bool) {
	want := []rune(text)
	for _, line := range screen {
		for x := 0; x+len(want) <= len(line); x++ {
			match := true
			for k, r := range want {
				if line[x+k].Char != r {
					match = false
					break
				}
			}
			if !match {
				continue
			}
			attrs := make([]int, len(want))
			for k := range want {
				attrs[k] = line[x+k].Attrs
			}
			return attrs, true
		}
	}
	return nil, false
}

// looksBook writes an EPUB book with a paragraph for every kind of text,
// the kind's words in its tag, and a long paragraph with a stretch of
// italic that the justified text wraps over two rows. It returns its path.
func looksBook(t *testing.T, dir string) string {
	t.Helper()
	body := "<p>Plain and <em>slanted thought</em> end.</p>\n" +
		"<p>Plain and <b>loud voice</b> end.</p>\n" +
		"<p>Plain and <b><em>loud thought</em></b> end.</p>\n" +
		"<p>Plain and <u>lined words</u> end.</p>\n" +
		"<p>Plain and <s>struck words</s> end.</p>\n" +
		"<p>Plain and <code>fixed words</code> end.</p>\n" +
		"<p>A long paragraph, set to fill its rows: <em>a stretch of slanted words that runs on over the end of a row and into the next one</em> and plain at its end.</p>\n"
	files := []testsupport.File{
		{Name: "mimetype", Content: []byte("application/epub+zip"), Stored: true},
		{Name: "META-INF/container.xml", Content: []byte(testsupport.Container("OEBPS/content.opf"))},
		{Name: "OEBPS/ch1.xhtml", Content: []byte(testsupport.XHTML("Chapter", body))},
		{Name: "OEBPS/content.opf", Content: []byte(testsupport.PackageFile(
			testsupport.OPFMetadata(testsupport.Book{Title: "Styled", Authors: []testsupport.Author{{First: "Jane", Last: "Doe"}}}),
			`    <item id="c1" href="ch1.xhtml" media-type="application/xhtml+xml"/>`+"\n", "",
			`    <itemref idref="c1"/>`+"\n"))},
	}
	return testsupport.WriteFile(t, filepath.Join(dir, "styled.epub"), testsupport.ZipFiles(t, files))
}

// styledKinds are the words of each kind in looksBook with the attributes
// of the default look of the kind (config.DefaultLook).
var styledKinds = []struct {
	kind, words string
	attrs       int
}{
	{"italic", "slanted thought", attrItalic},
	{"bold", "loud voice", attrBold},
	{"bolditalic", "loud thought", attrBold | attrItalic},
	{"underline", "lined words", attrUnderline},
	{"struck", "struck words", attrStrike},
	{"fixed", "fixed words", attrDim},
}

// consoleSGR returns the renditions the console host selected in what it
// wrote (sgrRenditions), so that a test can see whether it hands on an
// attribute its emulator does not keep.
func consoleSGR(s *Session) []string {
	raw, ok := s.term.(interface{ Raw() string })
	if !ok {
		return nil
	}
	return sgrRenditions(raw.Raw())
}

// sgrRenditions returns the parameters of the escape sequences in text that
// select a rendition, one entry for each rendition. The numbers that follow
// 38, 48 or 58 (a colour of the text, the background or the underline:
// "5;n", or "2;r;g;b") are the colour's and not renditions of their own, so
// they are left out: the 2 of "38;2;r;g;b" is no dim, and a 9 among its
// numbers no strike. A colour written with colons ("38:2::r:g:b") is one
// parameter already.
func sgrRenditions(text string) []string {
	var params []string
	for {
		at := strings.Index(text, "\x1b[")
		if at < 0 {
			return params
		}
		text = text[at+2:]
		end := strings.IndexFunc(text, func(r rune) bool { return r < '0' || r > ';' })
		if end < 0 {
			return params
		}
		if text[end] == 'm' {
			fields := strings.Split(text[:end], ";")
			for i := 0; i < len(fields); i++ {
				params = append(params, fields[i])
				switch fields[i] {
				case "38", "48", "58":
					if i+1 < len(fields) {
						switch fields[i+1] {
						case "5":
							i += 2
						case "2":
							i += 4
						}
					}
				}
			}
		}
		text = text[end:]
	}
}

// The renditions of the console host's escape sequences are read without
// the numbers of a colour (#160): goes red if sgrRenditions takes the 2 of
// a 24-bit colour for dim, or one of its numbers for a strike, or if it
// drops a dim or a strike written beside a colour.
func TestSGRRenditionsLeaveColoursOut(t *testing.T) {
	for _, tt := range []struct {
		name, raw string
		want      []string
	}{
		{"24-bit text colour", "\x1b[38;2;2;9;0mx", []string{"38"}},
		{"24-bit background", "\x1b[48;2;9;2;2mx", []string{"48"}},
		{"256-colour text", "\x1b[38;5;2mx", []string{"38"}},
		{"underline colour", "\x1b[58;2;2;2;9mx", []string{"58"}},
		{"dim and strike beside a colour", "\x1b[2;38;2;1;1;1;9mx", []string{"2", "38", "9"}},
		{"colons", "\x1b[38:2::2:9:0;2mx", []string{"38:2::2:9:0", "2"}},
		{"two sequences", "\x1b[0m\x1b[9mx\x1b[Hy", []string{"0", "9"}},
		{"not a rendition", "\x1b[2Jx\x1b[9;2H", nil},
	} {
		if got := sgrRenditions(tt.raw); !slices.Equal(got, tt.want) {
			t.Errorf("%s: sgrRenditions(%q) = %q, want %q", tt.name, tt.raw, got, tt.want)
		}
	}
}

// Each kind in its default look, its words only, the plain words around
// them plain, and a stretch over a justified gap and a row's end italic on
// every character; then a search's mark over a style in reverse video
// alone. On the Windows console the attributes its emulator keeps are read
// from the screen, and dim and strike from what the console host writes.
//
// Goes red if a look is not drawn or drawn on the wrong cells, if the
// space justification adds inside a stretch is plain, or if the mark keeps
// the style under it.
func TestReaderStyles(t *testing.T) {
	dir := t.TempDir()
	readerConf(t, dir, "justify = 1\n")
	s := Start(t, Options{Cols: 60, Rows: 24, Dir: dir}, looksBook(t, dir))
	s.WaitFor("slanted thought")
	screen := styledLines(s)

	seen := consoleAttrs
	if !onWindows {
		seen = ^0
	}
	for _, k := range styledKinds {
		attrs, ok := attrsOf(screen, "and "+k.words+" end")
		if !ok {
			t.Fatalf("%s: %q is not on the screen:\n%s", k.kind, k.words, strings.Join(s.Screen(), "\n"))
		}
		for i, a := range attrs {
			want := 0
			if i >= len("and ") && i < len("and ")+len(k.words) {
				want = k.attrs
			}
			if a&seen != want&seen {
				t.Errorf("%s: character %d of %q is %s, want %s", k.kind, i, "and "+k.words+" end", attrString(a&seen), attrString(want&seen))
			}
		}
	}
	if onWindows {
		params := consoleSGR(s)
		for _, p := range []struct{ param, what string }{{"2", "dim"}, {"9", "strike"}} {
			if !slices.Contains(params, p.param) {
				t.Errorf("the console host writes no %s (SGR %s); it writes %q", p.what, p.param, params)
			}
		}
	}

	// the stretch over justified rows: its words are the italic ones, and
	// on each row every cell from its first italic character to its last
	// is italic, the gaps justification widened included
	var words []string
	for _, line := range screen {
		first, last := -1, -1
		for x, c := range line {
			if c.Attrs&attrItalic != 0 {
				if first < 0 {
					first = x
				}
				last = x
			}
		}
		if first < 0 {
			continue
		}
		var row strings.Builder
		for _, c := range line[first : last+1] {
			row.WriteRune(c.Char)
			if c.Attrs&attrItalic == 0 {
				t.Errorf("a plain %q inside the italic of the row %q", c.Char, string(row.String()))
			}
		}
		words = append(words, strings.Fields(row.String())...)
	}
	want := "slanted thought loud thought a stretch of slanted words that runs on over the end of a row and into the next one"
	if got := strings.Join(words, " "); got != want {
		t.Errorf("the italic words are\n%q\nwant\n%q", got, want)
	}

	// the search's mark over the italic words: reverse video, and nothing
	// of the style
	s.Press("/")
	s.Type("slanted thought")
	s.Press("Enter")
	waitMarked(t, s, 1)
	attrs, _ := attrsOf(styledLines(s), "slanted thought")
	for i, a := range attrs {
		if a&seen != attrReverse {
			t.Errorf("character %d of the match over italic is %s, want reverse", i, attrString(a&seen))
		}
	}
}

// With readerStyles off every character of the text is plain, and with the
// expressive form a kind takes the look it is given.
//
// Goes red if the setting does not reach the display, or if a look the
// setting gives is not drawn.
func TestReaderStylesSetting(t *testing.T) {
	for _, tt := range []struct {
		conf  string
		words string
		attrs int
	}{
		{"readerStyles = off\n", "slanted thought", 0},
		{"readerStyles = off\n", "loud voice", 0},
		{"readerStyles = italic:underline bold:plain\n", "slanted thought", attrUnderline},
		{"readerStyles = italic:underline bold:plain\n", "loud voice", 0},
	} {
		t.Run(fmt.Sprintf("%s %s", strings.TrimSpace(tt.conf), tt.words), func(t *testing.T) {
			dir := t.TempDir()
			readerConf(t, dir, tt.conf)
			s := Start(t, Options{Cols: 60, Rows: 24, Dir: dir}, looksBook(t, dir))
			s.WaitFor(tt.words)
			attrs, _ := attrsOf(styledLines(s), tt.words)
			for i, a := range attrs {
				if a != tt.attrs {
					t.Errorf("character %d of %q is %s, want %s", i, tt.words, attrString(a), attrString(tt.attrs))
				}
			}
		})
	}
}

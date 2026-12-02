//go:build terminal

package termtest

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"

	"github.com/harleypig/termreader/internal/app"
)

// Helpers of the tests for window sizes, resizing, text outside ASCII and
// terminal types (size_test.go, resize_test.go, unicode_test.go and
// termtype_test.go).

// knownBugsEnv makes the tests that are skipped for a known bug run anyway,
// to see whether the bug is still there:
//
//	TERMREADER_KNOWN_BUGS=1 go test -tags terminal ./internal/termtest
//	TERMREADER_KNOWN_BUGS=1 scripts/terminal-tests.sh
const knownBugsEnv = "TERMREADER_KNOWN_BUGS"

// knownBug skips a test that describes how the program should behave but
// does not behave today.
//
//lint:ignore U1000 kept for the next known bug while no test has one
func knownBug(t *testing.T, what string) {
	t.Helper()
	if os.Getenv(knownBugsEnv) == "" {
		t.Skip("known bug: " + what)
	}
}

// cellWidth returns how many terminal cells a line of the screen takes. It
// knows the characters the tests use: East Asian wide characters and emoji
// take two cells, combining marks none, everything else one.
func cellWidth(line string) int {
	width := 0
	for _, r := range line {
		width += runeWidth(r)
	}
	return width
}

func runeWidth(r rune) int {
	switch {
	case unicode.Is(unicode.Mn, r):
		return 0
	case r >= 0x1100 && r <= 0x115F, // Hangul Jamo
		r >= 0x2E80 && r <= 0xA4CF, // CJK, kana, CJK punctuation
		r >= 0xAC00 && r <= 0xD7A3, // Hangul syllables
		r >= 0xF900 && r <= 0xFAFF, // CJK compatibility ideographs
		r >= 0xFF00 && r <= 0xFF60, // fullwidth forms
		r >= 0xFFE0 && r <= 0xFFE6,
		r >= 0x1F300 && r <= 0x1FAFF, // emoji
		r >= 0x20000 && r <= 0x3FFFD: // CJK extensions
		return 2
	}
	return 1
}

// frameProblem tells what is wrong with the frame of the window on a screen
// of cols x rows cells, or returns "" if the frame is complete: the window
// fills the terminal, every line is exactly as wide as the terminal, the
// title line has both corners and no buttons, every other line has the border at
// both ends, and the last line is the bottom border with the keys of the help.
func frameProblem(screen []string, cols, rows int) string {
	if len(screen) != rows {
		return fmt.Sprintf("the screen has %d lines, want %d", len(screen), rows)
	}
	for i, line := range screen {
		if w := cellWidth(line); w != cols {
			return fmt.Sprintf("line %d is %d cells wide, want %d: %q", i, w, cols, line)
		}
		switch {
		case i == 0:
			if !strings.HasPrefix(line, "╔") || !strings.HasSuffix(line, "╗") {
				return fmt.Sprintf("the title line is not ╔...╗: %q", line)
			}
			if strings.Contains(line, "■") || strings.Contains(line, "[_") {
				return fmt.Sprintf("the title line has window buttons: %q", line)
			}
		case i == rows-1:
			if !bottomBorder(line) {
				return fmt.Sprintf("the last line is not the bottom border: %q", line)
			}
		default:
			if !strings.HasPrefix(line, "║") || !strings.HasSuffix(line, "║") {
				return fmt.Sprintf("line %d has no border at both ends: %q", i, line)
			}
		}
	}
	return ""
}

// bottomBorder tells whether a line is the bottom border of a window: the
// corners, and between them the keys of the help and of leaving a view
// (app.KeyHint, #112) and the border after them.
func bottomBorder(line string) bool {
	inner, left := strings.CutPrefix(line, "╚")
	inner, right := strings.CutSuffix(inner, "╝")
	if !left || !right {
		return false
	}
	hint := strings.TrimRight(inner, "═")
	for _, view := range app.KeyViews {
		if hint == app.KeyHint(view) && hint != inner {
			return true
		}
	}
	return false
}

// checkFrame reports an error if the frame on the screen is not complete.
func checkFrame(t *testing.T, screen []string, cols, rows int) {
	t.Helper()
	if problem := frameProblem(screen, cols, rows); problem != "" {
		t.Errorf("the frame is broken at %dx%d: %s\nscreen:\n%s", cols, rows, problem, strings.Join(screen, "\n"))
	}
}

// waitFrame waits until a window with the text in its title fills a terminal
// of cols x rows cells with a complete frame, and returns the screen. It is
// how a test waits for the program to follow a resize.
func (s *Session) waitFrame(title string, cols, rows int) []string {
	s.t.Helper()
	return s.waitFor(fmt.Sprintf("a complete %dx%d frame with %q in the title", cols, rows, title),
		func(screen []string) bool {
			return frameProblem(screen, cols, rows) == "" && strings.Contains(titleOf(screen), title)
		})
}

// tooSmallProblem tells what is wrong with the screen of a terminal of
// cols x rows cells that is too small for the program, or returns "" if it
// shows what it should: nothing of a window, only the notice that names the
// size of the terminal and the size that is needed. In a terminal that is
// too small even for the notice, the beginning of the notice is enough.
func tooSmallProblem(screen []string, cols, rows int) string {
	if len(screen) > rows {
		return fmt.Sprintf("the screen has %d lines, want at most %d", len(screen), rows)
	}
	for i, line := range screen {
		if w := cellWidth(line); w > cols {
			return fmt.Sprintf("line %d is %d cells wide, want at most %d: %q", i, w, cols, line)
		}
	}
	joined := strings.Join(screen, "\n")
	if strings.ContainsAny(joined, "╔║╚═│") {
		return "a part of a window is on the screen"
	}

	// The notice is broken into lines to fit, in the middle of a word if the
	// terminal is narrower than the word, so it is compared without spaces.
	got := strings.Join(strings.Fields(joined), "")
	want := strings.ReplaceAll(app.TooSmallMessage(cols, rows), " ", "")
	if got == "" || !strings.HasPrefix(want, got) {
		return fmt.Sprintf("the screen does not show the notice %q", app.TooSmallMessage(cols, rows))
	}
	if cols >= 20 && rows >= 5 && got != want {
		return fmt.Sprintf("the notice is not complete, want %q", app.TooSmallMessage(cols, rows))
	}
	return ""
}

// waitTooSmall waits until the screen of a terminal of cols x rows cells,
// which is too small for the program, shows the notice about that and
// nothing else (see tooSmallProblem). It returns the screen.
func (s *Session) waitTooSmall(cols, rows int) []string {
	s.t.Helper()
	return s.waitFor(fmt.Sprintf("the notice that a terminal of %dx%d is too small", cols, rows),
		func(screen []string) bool {
			return tooSmallProblem(screen, cols, rows) == ""
		})
}

// checkNoCrash reports an error if the standard error of the program shows
// that it crashed.
func (s *Session) checkNoCrash() {
	s.t.Helper()
	if stderr := s.Stderr(); strings.Contains(stderr, "panic") || strings.Contains(stderr, "goroutine ") {
		s.t.Errorf("the program crashed:\n%s", stderr)
	}
}

// checkNoUI reports an error if anything of the UI is on the screen.
func (s *Session) checkNoUI() {
	s.t.Helper()
	if screen := strings.Join(s.Screen(), "\n"); strings.ContainsAny(screen, "╔║╚") {
		s.t.Errorf("the UI is on the screen:\n%s", screen)
	}
}

// cut returns the first n characters of a line without trailing spaces: what
// is left of a line of text in a window that is n characters wide.
func cut(line string, n int) string {
	runes := []rune(line)
	if len(runes) > n {
		runes = runes[:n]
	}
	return strings.TrimRight(string(runes), " ")
}

// words returns the text of the lines as one line with single spaces, to
// compare text whatever way it was wrapped and justified.
func words(lines []string) string {
	return strings.Join(strings.Fields(strings.Join(lines, " ")), " ")
}

// bookSource is a small book that a test writes itself.
type bookSource struct {
	First, Last string   // the author
	Title       string   // the title of the book in its description
	Heading     string   // the title at the top of the text
	Paragraphs  []string // the text
}

// writeBook writes the book as a UTF-8 FB2 file into dir and returns its
// path.
func writeBook(t *testing.T, dir, name string, book bookSource) string {
	t.Helper()
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<FictionBook xmlns="http://www.gribuser.ru/xml/fictionbook/2.0">` + "\n")
	fmt.Fprintf(&b, "<description><title-info><genre>prose</genre><author><first-name>%s</first-name><last-name>%s</last-name></author><book-title>%s</book-title><lang>en</lang></title-info></description>\n",
		html.EscapeString(book.First), html.EscapeString(book.Last), html.EscapeString(book.Title))
	fmt.Fprintf(&b, "<body><title><p>%s</p></title><section>\n", html.EscapeString(book.Heading))
	for _, p := range book.Paragraphs {
		fmt.Fprintf(&b, "<p>%s</p>\n", html.EscapeString(p))
	}
	b.WriteString("</section></body></FictionBook>\n")

	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// windows1251 encodes a UTF-8 FB2 book as windows-1251 and changes its XML
// declaration to say so. It knows ASCII and the Russian letters.
func windows1251(t *testing.T, book []byte) []byte {
	t.Helper()
	const utf8Decl, cp1251Decl = `encoding="UTF-8"`, `encoding="windows-1251"`
	text := string(book)
	if !strings.Contains(text, utf8Decl) {
		t.Fatalf("the book does not declare %s", utf8Decl)
	}
	text = strings.Replace(text, utf8Decl, cp1251Decl, 1)

	out := make([]byte, 0, len(text))
	for _, r := range text {
		switch {
		case r < 0x80:
			out = append(out, byte(r))
		case r >= 'А' && r <= 'я':
			out = append(out, byte(r-'А')+0xC0)
		case r == 'Ё':
			out = append(out, 0xA8)
		case r == 'ё':
			out = append(out, 0xB8)
		default:
			t.Fatalf("no windows-1251 code for %q in this helper", r)
		}
	}
	return out
}

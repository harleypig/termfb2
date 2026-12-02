package tui

import (
	"strings"
	"testing"
)

// The line at the top of the reader as the setting has it (readerTopLine,
// issue #165), drawn in the frame.

// A line of several parts that is too long for the window is cut at its
// right end, as the default line is: the last part gives way first.
func TestTopLineCutToTheWindow(t *testing.T) {
	s := openBook(t, bookOptions{
		cols: 30, rows: 17, first: "Ann", last: "Bee", title: "A Title Long Enough",
		paragraphs: []string{"One.", "Two."},
		conf:       "readerTopLine = %{title} | %{percent}%% | %{author}\n",
	})
	if got, want := s.screen()[0], "╔A Title Long Enough | 100...╗"; got != want {
		t.Errorf("the top line is %q, want %q", got, want)
	}

	s = openBook(t, bookOptions{
		cols: 30, rows: 17, first: "Ann", last: "Bee", title: "A Title Long Enough",
		paragraphs: []string{"One.", "Two."},
		conf:       "readerTopLine = pages percent author title\n",
	})
	if got, want := s.screen()[0], "╔[1/1] [100%] A.Bee - A Ti...╗"; got != want {
		t.Errorf("the top line is %q, want %q", got, want)
	}
}

// A control character in a book's title or author does not reach the
// terminal through a pattern: the line is made plain as the default is. An
// FB2 file cannot hold ESC, but it can hold the one-character CSI, U+009B,
// which a terminal reads as ESC [.
func TestTopLinePatternKeepsControlCharacters(t *testing.T) {
	s := openBook(t, bookOptions{
		cols: 60, rows: 17, first: "Ann", last: "B\u009b31mee", title: "C\u009b2J\u0085x",
		paragraphs: []string{"One.", "Two."},
		conf:       "readerTopLine = <%{title}> %(by %{author}%)\n",
	})
	content := s.display.View().Content
	if strings.ContainsAny(content, "\u009b\u0085") {
		t.Errorf("a control character of the book reaches the terminal: %q", s.screen()[0])
	}
	if top := s.screen()[0]; !strings.HasPrefix(top, "╔<C") || !strings.Contains(top, "by A.B") {
		t.Errorf("the top line is %q, want the title and the author in the pattern", top)
	}
}

package tui

import (
	"strings"
	"testing"
	"unicode"

	"github.com/charmbracelet/x/ansi"
	"github.com/harleypig/termreader/internal/app"
	cf "github.com/harleypig/termreader/internal/config"
	"github.com/harleypig/termreader/internal/fb2text"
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
// terminal through a pattern: the line is made plain as the default is. The
// book's description is given as it is, since the reader of an FB2 file
// already leaves most such characters out, and so would hide the check.
func TestTopLinePatternKeepsControlCharacters(t *testing.T) {
	conf := &cf.Config{}
	if err := conf.SetOption("readerTopLine=<%{title}> %(by %{author}%)"); err != nil {
		t.Fatal(err)
	}
	info := fb2text.BookInfo{FirstName: "Ann", LastName: "B\x1b[31mee", Title: "C\x07\u009b2J\tx"}
	title := app.ReaderTopLine(conf.TopLine, 0, 10, 20, info)
	if !strings.Contains(title, "\x1b") {
		t.Fatalf("the line %q lost the escape before it was drawn; the test checks nothing", title)
	}

	screen := newCanvas(60, 3, ansi.WcWidth, nil)
	screen.window(0, 0, 60, 3, title, frameOnTop, false)
	top, _, _ := strings.Cut(screen.String(), "\n")
	if strings.ContainsFunc(top, unicode.IsControl) {
		t.Errorf("a control character of the book reaches the terminal: %q", top)
	}
	if want := "╔<C  2J x> by A.B [31mee"; !strings.HasPrefix(top, want) {
		t.Errorf("the top line is %q, want it to begin %q", top, want)
	}
}

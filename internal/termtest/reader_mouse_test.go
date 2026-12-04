//go:build terminal

package termtest

import (
	"encoding/base64"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/harleypig/termreader/internal/app"
	"github.com/harleypig/termreader/internal/fb2text"
)

// The reader that leaves the mouse to the terminal, readerMouse = select,
// and the copy key (issue #147).

// waitMouseButton waits until tmux says whether the program asks the
// terminal for clicks and the wheel ("1"), as Bubble Tea does (mode 1002),
// or not ("0"); where names the view for the failure. On Windows it does
// nothing: the console has no such state to ask for.
func waitMouseButton(s *Session, where, want string) {
	s.t.Helper()
	if runtime.GOOS == "windows" {
		return
	}
	deadline := time.Now().Add(waitTimeout)
	for {
		got, err := terminalFlag(s.term, "mouse_button_flag")
		if err != nil {
			s.t.Fatal(err)
		}
		if got == want {
			return
		}
		if time.Now().After(deadline) {
			s.t.Errorf("in %s mouse_button_flag = %s, want %s", where, got, want)
			return
		}
		time.Sleep(pollInterval)
	}
}

// With readerMouse = select the program does not ask for the mouse while
// the reader is shown, and asks for it in the library. A click the
// terminal still reports turns no page; the arrow keys, which a terminal
// with alternate scroll sends for the wheel, scroll.
func TestReaderMouseSelects(t *testing.T) {
	r := openReader(t, "reader-long.fb2", readerOptions{Conf: "readerMouse = select\n"})
	mouseButton := func(where, want string) {
		t.Helper()
		waitMouseButton(r.Session, where, want)
	}

	mouseButton("the reader", "0")
	// two clicks in the bottom band, which would turn two pages
	readerMouse(r.Session, 0, 40, 23)
	readerMouse(r.Session, 0, 40, 24)
	r.Press("Down", "Down", "Down")
	r.WaitAt(3)
	r.Press("Up")
	r.WaitAt(2)

	r.Press("F2")
	r.WaitFor("Book list")
	mouseButton("the library", "1")
	r.Press("Escape")
	r.WaitAt(2)
	mouseButton("the reader again", "0")

	// the help tells of a plain drag
	r.Press("F1")
	screen := r.WaitTitle("Keys: Reader")
	text := strings.Join(screen, "\n")
	if !strings.Contains(text, "Drag") || strings.Contains(text, "Shift+drag") || strings.Contains(text, "top/bottom rows") {
		t.Errorf("the help of the reader that leaves the mouse is\n%s", text)
	}
	if !strings.Contains(text, "copy the text on the screen") {
		t.Errorf("the help does not tell of the copy key:\n%s", text)
	}
}

// c writes one OSC 52 sequence to the terminal, whose text is the lines of
// the book on the screen: no frame, and a paragraph that the reader wraps
// into several rows is one line. readerMouse given with -o.
func TestReaderCopyKeyWritesTheClipboard(t *testing.T) {
	dir := t.TempDir()
	book := Book(t, dir, "english.fb2")
	s := StartProgram(t, ShellOptions{Options: Options{Dir: dir}}, binary, "-o", "readerMouse=select", book)
	s.WaitTitle(sampleTitle)

	// a paragraph of the first page that takes more than one row
	_, parsed, err := fb2text.ParseBook(book, true)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := fb2text.FormatRows(parsed, 78, false)
	if err != nil {
		t.Fatal(err)
	}
	// the 22 rows of the first page, and none of it goes on below them
	wrapped := ""
	for i := 1; i < 22 && wrapped == ""; i++ {
		if rows[i].Line == rows[i-1].Line && rows[i].Text != "" && rows[22].Line != rows[i].Line {
			wrapped = parsed[rows[i].Line].Text
		}
	}
	if wrapped == "" {
		t.Fatal("english.fb2 has no wrapped paragraph on its first page")
	}

	const start = clipboardStart
	before := strings.Count(s.RawSoFar(), start)
	s.Press("c")
	s.WaitFor("sent to the clipboard")
	// the notice can be on the screen before the sequence written ahead of
	// it is in the file of RawSoFar (RawUntil)
	raw := s.RawUntil(clipboardDone(before))
	if n := strings.Count(raw, start) - before; n != 1 {
		t.Fatalf("c wrote %d clipboard sequences, want 1", n)
	}
	sequence := raw[strings.LastIndex(raw, start)+len(start):]
	end := strings.IndexAny(sequence, "\a\x1b")
	if end < 0 {
		t.Fatalf("the clipboard sequence does not end: %q", sequence)
	}
	data, err := base64.StdEncoding.DecodeString(sequence[:end])
	if err != nil {
		t.Fatalf("the clipboard sequence holds no base64: %q: %v", sequence[:end], err)
	}
	copied := string(data)
	t.Logf("copied:\n%s", copied)

	if strings.ContainsAny(copied, "║═╔╗╚╝│─") {
		t.Errorf("the copied text holds frame characters:\n%s", copied)
	}
	found := false
	for _, line := range strings.Split(copied, "\n") {
		found = found || line == strings.TrimSpace(wrapped)
	}
	if !found {
		t.Errorf("the copied text does not hold the wrapped paragraph as one line %q:\n%s", wrapped, copied)
	}

	// the next key takes the notice back
	s.Press("Down")
	waitBottomLine(s.Session, "╚", app.KeyHint(app.ViewReader)+"═")
	s.Press("C-q", "C-q")
	if code := s.WaitExit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	s.ExpectTerminalGivenBack()
}

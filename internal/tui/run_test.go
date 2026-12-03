package tui

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/harleypig/termreader/internal/app"
	"github.com/harleypig/termreader/internal/common"
)

// screenBuffer takes what is written to the terminal of a test. Bubble Tea
// writes from a goroutine of its own.
type screenBuffer struct {
	mu      sync.Mutex
	written bytes.Buffer
}

func (b *screenBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.written.Write(p)
}

func (b *screenBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.written.String()
}

// withTerminal makes Run take, instead of the terminal of the test process,
// one that sends the input and has this size, and returns what Run writes to
// it. A terminal that is no terminal is enough for Bubble Tea: it then leaves
// alone what only a terminal has, and draws and reads all the same.
//
// The terminal is an xterm, whatever TERM the test runs with: what Bubble
// Tea writes depends on it, and lastScreen must know every sequence it gets.
func withTerminal(t *testing.T, input string, cols, rows int) *screenBuffer {
	t.Helper()
	t.Setenv("TERM", "xterm-256color")
	screen := &screenBuffer{}
	old := openTerminal
	openTerminal = func() (*terminal, error) {
		return &terminal{in: strings.NewReader(input), out: screen, width: cols, height: rows}, nil
	}
	t.Cleanup(func() { openTerminal = old })
	return screen
}

// What a terminal is sent to switch to the alternate screen, where the UI
// is drawn, and to leave it again; to hide the cursor and to show it; to
// report the mouse and to stop that.
const (
	enterUI    = "\x1b[?1049h"
	leaveUI    = "\x1b[?1049l"
	hideCursor = "\x1b[?25l"
	showCursor = "\x1b[?25h"
	mouseOn    = "\x1b[?1002h"
	mouseOff   = "\x1b[?1002l"
)

// Run shows the book, follows the keys, ends with Ctrl+Q twice, and has
// saved the place in the book when it returns. The terminal is given back.
func TestRunShowsTheBookAndSavesThePlace(t *testing.T) {
	conf, session, book := newSession(t, bookOptions{})
	// three lines down, a page down, one line up, and out
	screen := withTerminal(t, "jjj \x1b[A\x11\x11", 80, 24)

	if err := Run(conf, session, book); err != nil {
		t.Fatalf("Run: %v", err)
	}

	const line = 3 + 21 - 1
	if saved := conf.ReadLastFileInfo(); saved.File != book.FileName || saved.Position != line || saved.Length != longBookLines {
		t.Errorf("the last file is %+v, want %s at line %d of %d", saved, book.FileName, line, longBookLines)
	}
	if got := session.LastFileInfo(); got.Position != line {
		t.Errorf("the session is at line %d, want %d", got.Position, line)
	}
	// the book is in the library
	if entries, err := os.ReadDir(filepath.Join(conf.Dir(), "book.db", "books")); err != nil || len(entries) != 1 {
		t.Errorf("the library has %d records (%v), want one", len(entries), err)
	}

	written := screen.String()
	// each of these is written whole, when the mode is set
	for _, want := range []string{enterUI, hideCursor, mouseOn} {
		if !strings.Contains(written, want) {
			t.Errorf("%q was not written to the terminal", want)
		}
	}
	// The screen is drawn a number of times a second, not after every key,
	// and these keys come all at once. What is sure to be drawn is the
	// screen after the last one: Bubble Tea draws it as the program ends.
	// It is read from the screen the terminal shows, not from what was
	// written (see lastScreen).
	if shown, ok := lastScreen(written, 80, 24); ok {
		// the title as the reader shows it, worked out here: the percentage
		// is the share of the lines up to the top one, rounded down
		title := fmt.Sprintf("[%d%%] [%d/%d] J.Doe - The Long Sample", (line+1)*100/longBookLines, line+1, longBookLines)
		want := []string{frameTopLeft + title + frameHorizontal}
		// the 22 rows inside the frame: the text from the line saved, which
		// is paragraph line+1
		for n := line; n < line+22; n++ {
			want = append(want, fmt.Sprintf("%s  Paragraph %03d of the long book.", frameVertical, n+1))
		}
		for i, prefix := range want {
			if !strings.HasPrefix(shown[i], prefix) {
				t.Errorf("row %d of the last screen is %q, want it to begin with %q\nthe screen:\n%s",
					i, shown[i], prefix, strings.Join(shown, "\n"))
			}
		}
	} else {
		t.Error("the alternate screen was not left: there is no last screen to read")
	}
	// given back, in this order: whatever follows the alternate screen is
	// what the shell shows
	for _, pair := range [][2]string{{enterUI, leaveUI}, {hideCursor, showCursor}, {mouseOn, mouseOff}} {
		on, off := strings.Index(written, pair[0]), strings.LastIndex(written, pair[1])
		if off < 0 || off < on {
			t.Errorf("%q is not taken back with %q at the end", pair[0], pair[1])
		}
	}
	if end := written[strings.LastIndex(written, leaveUI)+len(leaveUI):]; strings.ContainsAny(end, frameTopLeft+frameVertical+"P") {
		t.Errorf("something of the UI was written after the alternate screen was left: %q", end)
	}
}

// One Ctrl+Q does not end Run: the input ends without a second one, and Run
// goes on until it is asked to stop.
func TestRunNeedsCtrlQTwice(t *testing.T) {
	conf, session, book := newSession(t, bookOptions{})
	in, keys := io.Pipe()
	screen := &screenBuffer{}
	old := openTerminal
	openTerminal = func() (*terminal, error) {
		return &terminal{in: in, out: screen, width: 80, height: 24}, nil
	}
	t.Cleanup(func() { openTerminal = old })

	// A failure must not hang the test: a write blocks while nothing reads
	// the keys, and Run goes on while it gets none. After ctrlQTimeout the
	// keys are closed, which ends a blocked write with an error and the
	// input of Run.
	const ctrlQTimeout = 20 * time.Second
	watchdog := time.AfterFunc(ctrlQTimeout, func() {
		keys.CloseWithError(fmt.Errorf("the test took longer than %v", ctrlQTimeout))
	})
	defer watchdog.Stop()

	done := make(chan error, 1)
	go func() { done <- Run(conf, session, book) }()

	// Ctrl+Q, a key, Ctrl+Q: not two in a row. Each write returns when the
	// reader has taken it.
	for _, key := range []string{"\x11", "j", "\x11"} {
		if _, err := keys.Write([]byte(key)); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case err := <-done:
		t.Fatalf("Run returned (%v) although Ctrl+Q was not pressed twice in a row", err)
	default:
	}

	if _, err := keys.Write([]byte("\x11")); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run: %v", err)
		}
	case <-time.After(ctrlQTimeout):
		t.Fatalf("Run did not return %v after the second Ctrl+Q in a row", ctrlQTimeout)
	}
	keys.Close()
	if saved := conf.ReadLastFileInfo(); saved.Position != 1 {
		t.Errorf("the last file is at line %d, want 1", saved.Position)
	}
}

// A terminal that is too small is no reason not to start: the notice is
// shown, and the place in the book is saved as it was.
func TestRunInATerminalThatIsTooSmall(t *testing.T) {
	conf, session, book := newSession(t, bookOptions{})
	screen := withTerminal(t, "jj \x11\x11", 20, 10)

	if err := Run(conf, session, book); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if saved := conf.ReadLastFileInfo(); saved.File != book.FileName || saved.Position != 0 || saved.Length <= 0 {
		t.Errorf("the last file is %+v, want %s at line 0", saved, book.FileName)
	}
	// The notice is read from the screen the terminal shows (see
	// lastScreen); that no frame was ever drawn, from all that was written.
	written := screen.String()
	if shown, ok := lastScreen(written, 20, 10); !ok || !strings.Contains(strings.Join(shown, "\n"), "Terminal too small:") {
		t.Errorf("the notice is not on the screen:\n%s", strings.Join(shown, "\n"))
	}
	if strings.Contains(written, frameTopLeft) {
		t.Errorf("the frame was written to the terminal: %q", written)
	}
}

// Without a terminal Run returns an error that says why, and nothing has
// changed: not the session, not what is saved.
func TestRunWithoutTerminal(t *testing.T) {
	old := openTerminal
	openTerminal = func() (*terminal, error) {
		return nil, errors.New("no terminal to draw on (cannot open /dev/tty)")
	}
	t.Cleanup(func() { openTerminal = old })

	conf, _, book := newSession(t, bookOptions{})
	// The session as main hands it over: another book was open the last
	// time, and this one is the book to show.
	if err := os.WriteFile(filepath.Join(conf.Dir(), common.LASTFILE), []byte("previous.fb2\n7\n70\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	session := app.NewSession(conf)
	session.ChooseBook(book.FileName)
	before := session.LastFileInfo()

	err := Run(conf, session, book)

	if !errors.Is(err, app.ErrNoTerminal) {
		t.Errorf("error = %v, want app.ErrNoTerminal", err)
	}
	if got, want := err.Error(), "cannot start the terminal UI: no terminal to draw on (cannot open /dev/tty)"; got != want {
		t.Errorf("message = %q, want %q", got, want)
	}
	if got := session.LastFileInfo(); !reflect.DeepEqual(got, before) || session.BookLine(0) != "" {
		t.Errorf("the session was changed: it would save %+v, want %+v; its first line is %q, want no lines",
			got, before, session.BookLine(0))
	}
	if saved := conf.ReadLastFileInfo(); saved.File != "previous.fb2" || saved.Position != 7 || saved.Length != 70 {
		t.Errorf("the last file was changed: %+v", saved)
	}
}

// A book that cannot be shown is an error, nothing is saved, and the
// terminal is not touched: not one byte is written to it.
func TestRunWithABookThatCannotBeShown(t *testing.T) {
	conf, session, book := newSession(t, bookOptions{})
	screen := withTerminal(t, "\x11\x11", 80, 24)

	// a book without text: what a parser that found nothing would hand on
	empty := &app.Book{FileName: book.FileName, Info: book.Info}
	err := Run(conf, session, empty)

	if err == nil || !strings.Contains(err.Error(), "cannot open book "+book.FileName) {
		t.Errorf("error = %v, want one that says the book cannot be opened", err)
	}
	if errors.Is(err, app.ErrNoTerminal) {
		t.Errorf("error = %v: it is not the terminal that is missing", err)
	}
	if written := screen.String(); written != "" {
		t.Errorf("%d bytes were written to the terminal: %q", len(written), written)
	}
	if _, err := os.Stat(filepath.Join(conf.Dir(), common.LASTFILE)); err == nil {
		t.Errorf("a last file was written although no book was shown")
	}
	if entries, _ := os.ReadDir(filepath.Join(conf.Dir(), "book.db", "books")); len(entries) != 0 {
		t.Errorf("the library has %d records although no book was shown", len(entries))
	}
}

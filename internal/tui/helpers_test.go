package tui

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/harleypig/termreader/internal/app"
	"github.com/harleypig/termreader/internal/common"
	cf "github.com/harleypig/termreader/internal/config"
	"github.com/harleypig/termreader/internal/fb2text"
	"github.com/harleypig/termreader/internal/testsupport"
)

// The display is tested without a terminal: its Update is given the messages
// Bubble Tea would give it, and its View is read as the text it is.

// bookOptions describe the book of a test and how it is opened.
type bookOptions struct {
	// cols and rows are the size of the terminal; 80x24 if zero.
	cols, rows int
	// conf is the text of the configuration file; none is written if empty.
	conf string
	// first, last and title describe the book; Jane Doe's The Long Sample
	// if empty.
	first, last, title string
	// paragraphs is the text of the book. Without any the book has
	// longBookParagraphs paragraphs of one line each.
	paragraphs []string
	// file is the name of the file of the book in the directory of the
	// test; book.fb2 if empty.
	file string

	// records are the records the library has before the program starts.
	// The FilePath of a record is the name of a file in the directory of
	// the test; the book of the test is book.fb2.
	records []common.BookRecord
	// others are more book files in the directory of the test, for the
	// records that are to be opened.
	others []bookOptions
	// gone are the files of records that are not written: books whose file
	// is gone. Every other record has a file, which is empty if others does
	// not give it a book: it is there, and cannot be opened.
	gone []string
	// cut is set for a book whose file ends in the middle of a paragraph
	// after the paragraphs: a damaged book (issue #117).
	cut bool
	// fb2 is the whole file of the book, in the place of the one made of
	// the fields above but file (issue #166: books with sections).
	fb2 []byte
}

// endMarker is what the reader shows below the last line of a book with
// readerEndMark at its default, written out here rather than taken from
// the settings, so that a change of the default text turns these tests red.
const endMarker = "--- END OF FILE ---"

// The book most tests read: longBookParagraphs paragraphs that fit into one
// line at any width. Its section begins the book, so no empty line is shown
// for it. A place in it is easy to see and several pages fit.
const (
	longBookParagraphs = 120
	longBookLines      = longBookParagraphs
)

// shown is a display that shows a book, as Run starts it, together with what
// a test expects of it.
type shown struct {
	t *testing.T
	// display is the display after the last message.
	display display
	session *app.Session
	conf    *cf.Config
	// path is the file of the book.
	path string
	// lines is the text of the book, formatted here for the width of the
	// reader, and info its description. Formatted apart from the program,
	// so that wantAt checks the display against something it did not make
	// itself, and with no space between paragraphs and no margin: the rows
	// of a reader with readerParagraphSpace or readerMargin are not these
	// lines, and wantAt refuses such a reader.
	lines []string
	info  fb2text.BookInfo
	// waits are the times the timers of the save while reading were
	// started for. A timer gives its message at once when its command is
	// run, and the tests send that message themselves.
	waits []time.Duration
}

// writeBook writes a UTF-8 FB2 book and returns its path.
func writeBook(t *testing.T, dir string, o bookOptions) string {
	t.Helper()
	if o.title == "" {
		o.first, o.last, o.title = "Jane", "Doe", "The Long Sample"
	}
	if o.paragraphs == nil {
		for i := 1; i <= longBookParagraphs; i++ {
			o.paragraphs = append(o.paragraphs, fmt.Sprintf("Paragraph %03d of the long book.", i))
		}
	}

	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<FictionBook xmlns="http://www.gribuser.ru/xml/fictionbook/2.0">` + "\n")
	fmt.Fprintf(&b, "<description><title-info><genre>prose</genre><author><first-name>%s</first-name><last-name>%s</last-name></author><book-title>%s</book-title><lang>en</lang></title-info></description>\n",
		html.EscapeString(o.first), html.EscapeString(o.last), html.EscapeString(o.title))
	b.WriteString("<body><section>\n")
	for _, p := range o.paragraphs {
		fmt.Fprintf(&b, "<p>%s</p>\n", html.EscapeString(p))
	}
	if o.cut {
		b.WriteString("<p>The file ends in the mid")
	} else {
		b.WriteString("</section></body></FictionBook>\n")
	}

	if o.file == "" {
		o.file = "book.fb2"
	}
	data := []byte(b.String())
	if o.fb2 != nil {
		data = o.fb2
	}
	path := filepath.Join(dir, o.file)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// writeRecords writes the records of a library into the directory of the
// settings, as the library keeps them: a file for every book. A record gets
// what the tests do not care to set: an ID, the day it was added, the
// language en, and the 63 lines of a book that is neither long nor short.
func writeRecords(t *testing.T, dir, confDir string, records []common.BookRecord) {
	t.Helper()
	if len(records) == 0 {
		return
	}
	books := filepath.Join(confDir, "book.db", "books")
	if err := os.MkdirAll(books, 0o755); err != nil {
		t.Fatal(err)
	}
	for i, record := range records {
		record.Id = fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1)
		record.FilePath = filepath.Join(dir, record.FilePath)
		if record.Language == "" {
			record.Language = "en"
		}
		if record.Added == "" {
			record.Added = "2020-01-01T00:00:00Z"
		}
		if record.LineTotal == 0 {
			record.LineTotal = 63
		}
		data, err := json.MarshalIndent(record, "", "\t")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(books, record.Id+".json"), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// newSession returns the session main hands to the display, for a book in a
// new directory, and the book as main read it.
func newSession(t *testing.T, o bookOptions) (conf *cf.Config, session *app.Session, book *app.Book) {
	t.Helper()
	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf")
	if err := os.MkdirAll(confDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if o.conf != "" {
		if err := os.WriteFile(filepath.Join(confDir, "termreader.conf"), []byte(o.conf), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	writeRecords(t, dir, confDir, o.records)
	for _, record := range o.records {
		if !slices.Contains(o.gone, record.FilePath) {
			if err := os.WriteFile(filepath.Join(dir, record.FilePath), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, other := range o.others {
		writeBook(t, dir, other)
	}

	conf, err := cf.InitConfigIn(confDir)
	if err != nil {
		t.Fatal(err)
	}
	unspaced(conf)
	path := writeBook(t, dir, o)
	// The records above have no stamp of their book's file, as those of
	// v0.8.0 had, so a book file newer than its record is one that has
	// changed since (issue #173): the library would not show it read to its
	// end, and a place of only a line would be told to be a guess. Written
	// after the records, a book file is newer whenever the two writes fall
	// in two ticks of the file system's clock, which a slow run (-race)
	// makes likely. Every book file is made older than the records here.
	aged := time.Now().Add(-time.Hour)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Type().IsRegular() {
			if err := os.Chtimes(filepath.Join(dir, e.Name()), aged, aged); err != nil {
				t.Fatal(err)
			}
		}
	}

	session = app.NewSession(conf)
	book, err = app.ReadBookLooks(session.ChooseBook(path), conf.BookStyles.Looks())
	if err != nil {
		t.Fatal(err)
	}
	if err := session.OpenLibrary(); err != nil {
		t.Fatal(err)
	}
	return conf, session, book
}

// unspaced sets readerParagraphSpace and readerMargin to 0, the look of the
// reader before they were known (#187), where the settings file does not
// set them: the tests that pin a screen pin it for that look.
func unspaced(conf *cf.Config) {
	for _, s := range conf.Settings() {
		if s.Source != cf.SourceDefault {
			continue
		}
		switch s.Name {
		case "readerParagraphSpace":
			conf.ParagraphSpace = 0
		case "readerMargin":
			conf.Margin = 0
		}
	}
}

// openBook opens a book in a display the way Run does.
func openBook(t *testing.T, o bookOptions) *shown {
	t.Helper()
	if o.cols == 0 {
		o.cols, o.rows = 80, 24
	}

	s := &shown{t: t}
	var book *app.Book
	s.conf, s.session, book = newSession(t, o)
	s.path = book.FileName

	var err error
	if s.display, err = startDisplay(s.conf, s.session, book, o.cols, o.rows); err != nil {
		t.Fatal(err)
	}
	timer := saveTimer
	t.Cleanup(func() { saveTimer = timer })
	saveTimer = func(wait time.Duration) tea.Cmd {
		s.waits = append(s.waits, wait)
		return func() tea.Msg { return saveDue{} }
	}

	var parsed []fb2text.Line
	s.info, parsed, err = fb2text.ParseBook(s.path, true)
	var damaged *fb2text.DamagedError
	if err != nil && !(o.cut && errors.As(err, &damaged)) {
		t.Fatal(err)
	}
	s.lines, err = fb2text.FormatBook(parsed, textWidth(o.cols), s.conf.Justify)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// send gives the display messages, one after the other, and returns the
// command of the last one.
func (s *shown) send(msgs ...tea.Msg) (cmd tea.Cmd) {
	s.t.Helper()
	for _, msg := range msgs {
		var model tea.Model
		model, cmd = s.display.Update(msg)
		next, ok := model.(display)
		if !ok {
			s.t.Fatalf("Update returned a %T, want the reader", model)
		}
		s.display = next
	}
	return cmd
}

// quits tells whether a command of Update is the one that ends the program.
func quits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, quit := cmd().(tea.QuitMsg)
	return quit
}

// press presses keys by the names the terminal tests use (see terminalKeys),
// and fails the test if one of them ends the program.
func (s *shown) press(keys ...string) {
	s.t.Helper()
	for _, key := range keys {
		if quits(s.send(typed(s.t, terminalKey(s.t, key))...)) {
			s.t.Fatalf("the key %s ended the program", key)
		}
	}
}

// resize changes the size of the terminal.
func (s *shown) resize(cols, rows int) {
	s.t.Helper()
	s.send(tea.WindowSizeMsg{Width: cols, Height: rows})
}

// screen returns the lines of the screen as the display draws it, without the
// escape sequences that select colours.
func (s *shown) screen() []string {
	return strings.Split(ansi.Strip(s.display.View().Content), "\n")
}

// text returns the rows of the text: the screen without the frame, and
// without spaces at the end of a row.
func (s *shown) text() []string {
	s.t.Helper()
	screen := s.screen()
	if len(screen) < 3 {
		s.t.Fatalf("the screen has %d lines, want a frame:\n%s", len(screen), strings.Join(screen, "\n"))
	}
	rows := make([]string, 0, len(screen)-2)
	for _, line := range screen[1 : len(screen)-1] {
		line = strings.TrimSuffix(strings.TrimPrefix(line, s.frame().vertical), s.frame().vertical)
		rows = append(rows, strings.TrimRight(line, " "))
	}
	return rows
}

// inner returns the rows of a window that fills the terminal and keeps an
// empty column inside its frame at each side, as the table of contents and
// the help do (frameGap, #231): the rows of text without that column, and
// without spaces at the end. It fails the test where a row has something
// in either of the two columns.
func (s *shown) inner() []string {
	s.t.Helper()
	screen := s.screen()
	if len(screen) < 3 {
		s.t.Fatalf("the screen has %d lines, want a frame:\n%s", len(screen), strings.Join(screen, "\n"))
	}
	gap := strings.Repeat(" ", frameGap)
	rows := make([]string, 0, len(screen)-2)
	for i, line := range screen[1 : len(screen)-1] {
		line = strings.TrimSuffix(strings.TrimPrefix(line, s.frame().vertical), s.frame().vertical)
		if !strings.HasPrefix(line, gap) || !strings.HasSuffix(line, gap) {
			s.t.Errorf("row %d has no empty column inside the frame at both sides: %q", i, line)
		}
		rows = append(rows, strings.TrimRight(strings.TrimPrefix(line, gap), " "))
	}
	return rows
}

// title returns the top line of the screen without the frame.
func (s *shown) title() string {
	return strings.TrimRight(strings.TrimPrefix(s.screen()[0], s.frame().topLeft), s.frame().horizontal+s.frame().topRight)
}

// frame returns the frame the window that fills the terminal must have: the
// one of a window behind another while the question is asked, unless the
// help is open over it.
func (s *shown) frame() frame {
	if s.display.asking && !s.display.helpOpen {
		return frameBehind
	}
	return frameOnTop
}

// wantAt fails the test unless the reader shows the book from a line (from
// 0): the title names that line, and 100% if the last line is on the screen,
// the rows hold the text that belongs there and the session would save that
// place.
func (s *shown) wantAt(line int) {
	s.t.Helper()

	if s.conf.ParagraphSpace != 0 || s.conf.Margin != 0 {
		s.t.Fatalf("wantAt compares the rows with lines that have no space between paragraphs and no margin (shown.lines), and this reader has readerParagraphSpace = %d, readerMargin = %d: its rows would differ for that alone",
			s.conf.ParagraphSpace, s.conf.Margin)
	}

	inner := s.display.width - 2
	title := testsupport.ReaderTitle(line, len(s.lines), s.display.textRows(), s.info.FirstName, s.info.LastName, s.info.Title)
	if got, want := s.title(), shortTitle(title, inner); got != want {
		s.t.Errorf("title = %q, want %q", got, want)
	}

	rows := s.text()
	for i, got := range rows {
		want := ""
		switch n := line + i; {
		case n < len(s.lines):
			// a line that was made for a wider terminal is cut
			want = strings.TrimRight(string([]rune(s.lines[n])[:min(len([]rune(s.lines[n])), inner)]), " ")
		case n == len(s.lines)+endMarkerGap:
			want = strings.Repeat(" ", (inner-len(endMarker))/2) + endMarker
		}
		if got != want {
			s.t.Errorf("at line %d, row %d = %q, want %q", line, i, got, want)
		}
	}

	if saved := s.session.LastFileInfo(); saved.Position != line || saved.Length != len(s.lines) {
		s.t.Errorf("the session would save line %d of %d, want %d of %d", saved.Position, saved.Length, line, len(s.lines))
	}
}

// shortTitle returns a title as the top line of the frame shows it if it has
// room for width characters: a title that does not fit is its beginning and
// three dots. It is for titles whose characters take one cell each.
func shortTitle(title string, width int) string {
	if runes := []rune(title); len(runes) > width {
		return string(runes[:width-len(titleEllipsis)]) + titleEllipsis
	}
	return title
}

// checkFrame fails the test unless the screen is a complete frame of
// cols x rows cells: every line exactly as wide as the terminal, the corners
// and the borders in their places.
func (s *shown) checkFrame(cols, rows int) {
	s.t.Helper()
	screen := s.screen()
	if len(screen) != rows {
		s.t.Fatalf("the screen has %d lines, want %d:\n%s", len(screen), rows, strings.Join(screen, "\n"))
	}
	for i, line := range screen {
		if width := s.display.cells.StringWidth(line); width != cols {
			s.t.Errorf("line %d is %d cells wide, want %d: %q", i, width, cols, line)
		}
		switch {
		case i == 0:
			if !strings.HasPrefix(line, s.frame().topLeft) || !strings.HasSuffix(line, s.frame().topRight) {
				s.t.Errorf("the title line is not %s...%s: %q", s.frame().topLeft, s.frame().topRight, line)
			}
		case i == rows-1:
			if want := s.bottomLine(cols); line != want {
				s.t.Errorf("the last line is %q, want %q", line, want)
			}
		default:
			if !strings.HasPrefix(line, s.frame().vertical) || !strings.HasSuffix(line, s.frame().vertical) {
				s.t.Errorf("line %d has no border at both ends: %q", i, line)
			}
		}
	}
}

// bottomLine returns the bottom line of the frame of a terminal that is
// cols cells wide: the corners, and the keys of the help and of leaving the
// view that has the keys (app.KeyHint) right after the first one (#112).
func (s *shown) bottomLine(cols int) string {
	hint := shortTitle(app.KeyHint(s.display.keyView()), cols-2)
	return s.frame().bottomLeft + hint + strings.Repeat(s.frame().horizontal, cols-2-len([]rune(hint))) + s.frame().bottomRight
}

// terminalKeys are what a terminal sends for a key, by the names the
// terminal tests have for them (the names of tmux).
var terminalKeys = map[string]string{
	"Up":       "\x1b[A",
	"Down":     "\x1b[B",
	"Right":    "\x1b[C",
	"Left":     "\x1b[D",
	"Home":     "\x1b[1~",
	"End":      "\x1b[4~",
	"IC":       "\x1b[2~",
	"DC":       "\x1b[3~",
	"PageUp":   "\x1b[5~",
	"PageDown": "\x1b[6~",
	"F1":       "\x1bOP",
	"F2":       "\x1bOQ",
	"F3":       "\x1bOR",
	"F4":       "\x1bOS",
	"F5":       "\x1b[15~",
	"F10":      "\x1b[21~",
	"F12":      "\x1b[24~",
	"Enter":    "\r",
	"Escape":   "\x1b",
	"Space":    " ",
	"Tab":      "\t",
	"BTab":     "\x1b[Z",
	"BSpace":   "\x7f",
}

// terminalKey returns what a terminal sends for a key: one of terminalKeys,
// a single character, or Ctrl with a letter as "C-q".
func terminalKey(t *testing.T, key string) string {
	t.Helper()
	if seq, ok := terminalKeys[key]; ok {
		return seq
	}
	if len([]rune(key)) == 1 {
		return key
	}
	if len(key) == 3 && strings.HasPrefix(key, "C-") && key[2] >= 'a' && key[2] <= 'z' {
		return string(rune(key[2] - 'a' + 1))
	}
	t.Fatalf("no escape sequence known for the key %q", key)
	return ""
}

// typed returns the messages the display is given for what a terminal sends:
// the bytes are read by the decoder of the UI library and handed on as
// Bubble Tea does (its translateInputEvent). Bytes that are sent in one piece
// are read as one piece: Escape and a key together are that key with Alt.
func typed(t *testing.T, input string) []tea.Msg {
	t.Helper()
	var decoder uv.EventDecoder
	var msgs []tea.Msg

	for buf := []byte(input); len(buf) > 0; {
		n, event := decoder.Decode(buf)
		if n <= 0 {
			t.Fatalf("nothing read from %q", buf)
		}
		switch e := event.(type) {
		case uv.KeyPressEvent:
			msgs = append(msgs, tea.KeyPressMsg(e))
		case uv.KeyReleaseEvent:
			msgs = append(msgs, tea.KeyReleaseMsg(e))
		case uv.MouseClickEvent:
			msgs = append(msgs, tea.MouseClickMsg(e))
		case uv.MouseReleaseEvent:
			msgs = append(msgs, tea.MouseReleaseMsg(e))
		case uv.MouseWheelEvent:
			msgs = append(msgs, tea.MouseWheelMsg(e))
		case uv.MouseMotionEvent:
			msgs = append(msgs, tea.MouseMotionMsg(e))
		case uv.ModeReportEvent:
			msgs = append(msgs, tea.ModeReportMsg(e))
		case uv.PasteStartEvent:
			msgs = append(msgs, tea.PasteStartMsg(e))
		case uv.PasteEndEvent:
			msgs = append(msgs, tea.PasteEndMsg(e))
		default:
			t.Fatalf("%q is read as a %T (%v), which this helper does not hand on", buf[:n], event, event)
		}
		buf = buf[n:]
	}
	return msgs
}

// The mouse as a terminal reports it (SGR encoding): col and row count from
// 1. button is 0 for the left, 1 for the middle and 2 for the right button,
// 64 and 65 for the wheel up and down; 32 is added while the mouse moves.
func mouseDown(button, col, row int) string {
	return fmt.Sprintf("\x1b[<%d;%d;%dM", button, col, row)
}

func mouseUp(button, col, row int) string {
	return fmt.Sprintf("\x1b[<%d;%d;%dm", button, col, row)
}

// click presses and lets go a mouse button, or turns the wheel once.
func (s *shown) click(button, col, row int) {
	s.t.Helper()
	input := mouseDown(button, col, row)
	if button < 64 {
		input += mouseUp(button, col, row)
	}
	if quits(s.send(typed(s.t, input)...)) {
		s.t.Fatal("the mouse ended the program")
	}
}

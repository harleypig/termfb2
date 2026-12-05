//go:build terminal

package termtest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"

	"github.com/harleypig/termreader"
	cf "github.com/harleypig/termreader/internal/config"
	"github.com/harleypig/termreader/internal/fb2text"
	"github.com/harleypig/termreader/internal/testsupport"
)

// The settings screen (issue #168) through the real program: s in the
// reader opens it over the whole window (#231), a change takes effect at
// once and p shows it in the reader, and Escape asks whether to save the
// changes, keep them for this run or drop them. What the unit tests of the screen cannot
// show is the file on the disk after a save, a second start that reads it,
// and a directory that cannot be written, on Linux and on Windows.
//
// The settings directory reaches the program through TERMREADER_CONFIG_DIR
// (sessionEnv), so nothing here can touch the settings of whoever runs the
// tests.

// settingsScreenTitle is in the top line of the settings window, with or
// without the rows it shows in front of it.
const settingsScreenTitle = "Settings═"

// settingsScreenRows is how many rows of the reader the tests compare.
const settingsScreenRows = 8

// previewLine is the start of the bottom line of the preview of the
// settings screen at 80 columns.
const previewLine = "preview - any key returns to the settings"

// waitPreviewRows shows the preview of the settings screen with p, waits
// until the reader in it shows rows from top on (waitReaderRows), and comes
// back to the settings screen with a key: the settings screen covers the
// reader (#231), so the preview is where a change is seen.
func waitPreviewRows(s *Session, what string, rows []fb2text.Row, top int) {
	s.t.Helper()
	s.Press("p")
	waitBottomLine(s, "╚", previewLine)
	waitReaderRows(s, what, rows, top)
	s.Press("x")
	s.WaitFor(settingsScreenTitle)
}

// settingsScreenBook writes a book whose paragraphs take several lines, so
// that justification and the width of a page change what a row holds.
func settingsScreenBook(t *testing.T, dir string) string {
	t.Helper()
	words := strings.Fields("a reader who wants to try a setting changes it and looks at the text above the window of the settings at once")
	paragraphs := make([]string, 40)
	for i := range paragraphs {
		var p strings.Builder
		fmt.Fprintf(&p, "Paragraph %02d (of %d):", i+1, len(paragraphs))
		for j := range 30 {
			p.WriteString(" " + words[(i+j)%len(words)])
		}
		paragraphs[i] = p.String()
	}
	return writeBook(t, dir, "settings.fb2", bookSource{
		First: "Jane", Last: "Doe", Title: "Settings Sample", Heading: "Settings Sample",
		Paragraphs: paragraphs,
	})
}

// settingsScreenWidth is the width of a page at 80 columns with the
// default margin (#187): the tests of the settings screen run on the
// program's defaults for the space between paragraphs and the margin, since
// the screen shows and changes the settings file, which Start would pin.
const settingsScreenWidth = 78 - 2*cf.DefaultMargin

// settingsScreenFormat returns the rows of a book formatted for a page
// width, with the default space between paragraphs.
func settingsScreenFormat(t *testing.T, path string, width int, justify bool) []fb2text.Row {
	t.Helper()
	_, parsed, err := fb2text.ParseBook(path, true)
	if err != nil {
		t.Fatalf("cannot parse %s: %v", path, err)
	}
	rows, err := fb2text.FormatLayout(parsed, fb2text.Layout{
		Width: width, Justify: justify, Space: cf.DefaultParagraphSpace, BoxMargin: cf.DefaultMargin,
	})
	if err != nil {
		t.Fatalf("cannot format %s for width %d: %v", path, width, err)
	}
	return rows
}

// waitReaderRows waits until the first rows of the reader, above the
// settings window, are rows from top on, each without the spaces at its
// ends: a page narrower than the window is in its middle.
func waitReaderRows(s *Session, what string, rows []fb2text.Row, top int) {
	s.t.Helper()
	s.waitFor(what, func(screen []string) bool {
		got := textOf(screen)
		if len(got) < settingsScreenRows {
			return false
		}
		for i := range settingsScreenRows {
			if strings.TrimSpace(got[i]) != strings.TrimSpace(rows[top+i].Text) {
				return false
			}
		}
		return true
	})
}

// settingsRowsDiffer tells whether two formattings of a book differ in the
// first rows, which the tests compare: a check that cannot tell them apart
// would pass whatever the reader shows.
func settingsRowsDiffer(a, b []fb2text.Row) bool {
	for i := range settingsScreenRows {
		if strings.TrimSpace(a[i].Text) != strings.TrimSpace(b[i].Text) {
			return true
		}
	}
	return false
}

// openSettingsScreen presses s in the reader and waits for the screen.
func openSettingsScreen(s *Session) {
	s.t.Helper()
	s.Press("s")
	s.WaitFor(settingsScreenTitle)
}

// settingsScreenRow reads a row of the settings screen off a line of the
// screen: the name of the setting, its value and where it comes from, in
// the columns settings_draw.go gives them.
func settingsScreenRow(line string) (name, value, source string) {
	cells := []rune(strings.TrimPrefix(line, "║"))
	column := func(from, to int) string {
		from, to = min(from, len(cells)), min(to, len(cells))
		return strings.TrimSpace(strings.TrimSuffix(string(cells[from:to]), "║"))
	}
	return column(0, 21), column(21, 35), column(35, len(cells))
}

// waitSettingsRow waits until the settings screen shows a setting with this
// value and source.
func waitSettingsRow(s *Session, name, value, source string) {
	s.t.Helper()
	s.waitFor(fmt.Sprintf("the setting %s = %q, %q", name, value, source), func(screen []string) bool {
		for _, line := range screen {
			if n, v, src := settingsScreenRow(line); n == name {
				return v == value && src == source
			}
		}
		return false
	})
}

// settingsScreenAnswer escapes the settings screen and gives the question
// on leaving an answer: 0 Save, 1 keep for this run, 2 Drop.
func settingsScreenAnswer(s *Session, answer int) {
	s.t.Helper()
	s.Press("Escape")
	s.WaitFor("Settings changed")
	for range answer {
		s.Press("Right")
	}
	s.Press("Enter")
	s.WaitGone("Settings changed")
}

// settingsScreenNotice is what the bottom line shows of a notice that names
// a file: all of it where it fits between the corners, and else the words
// whole and the end of the path, with the dots where its start was cut.
func settingsScreenNotice(words, path string, cols int) string {
	room := cols - 2
	text := words + " " + path
	if len([]rune(text)) <= room {
		return text
	}
	tail := []rune(path)
	return words + " ..." + string(tail[len(tail)-(room-len([]rune(words))-4):])
}

// withoutSpace returns text without any white space, so that a message the
// screen wraps over several rows can be found in it.
func withoutSpace(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, text)
}

// writeSettingsScreenConf writes the settings file of a session.
func writeSettingsScreenConf(t *testing.T, confDir, text string) string {
	t.Helper()
	if err := os.MkdirAll(confDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(confDir, "termreader.conf")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// readSettingsScreenConf returns what the settings file holds.
func readSettingsScreenConf(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("cannot read the settings file: %v", err)
	}
	return string(data)
}

// The settings Down reaches from the first, in the order of the groups of
// the screen (#231), which Down passes over: Library, useDb; Colours and
// styles, six settings (readerBookStyles among them, #190); Page, justify
// the eighth, then readerPages, readerMaxWidth, readerParagraphSpace and
// readerMargin.
const (
	settingsRowJustify  = 7
	settingsRowMaxWidth = settingsRowJustify + 2
	settingsRowMargin   = settingsRowMaxWidth + 2
)

// settingsRowSearch is the row of readerSearch, the last: after the rows
// of the values of the line at the top, one for each name it can show,
// readerEndSpace, and in Mouse readerMouse and readerClickArea.
var settingsRowSearch = settingsRowMargin + 1 + len(cf.TopLineNames()) + 3

// settingsSelect moves the selection from the first row down to a row.
func settingsSelect(s *Session, row int) {
	s.t.Helper()
	for range row {
		s.Press("Down")
	}
}

// settingsScreenStart starts the program with a book and a settings file,
// none if conf is empty.
func settingsScreenStart(t *testing.T, conf string) (s *Session, book, confPath string) {
	t.Helper()
	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf")
	confPath = filepath.Join(confDir, "termreader.conf")
	if conf != "" {
		writeSettingsScreenConf(t, confDir, conf)
	}
	book = settingsScreenBook(t, dir)
	s = Start(t, Options{Dir: dir, ConfDir: confDir, Spaced: true}, book)
	s.WaitTitle("Settings Sample")
	return s, book, confPath
}

// The issue's done-condition for a file that is there: s opens the screen,
// Enter on justify justifies the reader, as the preview (p) shows, Escape
// and Save write the file and the bottom line names it. Of the file only
// the line of justify is changed - its comment, a line the reader does not
// know and the Windows line ends are kept - and a second start reads it.
//
// Goes red if s does not open the screen, if a change does not show in the
// preview, if Save does not write the file or writes more than the line of the
// option, if the bottom line does not name the file, or if the saved value
// is not read at the next start.
func TestSettingsScreenSaves(t *testing.T) {
	const before = "# my own settings\r\nnoSuchOption = 3\r\njustify = 0\r\n"
	const after = "# my own settings\r\nnoSuchOption = 3\r\njustify = 1\r\n"
	s, book, confPath := settingsScreenStart(t, before)
	plain := settingsScreenFormat(t, book, settingsScreenWidth, false)
	justified := settingsScreenFormat(t, book, settingsScreenWidth, true)
	if !settingsRowsDiffer(plain, justified) {
		t.Fatal("justification changes none of the rows the tests compare")
	}
	waitReaderRows(s, "the plain text", plain, 0)

	openSettingsScreen(s)
	waitSettingsRow(s, "justify", "off", "from the file")
	settingsSelect(s, settingsRowJustify)
	// Enter opens the list of on and off, off selected (#231); on is
	// taken from it
	s.Press("Enter", "Up", "Enter")
	waitSettingsRow(s, "justify", "on", "changed here")
	waitPreviewRows(s, "the justified text in the preview", justified, 0)

	settingsScreenAnswer(s, 0)
	s.WaitGone(settingsScreenTitle)
	waitBottomLine(s, "╚", settingsScreenNotice("settings saved to", confPath, 80))
	if got := readSettingsScreenConf(t, confPath); got != after {
		t.Errorf("the settings file after the save = %q, want %q", got, after)
	}

	if code := s.Quit(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	s = Start(t, Options{Dir: s.Dir, ConfDir: s.ConfDir, Spaced: true}, book)
	s.WaitTitle("Settings Sample")
	waitReaderRows(s, "the justified text at the next start", justified, 0)
	openSettingsScreen(s)
	waitSettingsRow(s, "justify", "on", "from the file")
}

// Without a settings file a save makes it from the example, with the one
// line of the option changed: "#justify = 1" there is switched on.
//
// Goes red if the file is not made, if it is not the example but for that
// line, or if the bottom line does not say that it was made, and where.
func TestSettingsScreenMakesTheFile(t *testing.T) {
	s, book, confPath := settingsScreenStart(t, "")
	justified := settingsScreenFormat(t, book, settingsScreenWidth, true)
	if !strings.Contains(termreader.ConfigExample, "\n#justify = 1\n") {
		t.Fatal(`the example has no line "#justify = 1" to switch on`)
	}
	want := strings.Replace(termreader.ConfigExample, "\n#justify = 1\n", "\njustify = 1\n", 1)

	openSettingsScreen(s)
	waitSettingsRow(s, "justify", "off", "")
	settingsSelect(s, settingsRowJustify)
	s.Press("Right")
	waitPreviewRows(s, "the justified text in the preview", justified, 0)
	settingsScreenAnswer(s, 0)

	waitBottomLine(s, "╚", settingsScreenNotice("settings file made:", confPath, 80))
	if got := readSettingsScreenConf(t, confPath); got != want {
		t.Errorf("the settings file made is not the example with justify switched on:\n%s", got)
	}
	waitReaderRows(s, "the justified text after the save", justified, 0)
}

// In the middle of the book a number typed for readerMaxWidth gives pages
// 40 wide with the same text at the top; "This run" leaves the file byte
// for byte and the reader as it is, and a second visit shows the value as
// one kept for this run.
//
// Goes red if a typed width is not taken, if the reader is not formatted
// again for it from the line that holds the place, if keeping the change
// for the run writes the file, or if the change is lost on leaving.
func TestSettingsScreenKeepsForThisRun(t *testing.T) {
	const conf = "readerPages = one\n# a comment\r\n"
	s, book, confPath := settingsScreenStart(t, conf)
	wide := settingsScreenFormat(t, book, settingsScreenWidth, false)
	narrow := settingsScreenFormat(t, book, 40, false)

	s.Press("PageDown")
	waitReaderRows(s, "the second page", wide, 21)
	top := fb2text.RowOf(narrow, wide[21].Line, wide[21].Offset)

	openSettingsScreen(s)
	settingsSelect(s, settingsRowMaxWidth)
	s.Type("40")
	s.Press("Enter")
	waitSettingsRow(s, "readerMaxWidth", "40", "changed here")
	waitPreviewRows(s, "pages 40 wide from the same text", narrow, top)

	settingsScreenAnswer(s, 1)
	s.WaitGone(settingsScreenTitle)
	waitReaderRows(s, "pages 40 wide after leaving", narrow, top)
	if got := readSettingsScreenConf(t, confPath); got != conf {
		t.Errorf("the settings file after keeping for this run = %q, want it as it was, %q", got, conf)
	}

	openSettingsScreen(s)
	settingsSelect(s, settingsRowMaxWidth)
	waitSettingsRow(s, "readerMaxWidth", "40", "for this run")
	s.Press("Escape")
	s.WaitGone(settingsScreenTitle)
	if strings.Contains(strings.Join(s.Screen(), "\n"), "Settings changed") {
		t.Error("leaving without a change asks about changes")
	}
}

// Drop gives the reader back what it showed before the screen was opened,
// and leaves the file as it was.
//
// Goes red if Drop keeps the change in the reader, or writes the file.
func TestSettingsScreenDrops(t *testing.T) {
	const conf = "justify = off\n"
	s, book, confPath := settingsScreenStart(t, conf)
	plain := settingsScreenFormat(t, book, settingsScreenWidth, false)
	justified := settingsScreenFormat(t, book, settingsScreenWidth, true)

	openSettingsScreen(s)
	settingsSelect(s, settingsRowJustify)
	s.Press("Right")
	waitPreviewRows(s, "the justified text in the preview", justified, 0)

	settingsScreenAnswer(s, 2)
	s.WaitGone(settingsScreenTitle)
	waitReaderRows(s, "the plain text after Drop", plain, 0)
	if got := readSettingsScreenConf(t, confPath); got != conf {
		t.Errorf("the settings file after Drop = %q, want %q", got, conf)
	}
}

// A settings file in a directory that cannot be written: Save says so on
// the screen, with the path and the system's reason, and the change stays
// for this run; Escape then leaves without asking again.
//
// Goes red if the failure is not said, if the path or the reason is not in
// it, if the change is lost, or if the file is changed.
func TestSettingsScreenCannotSave(t *testing.T) {
	const conf = "justify = 0\n"
	s, book, confPath := settingsScreenStart(t, conf)
	justified := settingsScreenFormat(t, book, settingsScreenWidth, true)
	testsupport.ReadOnlyDir(t, s.ConfDir)

	openSettingsScreen(s)
	settingsSelect(s, settingsRowJustify)
	s.Press("Right")
	waitPreviewRows(s, "the justified text in the preview", justified, 0)
	settingsScreenAnswer(s, 0)

	// The path, with the colon after it, stays in one row of the 76 inside
	// the frame and its empty columns (#231). Where it is longer than a
	// row, as a temporary directory on Windows is, it is cut at its start
	// to the room after the words before it, "...", and its end (#160),
	// since the name of the file fits there.
	const before = "cannot save the settings to"
	pathRow := []rune(confPath + ":")
	if len(pathRow) > 76 {
		room := 76 - len(before) - 1
		pathRow = append([]rune("..."), pathRow[len(pathRow)-(room-3):]...)
	}
	for _, want := range []string{before + " " + string(pathRow), accessDenied, "the changes are kept for this run"} {
		s.waitFor(fmt.Sprintf("%q on the settings screen", want), func(screen []string) bool {
			return strings.Contains(withoutSpace(strings.Join(textOf(screen), "")), withoutSpace(want))
		})
	}
	waitSettingsRow(s, "justify", "on", "for this run")
	waitPreviewRows(s, "the justified text after the failed save", justified, 0)

	s.Press("Escape")
	s.WaitGone(settingsScreenTitle)
	if strings.Contains(strings.Join(s.Screen(), "\n"), "Settings changed") {
		t.Error("leaving after a failed save asks about the changes again")
	}
	waitReaderRows(s, "the justified text after leaving", justified, 0)
	if got := readSettingsScreenConf(t, confPath); got != conf {
		t.Errorf("the settings file after a failed save = %q, want %q", got, conf)
	}
}

// s is a letter where letters are typed: in the filter of the library and
// in the entry line of the search it is typed, and the settings screen does
// not open.
//
// Goes red if s opens the settings over the library or the search.
func TestSettingsKeyWhereLettersAreTyped(t *testing.T) {
	t.Run("the filter of the library", func(t *testing.T) {
		_, s := startStandardLibrary(t, Options{})
		s.Type("s")
		s.WaitLibrary("the filter s", func(v libraryView) bool { return v.Title == "Book list [s]" })
		if strings.Contains(strings.Join(s.Screen(), "\n"), settingsScreenTitle) {
			t.Error("s in the filter of the library opened the settings")
		}
	})

	t.Run("the entry line of the search", func(t *testing.T) {
		s, _, _ := settingsScreenStart(t, "")
		s.Press("/")
		waitBottomLine(s, "╚", "/")
		s.Type("s")
		waitBottomLine(s, "╚", "/s")
		if strings.Contains(strings.Join(s.Screen(), "\n"), settingsScreenTitle) {
			t.Error("s in the entry line of the search opened the settings")
		}
	})
}

// readerSearch changed with a search kept. Drop puts the reader back, so n
// repeats the search whatever its text. This run gives the program the new
// kind: a text that is a pattern of both kinds is made again for it, and one
// that is no regular expression is dropped by the change to regexp (the
// issue's decision for readerSearch), so n then says there is nothing to
// repeat.
//
// Goes red if Drop loses the search, or if This run repeats a search with
// the kind it is no pattern of.
func TestSettingsScreenSearchKept(t *testing.T) {
	for _, test := range []struct {
		name, text string
		answer     int
		kept       bool
	}{
		{"a pattern of both kinds, Drop", "Paragraph 05", 2, true},
		{"no regular expression, Drop", "05 (of", 2, true},
		{"a pattern of both kinds, This run", "Paragraph 05", 1, true},
		{"no regular expression, This run", "05 (of", 1, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			s, book, _ := settingsScreenStart(t, "")
			wide := settingsScreenFormat(t, book, settingsScreenWidth, false)
			match := -1
			for i, row := range wide {
				if strings.HasPrefix(strings.TrimSpace(row.Text), "Paragraph 05 (") {
					match = i
				}
			}
			if match < 0 {
				t.Fatal("no row of the book begins paragraph 5")
			}

			s.Press("/")
			s.Type(test.text)
			s.Press("Enter")
			waitReaderRows(s, "the match at the top", wide, match)
			s.Press("Home")
			waitReaderRows(s, "the first page", wide, 0)

			openSettingsScreen(s)
			settingsSelect(s, settingsRowSearch)
			s.Press("Right")
			waitSettingsRow(s, "readerSearch", "regexp", "changed here")
			settingsScreenAnswer(s, test.answer)
			s.WaitGone(settingsScreenTitle)

			s.Press("n")
			if test.kept {
				waitReaderRows(s, "n repeating the search", wide, match)
				return
			}
			waitBottomLine(s, "╚", "nothing searched for yet")
			waitReaderRows(s, "the first page after n", wide, 0)
		})
	}
}

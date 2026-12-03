package app

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	cf "github.com/harleypig/termreader/internal/config"
	fbutils "github.com/harleypig/termreader/internal/fb2text"
	"github.com/harleypig/termreader/internal/testsupport"
)

// The styles of a book's text in the session (#191): which marks are shown
// as which kind of text, and the looks of a row's stretches.

// The table: every kind of mark a parser hands on is shown as one kind of
// text, or is plain on purpose. Goes red if a kind of mark is added and
// left out of both, or one moves.
func TestMarkStylesTable(t *testing.T) {
	want := map[fbutils.MarkKind]string{
		fbutils.Emphasised: "italic", fbutils.Italic: "italic", fbutils.Cited: "italic",
		fbutils.Strong: "bold", fbutils.Bold: "bold",
		fbutils.Underlined: "underline", fbutils.Inserted: "underline",
		fbutils.Struck: "struck", fbutils.Deleted: "struck",
		fbutils.Code:      "fixed",
		fbutils.Subscript: "plain", fbutils.Superscript: "plain", fbutils.Small: "plain",
		fbutils.Highlighted: "plain", fbutils.Styled: "plain",
	}
	kinds := 0
	for k := fbutils.MarkKind(1); !strings.HasPrefix(k.String(), "mark "); k++ {
		kinds++
		got := "plain"
		if style, ok := MarkStyle(k); ok {
			got = style.String()
		}
		if w, ok := want[k]; !ok || got != w {
			t.Errorf("%s is shown as %s, want %q", k, got, w)
		}
	}
	if kinds != len(want) {
		t.Errorf("%d kinds of mark, want %d", kinds, len(want))
	}
}

// shownStyles writes stretches of a row whose text is text as "text|look".
func shownStyles(text string, styles []Styled) []string {
	chars := []rune(text)
	var out []string
	for _, s := range styles {
		out = append(out, string(chars[s.Start:s.End])+"|"+s.Look.String())
	}
	return out
}

// Overlapping marks make one stretch for each mix of kinds, in the looks
// of them all together; bold and italic together take bolditalic's look;
// a kind shown as plain makes no stretch; neighbours of one look are one
// stretch.
func TestRowStylesCompose(t *testing.T) {
	text := "abcdefghij kl m nop"
	marks := []fbutils.RowMark{
		{Start: 0, End: 3, Kind: fbutils.Italic},
		{Start: 3, End: 10, Kind: fbutils.Emphasised},
		{Start: 3, End: 6, Kind: fbutils.Bold},
		{Start: 5, End: 8, Kind: fbutils.Underlined},
		{Start: 11, End: 13, Kind: fbutils.Code},
		{Start: 14, End: 15, Kind: fbutils.Subscript},
		{Start: 16, End: 19, Kind: fbutils.Styled, Name: "radio"},
	}
	for _, tt := range []struct {
		setting string
		want    []string
	}{
		{"on", []string{"abc|italic", "de|bold+italic", "f|bold+italic+underline", "gh|italic+underline", "ij|italic", "kl|dim"}},
		{"bolditalic:red fixed:plain", []string{"abc|italic", "de|red", "f|underline+red", "gh|italic+underline", "ij|italic"}},
		// f and gh are both underline only now: one stretch
		{"italic:plain bold:plain", []string{"fgh|underline", "kl|dim"}},
	} {
		conf := &cf.Config{}
		if err := conf.SetOption("readerStyles=" + tt.setting); err != nil {
			t.Fatal(err)
		}
		got := shownStyles(text, rowStyles(marks, conf.Styles))
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %q, want %q", tt.setting, got, tt.want)
		}
	}
	if rowStyles(nil, cf.Styles{}) != nil || rowStyles(marks[5:], cf.Styles{}) != nil {
		t.Error("a row with no mark that is shown has stretches")
	}
}

// styledSession opens a kind of test book in a reader of width, on one
// page, with the settings given, and returns the session.
func styledSession(t *testing.T, kind string, width int, settings string) *Session {
	t.Helper()
	built := testsupport.BuildKind(t, kind)
	path := testsupport.TempFile(t, built.Name, built.Data)
	_, confDir := newTestSession(t)
	writeSettings(t, confDir, "readerPages = one\n"+settings)
	s, _ := startAt(t, confDir, path, false, width)
	return s
}

// lineStyles returns the stretches of every row of the line that holds
// text, as shownStyles writes them.
func lineStyles(s *Session, text string) []string {
	var out []string
	styles := s.TextStyles(0, len(s.lines))
	for i, r := range s.lines {
		if s.book.parsed[r.Line].Text == text {
			out = append(out, shownStyles(r.Text, styles[i])...)
		}
	}
	return out
}

// Every tag of a style of text in both formats reaches the rows as the
// stretch of its kind, nested ones too, in a reader wide enough for the
// paragraph on one row. Goes red if a parser's mark is lost on the way to
// the display, or shown as the wrong kind.
func TestTextStylesEveryKind(t *testing.T) {
	for _, tt := range []struct {
		kind, text string
		want       []string
	}{
		{"fb2-styles", "Plain thought loud still then bold, gone slanted gone x = 1 H2O E=mc2 over the radio end", []string{
			"thought |italic", "loud|bold+italic", " still|italic", "bold|bold", "gone |strike",
			"slanted gone|italic+strike", "x = |dim", "1|bold+dim",
		}},
		{"epub-styles", "Plain em b in em and i and strong and u s in u strike del ins in del code i in code tt kbd samp cite H2O x2 small mark end", []string{
			"em |italic", "b in em|bold+italic", "i|italic", "strong|bold", "u |underline", "s in u|underline+strike",
			"strike|strike", "del |strike", "ins in del|underline+strike", "code |dim", "i in code|dim+italic",
			"tt|dim", "kbd|dim", "samp|dim", "cite|italic",
		}},
	} {
		s := styledSession(t, tt.kind, 150, "")
		if got := lineStyles(s, tt.text); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s:\n got %q\nwant %q", tt.kind, got, tt.want)
		}

		// at the narrowest page, justified, with space and a margin: each
		// stretch is cut where its row ends, and the words are the same
		narrow := styledSession(t, tt.kind, MinTerminalWidth-2, "justify = 1\nreaderParagraphSpace = 2\nreaderMargin = 4\n")
		if got, want := wordsOf(lineStyles(narrow, tt.text)), wordsOf(tt.want); got != want {
			t.Errorf("%s, narrow and justified: the styled words\n %s\nwant %s", tt.kind, got, want)
		}

		off := styledSession(t, tt.kind, 150, "readerStyles = off\n")
		if got := off.TextStyles(0, len(off.lines)); got != nil {
			t.Errorf("%s with readerStyles off: %d rows of stretches, want none", tt.kind, len(got))
		}
	}
}

// wordsOf writes the words of stretches with their looks, one stretch's
// words after another, so that two lists cut into rows differently compare
// alike.
func wordsOf(stretches []string) string {
	var out []string
	for _, s := range stretches {
		text, look, _ := strings.Cut(s, "|")
		for _, w := range strings.Fields(text) {
			out = append(out, w+"|"+look)
		}
	}
	return strings.Join(out, " ")
}

// Switching readerStyles off and on in a running reader changes the
// stretches and nothing else: the rows, the line at the top, the place,
// the counters, the text of the screen and a search are the same. Goes red
// if Configure formats again or moves the reader for it, or TextStyles
// does not read the setting it is given.
func TestConfigureStyles(t *testing.T) {
	s := styledSession(t, "epub-styles", 70, "")
	view := s.view()
	rows, position, place := s.lines, s.position, s.place
	screen := s.ScreenText(0, len(s.lines))
	found := s.Search("in del", false, 0)
	on := s.TextStyles(0, len(s.lines))
	if on == nil {
		t.Fatal("no stretches with readerStyles on")
	}

	for _, tt := range []struct {
		setting string
		on      bool
	}{{"off", false}, {"on", true}, {"italic:underline", true}} {
		conf := s.Config()
		if err := conf.SetOption("readerStyles=" + tt.setting); err != nil {
			t.Fatal(err)
		}
		result := s.Configure(conf, 70)
		got := s.TextStyles(0, len(s.lines))
		if (got != nil) != tt.on {
			t.Errorf("%s: stretches %v", tt.setting, got != nil)
		}
		if tt.setting == "on" && !reflect.DeepEqual(got, on) {
			t.Errorf("on again: the stretches are not those of the start")
		}
		if !reflect.DeepEqual(s.lines, rows) || s.position != position || s.place != place || result.Book != view {
			t.Errorf("%s: the rows, the line at the top, the place or the view changed", tt.setting)
		}
		if s.ScreenText(0, len(s.lines)) != screen {
			t.Errorf("%s: the text of the screen changed", tt.setting)
		}
		if again := s.Search("in del", false, 0); fmt.Sprint(again) != fmt.Sprint(found) {
			t.Errorf("%s: the search found %+v, before %+v", tt.setting, again, found)
		}
	}

	conf := s.Config()
	if err := conf.SetOption("readerStyles=italic:underline"); err != nil {
		t.Fatal(err)
	}
	s.Configure(conf, 70)
	for _, st := range lineStyles(s, "Plain em b in em and i and strong and u s in u strike del ins in del code i in code tt kbd samp cite H2O x2 small mark end") {
		if strings.HasPrefix(st, "i|") && st != "i|underline" {
			t.Errorf("italic is %q with readerStyles = italic:underline", st)
		}
	}
}

// The edges of TextStyles: rows outside the book, and a book row by row,
// as the display asks for a page.
func TestTextStylesRange(t *testing.T) {
	s := styledSession(t, "fb2-styles", 70, "")
	all := s.TextStyles(0, len(s.lines))
	if len(all) != len(s.lines) {
		t.Fatalf("%d rows of stretches, want %d", len(all), len(s.lines))
	}
	for i := range s.lines {
		if got := s.TextStyles(i, 1); len(got) != 1 || !reflect.DeepEqual(got[0], all[i]) {
			t.Errorf("row %d alone: %v, want %v", i, got, all[i])
		}
	}
	if got := s.TextStyles(len(s.lines)-1, 10); len(got) != 1 {
		t.Errorf("past the end: %d rows, want 1", len(got))
	}
	if s.TextStyles(len(s.lines), 5) != nil || s.TextStyles(-3, 2) != nil {
		t.Error("rows outside the book have stretches")
	}
}

// A row of 80 characters with thousands of marks on it, as a book that
// nests a mark in itself again and again gives: the looks of the row cost
// what its marks are many. Goes red if the work grows as the square of
// the marks, as when each mark is compared with every other.
func TestRowStylesGrowth(t *testing.T) {
	kinds := []fbutils.MarkKind{fbutils.Emphasised, fbutils.Strong, fbutils.Underlined, fbutils.Code}
	growth := testsupport.Growth(t, 20_000, func(n int) func() {
		marks := make([]fbutils.RowMark, n)
		for i := range marks {
			marks[i] = fbutils.RowMark{Start: i % 40, End: 80 - i%40, Kind: kinds[i%len(kinds)]}
		}
		return func() { rowStyles(marks, cf.Styles{}) }
	})
	if growth > testsupport.LinearBound {
		t.Errorf("4 times the marks took %.1f times as long, want at most %d", growth, testsupport.LinearBound)
	}
}

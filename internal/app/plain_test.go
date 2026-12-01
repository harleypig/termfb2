package app

import (
	"strings"
	"testing"
	"unicode/utf8"

	ui "github.com/VladimirMarkelov/clui"
	term "github.com/nsf/termbox-go"
)

// Tests for the text that the UI library must show as it is (issue #93).
// They ask clui itself what it makes of a text: its parser of colour tags,
// and the functions with which its widgets cut and write a text anew before
// they draw it. What is on the screen in the end is tested by the terminal
// tests.

// The colours a text begins with in these tests. They are colours with a
// name, so that clui can write a tag for them.
const (
	plainTestText = term.ColorCyan | term.AttrBold
	plainTestBack = term.ColorMagenta
)

// cluiShows returns what clui's parser of colour tags makes of a text: the
// characters it draws, a line break as "\n", and whether every character has
// the colours the text began with.
func cluiShows(text string) (shown string, ownColours bool) {
	var out strings.Builder
	ownColours = true
	parser := ui.NewColorParser(text, plainTestText, plainTestBack)
	for {
		switch elem := parser.NextElement(); elem.Type {
		case ui.ElemEndOfText:
			return out.String(), ownColours
		case ui.ElemLineBreak:
			out.WriteByte('\n')
		case ui.ElemPrintable:
			out.WriteRune(elem.Ch)
			if elem.Fg != plainTestText || elem.Bg != plainTestBack {
				ownColours = false
			}
		}
	}
}

// asRunes returns a text as clui reads it: character by character, with the
// replacement character for every byte that is not UTF-8.
func asRunes(text string) string {
	return string([]rune(text))
}

// plainTexts are texts with everything in them that clui's parser reads, or
// nearly reads, as a colour tag.
var plainTexts = []string{
	"",
	"no tags at all",
	"<",
	"<<<",
	">",
	"a < b and b > a",
	"<c:red>",
	"<c:red>red",
	"Write <c:red> for red text.",
	"<t:green>text<f:yellow>text<b:blue>back",
	"<c:>",
	"<b:>",
	"<c:nosuch>",
	"<c: red >",
	"<c:bright green+underline>",
	"<c:bold|reverse>",
	"<c:red",
	"<c:",
	"<c",
	"x<c",
	"<c:red>>",
	"<<c:red>>",
	"<c<c:red>",
	"<c:<c:red>",
	"<c:a<b:blue>b>c",
	"<x:red>",
	"<C:red>",
	"< c:red>",
	"<c :red>",
	"<c:red><b:blue><t:green><f:yellow>",
	"a <c:red> b < c <b:blue>d",
	"tags <c:red>\nover <b:blue>\nlines",
	"<c:red\n>",
	"Война и <c:red>мир",
	"紅樓夢<b:blue>紅樓夢",
	"/home/reader/<c:red>/book.fb2",
	`C:\Books\<b:blue>\book.fb2`,
	"Book list [<c:red>]",
	"<c:red>\xff<b:blue>\xc3",
	// two bytes that are one character only without the line break
	"\xda\n\x94<c:red>",
	strings.Repeat("<c:red>red <b:blue>blue <t:>plain ", 8),
}

// Pins what clui v1.2.1 reads as a colour tag: the grammar the escaping is
// made for. A tag is "<", one of c, t, f and b, ":", and everything up to the
// next ">"; it is not drawn, and it changes the colour unless it names none
// that clui knows.
func TestColourTagGrammar(t *testing.T) {
	tests := []struct {
		text, shown string
		ownColours  bool
	}{
		{"a<c:red>b", "ab", false},
		{"a<t:red>b", "ab", false},
		{"a<f:red>b", "ab", false},
		{"a<b:red>b", "ab", false},
		// spaces before the name, several names
		{"a<c: red >b", "ab", false},
		{"a<c:bright green+underline>b", "ab", false},
		// the tag is everything up to the next ">", whatever it is
		{"a<c:x<b:blue>b>c", "ab>c", true},
		{"a<c:red\nb>c", "ac", true},
		// no colour, or none that clui knows: the colour of the beginning
		{"a<c:>b", "ab", true},
		{"a<b:>b", "ab", true},
		{"a<c:nosuch>b", "ab", true},
		{"<c:red>a<c:>b", "ab", false},
		// not a tag: another letter, a capital letter, a space, no ":"
		{"a<x:red>b", "a<x:red>b", true},
		{"a<C:red>b", "a<C:red>b", true},
		{"a< c:red>b", "a< c:red>b", true},
		{"a<c :red>b", "a<c :red>b", true},
		{"a<cred>b", "a<cred>b", true},
		// not a tag: no ">" before the text ends
		{"a<c:red", "a<c:red", true},
		{"a<c:", "a<c:", true},
		{"a<", "a<", true},
		// a "<" right before a tag is not the beginning of one
		{"a<<c:>b", "a<b", true},
	}
	for _, tt := range tests {
		shown, ownColours := cluiShows(tt.text)
		if shown != tt.shown || ownColours != tt.ownColours {
			t.Errorf("clui shows %q as %q (own colours: %v), want %q (own colours: %v)",
				tt.text, shown, ownColours, tt.shown, tt.ownColours)
		}
	}
}

// checkPlainText reports an error if clui does not show exactly text, in the
// colours it began with, for what PlainText makes of it.
func checkPlainText(t *testing.T, text string) {
	t.Helper()
	escaped := PlainText(text)
	if shown, ownColours := cluiShows(escaped); shown != asRunes(text) || !ownColours {
		t.Errorf("PlainText(%q) = %q, which clui shows as %q (own colours: %v)", text, escaped, shown, ownColours)
	}
	// clui measures a text without its tags with another function than the
	// one that draws it; that one must find the same text
	if raw := ui.UnColorizeText(escaped); raw != text {
		t.Errorf("PlainText(%q) = %q, which clui measures as %q", text, escaped, raw)
	}
	if !strings.Contains(text, "<") && escaped != text {
		t.Errorf("PlainText(%q) = %q, want a text without \"<\" as it is", text, escaped)
	}
}

func TestPlainText(t *testing.T) {
	for _, text := range plainTexts {
		checkPlainText(t, text)
	}

	for text, want := range map[string]string{
		"plain":     "plain",
		"<c:red>":   "<<c:>c:red>",
		"a < b":     "a <<c:> b",
		"a <c:red>": "a <<c:>c:red>",
		"<<":        "<<c:><<c:>",
	} {
		if got := PlainText(text); got != want {
			t.Errorf("PlainText(%q) = %q, want %q", text, got, want)
		}
	}
}

// Texts that were escaped one by one can be put together, with each other
// and with a text of the program: what follows an escaped text is no part of
// a tag and has the colours of the beginning.
func TestPlainTextInALargerText(t *testing.T) {
	for _, a := range plainTexts {
		for _, b := range []string{"", "c:red>", ":red>", ">", "<c:red>", "<"} {
			joined := PlainText(a) + PlainText(b) + "]"
			if shown, ownColours := cluiShows(joined); shown != asRunes(a+b+"]") || !ownColours {
				t.Errorf("PlainText(%q) + PlainText(%q) + \"]\" = %q, which clui shows as %q (own colours: %v)",
					a, b, joined, shown, ownColours)
			}
		}
	}
}

// readerDraws returns what the reader widget of clui v1.2.1 draws for a
// line that its OnDrawLine callback returns, in a widget that is width
// characters wide (TextDisplay.drawText): it writes the line anew, cut to
// its width, and draws that.
func readerDraws(line string, width int) (shown string, ownColours bool) {
	if line == "" {
		return "", true
	}
	return cluiShows(ui.SliceColorized(line, 0, width))
}

// readerWant is the part of a line that a reader of this width shows. The
// widget leaves line breaks out.
func readerWant(line string, width int) string {
	runes := []rune(strings.ReplaceAll(asRunes(line), "\n", ""))
	return string(runes[:min(len(runes), max(width, 0))])
}

func checkPlainReaderLine(t *testing.T, text string, width int) {
	t.Helper()
	escaped := PlainReaderLine(text)
	if shown, ownColours := readerDraws(escaped, width); shown != readerWant(text, width) || !ownColours {
		t.Errorf("PlainReaderLine(%q) = %q, of which a reader of %d characters shows %q (own colours: %v), want %q",
			text, escaped, width, shown, ownColours, readerWant(text, width))
	}
	if !strings.Contains(text, "<") && escaped != text {
		t.Errorf("PlainReaderLine(%q) = %q, want a line without \"<\" as it is", text, escaped)
	}
}

// A line of the reader is shown as it is at every width of the widget: one
// that fits, and one that the widget cuts anywhere, also in a tag of the
// line or right after a "<".
func TestPlainReaderLine(t *testing.T) {
	for _, text := range plainTexts {
		for width := 1; width <= utf8.RuneCountInString(text)+2; width++ {
			checkPlainReaderLine(t, text, width)
		}
	}
}

// Pins the clui v1.2.1 behaviour that makes the reader need a tag of its
// own, and that the tag relies on: a text that is written anew gets its tags
// as the names of their colours. The colour of the beginning is written as
// black, and white as no colour at all. If this fails after a clui update,
// readerTag has to be looked at again.
func TestReaderWritesTagsAnewQuirk(t *testing.T) {
	if got, want := ui.SliceColorized("a<"+plainTag+"b", 0, 10), "a<<t:black>b"; got != want {
		t.Errorf("clui writes the tag %q anew as %q, want %q", plainTag, got, want)
	}
	if got, want := ui.SliceColorized("a<"+readerTag+"b", 0, 10), "a<<t:>b"; got != want {
		t.Errorf("clui writes the tag %q anew as %q, want %q", readerTag, got, want)
	}
	if shown, ownColours := readerDraws(PlainText("a <c:red> b"), 80); shown != "a <c:red> b" || ownColours {
		t.Errorf("the reader shows a line of PlainText as %q (own colours: %v), want it in another colour: PlainReaderLine may not be needed anymore",
			shown, ownColours)
	}
}

// fitWant is the part of a text that a place of this width shows.
func fitWant(text string, width int, align ui.Align) string {
	runes := []rune(strings.ReplaceAll(asRunes(text), "\n", ""))
	width = max(width, 0)
	if len(runes) <= width {
		return string(runes)
	}
	switch align {
	case ui.AlignRight:
		return string(runes[len(runes)-width:])
	case ui.AlignCenter:
		skip := (len(runes) - width) / 2
		return string(runes[skip : skip+width])
	}
	return string(runes[:width])
}

// checkPlainFit reports an error if a cell of a table or a label of clui
// v1.2.1 that is width characters wide does not show the right part of text
// for what PlainFit makes of it (TableView.drawCells, Label.Draw: the text
// goes through AlignColorizedText and is drawn then).
func checkPlainFit(t *testing.T, text string, width int, align ui.Align) {
	t.Helper()
	escaped := PlainFit(text, width, align)
	want := fitWant(text, width, align)

	shift, drawn := ui.AlignColorizedText(escaped, width, align)
	if drawn != escaped {
		t.Errorf("PlainFit(%q, %d, %v) = %q, which clui writes anew as %q: it must fit", text, width, align, escaped, drawn)
	}
	if shown, ownColours := cluiShows(drawn); shown != want || !ownColours {
		t.Errorf("PlainFit(%q, %d, %v) = %q, which clui shows as %q (own colours: %v), want %q",
			text, width, align, escaped, shown, ownColours, want)
	}

	// A text without anything clui could read is shown as clui shows it on
	// its own, and at the same place.
	if !strings.ContainsAny(text, "<\n") && utf8.ValidString(text) && width >= 0 {
		ownShift, ownDrawn := ui.AlignColorizedText(text, width, align)
		if drawn != ownDrawn || shift != ownShift {
			t.Errorf("PlainFit(%q, %d, %v) = %q at %d, but clui shows the text itself as %q at %d",
				text, width, align, drawn, shift, ownDrawn, ownShift)
		}
	}
}

func TestPlainFit(t *testing.T) {
	for _, text := range plainTexts {
		for width := 0; width <= utf8.RuneCountInString(text)+2; width++ {
			for _, align := range []ui.Align{ui.AlignLeft, ui.AlignRight, ui.AlignCenter} {
				checkPlainFit(t, text, width, align)
			}
		}
	}

	for _, tt := range []struct {
		text  string
		width int
		align ui.Align
		want  string
	}{
		{"<c:red>A title", 25, ui.AlignLeft, "<<c:>c:red>A title"},
		{"<c:red>A title", 9, ui.AlignLeft, "<<c:>c:red>A "},
		{"<c:red>A title", 7, ui.AlignLeft, "<<c:>c:red>"},
		{"<c:red>A title", 1, ui.AlignLeft, "<<c:>"},
		{"<c:red>A title", 0, ui.AlignLeft, ""},
		{"<c:red>A title", -1, ui.AlignLeft, ""},
		{"A title<c:red>", 8, ui.AlignRight, "e<<c:>c:red>"},
		{"<A title>", 3, ui.AlignCenter, "tit"},
		{"one\ntwo", 6, ui.AlignLeft, "onetwo"},
	} {
		if got := PlainFit(tt.text, tt.width, tt.align); got != tt.want {
			t.Errorf("PlainFit(%q, %d, %v) = %q, want %q", tt.text, tt.width, tt.align, got, tt.want)
		}
	}
}

// Pins the clui v1.2.1 behaviour that makes PlainFit cut a text itself: a
// text that clui cuts is written anew, the tag that changes nothing as the
// tag of black text, and a tag after the first character not at all. If this
// fails after a clui update, clui may be left to cut again.
func TestCutWritesTagsAnewQuirk(t *testing.T) {
	if _, got := ui.AlignColorizedText(PlainText("a <c:red> b"), 9, ui.AlignLeft); got != "a <<t:black>c:red>" {
		t.Errorf("clui cuts %q to %q, want the tag of black text in it", PlainText("a <c:red> b"), got)
	}
	_, drawn := ui.AlignColorizedText(PlainText("<c:red>A title"), 9, ui.AlignLeft)
	if shown, _ := cluiShows(drawn); drawn != "<c:red>A " || shown != "A " {
		t.Errorf("clui cuts %q to %q and shows %q, want the escaping lost and the tag read",
			PlainText("<c:red>A title"), drawn, shown)
	}
}

// titleDraws returns what clui v1.2.1 draws for the title of a window whose
// title bar has room for width characters (Window.drawTitle), and whether it
// has written the title anew for that.
func titleDraws(title string, width int) (shown string, ownColours, anew bool) {
	if utf8.RuneCountInString(ui.UnColorizeText(title)) > width {
		title = ui.SliceColorized(title, 0, width-3) + "..."
		anew = true
	}
	shown, ownColours = cluiShows(title)
	return shown, ownColours, anew
}

// checkPlainTitle reports an error if a title bar of clui that has room for
// width characters (3 or more: clui draws no title into less) does not show
// the right part of text for what PlainTitle makes of it.
func checkPlainTitle(t *testing.T, text string, width int) {
	t.Helper()
	escaped := PlainTitle(text, width)
	want := strings.ReplaceAll(asRunes(text), "\n", "")
	if runes := []rune(want); len(runes) > width {
		want = string(runes[:width-3]) + "..."
	}

	shown, ownColours, anew := titleDraws(escaped, width)
	if anew {
		t.Errorf("PlainTitle(%q, %d) = %q, which clui writes anew: it must fit", text, width, escaped)
	}
	if shown != want || !ownColours {
		t.Errorf("PlainTitle(%q, %d) = %q, which clui shows as %q (own colours: %v), want %q",
			text, width, escaped, shown, ownColours, want)
	}

	// A title without anything clui could read is shown as clui shows it
	// on its own.
	if !strings.ContainsAny(text, "<\n") && utf8.ValidString(text) {
		if own, _, _ := titleDraws(text, width); shown != own {
			t.Errorf("PlainTitle(%q, %d) is shown as %q, but clui shows the title itself as %q", text, width, shown, own)
		}
	}
}

func TestPlainTitle(t *testing.T) {
	for _, text := range plainTexts {
		for width := 3; width <= utf8.RuneCountInString(text)+2; width++ {
			checkPlainTitle(t, text, width)
		}
	}

	for _, tt := range []struct {
		text  string
		width int
		want  string
	}{
		{"Book list [<c:red>]", 78, "Book list [<<c:>c:red>]"},
		{"Book list [<c:red>]", 19, "Book list [<<c:>c:red>]"},
		{"Book list [<c:red>]", 18, "Book list [<<c:>c:r..."},
		{"Book list [<c:red>]", 15, "Book list [<<c:>..."},
		{"Book list [<c:red>]", 14, "Book list [..."},
		{"J.Doe - A\nTitle", 78, "J.Doe - ATitle"},
		// no title is drawn into less than three characters
		{"Book list", 2, "Book list"},
	} {
		if got := PlainTitle(tt.text, tt.width); got != tt.want {
			t.Errorf("PlainTitle(%q, %d) = %q, want %q", tt.text, tt.width, got, tt.want)
		}
	}
}

// The escaping holds for any text and any width: what clui shows is the
// text, or the part of it that fits, in the colours of its place.
func FuzzPlainText(f *testing.F) {
	for i, text := range plainTexts {
		f.Add(text, i%7)
		f.Add(text, utf8.RuneCountInString(text))
		f.Add(text, 78)
	}
	f.Fuzz(func(t *testing.T, text string, width int) {
		// the widths of a terminal
		if width < 0 {
			width = -(width + 1)
		}
		width %= 300

		checkPlainText(t, text)
		joined := "[" + PlainText(text) + "c:red>" + PlainText(text) + "]"
		if shown, ownColours := cluiShows(joined); shown != asRunes("["+text+"c:red>"+text+"]") || !ownColours {
			t.Errorf("PlainText(%q) twice in a larger text, %q, is shown by clui as %q (own colours: %v)",
				text, joined, shown, ownColours)
		}

		checkPlainReaderLine(t, text, width+1)
		for _, align := range []ui.Align{ui.AlignLeft, ui.AlignRight, ui.AlignCenter} {
			checkPlainFit(t, text, width, align)
		}
		checkPlainTitle(t, text, width+3)
	})
}

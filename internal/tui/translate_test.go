package tui

import (
	"strings"
	"testing"

	ui "github.com/VladimirMarkelov/clui"
	"github.com/harleypig/termfb2/internal/app"
	cf "github.com/harleypig/termfb2/internal/config"
	"github.com/harleypig/termfb2/internal/db"
	term "github.com/nsf/termbox-go"
)

// Tests for the translation between the types of the application and those
// of clui and termbox.

func TestAppKey(t *testing.T) {
	// The key codes are part of the terminal protocol. If these change, the
	// two Backspace cases below no longer test two different keys.
	if term.KeyBackspace != 0x08 || term.KeyBackspace2 != 0x7F {
		t.Fatalf("unexpected Backspace codes %#x and %#x", term.KeyBackspace, term.KeyBackspace2)
	}

	tests := []struct {
		name   string
		key    term.Key
		ch     rune
		want   app.Key
		wantCh rune
	}{
		{name: "printable character", ch: 'r', want: app.KeyChar, wantCh: 'r'},
		{name: "multi-byte character", ch: 'й', want: app.KeyChar, wantCh: 'й'},
		{name: "a character that takes two cells", ch: '紅', want: app.KeyChar, wantCh: '紅'},
		{name: "a capital letter", ch: 'W', want: app.KeyChar, wantCh: 'W'},
		{name: "a digit", ch: '7', want: app.KeyChar, wantCh: '7'},
		{name: "what begins a colour tag", ch: '<', want: app.KeyChar, wantCh: '<'},
		// termbox reports Space as a key; it types a character all the same
		{name: "space", key: term.KeySpace, want: app.KeyChar, wantCh: ' '},
		{name: "a space as a character", ch: ' ', want: app.KeyChar, wantCh: ' '},
		{name: "backspace 0x08", key: term.KeyBackspace, want: app.KeyBackspace},
		{name: "backspace 0x7F", key: term.KeyBackspace2, want: app.KeyBackspace},
		{name: "Ctrl+H, which is backspace 0x08", key: term.KeyCtrlH, want: app.KeyBackspace},
		{name: "Ctrl+U", key: term.KeyCtrlU, want: app.KeyCtrlU},
		{name: "Escape", key: term.KeyEsc, want: app.KeyEscape},
		{name: "Enter", key: term.KeyEnter, want: app.KeyEnter},
		{name: "Ctrl+M, which is Enter", key: term.KeyCtrlM, want: app.KeyEnter},
		// the keys clui and its widgets deal with, and the ones nobody uses
		{name: "Down", key: term.KeyArrowDown, want: app.KeyOther},
		{name: "Up", key: term.KeyArrowUp, want: app.KeyOther},
		{name: "Left", key: term.KeyArrowLeft, want: app.KeyOther},
		{name: "Right", key: term.KeyArrowRight, want: app.KeyOther},
		{name: "Page Down", key: term.KeyPgdn, want: app.KeyOther},
		{name: "Page Up", key: term.KeyPgup, want: app.KeyOther},
		{name: "Home", key: term.KeyHome, want: app.KeyOther},
		{name: "End", key: term.KeyEnd, want: app.KeyOther},
		{name: "Delete", key: term.KeyDelete, want: app.KeyOther},
		{name: "Insert", key: term.KeyInsert, want: app.KeyOther},
		{name: "Tab", key: term.KeyTab, want: app.KeyOther},
		{name: "F2", key: term.KeyF2, want: app.KeyOther},
		{name: "F4, the sort key", key: term.KeyF4, want: app.KeyOther},
		{name: "F5", key: term.KeyF5, want: app.KeyOther},
		{name: "Ctrl+Q", key: term.KeyCtrlQ, want: app.KeyOther},
		{name: "Ctrl+W", key: term.KeyCtrlW, want: app.KeyOther},
		{name: "Ctrl+C", key: term.KeyCtrlC, want: app.KeyOther},
		{name: "Ctrl+J", key: term.KeyCtrlJ, want: app.KeyOther},
		{name: "event without key and character", want: app.KeyOther},
		// the mouse is no key
		{name: "left button", key: term.MouseLeft, want: app.KeyOther},
		{name: "wheel down", key: term.MouseWheelDown, want: app.KeyOther},
		// a character counts whatever key comes with it
		{name: "a character with the code of Escape", key: term.KeyEsc, ch: 'x', want: app.KeyChar, wantCh: 'x'},
		{name: "a character with the code of Backspace", key: term.KeyBackspace2, ch: 'x', want: app.KeyChar, wantCh: 'x'},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key, ch := appKey(tt.key, tt.ch)
			if key != tt.want || ch != tt.wantCh {
				t.Errorf("appKey(%#x, %q) = %v, %q; want %v, %q", tt.key, tt.ch, key, ch, tt.want, tt.wantCh)
			}
		})
	}
}

// A key event of termbox in the library dialog, through the translation, as
// the dialog handles it: what the key does to the filter of a real library.
func TestLibraryKeyEvents(t *testing.T) {
	tests := []struct {
		name       string
		filter     string // the filter before the key press
		key        term.Key
		ch         rune
		want       app.LibraryKeyAction
		wantFilter string
	}{
		{"printable character", "wa", 0, 'r', app.LibraryKeyFilterChanged, "war"},
		{"multi-byte character", "во", 0, 'й', app.LibraryKeyFilterChanged, "вой"},
		{"first character", "", 0, 'w', app.LibraryKeyFilterChanged, "w"},
		{"space", "war", term.KeySpace, 0, app.LibraryKeyFilterChanged, "war "},
		{"space inside a phrase", "war and", term.KeySpace, 0, app.LibraryKeyFilterChanged, "war and "},
		{"backspace 0x08", "war", term.KeyBackspace, 0, app.LibraryKeyFilterChanged, "wa"},
		{"backspace 0x7F", "war", term.KeyBackspace2, 0, app.LibraryKeyFilterChanged, "wa"},
		{"backspace 0x7F removes a whole multi-byte character", "вой", term.KeyBackspace2, 0, app.LibraryKeyFilterChanged, "во"},
		{"backspace removes a space", "war ", term.KeyBackspace2, 0, app.LibraryKeyFilterChanged, "war"},
		{"backspace 0x08 on an empty filter", "", term.KeyBackspace, 0, app.LibraryKeyHandled, ""},
		{"backspace 0x7F on an empty filter", "", term.KeyBackspace2, 0, app.LibraryKeyHandled, ""},
		{"clear", "war and peace", term.KeyCtrlU, 0, app.LibraryKeyFilterChanged, ""},
		{"clear on an empty filter", "", term.KeyCtrlU, 0, app.LibraryKeyHandled, ""},
		{"escape keeps the filter", "war", term.KeyEsc, 0, app.LibraryKeyClose, "war"},
		{"enter keeps the filter", "war", term.KeyEnter, 0, app.LibraryKeyOpen, "war"},
		{"unhandled key", "war", term.KeyF5, 0, app.LibraryKeyIgnored, "war"},
		{"table navigation key", "war", term.KeyArrowDown, 0, app.LibraryKeyIgnored, "war"},
		{"sort key", "war", term.KeyF4, 0, app.LibraryKeyIgnored, "war"},
		{"delete key", "war", term.KeyDelete, 0, app.LibraryKeyIgnored, "war"},
		{"event without key and character", "war", 0, 0, app.LibraryKeyIgnored, "war"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			library, err := db.InitDb(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			library.SetFilter(tt.filter)

			key, ch := appKey(tt.key, tt.ch)
			if got := app.HandleLibraryKey(library, key, ch); got != tt.want {
				t.Errorf("the key results in %d, want %d", got, tt.want)
			}
			if got := library.Filter(); got != tt.wantFilter {
				t.Errorf("filter = %q, want %q", got, tt.wantFilter)
			}
		})
	}
}

// Typing "war and", as termbox reports it, gives a filter with the space in
// it.
func TestLibraryKeyEventsTypeAPhrase(t *testing.T) {
	library, err := db.InitDb(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range "war and" {
		ev := ui.Event{Type: ui.EventKey, Ch: r}
		if r == ' ' {
			ev = ui.Event{Type: ui.EventKey, Key: term.KeySpace}
		}
		key, ch := appKey(ev.Key, ev.Ch)
		app.HandleLibraryKey(library, key, ch)
	}
	if got := library.Filter(); got != "war and" {
		t.Errorf("filter = %q, want %q", got, "war and")
	}
}

// A key event of termbox in the delete confirmation, through the
// translation, as the window of the confirmation handles it.
func TestConfirmKeyEvents(t *testing.T) {
	tests := []struct {
		name string
		key  term.Key
		ch   rune
		want app.ConfirmKeyAction
	}{
		{"Escape cancels", term.KeyEsc, 0, app.ConfirmKeyCancel},
		{"Enter presses the focused button", term.KeyEnter, 0, app.ConfirmKeyChosen},
		// Space is the button's own key and does not get here; if it did,
		// it must not answer the question a second time
		{"Space", term.KeySpace, 0, app.ConfirmKeyIgnored},
		{"Delete", term.KeyDelete, 0, app.ConfirmKeyIgnored},
		{"Backspace", term.KeyBackspace2, 0, app.ConfirmKeyIgnored},
		{"F2", term.KeyF2, 0, app.ConfirmKeyIgnored},
		{"a letter", 0, 'y', app.ConfirmKeyIgnored},
		{"event without key and character", 0, 0, app.ConfirmKeyIgnored},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key, _ := appKey(tt.key, tt.ch)
			if got := app.HandleConfirmKey(key); got != tt.want {
				t.Errorf("the key results in %v, want %v", got, tt.want)
			}
		})
	}
}

// A key event of termbox in the reader window, through the translation, as
// the window handles it: of the keys the reader leaves to its window, F2
// shows the library, if there is one.
func TestReaderKeyEvents(t *testing.T) {
	conf, err := cf.InitConfigIn(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	conf.UseDb = true
	withLibrary := app.NewSession(conf)
	if err := withLibrary.OpenLibrary(); err != nil {
		t.Fatal(err)
	}
	conf.UseDb = false
	withoutLibrary := app.NewSession(conf)
	if err := withoutLibrary.OpenLibrary(); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		key  term.Key
		want app.Key
		// what the key does if the library is on
		wantAction app.ReaderKeyAction
	}{
		{"F2", term.KeyF2, app.KeyF2, app.ReaderKeyLibrary},
		{"F4", term.KeyF4, app.KeyOther, app.ReaderKeyIgnored},
		{"F5", term.KeyF5, app.KeyOther, app.ReaderKeyIgnored},
		{"Escape, which cancelKeyPrefix sends", term.KeyEsc, app.KeyOther, app.ReaderKeyIgnored},
		{"Enter", term.KeyEnter, app.KeyOther, app.ReaderKeyIgnored},
		{"Tab", term.KeyTab, app.KeyOther, app.ReaderKeyIgnored},
		{"Delete", term.KeyDelete, app.KeyOther, app.ReaderKeyIgnored},
		{"Backspace", term.KeyBackspace2, app.KeyOther, app.ReaderKeyIgnored},
		{"a letter, which comes without a key", 0, app.KeyOther, app.ReaderKeyIgnored},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key := readerKey(tt.key)
			if key != tt.want {
				t.Errorf("readerKey(%#x) = %v, want %v", tt.key, key, tt.want)
			}
			if got := withLibrary.ReaderKey(key); got != tt.wantAction {
				t.Errorf("library on: the key results in %v, want %v", got, tt.wantAction)
			}
			if got := withoutLibrary.ReaderKey(key); got != app.ReaderKeyIgnored {
				t.Errorf("library off: the key results in %v, want it ignored", got)
			}
		})
	}
}

// Only a turn of the wheel scrolls, by app.WheelLines lines; no other mouse
// event is one.
func TestWheelLines(t *testing.T) {
	tests := []struct {
		name      string
		key       term.Key
		want      int
		wantWheel bool
	}{
		{"wheel down", term.MouseWheelDown, app.WheelLines, true},
		{"wheel up", term.MouseWheelUp, -app.WheelLines, true},
		{"left button", term.MouseLeft, 0, false},
		{"middle button", term.MouseMiddle, 0, false},
		{"right button", term.MouseRight, 0, false},
		{"release", term.MouseRelease, 0, false},
		{"a key that is not of the mouse", term.KeyArrowDown, 0, false},
		{"no key", 0, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines, isWheel := wheelLines(tt.key)
			if lines != tt.want || isWheel != tt.wantWheel {
				t.Errorf("wheelLines(%v) = %d, %v, want %d, %v", tt.key, lines, isWheel, tt.want, tt.wantWheel)
			}
		})
	}
	if app.WheelLines <= 0 {
		t.Errorf("a step of the wheel is %d lines: the wheel would not scroll, or the wrong way", app.WheelLines)
	}
}

func TestSortOrders(t *testing.T) {
	pairs := []struct {
		clui ui.SortOrder
		app  app.SortOrder
	}{
		{ui.SortNone, app.SortNone},
		{ui.SortAsc, app.SortAsc},
		{ui.SortDesc, app.SortDesc},
	}
	for _, p := range pairs {
		if got := appSort(p.clui); got != p.app {
			t.Errorf("appSort(%v) = %v, want %v", p.clui, got, p.app)
		}
		if got := cluiSort(p.app); got != p.clui {
			t.Errorf("cluiSort(%v) = %v, want %v", p.app, got, p.clui)
		}
	}

	// an order that neither knows is no order
	if got := appSort(ui.SortOrder(99)); got != app.SortNone {
		t.Errorf("appSort(99) = %v, want SortNone", got)
	}
	if got := cluiSort(app.SortOrder(99)); got != ui.SortNone {
		t.Errorf("cluiSort(99) = %v, want SortNone", got)
	}
}

func TestCluiAlign(t *testing.T) {
	for align, want := range map[app.Align]ui.Align{
		app.AlignLeft:   ui.AlignLeft,
		app.AlignRight:  ui.AlignRight,
		app.AlignCenter: ui.AlignCenter,
		// an alignment that is not known is the usual one
		app.Align(99): ui.AlignLeft,
	} {
		if got := cluiAlign(align); got != want {
			t.Errorf("cluiAlign(%v) = %v, want %v", align, got, want)
		}
	}
}

func TestColourAttribute(t *testing.T) {
	tests := []struct {
		colour cf.Colour
		want   term.Attribute
	}{
		{cf.Colour{}, term.ColorDefault},
		{cf.Colour{Name: cf.ColourBlack}, term.ColorBlack},
		{cf.Colour{Name: cf.ColourRed}, term.ColorRed},
		{cf.Colour{Name: cf.ColourGreen}, term.ColorGreen},
		{cf.Colour{Name: cf.ColourYellow}, term.ColorYellow},
		{cf.Colour{Name: cf.ColourBlue}, term.ColorBlue},
		{cf.Colour{Name: cf.ColourMagenta}, term.ColorMagenta},
		{cf.Colour{Name: cf.ColourCyan}, term.ColorCyan},
		{cf.Colour{Name: cf.ColourWhite}, term.ColorWhite},
		{cf.Colour{Name: cf.ColourDarkGray}, term.ColorDarkGray},
		{cf.Colour{Name: cf.ColourLightRed}, term.ColorLightRed},
		{cf.Colour{Name: cf.ColourLightGreen}, term.ColorLightGreen},
		{cf.Colour{Name: cf.ColourLightYellow}, term.ColorLightYellow},
		{cf.Colour{Name: cf.ColourLightBlue}, term.ColorLightBlue},
		{cf.Colour{Name: cf.ColourLightMagenta}, term.ColorLightMagenta},
		{cf.Colour{Name: cf.ColourLightCyan}, term.ColorLightCyan},
		{cf.Colour{Bold: true}, term.AttrBold},
		{cf.Colour{Underline: true}, term.AttrUnderline},
		{cf.Colour{Reverse: true}, term.AttrReverse},
		{cf.Colour{Name: cf.ColourGreen, Bold: true}, term.ColorGreen | term.AttrBold},
		{
			cf.Colour{Name: cf.ColourCyan, Bold: true, Underline: true, Reverse: true},
			term.ColorCyan | term.AttrBold | term.AttrUnderline | term.AttrReverse,
		},
		// a colour that the settings cannot give
		{cf.Colour{Name: cf.ColourName(99)}, term.ColorDefault},
		{cf.Colour{Name: cf.ColourName(-1), Bold: true}, term.AttrBold},
	}
	for _, tt := range tests {
		if got := colourAttribute(tt.colour); got != tt.want {
			t.Errorf("colourAttribute(%+v) = %#x, want %#x", tt.colour, got, tt.want)
		}
	}
}

// colourValues returns values of a colour of the settings of every kind:
// every word alone, every two and many of three words with every separator,
// in both cases of letters, with spaces around them, and what is no value.
func colourValues() []string {
	words := []string{
		"default", "black", "red", "green", "yellow", "blue", "magenta", "cyan", "white",
		"bold", "bright", "underline", "underlined", "reverse",
		// not known
		"", "purple", "grey", "light", "dark", "blink", "dim", "italic", "0", "#ff0000",
	}
	values := []string{
		" ", "  ", "+", "|", "++", "||", "+|", "| +", "\t", "red\tbold", "red,bold", "red;bold", "red-bold",
		"bold red", "red\nbold", " red ", "  bold   red  ", "red + bold", "red | bold", "red+ bold |reverse",
		"bold red+underline", "red+bold underline", "red|bold+underline", "red|bold underline", "red bold|underline",
		"green+underline+bold", "white reverse underlined bold", "bright green", "bright green+underline", "bold|reverse",
		"black red green yellow blue magenta cyan white", "black+red+green+yellow+blue+magenta+cyan+white+bold+underline+reverse",
		"RED", "Red", "rEd+BoLd", "BRIGHT GREEN", "Bright|Green", "DEFAULT",
		// the Kelvin sign is a capital k
		"BLACK", "blacK+bold",
		"<c:red>", "c:red", "textColor = red", "= red", "red = bold",
	}
	for i, a := range words {
		values = append(values, a, strings.ToUpper(a), " "+a+" ")
		for j, b := range words {
			for _, separator := range []string{" ", "+", "|", " + ", "  "} {
				values = append(values, a+separator+b)
			}
			// with a third word, for some of the pairs
			if (i+j)%3 == 0 {
				for k, c := range words {
					if (i+k)%4 == 0 {
						values = append(values, a+" "+b+" "+c, a+"+"+b+"+"+c, a+"|"+b+"|"+c, a+"+"+b+" "+c, a+" "+b+"|"+c)
					}
				}
			}
		}
	}
	return values
}

// The settings are read without clui now (config.ParseColour). For every
// value of a colour, what the reader is drawn in is what it was when clui's
// StringToColor read the value: the same attribute, and for a value that
// names no colour the terminal's own.
func TestConfiguredColoursAreWhatCluiMadeOfThem(t *testing.T) {
	values := colourValues()
	if len(values) < 3000 {
		t.Fatalf("only %d values to compare", len(values))
	}
	for _, value := range values {
		got, want := colourAttribute(cf.ParseColour(value)), ui.StringToColor(value)
		if got != want {
			t.Errorf("the colour %q is the attribute %#x, clui read it as %#x", value, got, want)
		}
		if got, want := orTerminal(got), orTerminal(want); got != want {
			t.Errorf("the colour %q is drawn as %#x, with clui it was %#x", value, got, want)
		}
	}
}

// The same for whatever a configuration file can hold.
func FuzzConfiguredColours(f *testing.F) {
	for _, value := range []string{"", "red", "bold red", "green+underline+bold", "white|red", "Bright Green", "purple", "a+b|c d"} {
		f.Add(value)
	}
	f.Fuzz(func(t *testing.T, value string) {
		if got, want := colourAttribute(cf.ParseColour(value)), ui.StringToColor(value); got != want {
			t.Errorf("the colour %q is the attribute %#x, clui read it as %#x", value, got, want)
		}
	})
}

// clui reads the names of the colours from a table that a program can
// change. This program does not: the table is the one the settings were
// always read with, and it is what config.ParseColour knows.
func TestCluiColourNamesAreTheOnesOfTheSettings(t *testing.T) {
	want := map[string]term.Attribute{
		"default": term.ColorDefault, "black": term.ColorBlack, "red": term.ColorRed, "green": term.ColorGreen,
		"yellow": term.ColorYellow, "blue": term.ColorBlue, "magenta": term.ColorMagenta, "cyan": term.ColorCyan,
		"white": term.ColorWhite, "bold": term.AttrBold, "bright": term.AttrBold, "underline": term.AttrUnderline,
		"underlined": term.AttrUnderline, "reverse": term.AttrReverse,
	}
	got := ui.GetColorMap()
	if len(got) != len(want) {
		t.Errorf("clui knows %d names of colours, want %d", len(got), len(want))
	}
	for name, attr := range want {
		if got[name] != attr {
			t.Errorf("clui reads %q as %#x, want %#x", name, got[name], attr)
		}
		if translated := colourAttribute(cf.ParseColour(name)); translated != attr {
			t.Errorf("the settings read %q as %#x, want %#x", name, translated, attr)
		}
	}
}

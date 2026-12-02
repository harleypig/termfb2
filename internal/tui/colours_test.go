package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	cf "github.com/harleypig/termreader/internal/config"
)

// The colours of the settings as escape sequences: what is written in front
// of the text of a row. The numbers are those of every terminal: 30 to 37
// for the text and 40 to 47 for the background in the order black, red,
// green, yellow, blue, magenta, cyan, white; 90 to 97 and 100 to 107 for the
// lighter ones; 1 for bold, 4 for underlined, 7 for reverse video.
func TestTextStyle(t *testing.T) {
	for _, tt := range []struct {
		text, back string
		want       string
	}{
		// nothing configured, or the terminal's own colours by name: no
		// escape sequence at all
		{"", "", ""},
		{"default", "default", ""},
		{"nosuch", "", ""},

		{"black", "", "30"},
		{"red", "", "31"},
		{"green", "", "32"},
		{"yellow", "", "33"},
		{"blue", "", "34"},
		{"magenta", "", "35"},
		{"cyan", "", "36"},
		{"white", "", "37"},
		{"", "black", "40"},
		{"", "red", "41"},
		{"", "blue", "44"},
		{"", "white", "47"},
		{"green", "blue", "32;44"},
		{"black", "green", "30;42"},
		{"default", "blue", "44"},

		// the ways the text is drawn
		{"bold red", "", "1;31"},
		{"bright red", "", "1;31"},
		{"red+bold", "", "1;31"},
		{"bold", "", "1"},
		{"underline", "", "4"},
		{"green+underline+bold", "", "1;4;32"},
		{"reverse", "", "7"},
		{"white reverse underlined bold", "black", "1;4;7;37;40"},
		// either colour reverses both
		{"red", "reverse blue", "7;31;44"},
		{"reverse red", "reverse blue", "7;31;44"},

		// a bold background is the lighter colour
		{"", "bold blue", "104"},
		{"", "bright black", "100"},
		{"red", "bold white", "31;107"},
		{"bold red", "bold blue", "1;31;104"},
		// without a colour there is nothing to make lighter
		{"", "bold", ""},
		// and a background is not underlined
		{"", "underline blue", "44"},
		{"", "underline", ""},

		// two names in one value: the lighter colours of the settings
		{"white red", "", "91"},
		{"white blue", "", "94"},
		{"white black", "", "90"},
		{"", "white red", "101"},
		{"", "bold white red", "101"},
	} {
		style := textStyle(cf.ParseColour(tt.text), cf.ParseColour(tt.back))

		got := strings.Join(style, ";")
		if got != tt.want {
			t.Errorf("textColor %q, backColor %q: the style is %q, want %q", tt.text, tt.back, got, tt.want)
		}
		// drawn text: the sequence, the text, and everything back to the
		// terminal's own; nothing around text that has no style
		want := "text"
		if tt.want != "" {
			want = "\x1b[" + tt.want + "m" + "text" + "\x1b[m"
		}
		if drawn := style.Styled("text"); drawn != want {
			t.Errorf("textColor %q, backColor %q: the text is drawn as %q, want %q", tt.text, tt.back, drawn, want)
		}
	}
}

// Every colour the settings can hold is one of the sixteen of a terminal,
// in the order terminals number them; the terminal's own is none of them.
func TestTerminalColour(t *testing.T) {
	want := map[cf.ColourName]ansi.BasicColor{
		cf.ColourBlack: ansi.Black, cf.ColourRed: ansi.Red, cf.ColourGreen: ansi.Green, cf.ColourYellow: ansi.Yellow,
		cf.ColourBlue: ansi.Blue, cf.ColourMagenta: ansi.Magenta, cf.ColourCyan: ansi.Cyan, cf.ColourWhite: ansi.White,
		cf.ColourDarkGray: ansi.BrightBlack, cf.ColourLightRed: ansi.BrightRed, cf.ColourLightGreen: ansi.BrightGreen,
		cf.ColourLightYellow: ansi.BrightYellow, cf.ColourLightBlue: ansi.BrightBlue, cf.ColourLightMagenta: ansi.BrightMagenta,
		cf.ColourLightCyan: ansi.BrightCyan,
	}
	for name, colour := range want {
		if got, ok := terminalColour(name); !ok || got != colour {
			t.Errorf("terminalColour(%d) = %d, %v; want %d", name, got, ok, colour)
		}
	}
	for _, name := range []cf.ColourName{cf.ColourDefault, -1, cf.ColourLightCyan + 1, 100} {
		if got, ok := terminalColour(name); ok {
			t.Errorf("terminalColour(%d) = %d, want no colour", name, got)
		}
	}
}

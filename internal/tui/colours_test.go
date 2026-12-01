package tui

import (
	"testing"

	ui "github.com/VladimirMarkelov/clui"
	cf "github.com/harleypig/termfb2/internal/config"
	term "github.com/nsf/termbox-go"
)

// termDefault must be a value that clui does not take for "use the theme"
// and in which termbox finds neither a colour nor a style.
func TestTermDefaultIsNoColourAndNoStyle(t *testing.T) {
	if termDefault == ui.ColorDefault {
		t.Errorf("termDefault is clui's ColorDefault: clui would use its theme")
	}
	// the bits termbox reads a colour from, in any of its output modes but
	// RGB (which clui does not use)
	if colour := termDefault & 0x1FF; colour != term.ColorDefault {
		t.Errorf("termDefault has the colour %d for termbox, want its default colour", colour)
	}
	styles := term.AttrBold | term.AttrBlink | term.AttrHidden | term.AttrDim |
		term.AttrUnderline | term.AttrCursive | term.AttrReverse
	if termDefault&styles != 0 {
		t.Errorf("termDefault has the style bits %#x", termDefault&styles)
	}
	if selected&styles != term.AttrReverse || selected&0x1FF != term.ColorDefault {
		t.Errorf("selected = %#x, want reverse video of the default colour", selected)
	}
}

// clui must hand the value on as it is, without asking its theme (there is
// none here: the UI is not started).
func TestTermDefaultPassesClui(t *testing.T) {
	for _, id := range []string{ui.ColorViewText, ui.ColorViewBack, ui.ColorEditText, ui.ColorEditActiveBack, ui.ColorTableText} {
		if got := ui.RealColor(termDefault, "", id); got != termDefault {
			t.Errorf("clui turns termDefault into %#x for %s", got, id)
		}
	}
}

func TestOrTerminal(t *testing.T) {
	if got := orTerminal(term.ColorDefault); got != termDefault {
		t.Errorf("no colour configured: %#x, want termDefault", got)
	}
	if got := orTerminal(ui.StringToColor("default")); got != termDefault {
		t.Errorf("the colour \"default\": %#x, want termDefault", got)
	}
	for _, colour := range []term.Attribute{term.ColorBlack, term.ColorRed, term.ColorWhite, term.ColorGreen | term.AttrBold} {
		if got := orTerminal(colour); got != colour {
			t.Errorf("orTerminal(%#x) = %#x, want the colour itself", colour, got)
		}
	}

	// as the reader gets its colours from the settings
	if got := orTerminal(colourAttribute(cf.Colour{})); got != termDefault {
		t.Errorf("a colour the settings do not name: %#x, want termDefault", got)
	}
	for value, want := range map[string]term.Attribute{
		"default":   termDefault,
		"":          termDefault,
		"nosuch":    termDefault,
		"black":     term.ColorBlack,
		"white":     term.ColorWhite,
		"bold red":  term.ColorRed | term.AttrBold,
		"bold":      term.AttrBold,
		"underline": term.AttrUnderline,
	} {
		if got := orTerminal(colourAttribute(cf.ParseColour(value))); got != want {
			t.Errorf("the colour %q of the settings: %#x, want %#x", value, got, want)
		}
	}
}

// Every widget of a window gets the terminal's colours, and the widgets
// whose theme colours cannot be set get a painter behind them.
func TestUseTerminalColours(t *testing.T) {
	window := ui.CreateWindow(0, 0, 12, 7, "")
	window.SetPack(ui.Vertical)
	table := ui.CreateTableView(window, minWidth, minHeight, 1)
	label := ui.CreateLabel(window, 1, 1, "", ui.Fixed)
	frame := ui.CreateFrame(window, 16, 4, ui.BorderNone, ui.Fixed)
	button := ui.CreateButton(frame, ui.AutoSize, ui.AutoSize, "Cancel", ui.Fixed)
	// a table in the wrapper the library dialog uses
	wrapped := ui.CreateTableView(nil, minWidth, minHeight, 1)
	wrapped.SetParent(frame)
	frame.AddChild(&tableControl{TableView: wrapped})
	minW, minH := window.MinimalSize()

	useTerminalColours(window)

	for name, control := range map[string]ui.Control{"window": window, "table": table, "label": label, "frame": frame, "button": button, "wrapped table": wrapped} {
		if control.TextColor() != termDefault || control.BackColor() != termDefault {
			t.Errorf("%s: colours %#x on %#x, want termDefault", name, control.TextColor(), control.BackColor())
		}
	}
	if fg, _ := button.ActiveColors(); fg != termDefault {
		t.Errorf("active button: text colour %#x, want termDefault", fg)
	}

	painters := func(control ui.Control) (n int) {
		for _, child := range control.Children() {
			if _, ok := child.(*painter); ok {
				n++
			}
		}
		return n
	}
	if painters(window) != 1 {
		t.Errorf("the window has %d painters, want one for the table", painters(window))
	}
	if painters(frame) != 2 {
		t.Errorf("the frame has %d painters, want one for the button and one for the wrapped table", painters(frame))
	}
	// The painters take no room.
	if w, h := window.MinimalSize(); w != minW || h != minH {
		t.Errorf("smallest size of the window = %dx%d, was %dx%d without painters", w, h, minW, minH)
	}
}

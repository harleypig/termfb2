package config

import "testing"

// The values of a colour as they have always been read. That the display
// draws them as before is tested where the display is (package tui).
func TestParseColour(t *testing.T) {
	tests := []struct {
		value string
		want  Colour
	}{
		// the names of the colours
		{"default", Colour{}},
		{"black", Colour{Name: ColourBlack}},
		{"red", Colour{Name: ColourRed}},
		{"green", Colour{Name: ColourGreen}},
		{"yellow", Colour{Name: ColourYellow}},
		{"blue", Colour{Name: ColourBlue}},
		{"magenta", Colour{Name: ColourMagenta}},
		{"cyan", Colour{Name: ColourCyan}},
		{"white", Colour{Name: ColourWhite}},

		// the ways the text is drawn, alone and with a colour
		{"bold", Colour{Bold: true}},
		{"bright", Colour{Bold: true}},
		{"underline", Colour{Underline: true}},
		{"underlined", Colour{Underline: true}},
		{"reverse", Colour{Reverse: true}},
		{"bold red", Colour{Name: ColourRed, Bold: true}},
		{"red bold", Colour{Name: ColourRed, Bold: true}},
		{"bright green", Colour{Name: ColourGreen, Bold: true}},
		{"bold bright blue", Colour{Name: ColourBlue, Bold: true}},
		{"green underline bold", Colour{Name: ColourGreen, Bold: true, Underline: true}},
		{"white reverse underlined bold", Colour{Name: ColourWhite, Bold: true, Underline: true, Reverse: true}},
		{"default bold", Colour{Bold: true}},

		// the three separators
		{"green+underline+bold", Colour{Name: ColourGreen, Bold: true, Underline: true}},
		{"green|underline|bold", Colour{Name: ColourGreen, Bold: true, Underline: true}},
		{"red + bold", Colour{Name: ColourRed, Bold: true}},
		{"red | bold", Colour{Name: ColourRed, Bold: true}},
		{"red  bold", Colour{Name: ColourRed, Bold: true}},
		{"red+", Colour{Name: ColourRed}},
		{"+red", Colour{Name: ColourRed}},
		{"red++bold", Colour{Name: ColourRed, Bold: true}},
		// only one of them separates the words of a value: "+" before "|"
		// before the space
		{"bold red+underline", Colour{Underline: true}},
		{"red+bold underline", Colour{Name: ColourRed}},
		{"red|bold+underline", Colour{Underline: true}},
		{"red|bold underline", Colour{Name: ColourRed}},
		{"red bold|underline", Colour{Underline: true}},

		// the case of the letters
		{"RED", Colour{Name: ColourRed}},
		{"Bright Green", Colour{Name: ColourGreen, Bold: true}},
		{"rEd+BoLd", Colour{Name: ColourRed, Bold: true}},

		// what is not known is left out
		{"", Colour{}},
		{" ", Colour{}},
		{"+", Colour{}},
		{"purple", Colour{}},
		{"purple bold", Colour{Bold: true}},
		{"dark red", Colour{Name: ColourRed}},
		{"light gray", Colour{}},
		{"grey", Colour{}},
		{"#ff0000", Colour{}},
		{"1", Colour{}},
		{"red,bold", Colour{}},
		{"red;bold", Colour{}},
		{"red-bold", Colour{}},
		// only spaces are taken off a word
		{"red\tbold", Colour{}},
		{"red+\tbold", Colour{Name: ColourRed}},
		{"bold red", Colour{}},

		// two colours in one value: their numbers bit by bit
		{"red red", Colour{Name: ColourRed}},
		{"red green", Colour{Name: ColourGreen}},
		{"green red", Colour{Name: ColourGreen}},
		{"red blue", Colour{Name: ColourCyan}},
		{"red yellow", Colour{Name: ColourMagenta}},
		{"black red", Colour{Name: ColourGreen}},
		{"default red", Colour{Name: ColourRed}},
		{"white black", Colour{Name: ColourDarkGray}},
		{"white red", Colour{Name: ColourLightRed}},
		{"white green", Colour{Name: ColourLightGreen}},
		{"white yellow", Colour{Name: ColourLightYellow}},
		{"white blue", Colour{Name: ColourLightBlue}},
		{"white magenta", Colour{Name: ColourLightMagenta}},
		{"white cyan", Colour{Name: ColourLightCyan}},
		{"white+cyan+bold", Colour{Name: ColourLightCyan, Bold: true}},
		{"black red green yellow blue magenta cyan white", Colour{Name: ColourLightCyan}},
	}
	for _, tt := range tests {
		if got := ParseColour(tt.value); got != tt.want {
			t.Errorf("ParseColour(%q) = %+v, want %+v", tt.value, got, tt.want)
		}
	}
}

// The numbers of the colours are what two names in one value are combined
// by: they must not change.
func TestColourNameNumbers(t *testing.T) {
	names := []ColourName{
		ColourDefault, ColourBlack, ColourRed, ColourGreen, ColourYellow, ColourBlue, ColourMagenta, ColourCyan,
		ColourWhite, ColourDarkGray, ColourLightRed, ColourLightGreen, ColourLightYellow, ColourLightBlue,
		ColourLightMagenta, ColourLightCyan,
	}
	for want, name := range names {
		if int(name) != want {
			t.Errorf("colour %d of the list has the number %d", want, int(name))
		}
	}

	// whatever names a value has, it is one of these colours
	for a := range colourNames {
		for b := range colourNames {
			if got := ParseColour(a + " " + b).Name; got < ColourDefault || got > ColourLightCyan {
				t.Errorf("ParseColour(%q) is the colour %d, which has no name", a+" "+b, int(got))
			}
		}
	}
}

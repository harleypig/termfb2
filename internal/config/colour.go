package config

import "strings"

// ColourName is one of the colours a terminal has.
//
// The numbers are part of how a value of the settings is read (see
// ParseColour) and must stay as they are: the terminal's own colour is 0,
// the eight colours that have a name in the settings follow in the order
// terminals number them, and after them come seven lighter ones. A lighter
// colour has no name in the settings; it is what two names in one value can
// add up to.
type ColourName int

const (
	// ColourDefault is the colour the terminal uses on its own.
	ColourDefault ColourName = iota
	ColourBlack
	ColourRed
	ColourGreen
	ColourYellow
	ColourBlue
	ColourMagenta
	ColourCyan
	ColourWhite
	ColourDarkGray
	ColourLightRed
	ColourLightGreen
	ColourLightYellow
	ColourLightBlue
	ColourLightMagenta
	ColourLightCyan
)

// Colour is a colour of the settings, for the text or for what is behind it:
// one of the colours of a terminal and the ways the text is drawn in it. The
// zero value is the terminal's own colour drawn in no special way, which is
// also what a colour is that the settings do not name.
//
// The display turns it into whatever it draws with.
type Colour struct {
	// Name is the colour itself.
	Name ColourName
	// Bold is set by "bold" and by "bright": many terminals show bold text
	// in a brighter colour, and some show nothing else of it.
	Bold bool
	// Underline is set by "underline" and by "underlined".
	Underline bool
	// Reverse is set by "reverse": the colours of the text and of what is
	// behind it change places.
	Reverse bool
}

// colourNames are the colours that have a name in the settings.
var colourNames = map[string]ColourName{
	"default": ColourDefault,
	"black":   ColourBlack,
	"red":     ColourRed,
	"green":   ColourGreen,
	"yellow":  ColourYellow,
	"blue":    ColourBlue,
	"magenta": ColourMagenta,
	"cyan":    ColourCyan,
	"white":   ColourWhite,
}

// ParseColour reads the value of a colour of the settings (textColor,
// backColor): the name of a colour, and with it any of the words bold,
// bright, underline, underlined and reverse. "red", "bold red" and
// "green+underline+bold" are such values.
//
// Every configuration file that was read before is read as before, so the
// rules are the ones the values always had, also where nobody would have
// made them so:
//
//   - The words are separated by "+" if there is one in the value, else by
//     "|" if there is one, else by spaces. Only one of the three separates
//     the words of a value: in "bold red+underline" the first word is
//     "bold red", which is no colour.
//   - Spaces around a word do not count, nor does the case of its letters.
//   - A word that is not known is left out. A value without a known word is
//     the terminal's own colour.
//   - The names of two colours in one value are not an error and the last
//     one does not win: their numbers (see ColourName) are combined bit by
//     bit. "red green" is green, "red blue" is cyan, and "white" with
//     another colour is a lighter one: "white red" is light red.
func ParseColour(value string) Colour {
	colour, _, _ := parseColourWords(value)
	return colour
}

// parseColourWords is ParseColour that also returns the words of value it
// left out, and whether value had a word it knows. Empty words, as between
// two spaces, are not counted as either.
func parseColourWords(value string) (colour Colour, unknown []string, known bool) {
	separator := " "
	switch {
	case strings.Contains(value, "+"):
		separator = "+"
	case strings.Contains(value, "|"):
		separator = "|"
	}

	for _, word := range strings.Split(value, separator) {
		trimmed := strings.Trim(word, " ")
		word = strings.ToLower(trimmed)
		switch word {
		case "":
		case "bold", "bright":
			colour.Bold = true
		case "underline", "underlined":
			colour.Underline = true
		case "reverse":
			colour.Reverse = true
		default:
			name, ok := colourNames[word]
			if !ok {
				unknown = append(unknown, trimmed)
				continue
			}
			colour.Name |= name
		}
		if word != "" {
			known = true
		}
	}

	return colour, unknown, known
}

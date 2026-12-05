package config

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// How the reader shows the styles of a book's text (readerStyles, issue
// #191): italic, bold and the rest, each in a look of its own. The setting
// has two forms, told apart by the colon, which only the second has:
//
//   - the plain form, on or off as every on/off option is written: on, the
//     default, shows each kind of text in its default look (DefaultLook);
//     off shows all of it as plain text.
//   - the expressive form, a list of kind:look, separated by spaces or
//     commas: "italic:underline bold:yellow+bold fixed:plain". A look is
//     words joined by "+": the attributes bold, dim, italic, underline and
//     strike, and a colour of the text; plain is no look at all. A kind the
//     list does not name keeps its default look, and of a kind named twice
//     the last one counts.

// StyleKind is a kind of text the reader can show in a look of its own.
// Which marks of a book are shown as which kind is the reader's to say
// (package app); the settings say only how each kind looks.
type StyleKind int

// The kinds of text, in the order the messages name them.
const (
	// StyleItalic is text set in italics.
	StyleItalic StyleKind = iota
	// StyleBold is text set in bold.
	StyleBold
	// StyleBoldItalic is text that is both. Its default is the look of
	// italic and that of bold together, as they are set.
	StyleBoldItalic
	// StyleUnderline is underlined text.
	StyleUnderline
	// StyleStruck is text struck through.
	StyleStruck
	// StyleFixed is text in a fixed-width face, as computer code: every
	// face of a terminal is fixed-width, so it needs a look of its own.
	StyleFixed
	// StyleSmallCaps is text a book's styles set in small capitals: it is
	// drawn in capitals letter for letter, and its default look is plain,
	// as the capitals already set it apart.
	StyleSmallCaps

	// styleKinds is the number of kinds
	styleKinds
)

// styleNames are the names of the kinds in the setting, by StyleKind.
var styleNames = [styleKinds]string{"italic", "bold", "bolditalic", "underline", "struck", "fixed", "smallcaps"}

// String returns the name of the kind in the setting.
func (k StyleKind) String() string {
	if k < 0 || k >= styleKinds {
		return fmt.Sprintf("style %d", int(k))
	}
	return styleNames[k]
}

// StyleKinds returns every kind, in the order of the setting's messages.
func StyleKinds() []StyleKind {
	kinds := make([]StyleKind, styleKinds)
	for k := range kinds {
		kinds[k] = StyleKind(k)
	}
	return kinds
}

// Look is how text of a kind is drawn: attributes of the terminal, and a
// colour of the text. The zero value is plain text: the text drawn as the
// rest of the book is, in textColor and backColor. A terminal that cannot
// show an attribute shows the text without it. The display turns a look
// into whatever it draws with.
type Look struct {
	Bold, Dim, Italic, Underline, Strike bool
	// Colour is the colour of the text; ColourDefault keeps textColor.
	Colour ColourName
}

// Plain tells whether the look is plain text.
func (l Look) Plain() bool {
	return l == Look{}
}

// With returns the look of text that has both looks: every attribute of
// either, and the colour of other where it has one, else that of l.
func (l Look) With(other Look) Look {
	l.Bold = l.Bold || other.Bold
	l.Dim = l.Dim || other.Dim
	l.Italic = l.Italic || other.Italic
	l.Underline = l.Underline || other.Underline
	l.Strike = l.Strike || other.Strike
	if other.Colour != ColourDefault {
		l.Colour = other.Colour
	}
	return l
}

// String returns the look as the setting writes it: its words joined by
// "+", or plain.
func (l Look) String() string {
	var words []string
	for _, w := range []struct {
		on   bool
		word string
	}{{l.Bold, "bold"}, {l.Dim, "dim"}, {l.Italic, "italic"}, {l.Underline, "underline"}, {l.Strike, "strike"}} {
		if w.on {
			words = append(words, w.word)
		}
	}
	if l.Colour != ColourDefault && int(l.Colour) < len(colourChoices) {
		words = append(words, colourChoices[l.Colour])
	}
	if len(words) == 0 {
		return "plain"
	}
	return strings.Join(words, "+")
}

// defaultLooks are the looks of the kinds where the setting names none.
// Bold italic has none of its own: it is the looks of italic and bold
// together (Styles.Look).
var defaultLooks = [styleKinds]Look{
	StyleItalic:    {Italic: true},
	StyleBold:      {Bold: true},
	StyleUnderline: {Underline: true},
	StyleStruck:    {Strike: true},
	StyleFixed:     {Dim: true},
}

// DefaultLook returns the look of a kind with readerStyles on and nothing
// more said of it.
func DefaultLook(kind StyleKind) Look {
	return Styles{}.Look(kind)
}

// Styles is the value of readerStyles. The zero value is the default: on,
// every kind in its default look.
type Styles struct {
	// text is the value as it was written; set tells that it was written
	// at all.
	text string
	set  bool
	off  bool
	// looks are the looks the expressive form gives, where given says it
	// gives one.
	looks [styleKinds]Look
	given [styleKinds]bool
}

// On tells whether the reader shows styles at all.
func (s Styles) On() bool {
	return !s.off
}

// Look returns the look of a kind: plain with the setting off, the look the
// setting gives the kind, or its default. Bold italic without a look of its
// own is the look of italic with that of bold.
func (s Styles) Look(kind StyleKind) Look {
	switch {
	case s.off || kind < 0 || kind >= styleKinds:
		return Look{}
	case s.given[kind]:
		return s.looks[kind]
	case kind == StyleBoldItalic:
		return s.Look(StyleItalic).With(s.Look(StyleBold))
	}
	return defaultLooks[kind]
}

// Plain tells whether the setting is in the plain form, on or off.
func (s Styles) Plain() bool {
	return !strings.Contains(s.text, ":")
}

// String returns the value of the setting as it was written, or on for the
// default.
func (s Styles) String() string {
	if !s.set {
		return onOffChoices[1]
	}
	return s.text
}

// stylesText returns the value of readerStyles for the list of settings:
// on or off in the plain form, else the value as it is written.
func stylesText(s Styles) string {
	if s.Plain() {
		return onOff(s.On())
	}
	return s.text
}

// readStyles reads the value of readerStyles and reports what is wrong with
// it. A wrong value changes nothing: old, what the option was, is returned.
// See setOption for fromFile.
func readStyles(report func(string, ...any), value string, old Styles, fromFile bool) Styles {
	styles, problem := parseStyles(value)
	if problem == "" {
		return styles
	}

	stays := ""
	if fromFile {
		stays = fmt.Sprintf(". It stays %q", stylesText(old))
	}
	report("readerStyles = %q: %s%s", value, problem, stays)
	return old
}

// parseStyles reads a value of readerStyles, and returns what is wrong with
// it, or "".
func parseStyles(value string) (Styles, string) {
	if !strings.Contains(value, ":") {
		on, ok := parseBool(value)
		if !ok {
			return Styles{}, "is not on or off; use 1, on or true, or 0, off or false, or say how each kind looks, as in italic:underline bold:yellow"
		}
		return Styles{text: value, set: true, off: !on}, ""
	}

	styles := Styles{text: value, set: true}
	// Spaces around ":" and "+" are dropped before the value is split at
	// spaces, so "italic : underline + cyan" is one kind:look as it reads,
	// and not three parts of which none says what it is.
	joined := spacedJoin.ReplaceAllString(value, "$1")
	for _, part := range strings.FieldsFunc(joined, func(r rune) bool { return r == ',' || unicode.IsSpace(r) }) {
		name, words, ok := strings.Cut(part, ":")
		if !ok {
			return Styles{}, fmt.Sprintf("%q is no kind:look, as in italic:underline", part)
		}
		kind, ok := styleKindNamed(name)
		if !ok {
			return Styles{}, fmt.Sprintf("%q is none of %s", name, nameList(styleNames[:]))
		}
		// "italic: bold:yellow" is joined into this part; the look of the
		// first kind is what is missing, not a look called "bold:yellow".
		if next, _, found := strings.Cut(words, ":"); found {
			if _, isKind := styleKindNamed(next); isKind {
				return Styles{}, fmt.Sprintf("%q: the look of %s is missing before %s", part, name, words)
			}
		}
		look, problem := parseLook(words)
		if problem != "" {
			return Styles{}, fmt.Sprintf("%q: %s", part, problem)
		}
		styles.looks[kind], styles.given[kind] = look, true
	}
	return styles, ""
}

// spacedJoin is a ":" or a "+" of a value of readerStyles with the spaces
// around it.
var spacedJoin = regexp.MustCompile(`\s*([:+])\s*`)

// styleKindNamed returns the kind called name, in any letter case.
func styleKindNamed(name string) (StyleKind, bool) {
	for k, n := range styleNames {
		if strings.EqualFold(name, n) {
			return StyleKind(k), true
		}
	}
	return 0, false
}

// lookWords are the words of a look besides the colours.
var lookWords = []string{"bold", "dim", "italic", "underline", "strike", "plain"}

// parseLook reads a look, words joined by "+", and returns what is wrong
// with it, or "".
func parseLook(value string) (Look, string) {
	var look Look
	colour := ""
	plain := false
	for _, word := range strings.Split(value, "+") {
		switch w := strings.ToLower(word); w {
		case "bold":
			look.Bold = true
		case "dim":
			look.Dim = true
		case "italic":
			look.Italic = true
		case "underline", "underlined":
			look.Underline = true
		case "strike", "struck":
			look.Strike = true
		case "plain":
			plain = true
		case "":
			return Look{}, "a look is missing; plain shows the kind as plain text"
		case "reverse":
			return Look{}, "reverse is how the matches of a search are shown, and no look of a kind"
		default:
			name, ok := colourNames[w]
			if !ok {
				return Look{}, fmt.Sprintf("%q is none of %s, nor a colour: %s", word, nameList(lookWords), nameList(colourChoices))
			}
			if colour != "" {
				return Look{}, fmt.Sprintf("two colours, %s and %s", colour, w)
			}
			colour, look.Colour = w, name
		}
	}
	if plain && !look.Plain() {
		return Look{}, "plain is no look at all, and goes with nothing else"
	}
	return look, ""
}

// nameList is names for a message: "a, b and c".
func nameList(names []string) string {
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

package fb2text

import (
	"sort"
	"strconv"
	"strings"
)

// The normal form of a book's styles (#190): what the book asks its text to
// look like, handed on beside the text the way marks and boxes are, so that
// a front end reads a few named properties and never sees CSS.
//
// It travels in two parts, both in Styles, handed back beside the lines and
// never inside them, so that a parse without the form costs what it did.
// Table holds the distinct looks a book uses, one number each: the same
// look asked for twice is the same number. Lines holds, for each line by
// its index, the look of its block and the stretches of its text whose
// look differs from the block's. Nothing in it changes the text: hidden
// text stays in the line, with a look that says so, and capitals are said,
// never written into the text.
//
// The properties that pass from an element to those inside it are those
// CSS inherits: slant, weight, small capitals, changed letters, colour,
// face, size, alignment, first-line indent, white space, list numbering
// and visibility; lines (underline and the like) add up from every element
// around, and a hidden block hides what is in it. Space, borders, display,
// background, raised, position and the properties outside the form do not
// pass inward.
//
// A parser that knows no stylesheets gives the form of its tags alone
// (FormOfMarks); the EPUB parser gives the form of the book's stylesheets
// over the same base (BaseMarkLook).

// Length is a length as the book writes it: a number and its unit ("em",
// "px", "%", "" for a bare number such as 0), or a keyword in Unit with Num
// 0 ("auto", "smaller"). Said is false for a length the book does not give.
// A zero length is kept as 0 with no unit, whatever unit it was written in.
type Length struct {
	Num  float64
	Unit string
	Said bool
}

// String returns the length as written: "1em", "0", "auto"; "" if not said.
func (l Length) String() string {
	if !l.Said {
		return ""
	}
	if l.Num == 0 && l.Unit != "" && !isUnit(l.Unit) {
		return l.Unit
	}
	return strconv.FormatFloat(l.Num, 'f', -1, 64) + l.Unit
}

// isUnit tells whether u is a unit of a number rather than a keyword.
func isUnit(u string) bool {
	switch u {
	case "%", "em", "rem", "ex", "ch", "px", "pt", "pc", "cm", "mm", "in",
		"q", "vw", "vh", "vmin", "vmax":
		return true
	}
	return false
}

// Border is what a book says about one side of a block's border: its style
// ("solid", "none", ...), width and colour, each "" or not Said where the
// book does not give it.
type Border struct {
	Style string
	Width Length
	Color string
}

// said tells whether anything is said about the side.
func (b Border) said() bool {
	return b.Style != "" || b.Width.Said || b.Color != ""
}

// Style is one look of the table: the properties a book can ask of its text,
// each empty (or not Said) where it is not said, so that a rule can undo
// another without a value being made up. Strings hold the book's keyword in
// lower case. The first group passes from a block to what is inside it (see
// Run); the rest belong to the element that says them.
type Style struct {
	// Slant is "italic", "oblique" or "upright".
	Slant string
	// Weight is 1 to 1000; 400 is not bold, 700 bold; 0 is not said.
	Weight int
	// Lines is "none" or the lines drawn, of "underline", "line-through"
	// and "overline", in that order, separated by a space.
	Lines string
	// SmallCaps is "small-caps" or "normal".
	SmallCaps string
	// Transform is how letters are changed: "uppercase", "lowercase",
	// "capitalize" or "none". The text is never changed.
	Transform string
	// Color is the colour of the text: "#rrggbb" where the book gives
	// red, green and blue, else its word as written ("red").
	Color string
	// Face is the faces named, in their letter case and without their
	// quotes, joined by ", ": "monospace", "Iowan Old Style, serif".
	Face string
	// Size is the size of the text as the book writes it, relative to the
	// text around it where the book gives it so ("0.8em", "smaller").
	Size Length

	// Background is the colour behind the text, as Color.
	Background string
	// Raise is "super", "sub", "baseline", or a length as written.
	Raise string
	// Align is "left", "right", "center", "justify", "start" or "end".
	Align string
	// Indent is the indent of the first row, negative for a hanging one.
	Indent Length
	// Margin and Padding are the space outside and inside the border, top,
	// right, bottom and left. On a line they hold the space of every block
	// the line is in (see Line.Style).
	Margin, Padding [4]Length
	// Border is the border on each side, top, right, bottom and left.
	Border [4]Border
	// Display is "none" for a block left out, or the book's other word;
	// Visibility is "hidden" for one that is invisible but takes its
	// space, or "visible".
	Display, Visibility string
	// Position and Left say where a block is placed: Standard Ebooks puts
	// text for screen readers off the page with "absolute" and -999em.
	Position string
	Left     Length
	// WhiteSpace is "pre", "pre-wrap", "pre-line" and the like: lines kept
	// as written; "normal" or "nowrap" otherwise.
	WhiteSpace string
	// BreakBefore and BreakAfter are "page", "always" and the like for a
	// new page before or after the block, or "auto", "avoid".
	BreakBefore, BreakAfter string
	// ListStyle is the numbering of a list's items: "decimal", "disc",
	// "none".
	ListStyle string
	// Other holds each property outside those above as the book gives it,
	// "name: value", sorted by name and separated by "; ". It is carried
	// unresolved, for a front end that wants it.
	Other string
}

// Run returns the properties of the style that make the look of a stretch
// of text: slant, weight, lines, small capitals, changed letters, colour,
// face and size. The rest are left out.
func (s Style) Run() Style {
	return Style{Slant: s.Slant, Weight: s.Weight, Lines: s.Lines, SmallCaps: s.SmallCaps,
		Transform: s.Transform, Color: s.Color, Face: s.Face, Size: s.Size}
}

// StyleSpan is a stretch of a line's text whose look differs from the
// line's: the bytes of Span, and the number of its look in the table.
type StyleSpan struct {
	Span
	Style int
}

// PassedOver is a part of a book's styles that was not read, and why: a
// stylesheet that is too large, a bound of the reading that was reached, a
// kind of selector not read yet.
type PassedOver struct {
	What, Why string
}

// LineLook is the form of one line: the number of its block's look, and the
// stretches of its text whose look differs, in the order of the text. 0 and
// nil for a line the book gives no look.
type LineLook struct {
	Style  int
	Styles []StyleSpan
}

// MaxStyles is how many distinct looks a book may have, the empty style
// not counted. A look past it is not added: where the text has one, the
// form says nothing (style 0), and the table says it is full. An honest
// book has a few dozen. A variable for the tests.
var MaxStyles = 4096

// maxOrigins is how many places a look is noted to come from.
const maxOrigins = 8

// Styles is the table of a book's looks. Table[0] is the empty style, which
// says nothing: the style of a line or stretch the book gives no look. For
// each look Origins holds where it came from (a selector and its
// stylesheet, a style attribute, the base of a tag), at most a few places,
// in the order first found. Lines is the form of each line of the book, by
// the line's index. PassedOver is what was not read, in the order it was
// met.
type Styles struct {
	Table      []Style
	Origins    [][]string
	Lines      []LineLook
	PassedOver []PassedOver

	index map[Style]int
	full  bool
}

// NewStyles returns an empty table: the empty style alone.
func NewStyles() *Styles {
	return &Styles{Table: []Style{{}}, Origins: [][]string{nil}, index: map[Style]int{{}: 0}}
}

// Intern returns the number of the look s, adding it if it is new, and
// notes the origins given for it. Past MaxStyles a new look gets 0, and the
// table is noted full in PassedOver once.
func (t *Styles) Intern(s Style, origins ...string) int {
	n, ok := t.index[s]
	if !ok {
		if len(t.Table)-1 >= MaxStyles {
			if !t.full {
				t.full = true
				t.PassedOver = append(t.PassedOver, PassedOver{What: "looks", Why: "more than " +
					strconv.Itoa(MaxStyles) + " distinct looks: those past the bound say nothing"})
			}
			return 0
		}
		n = len(t.Table)
		t.Table = append(t.Table, s)
		t.Origins = append(t.Origins, nil)
		t.index[s] = n
	}
	if n == 0 {
		return 0
	}
	for _, o := range origins {
		if len(t.Origins[n]) >= maxOrigins {
			break
		}
		if o != "" && !contains(t.Origins[n], o) {
			t.Origins[n] = append(t.Origins[n], o)
		}
	}
	return n
}

// PassOver notes a part of the styles that was not read, once however often
// it is met.
func (t *Styles) PassOver(what, why string) {
	p := PassedOver{What: what, Why: why}
	for _, have := range t.PassedOver {
		if have == p {
			return
		}
	}
	t.PassedOver = append(t.PassedOver, p)
}

func contains(list []string, s string) bool {
	for _, have := range list {
		if have == s {
			return true
		}
	}
	return false
}

// baseLooks are the looks the base gives each kind of mark: the look the
// reader shows it in today (#191), so that a book that asks for nothing
// looks as it did. Kinds that are shown as plain text have none.
var baseLooks = map[MarkKind]Style{
	Emphasised: {Slant: "italic"}, Italic: {Slant: "italic"}, Cited: {Slant: "italic"},
	Strong: {Weight: 700}, Bold: {Weight: 700},
	Underlined: {Lines: "underline"}, Inserted: {Lines: "underline"},
	Struck: {Lines: "line-through"}, Deleted: {Lines: "line-through"},
	Code: {Face: "monospace"},
}

// BaseMarkLook returns the look the base gives a kind of mark; the empty
// style for a kind it gives none.
func BaseMarkLook(kind MarkKind) Style {
	return baseLooks[kind]
}

// BaseLineLook returns the look the base gives a line of this kind from a
// block of this kind: a title is centred, preformatted text keeps its
// lines.
func BaseLineLook(kind LineKind, block Block) Style {
	var s Style
	if kind == Title {
		s.Align = "center"
	}
	if block == PreBlock {
		s.WhiteSpace = "pre"
	}
	return s
}

// Overlay returns s with every property over says put over it; Other is
// merged by name, over's value winning.
func Overlay(s, over Style) Style {
	setS := func(dst *string, v string) {
		if v != "" {
			*dst = v
		}
	}
	setL := func(dst *Length, v Length) {
		if v.Said {
			*dst = v
		}
	}
	setS(&s.Slant, over.Slant)
	if over.Weight != 0 {
		s.Weight = over.Weight
	}
	s.Lines = AddLines(s.Lines, over.Lines)
	setS(&s.SmallCaps, over.SmallCaps)
	setS(&s.Transform, over.Transform)
	setS(&s.Color, over.Color)
	setS(&s.Face, over.Face)
	setL(&s.Size, over.Size)
	setS(&s.Background, over.Background)
	setS(&s.Raise, over.Raise)
	setS(&s.Align, over.Align)
	setL(&s.Indent, over.Indent)
	for k := range 4 {
		setL(&s.Margin[k], over.Margin[k])
		setL(&s.Padding[k], over.Padding[k])
		setS(&s.Border[k].Style, over.Border[k].Style)
		setL(&s.Border[k].Width, over.Border[k].Width)
		setS(&s.Border[k].Color, over.Border[k].Color)
	}
	setS(&s.Display, over.Display)
	setS(&s.Visibility, over.Visibility)
	setS(&s.Position, over.Position)
	setL(&s.Left, over.Left)
	setS(&s.WhiteSpace, over.WhiteSpace)
	setS(&s.BreakBefore, over.BreakBefore)
	setS(&s.BreakAfter, over.BreakAfter)
	setS(&s.ListStyle, over.ListStyle)
	s.Other = MergeOther(s.Other, over.Other)
	return s
}

// AddLines returns the lines drawn under text that has the lines outer from
// the elements around it and says inner of its own: both, as CSS adds up
// text decorations. "none" removes nothing that is drawn from outside; it
// stands only where nothing is drawn.
func AddLines(outer, inner string) string {
	if outer == "" || outer == "none" {
		if inner == "" {
			return outer
		}
		return inner
	}
	if inner == "" || inner == "none" {
		return outer
	}
	var out []string
	for _, l := range []string{"underline", "line-through", "overline"} {
		if strings.Contains(outer, l) || strings.Contains(inner, l) {
			out = append(out, l)
		}
	}
	return strings.Join(out, " ")
}

// MergeOther merges two Other values by name, the second's value winning.
func MergeOther(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	byName := map[string]string{}
	for _, part := range append(strings.Split(a, "; "), strings.Split(b, "; ")...) {
		name, _, _ := strings.Cut(part, ": ")
		byName[name] = part
	}
	return JoinOther(byName)
}

// JoinOther returns the Other value of the properties of byName, each
// "name: value", sorted by name.
func JoinOther(byName map[string]string) string {
	parts := make([]string, 0, len(byName))
	for _, p := range byName {
		parts = append(parts, p)
	}
	sort.Strings(parts)
	return strings.Join(parts, "; ")
}

// FormOfMarks gives lines that have no form one from their kinds and marks
// alone, through the same base the EPUB parser starts from, and returns its
// table: what a format without stylesheets, FB2, says of its text. A
// stretch is a part of the text under marks whose looks differ from the
// line's; two stretches of one look with nothing but spaces between are
// one, and a stretch neither begins nor ends with a space, as the EPUB
// parser's do.
func FormOfMarks(lines []Line) *Styles {
	t := NewStyles()
	t.Lines = make([]LineLook, len(lines))
	for i := range lines {
		l := &lines[i]
		if l.Kind == SectionStart || l.Kind == EmptyLine {
			continue
		}
		look := BaseLineLook(l.Kind, l.Block)
		t.Lines[i] = LineLook{Style: t.Intern(look, "base: "+l.Kind.String()),
			Styles: stretchesOfMarks(t, l.Text, l.Marks, look.Run())}
	}
	return t
}

// stretchesOfMarks returns the stretches of text whose marks give a look
// other than run.
func stretchesOfMarks(t *Styles, text string, marks []Mark, run Style) []StyleSpan {
	if len(marks) == 0 {
		return nil
	}
	cuts := []int{0, len(text)}
	for _, m := range marks {
		cuts = append(cuts, m.Start, m.End)
	}
	sort.Ints(cuts)

	var out []StyleSpan
	for k := 0; k+1 < len(cuts); k++ {
		a, b := cuts[k], cuts[k+1]
		if a == b {
			continue
		}
		look := run
		var from []string
		for _, m := range marks {
			if m.Start <= a && b <= m.End {
				if base, ok := baseLooks[m.Kind]; ok {
					look = Overlay(look, base)
					from = append(from, "base: "+m.Kind.String())
				}
			}
		}
		if look == run {
			continue
		}
		n := t.Intern(look, from...)
		if n == 0 {
			continue
		}
		if last := len(out) - 1; last >= 0 && out[last].Style == n &&
			strings.Trim(text[out[last].End:a], "  ") == "" {
			out[last].End = b
			continue
		}
		out = append(out, StyleSpan{Span: Span{Start: a, End: b}, Style: n})
	}

	kept := out[:0]
	for _, s := range out {
		for s.Start < s.End && (text[s.Start] == ' ' || strings.HasPrefix(text[s.Start:], " ")) {
			s.Start += len(stripOne(text[s.Start:]))
		}
		for s.End > s.Start && (text[s.End-1] == ' ' || strings.HasSuffix(text[:s.End], " ")) {
			s.End -= len(lastOne(text[:s.End]))
		}
		if s.Start < s.End {
			kept = append(kept, s)
		}
	}
	return kept
}

// stripOne and lastOne return the first and the last space of s, a plain
// or a non-breaking one.
func stripOne(s string) string {
	if strings.HasPrefix(s, " ") {
		return " "
	}
	return " "
}

func lastOne(s string) string {
	if strings.HasSuffix(s, " ") {
		return " "
	}
	return " "
}

// Describe returns the look in words, the properties in a fixed order,
// separated by ", ": "italic, right, indent 1em, space below 1em". Every
// property said is written, a length of 0 too, so two looks that differ
// never read alike.
func (s Style) Describe() string {
	return strings.Join(s.words(Style{}, false), ", ")
}

// DescribeAgainst returns, for a stretch of the look s in a line of the
// look line, what differs: the passing properties that are not the line's,
// and every other property the stretch says.
func (s Style) DescribeAgainst(line Style) string {
	return strings.Join(s.words(line.Run(), true), ", ")
}

// words returns the words of Describe; with against, a passing property
// equal to that of run is left out.
func (s Style) words(run Style, against bool) []string {
	var out []string
	add := func(w string) { out = append(out, w) }
	differs := func(a, b string) bool { return !against || a != b }

	if s.Slant != "" && differs(s.Slant, run.Slant) {
		add(s.Slant)
	}
	if s.SmallCaps != "" && differs(s.SmallCaps, run.SmallCaps) {
		switch s.SmallCaps {
		case "small-caps":
			add("small capitals")
		case "normal":
			add("no small capitals")
		default:
			add("capitals " + s.SmallCaps)
		}
	}
	if s.Weight != 0 && (!against || s.Weight != run.Weight) {
		switch s.Weight {
		case 700:
			add("bold")
		case 400:
			add("not bold")
		default:
			add("weight " + strconv.Itoa(s.Weight))
		}
	}
	if s.Transform != "" && differs(s.Transform, run.Transform) {
		add(map[string]string{"uppercase": "capitals", "lowercase": "small letters",
			"capitalize": "capitalised", "none": "letters as written"}[s.Transform])
	}
	if s.Lines != "" && differs(s.Lines, run.Lines) {
		if s.Lines == "none" {
			add("no lines")
		} else {
			add(strings.ReplaceAll(s.Lines, "-", " "))
		}
	}
	if s.Color != "" && differs(s.Color, run.Color) {
		add("colour " + s.Color)
	}
	if s.Face != "" && differs(s.Face, run.Face) {
		add("face " + s.Face)
	}
	if s.Size.Said && (!against || s.Size != run.Size) {
		add("size " + s.Size.String())
	}
	if s.Background != "" {
		add("background " + s.Background)
	}
	switch s.Raise {
	case "":
	case "super":
		add("raised")
	case "sub":
		add("lowered")
	default:
		add("raise " + s.Raise)
	}
	switch s.Align {
	case "":
	case "center":
		add("centred")
	case "justify":
		add("justified")
	default:
		add(s.Align)
	}
	length := func(name string, l Length) {
		if l.Said {
			add(name + " " + l.String())
		}
	}
	length("indent", s.Indent)
	length("space above", s.Margin[0])
	length("space below", s.Margin[2])
	length("left", s.Margin[3])
	length("right", s.Margin[1])
	out = append(out, borderWords(s.Border)...)
	out = append(out, sidesWords("padding", s.Padding)...)
	if s.Display == "none" {
		add("left out")
	} else if s.Display != "" {
		add("display " + s.Display)
	}
	if s.Visibility == "hidden" || s.Visibility == "collapse" {
		add("invisible")
	} else if s.Visibility != "" {
		add("visible")
	}
	if s.Position != "" {
		add("position " + s.Position)
	}
	length("at left", s.Left)
	if s.WhiteSpace != "" {
		if strings.HasPrefix(s.WhiteSpace, "pre") || s.WhiteSpace == "break-spaces" {
			add("lines kept")
		} else {
			add("white space " + s.WhiteSpace)
		}
	}
	if s.BreakBefore != "" {
		add("break before " + s.BreakBefore)
	}
	if s.BreakAfter != "" {
		add("break after " + s.BreakAfter)
	}
	if s.ListStyle != "" {
		add("list " + s.ListStyle)
	}
	if s.Other != "" {
		add(s.Other)
	}
	return out
}

var sideNames = [4]string{"above", "right", "below", "left"}

// sidesWords describes four lengths: "padding 0.5em" where all are the same,
// else one word for each side said and not 0.
func sidesWords(name string, sides [4]Length) []string {
	if sides[0].Said && sides[0] == sides[1] && sides[1] == sides[2] && sides[2] == sides[3] {
		return []string{name + " " + sides[0].String()}
	}
	var out []string
	for k, l := range sides {
		if l.Said {
			out = append(out, name+" "+sideNames[k]+" "+l.String())
		}
	}
	return out
}

// borderWords describes the four sides of a border: "border all sides
// solid" where all are the same, else one word for each side said.
func borderWords(sides [4]Border) []string {
	word := func(b Border) string {
		parts := []string{}
		if b.Width.Said {
			parts = append(parts, b.Width.String())
		}
		if b.Style != "" {
			parts = append(parts, b.Style)
		}
		if b.Color != "" {
			parts = append(parts, b.Color)
		}
		return strings.Join(parts, " ")
	}
	if sides[0].said() && sides[0] == sides[1] && sides[1] == sides[2] && sides[2] == sides[3] {
		return []string{"border all sides " + word(sides[0])}
	}
	var out []string
	for k, b := range sides {
		if b.said() {
			out = append(out, "border "+sideNames[k]+" "+word(b))
		}
	}
	return out
}

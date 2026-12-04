package epub

import (
	"math"
	"strconv"
	"strings"

	"github.com/harleypig/termreader/internal/fb2text"
)

// What the normal form of a book's styles reads of a stylesheet (#190; the
// form itself is in form.go). It shares the reading of style.go - comments,
// blocks, names - and reads more of what it finds: rules whose selectors
// are elements, classes, an element with classes, and those joined by
// spaces as descendants (".note p"); every declaration, with !important;
// @media for the screen or all media, @supports for a property the form
// knows, and the @import rules before the first rule. A selector of another
// kind - an id, a child or sibling, an attribute, a pseudo-class or
// pseudo-element - is passed over and counted, and the rest of its list
// stays; other at-rules are passed over, @font-face with its font files
// among them.

// compound is one part of a selector between spaces: an element ("" for
// any) and the classes it must have.
type compound struct {
	element string
	classes []string
}

// decl is one declaration as the form takes it: a property of the form
// (see applyDecl), or "other:" and the book's name of a property outside
// it, and its value, read and written plainly. A declaration whose value
// cannot be read is never made one, so the one before it stands.
type decl struct {
	key, val  string
	important bool
}

// cssRule is one selector of a rule and the declarations of the rule.
type cssRule struct {
	sel []compound
	// specificity orders the rules: 256 for each class, one for each
	// element
	specificity int
	decls       []decl
	// text is the selector as written, for where a look came from
	text string
}

// cssImport is an @import of a stylesheet: what it names, read where the
// media are for the screen.
type cssImport struct {
	href string
}

// cssSheet is what the form reads of a stylesheet.
type cssSheet struct {
	name    string
	rules   []cssRule
	imports []cssImport
	// byClass, byElement and any find the rules an element can match, by
	// the last part of their selector: its first class, else its element,
	// else none; each rule is found under one of them, in the order written
	byClass, byElement map[string][]int
	any                []int
	// passed counts the selectors of kinds the form does not read yet
	passed int
}

// maxImportDepth is how deep @import is followed: a stylesheet imported by
// one imported by one linked.
const maxImportDepth = 4

// parseFormSheet reads a stylesheet for the form; name is where it is,
// for where a look came from.
func parseFormSheet(text, name string) *cssSheet {
	sheet := &cssSheet{name: name, byClass: map[string][]int{}, byElement: map[string][]int{}}
	sheet.read(stripComments(text), true)
	return sheet
}

// read reads the rules of text, the body of a stylesheet or of an @media
// block; with top, @import is read until the first rule.
func (sheet *cssSheet) read(text string, top bool) {
	for len(text) > 0 {
		open := strings.IndexAny(text, "{;")
		if open < 0 {
			break
		}
		prelude := strings.TrimSpace(text[:open])
		if text[open] == ';' {
			if top && len(prelude) >= len("@import") && strings.EqualFold(prelude[:len("@import")], "@import") {
				sheet.readImport(prelude[len("@import"):])
			}
			text = text[open+1:]
			continue
		}
		body, rest := block(text[open+1:])
		text = rest
		if strings.HasPrefix(prelude, "@") {
			at, cond, _ := strings.Cut(strings.ToLower(prelude), " ")
			switch {
			case at == "@media" && mediaOK(cond):
				sheet.read(body, false)
			case at == "@supports" && supportsKnown(cond):
				sheet.read(body, false)
			}
			continue
		}
		top = false

		decls := parseDecls(body)
		for _, sel := range strings.Split(prelude, ",") {
			sel = strings.TrimSpace(sel)
			parts, ok := descendantSelector(sel)
			if !ok {
				if sel != "" {
					sheet.passed++
				}
				continue
			}
			spec := 0
			for _, p := range parts {
				spec += 256 * len(p.classes)
				if p.element != "" {
					spec++
				}
			}
			at := len(sheet.rules)
			last := parts[len(parts)-1]
			switch {
			case len(last.classes) > 0:
				sheet.byClass[last.classes[0]] = append(sheet.byClass[last.classes[0]], at)
			case last.element != "":
				sheet.byElement[last.element] = append(sheet.byElement[last.element], at)
			default:
				sheet.any = append(sheet.any, at)
			}
			sheet.rules = append(sheet.rules, cssRule{sel: parts, specificity: spec, decls: decls, text: sel})
		}
	}
}

// readImport reads what follows "@import": url("a.css") or "a.css", and
// media after it.
func (sheet *cssSheet) readImport(s string) {
	s = strings.TrimSpace(s)
	var href string
	switch {
	case len(s) >= 4 && strings.EqualFold(s[:4], "url("):
		end := strings.IndexByte(s, ')')
		if end < 0 {
			return
		}
		href, s = strings.Trim(strings.TrimSpace(s[4:end]), `"'`), s[end+1:]
	case s != "" && (s[0] == '"' || s[0] == '\''):
		end := strings.IndexByte(s[1:], s[0])
		if end < 0 {
			return
		}
		href, s = s[1:end+1], s[end+2:]
	default:
		return
	}
	if href != "" && mediaOK(strings.ToLower(s)) {
		sheet.imports = append(sheet.imports, cssImport{href: href})
	}
}

// mediaOK tells whether a list of media, in lower case, takes in a screen:
// empty, "all", "screen", or a part of the list with no media type at all
// ("(min-width: 30em)"). Print, speech and the others are not.
func mediaOK(media string) bool {
	media = strings.TrimSpace(media)
	if media == "" {
		return true
	}
	for _, part := range strings.Split(media, ",") {
		words := strings.Fields(part)
		if len(words) > 0 && (words[0] == "only" || words[0] == "not") {
			words = words[1:]
		}
		if len(words) == 0 || strings.HasPrefix(words[0], "(") || words[0] == "all" || words[0] == "screen" {
			return true
		}
	}
	return false
}

// supportsKnown tells whether an @supports condition, in lower case, names
// a property the form knows in its first test: "(display: flex)".
func supportsKnown(cond string) bool {
	cond = strings.TrimLeft(strings.TrimSpace(cond), "( ")
	name, _, ok := strings.Cut(cond, ":")
	return ok && knownProperty(strings.TrimSpace(name))
}

// descendantSelector reads a selector that is compounds joined by spaces;
// ok is false for one with anything else in it. An element name is taken
// in lower case, as HTML's are matched in any case; a class as written, as
// CSS matches it.
func descendantSelector(sel string) ([]compound, bool) {
	if sel == "" || strings.ContainsAny(sel, ">+~[]:#()|\\\"'") {
		return nil, false
	}
	var parts []compound
	for _, word := range strings.Fields(sel) {
		names := strings.Split(word, ".")
		element := strings.ToLower(names[0])
		if element == "*" {
			element = ""
		}
		if !isName(element, true) {
			return nil, false
		}
		p := compound{element: element}
		for _, c := range names[1:] {
			if !isName(strings.ToLower(c), false) {
				return nil, false
			}
			p.classes = append(p.classes, c)
		}
		parts = append(parts, p)
	}
	return parts, true
}

// splitDecls splits the body of a rule, or a style attribute, at its
// semicolons, those inside quotes or parentheses aside.
func splitDecls(body string) []string {
	var out []string
	depth := 0
	var quote byte
	start := 0
	for i := 0; i < len(body); i++ {
		c := body[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			depth = max(depth-1, 0)
		case c == ';' && depth == 0:
			out = append(out, body[start:i])
			start = i + 1
		}
	}
	return append(out, body[start:])
}

// parseDecls reads the declarations of a rule or a style attribute.
func parseDecls(body string) []decl {
	var out []decl
	for _, d := range splitDecls(body) {
		name, value, found := strings.Cut(d, ":")
		if !found {
			continue
		}
		name = strings.ToLower(strings.TrimSpace(name))
		value = strings.TrimSpace(value)
		// matched on the value itself: a lower-case copy can differ in
		// length, as some letters change their number of bytes. CSS allows
		// space between the "!" and the word.
		important := false
		if bang := strings.LastIndexByte(value, '!'); bang >= 0 && strings.EqualFold(strings.TrimSpace(value[bang+1:]), "important") {
			important = true
			value = strings.TrimSpace(value[:bang])
		}
		if name == "" || value == "" {
			continue
		}
		for _, x := range expand(name, value) {
			x.important = important
			out = append(out, x)
		}
	}
	return out
}

// globalWords are the values every property takes.
var globalWords = map[string]bool{"inherit": true, "initial": true, "unset": true, "revert": true}

// sideKeys are the keys of the four sides of a box property, top first.
func sideKeys(prefix, suffix string) [4]string {
	return [4]string{prefix + "-top" + suffix, prefix + "-right" + suffix, prefix + "-bottom" + suffix, prefix + "-left" + suffix}
}

// knownProperty tells whether the form reads a property by that name.
func knownProperty(name string) bool {
	_, ok := propertyKeys[name]
	return ok || name == "font" || name == "margin" || name == "padding" || name == "border" ||
		strings.HasPrefix(name, "border-") || strings.HasPrefix(name, "margin-") ||
		strings.HasPrefix(name, "padding-") || name == "background" || name == "list-style" ||
		name == "text-decoration" || name == "text-decoration-line"
}

// propertyKeys are the properties that are one key of the form, and the
// key; the shorthands are expand's.
var propertyKeys = map[string]string{
	"font-style": "slant", "font-weight": "weight", "font-variant": "caps",
	"font-variant-caps": "caps", "text-transform": "transform", "color": "color",
	"font-family": "face", "font-size": "size", "background-color": "background",
	"vertical-align": "raise", "text-align": "align", "text-indent": "indent",
	"display": "display", "visibility": "visibility", "position": "position",
	"left": "left", "white-space": "white-space", "page-break-before": "break-before",
	"break-before": "break-before", "page-break-after": "break-after",
	"break-after": "break-after", "list-style-type": "list-style",
}

// expand returns the declarations of the form a declaration of the book
// makes, none if its value cannot be read.
func expand(name, value string) []decl {
	lower := strings.ToLower(value)
	one := func(key, val string) []decl { return []decl{{key: key, val: val}} }
	if globalWords[lower] {
		switch name {
		case "margin", "padding":
			return each(sideKeys(name, ""), lower)
		case "border":
			out := each(sideKeys("border", "-style"), lower)
			out = append(out, each(sideKeys("border", "-width"), lower)...)
			return append(out, each(sideKeys("border", "-color"), lower)...)
		}
		if key, ok := propertyKeys[name]; ok {
			return one(key, lower)
		}
		if name == "text-decoration" || name == "text-decoration-line" {
			return one("lines", lower)
		}
		return one("other:"+name, value)
	}

	switch name {
	case "font-style":
		switch lower {
		case "italic", "oblique":
			return one("slant", lower)
		case "normal":
			return one("slant", "upright")
		}
		if strings.HasPrefix(lower, "oblique ") {
			return one("slant", "oblique")
		}
		return nil
	case "font-weight":
		if w, ok := readWeight(lower); ok {
			return one("weight", w)
		}
		return nil
	case "font-variant", "font-variant-caps":
		switch lower {
		case "small-caps", "all-small-caps", "petite-caps", "all-petite-caps":
			return one("caps", "small-caps")
		case "normal", "none":
			return one("caps", "normal")
		}
		return nil
	case "text-transform":
		switch lower {
		case "uppercase", "lowercase", "capitalize", "none":
			return one("transform", lower)
		}
		return nil
	case "color", "background-color":
		if c, ok := readColour(lower); ok {
			return one(propertyKeys[name], c)
		}
		return nil
	case "background":
		for _, w := range fieldsOutside(lower) {
			if c, ok := readColour(w); ok {
				return one("background", c)
			}
		}
		return nil
	case "font-family":
		if f := readFaces(value); f != "" {
			return one("face", f)
		}
		return nil
	case "font-size":
		if l, ok := readLength(lower, sizeWords); ok {
			return one("size", l)
		}
		return nil
	case "font":
		return readFont(value)
	case "vertical-align":
		if l, ok := readLength(lower, raiseWords); ok {
			return one("raise", l)
		}
		return nil
	case "text-align":
		switch lower {
		case "left", "right", "center", "justify", "start", "end":
			return one("align", lower)
		}
		return nil
	case "text-indent":
		if l, ok := readLength(lower, nil); ok {
			return one("indent", l)
		}
		return nil
	case "text-decoration", "text-decoration-line":
		return readLines(lower)
	case "margin", "padding":
		return readSides(sideKeys(name, ""), lower, map[string]bool{"auto": name == "margin"})
	case "margin-top", "margin-right", "margin-bottom", "margin-left",
		"padding-top", "padding-right", "padding-bottom", "padding-left":
		if l, ok := readLength(lower, map[string]bool{"auto": strings.HasPrefix(name, "margin")}); ok {
			return one(name, l)
		}
		return nil
	case "border", "border-top", "border-right", "border-bottom", "border-left":
		return readBorder(name, lower)
	case "border-style", "border-width", "border-color":
		suffix := name[len("border"):]
		return readSides(sideKeys("border", suffix), lower, nil)
	case "display", "visibility", "position", "white-space", "page-break-before",
		"break-before", "page-break-after", "break-after", "list-style-type":
		if isWord(lower) {
			return one(propertyKeys[name], lower)
		}
		return nil
	case "left":
		if l, ok := readLength(lower, map[string]bool{"auto": true}); ok {
			return one("left", l)
		}
		return nil
	case "list-style":
		for _, w := range fieldsOutside(lower) {
			if isWord(w) && !strings.HasPrefix(w, "url") && w != "inside" && w != "outside" {
				return one("list-style", w)
			}
		}
		return nil
	}
	for _, side := range []string{"top", "right", "bottom", "left"} {
		for _, part := range []string{"style", "width", "color"} {
			if name == "border-"+side+"-"+part {
				return readSides([4]string{name, name, name, name}, lower, nil)[:1]
			}
		}
	}
	return one("other:"+name, value)
}

// each returns the same value for each key.
func each(keys [4]string, val string) []decl {
	out := make([]decl, 4)
	for k, key := range keys {
		out[k] = decl{key: key, val: val}
	}
	return out
}

// isWord tells whether s is one keyword: letters, digits and hyphens.
func isWord(s string) bool {
	return s != "" && isName(s, false) && !strings.ContainsAny(s, "_")
}

// fieldsOutside returns the words of s, what is inside parentheses kept
// with the word it follows.
func fieldsOutside(s string) []string {
	var out []string
	depth := 0
	start := -1
	for i, r := range s {
		switch {
		case r == '(':
			depth++
		case r == ')':
			depth = max(depth-1, 0)
		case depth == 0 && (r == ' ' || r == '\t' || r == '\n'):
			if start >= 0 {
				out = append(out, s[start:i])
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		out = append(out, s[start:])
	}
	return out
}

// sizeWords and raiseWords are the keywords font-size and vertical-align
// take besides a length.
var (
	sizeWords = map[string]bool{
		"xx-small": true, "x-small": true, "small": true, "medium": true, "large": true,
		"x-large": true, "xx-large": true, "xxx-large": true, "smaller": true, "larger": true,
	}
	raiseWords = map[string]bool{
		"baseline": true, "sub": true, "super": true, "text-top": true, "text-bottom": true,
		"middle": true, "top": true, "bottom": true,
	}
)

// readLength reads a length, or one of words, and returns it as the form
// writes it: "1em", "0", "-2.5px", "auto".
func readLength(s string, words map[string]bool) (string, bool) {
	if words[s] {
		return s, true
	}
	l, ok := parseLength(s)
	if !ok {
		return "", false
	}
	return l.String(), true
}

// parseLength reads a number and its unit; 0 in any unit is 0.
func parseLength(s string) (fb2text.Length, bool) {
	i := len(s)
	for i > 0 && (s[i-1] >= 'a' && s[i-1] <= 'z' || s[i-1] == '%') {
		i--
	}
	n, err := strconv.ParseFloat(s[:i], 64)
	if err != nil || s[:i] == "" {
		return fb2text.Length{}, false
	}
	unit := s[i:]
	if unit != "" && !lengthUnits[unit] {
		return fb2text.Length{}, false
	}
	if n == 0 {
		unit = ""
	}
	if unit == "" && n != 0 {
		return fb2text.Length{}, false
	}
	return fb2text.Length{Num: n, Unit: unit, Said: true}, true
}

// lengthUnits are the units a length is read in.
var lengthUnits = map[string]bool{
	"%": true, "em": true, "rem": true, "ex": true, "ch": true, "px": true, "pt": true,
	"pc": true, "cm": true, "mm": true, "in": true, "q": true, "vw": true, "vh": true,
	"vmin": true, "vmax": true,
}

// readWeight reads a font-weight: normal 400, bold 700, a number, or
// bolder and lighter, which are kept as words until the weight of the
// element around is known.
func readWeight(s string) (string, bool) {
	switch s {
	case "normal":
		return "400", true
	case "bold":
		return "700", true
	case "bolder", "lighter":
		return s, true
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || n < 1 || n > 1000 {
		return "", false
	}
	return strconv.Itoa(int(n)), true
}

// basicColours are the colours CSS has always named, as red, green and
// blue; another named colour is kept as its name.
var basicColours = map[string]string{
	"black": "#000000", "silver": "#c0c0c0", "gray": "#808080", "grey": "#808080",
	"white": "#ffffff", "maroon": "#800000", "red": "#ff0000", "purple": "#800080",
	"fuchsia": "#ff00ff", "green": "#008000", "lime": "#00ff00", "olive": "#808000",
	"yellow": "#ffff00", "navy": "#000080", "blue": "#0000ff", "teal": "#008080",
	"aqua": "#00ffff", "orange": "#ffa500",
}

// colourNames are the other colours CSS names, with transparent and
// currentcolor; a word not among them is not a colour.
var colourNames = func() map[string]bool {
	m := map[string]bool{}
	for _, name := range strings.Fields(`aliceblue antiquewhite aquamarine azure beige bisque
		blanchedalmond blueviolet brown burlywood cadetblue chartreuse chocolate coral
		cornflowerblue cornsilk crimson cyan darkblue darkcyan darkgoldenrod darkgray darkgreen
		darkgrey darkkhaki darkmagenta darkolivegreen darkorange darkorchid darkred darksalmon
		darkseagreen darkslateblue darkslategray darkslategrey darkturquoise darkviolet deeppink
		deepskyblue dimgray dimgrey dodgerblue firebrick floralwhite forestgreen gainsboro
		ghostwhite gold goldenrod greenyellow honeydew hotpink indianred indigo ivory khaki
		lavender lavenderblush lawngreen lemonchiffon lightblue lightcoral lightcyan
		lightgoldenrodyellow lightgray lightgreen lightgrey lightpink lightsalmon lightseagreen
		lightskyblue lightslategray lightslategrey lightsteelblue lightyellow limegreen linen
		magenta mediumaquamarine mediumblue mediumorchid mediumpurple mediumseagreen
		mediumslateblue mediumspringgreen mediumturquoise mediumvioletred midnightblue mintcream
		mistyrose moccasin navajowhite oldlace olivedrab orangered orchid palegoldenrod
		palegreen paleturquoise palevioletred papayawhip peachpuff peru pink plum powderblue
		rebeccapurple rosybrown royalblue saddlebrown salmon sandybrown seagreen seashell sienna
		skyblue slateblue slategray slategrey snow springgreen steelblue tan thistle tomato
		turquoise violet wheat whitesmoke yellowgreen transparent currentcolor`) {
		m[name] = true
	}
	return m
}()

// readColour reads a colour in lower case: #rgb, #rrggbb (with or without
// a fourth part, the opacity, which is not kept), rgb(), rgba(), hsl() and
// hsla() as "#rrggbb", their opacity not kept; a name CSS has as itself.
// Anything else is not a colour.
func readColour(s string) (string, bool) {
	if c, ok := basicColours[s]; ok {
		return c, true
	}
	if strings.HasPrefix(s, "#") {
		hex := s[1:]
		for _, r := range hex {
			if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
				return "", false
			}
		}
		switch len(hex) {
		case 3, 4:
			return "#" + string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]}), true
		case 6, 8:
			return "#" + hex[:6], true
		}
		return "", false
	}
	fn, inside, ok := strings.Cut(s, "(")
	if !ok {
		if colourNames[s] {
			return s, true
		}
		return "", false
	}
	end := strings.IndexByte(inside, ')')
	if end < 0 || fn != "rgb" && fn != "rgba" && fn != "hsl" && fn != "hsla" {
		return "", false
	}
	parts := strings.FieldsFunc(inside[:end], func(r rune) bool { return r == ',' || r == ' ' || r == '/' })
	if len(parts) < 3 {
		return "", false
	}
	var rgb [3]float64
	if fn == "hsl" || fn == "hsla" {
		var good bool
		if rgb, good = readHSL(parts[0], parts[1], parts[2]); !good {
			return "", false
		}
	} else {
		for i, p := range parts[:3] {
			v, err := strconv.ParseFloat(strings.TrimSuffix(p, "%"), 64)
			if err != nil {
				return "", false
			}
			if strings.HasSuffix(p, "%") {
				v = v * 255 / 100
			}
			rgb[i] = v
		}
	}
	out := "#"
	for _, v := range rgb {
		// ParseFloat reads "nan" and "inf", which are no colour
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return "", false
		}
		h := strconv.FormatInt(int64(min(max(v+0.5, 0), 255)), 16)
		if len(h) == 1 {
			h = "0" + h
		}
		out += h
	}
	return out, true
}

// readHSL returns the red, green and blue, 0 to 255, of a hue (a number
// of degrees, or with the unit deg, rad, grad or turn), a saturation and
// a lightness (percentages, or bare numbers as the newer syntax has them).
func readHSL(hue, sat, light string) ([3]float64, bool) {
	scale := 1.0
	// grad before rad, which it ends with
	for _, u := range []struct {
		unit string
		per  float64
	}{{"deg", 1}, {"grad", 0.9}, {"rad", 180 / math.Pi}, {"turn", 360}} {
		if strings.HasSuffix(hue, u.unit) {
			hue, scale = strings.TrimSuffix(hue, u.unit), u.per
			break
		}
	}
	h, err1 := strconv.ParseFloat(hue, 64)
	sv, err2 := strconv.ParseFloat(strings.TrimSuffix(sat, "%"), 64)
	lv, err3 := strconv.ParseFloat(strings.TrimSuffix(light, "%"), 64)
	if err1 != nil || err2 != nil || err3 != nil || math.IsInf(h, 0) {
		return [3]float64{}, false
	}
	h = math.Mod(h*scale, 360)
	if h < 0 {
		h += 360
	}
	sv, lv = min(max(sv/100, 0), 1), min(max(lv/100, 0), 1)

	// the conversion of CSS Color: each of red, green and blue from the
	// hue turned by 0, 8 and 4 twelfths
	a := sv * min(lv, 1-lv)
	var out [3]float64
	for i, n := range []float64{0, 8, 4} {
		k := math.Mod(n+h/30, 12)
		out[i] = 255 * (lv - a*max(-1, min(k-3, 9-k, 1)))
	}
	return out, true
}

// readLines reads text-decoration: the lines it names in a fixed order, or
// none; its style and colour are not kept.
func readLines(s string) []decl {
	have := map[string]bool{}
	for _, w := range fieldsOutside(s) {
		have[w] = true
	}
	if have["none"] {
		return []decl{{key: "lines", val: "none"}}
	}
	var lines []string
	for _, l := range []string{"underline", "line-through", "overline"} {
		if have[l] {
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		return nil
	}
	return []decl{{key: "lines", val: strings.Join(lines, " ")}}
}

// readSides reads one to four values for the four sides of keys, as margin
// and border-style give them. A value is a length, a border style or a
// colour, as the keys are.
func readSides(keys [4]string, s string, words map[string]bool) []decl {
	vals := fieldsOutside(s)
	if len(vals) == 0 || len(vals) > 4 {
		return nil
	}
	for i, v := range vals {
		var ok bool
		switch {
		case strings.HasSuffix(keys[0], "-style"):
			ok = borderStyleWords[v]
		case strings.HasSuffix(keys[0], "-color"):
			v, ok = readColour(v)
		case strings.HasSuffix(keys[0], "-width"):
			v, ok = readLength(v, borderWidthWords)
		default:
			v, ok = readLength(v, words)
		}
		if !ok {
			return nil
		}
		vals[i] = v
	}
	// top, right, bottom, left from one to four values, as CSS has it
	pick := [5][4]int{{}, {0, 0, 0, 0}, {0, 1, 0, 1}, {0, 1, 2, 1}, {0, 1, 2, 3}}[len(vals)]
	out := make([]decl, 4)
	for k := range 4 {
		out[k] = decl{key: keys[k], val: vals[pick[k]]}
	}
	return out
}

// borderStyleWords and borderWidthWords are the styles and the width
// words of a border.
var (
	borderStyleWords = map[string]bool{
		"none": true, "hidden": true, "solid": true, "dashed": true, "dotted": true,
		"double": true, "groove": true, "ridge": true, "inset": true, "outset": true,
	}
	borderWidthWords = map[string]bool{"thin": true, "medium": true, "thick": true}
)

// readBorder reads border and border-top and the like: a style, a width
// and a colour in any order, each optional; what is not given is set to
// its initial value, as the shorthand does.
func readBorder(name, s string) []decl {
	// a width or a colour not given is not said, as its initial value
	// says nothing the form carries
	style, width, colour := "none", "", ""
	for _, w := range fieldsOutside(s) {
		switch {
		case borderStyleWords[w]:
			style = w
		case borderWidthWords[w]:
			width = w
		default:
			if l, ok := parseLength(w); ok {
				width = l.String()
			} else if c, ok := readColour(w); ok {
				colour = c
			} else {
				return nil
			}
		}
	}
	sides := []string{"-top", "-right", "-bottom", "-left"}
	if name != "border" {
		sides = []string{name[len("border"):]}
	}
	var out []decl
	for _, side := range sides {
		out = append(out, decl{key: "border" + side + "-style", val: style},
			decl{key: "border" + side + "-width", val: width},
			decl{key: "border" + side + "-color", val: colour})
	}
	return out
}

// readFont reads the font shorthand: a style, small capitals and a weight
// in any order, then a size (with a line height after a slash, carried as
// line-height on its own is) and the faces. What is not given is set to normal, as the shorthand
// does; one without a size or faces is not read.
func readFont(value string) []decl {
	words := fieldsOutside(value)
	slant, caps, weight := "upright", "normal", "400"
	for i, w := range words {
		lw := strings.ToLower(w)
		switch {
		case lw == "normal":
		case lw == "italic" || lw == "oblique":
			slant = lw
		case lw == "small-caps":
			caps = "small-caps"
		default:
			if wt, ok := readWeight(lw); ok && lw != "bolder" && lw != "lighter" {
				weight = wt
				continue
			}
			// the size, and a line height after a slash: "12px/30px",
			// "12px / 30px", "12px /30px"
			size, height, slash := strings.Cut(words[i], "/")
			rest := words[i+1:]
			if !slash && len(rest) > 0 && strings.HasPrefix(rest[0], "/") {
				height, rest, slash = rest[0][1:], rest[1:], true
			}
			if slash && height == "" && len(rest) > 0 {
				height, rest = rest[0], rest[1:]
			}
			l, ok := readLength(strings.ToLower(size), sizeWords)
			if !ok || slash && height == "" {
				return nil
			}
			faces := readFaces(strings.Join(rest, " "))
			if faces == "" {
				return nil
			}
			out := []decl{{key: "slant", val: slant}, {key: "caps", val: caps}, {key: "weight", val: weight},
				{key: "size", val: l}, {key: "face", val: faces}}
			if slash {
				// carried where line-height on its own is, outside the form
				out = append(out, decl{key: "other:line-height", val: height})
			}
			return out
		}
	}
	return nil
}

// genericFaces are the generic font families, which CSS reads in any
// letter case when they are not quoted.
var genericFaces = map[string]bool{
	"serif": true, "sans-serif": true, "monospace": true, "cursive": true, "fantasy": true,
	"system-ui": true, "math": true, "emoji": true, "fangsong": true, "ui-serif": true,
	"ui-sans-serif": true, "ui-monospace": true, "ui-rounded": true,
}

// readFaces returns a list of font families as the form writes it: each
// family as written without its quotes, the spaces of an unquoted one
// made single, a generic one in lower case, joined by ", "; a family that
// holds a comma or a double quote is written in double quotes. It returns
// "" for a list with no family in it.
func readFaces(value string) string {
	var faces []string
	add := func(f string, quoted bool) {
		if !quoted {
			f = strings.Join(strings.Fields(f), " ")
			if genericFaces[strings.ToLower(f)] {
				f = strings.ToLower(f)
			}
		}
		switch {
		case f == "":
		case strings.ContainsAny(f, `,"`):
			faces = append(faces, strconv.Quote(f))
		default:
			faces = append(faces, f)
		}
	}
	for _, part := range splitOutsideQuotes(value, ',') {
		part = strings.TrimSpace(part)
		if n := len(part); n >= 2 && (part[0] == '"' || part[0] == '\'') && part[n-1] == part[0] {
			add(part[1:n-1], true)
		} else {
			add(part, false)
		}
	}
	return strings.Join(faces, ", ")
}

// splitOutsideQuotes splits s at each sep that is not inside quotes.
func splitOutsideQuotes(s string, sep byte) []string {
	var out []string
	var quote byte
	start := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == sep:
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

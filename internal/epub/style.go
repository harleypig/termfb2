package epub

import (
	"strconv"
	"strings"
)

// Which blocks of a document are shown in a box (#172): a block that the
// book's stylesheet gives a border on all four sides, as FBReader frames it,
// or, where the stylesheet says nothing about its border, a block with a
// class the common tools give an author's note.
//
// Only as much of a stylesheet is read as that needs: rules whose selector
// is a class or classes, alone or after an element name (".note",
// "div.note", "div.a.b"), and in them the properties border, border-top,
// border-right, border-bottom and border-left. Every other selector - an
// id, a descendant or child, an attribute, a pseudo-class - is passed over,
// as are at-rules and everything inside them, and declarations marked
// !important. A style attribute on the element is read as well, the same
// properties, after every rule.
//
// The cascade is followed that far: of the rules that match the element,
// each side takes the value of the last declaration for it, the rules taken
// in the order of their specificity (classes count before an element name)
// and, at one specificity, in the order they are written - the stylesheets
// in the order the document links them, one linked again at its last link -
// and the style attribute last. So a later or more specific rule can take a
// border away again. Inheritance, border-style and border-width, and the
// other properties are not read.

// noteClasses are the classes the common tools give an author's note, in
// lower case: WebToEpub's two, on the note and on its text.
var noteClasses = []string{"webtoepub-author-note", "author-note"}

// boxTags are the elements that can be a box: blocks that hold text, not a
// table or a part of one, a list or a heading.
var boxTags = map[string]bool{
	"address": true, "article": true, "aside": true, "blockquote": true,
	"center": true, "details": true, "dialog": true, "div": true,
	"fieldset": true, "figure": true, "footer": true, "header": true,
	"main": true, "p": true, "section": true,
}

// maxStyleSize is the largest stylesheet that is read; a larger one is
// passed over as one that cannot be read.
const maxStyleSize = 1 << 20

// maxStyleTotal bounds what the stylesheets of one book unpack to, all
// together: sixteen of the largest, where a converted book's are a few
// dozen KiB. A book may link thousands of stylesheets, each read once; the
// one that would take the sum past the bound, and every one after it, is
// passed over as one that cannot be read, so from that link on its rules
// make no box, and the stylesheets read before it still do. A variable
// for the tests.
var maxStyleTotal int64 = 16 << 20

// side is what a stylesheet says about one side of an element's border.
type side uint8

const (
	sideUnset side = iota
	sideBorder
	sideNone
)

// styleRule is one selector of a rule and what its declarations say about
// the four sides (top, right, bottom, left).
type styleRule struct {
	element string
	classes []string
	// specificity orders the rules: two for each class, one for an element
	specificity int
	sides       [4]side
}

// styleSheet is what is read of a stylesheet.
type styleSheet struct {
	rules []styleRule
	// byClass finds the rules an element can match from its classes: each
	// rule requires at least one class, and is found under its first, in
	// the order written
	byClass map[string][]int
}

// maxStyleWork bounds the work of matching the rules of the stylesheets to
// the blocks of one book. One unit is one look-up: of one of a block's
// classes among the rules of a stylesheet, or of the element name or one
// class a rule requires among the block's. A block is matched only to the
// rules found under its classes, so an honest book costs a few units a
// block: with 300 rules giving borders, 5,000 blocks of two classes that
// each have a rule are 30,000 units, under a twentieth of a percent of the
// bound, and with 2,000 rules, 60,000 such blocks are 360,000, about half a
// percent. A stylesheet is content from anywhere, though, and 50,000 rules
// that all name a class every paragraph has still cost the rules for each
// paragraph; the bound stops that after a few tenths of a second. A step that
// would take the work past it is not taken: from that block on, the
// stylesheets are not read and only noteClasses make a box.
const maxStyleWork = 1 << 26

// classSet is the classes of an element, each once, in the order they are
// first written.
type classSet struct {
	list []string
	// set holds the classes of a long list, for looking one up at once; it
	// is nil for a short one, which is searched
	set map[string]bool
}

// shortClassList is the longest list of classes that is searched rather
// than looked up in a map.
const shortClassList = 8

// newClassSet returns the classes of a class attribute.
func newClassSet(attr string) classSet {
	fields := strings.Fields(attr)
	// the list is written over the fields it is read from, never ahead
	cs := classSet{list: fields[:0]}
	if len(fields) <= shortClassList {
		for _, c := range fields {
			if !cs.has(c) {
				cs.list = append(cs.list, c)
			}
		}
		return cs
	}
	cs.set = make(map[string]bool, len(fields))
	for _, c := range fields {
		if !cs.set[c] {
			cs.set[c] = true
			cs.list = append(cs.list, c)
		}
	}
	return cs
}

// has tells whether c is one of the classes.
func (cs *classSet) has(c string) bool {
	if cs.set != nil {
		return cs.set[c]
	}
	for _, have := range cs.list {
		if have == c {
			return true
		}
	}
	return false
}

// cost is the work of matching the rule to an element (maxStyleWork): one
// for the element name and one for each class the rule requires.
func (r *styleRule) cost() int {
	return 1 + len(r.classes)
}

// matches tells whether the rule applies to an element of this name with
// these classes, and adds what that cost to *work.
func (r *styleRule) matches(name string, classes *classSet, work *int) bool {
	*work += r.cost()
	if r.element != "" && r.element != name {
		return false
	}
	for _, want := range r.classes {
		if !classes.has(want) {
			return false
		}
	}
	return true
}

// match returns what the rules of the stylesheet that apply to an element
// of this name with these classes say about its four sides, and the
// specificity of the rule each side's value comes from (-1 for none). The
// rules are found by the element's classes, so not in the order written;
// of two at one specificity the one written later wins all the same. It
// adds the work to *work, and returns ok false, having done no more, when
// the next step would take that past maxStyleWork.
func (sheet *styleSheet) match(name string, classes *classSet, work *int) (sides [4]side, spec [4]int, ok bool) {
	spec = [4]int{-1, -1, -1, -1}
	var at [4]int
	for _, c := range classes.list {
		if *work+1 > maxStyleWork {
			return sides, spec, false
		}
		*work++
		for _, i := range sheet.byClass[c] {
			r := &sheet.rules[i]
			if *work+r.cost() > maxStyleWork {
				return sides, spec, false
			}
			if !r.matches(name, classes, work) {
				continue
			}
			for k, s := range r.sides {
				if s != sideUnset && (r.specificity > spec[k] || r.specificity == spec[k] && i > at[k]) {
					sides[k], spec[k], at[k] = s, r.specificity, i
				}
			}
		}
	}
	return sides, spec, true
}

// parseStyleSheet reads the rules of a stylesheet that the boxes need. It
// reads whatever it is given to its end: what it cannot make sense of is
// passed over.
func parseStyleSheet(text string) *styleSheet {
	text = stripComments(text)
	sheet := &styleSheet{byClass: map[string][]int{}}
	for len(text) > 0 {
		open := strings.IndexAny(text, "{;")
		if open < 0 {
			break
		}
		prelude := strings.TrimSpace(text[:open])
		if text[open] == ';' {
			// an at-rule without a block, such as @import, or stray text
			text = text[open+1:]
			continue
		}
		body, rest := block(text[open+1:])
		text = rest
		if strings.HasPrefix(prelude, "@") {
			continue
		}

		sides := declarationSides(body)
		if sides == [4]side{} {
			continue
		}
		for _, sel := range strings.Split(prelude, ",") {
			element, classes, ok := classSelector(strings.ToLower(strings.TrimSpace(sel)))
			if !ok {
				continue
			}
			spec := 2 * len(classes)
			if element != "" {
				spec++
			}
			sheet.byClass[classes[0]] = append(sheet.byClass[classes[0]], len(sheet.rules))
			sheet.rules = append(sheet.rules, styleRule{element: element, classes: classes, specificity: spec, sides: sides})
		}
	}
	return sheet
}

// stripComments removes the comments from a stylesheet.
func stripComments(text string) string {
	var out strings.Builder
	for {
		start := strings.Index(text, "/*")
		if start < 0 {
			out.WriteString(text)
			return out.String()
		}
		out.WriteString(text[:start])
		end := strings.Index(text[start+2:], "*/")
		if end < 0 {
			return out.String()
		}
		out.WriteByte(' ')
		text = text[start+2+end+2:]
	}
}

// block returns the text of a block whose opening brace is just before
// text, up to its matching closing brace, and what follows it. Braces inside
// quotes do not count; a block that is not closed goes to the end.
func block(text string) (body, rest string) {
	depth := 0
	var quote byte
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '{':
			depth++
		case c == '}':
			if depth == 0 {
				return text[:i], text[i+1:]
			}
			depth--
		}
	}
	return text, ""
}

// classSelector reads a selector in lower case that is classes, alone or
// after an element name or "*", and returns the element ("" for any) and the
// classes; ok is false for any other selector.
func classSelector(sel string) (element string, classes []string, ok bool) {
	parts := strings.Split(sel, ".")
	element = parts[0]
	if element == "*" {
		element = ""
	}
	if len(parts) < 2 || !isName(element, true) {
		return "", nil, false
	}
	for _, c := range parts[1:] {
		if !isName(c, false) {
			return "", nil, false
		}
		classes = append(classes, c)
	}
	return element, classes, true
}

// isName tells whether s is an element name or a class name without
// escapes; an element name may be empty where emptyOK.
func isName(s string, emptyOK bool) bool {
	if s == "" {
		return emptyOK
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r > 0x7f) {
			return false
		}
	}
	return true
}

// sideProperties are the properties that are read, and the sides each sets:
// top, right, bottom, left.
var sideProperties = map[string][]int{
	"border": {0, 1, 2, 3}, "border-top": {0}, "border-right": {1},
	"border-bottom": {2}, "border-left": {3},
}

// declarationSides returns what the declarations of a rule, or of a style
// attribute, say about the four sides; the last declaration of a side wins.
func declarationSides(body string) [4]side {
	var sides [4]side
	for _, decl := range strings.Split(body, ";") {
		name, value, found := strings.Cut(decl, ":")
		if !found {
			continue
		}
		set := sideProperties[strings.ToLower(strings.TrimSpace(name))]
		value = strings.ToLower(value)
		if set == nil || strings.Contains(value, "!important") {
			continue
		}
		s := sideNone
		if isBorder(value) {
			s = sideBorder
		}
		for _, k := range set {
			sides[k] = s
		}
	}
	return sides
}

// borderStyles are the values of a border's style that draw a line.
var borderStyles = map[string]bool{
	"solid": true, "dashed": true, "dotted": true, "double": true,
	"groove": true, "ridge": true, "inset": true, "outset": true,
}

// isBorder tells whether the value of a border property, in lower case,
// draws a border: it names a style that draws a line, and no width of 0.
// Without a style there is no border, as in CSS; none, hidden and a width of
// 0 are none, as are inherit, initial and the like.
func isBorder(value string) bool {
	// what is inside rgb() and the like is no width
	var plain strings.Builder
	depth := 0
	for _, r := range value {
		switch {
		case r == '(':
			depth++
		case r == ')':
			depth = max(depth-1, 0)
		case depth == 0:
			plain.WriteRune(r)
		}
	}

	styled := false
	for _, word := range strings.Fields(plain.String()) {
		if borderStyles[word] {
			styled = true
		}
		if word == "none" || word == "hidden" {
			return false
		}
		number := strings.TrimRight(word, "abcdefghijklmnopqrstuvwxyz%")
		if n, err := strconv.ParseFloat(number, 64); err == nil && n == 0 && number != "" {
			return false
		}
	}
	return styled
}

// boxFinder tells which blocks of a book's documents are boxes. styles
// returns the stylesheet a link of the current document names, nil for one
// that cannot be read; it may be nil itself, and then only the classes of
// noteClasses make a box. work counts what matching rules has cost the
// book so far (maxStyleWork); nil, it is not counted.
type boxFinder struct {
	styles func(href string) *styleSheet
	work   *int
}

// isBox tells whether an element of this name, with these attributes (as
// tagOf returns them), is a box, the stylesheets of its document being
// sheets.
func (f *boxFinder) isBox(name string, attrs map[string]string, sheets []*styleSheet) bool {
	if !boxTags[name] {
		return false
	}
	classes := newClassSet(attrs["class"])

	work := f.work
	if work == nil {
		work = new(int)
	}
	if *work > maxStyleWork {
		sheets = nil
	}

	// The stylesheets are taken in the order linked, so of two at the
	// specificity of a side's value so far the later one wins, and a less
	// specific one never does.
	var sides [4]side
	best := [4]int{-1, -1, -1, -1}
	for _, sheet := range sheets {
		from, spec, ok := sheet.match(name, &classes, work)
		if !ok {
			// spent: this block, and every one after it, is matched to no
			// stylesheet
			*work = maxStyleWork + 1
			sides = [4]side{}
			break
		}
		for k, s := range from {
			if s != sideUnset && spec[k] >= best[k] {
				sides[k] = s
				best[k] = spec[k]
			}
		}
	}

	apply := func(from [4]side) {
		for k, s := range from {
			if s != sideUnset {
				sides[k] = s
			}
		}
	}
	if style := attrs["style"]; style != "" {
		apply(declarationSides(style))
	}

	if sides != [4]side{} {
		return sides == [4]side{sideBorder, sideBorder, sideBorder, sideBorder}
	}
	for _, c := range classes.list {
		for _, note := range noteClasses {
			if c == note {
				return true
			}
		}
	}
	return false
}

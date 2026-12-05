package epub

import (
	"hash/maphash"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/harleypig/termreader/internal/fb2text"
)

// The normal form of a book's styles (#190; the types are fb2text's). Read
// only when it is asked for (ParseStyles, ParseBookContentsStyles): the
// reader reads it for the looks of stretches of text, and the boxes still
// come from style.go.
//
// Each element that holds text gets a look: the base's look of its tag
// (fb2text.BaseMarkLook, and below), with the rules of the document's
// stylesheets that match it on top, then its style attribute, following
// the cascade - !important first, then the style attribute over the rules,
// then specificity, then the order written, the stylesheets in the order
// the document links them or holds them in <style>. The book's rules win
// over the base property by property. Slant, weight, lines, small
// capitals, changed letters, colour, face and size pass from an element to
// those inside it; a block left out (display: none) leaves out what is in
// it, and visibility passes inward as CSS has it. Nothing else does.
//
// A line takes the look of its block, with the space and the side borders
// of every block around it: left and right space added up, the space above
// of the blocks the line begins (the largest margin, the paddings added
// up), and the space below of those it ends. A stretch is text under an
// inline element whose passing properties differ from the line's, or that
// says a property of its own (a background, raised).
//
// What is read is bounded as the boxes are, with a count of its own so
// that the form can never change a box: a stylesheet of more than 1 MiB is
// passed over, as are those past 16 MiB for the book, the <style> elements
// counted with them; the work of matching rules is counted against
// maxStyleWork, and past it no rule and no style attribute gives a look;
// an element nested deeper than maxStyleDepth takes the look of the one
// around it; past fb2text.MaxStyles looks the table takes no new one. What
// is passed over is noted in the table (fb2text.Styles.PassedOver). A
// stylesheet in UTF-16 is read where it begins with a byte order mark; one
// that holds a NUL byte otherwise is passed over as not UTF-8. Font
// files (@font-face) and pictures a stylesheet draws (url()) are not
// carried; a property outside the form is carried as name and value
// (fb2text.Style.Other).

// maxStyleDepth is how deep elements are followed for the looks that pass
// inward; one nested deeper takes the look of the element around it. An
// honest book nests a dozen deep, a few dozen at most.
const maxStyleDepth = 64

// maxElementOrigins is how many places an element's look is noted to come
// from: enough to tell a reader why, and no more, as a hostile stylesheet
// can match every rule.
const maxElementOrigins = 8

// declWork is what a declaration of a matching rule counts against
// maxStyleWork, for putting it in the order of the cascade and applying it.
// Counted as one look-up, 30,000 rules that all match every paragraph took
// 4.6 s to reach the bound; counted as 32, 0.4 s, which is what the bound
// of the boxes allows (measured 2026-12-04, without the race detector).
const declWork = 32

// maxFormWork is the bound of the work of the form: that of the boxes,
// counted apart. A variable for the tests.
var maxFormWork = maxStyleWork

// formBook is what the form of one book needs across its documents: the
// table, the stylesheets read (each once), and what reading and matching
// has cost.
type formBook struct {
	table *fb2text.Styles
	// sheets returns the stylesheets a link in a document of the directory
	// dir names: those it imports, then itself; nil for one not read.
	sheets func(dir, href string) []*cssSheet
	// size is what the stylesheets the form read unpacked to, and work what
	// matching has cost (maxStyleWork)
	size        int64
	work        int
	spent, deep bool
	// manyStretches is true once a line has held maxLineStretches
	manyStretches bool
	// doc and dir are the document being read and its directory
	doc, dir string
	// looks holds each distinct look an element or a line has had, once,
	// by its hash: they point into it rather than each holding a copy,
	// which on a long book cost more than the text. Keyed by the look
	// itself, the map held every look twice, a look being near a kilobyte.
	// A look in it is never changed; nLooks is how many it holds.
	looks     map[uint64][]*fb2text.Style
	nLooks    int
	seed      maphash.Seed
	looksFull bool
}

// maxFormLooks is how many distinct looks of elements and lines formBook
// keeps: an honest book has a few hundred, and a book whose every element
// has a style attribute of its own would otherwise keep one for each. Past
// it a new look says nothing (noLook), as past fb2text.MaxStyles in the
// table. A variable for the tests.
var maxFormLooks = 1 << 15

// maxLineStretches is how many stretches one line holds; the text of the
// line past them takes the look of its line. Every test book and the books
// the cost was measured on have at most 2 to a line, and a line whose
// every word of a long paragraph has a look of its own stays under it; a
// book made to cost holds thousands (#190). A variable for the tests.
var maxLineStretches = 1024

// noLook is the look that says nothing, never changed.
var noLook fb2text.Style

// look returns the one copy of s in fb.looks.
func (fb *formBook) look(s fb2text.Style) *fb2text.Style {
	if fb.looks == nil {
		fb.looks, fb.seed = map[uint64][]*fb2text.Style{}, maphash.MakeSeed()
	}
	h := maphash.Comparable(fb.seed, s)
	for _, p := range fb.looks[h] {
		if *p == s {
			return p
		}
	}
	if fb.nLooks >= maxFormLooks {
		if !fb.looksFull {
			fb.looksFull = true
			fb.table.PassOver("looks", "more than "+strconv.Itoa(maxFormLooks)+
				" distinct looks of elements and lines: those past the bound say nothing")
		}
		return &noLook
	}
	// a copy made here, as taking the address of s would put every s on
	// the heap, the many that are found as well
	p := new(fb2text.Style)
	*p = s
	fb.looks[h] = append(fb.looks[h], p)
	fb.nLooks++
	return p
}

// elemForm is the look of an open element and what its text needs.
type elemForm struct {
	name    string
	classes classSet
	// style is its look, computed: its own with what passes inward from
	// the element around it; origins are where its own came from
	style   *fb2text.Style
	origins []string
	block   bool
	// blk is the innermost block it is in, itself for a block
	blk *elemForm
	// stretch is the look of the text right in it, and stretchNum its
	// number, -1 until a character needs it
	stretch    *fb2text.Style
	stretchNum int
	// For a block: its right and left space and border with those of the
	// blocks around it, and where they came from.
	sideM, sideP [2]fb2text.Length
	sideB        [2]fb2text.Border
	sideOrigins  []string
	// ctx numbers its chain of elements for formMemo, -1 for one not
	// remembered
	ctx int32
}

// formKey is what the look of an element depends on, as formMemo keeps
// it: the chain of elements around it (the ctx of the one around, 0 for
// none), its name, and its class and style attributes as written.
type formKey struct {
	parent               int32
	name, classes, style string
}

// maxFormMemo is how many chains of elements a document remembers the look
// of. An honest book has a few hundred; one past it is matched each time,
// as every element was before the memo. A variable for the tests.
var maxFormMemo = 1 << 14

// formLine is the look of a line of the document, kept until the document
// ends because the space below it is known only when its blocks close.
type formLine struct {
	style     *fb2text.Style
	origins   []string
	stretches []fb2text.StyleSpan
	text      bool
}

// formLink takes the stylesheets of a <link> for the form.
func (c *converter) formLink(attrs map[string]string) {
	if !hasWord(attrs["rel"], "stylesheet") || hasWord(attrs["rel"], "alternate") || !mediaOK(attrs["media"]) {
		return
	}
	// the looks remembered were matched against the stylesheets before it
	c.formMemo = nil
	for _, sheet := range c.form.sheets(c.form.dir, attrs["href"]) {
		// a stylesheet linked again counts once, at its last link
		for i, have := range c.formSheets {
			if have == sheet {
				c.formSheets = append(c.formSheets[:i], c.formSheets[i+1:]...)
				break
			}
		}
		c.formSheets = append(c.formSheets, sheet)
	}
}

// formStyleElement reads the text of a <style> element that ended.
func (c *converter) formStyleElement() {
	text := c.styleText.String()
	c.styleText = nil
	fb := c.form
	what := "a <style> element of " + fb.doc
	switch {
	case len(text) > maxStyleSize:
		fb.table.PassOver(what, "larger than 1 MiB")
		return
	case fb.size+int64(len(text)) > maxStyleTotal:
		fb.table.PassOver(what, "the stylesheets of the book are past 16 MiB")
		return
	}
	fb.size += int64(len(text))
	for _, mark := range []string{"<![CDATA[", "]]>", "<!--", "-->"} {
		text = strings.ReplaceAll(text, mark, " ")
	}
	sheet := parseFormSheet(text, "<style> of "+fb.doc)
	if sheet.passed > 0 {
		fb.table.PassOver(sheet.name, passedSelectors(sheet.passed))
	}
	c.formMemo = nil
	for _, imp := range sheet.imports {
		c.formSheets = append(c.formSheets, fb.sheets(fb.dir, imp.href)...)
	}
	c.formSheets = append(c.formSheets, sheet)
}

// passedSelectors says why n selectors were passed over.
func passedSelectors(n int) string {
	what := " selectors of kinds"
	if n == 1 {
		what = " selector of a kind"
	}
	return strconv.Itoa(n) + what + " not read yet (an id, a child or sibling, an attribute, a pseudo-class or pseudo-element)"
}

// formOpen gives the element just pushed its look.
func (c *converter) formOpen(name string, attrs map[string]string) {
	fb := c.form
	n := len(c.stack)
	e := &c.stack[n-1]
	var parent *elemForm
	if n >= 2 {
		parent = c.stack[n-2].form
	}
	if n > maxStyleDepth && parent != nil {
		if !fb.deep {
			fb.deep = true
			fb.table.PassOver(fb.doc, "elements nested more than "+strconv.Itoa(maxStyleDepth)+
				" deep: each deeper one takes the look of the one around it")
		}
		e.form = parent
		return
	}

	// an element whose chain of elements is one met before has the look it
	// had then (formMemo)
	key := formKey{name: name, classes: attrs["form-class"], style: attrs["form-style"]}
	if parent != nil {
		key.parent = parent.ctx
	}
	cacheable := key.parent >= 0 && !fb.spent
	e.formFirst = len(c.lines)
	if memo, ok := c.formMemo[key]; ok && cacheable && c.formCost(1) {
		// one look for every element of the chain, as nothing in it is the
		// element's own: where its lines begin is on the stack (formFirst)
		if memo.block {
			c.pendingTops = append(c.pendingTops, n-1)
		}
		e.form, e.formOwn = memo, true
		return
	}

	// the form matches a class as written, as CSS does (tagOf keeps it so)
	f := &elemForm{name: name, classes: newClassSet(attrs["form-class"]), block: blockTags[name], stretchNum: -1, ctx: -1}
	var parentStyle *fb2text.Style
	if parent != nil {
		parentStyle = parent.style
	}
	own := c.cascade(f, attrs, parentStyle)
	f.style = fb.look(inheritStyle(own, parentStyle))
	// remembered only while matching had its way, so that the look is the
	// one it would have been without the memo
	if cacheable && !fb.spent && len(c.formMemo) < maxFormMemo {
		if c.formMemo == nil {
			c.formMemo = map[formKey]*elemForm{}
		}
		c.formCtx++
		f.ctx = c.formCtx
		c.formMemo[key] = f
	}

	if f.block {
		f.blk = f
		f.stretch = fb.look(f.style.Run())
		f.sideM = [2]fb2text.Length{f.style.Margin[1], f.style.Margin[3]}
		f.sideP = [2]fb2text.Length{f.style.Padding[1], f.style.Padding[3]}
		f.sideB = [2]fb2text.Border{f.style.Border[1], f.style.Border[3]}
		says := f.sideM != [2]fb2text.Length{} || f.sideP != [2]fb2text.Length{} || f.sideB != [2]fb2text.Border{}
		if parent != nil && parent.blk != nil {
			outer := parent.blk
			for k := range 2 {
				f.sideM[k] = addLength(outer.sideM[k], f.sideM[k])
				f.sideP[k] = addLength(outer.sideP[k], f.sideP[k])
				if f.sideB[k] == (fb2text.Border{}) {
					f.sideB[k] = outer.sideB[k]
				}
			}
			f.sideOrigins = outer.sideOrigins
		}
		if says {
			f.sideOrigins = append(append([]string(nil), f.sideOrigins...), f.origins...)
		}
		c.pendingTops = append(c.pendingTops, n-1)
	} else {
		if parent != nil {
			f.blk = parent.blk
		}
		// what the inline elements up to the block say of their own
		var acc fb2text.Style
		if parent != nil && !parent.block {
			acc = notPassing(*parent.stretch)
		}
		f.stretch = fb.look(fb2text.Overlay(f.style.Run(), fb2text.Overlay(acc, notPassing(own))))
	}
	e.form, e.formOwn = f, true
}

// notPassing returns s without the properties that pass inward.
func notPassing(s fb2text.Style) fb2text.Style {
	s.Slant, s.Weight, s.Lines, s.SmallCaps, s.Transform, s.Color, s.Face = "", 0, "", "", "", "", ""
	s.Size = fb2text.Length{}
	return s
}

// inheritStyle returns the look of an element whose own look is own, in
// one whose look is parent (nil for none): the properties CSS inherits
// pass inward where the element says nothing of them, lines add up, and a
// hidden element hides what is in it (see fb2text's normal form).
func inheritStyle(own fb2text.Style, parent *fb2text.Style) fb2text.Style {
	if parent == nil {
		return own
	}
	out := own
	pick := func(dst *string, from string) {
		if *dst == "" {
			*dst = from
		}
	}
	pick(&out.Slant, parent.Slant)
	if out.Weight == 0 {
		out.Weight = parent.Weight
	}
	out.Lines = fb2text.AddLines(parent.Lines, out.Lines)
	pick(&out.SmallCaps, parent.SmallCaps)
	pick(&out.Transform, parent.Transform)
	pick(&out.Color, parent.Color)
	pick(&out.Face, parent.Face)
	if !out.Size.Said {
		out.Size = parent.Size
	}
	pick(&out.Align, parent.Align)
	if !out.Indent.Said {
		out.Indent = parent.Indent
	}
	pick(&out.WhiteSpace, parent.WhiteSpace)
	pick(&out.ListStyle, parent.ListStyle)
	pick(&out.Visibility, parent.Visibility)
	if parent.Display == "none" {
		out.Display = "none"
	}
	return out
}

// baseLook is the look the base gives an element: that of its mark
// (fb2text.BaseMarkLook), a heading centred and preformatted text kept as
// written as fb2text.BaseLineLook has them, and the classes the common
// tools give an author's note a border, as the boxes do.
func baseLook(name string, classes *classSet) (fb2text.Style, string) {
	s := fb2text.BaseMarkLook(markTags[name])
	kind := fb2text.Paragraph
	if len(name) == 2 && name[0] == 'h' && name[1] >= '1' && name[1] <= '6' {
		kind = fb2text.Title
	}
	s = fb2text.Overlay(s, fb2text.BaseLineLook(kind, blockKinds[name]))
	origin := ""
	if s != (fb2text.Style{}) {
		origin = "base: " + name
	}
	// in any letter case, as the boxes find them
	for _, note := range noteClasses {
		if slices.ContainsFunc(classes.list, func(c string) bool { return strings.EqualFold(c, note) }) {
			for k := range 4 {
				s.Border[k].Style = "solid"
			}
			origin = "base: ." + note
		}
	}
	return s, origin
}

// matched is a declaration of a rule that matches an element, and where it
// stands in the cascade.
type matched struct {
	d                      decl
	rank, spec, sheet, row int
}

// The ranks of the cascade, lowest first.
const (
	rankRule = iota + 1
	rankAttribute
	rankImportantRule
	rankImportantAttribute
)

// cascade returns the element's own look: the base's, and the declarations
// of the rules and the style attribute in the order of the cascade. It
// notes where it came from in f.origins.
func (c *converter) cascade(f *elemForm, attrs map[string]string, parent *fb2text.Style) fb2text.Style {
	fb := c.form
	own, origin := baseLook(f.name, &f.classes)
	if origin != "" {
		f.origins = append(f.origins, origin)
	}

	var found []matched
	anc := c.stack[:len(c.stack)-1]
	for si, sheet := range c.formSheets {
		if fb.spent {
			break
		}
		try := func(rows []int) {
			for _, ri := range rows {
				r := &sheet.rules[ri]
				ok, within := c.formMatches(r, f, anc)
				if !within {
					c.formSpent()
					return
				}
				// what a matching rule costs to put in order and apply is
				// counted too, each declaration as declWork look-ups
				if !ok || !c.formCost(declWork*len(r.decls)) {
					continue
				}
				for _, d := range r.decls {
					rank := rankRule
					if d.important {
						rank = rankImportantRule
					}
					found = append(found, matched{d: d, rank: rank, spec: r.specificity, sheet: si, row: ri})
				}
				if len(f.origins) < maxElementOrigins {
					f.origins = append(f.origins, r.text+" ("+sheet.name+")")
				}
			}
		}
		for _, cl := range f.classes.list {
			if !c.formCost(1) {
				break
			}
			try(sheet.byClass[cl])
		}
		if !fb.spent && c.formCost(1) {
			try(sheet.byElement[f.name])
		}
		if !fb.spent {
			try(sheet.any)
		}
	}
	if style := attrs["form-style"]; style != "" && c.formCost(1+strings.Count(style, ";")) {
		for _, d := range parseDecls(style) {
			rank := rankAttribute
			if d.important {
				rank = rankImportantAttribute
			}
			found = append(found, matched{d: d, rank: rank})
		}
		f.origins = append(f.origins, "style attribute")
	}

	sort.SliceStable(found, func(i, j int) bool {
		a, b := found[i], found[j]
		if a.rank != b.rank {
			return a.rank < b.rank
		}
		if a.spec != b.spec {
			return a.spec < b.spec
		}
		if a.sheet != b.sheet {
			return a.sheet < b.sheet
		}
		return a.row < b.row
	})
	var other map[string]string
	for _, m := range found {
		if strings.HasPrefix(m.d.key, "other:") {
			if other == nil {
				other = map[string]string{}
			}
			name := m.d.key[len("other:"):]
			other[name] = name + ": " + m.d.val
			continue
		}
		applyDecl(&own, m.d, parent)
	}
	if other != nil {
		own.Other = fb2text.JoinOther(other)
	}
	return own
}

// formCost adds n to the work of matching, and tells whether that stays
// within maxStyleWork; past it the work is spent.
func (c *converter) formCost(n int) bool {
	if c.form.spent {
		return false
	}
	if c.form.work+n > maxFormWork {
		c.formSpent()
		return false
	}
	c.form.work += n
	return true
}

// formSpent notes that the work of matching is spent.
func (c *converter) formSpent() {
	if !c.form.spent {
		c.form.spent = true
		c.form.table.PassOver(c.form.doc, "the work of matching the rules reached its bound here: "+
			"from here on only the base gives looks")
	}
}

// formMatches tells whether the rule matches the element f inside the
// elements anc, and within false when the work ran out first. A selector of
// descendants is matched from its last part, each part before it to the
// nearest element around that matches it, which finds a match where there
// is one.
func (c *converter) formMatches(r *cssRule, f *elemForm, anc []element) (ok, within bool) {
	last := len(r.sel) - 1
	if !c.formCost(1 + len(r.sel[last].classes)) {
		return false, false
	}
	if !r.sel[last].matches(f.name, &f.classes) {
		return false, true
	}
	j := len(anc) - 1
	for k := last - 1; k >= 0; k-- {
		found := false
		for ; j >= 0; j-- {
			a := anc[j].form
			if a == nil || !anc[j].formOwn {
				continue
			}
			if !c.formCost(1 + len(r.sel[k].classes)) {
				return false, false
			}
			if r.sel[k].matches(a.name, &a.classes) {
				found = true
				j--
				break
			}
		}
		if !found {
			return false, true
		}
	}
	return true, true
}

// matches tells whether an element of this name with these classes is one
// the compound names.
func (p *compound) matches(name string, classes *classSet) bool {
	if p.element != "" && p.element != name {
		return false
	}
	for _, want := range p.classes {
		if !classes.has(want) {
			return false
		}
	}
	return true
}

// formClose ends what an own block needs when it closes, at stack index
// at, whose lines begin at the line first: the space below of the block goes
// to its last line; a block without a line leaves nothing.
func (c *converter) formClose(f *elemForm, at, first int) {
	if last := len(c.pendingTops) - 1; last >= 0 && c.pendingTops[last] == at {
		c.pendingTops = c.pendingTops[:last]
		return
	}
	if !f.style.Margin[2].Said && !f.style.Padding[2].Said && f.style.Border[2] == (fb2text.Border{}) {
		return
	}
	for i := len(c.lineForm) - 1; i >= first && i >= 0; i-- {
		if !c.lineForm[i].text {
			continue
		}
		l := &c.lineForm[i]
		st := *l.style
		st.Margin[2] = maxLength(st.Margin[2], f.style.Margin[2])
		st.Padding[2] = addLength(st.Padding[2], f.style.Padding[2])
		if st.Border[2] == (fb2text.Border{}) {
			st.Border[2] = f.style.Border[2]
		}
		l.style = c.form.look(st)
		if f.style.Margin[2].Said || f.style.Padding[2].Said || f.style.Border[2] != (fb2text.Border{}) {
			l.origins = append(l.origins, f.origins...)
		}
		return
	}
}

// formLineBegin works out the look of the line whose first character is
// being put.
func (c *converter) formLineBegin() {
	c.lastForm, c.curStretch, c.stretches, c.stretchesFull = nil, 0, nil, false
	n := len(c.stack)
	if n == 0 || c.stack[n-1].form == nil || c.stack[n-1].form.blk == nil {
		c.curLine, c.curRun, c.curLineOrigins = fb2text.Style{}, fb2text.Style{}, nil
		return
	}
	b := c.stack[n-1].form.blk
	st := *b.style
	st.Margin[1], st.Margin[3] = b.sideM[0], b.sideM[1]
	st.Padding[1], st.Padding[3] = b.sideP[0], b.sideP[1]
	st.Border[1], st.Border[3] = b.sideB[0], b.sideB[1]
	for _, k := range []int{0, 2} {
		st.Margin[k], st.Padding[k], st.Border[k] = fb2text.Length{}, fb2text.Length{}, fb2text.Border{}
	}
	origins := append(append([]string(nil), b.origins...), b.sideOrigins...)
	for k := len(c.pendingTops) - 1; k >= 0; k-- {
		a := c.stack[c.pendingTops[k]].form
		st.Margin[0] = maxLength(st.Margin[0], a.style.Margin[0])
		st.Padding[0] = addLength(st.Padding[0], a.style.Padding[0])
		if st.Border[0] == (fb2text.Border{}) {
			st.Border[0] = a.style.Border[0]
		}
		if a != b && (a.style.Margin[0].Said || a.style.Padding[0].Said || a.style.Border[0] != (fb2text.Border{})) {
			origins = append(origins, a.origins...)
		}
	}
	c.pendingTops = c.pendingTops[:0]
	c.curLine, c.curRun, c.curLineOrigins = st, st.Run(), origins
	c.putDepth = 0
}

// formChar notes the look of the character put writes next, at the
// current end of the line: a stretch begins or ends where it changes.
func (c *converter) formChar() {
	var top *elemForm
	if n := len(c.stack); n > 0 {
		top = c.stack[n-1].form
	}
	c.formCharOf(top)
}

// formSpace notes the look of the spaces put writes before the next
// character: that of the innermost element open both at the character
// before them and at the next, as the marks have it, so that a space
// between two elements of one look is in neither ("<u>a</u> <u>b</u>").
// The spaces a line begins with are in none.
func (c *converter) formSpace() {
	var e *elemForm
	if d := min(c.putDepth, len(c.stack)); d > 0 {
		e = c.stack[d-1].form
	}
	c.formCharOf(e)
}

// formCharOf is formChar for text right in top, nil for none.
func (c *converter) formCharOf(top *elemForm) {
	if c.stretchesFull {
		return
	}
	if top != c.lastForm || top == nil {
		c.lastForm = top
		c.wantStretch = 0
		if top != nil && *top.stretch != c.curRun {
			if top.stretchNum < 0 {
				top.stretchNum = c.form.table.Intern(*top.stretch, top.origins...)
			}
			c.wantStretch = top.stretchNum
		}
	}
	if c.wantStretch != c.curStretch {
		if c.curStretch != 0 {
			c.stretches = append(c.stretches, fb2text.StyleSpan{Span: fb2text.Span{Start: c.stretchStart, End: c.stretchEnd}, Style: c.curStretch})
		}
		c.curStretch = c.wantStretch
		c.stretchStart = c.cur.Len()
		if c.curStretch != 0 && len(c.stretches) >= maxLineStretches {
			c.curStretch, c.stretchesFull = 0, true
			if fb := c.form; !fb.manyStretches {
				fb.manyStretches = true
				fb.table.PassOver(fb.doc, "a line with more than "+strconv.Itoa(maxLineStretches)+
					" stretches of a look of their own: the text past them takes the look of its line")
			}
		}
	}
}

// takeStretches returns the stretches of the line that ends, and forgets
// them.
func (c *converter) takeStretches() []fb2text.StyleSpan {
	if c.form == nil {
		return nil
	}
	if c.curStretch != 0 {
		c.stretches = append(c.stretches, fb2text.StyleSpan{Span: fb2text.Span{Start: c.stretchStart, End: c.stretchEnd}, Style: c.curStretch})
	}
	out := c.stretches
	c.stretches, c.curStretch, c.lastForm, c.stretchesFull = nil, 0, nil, false
	return out
}

// formFinish makes the form of the lines of the document, numbering their
// looks, and forgets the looks.
func (c *converter) formFinish() {
	c.forms = make([]fb2text.LineLook, len(c.lines))
	for i := range c.forms {
		if i < len(c.lineForm) && c.lineForm[i].text {
			f := &c.lineForm[i]
			c.forms[i] = fb2text.LineLook{Style: c.form.table.Intern(*f.style, f.origins...), Styles: f.stretches}
		}
	}
	c.lineForm = nil
}

// emLength returns a length in em, for adding two of different units: a
// px is a sixteenth, a pt a twelfth; ok is false for a unit that has no
// such measure (%, a keyword).
func emLength(l fb2text.Length) (float64, bool) {
	switch l.Unit {
	case "em", "rem":
		return l.Num, true
	case "px":
		return l.Num / 16, true
	case "pt":
		return l.Num / 12, true
	case "":
		return 0, l.Num == 0
	}
	return 0, false
}

// addLength adds two lengths: one not said or 0 adds nothing; of two units
// a length in the same unit, else in em where both have a measure in em,
// else the first stands.
func addLength(a, b fb2text.Length) fb2text.Length {
	switch {
	case !b.Said || b.Said && b.Num == 0 && b.Unit == "":
		if !a.Said {
			return b
		}
		return a
	case !a.Said || a.Num == 0 && a.Unit == "":
		return b
	case a.Unit == b.Unit:
		return fb2text.Length{Num: a.Num + b.Num, Unit: a.Unit, Said: true}
	}
	x, okA := emLength(a)
	y, okB := emLength(b)
	if okA && okB {
		return fb2text.Length{Num: x + y, Unit: "em", Said: true}
	}
	return a
}

// maxLength returns the larger of two lengths, as margins that meet give
// the larger; of two that cannot be compared, the second.
func maxLength(a, b fb2text.Length) fb2text.Length {
	if !a.Said {
		return b
	}
	if !b.Said {
		return a
	}
	if a.Unit == b.Unit {
		if a.Num >= b.Num {
			return a
		}
		return b
	}
	x, okA := emLength(a)
	y, okB := emLength(b)
	if okA && okB && x > y {
		return a
	}
	return b
}

// applyDecl puts a declaration of the form on the look s of an element in
// one whose look is parent (nil for none).
func applyDecl(s *fb2text.Style, d decl, parent *fb2text.Style) {
	str, length := styleField(s, d.key)
	switch d.val {
	case "":
		switch {
		case str != nil:
			*str = ""
		case length != nil:
			*length = fb2text.Length{}
		}
		return
	case "inherit":
		if parent == nil {
			applyDecl(s, decl{key: d.key, val: "unset"}, nil)
			return
		}
		if d.key == "weight" {
			s.Weight = parent.Weight
			return
		}
		pstr, plength := styleField(parent, d.key)
		switch {
		case str != nil:
			*str = *pstr
		case length != nil:
			*length = *plength
		}
		return
	case "unset", "revert":
		switch {
		case d.key == "weight":
			s.Weight = 0
		case str != nil:
			*str = ""
		case length != nil:
			*length = fb2text.Length{}
		}
		return
	case "initial":
		switch {
		case d.key == "weight":
			s.Weight = 400
		case str != nil:
			*str = initialWords[d.key]
		case length != nil:
			*length = fb2text.Length{}
			if initialZero[d.key] {
				*length = fb2text.Length{Said: true}
			}
		}
		return
	}

	switch {
	case d.key == "weight":
		pw := 400
		if parent != nil && parent.Weight != 0 {
			pw = parent.Weight
		}
		switch d.val {
		case "bolder":
			s.Weight = 700
			if pw >= 600 {
				s.Weight = 900
			}
		case "lighter":
			s.Weight = 400
			if pw < 600 {
				s.Weight = 100
			}
		default:
			s.Weight, _ = strconv.Atoi(d.val)
		}
	case str != nil:
		*str = d.val
	case length != nil:
		if l, ok := parseLength(d.val); ok {
			*length = l
		} else {
			*length = fb2text.Length{Unit: d.val, Said: true}
		}
	}
}

// initialWords are the initial values of the properties held as words,
// where the form has one to say; initialZero the lengths whose initial
// value is 0.
var (
	initialWords = map[string]string{
		"slant": "upright", "lines": "none", "caps": "normal", "transform": "none",
		"display": "inline", "visibility": "visible", "position": "static",
		"white-space": "normal", "raise": "baseline",
	}
	initialZero = map[string]bool{
		"indent": true, "margin-top": true, "margin-right": true, "margin-bottom": true,
		"margin-left": true, "padding-top": true, "padding-right": true,
		"padding-bottom": true, "padding-left": true,
	}
)

// styleField returns the field of s a key of the form sets: a word or a
// length; both nil for the weight, which is a number.
func styleField(s *fb2text.Style, key string) (*string, *fb2text.Length) {
	switch key {
	case "slant":
		return &s.Slant, nil
	case "lines":
		return &s.Lines, nil
	case "caps":
		return &s.SmallCaps, nil
	case "transform":
		return &s.Transform, nil
	case "color":
		return &s.Color, nil
	case "face":
		return &s.Face, nil
	case "background":
		return &s.Background, nil
	case "raise":
		return &s.Raise, nil
	case "align":
		return &s.Align, nil
	case "display":
		return &s.Display, nil
	case "visibility":
		return &s.Visibility, nil
	case "position":
		return &s.Position, nil
	case "white-space":
		return &s.WhiteSpace, nil
	case "break-before":
		return &s.BreakBefore, nil
	case "break-after":
		return &s.BreakAfter, nil
	case "list-style":
		return &s.ListStyle, nil
	case "size":
		return nil, &s.Size
	case "indent":
		return nil, &s.Indent
	case "left":
		return nil, &s.Left
	}
	if k, ok := sideIndex[key]; ok {
		switch {
		case strings.HasPrefix(key, "margin"):
			return nil, &s.Margin[k]
		case strings.HasPrefix(key, "padding"):
			return nil, &s.Padding[k]
		case strings.HasSuffix(key, "-style"):
			return &s.Border[k].Style, nil
		case strings.HasSuffix(key, "-color"):
			return &s.Border[k].Color, nil
		default:
			return nil, &s.Border[k].Width
		}
	}
	return nil, nil
}

// sideIndex is the side, top first, of each key of a box property.
var sideIndex = func() map[string]int {
	m := map[string]int{}
	for k, side := range []string{"top", "right", "bottom", "left"} {
		for _, key := range []string{"margin-" + side, "padding-" + side, "border-" + side + "-style",
			"border-" + side + "-color", "border-" + side + "-width"} {
			m[key] = k
		}
	}
	return m
}()

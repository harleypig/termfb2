package epub

import (
	"bytes"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"

	"github.com/harleypig/termreader/internal/fb2text"
)

const noBreakSpace = 0xa0

// What an open element changes, to be undone when it is closed.
const (
	fSkip = 1 << iota
	fEm
	fTitle
	fEpi
	fEpiAuth
	fPre
	fList
	fQuote
	fBox
	fMark
	fLink
	fNote
)

// isNote tells whether an element with these attributes is a note, by the
// words of its epub:type or its role.
func isNote(attrs map[string]string) bool {
	for _, w := range []string{"footnote", "endnote", "rearnote", "note"} {
		if hasWord(attrs["epub:type"], w) {
			return true
		}
	}
	return hasWord(attrs["role"], "doc-footnote") || hasWord(attrs["role"], "doc-endnote")
}

// openLink is a link whose element is open: what the line's link gets, and
// its index in the links of the line, -1 until the line has a character of
// it.
type openLink struct {
	href string
	note bool
	at   int
}

// markTags are the elements that put a mark on their text, and its kind.
var markTags = map[string]fb2text.MarkKind{
	"em": fb2text.Emphasised, "i": fb2text.Italic, "strong": fb2text.Strong,
	"b": fb2text.Bold, "u": fb2text.Underlined, "s": fb2text.Struck,
	"strike": fb2text.Struck, "del": fb2text.Deleted, "ins": fb2text.Inserted,
	"code": fb2text.Code, "tt": fb2text.Code, "kbd": fb2text.Code,
	"samp": fb2text.Code, "sub": fb2text.Subscript, "sup": fb2text.Superscript,
	"cite": fb2text.Cited, "small": fb2text.Small, "mark": fb2text.Highlighted,
}

// maxOpen is how many marks, and how many links, may be open at once and
// handed on; a link nested deeper, or a mark nested deeper inside a mark of
// its own kind, keeps its text and is not handed on. No book meant to be
// read nests so deep; a hostile one nesting thousands deep over thousands
// of line breaks took a gigabyte without the bound (#195).
const maxOpen = 16

// markOpen tells whether a mark of the kind is open.
func (c *converter) markOpen(kind fb2text.MarkKind) bool {
	for _, m := range c.openMarks {
		if m.kind == kind {
			return true
		}
	}
	return false
}

// openMark is a mark whose element is open: its kind, and its index in the
// marks of the line, -1 until the line has a character of it.
type openMark struct {
	kind fb2text.MarkKind
	at   int
}

// blockTags are the elements that end the line collected so far, at their
// start and at their end.
var blockTags = map[string]bool{
	"address": true, "article": true, "aside": true, "blockquote": true,
	"body": true, "caption": true, "center": true, "dd": true,
	"details": true, "dialog": true, "dir": true, "div": true, "dl": true,
	"dt": true, "fieldset": true, "figcaption": true, "figure": true,
	"footer": true, "form": true, "h1": true, "h2": true, "h3": true,
	"h4": true, "h5": true, "h6": true, "header": true, "hgroup": true,
	"html": true, "li": true, "main": true, "menu": true, "nav": true,
	"ol": true, "p": true, "pre": true, "section": true, "summary": true,
	"table": true, "tbody": true, "tfoot": true, "thead": true, "tr": true,
	"ul": true,
}

// skipTags are the elements that leave nothing, whatever is in them.
var skipTags = map[string]bool{
	"head": true, "title": true, "script": true, "style": true, "svg": true,
	"math": true, "template": true, "iframe": true, "object": true,
	"audio": true, "video": true, "canvas": true, "noscript": true,
	"noembed": true, "noframes": true, "map": true, "select": true,
	"textarea": true, "button": true, "datalist": true, "rp": true,
}

// voidTags are the elements that never have content or an end tag.
var voidTags = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true,
	"hr": true, "img": true, "input": true, "link": true, "meta": true,
	"param": true, "source": true, "track": true, "wbr": true,
}

type element struct {
	name  string
	flags uint16
	// block is the kind of block its text is in: its own, or that of the
	// element around it (blockOf).
	block fb2text.Block
	// list and item are the outermost list and the innermost item its text
	// is in (fb2text.Line.List, Item): its own, or those around it.
	list, item int
	// form is its look in the normal form (form.go), nil when the form is
	// not read; formOwn is false for one nested past maxStyleDepth, which
	// shares the look of the element around it. formFirst is how many lines
	// the document had when it opened.
	form      *elemForm
	formOwn   bool
	formFirst int
}

type list struct {
	ordered bool
	next    int
}

// converter turns one HTML document into lines for fb2text.FormatBook.
type converter struct {
	lines []fb2text.Line

	// The open elements, innermost last, and how many of each name are open:
	// an end tag for something that is not open is known at once.
	stack []element
	open  map[string]int
	lists []list
	// How many outermost lists and how many items have begun: the number of
	// the last one of each.
	listCount, itemCount int

	// How many open elements skip their content, emphasise it and so on.
	skip, em, title, epi, epiAuth, pre int
	// skippedBy is the name of the element that skips its content, while
	// skip is not 0: only the outermost one counts, as what is inside it
	// is skipped already.
	skippedBy string

	// The line being collected: its text, what it is, which is known when
	// its first character is, and its emphasised parts.
	cur      strings.Builder
	kind     fb2text.LineKind
	emphasis []fb2text.Span
	hasText  bool
	// An emphasised part of the line began at emStart and has not ended.
	emOpen  bool
	emStart int
	// The marks of the line, in the order they began, and the open ones,
	// innermost last.
	marks     []fb2text.Mark
	openMarks []openMark
	// The same for the links of the line.
	links     []fb2text.Link
	openLinks []openLink
	// The block the line came from, and its list and item, known when its
	// first character is, and whether a line break ends it.
	block      fb2text.Block
	list, item int
	endBreak   bool
	// note is the id of the outermost open note, empty outside one.
	note string
	// pictures are those after text of the line, InLine; waiting those
	// before any text, BeforeLine, which wait for the next line emitted.
	pictures, waiting []fb2text.Picture
	// White space that is written only if more text follows.
	spaces, nbsp int
	// The line has nothing but non-breaking spaces: an empty line.
	blank bool
	// A table cell began after text of its row: a separator is owed before
	// the next text, " | " in the line or "| " at the start of one, where a
	// block in the cell has begun a line (only inside a row). rowText tells
	// that the open row has text.
	cellSep, rowText bool
	// The marker of the list item that has no text yet.
	marker string
	// Right after <pre>: a line break here is not a line.
	preStart bool

	// What the table of contents and the links inside the book need
	// (contents.go). With findIDs every id is found: ids is where each one
	// is, and pending those found that wait for the line they are in.
	findIDs bool
	ids     map[string]textPlace
	pending []pendingID
	// runes is the number of characters in the first counted bytes of the
	// line (findID).
	counted, runes int
	// headings are the headings of the document, and level is that of the
	// heading being read, 1 to 6.
	headings []heading
	level    int

	// What the boxes need (style.go); boxes is nil where none are found.
	// sheets are the stylesheets the document links to that could be read,
	// box is how many boxes are open (only the outer one counts), and
	// boxPending tells that the outer one has no line yet.
	boxes      *boxFinder
	sheets     []*styleSheet
	box        int
	boxPending bool

	// What the normal form needs (form.go); form is nil where it is not
	// read. formSheets are the stylesheets of the document in the order of
	// the cascade, and styleText the text of the <style> element being
	// read. lineForm is the look of each line so far, beside lines, made
	// the form of the lines (forms) when the document ends. curLine is the
	// look of the line being collected, curRun what of it passes inward,
	// and curLineOrigins where it came from; pendingTops are the blocks, as
	// indexes of stack, that have no line yet. The stretches of the line so
	// far are stretches, and the open one is curStretch (0 for none) from
	// stretchStart to stretchEnd; lineStretches are those of the line being
	// emitted. lastForm and wantStretch are the look of the last
	// character's element and its stretch. stretchesFull is true once the
	// line holds maxLineStretches, and it takes no more.
	form                     *formBook
	formSheets               []*cssSheet
	styleText                *strings.Builder
	lineForm                 []formLine
	forms                    []fb2text.LineLook
	lineStretches            []fb2text.StyleSpan
	curLine, curRun          fb2text.Style
	curLineOrigins           []string
	pendingTops              []int
	stretches                []fb2text.StyleSpan
	curStretch, wantStretch  int
	stretchStart, stretchEnd int
	lastForm                 *elemForm
	stretchesFull            bool
	// formMemo is the look of each chain of elements met, and formCtx the
	// number of the last chain (form.go)
	formMemo map[formKey]*elemForm
	formCtx  int32
	// putDepth is how many elements have been open since the last
	// character put: those open on both sides of the spaces before the
	// next one (formSpace)
	putDepth int
}

// textPlace is a place in the lines of a document: a line and a character
// of it, counted in runes.
type textPlace struct {
	line, offset int
}

// pendingID is an element with a wanted id whose line is not there yet, and
// the character of that line it begins at.
type pendingID struct {
	id     string
	offset int
}

// heading is a heading of a document as the table of contents uses it: the
// first line of its text, its level, and its text, the lines of a heading of
// several lines joined with a space.
type heading struct {
	line, level int
	title       string
}

// document is what convertDocument finds in an HTML document. pictures are
// those after its last line, or all of a document without lines, BeforeLine:
// they stand before the next line of the book. forms is the form of each
// line, beside lines, where the form was asked for.
type document struct {
	lines    []fb2text.Line
	ids      map[string]textPlace
	headings []heading
	pictures []fb2text.Picture
	forms    []fb2text.LineLook
}

// convertHTML returns the text of an HTML document as lines for
// fb2text.FormatBook, without the start of a section at the beginning. It
// reads to the end whatever the document looks like: the tokenizer knows no
// error but the end of its input, which is in memory here.
func convertHTML(data []byte) []fb2text.Line {
	return convertDocument(data, false, &boxFinder{}).lines
}

// convertDocument is convertHTML, and finds as well what the headings are
// and, with findIDs, where in the lines the elements with an id are. An
// element with an id is at the first character of its text, or, if it has
// none, at the beginning of the next line with text; one without text
// after the last character of a line is at that last character. An id is
// found once, at its first element.
//
// The lines of a block that boxes takes for a box are marked so
// (fb2text.Line.Box); with boxes nil no line is. The marks change nothing
// else: the lines and their text are the same either way.
func convertDocument(data []byte, findIDs bool, boxes *boxFinder) document {
	return convertDocumentForm(data, findIDs, boxes, nil)
}

// convertDocumentForm is convertDocument, and with form gives the lines
// their looks in the normal form (form.go). The lines and their text are
// the same either way.
func convertDocumentForm(data []byte, findIDs bool, boxes *boxFinder, form *formBook) document {
	c := &converter{open: map[string]int{}, findIDs: findIDs, boxes: boxes, form: form}

	z := html.NewTokenizer(bytes.NewReader(data))
	z.AllowCDATA(true)
	for {
		switch z.Next() {
		case html.ErrorToken:
			c.flush()
			if c.box > 0 {
				// a box that is not closed ends with the document
				c.box = 0
				c.endBox()
			}
			c.trimEmpty()
			if c.form != nil {
				c.formFinish()
			}
			return document{lines: c.lines, ids: c.ids, headings: c.headings, pictures: c.waiting, forms: c.forms}

		case html.TextToken:
			if c.skip == 0 {
				c.text(string(z.Text()))
			} else if c.styleText != nil && c.styleText.Len() <= maxStyleSize {
				c.styleText.Write(z.Text())
			}

		case html.StartTagToken:
			name, attrs := tagOf(z, c.form != nil)
			c.start(name, attrs, false)

		case html.SelfClosingTagToken:
			name, attrs := tagOf(z, c.form != nil)
			// <title/> and <script/> are complete in XHTML; the tokenizer
			// would take all that follows for their content.
			z.NextIsNotRawText()
			c.start(name, attrs, true)

		case html.EndTagToken:
			raw, _ := z.TagName()
			c.end(localName(raw))
		}
	}
}

// localName returns a tag name without its namespace prefix.
func localName(raw []byte) string {
	name := string(raw)
	if i := strings.LastIndexByte(name, ':'); i >= 0 {
		name = name[i+1:]
	}
	return name
}

// tagOf returns the name of the tag the tokenizer is at, without a namespace
// prefix, and the attributes that matter: the id, and the name of an old
// <a name>; of a <link> its rel and href, of an <a> its href; of an <img>
// its src, alt and title, and of an SVG <image> its href (or xlink:href) as
// src. With asWritten, for the form, the class and the style attribute are kept
// as written too, as "form-class" and "form-style": CSS reads a class in
// its letter case, and a face named in a style attribute keeps its case.
func tagOf(z *html.Tokenizer, asWritten bool) (string, map[string]string) {
	raw, hasAttr := z.TagName()
	name := localName(raw)

	var attrs map[string]string
	set := func(k, v string) {
		if attrs == nil {
			attrs = map[string]string{}
		}
		attrs[k] = v
	}
	for hasAttr {
		var key, val []byte
		key, val, hasAttr = z.TagAttr()
		switch k := string(key); k {
		case "class", "epub:type", "hidden", "style", "start", "role":
			set(k, strings.ToLower(string(val)))
			if asWritten && (k == "class" || k == "style") {
				set("form-"+k, string(val))
			}
		case "id", "name":
			// an id is matched as it is written
			set(k, string(val))
		case "rel":
			if name == "link" {
				set(k, string(val))
			}
		case "media":
			if name == "link" || name == "style" {
				set(k, strings.ToLower(string(val)))
			}
		case "href", "xlink:href":
			if name == "image" {
				set("src", string(val))
			} else if k == "href" && (name == "link" || name == "a") {
				set(k, string(val))
			}
		case "src", "alt", "title":
			if name == "img" {
				set(k, string(val))
			}
		}
	}
	return name, attrs
}

// isHidden tells whether an element with these attributes is not shown.
func isHidden(name string, attrs map[string]string) bool {
	if attrs == nil {
		return false
	}
	if _, ok := attrs["hidden"]; ok {
		return true
	}
	if style := attrs["style"]; style != "" &&
		strings.Contains(strings.Join(strings.Fields(style), ""), "display:none") {
		return true
	}
	kind := attrs["epub:type"]
	if strings.Contains(kind, "pagebreak") {
		return true
	}
	return name == "nav" && (strings.Contains(kind, "page-list") || strings.Contains(kind, "landmarks"))
}

func (c *converter) push(name string, flags uint16) {
	e := element{name: name, flags: flags}
	if n := len(c.stack); n > 0 {
		outer := c.stack[n-1]
		e.block, e.list, e.item = outer.block, outer.list, outer.item
	}
	if block, ok := blockKinds[name]; ok {
		e.block = block
	}
	switch {
	case flags&fList != 0 && e.list == 0:
		c.listCount++
		e.list = c.listCount
	case name == "li" && c.skip == 0:
		c.itemCount++
		e.item = c.itemCount
	}
	c.stack = append(c.stack, e)
	c.open[name]++
}

// pop closes the innermost open element.
func (c *converter) pop() {
	e := c.stack[len(c.stack)-1]
	c.stack = c.stack[:len(c.stack)-1]
	c.open[e.name]--
	c.putDepth = min(c.putDepth, len(c.stack))

	if e.name == "style" && c.styleText != nil {
		c.formStyleElement()
	}
	if e.flags&fSkip != 0 {
		c.skip--
	}
	if c.skip > 0 {
		return
	}

	if e.flags&fQuote != 0 {
		// the mark belongs to the word before it
		spaces, nbsp := c.spaces, c.nbsp
		c.spaces, c.nbsp = 0, 0
		c.put('"')
		c.spaces, c.nbsp = spaces, nbsp
	}
	if blockTags[e.name] {
		c.flush()
	}
	if e.formOwn && e.form.block {
		c.formClose(e.form, len(c.stack), e.formFirst)
	}
	if e.flags&fBox != 0 {
		c.box--
		if c.box == 0 {
			c.endBox()
		}
	}
	if e.flags&fEm != 0 {
		c.em--
		if c.em == 0 && c.emOpen {
			// before the white space that may follow
			c.endEmphasis()
		}
	}
	if e.flags&fNote != 0 {
		c.note = ""
	}
	if e.flags&fLink != 0 {
		l := c.openLinks[len(c.openLinks)-1]
		c.openLinks = c.openLinks[:len(c.openLinks)-1]
		switch {
		case l.at >= 0:
			c.links[l.at].End = c.cur.Len()
		case c.hasText:
			// no text of its own: it stands where it is in the line
			c.links = append(c.links, fb2text.Link{Span: fb2text.Span{Start: c.cur.Len(), End: c.cur.Len()}, Href: l.href, Note: l.note})
		}
	}
	if e.flags&fMark != 0 {
		m := c.openMarks[len(c.openMarks)-1]
		c.openMarks = c.openMarks[:len(c.openMarks)-1]
		if m.at >= 0 {
			c.marks[m.at].End = c.cur.Len()
		}
	}
	if e.flags&fTitle != 0 {
		c.title--
	}
	if e.flags&fEpi != 0 {
		c.epi--
	}
	if e.flags&fEpiAuth != 0 {
		c.epiAuth--
	}
	if e.flags&fPre != 0 {
		c.pre--
		c.preStart = false
	}
	if e.flags&fList != 0 {
		c.lists = c.lists[:len(c.lists)-1]
		c.marker = ""
	}
	if e.name == "li" {
		c.marker = ""
	}
}

// closeTo closes the open elements down to the innermost one with the given
// name, which must be open.
func (c *converter) closeTo(name string) {
	for {
		top := c.stack[len(c.stack)-1].name
		c.pop()
		if top == name {
			return
		}
	}
}

func (c *converter) start(name string, attrs map[string]string, selfClosing bool) {
	// a head that was not closed must not swallow the text
	if name == "body" && c.open["head"] > 0 {
		c.closeTo("head")
	}
	// in the head, which is skipped; an alternate stylesheet is not in force
	// until the reader of a browser picks it
	if name == "link" && c.boxes != nil && c.boxes.styles != nil && hasWord(attrs["rel"], "stylesheet") && !hasWord(attrs["rel"], "alternate") {
		if sheet := c.boxes.styles(attrs["href"]); sheet != nil {
			// a stylesheet linked again counts once, at its last link,
			// which is where the cascade has its rules end up
			c.sheets = slices.DeleteFunc(c.sheets, func(s *styleSheet) bool { return s == sheet })
			c.sheets = append(c.sheets, sheet)
		}
	}
	if c.form != nil {
		switch {
		case name == "link":
			c.formLink(attrs)
		case name == "style" && !selfClosing && c.styleText == nil && mediaOK(attrs["media"]):
			c.styleText = &strings.Builder{}
		}
	}

	if c.skip > 0 {
		// a picture in an <svg>, as a cover page often is, though the
		// rest of the drawing is skipped
		if name == "image" && c.skippedBy == "svg" {
			c.picture(attrs)
		}
		// The elements inside skipped content are counted, to find the end
		// tag that belongs to the skipped element.
		if !selfClosing && !voidTags[name] {
			c.push(name, 0)
		}
		return
	}

	if blockTags[name] {
		// <p>one<p>two: a block ends the paragraph that was not closed
		if c.open["p"] > 0 {
			c.closeTo("p")
		}
		c.flush()
	}
	if c.findIDs {
		c.findID(name, attrs)
	}

	switch name {
	case "br":
		c.lineBreak()
		return
	case "hr":
		c.flush()
		c.emit(fb2text.Line{Kind: fb2text.EmptyLine})
		return
	case "tr":
		c.cellSep, c.rowText = false, false
	case "td", "th":
		if c.hasText || c.rowText {
			c.cellSep = true
		}
	case "img":
		if !isHidden(name, attrs) {
			c.picture(attrs)
		}
	}
	if selfClosing || voidTags[name] {
		return
	}

	var flags uint16
	switch {
	case skipTags[name] || isHidden(name, attrs):
		flags = fSkip
		c.skip++
		c.skippedBy = name
		c.push(name, flags)
		return
	case markTags[name] != 0:
		// A mark open over a line break is noted again in every line, so
		// marks nested without bound would cost depth times lines. Past
		// maxOpen a mark is handed on only if no mark of its kind is open,
		// so every kind on the text reaches the caller and no more than
		// maxOpen plus the kinds are ever open (see the package
		// documentation).
		if len(c.openMarks) < maxOpen || !c.markOpen(markTags[name]) {
			flags |= fMark
			c.openMarks = append(c.openMarks, openMark{kind: markTags[name], at: -1})
		}
		if name == "em" || name == "i" || name == "strong" || name == "b" {
			flags |= fEm
			c.em++
		}
	case len(name) == 2 && name[0] == 'h' && name[1] >= '1' && name[1] <= '6':
		flags |= fTitle
		if c.title == 0 {
			c.level = int(name[1] - '0')
		}
		c.title++
	case name == "pre":
		flags |= fPre
		c.pre++
		c.preStart = true
	case name == "ul" || name == "ol":
		flags |= fList
		l := list{ordered: name == "ol", next: 1}
		if n, err := strconv.Atoi(strings.TrimSpace(attrs["start"])); err == nil {
			l.next = n
		}
		c.lists = append(c.lists, l)
	case name == "li":
		c.marker = "- "
		if n := len(c.lists); n > 0 && c.lists[n-1].ordered {
			c.marker = strconv.Itoa(c.lists[n-1].next) + ". "
			c.lists[n-1].next++
		}
	case name == "q":
		flags |= fQuote
		c.put('"')
	}

	if c.note == "" && attrs["id"] != "" && isNote(attrs) {
		flags |= fNote
		c.note = attrs["id"]
	}
	// the same bound as for marks, for the same reason
	if href, ok := attrs["href"]; ok && name == "a" && len(c.openLinks) < maxOpen {
		flags |= fLink
		note := hasWord(attrs["epub:type"], "noteref") || hasWord(attrs["role"], "doc-noteref")
		c.openLinks = append(c.openLinks, openLink{href: href, note: note, at: -1})
	}

	marks := attrs["class"] + " " + attrs["epub:type"]
	// not in a table of contents, where a link to the epigraph is marked so
	if isEpigraph(marks) && c.open["nav"] == 0 && name != "nav" {
		flags |= fEpi
		c.epi++
	}
	if c.epi > 0 && (name == "footer" || name == "cite" || strings.Contains(marks, "attribution") ||
		strings.Contains(marks, "author") || strings.Contains(marks, "source")) {
		flags |= fEpiAuth
		c.epiAuth++
	}
	if c.boxes != nil && c.boxes.isBox(name, attrs, c.sheets) {
		flags |= fBox
		c.box++
		if c.box == 1 {
			c.boxPending = true
		}
	}

	c.push(name, flags)
	if c.form != nil {
		c.formOpen(name, attrs)
	}
}

// picture notes a picture where the text is now: in the line after its
// text, or, before any, on the next line emitted. It stands in the
// innermost open link.
func (c *converter) picture(attrs map[string]string) {
	p := fb2text.Picture{Ref: attrs["src"], Alt: attrs["alt"], Title: attrs["title"]}
	if n := len(c.openLinks); n > 0 {
		p.Href, p.Note = c.openLinks[n-1].href, c.openLinks[n-1].note
	}
	if !c.hasText {
		p.Place = fb2text.BeforeLine
		c.waiting = append(c.waiting, p)
		return
	}
	p.Place, p.At = fb2text.InLine, c.nextOffset()
	c.pictures = append(c.pictures, p)
}

// hasWord tells whether one of the words of s, separated by spaces, is word
// in any letter case.
func hasWord(s, word string) bool {
	for _, w := range strings.Fields(s) {
		if strings.EqualFold(w, word) {
			return true
		}
	}
	return false
}

// endBox ends the outer box, whose lines are those at the end of the result
// with fb2text.InBox: the last of them gets fb2text.BoxEnd. Empty lines at
// the end of a box are taken out of it, so that a box ends with its text. A
// box without a line leaves nothing.
func (c *converter) endBox() {
	if c.boxPending {
		c.boxPending = false
		return
	}
	for n := len(c.lines); n > 0 && c.lines[n-1].Box&fb2text.InBox != 0; n-- {
		if c.lines[n-1].Kind != fb2text.EmptyLine {
			c.lines[n-1].Box |= fb2text.BoxEnd
			return
		}
		c.lines[n-1].Box = 0
	}
}

// boxOf returns the box marks a line that is added to the result now gets,
// and notes that the box has a line if it is its first. An empty line or the
// start of a section before the first text of a box stays out of it.
func (c *converter) boxOf(kind fb2text.LineKind) fb2text.Box {
	switch {
	case c.box == 0:
		return 0
	case c.boxPending && (kind == fb2text.EmptyLine || kind == fb2text.SectionStart):
		return 0
	case c.boxPending:
		c.boxPending = false
		return fb2text.InBox | fb2text.BoxStart
	}
	return fb2text.InBox
}

// isEpigraph tells whether one of the classes or types of an element, in
// lower case, names it an epigraph: "epigraph", or a name that begins or ends
// with the word, as "epigraph-text" and "chapter-epigraph" do. A name with
// the word in its middle is about something else: "toc-epigraph-entry".
func isEpigraph(marks string) bool {
	for _, mark := range strings.Fields(marks) {
		if strings.HasPrefix(mark, "epigraph") || strings.HasSuffix(mark, "epigraph") {
			return true
		}
	}
	return false
}

func (c *converter) end(name string) {
	if c.open[name] > 0 {
		c.closeTo(name)
		return
	}
	if c.skip > 0 {
		return
	}

	// An end tag without a start tag.
	switch {
	case name == "br":
		c.lineBreak() // as browsers do
	case blockTags[name]:
		c.flush()
	}
}

func isSpace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f'
}

// text adds the text between two tags to the line.
func (c *converter) text(s string) {
	for _, r := range s {
		if c.pre > 0 {
			first := c.preStart
			c.preStart = false
			switch r {
			case '\n':
				if !first {
					c.lineBreak()
				}
				continue
			case '\t':
				c.spaces += 4
				continue
			case ' ':
				c.spaces++
				continue
			}
		}

		switch {
		case isSpace(r):
			if c.hasText {
				c.spaces = 1
			}
		case r == noBreakSpace:
			if c.hasText || c.pre > 0 {
				c.nbsp++
			} else {
				c.blank = true
			}
		case fb2text.Invisible(r):
		default:
			c.put(r)
		}
	}
}

// put adds a visible character to the line, after everything that was
// waiting for one.
func (c *converter) put(r rune) {
	inRow := c.open["tr"] > 0
	if !c.hasText {
		c.hasText = true
		if c.cellSep && inRow {
			c.cur.WriteString("| ")
		}
		c.cellSep = false
		switch {
		case c.title > 0:
			c.kind = fb2text.Title
		case c.epiAuth > 0:
			c.kind = fb2text.EpigraphAuthor
		case c.epi > 0:
			c.kind = fb2text.Epigraph
		default:
			c.kind = fb2text.Paragraph
		}
		c.cur.WriteString(c.marker)
		c.marker = ""
		c.block = c.blockOf()
		if n := len(c.stack); n > 0 {
			c.list, c.item = c.stack[n-1].list, c.stack[n-1].item
		}
		if c.form != nil {
			c.formLineBegin()
		}
	}

	formSpaces := c.form != nil && !c.cellSep && (c.spaces > 0 || c.nbsp > 0)
	if formSpaces {
		c.formSpace()
	}
	switch {
	case c.cellSep:
		c.cur.WriteString(" | ")
	case c.spaces > 0:
		for ; c.spaces > 0; c.spaces-- {
			c.cur.WriteByte(' ')
		}
	default:
		for ; c.nbsp > 0; c.nbsp-- {
			c.cur.WriteRune(noBreakSpace)
		}
	}
	c.cellSep, c.spaces, c.nbsp = false, 0, 0
	if formSpaces {
		c.stretchEnd = c.cur.Len()
	}
	c.rowText = c.rowText || inRow
	if c.em > 0 && !c.emOpen {
		c.emOpen, c.emStart = true, c.cur.Len()
	}
	for i := range c.openLinks {
		if l := &c.openLinks[i]; l.at < 0 {
			l.at = len(c.links)
			c.links = append(c.links, fb2text.Link{Span: fb2text.Span{Start: c.cur.Len()}, Href: l.href, Note: l.note})
		}
	}
	for i := range c.openMarks {
		if c.openMarks[i].at < 0 {
			c.openMarks[i].at = len(c.marks)
			c.marks = append(c.marks, fb2text.Mark{Span: fb2text.Span{Start: c.cur.Len()}, Kind: c.openMarks[i].kind})
		}
	}

	if c.form != nil {
		c.formChar()
	}
	c.cur.WriteRune(r)
	c.stretchEnd = c.cur.Len()
	c.putDepth = len(c.stack)
}

// blockKinds are the elements that make a kind of block, and the kind.
var blockKinds = map[string]fb2text.Block{
	"blockquote": fb2text.QuoteBlock, "li": fb2text.ListBlock,
	"pre": fb2text.PreBlock, "tr": fb2text.TableBlock, "td": fb2text.TableBlock,
	"th": fb2text.TableBlock, "figcaption": fb2text.CaptionBlock,
	"caption": fb2text.CaptionBlock,
}

// blockOf returns the kind of block the text is in now: that of the
// innermost open element that makes one. Each element knows it from the
// moment it opens (push): searching the open elements for each line cost
// their depth times the lines (#195).
func (c *converter) blockOf() fb2text.Block {
	if n := len(c.stack); n > 0 {
		return c.stack[n-1].block
	}
	return fb2text.PlainBlock
}

// endEmphasis ends the emphasised part of the line at the text there is.
func (c *converter) endEmphasis() {
	c.emphasis = append(c.emphasis, fb2text.Span{Start: c.emStart, End: c.cur.Len()})
	c.emOpen = false
}

// flush ends the line that is being collected. Without text there is no
// line, unless non-breaking spaces asked for an empty one.
func (c *converter) flush() {
	switch {
	case c.hasText:
		if c.emOpen {
			c.endEmphasis()
		}
		// a mark that goes on past the line goes on in the next one
		for i := range c.openMarks {
			if at := c.openMarks[i].at; at >= 0 {
				c.marks[at].End = c.cur.Len()
				c.openMarks[i].at = -1
			}
		}
		for i := range c.openLinks {
			if at := c.openLinks[i].at; at >= 0 {
				c.links[at].End = c.cur.Len()
				c.openLinks[i].at = -1
			}
		}
		// white space after the last word is not written
		if len(c.pictures) > 0 {
			n := utf8.RuneCountInString(c.cur.String())
			for i := range c.pictures {
				c.pictures[i].At = min(c.pictures[i].At, n)
			}
		}
		c.lineStretches = c.takeStretches()
		c.emit(fb2text.Line{Kind: c.kind, Text: c.cur.String(), Emphasis: c.emphasis, Marks: c.marks, Links: c.links,
			Block: c.block, List: c.list, Item: c.item, Break: c.endBreak, Pictures: c.pictures})
	case c.blank:
		c.emit(fb2text.Line{Kind: fb2text.EmptyLine})
	}

	c.cur.Reset()
	c.counted, c.runes = 0, 0
	c.emphasis, c.marks, c.links, c.pictures = nil, nil, nil, nil
	c.block, c.list, c.item, c.endBreak = fb2text.PlainBlock, 0, 0, false
	// a separator owed stays for the line the cell's text goes on in
	c.hasText, c.emOpen, c.blank = false, false, false
	c.spaces, c.nbsp = 0, 0
}

// lineBreak ends the line; without a line to end it is an empty line.
func (c *converter) lineBreak() {
	if c.hasText {
		c.endBreak = true
		c.flush()
		return
	}
	c.flush()
	c.emit(fb2text.Line{Kind: fb2text.EmptyLine})
}

// emit adds a line to the result.
func (c *converter) emit(line fb2text.Line) {
	// what the line follows; a section if it is the first
	last := fb2text.SectionStart
	if n := len(c.lines); n > 0 {
		last = c.lines[n-1].Kind
	}

	switch line.Kind {
	case fb2text.EmptyLine:
		// no empty line at the beginning, after another one, or where the
		// formatter puts one anyway
		if last == fb2text.EmptyLine || last == fb2text.SectionStart {
			return
		}
	case fb2text.Title:
		// a heading in the middle of a document starts a section
		if last != fb2text.SectionStart && last != fb2text.Title {
			c.trimEmpty()
			c.lines = append(c.lines, fb2text.Line{Kind: fb2text.SectionStart, Box: c.boxOf(fb2text.SectionStart),
				Pictures: c.takeWaiting(nil)})
			if c.form != nil {
				c.lineForm = append(c.lineForm, formLine{})
			}
		}
		// The lines of a heading follow each other; a heading of another
		// level right after it is a heading of its own.
		if n := len(c.headings); last == fb2text.Title && n > 0 && c.headings[n-1].level == c.level {
			c.headings[n-1].title += " " + line.Text
		} else {
			c.headings = append(c.headings, heading{line: len(c.lines), level: c.level, title: line.Text})
		}
	}
	if line.Kind != fb2text.EmptyLine && len(c.pending) > 0 {
		if c.ids == nil {
			c.ids = map[string]textPlace{}
		}
		last := max(utf8.RuneCountInString(line.Text)-1, 0)
		for _, p := range c.pending {
			if _, found := c.ids[p.id]; !found {
				c.ids[p.id] = textPlace{line: len(c.lines), offset: min(p.offset, last)}
			}
		}
		c.pending = c.pending[:0]
	}
	line.Box = c.boxOf(line.Kind)
	line.Note = c.note
	line.Pictures = c.takeWaiting(line.Pictures)
	if c.form != nil {
		l := formLine{}
		if line.Text != "" {
			l = formLine{style: c.form.look(c.curLine), origins: c.curLineOrigins, stretches: c.lineStretches, text: true}
		}
		c.lineStretches = nil
		c.lineForm = append(c.lineForm, l)
	}
	c.lines = append(c.lines, line)
}

// takeWaiting returns the waiting pictures followed by pictures, and
// forgets them.
func (c *converter) takeWaiting(pictures []fb2text.Picture) []fb2text.Picture {
	if len(c.waiting) == 0 {
		return pictures
	}
	out := append(c.waiting, pictures...)
	c.waiting = nil
	return out
}

// findID notes an element whose id is wanted, if it is the first with
// that id (see convertDocument). An old <a name> is an id as well.
func (c *converter) findID(name string, attrs map[string]string) {
	id := attrs["id"]
	if id == "" && name == "a" {
		id = attrs["name"]
	}
	if id == "" {
		return
	}
	// An id twice among the pending ones is placed once, the first, by
	// emit: a search of them here would cost the square of the ids that
	// wait for one line.
	if _, found := c.ids[id]; found {
		return
	}

	c.pending = append(c.pending, pendingID{id: id, offset: c.nextOffset()})
}

// nextOffset returns the character of the line put writes next, after what
// waits for it, counted in runes. It counts on from where it counted to
// last, as the line only grows until flush: counting it all for each id or
// picture of a long paragraph cost their square (#195).
func (c *converter) nextOffset() int {
	if !c.hasText {
		if c.cellSep && c.open["tr"] > 0 {
			return len("| ")
		}
		return 0
	}
	c.runes += utf8.RuneCountInString(c.cur.String()[c.counted:])
	c.counted = c.cur.Len()
	offset := c.runes
	switch {
	case c.cellSep:
		offset += len(" | ")
	case c.spaces > 0:
		offset += c.spaces
	default:
		offset += c.nbsp
	}
	return offset
}

// trimEmpty removes empty lines from the end of the result. Their pictures
// wait for the next line again, before those waiting already.
func (c *converter) trimEmpty() {
	n := len(c.lines)
	for n > 0 && c.lines[n-1].Kind == fb2text.EmptyLine {
		n--
	}
	var back []fb2text.Picture
	for _, l := range c.lines[n:] {
		back = append(back, l.Pictures...)
	}
	if back != nil {
		c.waiting = append(back, c.waiting...)
	}
	c.lines = c.lines[:n]
	if c.form != nil {
		c.lineForm = c.lineForm[:n]
	}
}

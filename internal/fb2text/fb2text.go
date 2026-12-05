package fb2text

import (
	"archive/zip"
	"bytes"
	"cmp"
	"compress/gzip"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html/charset"
)

// MinWidth is the narrowest text width FormatBook accepts.
const MinWidth = 20

// ErrTooNarrow is returned by FormatBook for a width below MinWidth.
var ErrTooNarrow = fmt.Errorf("the text width is less than %d characters", MinWidth)

// ErrNoBookInArchive is returned by ParseBook for a zip archive that holds no
// file with the extension .fb2.
var ErrNoBookInArchive = errors.New("the archive holds no .fb2 file")

// DamagedError is returned by ParseBook when the XML of a book cannot be read
// to the end. The description and the lines read before the damage are
// returned together with it, so a caller may decide to show them.
type DamagedError struct {
	// Err is the error of the XML decoder.
	Err error
}

func (e *DamagedError) Error() string {
	return "the book is damaged: " + e.Err.Error()
}

func (e *DamagedError) Unwrap() error {
	return e.Err
}

// BookInfo is a short description of an FB2 book. Only a few tags are read,
// and only from <title-info>, which describes the book itself: the title, the
// first and last name of the author, the sequence, the genre and the language
// of the text (not the original language of the book).
//
// A book can have several authors, genres and sequences. The first of each
// is taken: the first author that has a first or a last name, and the first
// genre and the first sequence that have a name at all.
type BookInfo struct {
	FirstName string
	LastName  string
	Title     string
	Sequence  string
	// SequenceNumber is the number of the book in Sequence, as the book
	// gives it: "2", or "1.5" in some books. It is empty if the book gives
	// none, and always if Sequence is empty.
	SequenceNumber string
	Language       string
	Genre          string
}

// The largest book that is read, unpacked. An FB2 file holds its pictures,
// so it is as large as the largest EPUB book. A variable for the tests.
var maxBookSize int64 = 256 << 20

// ErrTooLarge is the cause, inside a *DamagedError, of a book that is larger
// than the parsers read (maxBookSize here, and the limits of the EPUB
// reader, which returns it too): the text up to the limit is returned.
var ErrTooLarge = errors.New("it is too large")

// limitedReader reads from r until more than left bytes would have been
// read, and then returns ErrTooLarge in place of the bytes past the limit.
type limitedReader struct {
	r    io.Reader
	left int64
}

func (l *limitedReader) Read(p []byte) (int, error) {
	// One byte past the limit is asked for, to tell a book of exactly the
	// limit from a larger one.
	if int64(len(p)) > l.left+1 {
		p = p[:l.left+1]
	}
	n, err := l.r.Read(p)
	if int64(n) > l.left {
		return int(l.left), ErrTooLarge
	}
	l.left -= int64(n)
	return n, err
}

// The first bytes of the archive formats a book can be packed in.
var (
	zipMagic  = []byte("PK\x03\x04")
	gzipMagic = []byte{0x1f, 0x8b, 0x08}
)

// openBook opens a book file for reading its XML, unpacking a zip archive
// (the first .fb2 file in it) or a gzip file. The returned function closes
// everything that was opened.
func openBook(fileName string) (io.Reader, func(), error) {
	file, err := os.Open(fileName)
	if err != nil {
		return nil, nil, err
	}

	head := make([]byte, len(zipMagic))
	n, _ := io.ReadFull(file, head)
	head = head[:n]
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		file.Close()
		return nil, nil, err
	}

	switch {
	case bytes.HasPrefix(head, zipMagic):
		file.Close()

		archive, err := zip.OpenReader(fileName)
		if err != nil {
			return nil, nil, err
		}
		for _, f := range archive.File {
			if strings.EqualFold(extension(f.Name), ".fb2") {
				packed, err := f.Open()
				if err != nil {
					archive.Close()
					return nil, nil, &entryError{err}
				}
				return zipEntry{packed}, func() { packed.Close(); archive.Close() }, nil
			}
		}
		archive.Close()
		return nil, nil, ErrNoBookInArchive

	case bytes.HasPrefix(head, gzipMagic):
		unpacked, err := gzip.NewReader(file)
		if err != nil {
			file.Close()
			return nil, nil, err
		}
		return unpacked, func() { unpacked.Close(); file.Close() }, nil
	}

	return file, func() { file.Close() }, nil
}

// zipEntry is the reader openBook returns for the .fb2 file of a zip
// archive, so that IsFB2 knows the archive named a book.
type zipEntry struct {
	io.Reader
}

// entryError is the reason openBook could not unpack the .fb2 file a zip
// archive holds, packed in a way it does not know, so that IsFB2 knows the
// archive named a book all the same. The message is that of the reason.
type entryError struct {
	err error
}

func (e *entryError) Error() string {
	return e.err.Error()
}

func (e *entryError) Unwrap() error {
	return e.err
}

// IsFB2 tells whether the content of a file says it is an FB2 book, as
// ParseBook reads it: its XML, plain or gzipped, begins with a
// <FictionBook> element, or it is a zip archive that holds a .fb2 file,
// even one that cannot be unpacked. Nothing after that is read, so a book
// damaged anywhere past its first tag is one.
func IsFB2(fileName string) bool {
	reader, closeBook, err := openBook(fileName)
	if err != nil {
		var entry *entryError
		return errors.As(err, &entry)
	}
	defer closeBook()

	if _, packed := reader.(zipEntry); packed {
		return true
	}

	decoder := xml.NewDecoder(reader)
	decoder.CharsetReader = charset.NewReaderLabel
	decoder.Entity = xml.HTMLEntity
	for {
		t, err := decoder.Token()
		if err != nil {
			return false
		}
		if se, ok := t.(xml.StartElement); ok {
			return se.Name.Local == "FictionBook"
		}
	}
}

// extension returns the last four bytes of a file name, where ".fb2" is.
func extension(name string) string {
	if len(name) < 4 {
		return ""
	}
	return name[len(name)-4:]
}

// Justify expands a string to maxWidth terminal cells by adding spaces
// between its words. Words are separated by spaces. A string that takes
// maxWidth cells or more, or has no spaces, is returned as it is. Extra
// spaces that cannot be spread evenly go to the gaps at the end.
//
//	Justify("a b c", 7)   == "a  b  c"
//	Justify("a b c d", 8) == "a b c  d"
//	Justify("abcde", 10)  == "abcde"
func Justify(s string, maxWidth int) string {
	extra := maxWidth - cellsOf(s, TerminalCells)
	gaps := strings.Count(s, " ")
	if extra <= 0 || gaps == 0 {
		return s
	}

	// Every space is a gap, also one of a run of spaces. Gap g gets the
	// extra spaces between g and g+1 gaps' share, rounded down, so that
	// the ones left over go to the gaps at the end.
	var out strings.Builder
	out.Grow(len(s) + extra)
	gap := 0
	for i := 0; i < len(s); i++ {
		out.WriteByte(s[i])
		if s[i] != ' ' {
			continue
		}
		for n := (gap+1)*extra/gaps - gap*extra/gaps; n > 0; n-- {
			out.WriteByte(' ')
		}
		gap++
	}
	return out.String()
}

func isInBookInfo(path []string) bool {
	if len(path) < 3 {
		return false
	}

	return path[0] == "FictionBook" &&
		path[1] == "description" &&
		path[2] == "title-info"
}

func isInBookContent(path []string) bool {
	if len(path) < 2 {
		return false
	}

	return path[0] == "FictionBook" &&
		path[1] == "body"
}

// isInline reports whether an FB2 tag sits inside a line of text: a link or
// a footnote reference (a), sub, sup, strikethrough, code, style, and image.
// Such a tag does not start or end a paragraph. Its text, if any, is a part
// of the paragraph around it; an image has none and is a Picture.
//
// An image can also stand between paragraphs. It needs nothing special there:
// no line is being collected at that place, so its picture waits for the
// next line.
//
// emphasis and strong are inline as well, but they leave marks in the line
// and are dealt with separately.
func isInline(tag string) bool {
	switch tag {
	case "a", "sub", "sup", "strikethrough", "code", "style", "image":
		return true
	}
	return false
}

// attrOf returns the value of the attribute of an element with the given
// local name, in whatever namespace (l:href and xlink:href are both href);
// empty if it has none.
func attrOf(se xml.StartElement, name string) string {
	for _, a := range se.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// isInside tells whether a tag that opens now stands in a tag called
// sectionName, which is not one of the tags of a run of text: whether that
// is the nearest of the open tags that is not one of those. holders is the
// holder of each open tag, from the root (holderOf); empty at the root.
func isInside(holders []string, sectionName string) bool {
	return len(holders) > 0 && holders[len(holders)-1] == sectionName
}

// holderOf returns the holder of a tag called name that opens inside tags
// whose holders are holders: the tag itself, unless it is one of the tags
// of a run of text (p, emphasis, strong, text-author), whose holder is that
// of the tag it is in; empty for such a tag at the root. It is worked out
// once, as the tag opens, so that isInside does not walk back over the open
// tags at every paragraph, which would cost the depth of the emphasis
// around it.
func holderOf(name string, holders []string) string {
	switch name {
	case "p", "emphasis", "strong", "text-author":
		if len(holders) == 0 {
			return ""
		}
		return holders[len(holders)-1]
	}
	return name
}

// A paragraph that holds nothing but this character is how a book asks for
// an empty line when the tool that made it does not use <empty-line>.
const noBreakSpace = " "

// Invisible tells whether a character is left out of the text of a book:
// a control character (C0 and C1, and DEL), the soft hyphen, the zero-width
// space and the byte order mark. This parser and the EPUB reader leave out
// the same ones, so the same text is laid out alike from both formats. The
// white space among the control characters is turned into spaces before
// this is asked.
func Invisible(r rune) bool {
	return r < ' ' || (r >= 0x7f && r < 0xa0) || r == 0xad || r == 0x200b || r == 0xfeff
}

// squeezeSpaces turns line breaks and tabs into spaces and every run of
// spaces into a single one, and leaves out the characters that are
// Invisible. The four white space characters are all the white space XML
// knows, and all that is white space to the parser.
func squeezeSpaces(s string) string {
	var out strings.Builder
	out.Grow(len(s))

	afterSpace := false
	for _, c := range s {
		if c == '\n' || c == '\r' || c == '\t' {
			c = ' '
		}
		if Invisible(c) {
			continue
		}
		if c == ' ' {
			if afterSpace {
				continue
			}
			afterSpace = true
		} else {
			afterSpace = false
		}
		out.WriteRune(c)
	}

	return out.String()
}

// lineBuilder collects the line that is being read.
type lineBuilder struct {
	kind  LineKind
	block Block
	// text grows by appending: a paragraph of many pieces costs no more
	// than their length (BenchmarkParseLongParagraph)
	text     []byte
	emphasis []Span

	// How many emphasis tags are open, and where in the text the outermost
	// one began.
	emOpen, emStart int

	// marks are the marks of the line in the order they began; an open one
	// is in open, by its index in marks, and has no End yet.
	marks []Mark
	open  []int
	// links and openLinks are the same for the links of the line.
	links     []Link
	openLinks []int

	// runes is the number of characters in the first counted bytes of
	// text (textOffset).
	counted, runes int

	// pictures are the pictures after text of the line, InLine; pending
	// those that wait for the next line added, BeforeLine, which a new
	// line keeps (reset).
	pictures, pending []Picture
}

// picture notes a picture of the book where the text is now: in the line
// after its text, or, before any, on the next line added. It stands in
// the innermost open link.
func (b *lineBuilder) picture(p Picture) {
	if n := len(b.openLinks); n > 0 {
		l := b.links[b.openLinks[n-1]]
		p.Href, p.Note = l.Href, l.Note
	}
	if len(b.text) == 0 {
		p.Place = BeforeLine
		b.pending = append(b.pending, p)
		return
	}
	p.Place, p.At = InLine, b.textOffset()
	b.pictures = append(b.pictures, p)
}

// picturesOf returns the pictures of l, the line being added: those
// pending before it, then those in its text, and forgets them. In a line
// without text (an EmptyLine of non-breaking spaces) they stand before it.
func (b *lineBuilder) picturesOf(l Line) []Picture {
	out := b.pending
	if len(b.pictures) == 0 {
		b.pending = nil
		return out
	}
	n := utf8.RuneCountInString(l.Text)
	for _, p := range b.pictures {
		if n == 0 {
			p.Place, p.At = BeforeLine, 0
		}
		// the space after the last word is not in the text
		p.At = min(p.At, n)
		out = append(out, p)
	}
	b.pending, b.pictures = nil, nil
	return out
}

// linkOn begins a link where the text is now.
func (b *lineBuilder) linkOn(href string, note bool) {
	b.openLinks = append(b.openLinks, len(b.links))
	b.links = append(b.links, Link{Span: Span{Start: len(b.text)}, Href: href, Note: note})
}

// linkOff ends the innermost open link where the text is now. A link
// without text is kept where it stands.
func (b *lineBuilder) linkOff() {
	if len(b.openLinks) == 0 {
		return
	}
	l := &b.links[b.openLinks[len(b.openLinks)-1]]
	b.openLinks = b.openLinks[:len(b.openLinks)-1]
	l.Span = b.trimmed(l.Start, len(b.text))
}

// markOf returns the kind of mark an FB2 tag puts on its text.
func markOf(tag string) (MarkKind, bool) {
	switch tag {
	case "emphasis":
		return Emphasised, true
	case "strong":
		return Strong, true
	case "strikethrough":
		return Struck, true
	case "code":
		return Code, true
	case "sub":
		return Subscript, true
	case "sup":
		return Superscript, true
	case "style":
		return Styled, true
	}
	return 0, false
}

// markOn begins a mark of the given kind where the text is now.
func (b *lineBuilder) markOn(kind MarkKind, name string) {
	b.open = append(b.open, len(b.marks))
	b.marks = append(b.marks, Mark{Span: Span{Start: len(b.text)}, Kind: kind, Name: name})
}

// markOff ends the innermost open mark where the text is now, without the
// spaces at its ends, as endSpan does for emphasis.
func (b *lineBuilder) markOff() {
	if len(b.open) == 0 {
		return
	}
	m := &b.marks[b.open[len(b.open)-1]]
	b.open = b.open[:len(b.open)-1]
	m.Span = b.trimmed(m.Start, len(b.text))
}

// trimmed returns the part of the text from start to end without the
// spaces at its ends; it is empty if there is nothing else.
func (b *lineBuilder) trimmed(start, end int) Span {
	for start < end && b.text[start] == ' ' {
		start++
	}
	for end > start && b.text[end-1] == ' ' {
		end--
	}
	return Span{Start: start, End: end}
}

// reset starts a new line of the given kind. The pictures of a line that
// was not added wait for the next one.
func (b *lineBuilder) reset(kind LineKind) {
	pending := b.pending
	for _, p := range b.pictures {
		p.Place, p.At = BeforeLine, 0
		pending = append(pending, p)
	}
	*b = lineBuilder{kind: kind, pending: pending}
}

// add adds a piece of text, in which the spaces are squeezed already.
func (b *lineBuilder) add(s string) {
	// A line does not begin with a space. And one space is enough where two
	// pieces of text meet, whatever tags stand between them: an image, the
	// beginning or the end of emphasis.
	if len(b.text) == 0 || b.text[len(b.text)-1] == ' ' {
		s = strings.TrimPrefix(s, " ")
	}
	b.text = append(b.text, s...)
}

// space adds the white space that is all there is between two tags: one
// space after the text of the line, unless one is there. At the beginning
// of a line it is nothing, and at its end it is taken back, as any space
// is, see content.
func (b *lineBuilder) space() {
	if len(b.text) == 0 || b.text[len(b.text)-1] == ' ' {
		return
	}
	b.text = append(b.text, ' ')
}

// content returns the text of the line as it is now: without the space at
// its end, which is a part of the line only if more text follows. There is
// one at most, and none at the beginning, see add.
func (b *lineBuilder) content() string {
	return string(bytes.TrimSuffix(b.text, []byte(" ")))
}

func (b *lineBuilder) emphasisOn() {
	if b.emOpen == 0 {
		b.emStart = len(b.text)
	}
	b.emOpen++
}

func (b *lineBuilder) emphasisOff() {
	if b.emOpen == 0 {
		return
	}
	b.emOpen--
	if b.emOpen == 0 {
		b.endSpan()
	}
}

// endSpan notes the text since the beginning of emphasis as emphasised:
// from its first character that is not a space to its last one. A space
// stands between words, in emphasis or not, and is no part of what is
// emphasised; with nothing but a space there is nothing emphasised.
func (b *lineBuilder) endSpan() {
	start, end := b.emStart, len(b.text)
	for start < end && b.text[start] == ' ' {
		start++
	}
	for end > start && b.text[end-1] == ' ' {
		end--
	}
	if start < end {
		b.emphasis = append(b.emphasis, Span{Start: start, End: end})
	}
}

// line returns the line as it is now. Without text it is no line, and with
// nothing but non-breaking spaces it is an empty one: see ParseBook.
func (b *lineBuilder) line() Line {
	if b.emOpen > 0 {
		b.emOpen = 0
		b.endSpan()
	}
	for len(b.open) > 0 {
		b.markOff()
	}
	for len(b.openLinks) > 0 {
		b.linkOff()
	}

	// The space at the end of the text is not in the line. No emphasised
	// or marked part reaches it: see endSpan.
	text := b.content()
	if text != "" && strings.Trim(text, " "+noBreakSpace) == "" {
		return Line{Kind: EmptyLine}
	}
	// a link without text after the last word stands at the end
	for i := range b.links {
		b.links[i].Start = min(b.links[i].Start, len(text))
		b.links[i].End = min(b.links[i].End, len(text))
	}
	return Line{Kind: b.kind, Text: text, Emphasis: b.emphasis, Marks: b.markedParts(), Links: b.links, Block: b.block}
}

// textOffset returns the character of the line's text the next text will
// begin at, counted in runes.
// It counts on from where it counted to last, as the text only grows until
// the next line: counting it all for each element of a long paragraph cost
// the square of its elements (#195).
func (b *lineBuilder) textOffset() int {
	b.runes += utf8.RuneCount(b.text[b.counted:])
	b.counted = len(b.text)
	return b.runes
}

// idPlaces finds where in the lines the elements with an id are, for the
// links inside the book: an element is at the character of its line its
// text begins at, or, without text, at the beginning of the next line with
// text. One without text after the last character of a line's text is at
// that last character, in the line it ends. An id is found once, at its
// first element.
type idPlaces struct {
	places  map[string]Place
	pending []pendingID
}

// pendingID is an id whose line is not there yet, and the character of
// that line its element begins at.
type pendingID struct {
	id     string
	offset int
}

// note notes an id found where the line being collected is at offset.
func (p *idPlaces) note(id string, offset int) {
	if id == "" {
		return
	}
	// An id twice among the pending ones is placed once, the first, by
	// lineAdded: a search of them here would cost the square of the ids
	// that wait for one line.
	if _, found := p.places[id]; found {
		return
	}
	p.pending = append(p.pending, pendingID{id: id, offset: offset})
}

// lineAdded places the pending ids at a line with text, the index line
// whose text is text.
func (p *idPlaces) lineAdded(line int, text string) {
	if len(p.pending) == 0 {
		return
	}
	if p.places == nil {
		p.places = map[string]Place{}
	}
	last := utf8.RuneCountInString(text) - 1
	for _, q := range p.pending {
		if _, found := p.places[q.id]; !found {
			p.places[q.id] = Place{Line: line, Offset: min(q.offset, last)}
		}
	}
	p.pending = p.pending[:0]
}

// resolve tells each link of lines whose address is "#id" where it lands,
// and each picture that stands in one.
func (p *idPlaces) resolve(lines []Line) {
	for i := range lines {
		for k := range lines[i].Links {
			l := &lines[i].Links[k]
			l.Lands, l.Target = p.landing(l.Href)
		}
		for k := range lines[i].Pictures {
			pic := &lines[i].Pictures[k]
			pic.Lands, pic.Target = p.landing(pic.Href)
		}
	}
}

// landing returns where an address "#id" lands, if it does.
func (p *idPlaces) landing(href string) (bool, Place) {
	id, inBook := strings.CutPrefix(href, "#")
	if !inBook {
		return false, Place{}
	}
	at, found := p.places[id]
	return found, at
}

// markedParts returns the marks that hold some text.
func (b *lineBuilder) markedParts() []Mark {
	var marks []Mark
	for _, m := range b.marks {
		if m.Start < m.End {
			marks = append(marks, m)
		}
	}
	return marks
}

// ParseBook reads an FB2 file and returns its description and its text as a
// list of lines. The lines are not meant to be shown as they are: FormatBook
// turns them into text of a given width.
//
// fileName is the FB2 file. It can be packed as a zip archive, of which the
// first .fb2 file is read, or with gzip. The encoding named in the XML
// declaration is honoured. Besides the entities of XML, those of HTML, as
// &nbsp; or &mdash;, are known; any other entity is damage.
//
// If parseBody is false, reading stops at the first <body> tag, when the
// whole description has been read. That is a quick way to get the
// description alone. Otherwise the text of every <body> is read, one after
// the other; in most books the second one holds the notes.
//
// An error is returned if the file cannot be opened or unpacked
// (ErrNoBookInArchive for an archive without a book), or if its XML is
// damaged (a *DamagedError, together with what was read before the damage).
// A book of more than 256 MiB, unpacked, is damaged where that size is
// reached, so that a small packed file cannot fill the memory.
// A file that is well-formed XML but not an FB2 book gives no lines and no
// error.
//
// # The lines
//
// A Line is one paragraph of the book, or something that is not text at all.
// Only a few FB2 tags are kept, as a terminal cannot show more. What a line
// is, is its Kind:
//
//   - SectionStart is where a <section> begins.
//   - EmptyLine is an <empty-line>.
//   - Title is a <p> of a <title>; there can be several in a row.
//   - Epigraph is a <p> of an <epigraph>, and EpigraphAuthor its
//     <text-author>.
//   - Paragraph is everything else: <p>, <v>, <subtitle>, <text-author>
//     outside an epigraph, a table cell and so on.
//
// How FormatBook formats each kind is described with the kinds.
//
// A SectionStart and an EmptyLine have no text, and every other line has
// some: a tag without text, as "<p></p>" or "<p><emphasis> </emphasis></p>",
// is no line, in a title and in an epigraph as anywhere else. An empty line
// is where the book asks for one: with <empty-line>, or with a paragraph that
// holds nothing but non-breaking spaces, "<p>&#160;</p>". The EPUB parser
// reads such a paragraph in the same way.
//
// Only what is inside a <body> is the text of the book. The description is
// not: the paragraphs of its annotation, an <empty-line> between them, or a
// <section> that strayed out of a body add no lines.
//
// The text of a line is the text of the book, with every run of spaces, tabs
// and line breaks squeezed into one space, and nothing else: no tag of any kind
// is written into it, so a book is free to hold any characters. Text that is
// emphasised, <emphasis> or <strong> in FB2, is listed in Emphasis by its
// place in the text. An emphasised part does not begin or end with a space:
// in "a<emphasis> b </emphasis>c" it is the "b" of the line "a b c".
//
// White space that is all there is between two tags is one space if text of
// the same line stands before it and after it, as in "<emphasis>two</emphasis>
// <strong>words</strong>", and nothing otherwise: at the beginning and at the
// end of a line, and between paragraphs. A line does not begin or end with a
// space of its own text either: "<p> text </p>" is the line "text". The same
// holds for the values of the description.
//
// The other FB2 tags that sit inside a line of text (a, sub, sup,
// strikethrough, code, style) leave only their text, in its place: a
// footnote reference [1] stays where the author put it. What they are is
// beside the text, in Marks and Links, with the rest the parser hands on
// (see the package documentation). An image leaves no text either; it is in
// Pictures, on its line or the next.
func ParseBook(fileName string, parseBody bool) (BookInfo, []Line, error) {
	return parseBook(fileName, parseBody, nil)
}

// parseBook is ParseBook, and collects the table of contents into toc if it
// is not nil (ParseBookContents).
func parseBook(fileName string, parseBody bool, toc *contentsBuilder) (BookInfo, []Line, error) {
	if toc == nil {
		toc = &contentsBuilder{}
	}
	lines := make([]Line, 0)
	var binfo BookInfo
	tags := make([]string, 0, 10)
	// the holder of each tag of tags (holderOf), for isInside
	holders := make([]string, 0, 10)

	reader, closeBook, err := openBook(fileName)
	if err != nil {
		return binfo, lines, err
	}
	defer closeBook()

	// Strict all the same: a book that is not well-formed is reported as
	// damaged, and only the entities themselves are let through.
	decoder := xml.NewDecoder(&limitedReader{r: reader, left: maxBookSize})
	decoder.CharsetReader = charset.NewReaderLabel
	decoder.Entity = xml.HTMLEntity

	var curr lineBuilder
	// The author of the book has been read: see BookInfo.
	haveAuthor := false
	// where the links inside the book land, told to them once all lines
	// are read, also those of a damaged book
	var ids idPlaces
	defer func() { ids.resolve(lines) }()
	// pictures after the last line stand after it, also those of the line
	// a damaged book breaks off in
	defer func() {
		if n := len(lines); n > 0 {
			for _, p := range append(curr.pending, curr.pictures...) {
				p.Place, p.At = AfterLine, 0
				lines[n-1].Pictures = append(lines[n-1].Pictures, p)
			}
		}
	}()
	// In a body of notes, note is the id of the note being read, the
	// outermost section with an id, and noteDepth how deep its tag is.
	notesBody, note, noteDepth := false, "", 0
	for {
		t, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return binfo, lines, &DamagedError{Err: err}
		}

		// Inspect the type of the token just read.
		switch se := t.(type) {
		case xml.StartElement:
			if !parseBody && se.Name.Local == "body" {
				return binfo, lines, nil
			}

			if se.Name.Local == "empty-line" || se.Name.Local == "section" {
				// Only in a body: the annotation of a book can have empty
				// lines too, and they are not lines of the book.
				if isInBookContent(tags) {
					kind := EmptyLine
					if se.Name.Local == "section" {
						kind = SectionStart
						toc.startSection()
					}
					line := Line{Kind: kind, Note: note}
					line.Pictures = curr.picturesOf(line)
					lines = append(lines, line)
				}
				curr.reset(Paragraph)
			} else if se.Name.Local == "emphasis" || se.Name.Local == "strong" {
				curr.emphasisOn()
				kind, _ := markOf(se.Name.Local)
				curr.markOn(kind, "")
			} else if isInline(se.Name.Local) {
				// the line collected so far goes on
				if kind, ok := markOf(se.Name.Local); ok {
					curr.markOn(kind, attrOf(se, "name"))
				} else if se.Name.Local == "a" {
					curr.linkOn(attrOf(se, "href"), attrOf(se, "type") == "note")
				} else if se.Name.Local == "image" && isInBookContent(tags) {
					curr.picture(Picture{Ref: attrOf(se, "href"), Alt: attrOf(se, "alt"), Title: attrOf(se, "title")})
				}
			} else if se.Name.Local == "sequence" {
				// Only the sequence of the book itself: <publish-info> has
				// the publisher's, and <src-title-info> that of the
				// original. The first one with a name; a sequence inside it
				// is a part of that one. The number is that of the same one.
				if binfo.Sequence == "" && isInBookInfo(tags) {
					var name, number string
					for i := 0; i < len(se.Attr); i++ {
						switch se.Attr[i].Name.Local {
						case "name":
							name = strings.Trim(squeezeSpaces(se.Attr[i].Value), " ")
						case "number":
							number = strings.Trim(squeezeSpaces(se.Attr[i].Value), " ")
						}
					}
					if name != "" {
						binfo.Sequence, binfo.SequenceNumber = name, number
					}
				}
			} else {
				if se.Name.Local == "text-author" && isInside(holders, "epigraph") {
					curr.reset(EpigraphAuthor)
				} else if se.Name.Local == "p" {
					if isInside(holders, "epigraph") {
						curr.reset(Epigraph)
					} else if isInside(holders, "title") {
						curr.reset(Title)
					} else {
						curr.reset(Paragraph)
					}
				} else {
					curr.reset(Paragraph)
					switch se.Name.Local {
					case "v":
						curr.block = VerseBlock
					case "subtitle":
						curr.block = SubtitleBlock
					case "text-author":
						curr.block = AuthorBlock
					case "td", "th":
						curr.block = TableBlock
					}
				}
				if se.Name.Local == "p" && curr.kind == Paragraph && isInside(holders, "cite") {
					curr.block = CiteBlock
				}
			}
			switch {
			case se.Name.Local == "body":
				named := false
				for _, a := range se.Attr {
					named = named || a.Name.Local == "name" && strings.TrimSpace(a.Value) != ""
				}
				toc.startBody(named)
			case se.Name.Local == "title" && len(tags) > 0 && tags[len(tags)-1] == "section" && isInBookContent(tags):
				toc.startTitle()
			}
			if isInBookContent(tags) {
				id := attrOf(se, "id")
				ids.note(id, curr.textOffset())
				if notesBody && note == "" && id != "" && se.Name.Local == "section" {
					note, noteDepth = id, len(tags)
				}
			} else if se.Name.Local == "body" {
				name := strings.TrimSpace(attrOf(se, "name"))
				notesBody = name == "notes" || name == "comments"
			}
			holders = append(holders, holderOf(se.Name.Local, holders))
			tags = append(tags, se.Name.Local)
		case xml.EndElement:
			// No input reaches this: the strict decoder refuses an end tag
			// that does not match first. It keeps tags safe if it ever
			// does not.
			if len(tags) == 0 || tags[len(tags)-1] != se.Name.Local {
				return binfo, lines, &DamagedError{Err: fmt.Errorf("unexpected end tag </%s>", se.Name.Local)}
			}
			tags = tags[:len(tags)-1]
			holders = holders[:len(holders)-1]
			if note != "" && len(tags) == noteDepth {
				note = ""
			}
			if isInBookContent(tags) {
				switch se.Name.Local {
				case "section":
					toc.endSection()
				case "title":
					toc.endTitle()
				}
			}
			if isInline(se.Name.Local) {
				// the block the tag is in ends the line
				if _, ok := markOf(se.Name.Local); ok {
					curr.markOff()
				} else if se.Name.Local == "a" {
					curr.linkOff()
				}
			} else if isInBookInfo(tags) {
				if se.Name.Local == "genre" {
					// the first one that is not empty
					if binfo.Genre == "" {
						binfo.Genre = curr.content()
					}
				} else if se.Name.Local == "first-name" && isInside(holders, "author") {
					if !haveAuthor {
						binfo.FirstName = curr.content()
					}
				} else if se.Name.Local == "last-name" && isInside(holders, "author") {
					if !haveAuthor {
						binfo.LastName = curr.content()
					}
				} else if se.Name.Local == "author" {
					// The first author with a name is the author. One who
					// has only a nickname leaves the place to the next.
					if binfo.FirstName != "" || binfo.LastName != "" {
						haveAuthor = true
					}
				} else if se.Name.Local == "book-title" {
					binfo.Title = curr.content()
				} else if se.Name.Local == "lang" {
					binfo.Language = curr.content()
				}
			} else if isInBookContent(tags) {
				if se.Name.Local == "emphasis" || se.Name.Local == "strong" {
					curr.emphasisOff()
					curr.markOff()
				} else {
					// A tag without text is no line, unless it asks for an
					// empty one.
					if line := curr.line(); line.Text != "" || line.Kind == EmptyLine {
						if line.Kind == Title {
							toc.titleLine(len(lines), line.Text)
						}
						if line.Text != "" {
							ids.lineAdded(len(lines), line.Text)
						}
						line.Note = note
						line.Pictures = curr.picturesOf(line)
						lines = append(lines, line)
					}
					curr.reset(Paragraph)
				}
			} else {
				curr.reset(Paragraph)
			}
		case xml.CharData:
			// A CDATA section can hold nothing at all, and then it is
			// nothing: "a<![CDATA[]]>b" is "ab".
			if len(se) == 0 {
				break
			}
			// Nothing but white space is one space at most.
			if s := squeezeSpaces(string(se)); s != "" && s != " " {
				curr.add(s)
			} else {
				curr.space()
			}
		}
	}

	return binfo, lines, nil
}

// epiMaxWidth returns the width of the longest line of the epigraph that
// begins at lineStart. An epigraph ends where a box begins or ends, as its
// rows there have another width.
func epiMaxWidth(parsed []Line, lineStart int) int {
	maxWidth := 0
	ll := len(parsed)
	first := lineStart

	for lineStart < ll {
		line := parsed[lineStart]
		if line.Kind != Epigraph && line.Kind != EpigraphAuthor && line.Kind != EmptyLine {
			break
		}
		if lineStart > first && ((line.Box == 0) != (parsed[first].Box == 0) ||
			line.Box&BoxStart != 0 || parsed[lineStart-1].Box&BoxEnd != 0) {
			break
		}

		if w := cellsOf(line.Text, TerminalCells); w > maxWidth {
			maxWidth = w
		}

		lineStart++
	}

	return maxWidth
}

// center puts s in the middle of width terminal cells. If the spaces
// cannot be split evenly, the extra one goes to the right.
func center(s string, width int) string {
	remains := width - cellsOf(s, TerminalCells)
	if remains <= 0 {
		return s
	}

	return strings.Repeat(" ", remains/2) + s + strings.Repeat(" ", (remains+1)/2)
}

// paragraphIndent begins the first row of a paragraph.
const paragraphIndent = "  "

// FormatBook turns the lines a parser returns into the text to show: the
// texts of the rows of FormatRows, with the same error.
func FormatBook(parsed []Line, maxWidth int, justify bool) ([]string, error) {
	rows, err := FormatRows(parsed, maxWidth, justify)
	if err != nil {
		return nil, err
	}

	texts := make([]string, len(rows))
	for i, r := range rows {
		texts[i] = r.Text
	}
	return texts, nil
}

// FormatRows turns the lines a parser returns into the rows to show: rows
// that take at most maxWidth cells of a terminal, counted as the terminal
// draws the characters: a Chinese character takes two cells, a letter with
// a combining mark one. How each kind of line is formatted is described with
// the kinds, see LineKind. Every row tells where in parsed it comes from
// (see Row), so a place in the book can be found again at another width
// (RowOf).
//
// With justify set, extra spaces are added between the words of every row
// of a paragraph but the last, so that they all fill the width.
//
// The text of a line is shown as it is, whatever is in it. Emphasis is not
// shown. The marks of a line (Line.Marks) are carried on its rows as
// Row.Marks, for whoever shows the rows to draw; they change nothing else of
// a row.
//
// The lines of a box (Line.Box) are framed: a FrameTop row, the lines
// formatted as above for the width less 2*FrameIndent, each row a FrameText
// row, and a FrameBottom row (see Frame). Where that inner width would be
// less than MinWidth the box has a RuleAbove and a RuleBelow row instead, and
// its lines are formatted for the full width as if they were in no box. A
// book without boxes has rows exactly as it had before boxes were known.
//
// ErrTooNarrow is returned if maxWidth is less than MinWidth.
//
// FormatRows lays the rows out as they were before Layout had more than a
// width and justification: no space between paragraphs, and the least
// margin in a box. FormatLayout takes the rest.
func FormatRows(parsed []Line, maxWidth int, justify bool) ([]Row, error) {
	return FormatLayout(parsed, Layout{Width: maxWidth, Justify: justify})
}

// Layout is how FormatLayout lays the lines of a book out.
type Layout struct {
	// Width is the greatest number of cells a row takes, at least MinWidth.
	Width int
	// Justify stretches the rows of a paragraph as FormatRows says.
	Justify bool
	// Space is the number of empty rows between two paragraphs (#187): Space
	// rows, or FrameSpace rows inside a box with sides. There is no space
	// next to a line of another kind (a title, an epigraph, an empty line,
	// the start of a section), nor where a box begins or ends between the
	// two, nor next to a verse or a subtitle, nor before the author of a poem
	// or a quotation or after a poem's author, nor after a line a line break
	// ended, nor between two items of one list (Line.List, Item), a nested
	// list's included; there is between two paragraphs of one item. 0 or
	// less is none.
	Space int
	// BoxMargin is the number of empty cells between a side of a box and its
	// text, on each side; less than 1 counts as 1, the one space a box had
	// before the margin was known. The box has sides where the width less
	// the sides and the margins is at least MinWidth.
	BoxMargin int
	// Marks, where not nil, gives for a line by its index the marks cut to
	// its rows in place of the line's own (Line.Marks), where ok is true.
	// The lines are not changed.
	Marks func(line int) (marks []Mark, ok bool)
}

// FormatLayout is FormatRows with the space between paragraphs and the
// margin in a box of the layout. A layout of the zero Space and BoxMargin
// gives the rows of FormatRows.
func FormatLayout(parsed []Line, layout Layout) ([]Row, error) {
	maxWidth, justify := layout.Width, layout.Justify
	if maxWidth < MinWidth {
		return nil, ErrTooNarrow
	}

	formatted := make([]Row, 0)
	inEpi := false
	epiWidth := 0

	indent := 1 + max(layout.BoxMargin, 1)
	inner := maxWidth - 2*indent
	sides := inner >= MinWidth
	inBox := false
	closeBox := func() {
		last := formatted[len(formatted)-1]
		bottom := Row{Line: last.Line, Offset: last.Offset, Frame: FrameBottom}
		if !sides {
			bottom.Frame = RuleBelow
		}
		formatted = append(formatted, bottom)
		inBox, inEpi = false, false
	}

	// the line before is a paragraph, and no box began or ended after it
	afterParagraph := false

	for ind, line := range parsed {
		edge := false
		if inBox && (line.Box == 0 || line.Box&BoxStart != 0) {
			closeBox()
			edge = true
		}
		if !inBox && line.Box != 0 {
			top := Row{Line: ind, Frame: FrameTop}
			if !sides {
				top.Frame = RuleAbove
			}
			formatted = append(formatted, top)
			inBox, inEpi, edge = true, false, true
		}
		if afterParagraph && !edge && line.Kind == Paragraph && !joined(parsed, ind) {
			frame := Space
			if inBox && sides {
				frame = FrameSpace
			}
			for range layout.Space {
				formatted = append(formatted, Row{Line: ind, Frame: frame})
			}
		}
		width := maxWidth
		if inBox && sides {
			width = inner
		}
		marks := line.Marks
		if layout.Marks != nil {
			if m, ok := layout.Marks(ind); ok {
				marks = m
			}
		}
		rows := formatLine(parsed, ind, marks, width, justify, len(formatted) > 0, &inEpi, &epiWidth)
		if inBox && sides {
			for k := range rows {
				rows[k].Frame, rows[k].Indent = FrameText, indent
			}
		}
		formatted = append(formatted, rows...)
		afterParagraph = line.Kind == Paragraph
		if inBox && line.Box&BoxEnd != 0 {
			closeBox()
			afterParagraph = false
		}
	}
	if inBox {
		closeBox()
	}

	return formatted, nil
}

// joined tells that the paragraph parsed[ind] takes no space above it after
// the paragraph before it (#187): the one before ended at a line break
// inside its block, either is a verse or a subtitle, the line is the author
// of a poem or a quotation (no space between a text and its author, as for
// an epigraph's), or the one before is the author that ends a poem, which
// runs on into what follows as a poem without an author does. The parsers
// hand on nothing about where a stanza begins, so a poem's verses run on
// through it, as they did before the space. The items of a list stand
// directly under each other (#160): two lines of one list and of two items.
// ind is 1 or more: FormatLayout asks only after a paragraph.
func joined(parsed []Line, ind int) bool {
	before, line := parsed[ind-1], parsed[ind]
	verseOrSubtitle := func(b Block) bool { return b == VerseBlock || b == SubtitleBlock }
	if before.Break || verseOrSubtitle(before.Block) || verseOrSubtitle(line.Block) || line.Block == AuthorBlock {
		return true
	}
	if line.List != 0 && line.List == before.List && line.Item != before.Item {
		return true
	}
	// back over the author's lines, as many as it has, to the line before
	// them
	i := ind - 1
	for i > 0 && parsed[i].Block == AuthorBlock {
		i--
	}
	return before.Block == AuthorBlock && parsed[i].Block == VerseBlock
}

// formatLine returns the rows of the line ind of parsed for the width
// maxWidth, as FormatRows describes them, each with its Line and Offset set,
// and marks cut to them. notFirst tells that rows come before them; inEpi
// and epiWidth carry whether an epigraph is being formatted, and the width
// of its longest line, from one line to the next.
func formatLine(parsed []Line, ind int, marks []Mark, maxWidth int, justify, notFirst bool, inEpi *bool, epiWidth *int) []Row {
	line := parsed[ind]
	// the rows of the line, each with its Offset set, and where each is in
	// the text of the line where the line has marks
	var made []Row
	var places []placing
	place := len(marks) > 0

	switch line.Kind {
	case SectionStart:
		// A section that begins the book needs no empty row to set it
		// apart from what is before it.
		if notFirst {
			made = []Row{{}}
		}
		*inEpi = false

	case Title:
		*inEpi = false
		s := line.Text
		if cells := cellsOf(s, TerminalCells); cells <= maxWidth {
			made = []Row{{Text: center(s, maxWidth)}}
			places = []placing{{span: Span{0, len(s)}, prefix: (maxWidth - cells) / 2}}
		} else {
			made, places = rows(s, maxWidth, maxWidth, false, place)
		}

	case Epigraph, EpigraphAuthor:
		if !*inEpi {
			*inEpi = true
			*epiWidth = epiMaxWidth(parsed, ind)
		}

		s := line.Text
		if *epiWidth <= maxWidth {
			spNo := maxWidth - *epiWidth
			made = []Row{{Text: strings.Repeat(" ", spNo) + s}}
			places = []placing{{span: Span{0, len(s)}, prefix: spNo}}
		} else {
			// A long epigraph takes the right two thirds of the width.
			mx := maxWidth * 2 / 3
			shift := strings.Repeat(" ", maxWidth-mx)
			made, places = rows(s, mx, mx, justify, place)
			for k := range made {
				made[k].Text = shift + made[k].Text
			}
			for k := range places {
				places[k].prefix += len(shift)
			}
		}

	case EmptyLine:
		// An empty line inside an epigraph does not end it.
		made = []Row{{}}

	default:
		*inEpi = false
		made, places = rows(line.Text, maxWidth-len(paragraphIndent), maxWidth, justify, place)
		if made[0].Text != "" {
			made[0].Text = paragraphIndent + made[0].Text
			if place {
				places[0].prefix += len(paragraphIndent)
			}
		}
	}

	for k := range made {
		made[k].Line = ind
	}
	if place && len(places) == len(made) {
		markRows(made, places, line.Text, marks)
	}
	return made
}

// placing is where the text of a row is in the text of its line: the bytes
// span of it, after prefix characters the formatting put before them (an
// indent, the spaces that centre or shift the row), with extra spaces added
// between its words to justify it, as Justify spreads them.
type placing struct {
	span          Span
	prefix, extra int
}

// chars returns, for each of bounds, bytes of text inside p.span in
// ascending order, the character of the row's text that the byte is shown
// at, in out, which it reuses. The spaces Justify adds after a space of
// text count with it, so a bound after a space is after them too: they lie
// inside a mark that goes on past that space, and outside one that begins
// after it.
func (p placing) chars(text string, bounds, out []int) []int {
	gaps := strings.Count(text[p.span.Start:p.span.End], " ")
	out = slices.Grow(out[:0], len(bounds))[:len(bounds)]
	runes, spaces, i := 0, 0, p.span.Start
	for k, b := range bounds {
		for i < b {
			r, size := utf8.DecodeRuneInString(text[i:])
			if r == ' ' {
				spaces++
			}
			runes, i = runes+1, i+size
		}
		// Justify gives gap g (g+1)*extra/gaps - g*extra/gaps spaces, so
		// the first n gaps have n*extra/gaps of them.
		added := 0
		if gaps > 0 {
			added = spaces * p.extra / gaps
		}
		out[k] = p.prefix + runes + added
	}
	return out
}

// markRows puts the marks of a line, whose text is text, on its rows made,
// as Row.Marks: places says where each row is in text. A mark is cut where
// a row ends and goes on where the next begins; a part of a mark that is
// outside text, or empty, is left out.
//
// Every mark is looked at once to begin with, and then again only for the
// rows it reaches, so the work grows with the marks and the rows they are
// on, not with marks times rows.
func markRows(made []Row, places []placing, text string, marks []Mark) {
	byStart := func(a, b Mark) int { return cmp.Compare(a.Start, b.Start) }
	if !slices.IsSortedFunc(marks, byStart) {
		marks = slices.Clone(marks)
		slices.SortStableFunc(marks, byStart)
	}

	// the marks that began before the rows still to come and may reach
	// them, by their index in marks, in the order of marks
	var open []int
	next := 0
	var bounds, at []int
	for k, p := range places {
		if p.span.Start >= p.span.End {
			continue
		}
		for next < len(marks) && marks[next].Start < p.span.End {
			open = append(open, next)
			next++
		}

		kept := open[:0]
		bounds = bounds[:0]
		for _, i := range open {
			if marks[i].End <= p.span.Start {
				// ended before this row, and so before every row after it
				continue
			}
			kept = append(kept, i)
			if start, end := clip(marks[i].Span, p.span); start < end {
				bounds = append(bounds, start, end)
			}
		}
		open = kept
		if len(bounds) == 0 {
			continue
		}

		made[k].Marks = make([]RowMark, 0, len(bounds)/2)
		slices.Sort(bounds)
		bounds = slices.Compact(bounds)
		at = p.chars(text, bounds, at)
		charOf := func(b int) int {
			n, _ := slices.BinarySearch(bounds, b)
			return at[n]
		}
		for _, i := range open {
			m := marks[i]
			if start, end := clip(m.Span, p.span); start < end {
				made[k].Marks = append(made[k].Marks, RowMark{Start: charOf(start), End: charOf(end), Kind: m.Kind, Look: m.Look, Name: m.Name})
			}
		}
	}
}

// clip returns the part of s inside within.
func clip(s, within Span) (start, end int) {
	return max(s.Start, within.Start), min(s.End, within.End)
}

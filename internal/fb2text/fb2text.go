package fb2text

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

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

var errTooLarge = errors.New("it is too large")

// limitedReader reads from r until more than left bytes would have been
// read, and then returns errTooLarge in place of the bytes past the limit.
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
		return int(l.left), errTooLarge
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
					return nil, nil, err
				}
				return packed, func() { packed.Close(); archive.Close() }, nil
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
	if s == "" {
		return s
	}

	strLen := cellsOf(s, terminalCells)
	if strLen >= maxWidth {
		return s
	}

	spNo := strings.Count(s, " ")
	if spNo == 0 {
		return s
	}

	var last, used float32
	var counter int
	counter = maxWidth - strLen
	step := float32(counter) / float32(spNo)

	out := make([]rune, 0, maxWidth)
	chars := true

	for _, c := range s {
		if counter == 0 || (c != ' ' && chars) || (c == ' ' && !chars) {
			out = append(out, c)
			if c == ' ' {
				spNo--
			}
		} else if c == ' ' {
			out = append(out, c)
			chars = false
			used += step

			var toAdd int
			if spNo == 1 {
				toAdd = counter
			} else if int(used) > int(last) {
				toAdd = int(used) - int(last)
			}

			if toAdd > 0 {
				for i := 0; i < toAdd; i++ {
					out = append(out, ' ')
				}

				counter -= toAdd
			}
			spNo--

			last = used
		} else if c != ' ' {
			out = append(out, c)
			chars = true
		}

	}

	return string(out)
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
// of the paragraph around it; an image has none and leaves no trace.
//
// An image can also stand between paragraphs. It needs nothing special there:
// no line is being collected at that place.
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

func isInside(path []string, sectionName string) bool {
	n := len(path) - 1
	if n < 0 {
		return false
	}

	for n >= 0 {
		if path[n] == sectionName {
			return true
		}
		if path[n] == "p" || path[n] == "emphasis" || path[n] == "text-author" || path[n] == "strong" {
			n--
		} else {
			break
		}
	}

	return false
}

// A paragraph that holds nothing but this character is how a book asks for
// an empty line when the tool that made it does not use <empty-line>.
const noBreakSpace = " "

// squeezeSpaces turns line breaks and tabs into spaces and every run of
// spaces into a single one. These four characters are all the white space
// XML knows, and all that is white space to the parser.
func squeezeSpaces(s string) string {
	var out strings.Builder
	out.Grow(len(s))

	afterSpace := false
	for _, c := range s {
		if c == '\n' || c == '\r' || c == '\t' {
			c = ' '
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
	kind     LineKind
	text     string
	emphasis []Span

	// How many emphasis tags are open, and where in the text the outermost
	// one began.
	emOpen, emStart int
}

// reset starts a new line of the given kind.
func (b *lineBuilder) reset(kind LineKind) {
	*b = lineBuilder{kind: kind}
}

// add adds a piece of text, in which the spaces are squeezed already.
func (b *lineBuilder) add(s string) {
	// A line does not begin with a space. And one space is enough where two
	// pieces of text meet, whatever tags stand between them: an image, the
	// beginning or the end of emphasis.
	if b.text == "" || strings.HasSuffix(b.text, " ") {
		s = strings.TrimPrefix(s, " ")
	}
	b.text += s
}

// space adds the white space that is all there is between two tags: one
// space after the text of the line, unless one is there. At the beginning
// of a line it is nothing, and at its end it is taken back, as any space
// is, see content.
func (b *lineBuilder) space() {
	if b.text == "" || strings.HasSuffix(b.text, " ") {
		return
	}
	b.text += " "
}

// content returns the text of the line as it is now: without the space at
// its end, which is a part of the line only if more text follows. There is
// one at most, and none at the beginning, see add.
func (b *lineBuilder) content() string {
	return strings.TrimSuffix(b.text, " ")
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

	// The space at the end of the text is not in the line. No emphasised
	// part reaches it: see endSpan.
	text := b.content()
	if text != "" && strings.Trim(text, " "+noBreakSpace) == "" {
		return Line{Kind: EmptyLine}
	}
	return Line{Kind: b.kind, Text: text, Emphasis: b.emphasis}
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
// footnote reference [1] stays where the author put it. An image inside a
// paragraph leaves nothing.
func ParseBook(fileName string, parseBody bool) (BookInfo, []Line, error) {
	lines := make([]Line, 0)
	var binfo BookInfo
	tags := make([]string, 0, 10)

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
					}
					lines = append(lines, Line{Kind: kind})
				}
				curr.reset(Paragraph)
			} else if se.Name.Local == "emphasis" || se.Name.Local == "strong" {
				curr.emphasisOn()
			} else if isInline(se.Name.Local) {
				// the line collected so far goes on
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
				if se.Name.Local == "text-author" && isInside(tags, "epigraph") {
					curr.reset(EpigraphAuthor)
				} else if se.Name.Local == "p" {
					if isInside(tags, "epigraph") {
						curr.reset(Epigraph)
					} else if isInside(tags, "title") {
						curr.reset(Title)
					} else {
						curr.reset(Paragraph)
					}
				} else {
					curr.reset(Paragraph)
				}
			}
			tags = append(tags, se.Name.Local)
		case xml.EndElement:
			// The decoder reports an end tag that does not match; this
			// keeps the bookkeeping safe if it ever does not.
			if len(tags) == 0 || tags[len(tags)-1] != se.Name.Local {
				return binfo, lines, &DamagedError{Err: fmt.Errorf("unexpected end tag </%s>", se.Name.Local)}
			}
			tags = tags[:len(tags)-1]
			if isInline(se.Name.Local) {
				// the block the tag is in ends the line
			} else if isInBookInfo(tags) {
				if se.Name.Local == "genre" {
					// the first one that is not empty
					if binfo.Genre == "" {
						binfo.Genre = curr.content()
					}
				} else if se.Name.Local == "first-name" && isInside(tags, "author") {
					if !haveAuthor {
						binfo.FirstName = curr.content()
					}
				} else if se.Name.Local == "last-name" && isInside(tags, "author") {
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
				} else {
					// A tag without text is no line, unless it asks for an
					// empty one.
					if line := curr.line(); line.Text != "" || line.Kind == EmptyLine {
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
// begins at lineStart.
func epiMaxWidth(parsed []Line, lineStart int) int {
	maxWidth := 0
	ll := len(parsed)

	for lineStart < ll {
		line := parsed[lineStart]
		if line.Kind != Epigraph && line.Kind != EpigraphAuthor && line.Kind != EmptyLine {
			break
		}

		if w := cellsOf(line.Text, terminalCells); w > maxWidth {
			maxWidth = w
		}

		lineStart++
	}

	return maxWidth
}

func formatSection(text string, maxWidth int, justify bool, newLine bool) []string {
	lines := make([]string, 0)

	const indent = 2
	indentStr := ""
	if newLine {
		indentStr = strings.Repeat(" ", indent)
	}

	if w := cellsOf(text, terminalCells); w <= maxWidth {
		if w+indent <= maxWidth {
			text = indentStr + text
		}
		lines = append(lines, text)
		return lines
	}

	curr := make([]rune, 0, maxWidth)
	runes := make([]rune, 0, maxWidth)
	extra := 0
	if newLine {
		extra = indent
	}
	tempWidth := maxWidth - extra
	for _, c := range text {
		if c == ' ' {
			if len(runes)+extra+len(curr) <= tempWidth {
				if len(runes) != 0 {
					runes = append(runes, ' ')
				}
				runes = append(runes, curr...)
				curr = make([]rune, 0, maxWidth)
			} else {
				s := string(runes)
				if justify {
					s = Justify(s, tempWidth)
				}
				if tempWidth < maxWidth {
					lines = append(lines, indentStr+s)
				} else {
					lines = append(lines, s)
				}
				tempWidth = maxWidth
				runes = make([]rune, 0, maxWidth)
				for len(curr) > tempWidth {
					left := curr[:tempWidth]
					curr = curr[tempWidth:]
					lines = append(lines, string(left))
				}
				runes = append(runes, curr...)
				curr = make([]rune, 0, maxWidth)
			}
		} else {
			curr = append(curr, c)
		}
	}

	if len(curr) > 0 || len(runes) > 0 {
		if len(runes)+len(curr) <= tempWidth {
			if len(runes) == 0 {
				lines = append(lines, string(curr))
			} else {
				lines = append(lines, string(runes)+" "+string(curr))
			}
		} else {
			if len(runes) > 0 {
				lines = append(lines, Justify(string(runes), tempWidth))
			}
			for len(curr) > tempWidth {
				left := curr[:tempWidth]
				curr = curr[tempWidth:]
				if tempWidth < maxWidth {
					lines = append(lines, indentStr+string(left))
				} else {
					lines = append(lines, string(left))
				}
				tempWidth = maxWidth
			}
			lines = append(lines, string(curr))
		}
	}

	return lines
}

// center puts s in the middle of width terminal cells. If the spaces
// cannot be split evenly, the extra one goes to the right.
func center(s string, width int) string {
	remains := width - cellsOf(s, terminalCells)
	if remains <= 0 {
		return s
	}

	return strings.Repeat(" ", remains/2) + s + strings.Repeat(" ", (remains+1)/2)
}

// FormatBook turns the lines a parser returns into the text to show: lines
// of at most maxWidth characters. How each kind of line is formatted is
// described with the kinds, see LineKind.
//
// With justify set, extra spaces are added between the words of every line
// of a paragraph but the last, so that they all have the same width.
//
// The text of a line is shown as it is, whatever is in it. Emphasis is not
// shown.
//
// ErrTooNarrow is returned if maxWidth is less than MinWidth.
func FormatBook(parsed []Line, maxWidth int, justify bool) ([]string, error) {
	if maxWidth < MinWidth {
		return nil, ErrTooNarrow
	}

	formatted := make([]string, 0)
	inEpi := false
	epiWidth := 0

	for ind, line := range parsed {
		switch line.Kind {
		case SectionStart:
			// A section that begins the book needs no empty row to set it
			// apart from what is before it.
			if len(formatted) > 0 {
				formatted = append(formatted, "")
			}
			inEpi = false

		case Title:
			inEpi = false
			s := line.Text
			if cellsOf(s, terminalCells) <= maxWidth {
				formatted = append(formatted, center(s, maxWidth))
			} else {
				lines := formatSection(s, maxWidth, false, false)
				formatted = append(formatted, lines...)
			}

		case Epigraph, EpigraphAuthor:
			if !inEpi {
				inEpi = true
				epiWidth = epiMaxWidth(parsed, ind)
			}

			s := line.Text
			if epiWidth < maxWidth {
				spNo := maxWidth - epiWidth
				formatted = append(formatted, strings.Repeat(" ", spNo)+s)
			} else {
				// A long epigraph takes the right two thirds of the width.
				mx := int(maxWidth * 2 / 3)
				lines := formatSection(s, mx, justify, false)
				for _, ss := range lines {
					spNo := maxWidth - mx
					formatted = append(formatted, strings.Repeat(" ", spNo)+ss)
				}
			}

		case EmptyLine:
			// An empty line inside an epigraph does not end it.
			formatted = append(formatted, "")

		default:
			inEpi = false
			lines := formatSection(line.Text, maxWidth, justify, true)
			formatted = append(formatted, lines...)
		}
	}

	return formatted, nil
}

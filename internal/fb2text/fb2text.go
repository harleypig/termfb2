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
	"regexp"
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

// BookInfo is a short description of an FB2 book. Only a few tags are read:
// the title, the first and last name of the author, the sequence, the genre
// and the language of the text (not the original language of the book).
type BookInfo struct {
	FirstName string
	LastName  string
	Title     string
	Sequence  string
	Language  string
	Genre     string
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

// Justify expands a string to maxWidth characters by adding spaces between
// its words. Words are separated by spaces. A string that is maxWidth
// characters or longer, or has no spaces, is returned as it is. Extra spaces
// that cannot be spread evenly go to the gaps at the end.
//
//	Justify("a b c", 7)   == "a  b  c"
//	Justify("a b c d", 8) == "a b c  d"
//	Justify("abcde", 10)  == "abcde"
func Justify(s string, maxWidth int) string {
	if s == "" {
		return s
	}

	strLen := utf8.RuneCountInString(s)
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

// squeezeSpaces turns line breaks into spaces and every run of spaces into a
// single one.
func squeezeSpaces(s string) string {
	var out strings.Builder
	out.Grow(len(s))

	afterSpace := false
	for _, c := range s {
		if c == '\n' || c == '\r' {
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

// ParseBook reads an FB2 file and returns its description and its text as a
// list of lines in an internal format. The lines are not meant to be shown
// as they are: FormatBook turns them into text of a given width.
//
// fileName is the FB2 file. It can be packed as a zip archive, of which the
// first .fb2 file is read, or with gzip. The encoding named in the XML
// declaration is honoured.
//
// If parseBody is false, reading stops at the first <body> tag, when the
// whole description has been read. That is a quick way to get the
// description alone. Otherwise the text of every <body> is read, one after
// the other; in most books the second one holds the notes.
//
// An error is returned if the file cannot be opened or unpacked
// (ErrNoBookInArchive for an archive without a book), or if its XML is
// damaged (a *DamagedError, together with what was read before the damage).
// A file that is well-formed XML but not an FB2 book gives no lines and no
// error.
//
// # The internal format
//
// A line is one paragraph. Tags of the internal format are in double curly
// brackets. Only a few FB2 tags are kept, as a terminal cannot show more.
//
// These tags are always at the very beginning of a line:
//
//   - {{section}} starts a section. FormatBook puts an empty line there.
//   - {{title}} is a line of a title; there can be several in a row.
//     FormatBook centres a title that fits the width and formats a longer
//     one as a paragraph.
//   - {{epi}} is a line of an epigraph. FormatBook takes all consecutive
//     epigraph lines and shifts them to the right, so that the longest one
//     ends at the right edge.
//   - {{epiauth}} is the author of an epigraph. FormatBook treats it as
//     {{epi}}.
//
// These tags can be anywhere in a line:
//
//   - {{emon}} and {{emoff}} are around emphasised text, <emphasis> or
//     <strong> in FB2. FormatBook removes them.
//
// The other FB2 tags that sit inside a line of text (a, sub, sup,
// strikethrough, code, style) leave only their text, in its place: a
// footnote reference [1] stays where the author put it. An image inside a
// paragraph leaves nothing.
//
// A line without a tag at its beginning is an ordinary paragraph. FormatBook
// breaks it into lines no longer than the width, at spaces; a word longer
// than the width is cut. With justification on, every line of a paragraph
// but the last is stretched to the full width with extra spaces.
func ParseBook(fileName string, parseBody bool) (BookInfo, []string, error) {
	lines := make([]string, 0)
	var binfo BookInfo
	tags := make([]string, 0, 10)

	reader, closeBook, err := openBook(fileName)
	if err != nil {
		return binfo, lines, err
	}
	defer closeBook()

	decoder := xml.NewDecoder(reader)
	decoder.CharsetReader = charset.NewReaderLabel

	var currLine string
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

			if se.Name.Local == "empty-line" {
				lines = append(lines, "")
				currLine = ""
			} else if se.Name.Local == "section" {
				lines = append(lines, "{{section}}")
				currLine = ""
			} else if se.Name.Local == "emphasis" || se.Name.Local == "strong" {
				currLine += "{{emon}}"
			} else if isInline(se.Name.Local) {
				// the line collected so far goes on
			} else if se.Name.Local == "sequence" {
				for i := 0; i < len(se.Attr); i++ {
					if se.Attr[i].Name.Local == "name" {
						binfo.Sequence = se.Attr[i].Value
					}
				}
			} else {
				if se.Name.Local == "text-author" && isInside(tags, "epigraph") {
					currLine = "{{epiauth}}"
				} else if se.Name.Local == "p" {
					if isInside(tags, "epigraph") {
						currLine = "{{epi}}"
					} else if isInside(tags, "title") {
						currLine = "{{title}}"
					} else {
						currLine = ""
					}
				} else {
					currLine = ""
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
					binfo.Genre = currLine
				} else if se.Name.Local == "first-name" && isInside(tags, "author") {
					binfo.FirstName = currLine
				} else if se.Name.Local == "last-name" && isInside(tags, "author") {
					binfo.LastName = currLine
				} else if se.Name.Local == "book-title" {
					binfo.Title = currLine
				} else if se.Name.Local == "lang" {
					binfo.Language = currLine
				}
			} else if isInBookContent(tags) {
				if se.Name.Local == "emphasis" || se.Name.Local == "strong" {
					currLine += "{{emoff}}"
				} else {
					if currLine != "" {
						lines = append(lines, currLine)
					}
					currLine = ""
				}
			} else {
				currLine = ""
			}
		case xml.CharData:
			ss := string(se)
			if strings.Trim(ss, "\n\r ") != "" {
				ss = squeezeSpaces(ss)
				// Text after a tag that left nothing, like an image between
				// two words, must not double the space before it.
				if strings.HasSuffix(currLine, " ") {
					ss = strings.TrimPrefix(ss, " ")
				}
				currLine += ss
			}
		}
	}

	return binfo, lines, nil
}

var formatTag = regexp.MustCompile(`\{\{[^\{]*\}\}`)

// clearFormat removes the tags of the internal format from a line.
func clearFormat(line string) string {
	return formatTag.ReplaceAllString(line, "")
}

func epiMaxWidth(parsed []string, lineStart int) int {
	maxWidth := 0
	ll := len(parsed)

	for lineStart < ll {
		if parsed[lineStart] != "" && !strings.HasPrefix(parsed[lineStart], "{{epi") {
			break
		}

		cl := len(clearFormat(parsed[lineStart]))
		if cl > maxWidth {
			maxWidth = cl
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

	if len(text) <= maxWidth {
		if len(text)+indent <= maxWidth {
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

// center puts s in the middle of width characters. If the spaces cannot be
// split evenly, the extra one goes to the right.
func center(s string, width int) string {
	remains := width - utf8.RuneCountInString(s)
	if remains <= 0 {
		return s
	}

	return strings.Repeat(" ", remains/2) + s + strings.Repeat(" ", (remains+1)/2)
}

// FormatBook turns the lines ParseBook returns into the text to show: lines
// of at most maxWidth characters. How each kind of line is formatted is
// described with ParseBook.
//
// With justify set, extra spaces are added between the words of every line
// of a paragraph but the last, so that they all have the same width.
//
// ErrTooNarrow is returned if maxWidth is less than MinWidth.
func FormatBook(parsed []string, maxWidth int, justify bool) ([]string, error) {
	if maxWidth < MinWidth {
		return nil, ErrTooNarrow
	}

	formatted := make([]string, 0)
	inEpi := false
	epiWidth := 0

	for ind, line := range parsed {
		if strings.HasPrefix(line, "{{section}}") {
			formatted = append(formatted, "")
			inEpi = false
		} else if strings.HasPrefix(line, "{{title}}") {
			inEpi = false
			s := clearFormat(line)
			if len(s) <= maxWidth {
				formatted = append(formatted, center(s, maxWidth))
			} else {
				lines := formatSection(s, maxWidth, false, false)
				formatted = append(formatted, lines...)
			}
		} else if strings.HasPrefix(line, "{{epi") {
			if !inEpi {
				inEpi = true
				epiWidth = epiMaxWidth(parsed, ind)
			}

			s := clearFormat(line)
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
		} else {
			if line != "" {
				inEpi = false
			}
			s := clearFormat(line)
			lines := formatSection(s, maxWidth, justify, true)
			formatted = append(formatted, lines...)
		}
	}

	return formatted, nil
}

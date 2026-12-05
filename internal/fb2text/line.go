package fb2text

import (
	"fmt"
	"sort"
	"strings"
)

// LineKind says what a Line is, and so how FormatBook formats it.
type LineKind uint8

// The kinds of lines. Only a few are told apart, as a terminal cannot show
// more.
const (
	// Paragraph is an ordinary paragraph. FormatBook breaks it into rows no
	// wider than the width, at spaces; the first row begins with an indent
	// of two spaces, also when the paragraph would fit the width without
	// it. A word wider than a row begins a row and is cut where it is full.
	// With justification on, every row of a paragraph but the last is
	// stretched to the full width with extra spaces.
	Paragraph LineKind = iota
	// Title is a line of a title; there can be several in a row. FormatBook
	// centres a title that fits the width and breaks a longer one into rows
	// like a paragraph, without indent and never stretched.
	Title
	// Epigraph is a line of an epigraph. FormatBook takes all consecutive
	// lines of an epigraph and shifts them to the right, so that the longest
	// one ends at the right edge. If the longest does not fit the width,
	// they are broken into rows of the right two thirds of the width.
	Epigraph
	// EpigraphAuthor is the author of an epigraph. FormatBook treats it as
	// Epigraph.
	EpigraphAuthor
	// SectionStart starts a section. It has no text. FormatBook puts an
	// empty row there, but not at the very start of the book.
	SectionStart
	// EmptyLine is an empty line the book asks for. It has no text.
	// FormatBook puts an empty row there.
	EmptyLine
)

// String returns the name of the kind.
func (k LineKind) String() string {
	switch k {
	case Paragraph:
		return "paragraph"
	case Title:
		return "title"
	case Epigraph:
		return "epigraph"
	case EpigraphAuthor:
		return "epigraph author"
	case SectionStart:
		return "section"
	case EmptyLine:
		return "empty line"
	}
	return fmt.Sprintf("kind %d", uint8(k))
}

// Span is a part of the text of a line: the bytes from Start up to, not
// including, End, so that Text[Start:End] is the part.
type Span struct {
	Start, End int
}

// Box says whether a line lies in a box: a block of the book that is shown
// in a frame, as an author's note of an EPUB book whose stylesheet borders
// it (#172). It is a set of the flags below; the zero value is a line in no
// box. A box is the lines from one with BoxStart to the next one with
// BoxEnd, each of them with InBox; a box of one line has all three. Nothing
// in it depends on the format of the book, so that any parser can mark a
// block of its own as a box.
//
// FormatRows reads the marks leniently, as a parser may get them wrong: a
// line with InBox after a line in no box begins a box as BoxStart does, a
// line in no box ends the box before it as BoxEnd does, and a box still
// open at the end of the book ends there.
type Box uint8

// The flags of a Box.
const (
	// InBox is a line that lies in a box.
	InBox Box = 1 << iota
	// BoxStart is the first line of a box.
	BoxStart
	// BoxEnd is the last line of a box.
	BoxEnd
)

// Line is one line of a book as a parser hands it to FormatBook: a
// paragraph, a line of a title, and so on. What a line is and what is
// emphasised in it is held beside its text, never inside it: the text is the
// text of the book and nothing else, whatever characters it consists of.
type Line struct {
	Kind LineKind
	// Text is the text of the line. A SectionStart and an EmptyLine have
	// none.
	Text string
	// Emphasis holds the emphasised parts of Text (<emphasis> and <strong>
	// in FB2; em, i, strong and b in EPUB), in the order of the text. The
	// parts are not empty, do not overlap and do not split a character.
	// FormatBook does not show emphasis.
	Emphasis []Span
	// Box says whether the line lies in a box, and whether it begins or
	// ends one. It never changes Text.
	Box Box
	// Marks holds every mark the book puts on a part of Text, each with
	// its kind, in the order the marks begin. Unlike Emphasis, which merges
	// four of these kinds, marks may overlap and nest, and a mark inside a
	// mark of the same kind is a mark of its own. A part does not begin or
	// end with a space and does not split a character. FormatBook does not
	// show marks.
	Marks []Mark
	// Links holds the links of the line, in the order they begin: every
	// link the book has, to a place outside the book or inside it, a note
	// or a chapter. FormatBook does not show links.
	Links []Link
	// Block says what kind of block of the book the line came from, where
	// the book says more than Kind does: a Paragraph may be a verse, a
	// subtitle, a list item. FormatBook does not read it.
	Block Block
	// List and Item tell which list and which item of it the line stands
	// in, where a parser knows lists (EPUB <ul>, <ol> and <li>): List
	// numbers the outermost list open at the line, so that a list nested in
	// an item counts as part of the list around it, and Item the innermost
	// item, each from 1 in the order they begin in the lines of one
	// document. 0 is no list or no item. Two neighbouring lines of the same
	// List are two items of it where their Item differs, and two paragraphs
	// of one item where it is the same. FormatBook does not read them.
	List, Item int
	// Break tells that the line ended at a line break inside its block (an
	// EPUB <br>, or a line of a <pre>), not at the end of the block: the
	// next line is the same block going on. FormatBook does not read it.
	Break bool
	// Note is the id a link reaches a note by, on every line of the note
	// that has text and its empty lines; empty for a line that is no note.
	// What makes a note is in the documentation of each parser. A note
	// without an id cannot be reached and is not marked.
	Note string
	// Pictures holds the pictures of the book that stand in the line or
	// next to it, in the order of the book; see Picture for where each
	// one stands. A picture adds no line and no text. FormatBook does not
	// show pictures.
	Pictures []Picture
}

// PicturePlace is where a picture stands to the line that holds it.
type PicturePlace uint8

// The places of a picture.
const (
	// InLine is a picture after text of its line: before the character
	// Picture.At, or after the last one when At is the length of the text.
	InLine PicturePlace = iota
	// BeforeLine is a picture that stood before any text of the line: at
	// the start of its block, between blocks, or in a block (or an EPUB
	// document) that has no line, carried on to the next line there is.
	BeforeLine
	// AfterLine is a picture that stood after the last line of the book,
	// on that line.
	AfterLine
)

// Picture is a picture the book puts in its text (Line.Pictures). Only
// what the book says of it is carried: the picture's bytes are never read.
type Picture struct {
	// At is the character of the line's Text an InLine picture stands
	// before, counted in runes from 0 as Place.Offset and Row.Offset are,
	// so that the row holding it is found by RowOf; 0 for the other places.
	At    int
	Place PicturePlace
	// Ref is the picture as the parser finds it: what each parser makes of
	// the book's reference is in its documentation. Empty for a picture
	// without one.
	Ref string
	// Alt and Title are the picture's text in place of it and its title,
	// as the book gives them; empty where it gives none.
	Alt, Title string
	// Href, Note, Lands, Fallback and Target are those of a Link (see
	// there), for the innermost link the picture stands in; Href is empty
	// if it stands in none. The link is carried here as well as in
	// Line.Links, where a link without text of its own is found only if
	// text of its line stands before it.
	Href     string
	Note     bool
	Lands    bool
	Fallback bool
	Target   Place
}

// Block is the kind of block of the book a line came from (Line.Block).
type Block uint8

// The kinds of block. Which tags make each is in the documentation of each
// parser.
const (
	// PlainBlock is a block the book says nothing more about: a paragraph,
	// a title, a block of no kind below.
	PlainBlock Block = iota
	// VerseBlock is a verse of a poem: FB2 <v>.
	VerseBlock
	// SubtitleBlock is FB2 <subtitle>.
	SubtitleBlock
	// CiteBlock is a paragraph of a quotation set apart: FB2 <cite>.
	CiteBlock
	// AuthorBlock is the author of a poem or a quotation: FB2
	// <text-author> outside an epigraph.
	AuthorBlock
	// TableBlock is a table cell, FB2 <td>, <th>, or an EPUB table row,
	// whose cells are one line.
	TableBlock
	// QuoteBlock is EPUB <blockquote>.
	QuoteBlock
	// ListBlock is a list item: EPUB <li>.
	ListBlock
	// PreBlock is preformatted text: EPUB <pre>.
	PreBlock
	// CaptionBlock is a caption: EPUB <figcaption>, <caption>.
	CaptionBlock
)

// Place is a place in the lines of a book: the line, as an index of the
// lines a parser returns, and the character of its Text, counted in runes
// from 0, as Row counts them.
type Place struct {
	Line, Offset int
}

// Link is a link of the book on a part of a line.
type Link struct {
	// Span is the text of the link, without the spaces at its ends. A link
	// without text of its own (around a picture) has Start == End where it
	// stands.
	Span
	// Href is the address as the book gives it, with nothing resolved:
	// "https://example.org", "#n1", "notes.xhtml#n1".
	Href string
	// Note tells that the book calls this a link to a note: FB2
	// type="note", EPUB epub:type="noteref" or role="doc-noteref".
	Note bool
	// Lands tells that the address is a place in this book that the parser
	// found, which is Target. A link to a part of the book that is not read,
	// or to an id that is in no element, does not land; one to a document
	// of an EPUB without a fragment, or with one that is in no element of
	// it, lands on the document's first line.
	Lands bool
	// Fallback tells that the link lands on the first line of an EPUB
	// document because its fragment is in no element of it: a broken
	// fragment, which a caller may follow or report.
	Fallback bool
	Target   Place
}

// MarkKind is what a mark on a part of a line says about it, as the book
// names it. Nothing in it depends on the format of the book.
type MarkKind uint8

// The kinds of mark. Where a format has several tags that mean one thing
// and look alike, they are one kind; which tags make each kind is in the
// documentation of each parser.
const (
	// Emphasised is stressed text: FB2 <emphasis>, EPUB <em>.
	Emphasised MarkKind = iota + 1
	// Italic is text in another voice: EPUB <i>.
	Italic
	// Strong is important text: FB2 <strong>, EPUB <strong>.
	Strong
	// Bold is text set apart: EPUB <b>.
	Bold
	// Underlined is EPUB <u>.
	Underlined
	// Struck is text struck out: FB2 <strikethrough>, EPUB <s>, <strike>.
	Struck
	// Deleted is text marked as removed: EPUB <del>.
	Deleted
	// Inserted is text marked as added: EPUB <ins>.
	Inserted
	// Code is computer text: FB2 <code>, EPUB <code>, <tt>, <kbd>, <samp>.
	Code
	// Subscript is FB2 <sub>, EPUB <sub>.
	Subscript
	// Superscript is FB2 <sup>, EPUB <sup>.
	Superscript
	// Cited is the title of a work: EPUB <cite>.
	Cited
	// Small is a side comment or small print: EPUB <small>.
	Small
	// Highlighted is EPUB <mark>.
	Highlighted
	// Styled is an FB2 <style>, whose name is the Mark's Name.
	Styled
)

// String returns the name of the kind.
func (k MarkKind) String() string {
	switch k {
	case Emphasised:
		return "emphasised"
	case Italic:
		return "italic"
	case Strong:
		return "strong"
	case Bold:
		return "bold"
	case Underlined:
		return "underlined"
	case Struck:
		return "struck"
	case Deleted:
		return "deleted"
	case Inserted:
		return "inserted"
	case Code:
		return "code"
	case Subscript:
		return "subscript"
	case Superscript:
		return "superscript"
	case Cited:
		return "cited"
	case Small:
		return "small"
	case Highlighted:
		return "highlighted"
	case Styled:
		return "styled"
	}
	return fmt.Sprintf("mark %d", uint8(k))
}

// Mark is a mark on a part of a line: Text[Start:End] is marked as Kind.
type Mark struct {
	Span
	Kind MarkKind
	// Look is, for a mark a caller made from the normal form of the book's
	// styles rather than from a tag, the number of its look in the form's
	// table (Styles.Table), and Kind is 0; 0 for a mark of the book. No
	// parser sets it. It lies in the padding after Kind, so a mark is no
	// larger for it.
	Look int32
	// Name is the name the book gives a Styled mark; empty for the others.
	Name string
}

// WithoutBoxes returns lines with every line taken out of its box, as a
// book is shown when boxes are switched off. lines is not changed; if no
// line is in a box, lines itself is returned.
func WithoutBoxes(lines []Line) []Line {
	for i := range lines {
		if lines[i].Box != 0 {
			out := make([]Line, len(lines))
			copy(out, lines)
			for k := i; k < len(out); k++ {
				out[k].Box = 0
			}
			return out
		}
	}
	return lines
}

// String returns the line in a form that is meant to be read in tests and
// while debugging: the kind, the text between bars, and the emphasised parts
// with their positions.
//
//	title |Chapter One|
//	paragraph |Some strong words.| [5:11 "strong"]
//	section
func (l Line) String() string {
	var out strings.Builder
	out.WriteString(l.Kind.String())
	if l.Text != "" || (l.Kind != SectionStart && l.Kind != EmptyLine) {
		out.WriteString(" |" + l.Text + "|")
	}
	for _, s := range l.Emphasis {
		if s.Start < 0 || s.Start > s.End || s.End > len(l.Text) {
			fmt.Fprintf(&out, " [%d:%d outside the text]", s.Start, s.End)
			continue
		}
		fmt.Fprintf(&out, " [%d:%d %q]", s.Start, s.End, l.Text[s.Start:s.End])
	}
	if l.Box != 0 {
		out.WriteString(" {box")
		if l.Box&BoxStart != 0 {
			out.WriteString(" start")
		}
		if l.Box&BoxEnd != 0 {
			out.WriteString(" end")
		}
		out.WriteString("}")
	}
	return out.String()
}

// GoString returns, for the %#v verb, what String returns followed by
// everything else the line carries that is not empty: its marks, links,
// block, break, note and pictures. String leaves them out because the
// tests compare lines by it; a test that compares whole lines prints them
// with %#v to show what differs. It is meant to be read, not compiled.
//
//	paragraph |a b| [0:1 "a"] marks [{Span:{Start:0 End:1} Kind:emphasised Look:0 Name:}] block 1
func (l Line) GoString() string {
	var out strings.Builder
	out.WriteString(l.String())
	if len(l.Marks) > 0 {
		fmt.Fprintf(&out, " marks %+v", l.Marks)
	}
	if len(l.Links) > 0 {
		fmt.Fprintf(&out, " links %+v", l.Links)
	}
	if l.Block != PlainBlock {
		fmt.Fprintf(&out, " block %d", l.Block)
	}
	if l.List != 0 || l.Item != 0 {
		fmt.Fprintf(&out, " list %d item %d", l.List, l.Item)
	}
	if l.Break {
		out.WriteString(" break")
	}
	if l.Note != "" {
		fmt.Fprintf(&out, " note %q", l.Note)
	}
	if len(l.Pictures) > 0 {
		fmt.Fprintf(&out, " pictures %+v", l.Pictures)
	}
	return out.String()
}

// Row is a row of the text to show, as FormatRows makes it: the text of the
// row, and where it comes from, which is the same at every width. Line is
// the index of the line of the book (as the parser returned it) that the row
// is a part of, and Offset the character of that line's Text the row begins
// with, counted in characters (runes) from 0: not in bytes, so that it does
// not depend on how the text is encoded, and not in rows, so that it does
// not depend on the width. A row that shows none of the text of its line -
// the empty row of a SectionStart, an EmptyLine, a line without text - has
// Offset 0.
//
// What the display draws besides the text is held beside it, in fields of
// its own, never in Text: Text is always text of the book, and what a row
// is to a frame is Frame, where its text begins is Indent, and what the book
// marks on it is Marks.
type Row struct {
	Text   string
	Line   int
	Offset int
	// Frame says what the row is to the frame of a box (Line.Box).
	Frame Frame
	// Indent is the number of cells left of the row's text that the display
	// keeps for the frame: on a FrameText row the side and the box's margin
	// (Layout.BoxMargin), else 0. The display draws Text from that cell on,
	// so the cell of Text's character k is Indent plus the cells of the
	// characters before it, and keeps as many cells right of the text.
	Indent int
	// Marks holds the marks of the line (Line.Marks) on the part of it the
	// row shows, in the order of Line.Marks, each as the characters of Text
	// it covers (RowMark); nil for a row without one. Marks overlap where
	// those of the line do. A row without text of the book (Frame.IsRule,
	// a SectionStart, an EmptyLine) has none, and the characters that
	// indent, centre or shift a row lie in none.
	Marks []RowMark
}

// RowMark is a mark of the book on a part of a row: the characters (runes)
// of Row.Text from Start up to, not including, End, counted from 0 as the
// display counts the characters it draws, are marked as Kind. A mark that
// goes on past the end of a row is cut there and goes on at the start of
// the row its text goes on in; the spaces where a row ends are in no row.
//
// The spaces that justification adds after a space of the book belong to
// that space: inside a mark that covers the words on both sides of it, so
// that an underline or a line through runs on unbroken, and outside one
// that only begins or ends there.
type RowMark struct {
	Start, End int
	Kind       MarkKind
	// Look is the Mark's Look: the number of a look of the form's table,
	// for a mark made from the form; 0 for a mark of the book.
	Look int32
	// Name is the Mark's Name: the name the book gives a Styled mark.
	Name string
}

// Frame is what a row is to the frame of a box.
type Frame uint8

// The kinds of row of a frame. A box is shown as a FrameTop row, its rows of
// text as FrameText rows, and a FrameBottom row; on a page too narrow for the
// sides (less than MinWidth cells inside them) as a RuleAbove row, its rows
// of text as ordinary rows at the full width, and a RuleBelow row.
//
// A row of space between two paragraphs (Layout.Space, #187) is a Space
// row, or a FrameSpace row inside a box with sides.
//
// The four rows of a frame line (FrameTop, FrameBottom, RuleAbove,
// RuleBelow) and the two rows of space hold no text of the book: Text is
// empty. Their Line and Offset are those of the row of text next to them,
// the one below for FrameTop, RuleAbove and a row of space, and the one
// above for FrameBottom and RuleBelow, and RowOf never returns one of them;
// see IsRule.
const (
	// NoFrame is a row in no box.
	NoFrame Frame = iota
	// FrameTop is the top line of a frame: a corner, a line across, a
	// corner.
	FrameTop
	// FrameText is a row of text inside a frame: a side, the box's margin,
	// the text formatted for the width less 2*Indent cells, and the margin
	// and a side at the right edge of the width.
	FrameText
	// FrameBottom is the bottom line of a frame.
	FrameBottom
	// RuleAbove is a line across the width above a box on a page too narrow
	// for the sides.
	RuleAbove
	// RuleBelow is a line across the width below such a box.
	RuleBelow
	// Space is an empty row between two paragraphs.
	Space
	// FrameSpace is an empty row between two paragraphs inside a frame: its
	// two sides and nothing between them.
	FrameSpace
)

// FrameIndent is the number of cells a side of a frame takes on each side
// of the text in a box with the least margin: the side and one space.
const FrameIndent = 2

// IsRule tells whether a row of this kind holds no text of the book: a line
// of a frame, or a row of space between two paragraphs.
func (f Frame) IsRule() bool {
	return f == FrameTop || f == FrameBottom || f == RuleAbove || f == RuleBelow ||
		f == Space || f == FrameSpace
}

// isAbove tells whether a row of this kind has the place of the row of text
// below it: a line above a box, or a row of space. RowOf relies on it only
// for a line above a box: a row of space carries the very place of the row
// of text below it, which comes after it, so RowOf's search lands on that
// row and never on the space.
func (f Frame) isAbove() bool {
	return f == FrameTop || f == RuleAbove || f == Space || f == FrameSpace
}

// RowOf returns the index of the row of rows that holds the place the given
// character of the given line of the book is at: the last row that begins at
// or before it. rows are the rows of FormatRows, at any width, so a place
// taken from the rows of one width is found in those of every other. A line
// of a frame (Frame.IsRule) holds no place: the row of text next to it is
// returned instead.
//
// A place that is not in the book any more - the file of the book has
// changed since it was taken - is the nearest place that is: a place before
// the first row is the first row, one past the last line of the book the
// last row, and one past the end of its line the last row of that line.
// Without rows the result is 0.
func RowOf(rows []Row, line, offset int) int {
	// the first row that begins after the place
	after := sort.Search(len(rows), func(i int) bool {
		r := rows[i]
		return r.Line > line || (r.Line == line && r.Offset > offset)
	})

	i := max(after-1, 0)
	// a line below a box belongs to the row of text above it, one above a
	// box to the row below; a box has a row of text, so neither runs off
	for i > 0 && i < len(rows) && rows[i].Frame.IsRule() && !rows[i].Frame.isAbove() {
		i--
	}
	for i+1 < len(rows) && rows[i].Frame.isAbove() {
		i++
	}
	return i
}

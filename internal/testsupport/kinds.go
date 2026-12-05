package testsupport

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"io"
	"path"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

// The kinds of book the tests need (#129), for FB2 and for EPUB, and how
// each is built. Kinds is the definition: a list to read. builders is what
// builds them. TestKindsAndBuilders keeps the two the same, so that the
// list cannot drift from what is built.
//
// A kind is in the list because a bug or an issue showed it is needed, or,
// where none has yet, for the fault it would show: From says which.

// Group is one of the four groups of kinds that #129 names.
type Group string

// The groups of kinds.
const (
	// Works is books that work: standard ones, and the ones that are not
	// quite standard and that readers open anyway, as converters and old
	// tools write them. Their What says "Not standard" then.
	Works Group = "works"
	// Broken is books that are broken in the ways books are broken in
	// practice: cut off, wrong structure, wrong encoding, parts that are
	// missing or too large.
	Broken Group = "broken"
	// Characters is texts with different characters, and the encodings a
	// book can be in.
	Characters Group = "characters"
	// Packings is the ways a book is packed in its file.
	Packings Group = "packing"
)

// Outcome is what the program does with the file of a book of a kind: what
// its reading of a file (app.ReadBook) does, the format told from the
// content.
type Outcome string

// The outcomes.
const (
	// Reads is a book read whole, without a word.
	Reads Outcome = "reads"
	// Partial is a book read in part: the reader shows what it read and
	// says the book is damaged or too large.
	Partial Outcome = "partial"
	// Refused is a file the program does not open, with an error.
	Refused Outcome = "refused"
)

// Kind is a kind of test book.
type Kind struct {
	// Name is what a test builds it by (BuildKind), the format first.
	Name    string
	Format  Format
	Group   Group
	Outcome Outcome
	// What it is, in a line.
	What string
	// From is where it comes from: the bug or issue that showed it is
	// needed, or "no bug yet: " and the fault it would show.
	From string
}

// Kinds is the list of the kinds of book the tests need.
var Kinds = []Kind{
	// FB2: books that work
	{"fb2-plain", FB2Format, Works, Reads, "A standard book: description, two titled sections, emphasis", "#47; the kept english.fb2 of internal/fb2text is one"},
	{"fb2-nested", FB2Format, Works, Reads, "Sections inside sections, three deep, each with a title", "#166: a table of contents needs nesting"},
	{"fb2-untitled-sections", FB2Format, Works, Reads, "Sections without titles", "#166: a table of contents of a book whose sections have no titles"},
	{"fb2-notes", FB2Format, Works, Reads, "A link to a note in the text, and a second <body> with the notes", "#47: the notes follow the book"},
	{"fb2-picture", FB2Format, Works, Reads, "A picture inside a paragraph, and its <binary>", "no bug yet: the base64 of the picture read as text, or the text around the picture lost"},
	{"fb2-inline-tags", FB2Format, Works, Reads, "Text around a link, sub, strikethrough and code; a space alone between two inline tags", "#61, #76"},
	{"fb2-styles", FB2Format, Works, Reads, "Every tag of a style of text (emphasis, strong, strikethrough, code, sub, sup, a named style), nested in each other", "#191: each kind is shown in a look of its own"},
	{"fb2-description", FB2Format, Works, Reads, "Not standard in practice: an author with only a nickname first, a sequence without a name, the publisher's and the original's sequences, an empty genre", "#100"},
	{"fb2-annotation", FB2Format, Works, Reads, "Not standard: an annotation with an empty line and a stray section, which are no text of the book", "#96"},
	{"fb2-entities", FB2Format, Works, Reads, "Not standard: HTML entities (&nbsp;, &mdash;, &laquo;) and a paragraph of a lone &nbsp; as an empty line", "#117"},
	{"fb2-no-sections", FB2Format, Works, Reads, "Not standard: paragraphs straight in <body>, as old converters write them", "no bug yet: a reader that takes text only from inside a <section>"},
	{"fb2-long-paragraph", FB2Format, Works, Reads, "One paragraph of 250 KB", "#152: a very long paragraph took seconds to read"},

	// FB2: texts with different characters
	{"fb2-cyrillic", FB2Format, Characters, Reads, "Russian text in UTF-8", "#49; the kept russian.fb2 of internal/fb2text is one"},
	{"fb2-windows-1251", FB2Format, Characters, Reads, "Russian text in windows-1251, as the first line declares", "#47: the encoding of the first line is honoured"},
	{"fb2-wide", FB2Format, Characters, Reads, "Chinese: two cells a character", "#72, #49"},
	{"fb2-emoji", FB2Format, Characters, Reads, "Emoji, outside the BMP and two cells each", "#72"},
	{"fb2-combining", FB2Format, Characters, Reads, "Combining marks, which take no cell", "#72"},
	{"fb2-rtl", FB2Format, Characters, Reads, "Hebrew, written right to left", "no bug yet: a layout that reorders right-to-left text or counts its letters as other than one cell"},
	{"fb2-invisible", FB2Format, Characters, Reads, "Soft hyphen, zero-width space, byte order mark and a C1 control character inside words, left out", "#152"},
	{"fb2-brackets", FB2Format, Characters, Reads, "Text like {{name}} and {{emon}}, which is text", "#89"},
	{"fb2-colour-tag", FB2Format, Characters, Reads, "Text like <c:red>, which is text", "#93"},

	// FB2: ways of packing
	{"fb2-zip", FB2Format, Packings, Reads, "Zipped: book.fb2 in book.fb2.zip", "#90: the usage line names book.zip"},
	{"fb2-gzip", FB2Format, Packings, Reads, "Gzipped: book.fb2.gz", "#47"},
	{"fb2-zip-upper-case", FB2Format, Packings, Reads, "Zipped as BOOK.FB2", "no bug yet: the book in an archive matched by a case-sensitive .fb2"},
	{"fb2-zip-others-first", FB2Format, Packings, Reads, "Zipped after a text file and a picture: the first .fb2 is read", "no bug yet: the first file of the archive read, whatever it is"},
	{"fb2-zip-named-epub", FB2Format, Packings, Reads, "A zipped FB2 book named book.epub", "no bug yet: the format chosen by the name of the file, not by its content"},

	// FB2: books that are broken
	{"fb2-cut", FB2Format, Broken, Partial, "Cut off after its first section", "#117"},
	{"fb2-gzip-cut", FB2Format, Broken, Partial, "Gzipped and cut off half way, as a download that stopped", "#117"},
	{"fb2-cut-mid-character", FB2Format, Broken, Partial, "Russian text cut off in the middle of a character, in the second section", "#160: no book was cut inside a character"},
	{"fb2-wrong-nesting", FB2Format, Broken, Partial, "An <emphasis> closed by </p> in the second section", "#117: wrong structure"},
	{"fb2-unknown-entity", FB2Format, Broken, Partial, "An entity neither XML nor HTML knows, in the second section", "#117"},
	{"fb2-wrong-encoding", FB2Format, Broken, Partial, "Declares UTF-8, and its second section is in windows-1251", "#47: the declared encoding is honoured, and bytes that are not in it are damage"},
	{"fb2-unknown-encoding", FB2Format, Broken, Refused, "Declares an encoding that does not exist", "no bug yet: a declaration the reader cannot honour, read as something else without a word"},
	{"fb2-too-large", FB2Format, Broken, Partial, "Gzipped, and more than 256 MiB unpacked", "#117, #119, #152"},
	{"fb2-zip-no-book", FB2Format, Broken, Refused, "A zip archive without an .fb2 file, which is no EPUB either", "#47"},
	{"fb2-not-a-book", FB2Format, Broken, Refused, "A text file that is no XML", "#2, #34"},
	{"fb2-not-fictionbook", FB2Format, Broken, Refused, "Well-formed XML that is no FB2 book", "#34"},
	{"fb2-empty-file", FB2Format, Broken, Refused, "An empty file", "#2"},

	// EPUB: books that work
	{"epub-plain", EPUBFormat, Works, Reads, "A standard EPUB 2 book: metadata with a calibre series, a document per titled section, emphasis", "#84"},
	{"epub-nested", EPUBFormat, Works, Reads, "Sections inside sections, three deep, each with a heading", "#166: a table of contents needs nesting"},
	{"epub-styles", EPUBFormat, Works, Reads, "Every tag of a style of text (em, i, b, strong, u, s, strike, del, ins, code, tt, kbd, samp, cite, sub, sup, small, mark), nested in each other", "#191: each kind is shown in a look of its own"},
	{"epub-lists", EPUBFormat, Works, Reads, "A list with a list nested in an item, an ordered list right after it whose first item has two paragraphs, and paragraphs before and after", "#160: the items of a list had a row of space between them"},
	{"epub-untitled-sections", EPUBFormat, Works, Reads, "Sections without headings", "#166: a table of contents of a book whose sections have no titles"},
	{"epub-notes", EPUBFormat, Works, Reads, "A link to a note in the text, and a document of notes last in the spine", "#15: footnotes"},
	{"epub-picture", EPUBFormat, Works, Reads, "A picture inside a paragraph, and the picture itself in the spine, as a cover", "#84: pictures are skipped, in the spine too"},
	{"epub-toc", EPUBFormat, Works, Reads, "A table of contents of its own: a navigation document and an NCX, not in the spine", "#166"},
	{"epub-style-example", EPUBFormat, Works, Reads, "The worked example of the normal form of styles: a letter in italic with an upright title and small capitals, a signature set right, a hidden line, an author's note in a box with a coloured fixed-width word", "#190: the form of a book's stylesheet"},
	{"epub-style-cascade", EPUBFormat, Works, Reads, "Every kind of rule the form reads and some it passes over: @import, order, specificity, !important over a style attribute, descendants, a child and an attribute selector, @media, <style>, a print stylesheet, declarations that cannot be read", "#190: the form of a book's stylesheet"},
	{"epub-style-looks", EPUBFormat, Works, Reads, "Looks from a stylesheet and style attributes: underline and line-through in a style attribute, an underline inside a line-through, upright inside an italic class, changed letters with a sharp s, a fixed-width face", "#190: the looks of a book's styles"},
	{"epub-series-epub3", EPUBFormat, Works, Reads, "An EPUB 3 package whose series is a belongs-to-collection with a group-position", "#36"},
	{"epub-sloppy-html", EPUBFormat, Works, Reads, "Not standard: a document of HTML that is no XML, with end tags missing", "#84: any HTML is read"},
	{"epub-all-non-linear", EPUBFormat, Works, Reads, `Not standard: every spine item linear="no"`, "#84"},

	// EPUB: texts with different characters
	{"epub-cyrillic", EPUBFormat, Characters, Reads, "Russian text", "#49"},
	{"epub-wide", EPUBFormat, Characters, Reads, "Chinese: two cells a character", "#72, #49"},
	{"epub-emoji", EPUBFormat, Characters, Reads, "Emoji, outside the BMP and two cells each", "#72"},
	{"epub-combining", EPUBFormat, Characters, Reads, "Combining marks, which take no cell", "#72"},
	{"epub-rtl", EPUBFormat, Characters, Reads, "Hebrew, written right to left", "no bug yet: a layout that reorders right-to-left text or counts its letters as other than one cell"},
	{"epub-invisible", EPUBFormat, Characters, Reads, "Soft hyphen, zero-width space, byte order mark and a C1 control character inside words, left out", "#152"},
	{"epub-brackets", EPUBFormat, Characters, Reads, "Text like {{name}} and {{emon}}, which is text", "#89"},
	{"epub-colour-tag", EPUBFormat, Characters, Reads, "Text like <c:red>, which is text", "#93"},
	{"epub-windows-1252", EPUBFormat, Characters, Reads, "Not standard: a document in windows-1252 that does not say so", "#84: without a declaration, text that is not UTF-8 is windows-1252"},
	{"epub-utf16", EPUBFormat, Characters, Reads, "A document in UTF-16 with a byte order mark", "#84"},

	// EPUB: ways of packing
	{"epub-no-mimetype", EPUBFormat, Packings, Reads, "Not standard: no mimetype file", "#84"},
	{"epub-mimetype-deflated", EPUBFormat, Packings, Reads, "Not standard: the mimetype compressed, and not the first file", "#84"},
	{"epub-no-container", EPUBFormat, Packings, Reads, "Not standard: no META-INF/container.xml; the package file found by its extension", "#84"},
	{"epub-name-case", EPUBFormat, Packings, Reads, "Not standard: the manifest names the documents in other letter case than the archive", "#84"},
	{"epub-backslash-names", EPUBFormat, Packings, Reads, `Not standard: the names in the archive have backslashes (OEBPS\ch1.xhtml)`, "#84"},

	// EPUB: books that are broken
	{"epub-cut", EPUBFormat, Broken, Refused, "Cut off at 60 per cent: the zip directory at its end is lost", "#117"},
	{"epub-cut-document", EPUBFormat, Broken, Partial, "The zip directory is whole, and the compressed second document is cut off half way", "#160: no EPUB had one entry cut and the rest whole"},
	{"epub-missing-document", EPUBFormat, Broken, Partial, "The first document of the spine is not in the archive", "#84, #117"},
	{"epub-damaged-document", EPUBFormat, Broken, Partial, "The first document fails its checksum", "#84, #117"},
	{"epub-document-too-large", EPUBFormat, Broken, Partial, "The second document is more than 32 MiB unpacked", "#117, #152"},
	{"epub-cut-package", EPUBFormat, Broken, Refused, "The package file is cut off in its metadata", "#117"},
	{"epub-no-package", EPUBFormat, Broken, Refused, "No package file: container.xml names one that is not there", "#84"},
	{"epub-no-spine", EPUBFormat, Broken, Refused, "The package file names no documents to read", "#84"},
	{"epub-drm", EPUBFormat, Broken, Refused, "META-INF/encryption.xml says a document is encrypted", "#84"},
	{"epub-no-text", EPUBFormat, Broken, Refused, "Its only document shows a picture and has no text", "#84"},
}

// NotRead is the kinds that are built and not read by the test of all
// kinds, and why: what reading one costs, measured on 2026-12-02 on the
// machine that wrote it, and where else what it shows is tested.
var NotRead = map[string]string{
	"fb2-too-large": "reading it costs 3.4 s and 513 MB allocated, 41 s under -race, " +
		"as the FB2 parser goes through 256 MiB of XML; building it takes 0.1 s, unpacking it 1.5 s under -race (TestTooLargeFB2). " +
		"The limit itself is tested in internal/fb2text with a smaller one, " +
		"and at its size by TestBookAtTheSizeLimit, which the weekly cross-platform run runs",
}

// Built is a book of a kind, and what the program is to give of it.
type Built struct {
	// Data is the file, and Name a name to write it under.
	Data []byte
	Name string
	// Info and Lines are what the parser of its format is to give of a
	// book that is read, whole or in part: of a partial one the lines
	// before the damage.
	Info  Info
	Lines []Line
	// Prefix is a partial book of which the parser gives a part of Lines
	// from their beginning, at least one line, that cannot be told
	// beforehand: where a compressed stream is cut.
	Prefix bool
	// Err is a part of the error: of the parser for a partial book, of the
	// program for a refused one.
	Err string
}

// BuildKind builds a book of the kind called name.
func BuildKind(tb testing.TB, name string) Built {
	tb.Helper()
	build, ok := builders[name]
	if !ok {
		tb.Fatalf("BuildKind: no kind %q", name)
		return Built{}
	}
	return build(tb)
}

// KindOf returns the kind called name, and whether there is one.
func KindOf(name string) (Kind, bool) {
	i := slices.IndexFunc(Kinds, func(k Kind) bool { return k.Name == name })
	if i < 0 {
		return Kind{}, false
	}
	return Kinds[i], true
}

// asFB2 returns b as a plain FB2 book that is read whole.
func asFB2(tb testing.TB, b Book) Built {
	tb.Helper()
	return Built{Data: FB2(tb, b), Name: "book.fb2", Info: b.Info(), Lines: b.Lines(FB2Format)}
}

// asEPUB returns b as an EPUB that is read whole.
func asEPUB(tb testing.TB, b Book) Built {
	tb.Helper()
	return Built{Data: EPUB(tb, b), Name: "book.epub", Info: b.Info(), Lines: b.Lines(EPUBFormat)}
}

// epubOfFiles returns the EPUB of the files, which hold b.
func epubOfFiles(tb testing.TB, b Book, files []File) Built {
	tb.Helper()
	return Built{Data: ZipFiles(tb, files), Name: "book.epub", Info: b.Info(), Lines: b.Lines(EPUBFormat)}
}

// nestedBook has sections inside sections, three deep.
func nestedBook(tb testing.TB) Book {
	b := SampleBook(tb, Latin)
	b.Sections[0].Sections = []Section{
		{Title: "Part A", Paragraphs: []string{Paragraph(tb, Latin, 5)}},
		{Title: "Part B", Paragraphs: []string{Paragraph(tb, Latin, 6)}, Sections: []Section{
			{Title: "Part B.1", Paragraphs: []string{Paragraph(tb, Latin, 7)}},
		}},
	}
	return b
}

// untitledBook has sections without titles.
func untitledBook(tb testing.TB) Book {
	b := SampleBook(tb, Latin)
	for i := range b.Sections {
		b.Sections[i].Title = ""
	}
	return b
}

// notesBook has a link to a note and the note.
func notesBook(tb testing.TB) Book {
	b := SampleBook(tb, Latin)
	b.Sections[0].Paragraphs[1] = "See the note " + Ref("[1]") + " here."
	b.Notes = []Section{{Title: "1", Paragraphs: []string{"The note to the first chapter."}}}
	return b
}

// pictureBook shows a picture inside a paragraph.
func pictureBook(tb testing.TB) Book {
	b := SampleBook(tb, Latin)
	b.Sections[0].Paragraphs[1] = "Before the picture " + Picture + " and after it."
	return b
}

// scriptBook is SampleBook with one more paragraph of special text.
func scriptBook(tb testing.TB, s Script, extra string) Book {
	b := SampleBook(tb, s)
	if extra != "" {
		b.Sections[1].Paragraphs = append(b.Sections[1].Paragraphs, extra)
	}
	return b
}

// The text of the second chapter of epub-lists (#160): a paragraph, the
// lines a reader is to give of the two lists of listsHTML, and a paragraph.
const (
	listsBefore = "Before the lists."
	listsAfter  = "After the lists."
	listsHTML   = "<ul><li>Apples</li><li>Stone fruit<ul><li>Plums</li><li>Cherries</li></ul></li><li>Grapes</li></ul>\n" +
		"<ol><li><p>First step.</p><p>Its second paragraph.</p></li><li>Second step.</li></ol>\n"
)

// listsItems are the lines of listsHTML.
var listsItems = []string{
	"- Apples", "- Stone fruit", "- Plums", "- Cherries", "- Grapes",
	"1. First step.", "Its second paragraph.", "2. Second step.",
}

// The paragraph of the kinds of styles (#191): every tag of a style of
// text in each format, some inside others, at the placeholder StylesText,
// and the text and emphasised parts a reader is to give of it.
const (
	StylesText = "STYLES"
	fb2Styles  = `Plain <emphasis>thought <strong>loud</strong> still</emphasis> then <strong>bold</strong>, ` +
		`<strikethrough>gone <emphasis>slanted gone</emphasis></strikethrough> <code>x = <strong>1</strong></code> ` +
		`H<sub>2</sub>O E=mc<sup>2</sup> <style name="radio">over the radio</style> end`
	fb2StylesRead = "Plain thought loud still then bold, gone slanted gone x = 1 H2O E=mc2 over the radio end"
	epubStyles    = `Plain <em>em <b>b in em</b></em> and <i>i</i> and <strong>strong</strong> and <u>u <s>s in u</s></u> ` +
		`<strike>strike</strike> <del>del <ins>ins in del</ins></del> <code>code <i>i in code</i></code> <tt>tt</tt> ` +
		`<kbd>kbd</kbd> <samp>samp</samp> <cite>cite</cite> H<sub>2</sub>O x<sup>2</sup> <small>small</small> <mark>mark</mark> end`
	epubStylesRead = "Plain em b in em and i and strong and u s in u strike del ins in del code i in code tt kbd samp cite H2O x2 small mark end"
)

// stylesKind builds the kind of styles of format f: markup at the
// placeholder of its last paragraph, of which a reader is to give the text
// read and the parts emphasised.
func stylesKind(tb testing.TB, f Format, markup, read string, emphasised []string) Built {
	b := scriptBook(tb, Latin, StylesText)
	var k Built
	if f == FB2Format {
		k = asFB2(tb, b)
		k.Data = Replace(tb, k.Data, StylesText, markup)
	} else {
		files := EPUBFiles(tb, b)
		files[4].Content = Replace(tb, files[4].Content, StylesText, markup)
		k = epubOfFiles(tb, b, files)
	}
	k.Lines[len(k.Lines)-1] = Line{Kind: ParagraphLine, Text: read, Emphasised: emphasised}
	return k
}

// The books of the normal form of styles (#190). StyleExampleCSS and
// StyleExampleHTML are the worked example of the proposal on #190, word for
// word: a stylesheet of the proposal's own with one rule from Standard
// Ebooks (CC0, as its comment says), and a letter, a hidden line and an
// author's note.
const (
	// StyleLooksCSS and StyleLooksHTML are a book of the looks a book's
	// styles give stretches of text (step 2 of #190), of this project's
	// own: lines in a style attribute, an underline inside a line-through,
	// upright inside a class made italic, changed letters with a sharp s,
	// and a fixed-width face named before its fallback.
	StyleLooksCSS = `.struck { text-decoration: line-through; }
.under { text-decoration: underline; }
.aside { font-style: italic; }
.aside em { font-style: normal; }
.shout { text-transform: uppercase; }
.quiet { text-transform: lowercase; }
.name { text-transform: capitalize; }
.mono { font-family: "Courier New", monospace; }
`
	StyleLooksHTML = `<p>A <span style="text-decoration: underline">marked</span> and a <span style="text-decoration: line-through">gone</span> word.</p>
<p class="struck">All <span class="under">both</span> here.</p>
<p class="aside">Slanted <em>upright</em> again.</p>
<p><span class="shout">loud straße</span>, <span class="quiet">QUIET</span>, <span class="name">two words</span>, <span class="mono">fixed</span>.</p>
`
	StyleFormText   = "STYLEFORM"
	StyleExampleCSS = `p { text-indent: 1em; margin: 0; }
blockquote.letter { font-style: italic; margin: 1em 2.5em; }
blockquote.letter i { font-style: normal; }
b, strong { font-variant: small-caps; font-weight: normal; }  /* Standard Ebooks, CC0 */
.signature { text-align: right; }
.hidden { display: none; }
.author-note { border: 1px solid; padding: 0.5em; }
.radio { color: #3a7; font-family: monospace; }
`
	StyleExampleHTML = `<blockquote class="letter">
  <p>Dear Mina, the <i>Demeter</i> came in <b>last night</b>.</p>
  <p class="signature">J. H.</p>
</blockquote>
<p class="hidden">Title, for screen readers only.</p>
<div class="author-note"><p>Thanks for reading! <span class="radio">Ping.</span></p></div>
`
	// StyleCascadeCSS and the others are a book of every kind of rule the
	// form reads, and of some it passes over: an @import of a stylesheet
	// that is there and of one that is not, order and specificity,
	// !important over a style attribute, a descendant, a child selector and
	// an attribute selector passed over in a list that keeps its other
	// parts, @media print skipped and screen read, a <style> element, a
	// stylesheet linked for print only, and declarations that cannot be
	// read between two that can.
	StyleCascadeCSS = `@import url("more.css");
@import "missing.css";
p { font-weight: bold; }
p { font-weight: normal; }
.quiet { font-style: italic !important; }
div p { color: red; }
div.box > p { color: blue; }
p.note, a[href], .ok { text-transform: uppercase; }
@media print { p { font-size: 3em; } }
@media screen { p.big { font-size: 1.5em; } }
.bad { font-weight: nonsense; font-weight: bold; font-weight: wrong; letter-spacing: 0.1em; }
`
	StyleCascadeMore  = "span { text-decoration: underline; }\n"
	StyleCascadePrint = "p { margin-left: 9em; }\n"
	StyleCascadeHead  = `<style>p.st { text-align: center }</style><link rel="stylesheet" media="print" href="print.css"/>`
	StyleCascadeHTML  = `<div><p class="quiet" style="font-style: normal">One <span>two</span> three.</p></div>
<p class="note big st">Four.</p>
<p class="bad">Five <em class="ok">six</em>.</p>
`
)

// styleFormKind builds a book whose last chapter has html in place of its
// last paragraph, the stylesheets of css (a name beside the chapter, and
// its text) and head at the end of its head, the first stylesheet linked;
// a reader is to give lines for the html.
func styleFormKind(tb testing.TB, css [][2]string, head, html string, lines []Line) Built {
	b := scriptBook(tb, Latin, StyleFormText)
	files := EPUBFiles(tb, b)
	doc := &files[4]
	doc.Content = Replace(tb, doc.Content, "<p>"+StyleFormText+"</p>", html)
	doc.Content = Replace(tb, doc.Content, "</head>", `<link rel="stylesheet" href="`+css[0][0]+`"/>`+head+"</head>")
	dir := path.Dir(doc.Name)
	for _, c := range css {
		files = append(files, Text(path.Join(dir, c[0]), c[1]))
	}
	k := epubOfFiles(tb, b, files)
	k.Lines = append(k.Lines[:len(k.Lines)-1], lines...)
	return k
}

const (
	invisibleText = "soft\u00adhy\u200Bphen\uFEFF and\u0085 C1"
	invisibleRead = "softhyphen and C1"
	bracketsText  = "{{name}} stays, and so does {{emon}} here."
	colourTagText = "<c:red>not red</c:red> at all."
)

// withLastText returns lines with the text of the last one replaced.
func withLastText(lines []Line, text string) []Line {
	lines[len(lines)-1].Text = text
	return lines
}

// brokenSecond is a book whose second section is where the damage goes:
// what is read before it is the first section, the start of the second and
// its title.
func brokenSecond(b Book, f Format) []Line {
	all := b.Lines(f)
	return all[:len(all)-len(b.Sections[1].Paragraphs)]
}

var builders = map[string]func(testing.TB) Built{
	"fb2-plain":             func(tb testing.TB) Built { return asFB2(tb, SampleBook(tb, Latin)) },
	"fb2-nested":            func(tb testing.TB) Built { return asFB2(tb, nestedBook(tb)) },
	"fb2-untitled-sections": func(tb testing.TB) Built { return asFB2(tb, untitledBook(tb)) },
	"fb2-notes":             func(tb testing.TB) Built { return asFB2(tb, notesBook(tb)) },
	"fb2-picture":           func(tb testing.TB) Built { return asFB2(tb, pictureBook(tb)) },
	"fb2-inline-tags": func(tb testing.TB) Built {
		b := scriptBook(tb, Latin, "INLINE")
		k := asFB2(tb, b)
		k.Data = Replace(tb, k.Data, "INLINE",
			`Text <a l:href="#n1" type="note">[1]</a> then H<sub>2</sub>O, <strikethrough>gone</strikethrough> <code>x = 1</code> and <emphasis>two</emphasis> <strong>words</strong>`)
		k.Lines[len(k.Lines)-1] = Line{Kind: ParagraphLine, Text: "Text [1] then H2O, gone x = 1 and two words", Emphasised: []string{"two", "words"}}
		return k
	},
	"fb2-styles": func(tb testing.TB) Built {
		return stylesKind(tb, FB2Format, fb2Styles, fb2StylesRead, []string{"thought loud still", "bold", "slanted gone", "1"})
	},
	"fb2-description": func(tb testing.TB) Built {
		b := SampleBook(tb, Latin)
		b.Authors = []Author{{Nickname: "anon"}, {First: "Jane", Last: "Doe"}, {First: "John", Last: "Roe"}}
		k := asFB2(tb, b)
		k.Data = Replace(tb, k.Data, "<genre>", "<genre></genre><genre>")
		k.Data = Replace(tb, k.Data, "<sequence ", `<sequence number="7"/><sequence `)
		k.Data = Replace(tb, k.Data, "</title-info>",
			`</title-info><src-title-info><sequence name="The Original" number="1"/></src-title-info>`+
				`<publish-info><sequence name="The Publisher's" number="9"/></publish-info>`)
		return k
	},
	"fb2-annotation": func(tb testing.TB) Built {
		b := SampleBook(tb, Latin)
		b.Annotation = []string{"An annotation, which is no text of the book."}
		k := asFB2(tb, b)
		k.Data = Replace(tb, k.Data, "</annotation>", "<empty-line/><section><p>A stray section.</p></section></annotation>")
		return k
	},
	"fb2-entities": func(tb testing.TB) Built {
		k := asFB2(tb, scriptBook(tb, Latin, "ENTITIES"))
		k.Data = Replace(tb, k.Data, "ENTITIES</p>", "a&nbsp;b&mdash;c &laquo;d&raquo;</p><p>&nbsp;</p>")
		k.Lines = append(withLastText(k.Lines, "a\u00a0b—c «d»"), Line{Kind: EmptyLine})
		return k
	},
	"fb2-no-sections": func(tb testing.TB) Built {
		b := untitledBook(tb)
		b.Sections = b.Sections[:1]
		k := asFB2(tb, b)
		k.Data = Replace(tb, Replace(tb, k.Data, "<section>", ""), "</section>", "")
		k.Lines = k.Lines[1:]
		return k
	},
	"fb2-long-paragraph": func(tb testing.TB) Built {
		return asFB2(tb, scriptBook(tb, Latin, strings.TrimSpace(strings.Repeat("word ", 50000))))
	},

	"fb2-cyrillic": func(tb testing.TB) Built { return asFB2(tb, SampleBook(tb, Cyrillic)) },
	"fb2-windows-1251": func(tb testing.TB) Built {
		b := SampleBook(tb, Cyrillic)
		b.Title = "Книга для тестов"
		k := asFB2(tb, b)
		k.Data = FB2In(tb, b, "windows-1251")
		return k
	},
	"fb2-wide":      func(tb testing.TB) Built { return asFB2(tb, SampleBook(tb, Wide)) },
	"fb2-emoji":     func(tb testing.TB) Built { return asFB2(tb, SampleBook(tb, Emoji)) },
	"fb2-combining": func(tb testing.TB) Built { return asFB2(tb, SampleBook(tb, Combining)) },
	"fb2-rtl":       func(tb testing.TB) Built { return asFB2(tb, SampleBook(tb, RightToLeft)) },
	"fb2-invisible": func(tb testing.TB) Built {
		k := asFB2(tb, scriptBook(tb, Latin, invisibleText))
		k.Lines = withLastText(k.Lines, invisibleRead)
		return k
	},
	"fb2-brackets":   func(tb testing.TB) Built { return asFB2(tb, scriptBook(tb, Latin, bracketsText)) },
	"fb2-colour-tag": func(tb testing.TB) Built { return asFB2(tb, scriptBook(tb, Latin, colourTagText)) },

	"fb2-zip":  func(tb testing.TB) Built { return packed(tb, Zipped) },
	"fb2-gzip": func(tb testing.TB) Built { return packed(tb, Gzipped) },
	"fb2-zip-upper-case": func(tb testing.TB) Built {
		k := asFB2(tb, SampleBook(tb, Latin))
		k.Data, k.Name = ZipFiles(tb, []File{{Name: "BOOK.FB2", Content: k.Data}}), "BOOK.ZIP"
		return k
	},
	"fb2-zip-others-first": func(tb testing.TB) Built {
		k := asFB2(tb, SampleBook(tb, Latin))
		k.Data, k.Name = ZipFiles(tb, []File{
			{Name: "readme.txt", Content: []byte("Not the book.")},
			{Name: "cover.png", Content: picturePNG},
			{Name: "book.fb2", Content: k.Data},
		}), "book.zip"
		return k
	},
	"fb2-zip-named-epub": func(tb testing.TB) Built {
		k := packed(tb, Zipped)
		k.Name = "book.epub"
		return k
	},

	"fb2-cut": func(tb testing.TB) Built {
		b := SampleBook(tb, Latin)
		k := asFB2(tb, b)
		k.Data = CutAfter(tb, k.Data, "</section>")
		k.Lines = k.Lines[:1+1+len(b.Sections[0].Paragraphs)]
		k.Err = "unexpected EOF"
		return k
	},
	"fb2-gzip-cut": func(tb testing.TB) Built {
		b := SampleBook(tb, Latin)
		for i := 5; i < 2000; i++ {
			b.Sections[1].Paragraphs = append(b.Sections[1].Paragraphs, Paragraph(tb, Latin, i))
		}
		k := asFB2(tb, b)
		packed := Gzip(tb, k.Data)
		k.Data, k.Name = packed[:len(packed)/2], "book.fb2.gz"
		k.Prefix, k.Err = true, "unexpected EOF"
		return k
	},
	"fb2-cut-mid-character": func(tb testing.TB) Built {
		b := SampleBook(tb, Cyrillic)
		k := asFB2(tb, b)
		// "Ла" ends in the two bytes of "а": the first is kept
		cut := CutAfter(tb, k.Data, "<p>3. Ла")
		k.Data = cut[:len(cut)-1]
		k.Lines, k.Err = brokenSecond(b, FB2Format), "invalid UTF-8"
		return k
	},
	"fb2-wrong-nesting": func(tb testing.TB) Built {
		b := SampleBook(tb, Latin)
		k := asFB2(tb, b)
		k.Data = Replace(tb, k.Data, "<p>3. ", "<p><emphasis>3. ")
		k.Lines, k.Err = brokenSecond(b, FB2Format), "closed by </p>"
		return k
	},
	"fb2-unknown-entity": func(tb testing.TB) Built {
		b := SampleBook(tb, Latin)
		k := asFB2(tb, b)
		k.Data = Replace(tb, k.Data, "<p>3. ", "<p>3. &nosuch; ")
		k.Lines, k.Err = brokenSecond(b, FB2Format), "&nosuch;"
		return k
	},
	"fb2-wrong-encoding": func(tb testing.TB) Built {
		b := SampleBook(tb, Latin)
		b.Sections[1].Paragraphs = []string{Paragraph(tb, Cyrillic, 3), Paragraph(tb, Cyrillic, 4)}
		k := asFB2(tb, b)
		k.Data = Replace(tb, FB2In(tb, b, "windows-1251"), `encoding="windows-1251"`, `encoding="UTF-8"`)
		k.Lines, k.Err = brokenSecond(b, FB2Format), "invalid UTF-8"
		return k
	},
	"fb2-unknown-encoding": func(tb testing.TB) Built {
		return Built{Data: []byte(FB2Text(SampleBook(tb, Latin), "x-no-such-encoding")), Name: "book.fb2", Err: "x-no-such-encoding"}
	},
	"fb2-too-large": tooLargeFB2,
	"fb2-zip-no-book": func(tb testing.TB) Built {
		return Built{Data: ZipFiles(tb, []File{{Name: "readme.txt", Content: []byte("No book here.")}}), Name: "book.zip",
			Err: "the archive holds no .fb2 file and is not an EPUB book"}
	},
	"fb2-not-a-book": func(tb testing.TB) Built {
		return Built{Data: []byte("Just a few words, and no XML.\n"), Name: "book.fb2", Err: "no FB2 text found"}
	},
	"fb2-not-fictionbook": func(tb testing.TB) Built {
		return Built{Data: []byte(`<?xml version="1.0" encoding="UTF-8"?>` + "\n<note><to>Jane</to><body><p>Not a book.</p></body></note>\n"),
			Name: "book.fb2", Err: "no FB2 text found"}
	},
	"fb2-empty-file": func(tb testing.TB) Built {
		return Built{Data: []byte{}, Name: "book.fb2", Err: "no FB2 text found"}
	},

	"epub-plain":             func(tb testing.TB) Built { return asEPUB(tb, SampleBook(tb, Latin)) },
	"epub-nested":            func(tb testing.TB) Built { return asEPUB(tb, nestedBook(tb)) },
	"epub-untitled-sections": func(tb testing.TB) Built { return asEPUB(tb, untitledBook(tb)) },
	"epub-notes":             func(tb testing.TB) Built { return asEPUB(tb, notesBook(tb)) },
	"epub-lists": func(tb testing.TB) Built {
		b := SampleBook(tb, Latin)
		b.Sections[1].Paragraphs = slices.Concat([]string{listsBefore}, listsItems, []string{listsAfter})
		files := EPUBFiles(tb, b)
		var paragraphs strings.Builder
		for _, p := range listsItems {
			paragraphs.WriteString("<p>" + p + "</p>\n")
		}
		files[4].Content = Replace(tb, files[4].Content, paragraphs.String(), listsHTML)
		return epubOfFiles(tb, b, files)
	},
	"epub-picture": func(tb testing.TB) Built {
		b := pictureBook(tb)
		files := EPUBFiles(tb, b)
		files[2].Content = Replace(tb, files[2].Content, "<spine>\n", "<spine>\n    <itemref idref=\"pic\"/>\n")
		return epubOfFiles(tb, b, files)
	},
	"epub-toc": func(tb testing.TB) Built {
		b := nestedBook(tb)
		b.TOC = true
		return asEPUB(tb, b)
	},
	"epub-styles": func(tb testing.TB) Built {
		return stylesKind(tb, EPUBFormat, epubStyles, epubStylesRead, []string{"em b in em", "i", "strong", "i in code"})
	},
	"epub-style-example": func(tb testing.TB) Built {
		return styleFormKind(tb, [][2]string{{"example.css", StyleExampleCSS}}, "", StyleExampleHTML, []Line{
			{Kind: ParagraphLine, Text: "Dear Mina, the Demeter came in last night.", Emphasised: []string{"Demeter", "last night"}},
			{Kind: ParagraphLine, Text: "J. H."},
			{Kind: ParagraphLine, Text: "Title, for screen readers only."},
			{Kind: ParagraphLine, Text: "Thanks for reading! Ping."},
		})
	},
	"epub-style-cascade": func(tb testing.TB) Built {
		return styleFormKind(tb, [][2]string{{"cascade.css", StyleCascadeCSS}, {"more.css", StyleCascadeMore}, {"print.css", StyleCascadePrint}},
			StyleCascadeHead, StyleCascadeHTML, []Line{
				{Kind: ParagraphLine, Text: "One two three."},
				{Kind: ParagraphLine, Text: "Four."},
				{Kind: ParagraphLine, Text: "Five six.", Emphasised: []string{"six"}},
			})
	},
	"epub-style-looks": func(tb testing.TB) Built {
		return styleFormKind(tb, [][2]string{{"looks.css", StyleLooksCSS}}, "", StyleLooksHTML, []Line{
			{Kind: ParagraphLine, Text: "A marked and a gone word."},
			{Kind: ParagraphLine, Text: "All both here."},
			{Kind: ParagraphLine, Text: "Slanted upright again.", Emphasised: []string{"upright"}},
			{Kind: ParagraphLine, Text: "loud straße, QUIET, two words, fixed."},
		})
	},
	"epub-series-epub3": func(tb testing.TB) Built {
		b := SampleBook(tb, Latin)
		files := EPUBFiles(tb, b)
		opf := Replace(tb, files[2].Content, `version="2.0"`, `version="3.0"`)
		opf = Replace(tb, opf, `<meta name="calibre:series" content="Test Series"/>`,
			`<meta property="belongs-to-collection" id="c1">Test Series</meta>`+
				`<meta refines="#c1" property="collection-type">series</meta>`+
				`<meta refines="#c1" property="group-position">2</meta>`)
		files[2].Content = Replace(tb, opf, `<meta name="calibre:series_index" content="2"/>`, "")
		return epubOfFiles(tb, b, files)
	},
	"epub-sloppy-html": func(tb testing.TB) Built {
		b := SampleBook(tb, Latin)
		files := EPUBFiles(tb, b)
		files[4].Content = []byte("<html><head><title>Two</title></head><body>\n<h1>Chapter Two</h1>\n<p>" +
			b.Sections[1].Paragraphs[0] + "\n<p>" + b.Sections[1].Paragraphs[1] + "\n</div></body>")
		return epubOfFiles(tb, b, files)
	},
	"epub-all-non-linear": func(tb testing.TB) Built {
		b := SampleBook(tb, Latin)
		files := EPUBFiles(tb, b)
		for _, id := range []string{"ch1", "ch2"} {
			files[2].Content = Replace(tb, files[2].Content, `<itemref idref="`+id+`"/>`, `<itemref idref="`+id+`" linear="no"/>`)
		}
		return epubOfFiles(tb, b, files)
	},

	"epub-cyrillic":  func(tb testing.TB) Built { return asEPUB(tb, SampleBook(tb, Cyrillic)) },
	"epub-wide":      func(tb testing.TB) Built { return asEPUB(tb, SampleBook(tb, Wide)) },
	"epub-emoji":     func(tb testing.TB) Built { return asEPUB(tb, SampleBook(tb, Emoji)) },
	"epub-combining": func(tb testing.TB) Built { return asEPUB(tb, SampleBook(tb, Combining)) },
	"epub-rtl":       func(tb testing.TB) Built { return asEPUB(tb, SampleBook(tb, RightToLeft)) },
	"epub-invisible": func(tb testing.TB) Built {
		k := asEPUB(tb, scriptBook(tb, Latin, invisibleText))
		k.Lines = withLastText(k.Lines, invisibleRead)
		return k
	},
	"epub-brackets":   func(tb testing.TB) Built { return asEPUB(tb, scriptBook(tb, Latin, bracketsText)) },
	"epub-colour-tag": func(tb testing.TB) Built { return asEPUB(tb, scriptBook(tb, Latin, colourTagText)) },
	"epub-windows-1252": func(tb testing.TB) Built {
		b := scriptBook(tb, Latin, "Café crème")
		files := EPUBFiles(tb, b)
		doc := Replace(tb, files[4].Content, `<?xml version="1.0" encoding="UTF-8"?>`+"\n", "")
		files[4].Content = Replace(tb, Replace(tb, doc, "é", "\xe9"), "è", "\xe8")
		return epubOfFiles(tb, b, files)
	},
	"epub-utf16": func(tb testing.TB) Built {
		b := SampleBook(tb, Cyrillic)
		files := EPUBFiles(tb, b)
		files[3].Content = utf16LE(Replace(tb, files[3].Content, `encoding="UTF-8"`, `encoding="UTF-16"`))
		return epubOfFiles(tb, b, files)
	},

	"epub-no-mimetype": func(tb testing.TB) Built {
		b := SampleBook(tb, Latin)
		return epubOfFiles(tb, b, EPUBFiles(tb, b)[1:])
	},
	"epub-mimetype-deflated": func(tb testing.TB) Built {
		b := SampleBook(tb, Latin)
		files := EPUBFiles(tb, b)
		files[0].Stored = false
		files[0], files[1] = files[1], files[0]
		return epubOfFiles(tb, b, files)
	},
	"epub-no-container": func(tb testing.TB) Built {
		b := SampleBook(tb, Latin)
		files := EPUBFiles(tb, b)
		return epubOfFiles(tb, b, slices.Delete(files, 1, 2))
	},
	"epub-name-case": func(tb testing.TB) Built {
		b := SampleBook(tb, Latin)
		files := EPUBFiles(tb, b)
		files[2].Content = Replace(tb, Replace(tb, files[2].Content, `href="ch1.xhtml"`, `href="CH1.XHTML"`), `href="ch2.xhtml"`, `href="Ch2.Xhtml"`)
		return epubOfFiles(tb, b, files)
	},
	"epub-backslash-names": func(tb testing.TB) Built {
		b := SampleBook(tb, Latin)
		files := EPUBFiles(tb, b)
		for i := range files {
			files[i].Name = strings.ReplaceAll(files[i].Name, "/", `\`)
		}
		return epubOfFiles(tb, b, files)
	},

	"epub-cut": func(tb testing.TB) Built {
		data := EPUB(tb, SampleBook(tb, Latin))
		return Built{Data: data[:len(data)*6/10], Name: "book.epub", Err: "not a valid zip file"}
	},
	"epub-cut-document": func(tb testing.TB) Built {
		b := SampleBook(tb, Latin)
		return Built{Data: zipCutEntry(tb, EPUBFiles(tb, b), 4), Name: "book.epub", Info: b.Info(),
			Lines: b.Lines(EPUBFormat)[:1+1+len(b.Sections[0].Paragraphs)], Err: "ch2.xhtml: unexpected EOF"}
	},
	"epub-missing-document": func(tb testing.TB) Built {
		b := SampleBook(tb, Latin)
		k := epubOfFiles(tb, b, slices.Delete(EPUBFiles(tb, b), 3, 4))
		k.Lines, k.Err = k.Lines[1+1+len(b.Sections[0].Paragraphs):], "lacks the document ch1.xhtml"
		return k
	},
	"epub-damaged-document": func(tb testing.TB) Built {
		b := SampleBook(tb, Latin)
		files := EPUBFiles(tb, b)
		files[3].Stored = true
		k := epubOfFiles(tb, b, files)
		// one letter of the first paragraph, which the archive stores as
		// it is, changed: its checksum fails
		k.Data = Replace(tb, k.Data, "1. The lamp", "1. The lump")
		k.Lines, k.Err = k.Lines[1+1+len(b.Sections[0].Paragraphs):], "checksum error"
		return k
	},
	"epub-document-too-large": func(tb testing.TB) Built {
		b := SampleBook(tb, Latin)
		files := EPUBFiles(tb, b)
		// 32 MiB and a little of one letter, which deflate packs into
		// some 33 KB. Written once, into a buffer of its size: a string
		// of it is copied on every concatenation and conversion (#160).
		head, tail, _ := strings.Cut(XHTML("Large", "<p>LARGE</p>\n"), "LARGE")
		doc := make([]byte, len(head)+32<<20+len(tail))
		copy(doc, head)
		copy(doc[len(doc)-len(tail):], tail)
		letters := doc[len(head) : len(doc)-len(tail)]
		letters[0] = 'a'
		for done := 1; done < len(letters); done *= 2 {
			copy(letters[done:], letters[:done])
		}
		files[4].Content = doc
		k := epubOfFiles(tb, b, files)
		k.Lines, k.Err = k.Lines[:1+1+len(b.Sections[0].Paragraphs)], "too large"
		return k
	},
	"epub-cut-package": func(tb testing.TB) Built {
		b := SampleBook(tb, Latin)
		files := EPUBFiles(tb, b)
		files[2].Content = CutAfter(tb, files[2].Content, "</dc:title>")
		return Built{Data: ZipFiles(tb, files), Name: "book.epub", Err: "content.opf"}
	},
	"epub-no-package": func(tb testing.TB) Built {
		b := SampleBook(tb, Latin)
		return Built{Data: ZipFiles(tb, slices.Delete(EPUBFiles(tb, b), 2, 3)), Name: "book.epub", Err: "the EPUB has no package file"}
	},
	"epub-no-spine": func(tb testing.TB) Built {
		b := SampleBook(tb, Latin)
		files := EPUBFiles(tb, b)
		opf := string(files[2].Content)
		start, end := strings.Index(opf, "<spine>")+len("<spine>"), strings.Index(opf, "</spine>")
		files[2].Content = []byte(opf[:start] + "\n  " + opf[end:])
		return Built{Data: ZipFiles(tb, files), Name: "book.epub", Err: "the EPUB names no documents to read"}
	},
	"epub-drm": func(tb testing.TB) Built {
		b := SampleBook(tb, Latin)
		files := append(EPUBFiles(tb, b), File{Name: "META-INF/encryption.xml", Content: []byte(`<?xml version="1.0" encoding="UTF-8"?>
<encryption xmlns="urn:oasis:names:tc:opendocument:xmlns:container" xmlns:enc="http://www.w3.org/2001/04/xmlenc#">
  <enc:EncryptedData>
    <enc:EncryptionMethod Algorithm="http://www.w3.org/2001/04/xmlenc#aes128-cbc"/>
    <enc:CipherData><enc:CipherReference URI="OEBPS/ch1.xhtml"/></enc:CipherData>
  </enc:EncryptedData>
</encryption>
`)})
		return Built{Data: ZipFiles(tb, files), Name: "book.epub", Err: "protected with DRM"}
	},
	"epub-no-text": func(tb testing.TB) Built {
		b := Book{Title: "Pictures Only", Sections: []Section{{Paragraphs: []string{Picture}}}}
		return Built{Data: EPUB(tb, b), Name: "book.epub", Err: "no EPUB text found"}
	},
}

// packed returns the sample book packed as p.
func packed(tb testing.TB, p Packing) Built {
	tb.Helper()
	k := asFB2(tb, SampleBook(tb, Latin))
	k.Data, k.Name = Pack(tb, k.Data, p)
	return k
}

// utf16LE returns text in UTF-16, little endian, after a byte order mark.
func utf16LE(text []byte) []byte {
	out := []byte{0xff, 0xfe}
	for _, u := range utf16.Encode([]rune(string(text))) {
		out = append(out, byte(u), byte(u>>8))
	}
	return out
}

// zipCutEntry returns ZipFiles of files with the compressed bytes of the
// file at cut, which is not stored, cut off half way: the zip directory,
// the file's checksum and its unpacked size say it is whole, and its
// stream ends early, as a file damaged inside an archive that is not.
func zipCutEntry(tb testing.TB, files []File, cut int) []byte {
	tb.Helper()
	whole := ZipFiles(tb, files)
	r, err := zip.NewReader(bytes.NewReader(whole), int64(len(whole)))
	if err != nil {
		tb.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i, f := range r.File {
		if i != cut {
			if err := zw.Copy(f); err != nil {
				tb.Fatal(err)
			}
			continue
		}
		raw, err := f.OpenRaw()
		if err != nil {
			tb.Fatal(err)
		}
		packed, err := io.ReadAll(raw)
		if err != nil {
			tb.Fatal(err)
		}
		header := f.FileHeader
		header.CompressedSize64 = uint64(len(packed) / 2)
		w, err := zw.CreateRaw(&header)
		if err != nil {
			tb.Fatal(err)
		}
		if _, err := w.Write(packed[:len(packed)/2]); err != nil {
			tb.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		tb.Fatal(err)
	}
	return buf.Bytes()
}

// tooLargeFB2 builds a gzipped FB2 book of more than 256 MiB unpacked.
func tooLargeFB2(tb testing.TB) Built {
	tb.Helper()
	k := FB2OfSize(tb, 257<<20)
	k.Err = "too large"
	return k
}

// FB2OfSize builds a gzipped FB2 book of exactly size bytes unpacked, for
// a test of the limit on the size of a book that is read: a book of one
// section, then, after its body, empty elements with 64 KiB of spaces
// between them and spaces until the size. The parser keeps nothing of them
// and gets through them in a few tokens each. Info and Lines are those of
// the section.
//
// The filler is compressed once and its deflate blocks repeated: a block
// that a fresh compressor writes and flushes refers to nothing before it
// and ends on a byte, so copies of it in a row are a valid stream of
// their own (RFC 1951), and compressing 257 MiB, 4 s under -race, is not
// needed. The gzip frame around them is written here (RFC 1952).
func FB2OfSize(tb testing.TB, size int) Built {
	tb.Helper()
	b := SampleBook(tb, Latin)
	b.Sections = b.Sections[:1]
	text := FB2Text(b, "UTF-8")
	head, end := []byte(text[:strings.LastIndex(text, "</FictionBook>")]), "</FictionBook>\n"
	filler := []byte("<filler/>" + strings.Repeat(" ", 64<<10))
	fill := size - len(head) - len(end)
	if fill < 0 {
		tb.Fatalf("FB2OfSize: %d bytes is smaller than the book", size)
	}
	copies := fill / len(filler)
	tail := []byte(strings.Repeat(" ", fill%len(filler)) + end)

	// deflated returns data as deflate blocks, the last one final or not.
	deflated := func(data []byte, final bool) []byte {
		var buf bytes.Buffer
		fw, err := flate.NewWriter(&buf, flate.BestSpeed)
		if err != nil {
			tb.Fatal(err)
		}
		if _, err := fw.Write(data); err != nil {
			tb.Fatal(err)
		}
		if final {
			err = fw.Close()
		} else {
			err = fw.Flush()
		}
		if err != nil {
			tb.Fatal(err)
		}
		return buf.Bytes()
	}

	// header: magic, deflate, no flags, no time, no extra flags, unknown OS
	out := []byte{0x1f, 0x8b, 8, 0, 0, 0, 0, 0, 0, 255}
	out = append(out, deflated(head, false)...)
	out = append(out, bytes.Repeat(deflated(filler, false), copies)...)
	out = append(out, deflated(tail, true)...)

	crc := crc32.ChecksumIEEE(head)
	for range copies {
		crc = crc32.Update(crc, crc32.IEEETable, filler)
	}
	crc = crc32.Update(crc, crc32.IEEETable, tail)
	out = binary.LittleEndian.AppendUint32(out, crc)
	out = binary.LittleEndian.AppendUint32(out, uint32(size))

	return Built{Data: out, Name: "book.fb2.gz", Info: b.Info(), Lines: b.Lines(FB2Format)}
}

// String returns the kind as a line of the list.
func (k Kind) String() string {
	return fmt.Sprintf("%-24s %-4s %-10s %-7s %s [%s]", k.Name, k.Format, k.Group, k.Outcome, k.What, k.From)
}

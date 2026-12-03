// Package fb2text reads FB2 books and formats their text for a given width.
//
// The code was written by Vladimir Markelov and is taken from
// github.com/VladimirMarkelov/fb2text at commit 9be8135c4d78 (2019-01-31),
// the last one published there. It is kept in this repository, under its
// original MIT licence (see the LICENSE file in this directory), so that it
// can be tested and changed together with the reader.
//
// Since then it reports errors instead of panicking, reads gzip files, and
// uses only the standard library besides the charset decoder. It hands the
// text to the formatter as lines with a kind (Line) instead of text with
// marks in it, and it no longer reads a book exactly as the original did:
// spaces around a tag and at the ends of a line, tags without text, what
// stands outside a body, and which author, genre and sequence describe a
// book are read differently, each on purpose (ParseBook and BookInfo say
// how). For a book with none of that the text is still the same. The files
// in testdata show what is produced today; a change to them is a change to
// what a reader sees.
//
// # The parser hands on what the book says
//
// A parser makes no choice about what is shown: whoever shows the book does
// (#195). Everything the book says about its text reaches the caller beside
// the text of a Line, never in it: the kind of each mark (Line.Marks), every
// link with its address and where it lands inside the book (Line.Links),
// what block a line came from and whether a line break ended it
// (Line.Block, Line.Break), that a line is a note (Line.Note), where a
// picture stood (Line.Pictures), and whether it lies in a box (Line.Box).
// A caller that wants less asks for less, as
// WithoutBoxes does; FormatBook reads none of it but the boxes, so a book
// looks as it did. The next person to add a tag hands it on the same way,
// or adds it to the list below with the reason.
//
// In FB2, <emphasis> is Emphasised, <strong> Strong, <strikethrough>
// Struck, <code> Code, <sub> Subscript, <sup> Superscript, and <style>
// Styled with its name. An <a> is a Link, with its l:href, type="note" as
// Note, and an address "#id" landing on the element with that id. <v> is a
// VerseBlock, <subtitle> a SubtitleBlock, a <p> of a <cite> a CiteBlock,
// <text-author> outside an epigraph an AuthorBlock, <td> and <th> a
// TableBlock. A line of a <section> with an id in a <body name="notes"> (or
// "comments") has that id as its Note.
//
// An <image> of a body, inside a paragraph or between paragraphs, is a
// Picture: its l:href as Ref ("#cover.jpg", the id of a <binary>), its alt
// and title, and the <a> it stands in. Its place is that of Picture.Place:
// in the line after text, else before the next line, and after the last
// line at the end of the book. A picture in a book with no line at all is
// lost with the book's text.
//
// What is not handed on, and why:
//
//   - <binary>, the picture data: bytes the text cannot name. A picture's
//     Ref is the id of its <binary> as the book gives it; nothing checks
//     that the book has one.
//   - The cover page and any other <image> of the description, which is
//     not the text of the book (see below).
//   - The description beyond BookInfo (annotation, keywords, date, cover
//     page, translator, document-info, publish-info, custom-info): it is
//     not the text of the book, and no caller asks for it.
//   - The structure of a <poem>, <stanza> and <table> beyond the block of
//     each line, a <date> in a poem (a Paragraph), and xml:lang: no caller
//     asks for them, and each would be a field on every line.
//   - That a title is that of a <poem> or a <stanza>: it is a Title line,
//     as a section's title is, and only a section's title is in the table
//     of contents. No caller asks to tell them apart.
//   - That a paragraph is part of the <annotation> of a section: it is a
//     Paragraph with no block of its own. No caller asks for it; it would
//     be a block kind to add the way the others were.
//   - The id of an element, except as where a link lands: a field on every
//     line for the few a link names.
//   - White space is squeezed and Invisible characters are left out: that
//     is what XML says white space is, not a choice of display.
package fb2text

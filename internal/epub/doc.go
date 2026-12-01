// Package epub reads EPUB books (versions 2 and 3) and returns what the FB2
// parser returns: the description of the book and its text as the lines of
// package fb2text (fb2text.Line), which fb2text.FormatBook turns into text of
// a given width. Nothing after the parser knows which format a book was in.
//
// # How a book is read
//
// An EPUB is a zip archive. META-INF/container.xml names the package file
// (OPF). The package file holds the metadata, the manifest (which file has
// which id) and the spine (the ids in reading order). Only the documents of
// the spine are read, in that order; items marked linear="no" are skipped.
//
// A file is an EPUB if it is a zip archive that holds META-INF/container.xml,
// or whose first entry is "mimetype" with the content application/epub+zip.
// The name of the file plays no part.
//
// # The description
//
//   - Title: the dc:title that an EPUB 3 book marks as its main title
//     (title-type), otherwise the first one.
//   - FirstName, LastName: from the first dc:creator with the role "aut",
//     otherwise the first without a role, otherwise the first. The sort name
//     (file-as, as an attribute or as an EPUB 3 refinement) is used if it has
//     the form "Last, First"; of a sort name for several authors, joined with
//     " & " or ";", the first is taken. Without a sort name the name is split
//     at its last space, and a name written "Last, First" at its comma. A
//     single word is a last name.
//   - Language: the first dc:language. Genre: the first dc:subject.
//   - Sequence: an EPUB 3 belongs-to-collection of the type "series",
//     otherwise calibre:series, otherwise the first belongs-to-collection
//     that has no type. A collection of the type "set" is not a series.
//   - SequenceNumber: from the same place as the name, so that it is the
//     number of the book in that series: the group-position that refines
//     the collection, or calibre:series_index beside calibre:series. It is
//     kept as the book gives it ("2", or "1.5" from calibre).
//
// # The text
//
// The spine documents are XHTML, in practice often sloppy HTML. They are read
// with the tokenizer of golang.org/x/net/html, which accepts anything, and
// not with its tree builder: the tokenizer tells <a id="x"/> from <a id="x">,
// which XHTML needs and the HTML tree builder ignores, and no tree means no
// recursion, however deep the elements are nested. The encoding is taken from
// a byte order mark, the XML declaration or a meta tag, in that order;
// without any of them the text is UTF-8 if it is valid UTF-8 and
// windows-1252 otherwise.
//
// What the elements become:
//
//   - Every spine document that has any text starts a section
//     (fb2text.SectionStart). A document without text, such as a cover page
//     that only shows a picture, leaves nothing at all.
//   - h1 to h6 are title lines (fb2text.Title). A heading that is not at
//     the beginning of its document starts a section of its own first, so
//     that chapters that share a file are set apart like chapters in files
//     of their own. Headings that follow each other are one title.
//   - Block elements end the line collected so far, and their text is a
//     paragraph: p, div, blockquote, li, dt, dd, table rows, section, article
//     and the like. Blocks may be nested: text that stands directly in a
//     block, before or after a block inside it, is a paragraph of its own. An
//     element without text gives no line.
//   - br ends the line. hr is an empty line (fb2text.EmptyLine), and so are
//     a br that follows a br and a paragraph that holds nothing but
//     non-breaking spaces. There is never more than one empty line in a row,
//     and none at the beginning or the end of a section.
//   - em, i, strong and b are emphasis: their text is listed in the Emphasis
//     of its line, without the white space around it. Emphasis that goes on
//     over several lines is noted in each of them, and emphasis inside
//     emphasis is one emphasised part.
//   - li starts with a marker: "- " in ul, the number and a dot in ol (the
//     start attribute is honoured). Nested lists are not indented.
//   - A table row is one paragraph, its cells separated by " | ". A cell
//     that holds blocks is split into the paragraphs of these blocks.
//   - pre keeps its lines and its spaces; a tab is four spaces.
//   - An element is an epigraph (fb2text.Epigraph) if one of its classes or
//     one of the words of its epub:type is "epigraph" or begins or ends with
//     it ("epigraph-text", "chapter-epigraph"), unless it is in a nav
//     element. Inside it, footer, cite at the beginning of a line, and
//     elements whose class or epub:type contains "attribution", "author" or
//     "source" are its author (fb2text.EpigraphAuthor). A blockquote that is
//     not marked so is ordinary paragraphs: in most books it is a letter or
//     a long quotation, which would read badly pushed to the right edge.
//   - q puts its text in straight quotation marks.
//   - a, span, sub, sup, code and every other inline or unknown element keep
//     their text in place.
//   - head, title, script, style, svg, math, images, audio, video, object,
//     iframe, form controls, and anything with the attribute hidden or the
//     style display:none leave nothing. So do page break markers
//     (epub:type="pagebreak") and the page-list and landmarks of a
//     navigation document.
//
// White space is treated as in HTML: any run of spaces, tabs and line breaks
// is one space, also across the borders of inline elements ("<em>a</em>
// <strong>b</strong>" keeps its space), and there is none at the beginning
// or the end of a paragraph. A non-breaking space inside a paragraph stays
// what it is. Soft hyphens, zero-width spaces and control characters are
// removed. Nothing else is: whatever characters the text of a book consists
// of, curly brackets included, is its text.
//
// An EPUB 3 navigation document is not read as such: the table of contents
// as navigation is another matter. If it is in the spine it is a document
// like any other and its table of contents is a list in the text, as a
// contents page of an EPUB 2 book is.
//
// # Errors
//
//   - ErrNotEPUB: the file is not a zip archive or not an EPUB.
//   - ErrNoPackage: there is no package file.
//   - ErrNoSpine: the package file names nothing to read.
//   - ErrDRM: META-INF/encryption.xml says that documents of the spine are
//     encrypted. Obfuscated fonts alone are not DRM.
//   - *fb2text.DamagedError, the same type the FB2 parser returns: the
//     package file cannot be read to its end (the description read so far
//     comes with it), or a document of the spine is missing (it wraps a
//     *MissingFileError), cannot be unpacked or is too large. In the second
//     case the other documents are still read and returned together with the
//     error for the first document that failed, so that a caller can show
//     what there is.
//
// # What is tolerated
//
// Books in circulation are often made carelessly. These faults are accepted
// silently, because reading on does no harm:
//
//   - no mimetype file, or a wrong one, as long as container.xml is there;
//     no container.xml, or one that names no existing file, as long as the
//     archive holds a file with the extension .opf;
//   - names in container.xml and the manifest that differ from the names in
//     the archive in the case of letters, that use backslashes, that begin
//     with "/" or "./", that are percent-encoded or not, that have a
//     fragment, or that are relative to the root of the archive instead of
//     the directory of the package file;
//   - byte order marks, UTF-16, and other encodings in every file;
//   - XML in the package file that is not well-formed in ways the lenient
//     mode of the XML decoder accepts, and HTML entities in it;
//   - spine items that name no manifest item, are named twice, or are
//     pictures: they are skipped; a spine in which everything is
//     linear="no": it is read anyway;
//   - any HTML: missing end tags, wrong nesting, end tags without a start.
//
// # Limits
//
// Nothing is unpacked to disk. To stay safe with archives that unpack to far
// more than their size, a package file of more than 16 MiB, a document of
// more than 32 MiB and a book of more than 256 MiB of documents are treated
// as damaged.
//
// # Not supported
//
// Images, style sheets (other than display:none in a style attribute),
// fonts, tables as tables, ruby annotations as such, footnotes as pop-ups,
// the table of contents as navigation, fixed-layout books, and books with
// DRM.
package epub

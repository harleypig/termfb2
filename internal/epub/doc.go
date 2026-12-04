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
// In each, white space is squeezed and the characters the text leaves out
// (soft hyphens, zero-width spaces, control characters) are left out, as
// the FB2 reader does with its description.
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
//     that only shows a picture, leaves no line; its picture goes on to the
//     next line of the book (Pictures, below).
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
//     emphasis is one emphasised part. Each is also a mark of its own kind
//     (see below).
//   - li starts with a marker: "- " in ul, the number and a dot in ol (the
//     start attribute is honoured). Nested lists are not indented.
//   - A table row is one paragraph, its cells separated by " | ". A cell
//     that holds blocks is split into the paragraphs of these blocks; a
//     cell after one with text that begins a line so begins it with "| ".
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
//   - img leaves no text (it is a picture, below). head, title, script,
//     style, svg (but for a picture in it), math, audio, video, object,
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
// # The parser hands on what the book says
//
// The rule of package fb2text holds here (#195): no choice about what is
// shown is made in the parser, and what the book says about its text is
// handed on beside it, in the fields of fb2text.Line.
//
//   - Marks: em is Emphasised, i Italic, strong Strong, b Bold, u
//     Underlined, s and strike Struck, del Deleted, ins Inserted; code, tt,
//     kbd and samp are Code (all computer text, all fixed-width); sub,
//     sup, cite, small and mark are Subscript, Superscript, Cited, Small and
//     Highlighted. A mark over a line break is noted in each line.
//   - Links: every a with an href, its address as the book gives it,
//     epub:type="noteref" or role="doc-noteref" as Note. An address with a
//     scheme leads out of the book; any other that names a document of the
//     reading order lands on the element with the id of its fragment, or
//     on the document's first line; with a fragment that is in no element
//     of it, the link says so (Fallback). Every id of every document is
//     found for this while the book is read; no line holds ids.
//   - Block: blockquote, li, pre, a table row, figcaption and caption.
//     Break: a line ended by br, or by a line break in pre.
//   - Note: a line inside an element with an id whose epub:type has the
//     word footnote, endnote, rearnote or note, or whose role is
//     doc-footnote or doc-endnote.
//   - Pictures: an img, with its src as Ref and its alt and title, and an
//     image in an svg, with its href (or xlink:href) as Ref, as a cover
//     page often holds; each with the a it stands in, which lands as a
//     link does. Its place is that of fb2text.Picture.Place: in the line
//     after text, else before the next line of the book, also past an
//     empty line that is dropped and past a document without lines, and
//     after the last line at the end of the book. A Ref that names a file
//     of the archive (relative to its document, percent-encoded or not, in
//     any letter case, with a query or not) is that file's name in the
//     archive, so a picture carried into another document is still found;
//     one with a scheme (data:, https:) or naming no file is as the book
//     gives it, relative to its own document even when it is carried on:
//     it names nothing in the archive from any document. A hidden
//     img, or one in skipped content, is not a picture.
//
// What is not handed on, and why:
//
//   - A picture's bytes: no text the parser can name, and found in the
//     archive by its Ref. A picture in a book with no line at all is lost
//     with the book's text.
//   - The rest of an svg (its drawing, its title, the text it draws, also
//     in an svg that holds no picture), srcset and the sources of a picture
//     element, and a picture shown by object, embed or CSS: one reference
//     per picture is what a caller can use; the rest is drawing or styling.
//   - A link with no text of its own and no picture in it that stands where
//     no line has text yet: it has no place in a line. A link around a
//     picture is carried by the picture, and a link without text inside a
//     line is handed on.
//   - A mark inside 16 open marks of which one is of its own kind, and a
//     link inside 16 open links: its text stays, the mark or link is not
//     handed on. A mark of a kind not open yet is handed on at any depth,
//     so every kind on a part of the text reaches the caller; what is lost
//     is only a mark nested in one of its kind, whose text that one marks
//     already. A mark open over a line break is noted again in every line,
//     so nesting without bound costs its depth times the lines: a book of
//     40 KB nesting 4,000 marks over 4,000 line breaks took a gigabyte. No
//     book meant to be read nests so deep.
//   - What a stylesheet says beyond a box's border is handed on only by
//     ParseStyles, as the normal form of the book's styles (form.go,
//     #190), which nothing the reader shows reads yet. Not carried in it:
//     font files (@font-face), pictures a stylesheet draws (url()), text
//     a stylesheet adds (::before, ::after), and what selectors other than
//     elements, classes and their descendants say (an id, a child or
//     sibling, an attribute, a pseudo-class), which are counted as passed
//     over. A property outside the form is carried as its name and value.
//   - var, dfn, abbr and its title, big, bdi, bdo, font, ruby as such, lang
//     and dir: no caller asks for them yet; each is a kind of mark or a
//     field to add the way the others were. Of a ruby, the text of rt stays
//     in the line after the text it stands over, and rp (the brackets a
//     reader that shows no ruby puts around it) is left out.
//   - The heading level of a title line (kept for the table of contents
//     only), and that an empty line was an hr.
//   - A list item's marker, the " | " between table cells and the quotation
//     marks of q are written into the text. These are display choices made
//     in the parser; taking them out changes Text, and with it every saved
//     place and fingerprint in such a line, so it waits for an issue that
//     moves the places with it.
//   - What skipTags and hidden elements hold (script, math, audio, video,
//     object, iframe, canvas, map, template, noscript, noembed, noframes,
//     form controls, page break markers, a navigation document's page list
//     and landmarks): no text the parser can name, or text the book itself
//     does not show. A page break marker is the page number of a print
//     edition; carrying it would be a field on every line for a number no
//     caller asks for: a string is 16 bytes a line, 1.6 MB of the 102,003
//     lines of the large book BenchmarkParseLargeBook reads.
//   - Documents outside the reading order, and linear="no" ones while
//     linear ones exist.
//   - The playOrder of an NCX file's entries: the order of the entries in
//     the file is the order of the table (ParseBookContents). By the NCX
//     specification (ANSI/NISO Z39.86-2005, 8.4.3) playOrder is where an
//     entry's target stands in the reading order, numbered with the page
//     list's; it says nothing about the table that the target itself does
//     not, and every entry lands where its src leads. Sorting by it would
//     take a nested entry away from the entry it is inside where the two
//     disagree.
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
//     fragment or a query ("style.css?v=2"; a file whose name holds the
//     "?" is found first), or that are relative to the root of the archive
//     instead of the directory of the package file; so are references in
//     the documents, to a stylesheet, a picture or another document;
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
// as damaged. A stylesheet of more than 1 MiB is not read, nor are the
// stylesheets of a book past 16 MiB together: the one that would go past
// it and every one after it make no box, and the book is not damaged.
//
// # Not supported
//
// Showing pictures, style sheets (other than display:none in a style
// attribute), fonts, tables as tables, ruby annotations as such, footnotes
// as pop-ups, the table of contents as navigation, fixed-layout books, and
// books with DRM.
package epub

package epub

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"net/url"
	"os"
	"path"
	"strings"

	"golang.org/x/net/html"

	"github.com/harleypig/termreader/internal/fb2text"
)

// The table of contents of an EPUB (issue #166). A book carries its own in
// a navigation document (EPUB 3) or an NCX file (EPUB 2), and many carry
// both. The navigation document is taken if any of its entries can be found
// in the text, else the NCX file; failing both, the headings of the text
// make the table.

// ParseBookContents is ParseBook with the text, and returns the table of
// contents of the book as well: the entries of its navigation document, or
// of its NCX file, that point at a document of the text, or the headings of
// the text if no entry of either does; the headings of a navigation
// document in the spine are not among them, as they are the table's own
// ("Contents"). The table is in the order of the
// book's own; an entry is one deeper than the nearest entry around it that
// is kept.
//
// An entry that points at a document of the text points at its first line,
// and one with a fragment ("chapter.xhtml#part2") at the first character
// of the element with that id; a fragment that is in no element of the
// document points at the document. An entry that points at nothing of the
// text - a file that is not in the reading order, or has no text, as a
// cover picture - or has no title, is left out, and the entries inside it
// are nested in the entry around it. A table file that cannot be read gives
// no entries.
//
// A book without any of these has no table. With a *fb2text.DamagedError
// the table is made of what was read.
func ParseBookContents(fileName string) (fb2text.BookInfo, []fb2text.Line, []fb2text.ContentsEntry, error) {
	file, err := os.Open(fileName)
	if err != nil {
		return fb2text.BookInfo{}, nil, nil, err
	}
	defer file.Close()

	stat, err := file.Stat()
	if err != nil {
		return fb2text.BookInfo{}, nil, nil, err
	}

	return ParseContents(file, stat.Size())
}

// ParseContents is ParseBookContents for an EPUB that is not a file by
// itself.
func ParseContents(r io.ReaderAt, size int64) (fb2text.BookInfo, []fb2text.Line, []fb2text.ContentsEntry, error) {
	toc := &contents{}
	info, lines, err := readBook(r, size, true, toc, true)
	return info, lines, toc.entries(), err
}

// ParseBookContentsStyles is ParseBookContents with the normal form of the
// book's styles, read in the same pass over the book: as ParseBookStyles
// gives it, but that a document that says nothing of its styles (no
// stylesheet, no <style>, no style attribute) is read without the form, its
// lines having the looks of their tags (fb2text.LineLook.Tags), so that
// such a book costs what it costs without the form. The lines and the table
// of contents are those ParseBookContents gives.
func ParseBookContentsStyles(fileName string) (fb2text.BookInfo, []fb2text.Line, []fb2text.ContentsEntry, *fb2text.Styles, error) {
	file, err := os.Open(fileName)
	if err != nil {
		return fb2text.BookInfo{}, nil, nil, nil, err
	}
	defer file.Close()

	stat, err := file.Stat()
	if err != nil {
		return fb2text.BookInfo{}, nil, nil, nil, err
	}

	toc, table := &contents{}, fb2text.NewStyles()
	info, lines, err := readBookForm(file, stat.Size(), true, toc, true, table, true)
	return info, lines, toc.entries(), table, err
}

// tocLink is an entry of a table file: its title, the index of the entry it
// is inside (-1 for none), and where it points.
type tocLink struct {
	title    string
	parent   int
	file     *zip.File
	fragment string
}

// contents is what the table of contents is made of, collected while the
// book is read: the entries of the table files, and where in the lines of
// the book each document, id and heading is. The links inside the book use
// the places too (readBook).
type contents struct {
	nav, ncx []tocLink

	// starts is the first line of each document with text, and ids the
	// places of the ids found in it.
	starts   map[*zip.File]int
	ids      map[*zip.File]map[string]textPlace
	headings []heading
	// navFile is the navigation document. Read as text, its headings are
	// the table's own ("Contents"), and no entries of the headings' table.
	navFile *zip.File
}

// readTables reads the navigation document and the NCX file the package
// names; dir is the directory of the package file.
func (c *contents) readTables(a *archive, pkg *opf, dir string) {
	var navItem, ncxItem *manifestItem
	for _, item := range pkg.manifest {
		if strings.Contains(" "+item.properties+" ", " nav ") && navItem == nil {
			navItem = &item
		}
	}
	if item, ok := pkg.manifest[pkg.toc]; ok {
		ncxItem = &item
	} else {
		for _, item := range pkg.manifest {
			if strings.EqualFold(strings.TrimSpace(item.mediaType), "application/x-dtbncx+xml") {
				ncxItem = &item
				break
			}
		}
	}

	read := func(item *manifestItem, parseTable func([]byte, func(string) (*zip.File, string)) []tocLink) []tocLink {
		if item == nil {
			return nil
		}
		f := a.findRef(dir, item.href)
		if f == nil {
			return nil
		}
		data, err := readFile(f, maxDocumentSize)
		if err != nil {
			return nil
		}
		fileDir := path.Dir(normalName(f.Name))
		return parseTable(decode(data), func(ref string) (*zip.File, string) {
			return a.findRef(fileDir, ref), fragmentOf(ref)
		})
	}
	c.nav = read(navItem, parseNav)
	c.ncx = read(ncxItem, parseNCX)
	if navItem != nil {
		c.navFile = a.findRef(dir, navItem.href)
	}
}

// fragmentOf returns the fragment of a reference, without the '#' and
// percent-decoded; empty if it has none.
func fragmentOf(ref string) string {
	i := strings.IndexByte(ref, '#')
	if i < 0 {
		return ""
	}
	fragment := strings.TrimSpace(ref[i+1:])
	if plain, err := url.PathUnescape(fragment); err == nil {
		return plain
	}
	return fragment
}

// addDocument notes a document of the text whose lines begin at line start
// of the book.
func (c *contents) addDocument(f *zip.File, start int, d document) {
	if c.starts == nil {
		c.starts = map[*zip.File]int{}
		c.ids = map[*zip.File]map[string]textPlace{}
	}
	c.starts[f] = start
	ids := make(map[string]textPlace, len(d.ids))
	for id, p := range d.ids {
		ids[id] = textPlace{line: start + p.line, offset: p.offset}
	}
	c.ids[f] = ids
	if f == c.navFile {
		return
	}
	for _, h := range d.headings {
		h.line += start
		c.headings = append(c.headings, h)
	}
}

// entries returns the table: see ParseBookContents.
func (c *contents) entries() []fb2text.ContentsEntry {
	if toc := c.place(c.nav); len(toc) > 0 {
		return toc
	}
	if toc := c.place(c.ncx); len(toc) > 0 {
		return toc
	}

	var toc []fb2text.ContentsEntry
	// the levels of the headings the next one may be inside, as the depth
	// of an entry counts only the levels there are
	var outer []int
	for _, h := range c.headings {
		for len(outer) > 0 && outer[len(outer)-1] >= h.level {
			outer = outer[:len(outer)-1]
		}
		outer = append(outer, h.level)
		toc = append(toc, fb2text.ContentsEntry{Title: h.title, Depth: len(outer), Line: h.line})
	}
	return toc
}

// find returns where a reference to a document, with a fragment or without
// one, lands in the lines of the book: the element with the id of the
// fragment, else the first line of the document. ok is false for a
// document that has no lines in the book.
func (c *contents) find(f *zip.File, fragment string) (at textPlace, ok bool) {
	start, ok := c.starts[f]
	if f == nil || !ok {
		return textPlace{}, false
	}
	at = textPlace{line: start}
	if p, found := c.ids[f][fragment]; fragment != "" && found {
		at = p
	}
	return at, true
}

// place returns the entries of a table file that can be found in the text.
func (c *contents) place(links []tocLink) []fb2text.ContentsEntry {
	var toc []fb2text.ContentsEntry
	// depth is the depth of the nearest kept entry around or at each link
	depth := make([]int, len(links))
	for i, l := range links {
		if l.parent >= 0 && l.parent < i {
			depth[i] = depth[l.parent]
		}

		at, ok := c.find(l.file, l.fragment)
		if !ok || l.title == "" {
			continue
		}
		depth[i]++
		toc = append(toc, fb2text.ContentsEntry{Title: l.title, Depth: depth[i], Line: at.line, Offset: at.offset})
	}
	return toc
}

// parseNav returns the entries of a navigation document: those of its nav
// element of the type "toc", or of its first nav element that is no page
// list and no list of landmarks if none has that type. An entry is a list
// item: its title is the text of its link, or of the span that stands for
// a heading without a link, and the items of a list inside it are inside
// it. resolve gives the file and the fragment of a link.
func parseNav(data []byte, resolve func(string) (*zip.File, string)) []tocLink {
	type navList struct {
		toc   bool
		links []tocLink
	}
	var navs []navList

	z := html.NewTokenizer(bytes.NewReader(data))
	// inNav is how many nav elements are open, and skip tells that the
	// outermost is a page list or landmarks, whose items are no entries
	inNav, skip := 0, false
	// items are the entries of the open list items, innermost last
	var items []int
	// label is the entry whose title is being read, -1 for none, and
	// labelTag the element that holds the title
	label, labelTag := -1, ""
	var title strings.Builder

	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		raw, hasAttr := z.TagName()
		name := strings.ToLower(string(raw))
		if i := strings.LastIndexByte(name, ':'); i >= 0 {
			name = name[i+1:]
		}

		switch tt {
		case html.StartTagToken, html.SelfClosingTagToken:
			attrs := map[string]string{}
			for hasAttr {
				var k, v []byte
				k, v, hasAttr = z.TagAttr()
				attrs[strings.ToLower(string(k))] = string(v)
			}
			if name == "nav" && tt == html.StartTagToken {
				if inNav == 0 {
					kind := " " + strings.ToLower(attrs["epub:type"]) + " "
					skip = strings.Contains(kind, " page-list ") || strings.Contains(kind, " landmarks ")
					if !skip {
						navs = append(navs, navList{toc: strings.Contains(kind, " toc ")})
					}
				}
				inNav++
				continue
			}
			if inNav == 0 || skip || tt == html.SelfClosingTagToken {
				continue
			}
			nav := &navs[len(navs)-1]
			switch {
			case name == "li":
				parent := -1
				if len(items) > 0 {
					parent = items[len(items)-1]
				}
				nav.links = append(nav.links, tocLink{parent: parent})
				items = append(items, len(nav.links)-1)
			case (name == "a" || name == "span") && label < 0 && len(items) > 0:
				label, labelTag = items[len(items)-1], name
				title.Reset()
				if name == "a" {
					nav.links[label].file, nav.links[label].fragment = resolve(attrs["href"])
				}
			}

		case html.EndTagToken:
			if name == "nav" && inNav > 0 {
				inNav--
				if inNav == 0 {
					items, label, skip = nil, -1, false
				}
				continue
			}
			if inNav == 0 || skip {
				continue
			}
			nav := &navs[len(navs)-1]
			switch {
			case name == labelTag && label >= 0:
				nav.links[label].title = clean(title.String())
				label = -1
			case name == "li" && len(items) > 0:
				items = items[:len(items)-1]
			}

		case html.TextToken:
			if inNav > 0 && !skip && label >= 0 {
				title.Write(z.Text())
			}
		}
	}

	for _, n := range navs {
		if n.toc {
			return n.links
		}
	}
	if len(navs) > 0 {
		return navs[0].links
	}
	return nil
}

// parseNCX returns the entries of an NCX file: the navigation points of its
// navMap, each with the first text of its label, and the points inside a
// point inside it. An NCX file that is not well-formed gives none. resolve
// gives the file and the fragment of a link.
func parseNCX(data []byte, resolve func(string) (*zip.File, string)) []tocLink {
	var links []tocLink
	// points are the open navigation points, innermost last
	var points []int
	inMap, inText, titled := false, false, false
	var title strings.Builder

	d := newXMLDecoder(data)
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return links
		}
		if err != nil {
			return nil
		}

		switch e := tok.(type) {
		case xml.StartElement:
			name := strings.ToLower(e.Name.Local)
			switch {
			case name == "navmap":
				inMap = true
			case !inMap:
			case name == "navpoint":
				parent := -1
				if len(points) > 0 {
					parent = points[len(points)-1]
				}
				links = append(links, tocLink{parent: parent})
				points = append(points, len(links)-1)
				titled = false
			case name == "text" && len(points) > 0 && !titled:
				inText = true
				title.Reset()
			case name == "content" && len(points) > 0:
				l := &links[points[len(points)-1]]
				if l.file == nil {
					l.file, l.fragment = resolve(attrOf(e, "src"))
				}
			}

		case xml.EndElement:
			switch strings.ToLower(e.Name.Local) {
			case "navmap":
				inMap = false
			case "navpoint":
				if inMap && len(points) > 0 {
					points = points[:len(points)-1]
				}
			case "text":
				if inText {
					links[points[len(points)-1]].title = clean(title.String())
					inText, titled = false, true
				}
			}

		case xml.CharData:
			if inText {
				title.Write(e)
			}
		}
	}
}

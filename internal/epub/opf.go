package epub

import (
	"encoding/xml"
	"io"
	"strings"

	"github.com/harleypig/termreader/internal/fb2text"
)

type manifestItem struct {
	href, mediaType string
	// properties are those of EPUB 3, in lower case: "nav" marks the
	// navigation document.
	properties string
}

type spineItem struct {
	idref  string
	linear bool
}

// idText is the text of a metadata element and the id other elements refer
// to it with.
type idText struct {
	id, text string
}

type creator struct {
	idText
	fileAs, role string
}

// opf is what is read from a package file.
type opf struct {
	titles, collections []idText
	creators            []creator
	language, subject   string
	calibreSeries       string
	calibreSeriesIndex  string
	// refines holds the EPUB 3 metadata about other metadata: by the id of
	// the element that is refined, then by property.
	refines map[string]map[string]string

	manifest map[string]manifestItem
	spine    []spineItem
	// toc is the id of the NCX file the spine names; empty if it names
	// none.
	toc string
}

// clean removes the white space around a value, squeezes it inside, and
// leaves out the characters the text of a book leaves out
// (fb2text.Invisible), as the FB2 reader does with its description. NEL
// (U+0085) is one of those, though Go counts it as white space.
func clean(s string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		switch {
		case isSpace(r):
			return ' '
		case fb2text.Invisible(r):
			return -1
		}
		return r
	}, s)), " ")
}

// parsePackage reads a package file. With an error, what was read before it
// is returned as well.
func parsePackage(data []byte) (*opf, error) {
	p := &opf{
		refines:  map[string]map[string]string{},
		manifest: map[string]manifestItem{},
	}

	d := newXMLDecoder(data)
	// The metadata element whose text is being collected.
	var current *xml.StartElement
	var text strings.Builder
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return p, nil
		}
		if err != nil {
			return p, err
		}

		switch e := tok.(type) {
		case xml.StartElement:
			switch strings.ToLower(e.Name.Local) {
			case "title", "creator", "language", "subject", "meta":
				e := e.Copy()
				current = &e
				text.Reset()
				name := clean(attrOf(e, "name"))
				if strings.EqualFold(name, "calibre:series") && p.calibreSeries == "" {
					p.calibreSeries = clean(attrOf(e, "content"))
				}
				if strings.EqualFold(name, "calibre:series_index") && p.calibreSeriesIndex == "" {
					p.calibreSeriesIndex = clean(attrOf(e, "content"))
				}
			case "item":
				if id := attrOf(e, "id"); id != "" {
					if _, ok := p.manifest[id]; !ok {
						p.manifest[id] = manifestItem{
							href: attrOf(e, "href"), mediaType: attrOf(e, "media-type"),
							properties: strings.ToLower(attrOf(e, "properties")),
						}
					}
				}
			case "spine":
				p.toc = strings.TrimSpace(attrOf(e, "toc"))
			case "itemref":
				p.spine = append(p.spine, spineItem{
					idref:  attrOf(e, "idref"),
					linear: !strings.EqualFold(strings.TrimSpace(attrOf(e, "linear")), "no"),
				})
			}

		case xml.CharData:
			if current != nil {
				text.Write(e)
			}

		case xml.EndElement:
			if current == nil || e.Name.Local != current.Name.Local {
				continue
			}
			p.metadata(*current, clean(text.String()))
			current = nil
		}
	}
}

// metadata takes note of a metadata element and its text.
func (p *opf) metadata(e xml.StartElement, text string) {
	if text == "" {
		return
	}
	value := idText{id: attrOf(e, "id"), text: text}

	switch strings.ToLower(e.Name.Local) {
	case "title":
		p.titles = append(p.titles, value)
	case "creator":
		p.creators = append(p.creators, creator{
			idText: value,
			fileAs: clean(attrOf(e, "file-as")),
			role:   clean(attrOf(e, "role")),
		})
	case "language":
		if p.language == "" {
			p.language = text
		}
	case "subject":
		if p.subject == "" {
			p.subject = text
		}
	case "meta":
		property := clean(attrOf(e, "property"))
		if refined := strings.TrimPrefix(clean(attrOf(e, "refines")), "#"); refined != "" {
			if p.refines[refined] == nil {
				p.refines[refined] = map[string]string{}
			}
			if _, ok := p.refines[refined][property]; !ok {
				p.refines[refined][property] = text
			}
		} else if property == "belongs-to-collection" {
			p.collections = append(p.collections, value)
		}
	}
}

// refined returns the EPUB 3 refinement of the element with the given id.
func (p *opf) refined(id, property string) string {
	if id == "" {
		return ""
	}
	return p.refines[id][property]
}

// info makes the description of the book of what the package file says.
func (p *opf) info() fb2text.BookInfo {
	info := fb2text.BookInfo{Language: p.language, Genre: p.subject}

	for i, t := range p.titles {
		main := p.refined(t.id, "title-type") == "main"
		if i == 0 || main {
			info.Title = t.text
		}
		if main {
			break
		}
	}

	// the author: who is said to be one, or else who is not said to be
	// something else, or else whoever is first
	rank := 0
	for _, c := range p.creators {
		role := c.role
		if role == "" {
			role = p.refined(c.id, "role")
		}
		r := 1
		switch {
		case strings.EqualFold(role, "aut"):
			r = 3
		case role == "":
			r = 2
		}
		if r > rank {
			rank = r
			fileAs := c.fileAs
			if fileAs == "" {
				fileAs = p.refined(c.id, "file-as")
			}
			info.FirstName, info.LastName = splitName(c.text, fileAs)
		}
	}

	// A collection can be a series or a set, a list the book is on; one
	// that does not say what it is is taken for a series. The number always
	// comes from where the name came from: the group-position of that
	// collection, or calibre:series_index beside calibre:series.
	info.Sequence = p.calibreSeries
	if info.Sequence != "" {
		info.SequenceNumber = p.calibreSeriesIndex
	}
	untyped := false
	for _, c := range p.collections {
		kind := p.refined(c.id, "collection-type")
		if kind == "series" {
			info.Sequence = c.text
			info.SequenceNumber = p.refined(c.id, "group-position")
			break
		}
		if kind == "" && !untyped && p.calibreSeries == "" {
			untyped = true
			info.Sequence = c.text
			info.SequenceNumber = p.refined(c.id, "group-position")
		}
	}

	return info
}

// splitName returns the first and the last name of an author, given the
// name as it is shown and the name it is sorted by, which may be empty.
func splitName(name, fileAs string) (first, last string) {
	// calibre writes the sort names of all authors to each of them
	for _, sep := range []string{" & ", ";"} {
		fileAs, _, _ = strings.Cut(fileAs, sep)
	}
	for _, s := range []string{fileAs, name} {
		if last, first, ok := strings.Cut(s, ","); ok && clean(last) != "" {
			return clean(first), clean(last)
		}
	}

	if i := strings.LastIndexByte(name, ' '); i >= 0 {
		return name[:i], name[i+1:]
	}
	return "", name
}

package epub

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/net/html/charset"

	"github.com/harleypig/termreader/internal/fb2text"
)

// The errors for a file that cannot be read as an EPUB at all.
var (
	// ErrNotEPUB is returned for a file that is not a zip archive, or a zip
	// archive that is not an EPUB.
	ErrNotEPUB = errors.New("the file is not an EPUB book")
	// ErrNoPackage is returned for an EPUB without a package file (OPF): the
	// file that says what the book consists of.
	ErrNoPackage = errors.New("the EPUB has no package file")
	// ErrNoSpine is returned for an EPUB whose package file names no
	// documents to read.
	ErrNoSpine = errors.New("the EPUB names no documents to read")
	// ErrDRM is returned for an EPUB whose documents are encrypted.
	ErrDRM = errors.New("the EPUB is protected with DRM and cannot be read")
)

// MissingFileError says that a document of the reading order is not in the
// archive. ParseBook returns it wrapped in a *fb2text.DamagedError.
type MissingFileError struct {
	// Name is the document as the package file names it.
	Name string
}

func (e *MissingFileError) Error() string {
	return "the EPUB lacks the document " + e.Name
}

// The largest package file, document and sum of all documents that are read,
// unpacked. They are variables for the tests.
var (
	maxPackageSize  int64 = 16 << 20
	maxDocumentSize int64 = 32 << 20
	maxBookSize     int64 = 256 << 20
)

func damaged(name string, err error) error {
	return &fb2text.DamagedError{Err: fmt.Errorf("%s: %w", name, err)}
}

// ParseBook reads an EPUB file and returns its description and its text as
// the lines that fb2text.ParseBook describes and fb2text.FormatBook formats.
//
// If parseBody is false only the description is read.
//
// The errors are described in the comment of the package. With a
// *fb2text.DamagedError the description and the lines that could be read
// are returned as well.
func ParseBook(fileName string, parseBody bool) (fb2text.BookInfo, []fb2text.Line, error) {
	file, err := os.Open(fileName)
	if err != nil {
		return fb2text.BookInfo{}, nil, err
	}
	defer file.Close()

	stat, err := file.Stat()
	if err != nil {
		return fb2text.BookInfo{}, nil, err
	}

	return Parse(file, stat.Size(), parseBody)
}

// Parse is ParseBook for an EPUB that is not a file by itself.
func Parse(r io.ReaderAt, size int64, parseBody bool) (fb2text.BookInfo, []fb2text.Line, error) {
	return readBook(r, size, parseBody, nil, true)
}

// readBook is Parse, and collects what the table of contents is made of
// into toc if it is not nil (ParseContents). With boxes the blocks that are
// shown in a box are marked (style.go); without, the lines are the same but
// for the marks.
func readBook(r io.ReaderAt, size int64, parseBody bool, toc *contents, boxes bool) (fb2text.BookInfo, []fb2text.Line, error) {
	return readBookForm(r, size, parseBody, toc, boxes, nil, false)
}

// ParseBookStyles is ParseBook of the whole book with the normal form of
// its styles (form.go): the table holds the looks, the form of each line by
// its index (fb2text.Styles.Lines) and what was passed over. The lines are
// those ParseBook gives.
func ParseBookStyles(fileName string) (fb2text.BookInfo, []fb2text.Line, *fb2text.Styles, error) {
	file, err := os.Open(fileName)
	if err != nil {
		return fb2text.BookInfo{}, nil, nil, err
	}
	defer file.Close()

	stat, err := file.Stat()
	if err != nil {
		return fb2text.BookInfo{}, nil, nil, err
	}
	return ParseStyles(file, stat.Size())
}

// ParseStyles is ParseBookStyles for an EPUB that is not a file by itself.
func ParseStyles(r io.ReaderAt, size int64) (fb2text.BookInfo, []fb2text.Line, *fb2text.Styles, error) {
	table := fb2text.NewStyles()
	info, lines, err := readBookForm(r, size, true, nil, true, table, false)
	return info, lines, table, err
}

// readBookForm is readBook, and with a table gives the lines their looks
// in the normal form and fills the table. With lean a document that says
// nothing of its styles (saysStyle) is read without the form, and its lines
// are given the looks of their tags (fb2text.LineLook.Tags).
func readBookForm(r io.ReaderAt, size int64, parseBody bool, toc *contents, boxes bool, table *fb2text.Styles, lean bool) (fb2text.BookInfo, []fb2text.Line, error) {
	var info fb2text.BookInfo

	// Names that would be unsafe to unpack to are reported with a usable
	// reader; nothing is unpacked to disk here.
	zr, err := zip.NewReader(r, size)
	if err != nil && (zr == nil || !errors.Is(err, zip.ErrInsecurePath)) {
		return info, nil, ErrNotEPUB
	}
	a := newArchive(zr)
	if !a.isEPUB() {
		return info, nil, ErrNotEPUB
	}

	opfFile := a.packageFile()
	if opfFile == nil {
		return info, nil, ErrNoPackage
	}
	data, err := readFile(opfFile, maxPackageSize)
	if err != nil {
		return info, nil, damaged(opfFile.Name, err)
	}
	pkg, err := parsePackage(decode(data))
	info = pkg.info()
	if err != nil {
		return info, nil, damaged(opfFile.Name, err)
	}
	if !parseBody {
		return info, nil, nil
	}

	docs, firstErr := a.spineFiles(pkg, path.Dir(normalName(opfFile.Name)))
	if len(docs) == 0 {
		if firstErr != nil {
			return info, nil, firstErr
		}
		return info, nil, ErrNoSpine
	}
	if a.hasDRM(docs) {
		return info, nil, ErrDRM
	}
	if toc != nil {
		toc.readTables(a, pkg, path.Dir(normalName(opfFile.Name)))
	} else {
		// the links inside the book need the places all the same
		toc = &contents{}
	}
	// the links of the lines that lead to a document of the archive, to be
	// told where they land once every document is read
	var inside []insideLink

	// a stylesheet is read once however many documents link to it
	sheets := map[*zip.File]*styleSheet{}
	// and what reading and matching them costs is bounded for the whole book
	var styleRead int64
	var styleWork int
	// the form reads its own, with its own count, so it never changes a box
	var form *formBook
	if table != nil {
		form = &formBook{table: table}
		form.sheets = a.formSheets(form)
	}
	var lines []fb2text.Line
	var total int64
	// pictures that wait for the next line of the book, from the end of a
	// document or from one without lines
	var waiting []carriedPicture
	for _, doc := range docs {
		remaining := maxBookSize - total
		if remaining <= 0 {
			if firstErr == nil {
				firstErr = damaged(doc.Name, fb2text.ErrTooLarge)
			}
			break
		}
		data, err := readFile(doc, min(maxDocumentSize, remaining))
		if err != nil {
			if firstErr == nil {
				firstErr = damaged(doc.Name, err)
			}
			continue
		}
		total += int64(len(data))

		dir := path.Dir(normalName(doc.Name))
		var finder *boxFinder
		if boxes {
			finder = &boxFinder{styles: a.styleSheets(dir, sheets, &styleRead), work: &styleWork}
		}
		data = decode(data)
		docForm := form
		if form != nil {
			form.doc, form.dir = doc.Name, dir
			if lean && !saysStyle(data) {
				docForm = nil
			}
		}
		text := convertDocumentForm(data, true, finder, docForm)
		for i := range text.lines {
			a.pictureRefs(dir, text.lines[i].Pictures)
		}
		a.pictureRefs(dir, text.pictures)
		if len(text.lines) > 0 {
			lines = append(lines, fb2text.Line{Kind: fb2text.SectionStart})
			inside = carryPictures(inside, lines, len(lines)-1, waiting, fb2text.BeforeLine)
			waiting = nil
			toc.addDocument(doc, len(lines), text)
			inside = a.insideLinks(inside, doc, dir, len(lines), text.lines)
			lines = append(lines, text.lines...)
			// a document read without the form adds nothing until one read
			// with it follows, so that a book whose documents say nothing of
			// their styles has no form of its lines at all
			if docForm != nil {
				for len(table.Lines) < len(lines)-len(text.lines)-1 {
					table.Lines = append(table.Lines, fb2text.LineLook{Tags: true})
				}
				table.Lines = append(table.Lines, fb2text.LineLook{})
				table.Lines = append(table.Lines, text.forms...)
			}
		}
		for _, p := range text.pictures {
			c := carriedPicture{pic: p}
			c.file, c.fragment = a.insideTarget(doc, dir, p.Href)
			waiting = append(waiting, c)
		}
	}
	if n := len(lines); n > 0 {
		inside = carryPictures(inside, lines, n-1, waiting, fb2text.AfterLine)
	}

	for _, l := range inside {
		if at, ok := toc.find(l.file, l.fragment); ok {
			target := fb2text.Place{Line: at.line, Offset: at.offset}
			_, found := toc.ids[l.file][l.fragment]
			fallback := l.fragment != "" && !found
			if l.picture {
				p := &lines[l.line].Pictures[l.link]
				p.Lands, p.Fallback, p.Target = true, fallback, target
			} else {
				link := &lines[l.line].Links[l.link]
				link.Lands, link.Fallback, link.Target = true, fallback, target
			}
		}
	}
	return info, lines, firstErr
}

// insideLink is a link of a line that leads to a document of the archive:
// the line in the book, the link in it, and where it leads. With picture
// it is the link a picture stands in, and link is the picture's index.
type insideLink struct {
	line, link int
	picture    bool
	file       *zip.File
	fragment   string
}

// insideLinks adds to found the links of the lines of the document doc, in
// the directory dir, that lead to a document of the archive, and those the
// pictures of the lines stand in; the lines begin at line start of the
// book.
func (a *archive) insideLinks(found []insideLink, doc *zip.File, dir string, start int, lines []fb2text.Line) []insideLink {
	for i, line := range lines {
		for k, l := range line.Links {
			if f, fragment := a.insideTarget(doc, dir, l.Href); f != nil {
				found = append(found, insideLink{line: start + i, link: k, file: f, fragment: fragment})
			}
		}
		for k, p := range line.Pictures {
			if f, fragment := a.insideTarget(doc, dir, p.Href); f != nil {
				found = append(found, insideLink{line: start + i, link: k, picture: true, file: f, fragment: fragment})
			}
		}
	}
	return found
}

// insideTarget returns the document of the archive an address in the
// document doc, in the directory dir, leads to, and its fragment; nil if
// it leads to none. An address with a scheme (https:, mailto:) leads out of
// the book, and one with nothing but a fragment to doc.
func (a *archive) insideTarget(doc *zip.File, dir, href string) (*zip.File, string) {
	if u, err := url.Parse(strings.TrimSpace(href)); err != nil || u.Scheme != "" {
		return nil, ""
	}
	f := doc
	if !strings.HasPrefix(strings.TrimSpace(href), "#") {
		f = a.findRef(dir, href)
	}
	if f == nil {
		return nil, ""
	}
	return f, fragmentOf(href)
}

// carriedPicture is a picture carried on past the end of its document, and
// the document and fragment the link it stands in leads to; file is nil if
// it leads to none.
type carriedPicture struct {
	pic      fb2text.Picture
	file     *zip.File
	fragment string
}

// carryPictures puts the carried pictures on the line at of lines, at the
// given place, and adds to found those whose link leads to a document of
// the archive.
func carryPictures(found []insideLink, lines []fb2text.Line, at int, carried []carriedPicture, place fb2text.PicturePlace) []insideLink {
	line := &lines[at]
	for _, c := range carried {
		c.pic.Place, c.pic.At = place, 0
		if c.file != nil {
			found = append(found, insideLink{line: at, link: len(line.Pictures), picture: true, file: c.file, fragment: c.fragment})
		}
		line.Pictures = append(line.Pictures, c.pic)
	}
	return found
}

// pictureRefs makes the reference of each picture of a document in the
// directory dir the name of its file in the archive, where the archive has
// one; a reference with a scheme (data:, https:) or to no file of the
// archive stays as the book gives it.
func (a *archive) pictureRefs(dir string, pictures []fb2text.Picture) {
	for i := range pictures {
		ref := pictures[i].Ref
		if u, err := url.Parse(strings.TrimSpace(ref)); err != nil || u.Scheme != "" {
			continue
		}
		if f := a.findRef(dir, ref); f != nil {
			pictures[i].Ref = f.Name
		}
	}
}

// sheetText returns the text of a stylesheet for the form: UTF-16 with a
// byte order mark decoded, UTF-8 with its bytes that are not UTF-8
// dropped. ok is false for one that holds a NUL byte otherwise, which is
// UTF-16 or UTF-32 without a mark and would read as garbage.
func sheetText(data []byte) (string, bool) {
	if len(data) >= 2 && (data[0] == 0xff && data[1] == 0xfe || data[0] == 0xfe && data[1] == 0xff) {
		big := data[0] == 0xfe
		units := make([]uint16, 0, len(data)/2-1)
		for i := 2; i+1 < len(data); i += 2 {
			if big {
				units = append(units, uint16(data[i])<<8|uint16(data[i+1]))
			} else {
				units = append(units, uint16(data[i+1])<<8|uint16(data[i]))
			}
		}
		text := string(utf16.Decode(units))
		return text, !strings.ContainsRune(text, 0)
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return "", false
	}
	return string(bytes.ToValidUTF8(bytes.TrimPrefix(data, utf8BOM), nil)), true
}

// formSheets returns what reads the stylesheets a link names for the form
// (formBook.sheets), each once, adding what they unpack to form.size and
// noting in the table each that is passed over: one not in the book, larger
// than maxStyleSize, past maxStyleTotal, that cannot be read, or imported
// deeper than maxImportDepth or in a loop of imports.
func (a *archive) formSheets(form *formBook) func(dir, href string) []*cssSheet {
	read := map[*zip.File][]*cssSheet{}
	loading := map[*zip.File]bool{}
	// from is the stylesheet whose @import names href, nil for a link
	var load func(dir, href string, depth int, from *zip.File) []*cssSheet
	load = func(dir, href string, depth int, from *zip.File) []*cssSheet {
		f := a.findRef(dir, href)
		if f == nil {
			form.table.PassOver(href, "not in the book")
			return nil
		}
		if sheets, ok := read[f]; ok {
			return sheets
		}
		if loading[f] {
			if from == f {
				form.table.PassOver(f.Name, "imports itself")
			} else {
				form.table.PassOver(f.Name, "imported again by "+from.Name+", a loop of @import")
			}
			return nil
		}
		loading[f] = true
		defer delete(loading, f)

		var out []*cssSheet
		remaining := maxStyleTotal - form.size
		switch {
		case f.UncompressedSize64 > maxStyleSize:
			form.table.PassOver(f.Name, "larger than 1 MiB")
		case remaining <= 0:
			form.table.PassOver(f.Name, "the stylesheets of the book are past 16 MiB")
		default:
			limit := min(maxStyleSize, remaining)
			data, err := readFile(f, limit)
			form.size += int64(len(data))
			switch {
			case errors.Is(err, fb2text.ErrTooLarge) && limit < maxStyleSize:
				form.table.PassOver(f.Name, "the stylesheets of the book are past 16 MiB")
			case errors.Is(err, fb2text.ErrTooLarge):
				// the archive said it was smaller
				form.table.PassOver(f.Name, "larger than 1 MiB")
			case err != nil:
				form.table.PassOver(f.Name, "cannot be read: "+err.Error())
			}
			if err != nil {
				break
			}
			text, ok := sheetText(data)
			if !ok {
				form.table.PassOver(f.Name, "not UTF-8")
				break
			}
			sheet := parseFormSheet(text, f.Name)
			if sheet.passed > 0 {
				form.table.PassOver(f.Name, passedSelectors(sheet.passed))
			}
			for _, imp := range sheet.imports {
				if depth >= maxImportDepth {
					form.table.PassOver(imp.href, "imported more than "+strconv.Itoa(maxImportDepth)+" deep")
					continue
				}
				out = append(out, load(path.Dir(normalName(f.Name)), imp.href, depth+1, f)...)
			}
			out = append(out, sheet)
		}
		read[f] = out
		return out
	}
	return func(dir, href string) []*cssSheet { return load(dir, href, 0, nil) }
}

// styleSheets returns what reads the stylesheet a link of a document in the
// directory dir names, keeping each in read and adding what it unpacked to
// *size: nil for a stylesheet that is not in the archive, cannot be read,
// is too large, or would take *size past maxStyleTotal, which changes
// nothing. One the archive says is too large is not read and adds nothing.
func (a *archive) styleSheets(dir string, read map[*zip.File]*styleSheet, size *int64) func(string) *styleSheet {
	return func(href string) *styleSheet {
		f := a.findRef(dir, href)
		if f == nil {
			return nil
		}
		if sheet, ok := read[f]; ok {
			return sheet
		}
		var sheet *styleSheet
		// A stylesheet the archive says is too large is passed over unread,
		// so it costs the bound nothing. The archive cannot make one that
		// says less read past it: the zip reader stops at the size it says.
		if remaining := maxStyleTotal - *size; remaining > 0 && f.UncompressedSize64 <= maxStyleSize {
			data, err := readFile(f, min(maxStyleSize, remaining))
			*size += int64(len(data))
			if err == nil {
				sheet = parseStyleSheet(string(bytes.ToValidUTF8(bytes.TrimPrefix(data, utf8BOM), nil)))
			}
		}
		read[f] = sheet
		return sheet
	}
}

// archive finds the files of a zip archive by the names an EPUB uses for
// them, which do not always match the names in the archive exactly.
type archive struct {
	files        []*zip.File
	exact, lower map[string]*zip.File
}

// normalName brings the name of a file in an archive to one form: slashes,
// no "/" or "./" at the beginning, no "..".
func normalName(name string) string {
	name = strings.ReplaceAll(name, `\`, "/")
	return strings.TrimPrefix(path.Clean("/"+name), "/")
}

func newArchive(zr *zip.Reader) *archive {
	a := &archive{exact: map[string]*zip.File{}, lower: map[string]*zip.File{}}
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		a.files = append(a.files, f)

		name := normalName(f.Name)
		if _, ok := a.exact[name]; !ok {
			a.exact[name] = f
		}
		if low := strings.ToLower(name); a.lower[low] == nil {
			a.lower[low] = f
		}
	}
	return a
}

// find returns the file with the given name, or with a name that differs
// only in the case of its letters; nil if there is none.
func (a *archive) find(name string) *zip.File {
	name = normalName(name)
	if f := a.exact[name]; f != nil {
		return f
	}
	return a.lower[strings.ToLower(name)]
}

// findRef returns the file a reference in an EPUB means: an IRI, which is
// relative to the directory dir, may be percent-encoded and may have a
// query ("style.css?v=2"), which names no other file. A file whose name
// holds the "?" itself is found first.
func (a *archive) findRef(dir, ref string) *zip.File {
	if i := strings.IndexByte(ref, '#'); i >= 0 {
		ref = ref[:i]
	}
	if f := a.findPath(dir, ref); f != nil {
		return f
	}
	if i := strings.IndexByte(ref, '?'); i >= 0 {
		return a.findPath(dir, ref[:i])
	}
	return nil
}

// findPath is findRef for a reference without a fragment, taken whole.
func (a *archive) findPath(dir, ref string) *zip.File {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil
	}

	names := []string{ref}
	if plain, err := url.PathUnescape(ref); err == nil && plain != ref {
		names = []string{plain, ref}
	}
	for _, name := range names {
		if !strings.HasPrefix(name, "/") {
			if f := a.find(path.Join(dir, name)); f != nil {
				return f
			}
		}
		// absolute, or wrongly given from the root of the archive
		if f := a.find(name); f != nil {
			return f
		}
	}
	return nil
}

func readFile(f *zip.File, limit int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()

	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return data, err
	}
	if int64(len(data)) > limit {
		return data, fb2text.ErrTooLarge
	}
	return data, nil
}

var utf8BOM = []byte("\xef\xbb\xbf")

func (a *archive) isEPUB() bool {
	if a.find("META-INF/container.xml") != nil {
		return true
	}
	if len(a.files) == 0 || a.files[0].Name != "mimetype" {
		return false
	}
	data, _ := readFile(a.files[0], 64)
	return string(bytes.TrimSpace(bytes.TrimPrefix(data, utf8BOM))) == "application/epub+zip"
}

// newXMLDecoder returns a lenient decoder for XML that decode has turned
// into UTF-8 already, whatever its declaration says.
func newXMLDecoder(data []byte) *xml.Decoder {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = false
	d.Entity = xml.HTMLEntity
	d.CharsetReader = func(_ string, input io.Reader) (io.Reader, error) { return input, nil }
	return d
}

func attrOf(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if strings.EqualFold(a.Name.Local, name) {
			return a.Value
		}
	}
	return ""
}

// packageFile returns the package file (OPF): the one container.xml names,
// or else the first file with the extension .opf.
func (a *archive) packageFile() *zip.File {
	if container := a.find("META-INF/container.xml"); container != nil {
		if data, err := readFile(container, maxPackageSize); err == nil {
			var first *zip.File
			d := newXMLDecoder(decode(data))
			for {
				tok, err := d.Token()
				if err != nil {
					break
				}
				e, ok := tok.(xml.StartElement)
				if !ok || !strings.EqualFold(e.Name.Local, "rootfile") {
					continue
				}
				f := a.findRef("", attrOf(e, "full-path"))
				if f == nil {
					continue
				}
				// an EPUB can hold other renditions, a PDF for example
				if strings.EqualFold(strings.TrimSpace(attrOf(e, "media-type")), "application/oebps-package+xml") {
					return f
				}
				if first == nil {
					first = f
				}
			}
			if first != nil {
				return first
			}
		}
	}

	for _, f := range a.files {
		if strings.EqualFold(path.Ext(f.Name), ".opf") {
			return f
		}
	}
	return nil
}

// isDocument tells whether a manifest item of this media type can be text.
// Only what certainly is not text is refused: media types are often wrong.
func isDocument(mediaType string) bool {
	mediaType = strings.ToLower(strings.TrimSpace(mediaType))
	for _, other := range []string{"image/", "audio/", "video/", "font/", "text/css"} {
		if strings.HasPrefix(mediaType, other) {
			return false
		}
	}
	return true
}

// spineFiles returns the documents to read, in reading order and each one
// once, and an error for the first one that is not in the archive.
func (a *archive) spineFiles(pkg *opf, dir string) ([]*zip.File, error) {
	var docs []*zip.File
	var firstErr error
	seen := map[*zip.File]bool{}

	read := func(onlyLinear bool) {
		for _, ref := range pkg.spine {
			item, ok := pkg.manifest[ref.idref]
			if !ok || (onlyLinear && !ref.linear) || !isDocument(item.mediaType) {
				continue
			}
			f := a.findRef(dir, item.href)
			if f == nil {
				if firstErr == nil {
					firstErr = &fb2text.DamagedError{Err: &MissingFileError{Name: item.href}}
				}
				continue
			}
			if !seen[f] {
				seen[f] = true
				docs = append(docs, f)
			}
		}
	}

	read(true)
	if len(docs) == 0 && firstErr == nil {
		// nothing is marked as the main text: the rest is better than nothing
		read(false)
	}
	return docs, firstErr
}

// The algorithms that only hide embedded fonts from being copied: the one
// of the EPUB standard and the one of Adobe.
var fontObfuscation = map[string]bool{
	"http://www.idpf.org/2008/embedding": true,
	"http://ns.adobe.com/pdf/enc#RC":     true,
}

// hasDRM tells whether META-INF/encryption.xml lists one of the documents
// as encrypted.
func (a *archive) hasDRM(docs []*zip.File) bool {
	encryption := a.find("META-INF/encryption.xml")
	if encryption == nil {
		return false
	}
	// A list that is cut off or damaged is used as far as it goes.
	data, _ := readFile(encryption, maxPackageSize)

	isDoc := map[*zip.File]bool{}
	for _, f := range docs {
		isDoc[f] = true
	}

	d := newXMLDecoder(decode(data))
	// inside an EncryptedData element, and how deep in the keys it may hold,
	// which are encrypted themselves
	inside, keys := false, 0
	var algorithm, ref string
	for {
		tok, err := d.Token()
		if err != nil {
			return false
		}
		switch e := tok.(type) {
		case xml.StartElement:
			switch {
			case e.Name.Local == "EncryptedData":
				inside, keys, algorithm, ref = true, 0, "", ""
			case e.Name.Local == "EncryptedKey":
				keys++
			case inside && keys == 0 && e.Name.Local == "EncryptionMethod":
				algorithm = strings.TrimSpace(attrOf(e, "Algorithm"))
			case inside && keys == 0 && e.Name.Local == "CipherReference":
				ref = attrOf(e, "URI")
			}
		case xml.EndElement:
			if e.Name.Local == "EncryptedKey" {
				keys--
			}
			if e.Name.Local != "EncryptedData" {
				continue
			}
			inside = false
			if fontObfuscation[algorithm] {
				continue
			}
			if f := a.findRef("", ref); f != nil && isDoc[f] {
				return true
			}
		}
	}
}

var xmlEncoding = regexp.MustCompile(`^\s*<\?xml[^>]*?\sencoding\s*=\s*["']([^"']+)["']`)

// saysStyle tells whether a document, as decode gives it, may say something
// of its styles: a stylesheet linked, a <style> element and a style
// attribute each write the word style, in some letter case. Without it the
// form of the document is the base alone, the looks of its tags. A link
// whose rel spells the word with character references is not found, and
// its stylesheet is not read: the document keeps the looks of its tags.
func saysStyle(data []byte) bool {
	for i := 0; i+len("style") <= len(data); i++ {
		if data[i]|0x20 == 's' && bytes.EqualFold(data[i:i+len("style")], []byte("style")) {
			return true
		}
	}
	return false
}

// decode returns the text of an XML or HTML file as UTF-8 without a byte
// order mark. The encoding is the one of the byte order mark, or of the XML
// declaration, or of a meta tag; without any of them UTF-8 if the text is
// valid UTF-8 and windows-1252 otherwise.
func decode(data []byte) []byte {
	label := ""
	hasBOM := bytes.HasPrefix(data, utf8BOM) || bytes.HasPrefix(data, []byte("\xff\xfe")) || bytes.HasPrefix(data, []byte("\xfe\xff"))
	if !hasBOM {
		if m := xmlEncoding.FindSubmatch(data[:min(len(data), 1024)]); m != nil {
			if e, _ := charset.Lookup(string(m[1])); e != nil {
				label = string(m[1])
			}
		}
	}
	if label == "" {
		_, label, _ = charset.DetermineEncoding(data, "")
	}

	if r, err := charset.NewReaderLabel(label, bytes.NewReader(data)); err == nil {
		if decoded, err := io.ReadAll(r); err == nil {
			data = decoded
		}
	}
	return bytes.ToValidUTF8(bytes.TrimPrefix(data, utf8BOM), []byte(string(utf8.RuneError)))
}

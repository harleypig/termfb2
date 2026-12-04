package testsupport

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"
	"testing"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// The list of kinds and the builders are one set (#129): every kind in the
// list can be built, and every kind that can be built is in the list. Goes
// red on a kind added to Kinds without a builder, on a builder without a
// line in Kinds, on a name twice, and on a line that does not say where its
// kind comes from or names a format, group or outcome that does not exist.
func TestKindsAndBuilders(t *testing.T) {
	listed := map[string]bool{}
	for _, k := range Kinds {
		if listed[k.Name] {
			t.Errorf("%s: twice in Kinds", k.Name)
		}
		listed[k.Name] = true
		if _, ok := builders[k.Name]; !ok {
			t.Errorf("%s: in Kinds, and no builder builds it", k.Name)
		}
		if !strings.HasPrefix(k.Name, strings.ToLower(string(k.Format))+"-") {
			t.Errorf("%s: the name does not begin with its format %s", k.Name, k.Format)
		}
		if k.Format != FB2Format && k.Format != EPUBFormat {
			t.Errorf("%s: no format %q", k.Name, k.Format)
		}
		if !slices.Contains([]Group{Works, Broken, Characters, Packings}, k.Group) {
			t.Errorf("%s: no group %q", k.Name, k.Group)
		}
		// A book that is not broken is read whole; a broken one is not.
		if (k.Group == Broken) == (k.Outcome == Reads) || !slices.Contains([]Outcome{Reads, Partial, Refused}, k.Outcome) {
			t.Errorf("%s: group %s with outcome %q", k.Name, k.Group, k.Outcome)
		}
		if k.What == "" {
			t.Errorf("%s: no line on what it is", k.Name)
		}
		// "#N" for a bug or an issue, or the fault a kind without one
		// would show: never a bare "no bug yet".
		if !strings.HasPrefix(k.From, "#") && len(strings.TrimPrefix(k.From, "no bug yet: ")) < 20 {
			t.Errorf("%s: From %q names neither an issue nor the fault it would show", k.Name, k.From)
		}
	}
	for name := range builders {
		if !listed[name] {
			t.Errorf("%s: a builder builds it, and it is not in Kinds", name)
		}
	}
	for name := range NotRead {
		if !listed[name] {
			t.Errorf("%s: in NotRead, and not in Kinds", name)
		}
	}
}

// The kinds of the characters group hold the characters their line names,
// in the file as it is written. TestKindsRead cannot see this: what it
// wants of a book comes from the same Book as the file, so a script whose
// sentence lost its characters (Cyrillic written in Latin letters, a soft
// hyphen dropped, windows-1251 written as UTF-8) passes there unchanged,
// which was seen: with the Cyrillic sentence in Latin letters, of the four
// kinds that use it only fb2-wrong-encoding went red, and only because its
// damage was gone. Goes red on such a file, and on a kind added to the
// group without a check here. Says nothing of how a reader lays the
// characters out: that is for the tests of the layout.
//
// — agent-authored
func TestKindsCharacters(t *testing.T) {
	inScript := func(table *unicode.RangeTable) func(string) bool {
		return func(text string) bool {
			return strings.IndexFunc(text, func(r rune) bool { return unicode.Is(table, r) }) >= 0
		}
	}
	outsideBMP := func(text string) bool { return strings.IndexFunc(text, func(r rune) bool { return r > 0xFFFF }) >= 0 }
	invisible := func(text string) bool {
		for _, r := range []string{"\u00ad", "\u200b", "\ufeff", "\u0085"} {
			if !strings.Contains(text, r) {
				return false
			}
		}
		return true
	}
	contains := func(s string) func(string) bool { return func(text string) bool { return strings.Contains(text, s) } }

	// Each check reads the text of the file: of an FB2 book the file, of an
	// EPUB its documents unpacked, a UTF-16 one decoded. The two kinds in
	// an encoding other than Unicode are checked on their bytes.
	checks := map[string]func(text string) bool{
		"fb2-cyrillic":    inScript(unicode.Cyrillic),
		"epub-cyrillic":   inScript(unicode.Cyrillic),
		"epub-utf16":      inScript(unicode.Cyrillic),
		"fb2-wide":        inScript(unicode.Han),
		"epub-wide":       inScript(unicode.Han),
		"fb2-emoji":       outsideBMP,
		"epub-emoji":      outsideBMP,
		"fb2-combining":   inScript(unicode.Mn),
		"epub-combining":  inScript(unicode.Mn),
		"fb2-rtl":         inScript(unicode.Hebrew),
		"epub-rtl":        inScript(unicode.Hebrew),
		"fb2-invisible":   invisible,
		"epub-invisible":  invisible,
		"fb2-brackets":    contains("{{name}}"),
		"epub-brackets":   contains("{{name}}"),
		"fb2-colour-tag":  contains("&lt;c:red&gt;"),
		"epub-colour-tag": contains("&lt;c:red&gt;"),
	}
	bytesChecks := map[string]func(data []byte) bool{
		// windows-1251 as the first line declares: no UTF-8, and the
		// Cyrillic sentence in the bytes of windows-1251
		"fb2-windows-1251": func(data []byte) bool {
			return bytes.HasPrefix(data, []byte(`<?xml version="1.0" encoding="windows-1251"?>`)) &&
				!utf8.Valid(data) && bytes.Contains(data, Windows1251(t, "Лампа на столе"))
		},
		// windows-1252 that does not say so: no declaration of an
		// encoding in the document, and é and è as one byte each
		"epub-windows-1252": func(data []byte) bool {
			doc := unpacked(t, data)["OEBPS/ch2.xhtml"]
			return !bytes.Contains(doc, []byte("encoding=")) && !bytes.Contains(doc, []byte("charset")) &&
				!utf8.Valid(doc) && bytes.Contains(doc, []byte("Caf\xe9 cr\xe8me"))
		},
	}

	for _, k := range Kinds {
		if k.Group != Characters {
			continue
		}
		data := BuildKind(t, k.Name).Data
		if check, ok := bytesChecks[k.Name]; ok {
			if !check(data) {
				t.Errorf("%s: the file is not in the encoding its line says:\n%.300q", k.Name, data)
			}
			continue
		}
		check, ok := checks[k.Name]
		if !ok {
			t.Errorf("%s: a kind of the characters group with no check of its characters here", k.Name)
			continue
		}
		var text strings.Builder
		if k.Format == EPUBFormat {
			for _, content := range unpacked(t, data) {
				text.WriteString(decodedUTF16(content))
			}
		} else {
			text.Write(data)
		}
		if !check(text.String()) {
			t.Errorf("%s: the file lacks the characters its line names:\n%.300q", k.Name, text.String())
		}
	}
}

// unpacked returns the files of the zip archive data by name.
func unpacked(tb testing.TB, data []byte) map[string][]byte {
	tb.Helper()
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		tb.Fatal(err)
	}
	files := map[string][]byte{}
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			tb.Fatal(err)
		}
		content, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			tb.Fatal(err)
		}
		files[f.Name] = content
	}
	return files
}

// decodedUTF16 returns content decoded from UTF-16, little endian, if it
// begins with that byte order mark, and as it is otherwise.
func decodedUTF16(content []byte) string {
	if !bytes.HasPrefix(content, []byte{0xff, 0xfe}) {
		return string(content)
	}
	units := make([]uint16, 0, len(content)/2)
	for i := 2; i+1 < len(content); i += 2 {
		units = append(units, uint16(content[i])|uint16(content[i+1])<<8)
	}
	return string(utf16.Decode(units))
}

// NotRead is the kinds TestKindsRead skips, and a skip is easy to add and
// hard to see: CI lists it in a summary nobody has to read. So the set is
// written here as well. Goes red on a kind added to NotRead, or one taken
// out, without this test changing with it; changing it is the moment to
// say in NotRead what reading the kind costs and where else what it shows
// is tested.
//
// — agent-authored
func TestNotReadIsPinned(t *testing.T) {
	got := make([]string, 0, len(NotRead))
	for name := range NotRead {
		got = append(got, name)
	}
	sort.Strings(got)
	if want := []string{"fb2-too-large"}; !slices.Equal(got, want) {
		t.Errorf("NotRead holds %q, want %q", got, want)
	}
}

// The book over the size limit, which the test of all kinds does not read
// (NotRead): a gzip stream that unpacks without an error, which checks its
// checksum and its size, to an FB2 book of a little more than 256 MiB that
// begins with its description and ends where the book ends. Goes red if
// the builder stops short of the limit, writes blocks that do not follow
// one another, or a wrong checksum or size.
func TestTooLargeFB2(t *testing.T) {
	data := BuildKind(t, "fb2-too-large").Data
	if len(data) > 1<<20 {
		t.Errorf("the file is %d bytes; it is to be small", len(data))
	}
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	start := make([]byte, 200)
	if _, err := io.ReadFull(zr, start); err != nil {
		t.Fatal(err)
	}
	var end bytes.Buffer
	n, err := io.Copy(&tailWriter{buf: &end, keep: 32}, zr)
	n += int64(len(start))
	if err != nil {
		t.Fatalf("unpacking: %v after %d bytes", err, n)
	}
	if n <= 256<<20 || n > 260<<20 {
		t.Errorf("unpacks to %d bytes, want a little more than 256 MiB", n)
	}
	if !bytes.Contains(start, []byte("<FictionBook")) || !bytes.HasSuffix(end.Bytes(), []byte("</FictionBook>\n")) {
		t.Errorf("unpacks to %q ... %q, want an FB2 book", start, end.Bytes())
	}
}

// The two kinds cut where the others are not (#160), which TestKindsRead
// cannot tell from another damage: fb2-cut-mid-character ends inside a
// character and is valid UTF-8 before it, and epub-cut-document is an
// archive whose directory opens, whose other files read whole, and whose
// second document ends early while its header says it is whole. Goes red
// if the cut moves onto the edge of a character, or if the archive is cut
// anywhere but in that one file's stream.
func TestCutKinds(t *testing.T) {
	fb2 := BuildKind(t, "fb2-cut-mid-character").Data
	if utf8.FullRune(fb2[len(fb2)-1:]) || !utf8.Valid(fb2[:len(fb2)-1]) {
		t.Errorf("fb2-cut-mid-character ends in %q, want valid UTF-8 and then the first byte of a character", fb2[max(0, len(fb2)-8):])
	}

	data := BuildKind(t, "epub-cut-document").Data
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("epub-cut-document: the zip directory does not open: %v", err)
	}
	want := EPUBFiles(t, SampleBook(t, Latin))
	if len(r.File) != len(want) {
		t.Fatalf("epub-cut-document holds %d files, want %d", len(r.File), len(want))
	}
	for i, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(rc)
		rc.Close()
		if f.Name != want[i].Name || f.UncompressedSize64 != uint64(len(want[i].Content)) {
			t.Errorf("file %d is %s of %d bytes, want %s of %d", i, f.Name, f.UncompressedSize64, want[i].Name, len(want[i].Content))
		}
		if f.Name == "OEBPS/ch2.xhtml" {
			if !errors.Is(err, io.ErrUnexpectedEOF) || len(content) >= len(want[i].Content) {
				t.Errorf("%s: %d of %d bytes and %v, want fewer and an unexpected EOF", f.Name, len(content), len(want[i].Content), err)
			}
			continue
		}
		if err != nil || !bytes.Equal(content, want[i].Content) {
			t.Errorf("%s: %v, or not read whole", f.Name, err)
		}
	}
}

// tailWriter keeps the last keep bytes written to it.
type tailWriter struct {
	buf  *bytes.Buffer
	keep int
}

func (w *tailWriter) Write(p []byte) (int, error) {
	w.buf.Write(p[max(0, len(p)-w.keep):])
	if extra := w.buf.Len() - w.keep; extra > 0 {
		w.buf.Next(extra)
	}
	return len(p), nil
}

// The list as it stands, printed with -v: how many kinds of each group and
// format, and every line.
func TestKindsList(t *testing.T) {
	count := map[string]int{}
	for _, k := range Kinds {
		count[fmt.Sprintf("%-10s %s", k.Group, k.Format)]++
		t.Log(k)
	}
	keys := make([]string, 0, len(count))
	for key := range count {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		t.Logf("%s: %d", key, count[key])
	}
	t.Logf("%d kinds", len(Kinds))
}

// What a reader is to give of a book, in each format. Goes red if a section
// start, a title, a paragraph or an emphasised part is lost or added, if a
// mark is left in a text, or if the EPUB rule for headings in a row is not
// followed: a nested section whose title follows its parent's title
// directly continues that title, one without a title starts nothing.
func TestBookLines(t *testing.T) {
	b := Book{Sections: []Section{
		{Title: "One", Sections: []Section{
			{Title: "One.1", Paragraphs: []string{"a " + Em("b") + " " + Ref("[1]") + " " + Picture + " c"}},
			{Paragraphs: []string{"d"}},
		}},
	}, Notes: []Section{{Title: "1", Paragraphs: []string{"n"}}, {Title: "2", Paragraphs: []string{"m"}}}}

	for _, tt := range []struct {
		f    Format
		want string
	}{
		{FB2Format, `[section title "One" section title "One.1" paragraph "a b [1] c" em["b"] section paragraph "d" section title "1" paragraph "n" section title "2" paragraph "m"]`},
		{EPUBFormat, `[section title "One" title "One.1" paragraph "a b [1] c" em["b"] paragraph "d" section title "1" paragraph "n" section title "2" paragraph "m"]`},
	} {
		if got := fmt.Sprint(b.Lines(tt.f)); got != tt.want {
			t.Errorf("%s:\n got %s\nwant %s", tt.f, got, tt.want)
		}
	}
}

// The description: the first author with a name, the series number only
// with a series. Goes red if a nickname-only author is taken, or a number
// is kept without its series.
func TestBookInfo(t *testing.T) {
	b := Book{Title: "T", Authors: []Author{{Nickname: "n"}, {First: "F", Last: "L"}}, SequenceNumber: "3", Language: "ru", Genre: "g"}
	if got, want := b.Info(), (Info{FirstName: "F", LastName: "L", Title: "T", Language: "ru", Genre: "g"}); got != want {
		t.Errorf("Info() = %+v, want %+v", got, want)
	}
}

// The marks of a paragraph become the elements of each format, and the
// text is escaped. Goes red if a mark is left in the file, or a < of the
// text is written as a tag.
func TestMarksInFiles(t *testing.T) {
	b := Book{Title: "<T>", Sections: []Section{{Paragraphs: []string{"x < " + Em("e") + " " + Ref("[1]") + " " + Picture}}}}
	fb2 := string(FB2(t, b))
	for _, want := range []string{"<book-title>&lt;T&gt;</book-title>", "x &lt; <emphasis>e</emphasis> <a l:href=\"#n1\" type=\"note\">[1]</a> <image l:href=\"#pic.png\"/>", `<binary id="pic.png"`} {
		if !strings.Contains(fb2, want) {
			t.Errorf("FB2 lacks %q:\n%s", want, fb2)
		}
	}
	files := EPUBFiles(t, b)
	var names []string
	var doc string
	for _, f := range files {
		names = append(names, f.Name)
		if f.Name == "OEBPS/ch1.xhtml" {
			doc = string(f.Content)
		}
	}
	if want := "x &lt; <em>e</em> <a href=\"notes.xhtml#n1\">[1]</a> <img src=\"pic.png\" alt=\"\"/>"; !strings.Contains(doc, want) {
		t.Errorf("EPUB document lacks %q:\n%s", want, doc)
	}
	if want := []string{"mimetype", "META-INF/container.xml", "OEBPS/content.opf", "OEBPS/ch1.xhtml", "OEBPS/pic.png"}; fmt.Sprint(names) != fmt.Sprint(want) {
		t.Errorf("EPUB files %q, want %q", names, want)
	}
	if !bytes.HasPrefix(picturePNG, []byte("\x89PNG\r\n")) {
		t.Errorf("the picture is no PNG: % x", picturePNG[:min(8, len(picturePNG))])
	}
	for _, f := range []string{fb2, doc} {
		if strings.ContainsAny(f, emOn+emOff+refOn+refOff+Picture) {
			t.Errorf("a mark is left in:\n%s", f)
		}
	}
}

// An EPUB is packed as the standard asks: mimetype first and stored, the
// rest compressed. Goes red if the mimetype is compressed or moved.
func TestEPUBPacking(t *testing.T) {
	data := EPUB(t, SampleBook(t, Latin))
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if f := r.File[0]; f.Name != "mimetype" || f.Method != zip.Store {
		t.Errorf("first file %s with method %d, want mimetype stored", f.Name, f.Method)
	}
	for _, f := range r.File[1:] {
		if f.Method != zip.Deflate {
			t.Errorf("%s: method %d, want deflate", f.Name, f.Method)
		}
	}
	if !bytes.HasPrefix(data[30:], []byte("mimetypeapplication/epub+zip")) {
		t.Errorf("the archive does not begin with the stored mimetype: %q", data[:60])
	}
}

// A place to damage a book at that is not in it, or a script there is no
// text of, is a mistake in the test. Goes red if either is passed over.
func TestBuilderMistakes(t *testing.T) {
	for name, call := range map[string]func(tb *fatalTB){
		"Replace":   func(tb *fatalTB) { Replace(tb, []byte("abc"), "x", "y") },
		"CutAfter":  func(tb *fatalTB) { CutAfter(tb, []byte("abc"), "x") },
		"Paragraph": func(tb *fatalTB) { Paragraph(tb, Script("klingon"), 1) },
		"FB2In":     func(tb *fatalTB) { FB2In(tb, Book{}, "koi8-r") },
		"Pack":      func(tb *fatalTB) { Pack(tb, nil, Packing("rar")) },
		"BuildKind": func(tb *fatalTB) { BuildKind(tb, "fb2-no-such-kind") },
	} {
		tb := &fatalTB{TB: t}
		call(tb)
		if !tb.failed {
			t.Errorf("%s did not fail the test", name)
		}
	}
}

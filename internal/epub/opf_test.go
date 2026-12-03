package epub

import (
	"errors"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/fb2text"
)

// infoOf returns the description a package file with this metadata gives.
func infoOf(t *testing.T, metadata string) fb2text.BookInfo {
	t.Helper()
	pkg, err := parsePackage([]byte(packageOf(metadata, "ch1.xhtml")))
	if err != nil {
		t.Fatal(err)
	}
	return pkg.info()
}

func TestMetadata(t *testing.T) {
	tests := []struct {
		name     string
		metadata string
		want     fb2text.BookInfo
	}{
		{"EPUB 2", `
			<dc:identifier id="id">urn:uuid:1</dc:identifier>
			<dc:title>The Title</dc:title>
			<dc:creator opf:role="aut" opf:file-as="Doe, Jane">Jane Doe</dc:creator>
			<dc:language>en-GB</dc:language>
			<dc:subject>Fiction</dc:subject>
			<dc:subject>Adventure</dc:subject>
			<meta name="calibre:series" content="The Series"/>
			<meta name="calibre:series_index" content="2"/>
			<meta name="cover" content="cover-image"/>`,
			fb2text.BookInfo{FirstName: "Jane", LastName: "Doe", Title: "The Title", Sequence: "The Series", SequenceNumber: "2", Language: "en-GB", Genre: "Fiction"}},
		{"EPUB 3", `
			<dc:title id="t1">The Title</dc:title>
			<meta refines="#t1" property="title-type">main</meta>
			<dc:creator id="c1">Jane Doe</dc:creator>
			<meta refines="#c1" property="file-as">Doe, Jane</meta>
			<meta refines="#c1" property="role" scheme="marc:relators">aut</meta>
			<dc:language>ru</dc:language>
			<dc:subject>Science fiction</dc:subject>
			<meta property="belongs-to-collection" id="s1">The Series</meta>
			<meta refines="#s1" property="collection-type">series</meta>
			<meta refines="#s1" property="group-position">2</meta>
			<meta property="dcterms:modified">2020-01-01T00:00:00Z</meta>`,
			fb2text.BookInfo{FirstName: "Jane", LastName: "Doe", Title: "The Title", Sequence: "The Series", SequenceNumber: "2", Language: "ru", Genre: "Science fiction"}},
		{"nothing", ``, fb2text.BookInfo{}},

		// titles
		{"the first title", `<dc:title>One</dc:title><dc:title>Two</dc:title>`, fb2text.BookInfo{Title: "One"}},
		{"the main title", `<dc:title id="a">Sub</dc:title><dc:title id="b">Main</dc:title><dc:title id="c">Other</dc:title>
			<meta refines="#a" property="title-type">subtitle</meta><meta refines="#b" property="title-type">main</meta>
			<meta refines="#c" property="title-type">main</meta>`, fb2text.BookInfo{Title: "Main"}},
		{"empty titles do not count", `<dc:title/><dc:title>  </dc:title><dc:title>Real</dc:title>`, fb2text.BookInfo{Title: "Real"}},
		{"white space in a title", "<dc:title>\n  A   long\n\ttitle  </dc:title>", fb2text.BookInfo{Title: "A long title"}},
		{"entities in a title", `<dc:title>Tom &amp; Jerry&nbsp;&mdash; caf&eacute; &#169;</dc:title>`, fb2text.BookInfo{Title: "Tom & Jerry — café ©"}},
		{"old spelling of the elements", `<dc:Title>T</dc:Title><dc:Creator>A B</dc:Creator><dc:Language>en</dc:Language><dc:Subject>S</dc:Subject>`,
			fb2text.BookInfo{FirstName: "A", LastName: "B", Title: "T", Language: "en", Genre: "S"}},
		{"elements inside a title", `<dc:title>A <b>bold</b> title</dc:title>`, fb2text.BookInfo{Title: "A bold title"}},
		// what the text leaves out (fb2text.Invisible) is left out of the
		// description too, a control character of the terminal included;
		// NEL is one, not a space that would split "Doe"
		{"invisible characters", `<dc:title>Ti&#xAD;t&#x200B;le&#x9B;31m &#xFEFF; End</dc:title>
			<dc:creator>Ja&#xAD;ne Do&#x85;e</dc:creator><dc:language>e&#x9B;n</dc:language><dc:subject>F&#x200B;</dc:subject>
			<meta name="calibre:series" content="S&#xAD;eries"/><meta name="calibre:series_index" content="&#xFEFF;2"/>`,
			fb2text.BookInfo{FirstName: "Jane", LastName: "Doe", Title: "Title31m End", Language: "en", Genre: "F", Sequence: "Series", SequenceNumber: "2"}},

		// authors
		{"name is split at its last space", `<dc:creator>Arthur Conan Doyle</dc:creator>`, fb2text.BookInfo{FirstName: "Arthur Conan", LastName: "Doyle"}},
		{"no first name", `<dc:creator>Homer</dc:creator>`, fb2text.BookInfo{LastName: "Homer"}},
		{"name written last name first", `<dc:creator>Doyle, Arthur Conan</dc:creator>`, fb2text.BookInfo{FirstName: "Arthur Conan", LastName: "Doyle"}},
		{"sort name", `<dc:creator opf:file-as="Le Guin, Ursula K.">Ursula K. Le Guin</dc:creator>`, fb2text.BookInfo{FirstName: "Ursula K.", LastName: "Le Guin"}},
		{"sort name without a first name", `<dc:creator opf:file-as="Homer">Homer</dc:creator>`, fb2text.BookInfo{LastName: "Homer"}},
		{"sort name that is not last name first", `<dc:creator opf:file-as="Jane Doe">Jane Doe</dc:creator>`, fb2text.BookInfo{FirstName: "Jane", LastName: "Doe"}},
		{"sort name with a suffix", `<dc:creator opf:file-as="King, Martin Luther, Jr.">Martin Luther King Jr.</dc:creator>`,
			fb2text.BookInfo{FirstName: "Martin Luther, Jr.", LastName: "King"}},
		{"sort name that begins with a comma", `<dc:creator opf:file-as=", Jane">Jane Doe</dc:creator>`, fb2text.BookInfo{FirstName: "Jane", LastName: "Doe"}},
		{"sort name of calibre for several authors", `
			<dc:creator opf:file-as="Pratchett, Terry &amp; Gaiman, Neil" opf:role="aut">Terry Pratchett</dc:creator>
			<dc:creator opf:file-as="Pratchett, Terry &amp; Gaiman, Neil" opf:role="aut">Neil Gaiman</dc:creator>`,
			fb2text.BookInfo{FirstName: "Terry", LastName: "Pratchett"}},
		{"sort names joined with a semicolon", `<dc:creator opf:file-as="Strugatsky, Arkady; Strugatsky, Boris">A. and B. Strugatsky</dc:creator>`,
			fb2text.BookInfo{FirstName: "Arkady", LastName: "Strugatsky"}},
		{"several creators: the first", `<dc:creator>Jane Doe</dc:creator><dc:creator>Richard Roe</dc:creator>`, fb2text.BookInfo{FirstName: "Jane", LastName: "Doe"}},
		{"several creators: the author", `
			<dc:creator opf:role="ill">Ivy Illustrator</dc:creator>
			<dc:creator>No Role</dc:creator>
			<dc:creator opf:role="AUT">Jane Doe</dc:creator>
			<dc:creator opf:role="aut">Second Author</dc:creator>`, fb2text.BookInfo{FirstName: "Jane", LastName: "Doe"}},
		{"several creators: the one without a role", `
			<dc:creator opf:role="trl">Tom Translator</dc:creator>
			<dc:creator>Jane Doe</dc:creator>
			<dc:creator>Richard Roe</dc:creator>`, fb2text.BookInfo{FirstName: "Jane", LastName: "Doe"}},
		{"several creators: nobody is the author", `
			<dc:creator opf:role="edt">Eve Editor</dc:creator>
			<dc:creator opf:role="trl">Tom Translator</dc:creator>`, fb2text.BookInfo{FirstName: "Eve", LastName: "Editor"}},
		{"EPUB 3 role and sort name", `
			<dc:creator id="a">Ivy Illustrator</dc:creator><meta refines="#a" property="role">ill</meta>
			<dc:creator id="b">Ursula K. Le Guin</dc:creator><meta refines="#b" property="role">aut</meta>
			<meta refines="#b" property="file-as">Le Guin, Ursula K.</meta><meta refines="#b" property="file-as">Other, Name</meta>`,
			fb2text.BookInfo{FirstName: "Ursula K.", LastName: "Le Guin"}},
		{"white space in a name", "<dc:creator>  Jane \n  Doe </dc:creator>", fb2text.BookInfo{FirstName: "Jane", LastName: "Doe"}},
		{"contributors are not authors", `<dc:contributor opf:role="bkp">calibre</dc:contributor><dc:publisher>P</dc:publisher>`, fb2text.BookInfo{}},

		// series
		{"calibre series", `<meta content="A Series" name="calibre:series"/><meta name="calibre:series" content="Another"/>`, fb2text.BookInfo{Sequence: "A Series"}},
		{"collection without a type", `<meta property="belongs-to-collection">A Collection</meta>`, fb2text.BookInfo{Sequence: "A Collection"}},
		{"the collection that is a series", `
			<meta property="belongs-to-collection" id="a">A Set</meta><meta refines="#a" property="collection-type">set</meta>
			<meta property="belongs-to-collection" id="b">A Series</meta><meta refines="#b" property="collection-type">series</meta>
			<meta name="calibre:series" content="Calibre"/>`, fb2text.BookInfo{Sequence: "A Series"}},
		{"calibre before a collection that is not said to be a series", `
			<meta property="belongs-to-collection" id="a">A Set</meta><meta refines="#a" property="collection-type">set</meta>
			<meta name="calibre:series" content="Calibre"/>`, fb2text.BookInfo{Sequence: "Calibre"}},
		{"a set is not a series", `
			<meta property="belongs-to-collection" id="a">A List of Great Books</meta><meta refines="#a" property="collection-type">set</meta>`,
			fb2text.BookInfo{}},
		{"the first collection without a type", `
			<meta property="belongs-to-collection" id="a">A Set</meta><meta refines="#a" property="collection-type">set</meta>
			<meta property="belongs-to-collection" id="b">First</meta><meta property="belongs-to-collection" id="c">Second</meta>`,
			fb2text.BookInfo{Sequence: "First"}},

		// the number of the book in its series: from where the name came
		// from, never from another source
		{"calibre series and index", `<meta name="calibre:series_index" content="1.5"/><meta name="calibre:series" content="A Series"/>
			<meta name="calibre:series_index" content="3"/>`, fb2text.BookInfo{Sequence: "A Series", SequenceNumber: "1.5"}},
		{"calibre index without a series", `<meta name="calibre:series_index" content="2"/>`, fb2text.BookInfo{}},
		{"calibre series without an index", `<meta name="calibre:series" content="A Series"/>`, fb2text.BookInfo{Sequence: "A Series"}},
		{"group position of the series", `
			<meta property="belongs-to-collection" id="a">A Set</meta><meta refines="#a" property="collection-type">set</meta>
			<meta refines="#a" property="group-position">7</meta>
			<meta property="belongs-to-collection" id="b">A Series</meta><meta refines="#b" property="collection-type">series</meta>
			<meta refines="#b" property="group-position"> 12 </meta>
			<meta name="calibre:series" content="Calibre"/><meta name="calibre:series_index" content="3"/>`,
			fb2text.BookInfo{Sequence: "A Series", SequenceNumber: "12"}},
		{"a series without a position, calibre with an index", `
			<meta property="belongs-to-collection" id="b">A Series</meta><meta refines="#b" property="collection-type">series</meta>
			<meta name="calibre:series" content="Calibre"/><meta name="calibre:series_index" content="3"/>`,
			fb2text.BookInfo{Sequence: "A Series"}},
		{"calibre before a collection without a type", `
			<meta property="belongs-to-collection" id="a">Untyped</meta><meta refines="#a" property="group-position">9</meta>
			<meta name="calibre:series" content="Calibre"/><meta name="calibre:series_index" content="3"/>`,
			fb2text.BookInfo{Sequence: "Calibre", SequenceNumber: "3"}},
		{"group position of the first collection without a type", `
			<meta property="belongs-to-collection" id="b">First</meta><meta refines="#b" property="group-position">4</meta>
			<meta property="belongs-to-collection" id="c">Second</meta><meta refines="#c" property="group-position">5</meta>`,
			fb2text.BookInfo{Sequence: "First", SequenceNumber: "4"}},
		{"a position of several numbers", `
			<meta property="belongs-to-collection" id="p">Physical Review D</meta><meta refines="#p" property="collection-type">series</meta>
			<meta refines="#p" property="group-position">98.4</meta>`,
			fb2text.BookInfo{Sequence: "Physical Review D", SequenceNumber: "98.4"}},
		{"empty values", `<meta name="calibre:series" content=""/><meta property="belongs-to-collection"> </meta><dc:language/><dc:subject> </dc:subject>
			<meta refines="" property="x">y</meta><meta property="other">z</meta>
			<meta name="calibre:series_index" content=" "/>`, fb2text.BookInfo{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := infoOf(t, tt.metadata); got != tt.want {
				t.Errorf("info = %+v\nwant   %+v", got, tt.want)
			}
		})
	}
}

func TestSplitName(t *testing.T) {
	tests := []struct {
		name, fileAs, first, last string
	}{
		{"Jane Doe", "", "Jane", "Doe"},
		{"Jane Doe", "Doe, Jane", "Jane", "Doe"},
		{"J. R. R. Tolkien", "", "J. R. R.", "Tolkien"},
		{"Voltaire", "", "", "Voltaire"},
		{"Voltaire", "Voltaire", "", "Voltaire"},
		{"", "", "", ""},
		{"Jane Doe", "Doe,", "", "Doe"},
		{"Jane Doe", " & Roe, Richard", "Jane", "Doe"},
	}
	for _, tt := range tests {
		if first, last := splitName(tt.name, tt.fileAs); first != tt.first || last != tt.last {
			t.Errorf("splitName(%q, %q) = %q, %q; want %q, %q", tt.name, tt.fileAs, first, last, tt.first, tt.last)
		}
	}
}

func TestManifestAndSpine(t *testing.T) {
	pkg, err := parsePackage([]byte(`<package>
		<manifest>
			<item id="a" href="a.xhtml" media-type="application/xhtml+xml"/>
			<item id="b" href="b.xhtml" MEDIA-TYPE="text/html" properties="nav"/>
			<item id="a" href="again.xhtml"/>
			<item href="no-id.xhtml"/>
		</manifest>
		<spine toc="ncx">
			<itemref idref="a"/>
			<itemref idref="b" linear="no"/>
			<itemref idref="c" linear=" NO "/>
			<itemref idref="d" linear="yes"/>
		</spine>
	</package>`))
	if err != nil {
		t.Fatal(err)
	}

	if len(pkg.manifest) != 2 || pkg.manifest["a"] != (manifestItem{href: "a.xhtml", mediaType: "application/xhtml+xml"}) ||
		pkg.manifest["b"] != (manifestItem{href: "b.xhtml", mediaType: "text/html", properties: "nav"}) {
		t.Errorf("manifest = %+v", pkg.manifest)
	}
	want := []spineItem{{"a", true}, {"b", false}, {"c", false}, {"d", true}}
	if len(pkg.spine) != len(want) {
		t.Fatalf("spine = %+v, want %+v", pkg.spine, want)
	}
	for i := range want {
		if pkg.spine[i] != want[i] {
			t.Errorf("spine[%d] = %+v, want %+v", i, pkg.spine[i], want[i])
		}
	}
}

// What was read of a package file before it breaks off is kept.
func TestDamagedPackage(t *testing.T) {
	whole := packageOf(plainMetadata+`<dc:subject>Late</dc:subject>`, "ch1.xhtml")
	cut := whole[:strings.Index(whole, "<dc:subject>")+len("<dc:subject>La")]

	pkg, err := parsePackage([]byte(cut))
	if err == nil {
		t.Fatal("no error for a package file that is cut off")
	}
	want := fb2text.BookInfo{FirstName: "Jane", LastName: "Doe", Title: "A Book", Language: "en"}
	if got := pkg.info(); got != want {
		t.Errorf("info = %+v, want %+v", got, want)
	}

	// The same through Parse: the error says which file, and what it is.
	info, lines, err := parse(epubOf(t, cut, entry{"ch1.xhtml", page("<p>Text.</p>")}))
	var damage *fb2text.DamagedError
	if !errors.As(err, &damage) {
		t.Fatalf("error = %v, want a DamagedError", err)
	}
	if !strings.HasPrefix(err.Error(), "the book is damaged: OEBPS/content.opf: ") {
		t.Errorf("error = %q", err)
	}
	if info != want || len(lines) != 0 {
		t.Errorf("info = %+v, lines = %q; want %+v and no lines", info, lines, want)
	}
}

// Faults of the XML that the lenient mode reads over.
func TestSloppyPackage(t *testing.T) {
	pkg, err := parsePackage([]byte(`<package><metadata>
		<dc:title>Fish & Chips &unknown; &copy</dc:title>
		<dc:creator opf:role=aut>Jane Doe</dc:creator>
		</metadata><manifest><item id=a href="a.xhtml"></item></manifest><spine><itemref idref=a></itemref></spine></package>`))
	if err != nil {
		t.Fatalf("error = %v", err)
	}
	want := fb2text.BookInfo{FirstName: "Jane", LastName: "Doe", Title: "Fish & Chips &unknown; &copy"}
	if got := pkg.info(); got != want {
		t.Errorf("info = %+v, want %+v", got, want)
	}
	if len(pkg.spine) != 1 || pkg.manifest["a"].href != "a.xhtml" {
		t.Errorf("manifest = %+v, spine = %+v", pkg.manifest, pkg.spine)
	}
}

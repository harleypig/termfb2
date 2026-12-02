package fb2text

import (
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// parseDescription parses a book with the given content of <description>.
func parseDescription(t *testing.T, description string) BookInfo {
	t.Helper()
	doc := `<?xml version="1.0" encoding="UTF-8"?>` + "\n<FictionBook><description>" + description +
		"</description><body><section><p>Text.</p></section></body></FictionBook>"

	info, lines, err := ParseBook(testsupport.TempFile(t, "book.fb2", []byte(doc)), true)
	if err != nil {
		t.Fatalf("%s: %v", description, err)
	}
	checkParsed(t, lines, "{{section}}", "Text.")

	// Reading the description alone gives the same.
	alone, _, err := ParseBook(testsupport.TempFile(t, "alone.fb2", []byte(doc)), false)
	if err != nil {
		t.Fatalf("%s: %v", description, err)
	}
	if alone != info {
		t.Errorf("%s\nwithout the body: %+v, with it: %+v", description, alone, info)
	}
	return info
}

func author(first, last string) string {
	s := "<author>"
	if first != "" {
		s += "<first-name>" + first + "</first-name>"
	}
	if last != "" {
		s += "<last-name>" + last + "</last-name>"
	}
	return s + "</author>"
}

// A book with several authors or genres is described by the first of each
// (#100). The last one was taken, and where one author had only a first name
// and another only a last name, a person who does not exist.
func TestParseBookFirstAuthorAndGenre(t *testing.T) {
	const rest = "<book-title>Sample Book</book-title><lang>en</lang>"
	want := BookInfo{FirstName: "Jane", LastName: "Doe", Title: "Sample Book", Language: "en", Genre: "sf"}

	tests := []struct {
		name, titleInfo string
		want            BookInfo
	}{
		{"one of each", "<genre>sf</genre>" + author("Jane", "Doe") + rest, want},
		{"two authors", "<genre>sf</genre>" + author("Jane", "Doe") + author("John", "Smith") + rest, want},
		{"three authors, apart", author("Jane", "Doe") + "<genre>sf</genre>" + author("John", "Smith") + rest + author("Mary", "Major"), want},
		{"two genres", "<genre>sf</genre><genre>adventure</genre>" + author("Jane", "Doe") + rest, want},
		{"genres apart", "<genre>sf</genre>" + author("Jane", "Doe") + "<genre>adventure</genre>" + rest + "<genre>prose</genre>", want},
		{"an empty genre first", "<genre></genre><genre> </genre><genre>sf</genre><genre>adventure</genre>" + author("Jane", "Doe") + rest, want},

		// The names of one author are not mixed with those of another.
		{
			"first name only, then a full name",
			"<genre>sf</genre>" + author("Jane", "") + author("John", "Smith") + rest,
			BookInfo{FirstName: "Jane", Title: "Sample Book", Language: "en", Genre: "sf"},
		},
		{
			"last name only, then a full name",
			"<genre>sf</genre>" + author("", "Doe") + author("John", "Smith") + rest,
			BookInfo{LastName: "Doe", Title: "Sample Book", Language: "en", Genre: "sf"},
		},
		{
			"last name before first name",
			"<genre>sf</genre><author><last-name>Doe</last-name><middle-name>Q.</middle-name><first-name>Jane</first-name></author>" +
				author("John", "Smith") + rest,
			want,
		},

		// An author without a name is not the author while another has one.
		{
			"a nickname only, then a name",
			"<genre>sf</genre><author><nickname>jd</nickname></author>" + author("Jane", "Doe") + author("John", "Smith") + rest,
			want,
		},
		{
			"empty names, then a name",
			"<genre>sf</genre><author><first-name> </first-name><last-name/></author><author/>" + author("Jane", "Doe") + author("John", "Smith") + rest,
			want,
		},

		// A translator is not an author.
		{
			"a translator",
			"<genre>sf</genre>" + author("Jane", "Doe") + rest +
				"<translator><first-name>John</first-name><last-name>Smith</last-name></translator>",
			want,
		},
		{
			"a translator and no author",
			"<genre>sf</genre>" + rest + "<translator><first-name>John</first-name><last-name>Smith</last-name></translator>",
			BookInfo{Title: "Sample Book", Language: "en", Genre: "sf"},
		},
	}
	for _, test := range tests {
		if got := parseDescription(t, "<title-info>"+test.titleInfo+"</title-info>"); got != test.want {
			t.Errorf("%s: info = %+v, want %+v", test.name, got, test.want)
		}
	}
}

// The description of the book is <title-info>. The other parts describe
// something else: <src-title-info> the original the book was translated
// from, <document-info> the file and who made it, <publish-info> the paper
// book. Nothing of them is the author, the title or the sequence of the book
// (#100); a sequence in any of them replaced the one of the book.
func TestParseBookSequence(t *testing.T) {
	const titleInfo = "<genre>sf</genre>" + `<author><first-name>Jane</first-name><last-name>Doe</last-name></author>` +
		"<book-title>Sample Book</book-title><lang>en</lang>"
	const (
		source = `<src-title-info><genre>prose</genre><author><first-name>Жанна</first-name><last-name>Доу</last-name></author>` +
			`<book-title>Образец</book-title><lang>ru</lang><sequence name="Образцы" number="3"/></src-title-info>`
		document = `<document-info><author><first-name>File</first-name><last-name>Maker</last-name></author>` +
			`<program-used>a tool</program-used></document-info>`
		publish = `<publish-info><book-name>Sample Book, Paperback</book-name><publisher>Publisher</publisher>` +
			`<sequence name="Pocket Library" number="12"/></publish-info>`
	)
	info := func(sequence, number string) BookInfo {
		return BookInfo{FirstName: "Jane", LastName: "Doe", Title: "Sample Book", Language: "en", Genre: "sf", Sequence: sequence, SequenceNumber: number}
	}

	tests := []struct {
		name, description string
		sequence, number  string
	}{
		{"none", "<title-info>" + titleInfo + "</title-info>", "", ""},
		{"the book's own", "<title-info>" + titleInfo + `<sequence name="Samples" number="3"/></title-info>`, "Samples", "3"},
		{
			"the book's own, then the others",
			"<title-info>" + titleInfo + `<sequence name="Samples" number="3"/></title-info>` + source + document + publish,
			"Samples", "3",
		},
		{"only the publisher's", "<title-info>" + titleInfo + "</title-info>" + publish, "", ""},
		{"only the original's", "<title-info>" + titleInfo + "</title-info>" + source, "", ""},
		{"none of the book, the others have one", "<title-info>" + titleInfo + "</title-info>" + source + document + publish, "", ""},

		// Of several, the first one. A sequence inside a sequence is a part
		// of it: the book is in the outer one, and has its number.
		{
			"two",
			"<title-info>" + titleInfo + `<sequence name="Samples" number="3"/><sequence name="Other Samples" number="1"/></title-info>`,
			"Samples", "3",
		},
		{
			"one inside another",
			"<title-info>" + titleInfo + `<sequence name="Samples"><sequence name="Part Two" number="3"/></sequence></title-info>`,
			"Samples", "",
		},
		{
			"one inside another, both with a number",
			"<title-info>" + titleInfo + `<sequence name="Samples" number="2"><sequence name="Part Two" number="3"/></sequence></title-info>`,
			"Samples", "2",
		},
		{
			"one without a name first",
			"<title-info>" + titleInfo + `<sequence number="1"/><sequence name="" number="2"/><sequence name="  "/><sequence name="Samples"/></title-info>`,
			"Samples", "",
		},
		{
			"a number without a name, then one with both",
			"<title-info>" + titleInfo + `<sequence number="1"/><sequence name="Samples" number="4"/></title-info>`,
			"Samples", "4",
		},
		{"before the rest", `<title-info><sequence name="Samples"/>` + titleInfo + "</title-info>" + publish, "Samples", ""},

		// The name and the number are read as the other values are: no
		// spaces around them, and one where there are several.
		{"spaces around the name", "<title-info>" + titleInfo + `<sequence name="  Samples  " number=" 3 "/></title-info>`, "Samples", "3"},
		{
			"white space in the name",
			"<title-info>" + titleInfo + "<sequence name=\"\tThe   Sample\n    Books \" number=\"3\"/></title-info>",
			"The Sample Books", "3",
		},
		{"any characters", "<title-info>" + titleInfo + `<sequence name="Tom &amp; Jerry &lt;1&gt; {{title}}"/></title-info>`, "Tom & Jerry <1> {{title}}", ""},

		// The number is kept as the book gives it; the library decides what
		// it is worth when it sorts.
		{"a fraction", "<title-info>" + titleInfo + `<sequence name="Samples" number="1.5"/></title-info>`, "Samples", "1.5"},
		{"zero", "<title-info>" + titleInfo + `<sequence name="Samples" number="0"/></title-info>`, "Samples", "0"},
		{"not a number", "<title-info>" + titleInfo + `<sequence name="Samples" number="II"/></title-info>`, "Samples", "II"},
		{"an empty number", "<title-info>" + titleInfo + `<sequence name="Samples" number=""/></title-info>`, "Samples", ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got, want := parseDescription(t, test.description), info(test.sequence, test.number); got != want {
				t.Errorf("info = %+v, want %+v", got, want)
			}
		})
	}

	// A <sequence> in the text of the book is nothing.
	_, lines, err := ParseBook(testsupport.TempFile(t, "book.fb2", []byte(`<?xml version="1.0" encoding="UTF-8"?>
<FictionBook><description><title-info>`+titleInfo+`</title-info></description>
<body><section><sequence name="Stray"/><p>Text.</p></section></body></FictionBook>`)), true)
	if err != nil {
		t.Fatal(err)
	}
	checkParsed(t, lines, "{{section}}", "Text.")
}

// A paragraph with nothing but non-breaking spaces asks for an empty line,
// and is one (#100), as it is for the EPUB parser. It was a line of text that
// could not be seen: an indented one, or a centred one in a title.
func TestParseBookNoBreakSpaceParagraph(t *testing.T) {
	const nbsp = " "

	checkLines(t, "<section><p>One.</p><p>&#160;</p><p>Two.</p></section>", "{{section}}", "One.", "", "Two.")
	checkLines(t, "<section><p>One.</p><p>"+nbsp+"</p><p>&#xA0;&#xA0;</p><p>Two.</p></section>", "{{section}}", "One.", "", "", "Two.")
	// with white space around and between them
	checkLines(t, "<section><p>One.</p><p> &#160; &#160;\n</p><p>Two.</p></section>", "{{section}}", "One.", "", "Two.")
	// inside the tags of a line
	checkLines(t, "<section><p>One.</p><p><emphasis>&#160;</emphasis></p><p><strong> <sub>&#160;</sub> </strong></p><p>Two.</p></section>",
		"{{section}}", "One.", "", "", "Two.")
	// in a title and in an epigraph, and the other tags that make a line
	checkLines(t, "<title><p>Part One</p><p>&#160;</p><p>Chapter One</p></title>"+
		"<epigraph><p>Words.</p><p>&#160;</p><text-author>&#160;</text-author></epigraph>"+
		"<section><subtitle>&#160;</subtitle><poem><stanza><v>A verse</v><v>&#160;</v></stanza></poem></section>",
		"{{title}}Part One", "", "{{title}}Chapter One", "{{epi}}Words.", "", "",
		"{{section}}", "", "A verse", "")

	// Next to text it is a character of the text.
	sameLines(t, parseBody(t, "<section><p>10&#160;km</p><p>&#160;Indented.</p><p>A dash&#160;</p><p>- <emphasis>&#160;</emphasis> -</p></section>"), []Line{
		{Kind: SectionStart},
		{Text: "10" + nbsp + "km"},
		{Text: nbsp + "Indented."},
		{Text: "A dash" + nbsp},
		{Text: "- " + nbsp + " -", Emphasis: []Span{{2, 4}}},
	})

	// Nothing of it is a line outside a body, or a value of the description.
	info := parseDescription(t, "<title-info><genre>&#160;</genre><author><first-name>&#160;</first-name><last-name>Doe</last-name></author>"+
		"<annotation><p>&#160;</p></annotation><book-title>Sample Book</book-title></title-info>")
	if want := (BookInfo{FirstName: nbsp, LastName: "Doe", Title: "Sample Book", Genre: nbsp}); info != want {
		t.Errorf("info = %+v, want %+v", info, want)
	}

	// What is shown: one empty line, as for <empty-line/>.
	for _, justify := range []bool{false, true} {
		got, err := FormatBook(parseBody(t, "<section><p>One.</p><p>&#160;</p><p>Two.</p></section>"), 20, justify)
		if err != nil {
			t.Fatal(err)
		}
		want, err := FormatBook(parseBody(t, "<section><p>One.</p><empty-line/><p>Two.</p></section>"), 20, justify)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("justify %v: formatted text:\n%q\nwant what <empty-line/> gives:\n%q", justify, got, want)
		}
	}
}

// A CDATA section is text as any other, and one that holds nothing is
// nothing (#100): it added a space between the text around it.
func TestParseBookCDATA(t *testing.T) {
	p := func(content string) string { return "<section><p>" + content + "</p></section>" }

	checkLines(t, p("a<![CDATA[]]>b"), "{{section}}", "ab")
	checkLines(t, p("a<![CDATA[]]><![CDATA[]]>b<![CDATA[]]>"), "{{section}}", "ab")
	checkLines(t, p("<![CDATA[]]>a b<![CDATA[]]>"), "{{section}}", "a b")
	checkLines(t, p("<![CDATA[]]>"), "{{section}}")
	checkLines(t, p("<emphasis>a<![CDATA[]]></emphasis>b"), "{{section}}", "{{emon}}a{{emoff}}b")

	// with text in it
	checkLines(t, p("a<![CDATA[b]]>c"), "{{section}}", "abc")
	checkLines(t, p("a<![CDATA[ ]]>b"), "{{section}}", "a b")
	checkLines(t, p("a <![CDATA[ ]]> b"), "{{section}}", "a b")
	checkLines(t, p("if <![CDATA[a < b && c > d]]> then"), "{{section}}", "if a < b && c > d then")
	sameLines(t, parseBody(t, p("<![CDATA[<p>{{title}} &amp;</p>]]>")), []Line{
		{Kind: SectionStart}, {Text: "<p>{{title}} &amp;</p>"},
	})

	// in the description
	info := parseDescription(t, "<title-info><genre>s<![CDATA[]]>f</genre><book-title>Sample<![CDATA[ & ]]>Book</book-title></title-info>")
	if want := (BookInfo{Title: "Sample & Book", Genre: "sf"}); info != want {
		t.Errorf("info = %+v, want %+v", info, want)
	}
}

package fb2text

import (
	"fmt"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

func TestLineString(t *testing.T) {
	tests := []struct {
		line Line
		want string
	}{
		{Line{}, "paragraph ||"},
		{Line{Text: "Some text."}, "paragraph |Some text.|"},
		{Line{Kind: Title, Text: "Chapter One"}, "title |Chapter One|"},
		{Line{Kind: Epigraph, Text: "Words."}, "epigraph |Words.|"},
		{Line{Kind: EpigraphAuthor, Text: "Somebody"}, "epigraph author |Somebody|"},
		{Line{Kind: SectionStart}, "section"},
		{Line{Kind: EmptyLine}, "empty line"},
		{Line{Text: "Some strong words.", Emphasis: []Span{{5, 11}}}, `paragraph |Some strong words.| [5:11 "strong"]`},
		// positions are counted in bytes
		{Line{Text: "Это важно, да.", Emphasis: []Span{{0, 6}, {7, 17}}}, `paragraph |Это важно, да.| [0:6 "Это"] [7:17 "важно"]`},
		// what should not be is shown and does no harm
		{Line{Kind: SectionStart, Text: "x"}, "section |x|"},
		{Line{Text: "abc", Emphasis: []Span{{2, 9}, {2, 1}, {-1, 2}}}, "paragraph |abc| [2:9 outside the text] [2:1 outside the text] [-1:2 outside the text]"},
		{Line{Kind: 77, Text: "x"}, "kind 77 |x|"},
	}
	for _, tt := range tests {
		if got := tt.line.String(); got != tt.want {
			t.Errorf("String() = %q, want %q", got, tt.want)
		}
	}
}

// %#v shows what a line carries beside what String shows, and only what
// it carries (#160), down to a slice of lines. Red if GoString leaves out
// one of the fields, or prints one that is empty.
func TestLineGoString(t *testing.T) {
	plain := Line{Text: "a b"}
	if got, want := fmt.Sprintf("%#v", plain), "paragraph |a b|"; got != want {
		t.Errorf("a plain line: %q, want %q", got, want)
	}

	full := Line{
		Text: "a b", Emphasis: []Span{{0, 1}}, Box: BoxStart,
		Marks:    []Mark{{Span: Span{0, 1}, Kind: Emphasised}},
		Links:    []Link{{Span: Span{2, 3}, Href: "#n1", Note: true}},
		Block:    VerseBlock,
		Break:    true,
		Note:     "n2",
		Pictures: []Picture{{At: 1, Ref: "p.png"}},
	}
	got := fmt.Sprintf("%#v", []Line{full})
	for _, want := range []string{
		`paragraph |a b| [0:1 "a"] {box start}`,
		"marks [{Span:{Start:0 End:1} Kind:emphasised Look:0 Name:}]",
		"links [{Span:{Start:2 End:3} Href:#n1 Note:true",
		" block 1", " break", ` note "n2"`,
		"pictures [{At:1 Place:0 Ref:p.png",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("%%#v of a line with everything: %s\nwant it to hold %q", got, want)
		}
	}
}

// A book whose own text looks like the marks the lines once carried inside
// them: {{title}}, {{emon}} and the like (#89). Every "{{...}}" was removed
// from the text, a paragraph that began with one of them was taken for what
// the mark stood for, and after emphasised text everything up to a "}}" was
// lost, a single "}" right behind it as well.
const bracketsBook = `<?xml version="1.0" encoding="UTF-8"?>
<FictionBook>
  <description>
    <title-info>
      <author><first-name>{{emon}}Jane</first-name><last-name>Doe{{emoff}}</last-name></author>
      <book-title>{{title}}Templates: {{name}}</book-title>
    </title-info>
  </description>
  <body>
    <title><p>{{title}}Templates: {{name}}</p></title>
    <epigraph><p>{{epi}}An epigraph, {{x}}</p><text-author>{{epiauth}}Its author</text-author></epigraph>
    <section>
      <title><p>{{section}}</p></title>
      <p>Hello, {{name}}, and {{emon}}this{{emoff}} too.</p>
      <p>{{title}}Not a title</p>
      <p>{{section}}</p>
      <p>{{epi}}Not an epigraph</p>
      <p>{{epiauth}}Nor its author</p>
      <p>An <emphasis>emphasised</emphasis> word, and }} after it.</p>
      <p>\textbf{<strong>bold</strong>}</p>
      <p>{{</p>
      <p>}}</p>
      <p>{{}}</p>
    </section>
  </body>
</FictionBook>
`

func TestParseBookBrackets(t *testing.T) {
	info, lines, err := ParseBook(testsupport.TempFile(t, "book.fb2", []byte(bracketsBook)), true)
	if err != nil {
		t.Fatal(err)
	}
	if want := (BookInfo{FirstName: "{{emon}}Jane", LastName: "Doe{{emoff}}", Title: "{{title}}Templates: {{name}}"}); info != want {
		t.Errorf("info = %+v, want %+v", info, want)
	}

	// The text is the text of the book, and what a line is does not depend
	// on it.
	sameLines(t, lines, []Line{
		{Kind: Title, Text: "{{title}}Templates: {{name}}"},
		{Kind: Epigraph, Text: "{{epi}}An epigraph, {{x}}"},
		{Kind: EpigraphAuthor, Text: "{{epiauth}}Its author"},
		{Kind: SectionStart},
		{Kind: Title, Text: "{{section}}"},
		{Kind: Paragraph, Text: "Hello, {{name}}, and {{emon}}this{{emoff}} too."},
		{Kind: Paragraph, Text: "{{title}}Not a title"},
		{Kind: Paragraph, Text: "{{section}}"},
		{Kind: Paragraph, Text: "{{epi}}Not an epigraph"},
		{Kind: Paragraph, Text: "{{epiauth}}Nor its author"},
		{Kind: Paragraph, Text: "An emphasised word, and }} after it.", Emphasis: []Span{{3, 13}}},
		{Kind: Paragraph, Text: `\textbf{bold}`, Emphasis: []Span{{8, 12}}},
		{Kind: Paragraph, Text: "{{"},
		{Kind: Paragraph, Text: "}}"},
		{Kind: Paragraph, Text: "{{}}"},
	})

	// All of it is shown, each line as what it is.
	const width = 60
	for _, justify := range []bool{false, true} {
		got, err := FormatBook(lines, width, justify)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{
			center("{{title}}Templates: {{name}}", width),
			strings.Repeat(" ", width-len("{{epi}}An epigraph, {{x}}")) + "{{epi}}An epigraph, {{x}}",
			strings.Repeat(" ", width-len("{{epi}}An epigraph, {{x}}")) + "{{epiauth}}Its author",
			"",
			center("{{section}}", width),
			"  Hello, {{name}}, and {{emon}}this{{emoff}} too.",
			"  {{title}}Not a title",
			"  {{section}}",
			"  {{epi}}Not an epigraph",
			"  {{epiauth}}Nor its author",
			"  An emphasised word, and }} after it.",
			`  \textbf{bold}`,
			"  {{",
			"  }}",
			"  {{}}",
		}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("justify %v: formatted text:\n%q\nwant:\n%q", justify, got, want)
		}
	}
}

// FormatBook goes by the kind of a line alone and shows any text as it is,
// at every width.
func TestFormatBookBrackets(t *testing.T) {
	const text = "{{title}}{{emon}}text{{emoff}} with {{name}} and {{section}} and }} and {{ in it"
	// a narrow line cuts a long word, so the spaces are left out of account
	letters := func(s string) string { return strings.ReplaceAll(s, " ", "") }

	for _, kind := range []LineKind{Paragraph, Title, Epigraph, EpigraphAuthor} {
		for _, width := range []int{MinWidth, 33, 60, 200} {
			for _, justify := range []bool{false, true} {
				got, err := FormatBook([]Line{{Kind: kind, Text: text}}, width, justify)
				if err != nil {
					t.Fatal(err)
				}
				if shown := letters(strings.Join(got, "")); shown != letters(text) {
					t.Errorf("%v at width %d, justify %v: shown is %q, want all of %q", kind, width, justify, got, text)
				}
			}
		}
	}

	// The start of a section is one, and a paragraph that reads like one is
	// a paragraph.
	got, err := FormatBook([]Line{{Text: "Before."}, {Kind: SectionStart}, {Text: "{{section}}"}, {Text: "{{epi}}"}}, 40, false)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"  Before.", "", "  {{section}}", "  {{epi}}"}; strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("formatted text: %q, want %q", got, want)
	}
}

// The description holds the text of its tags and nothing else: emphasis in
// it used to leave a mark in the title.
func TestParseBookEmphasisInDescription(t *testing.T) {
	const doc = `<?xml version="1.0" encoding="UTF-8"?>
<FictionBook><description><title-info>
<genre><emphasis>sf</emphasis></genre>
<author><first-name>Ja<strong>ne</strong></first-name><last-name><emphasis>Doe</emphasis></last-name></author>
<book-title>A <emphasis>Sample</emphasis> Book</book-title>
<lang><strong>en</strong></lang>
</title-info></description><body><section><p>Text.</p></section></body></FictionBook>`

	info, lines, err := ParseBook(testsupport.TempFile(t, "book.fb2", []byte(doc)), true)
	if err != nil {
		t.Fatal(err)
	}
	if want := (BookInfo{FirstName: "Jane", LastName: "Doe", Title: "A Sample Book", Language: "en", Genre: "sf"}); info != want {
		t.Errorf("info = %+v, want %+v", info, want)
	}
	checkParsed(t, lines, "{{section}}", "Text.")
}

// What is emphasised is told by its place in the text, in bytes.
func TestParseBookEmphasis(t *testing.T) {
	sameLines(t, parseBody(t, `<section>
<p>Some <emphasis>emphasised</emphasis> and <strong>strong</strong> words.</p>
<p>Это <strong>важно</strong>, да.</p>
</section>`), []Line{
		{Kind: SectionStart},
		{Text: "Some emphasised and strong words.", Emphasis: []Span{{5, 15}, {20, 26}}},
		{Text: "Это важно, да.", Emphasis: []Span{{7, 17}}},
	})

	checkLines(t, "<section><p><emphasis>All of it.</emphasis></p></section>", "{{section}}", "{{emon}}All of it.{{emoff}}")
	checkLines(t, "<section><p>At the <strong>end</strong></p></section>", "{{section}}", "At the {{emon}}end{{emoff}}")
	// emphasis inside emphasis is one emphasised part
	checkLines(t, "<section><p>a<emphasis>b<strong>c</strong>d</emphasis>e</p></section>", "{{section}}", "a{{emon}}bcd{{emoff}}e")
	checkLines(t, "<section><p><strong><emphasis>a</emphasis></strong>b</p></section>", "{{section}}", "{{emon}}a{{emoff}}b")
	// two that touch are two
	sameLines(t, parseBody(t, "<section><p><emphasis>a</emphasis><strong>b</strong>c</p></section>"), []Line{
		{Kind: SectionStart},
		{Text: "abc", Emphasis: []Span{{0, 1}, {1, 2}}},
	})
	// emphasis without text is none
	checkLines(t, "<section><p>a<emphasis></emphasis>b<strong><emphasis></emphasis></strong>c</p></section>", "{{section}}", "abc")
	// the text of other tags inside emphasis is emphasised too
	checkLines(t, `<section><p>x<emphasis>y<sub>2</sub><a l:href="#n">[1]</a></emphasis>z</p></section>`,
		"{{section}}", "x{{emon}}y2[1]{{emoff}}z")
	// in every kind of line
	checkLines(t, "<title><p>A <emphasis>title</emphasis></p></title>"+
		"<epigraph><p>An <strong>epigraph</strong></p><text-author><emphasis>Its</emphasis> author</text-author></epigraph>",
		"{{title}}A {{emon}}title{{emoff}}", "{{epi}}An {{emon}}epigraph{{emoff}}", "{{epiauth}}{{emon}}Its{{emoff}} author")
}

// A tag without text is no line, whatever it is (#96). A line of a title or
// of an epigraph without text was one, and so was a paragraph with nothing
// but emphasis in it: FormatBook made a line of spaces as wide as the screen
// of the first, and a line of two spaces of the last.
func TestParseBookLinesWithoutText(t *testing.T) {
	const image = `<image l:href="#picture.png"/>`

	// a paragraph without text
	checkLines(t, "<section><p></p><p>   </p><p>\n</p><p/><subtitle/><p>Text.</p></section>", "{{section}}", "Text.")
	// a line of a title or of an epigraph
	checkLines(t, "<title><p></p></title><epigraph><p></p><text-author></text-author></epigraph><section><p>Text.</p></section>",
		"{{section}}", "Text.")
	checkLines(t, "<title><p/><p> </p><p>"+image+"</p></title><epigraph><p>\n</p><text-author> <sub> </sub> </text-author></epigraph>"+
		"<section><title><p></p></title><p>Text.</p></section>",
		"{{section}}", "Text.")
	// a paragraph with nothing but emphasis without text
	checkLines(t, "<section><p><emphasis></emphasis></p><p><strong> </strong></p><p> <emphasis>"+image+"</emphasis> </p>"+
		"<p><strong><emphasis>\n</emphasis></strong></p><p>Text.</p></section>",
		"{{section}}", "Text.")
	checkLines(t, "<title><p><emphasis></emphasis></p></title><epigraph><p><strong> </strong></p>"+
		"<text-author><emphasis></emphasis></text-author></epigraph>")
	// the other tags that make a line
	checkLines(t, "<section><subtitle> </subtitle><poem><stanza><v></v><v><emphasis/></v></stanza><text-author/></poem>"+
		"<cite><p/><text-author> </text-author></cite><table><tr><th/><td> </td></tr></table></section>", "{{section}}")

	// The lines with text around them are as they were.
	checkLines(t, "<title><p>Part One</p><p></p><p>Chapter One</p><p><emphasis/></p></title>"+
		"<epigraph><p></p><p>Words.</p><p> </p><text-author></text-author><text-author>Somebody</text-author></epigraph>",
		"{{title}}Part One", "{{title}}Chapter One", "{{epi}}Words.", "{{epiauth}}Somebody")

	// What a book asks for stays: an empty line where <empty-line/> is, in a
	// title and in an epigraph as well, and the start of a section, also of
	// one that has nothing in it.
	checkLines(t, "<title><p>A</p><empty-line/><p>B</p></title><epigraph><p>C</p><empty-line/><text-author>D</text-author></epigraph>"+
		"<section><p>a</p><empty-line/><p></p><empty-line/><p>b</p></section><section></section><section><title><p/></title><empty-line/></section>",
		"{{title}}A", "", "{{title}}B", "{{epi}}C", "", "{{epiauth}}D",
		"{{section}}", "a", "", "", "b", "{{section}}", "{{section}}", "")

	// What is shown: nothing where there is no text.
	const width = 20
	for _, justify := range []bool{false, true} {
		got, err := FormatBook(parseBody(t, "<title><p>Title</p><p></p></title><epigraph><p></p><p>Words.</p></epigraph>"+
			"<section><p><emphasis></emphasis></p><p>Text.</p></section>"), width, justify)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{center("Title", width), strings.Repeat(" ", width-len("Words.")) + "Words.", "", "  Text."}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("justify %v: formatted text:\n%q\nwant:\n%q", justify, got, want)
		}
	}
}

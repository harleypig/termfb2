package epub

import (
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/fb2text"

	"github.com/harleypig/termreader/internal/testsupport"
)

// A book whose own text looks like the marks the lines once carried inside
// them: {{title}}, {{emon}} and the like (#89). Every "{{...}}" was removed
// from the text, a paragraph that began with one of them was taken for what
// the mark stood for, and after emphasised text everything up to a "}}" was
// lost, a single "}" right behind it as well.
func TestBracketsInText(t *testing.T) {
	_, lines := mustParse(t, testsupport.Bodies(t, plainMetadata, `<h1>{{title}}Templates: {{name}}</h1>
<div class="epigraph"><p>{{epi}}An epigraph, {{x}}</p><p class="attribution">{{epiauth}}Its author</p></div>
<p>Hello, {{name}}, and {{emon}}this{{emoff}} too.</p>
<p>{{title}}Not a title</p>
<p>{{section}}</p>
<p>{{epi}}Not an epigraph</p>
<p>{{epiauth}}Nor its author</p>
<p>An <em>emphasised</em> word, and }} after it.</p>
<p>\textbf{<b>bold</b>}</p>
<ul><li>{{title}}in a list</li></ul>
<p>{{</p>
<p>}}</p>
<p>{{}}</p>`))

	// The text is the text of the book, and what a line is does not depend
	// on it.
	sameLines(t, lines, []fb2text.Line{
		{Kind: fb2text.SectionStart},
		{Kind: fb2text.Title, Text: "{{title}}Templates: {{name}}"},
		{Kind: fb2text.Epigraph, Text: "{{epi}}An epigraph, {{x}}"},
		{Kind: fb2text.EpigraphAuthor, Text: "{{epiauth}}Its author"},
		{Kind: fb2text.Paragraph, Text: "Hello, {{name}}, and {{emon}}this{{emoff}} too."},
		{Kind: fb2text.Paragraph, Text: "{{title}}Not a title"},
		{Kind: fb2text.Paragraph, Text: "{{section}}"},
		{Kind: fb2text.Paragraph, Text: "{{epi}}Not an epigraph"},
		{Kind: fb2text.Paragraph, Text: "{{epiauth}}Nor its author"},
		{Kind: fb2text.Paragraph, Text: "An emphasised word, and }} after it.", Emphasis: []fb2text.Span{{Start: 3, End: 13}}},
		{Kind: fb2text.Paragraph, Text: `\textbf{bold}`, Emphasis: []fb2text.Span{{Start: 8, End: 12}}},
		{Kind: fb2text.Paragraph, Text: "- {{title}}in a list"},
		{Kind: fb2text.Paragraph, Text: "{{"},
		{Kind: fb2text.Paragraph, Text: "}}"},
		{Kind: fb2text.Paragraph, Text: "{{}}"},
	})

	// All of it is shown, each line as what it is.
	const width = 60
	centred := func(s string) string {
		space := width - len(s)
		return strings.Repeat(" ", space/2) + s + strings.Repeat(" ", (space+1)/2)
	}
	for _, justify := range []bool{false, true} {
		got, err := fb2text.FormatBook(lines, width, justify)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{
			centred("{{title}}Templates: {{name}}"),
			strings.Repeat(" ", width-len("{{epi}}An epigraph, {{x}}")) + "{{epi}}An epigraph, {{x}}",
			strings.Repeat(" ", width-len("{{epi}}An epigraph, {{x}}")) + "{{epiauth}}Its author",
			"  Hello, {{name}}, and {{emon}}this{{emoff}} too.",
			"  {{title}}Not a title",
			"  {{section}}",
			"  {{epi}}Not an epigraph",
			"  {{epiauth}}Nor its author",
			"  An emphasised word, and }} after it.",
			`  \textbf{bold}`,
			"  - {{title}}in a list",
			"  {{",
			"  }}",
			"  {{}}",
		}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("justify %v: formatted text:\n%q\nwant:\n%q", justify, got, want)
		}
	}
}

// Where a section starts and where an empty line is kept depends on the
// lines before, by what they are and not by their text.
func TestBracketsAndSections(t *testing.T) {
	// A paragraph that reads like the start of a section is not one: the
	// empty line after it stays, and a heading after it starts a section.
	got := convertHTML([]byte(`<p>{{section}}</p><hr/><p>Text.</p><p>{{section}}</p><h2>One</h2>`))
	sameLines(t, got, []fb2text.Line{
		{Text: "{{section}}"},
		{Kind: fb2text.EmptyLine},
		{Text: "Text."},
		{Text: "{{section}}"},
		{Kind: fb2text.SectionStart},
		{Kind: fb2text.Title, Text: "One"},
	})

	// A paragraph that reads like a title is not one: it starts no section,
	// and a heading after it does.
	got = convertHTML([]byte(`<p>Text.</p><p>{{title}}</p><h2>{{title}}</h2><h3>{{section}}</h3><p>{{title}}Text.</p>`))
	sameLines(t, got, []fb2text.Line{
		{Text: "Text."},
		{Text: "{{title}}"},
		{Kind: fb2text.SectionStart},
		{Kind: fb2text.Title, Text: "{{title}}"},
		{Kind: fb2text.Title, Text: "{{section}}"},
		{Text: "{{title}}Text."},
	})
}

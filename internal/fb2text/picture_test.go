package fb2text

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// picturesIn writes the pictures of lines in a short form, one picture a
// part, in the order of the lines: "line place ref", with "@at" after an
// InLine place, the alt and the title after the reference where the book
// gives them, and the link the picture stands in as a link of linksOf.
func picturesIn(lines []Line) string {
	places := map[PicturePlace]string{InLine: "in", BeforeLine: "before", AfterLine: "after"}
	var out []string
	for i, l := range lines {
		for _, p := range l.Pictures {
			s := fmt.Sprintf("%d %s", i, places[p.Place])
			if p.Place == InLine {
				s += fmt.Sprintf("@%d", p.At)
			} else if p.At != 0 {
				s += fmt.Sprintf("@%d?", p.At)
			}
			s += " " + p.Ref
			if p.Alt != "" || p.Title != "" {
				s += fmt.Sprintf(" %q %q", p.Alt, p.Title)
			}
			if p.Href != "" {
				s += " >" + p.Href
				if p.Note {
					s += "!"
				}
				if p.Lands {
					s += fmt.Sprintf("@%d:%d", p.Target.Line, p.Target.Offset)
				}
			}
			out = append(out, s)
		}
	}
	return strings.Join(out, "; ")
}

// A picture leaves a trace in the lines (#195): on the line it stands in,
// at the character it stands before, or carried to the next line when no
// text of a line stands before it, or after the last line at the end of
// the book. The text of the lines is that of the book without pictures.
func TestPicturesAreCarried(t *testing.T) {
	for _, c := range []struct{ name, body, text, want string }{
		{"inside a paragraph", `<section><p>Before <image l:href="#a" alt="A" title="T"/>after.</p></section>`,
			"Before after.", `1 in@7 #a "A" "T"`},
		// counted in runes, as a Place is: in bytes it would be 7
		{"after letters of two bytes", `<section><p>Жар <image l:href="#r"/>птица</p></section>`,
			"Жар птица", "1 in@4 #r"},
		{"at the end of a paragraph", `<section><p>The end <image l:href="#e"/></p></section>`,
			"The end", "1 in@7 #e"},
		{"between paragraphs", `<section><p>One.</p><image l:href="#b"/><p>Two.</p></section>`,
			"One.|Two.", "2 before #b"},
		{"before the text of its paragraph", `<section><p>One.</p><p><image l:href="#b"/> Two.</p></section>`,
			"One.|Two.", "2 before #b"},
		{"first thing in the book", `<image l:href="#f"/><section><p>One.</p></section>`,
			"One.", "0 before #f"},
		{"last thing in the book", `<section><p>One.</p></section><image l:href="#l"/>`,
			"One.", "1 after #l"},
		{"two in a row", `<section><p>One.</p><image l:href="#c"/><image l:href="#d"/><p>Two <image l:href="#x"/><image l:href="#y"/>words.</p></section>`,
			"One.|Two words.", "2 before #c; 2 before #d; 2 in@4 #x; 2 in@4 #y"},
		{"alone in a paragraph", `<section><p>One.</p><p> <image l:href="#p"/> </p><p>Two.</p></section>`,
			"One.|Two.", "2 before #p"},
		{"in a paragraph that asks for an empty line", `<section><p>One.</p><p>&#160;<image l:href="#e"/></p><p>Two.</p></section>`,
			"One.||Two.", "2 before #e"},
		{"with no reference", `<section><p><image alt="no picture"/>Text.</p></section>`,
			"Text.", `1 before  "no picture" ""`},
		{"in a title", `<section><title><p><image l:href="#t"/>Title</p></title><p>Text.</p></section>`,
			"Title|Text.", "1 before #t"},
	} {
		t.Run(c.name, func(t *testing.T) {
			lines := parseBody(t, c.body)
			var texts []string
			for _, l := range lines {
				if l.Kind != SectionStart {
					texts = append(texts, l.Text)
				}
			}
			if got := strings.Join(texts, "|"); got != c.text {
				t.Errorf("text %q, want %q", got, c.text)
			}
			if got := picturesIn(lines); got != c.want {
				t.Errorf("pictures %q, want %q\n%s", got, c.want, show(lines))
			}
		})
	}
}

// A picture in a note is on the line of the note, which says it is one.
func TestPictureInANote(t *testing.T) {
	lines := parseBody(t, `<section><p>Text <a l:href="#n1" type="note">1</a>.</p></section></body>`+
		`<body name="notes"><section id="n1"><p>The <image l:href="#n"/>note.</p></section>`)
	if got := picturesIn(lines); got != "3 in@4 #n" {
		t.Fatalf("pictures %q\n%s", got, show(lines))
	}
	if lines[3].Note != "n1" {
		t.Errorf("the line of the picture %v is not the note: %q", lines[3], lines[3].Note)
	}
}

// A link around a picture, with no text of its own, is carried by the
// picture with where it leads, also where no text of its line is before
// it and the link itself is in no line.
func TestPictureCarriesItsLink(t *testing.T) {
	lines := parseBody(t, `<section><p><a l:href="#t"><image l:href="#p"/></a></p>`+
		`<p id="t">Target <a l:href="#n1" type="note"><image l:href="#q"/></a>here.</p>`+
		`<p><a l:href="https://example.org">see <image l:href="#r"/></a></p></section></body>`+
		`<body name="notes"><section id="n1"><p>Note.</p></section>`)
	want := "1 before #p >#t@1:0; 1 in@7 #q >#n1!@4:0; 2 in@3 #r >https://example.org"
	if got := picturesIn(lines); got != want {
		t.Errorf("pictures\n%s\nwant\n%s\n%s", got, want, show(lines))
	}
	if got := linksOf(lines[1]); got != ">#n1!@4:0" {
		t.Errorf("links of %v: %s", lines[1], got)
	}
}

// The pictures of a book from a file: those of the body, and not the cover
// in the description, which is not the text of the book.
func TestPicturesOfABook(t *testing.T) {
	_, lines, err := ParseBook(filepath.Join("testdata", "inline.fb2"), true)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range lines {
		for _, p := range l.Pictures {
			got = append(got, fmt.Sprintf("%d %q", p.Place, l.Text[:len(string([]rune(l.Text)[:p.At]))]))
		}
	}
	want := []string{
		`1 ""`, // between paragraphs
		`1 ""`, // starts a paragraph
		`0 "A picture "`,
		`0 "A picture in the middle of a paragraph, and a picture"`,
		`0 "A picture ends this paragraph."`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("pictures\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// pictureBooks are the bodies of books of n pictures each, in a link that
// lands on the paragraph T: in one paragraph after text, and waiting
// between paragraphs without text for a line.
var pictureBooks = map[string]func(n int) string{
	"in one paragraph": func(n int) string {
		var body strings.Builder
		body.WriteString(`<section><p>`)
		for k := range n {
			fmt.Fprintf(&body, `漢%d <a l:href="#t"><image l:href="#p"/></a>`, k)
		}
		body.WriteString(`.</p><p id="t">T</p></section>`)
		return body.String()
	},
	"waiting between paragraphs": func(n int) string {
		return `<section><p>One.</p>` + strings.Repeat(`<p><a l:href="#t"><image l:href="#p"/></a></p>`, n) +
			`<p id="t">T</p></section>`
	},
}

// Pictures cost what the book is long (#195): thousands of pictures in one
// paragraph, and thousands waiting between paragraphs for a line, each in
// a link that lands. Four times the pictures may take at most
// testsupport.LinearBound times as long; counting the line again for each
// picture, or carrying a waiting picture by copying the others, would take
// about sixteen. The offset read here goes red if the count is wrong.
func TestPicturesCostTheirLength(t *testing.T) {
	for name, book := range pictureBooks {
		t.Run(name, func(t *testing.T) {
			const n = 20_000
			lines := parseBody(t, book(n))
			var count, landed int
			var last Picture
			for _, l := range lines {
				for _, p := range l.Pictures {
					count++
					last = p
					if p.Lands && lines[p.Target.Line].Text == "T" {
						landed++
					}
				}
			}
			if count != n || landed != n {
				t.Fatalf("%d pictures, %d landing on T; want %d", count, landed, n)
			}
			// in the paragraph, picture k stands after "漢", k's digits
			// and a space, of 1 to 5 digits
			if name == "in one paragraph" && last.At != 3*10+4*90+5*900+6*9000+7*10000 {
				t.Errorf("the last picture stands at %d", last.At)
			}
			growth := testsupport.Growth(t, n/2, func(n int) func() {
				body := book(n)
				return func() { parseBody(t, body) }
			})
			if growth > testsupport.LinearBound {
				t.Errorf("four times the pictures took %.1f times as long, want at most %d", growth, testsupport.LinearBound)
			}
		})
	}
}

// A picture's At is in runes, as a Row's Offset is (#195), so the row
// RowOf finds for it holds the character the picture stands before, at
// every width, also after characters of two cells and combining marks.
// Counted in bytes or in cells, At would name a later character, or one
// past the line.
func TestPictureAtFindsItsRow(t *testing.T) {
	acute := string(rune(0x301))
	lines := parseBody(t, `<section><p>漢字漢字 e`+acute+`e`+acute+` <image l:href="#a"/>after 漢字<image l:href="#b"/>漢 more words e`+
		acute+`<image l:href="#c"/>x to wrap the line onto rows</p></section>`)
	if len(lines) != 2 || len(lines[1].Pictures) != 3 {
		t.Fatalf("lines\n%s", show(lines))
	}
	text := []rune(lines[1].Text)
	for k, want := range []rune{'a', '漢', 'x'} {
		if at := lines[1].Pictures[k].At; at >= len(text) || text[at] != want {
			t.Errorf("picture %d stands at %d, not before %q, in %q", k, at, want, lines[1].Text)
		}
	}
	for _, width := range []int{MinWidth, 33} {
		rows, err := FormatRows(lines, width, false)
		if err != nil {
			t.Fatal(err)
		}
		for k, p := range lines[1].Pictures {
			r := rows[RowOf(rows, 1, p.At)]
			// a paragraph's first row begins with its indent, which is
			// no text of the line; no row's text begins with a space
			row := []rune(strings.TrimLeft(r.Text, " "))
			if i := p.At - r.Offset; r.Line != 1 || i < 0 || i >= len(row) || row[i] != text[p.At] {
				t.Errorf("width %d: picture %d at %d is found in row %+v", width, k, p.At, r)
			}
		}
	}
}

// A picture's link lands where a text link to the same address lands
// (#195): in its line and before a line, to an element in the middle of a
// line and to a section, which lands on its first line with text.
func TestPictureLinkLandsAsTextLink(t *testing.T) {
	lines := parseBody(t, `<section id="s"><title><p>Head</p></title>`+
		`<p>See <a l:href="#t">this</a> <a l:href="#t"><image l:href="#p"/></a> and <a l:href="#gone">that</a>`+
		`<a l:href="#gone"><image l:href="#p"/></a>.</p>`+
		`<p><a l:href="#s"><image l:href="#p"/></a>Back to <a l:href="#s">the top</a>.</p>`+
		`<p>More <emphasis id="t">target</emphasis>.</p></section>`)
	texts := map[string]Link{}
	for _, l := range lines {
		for _, link := range l.Links {
			texts[link.Href] = link
		}
	}
	var compared, landed int
	for i, l := range lines {
		for _, p := range l.Pictures {
			link, ok := texts[p.Href]
			if !ok {
				t.Fatalf("no text link to %q", p.Href)
			}
			if p.Lands != link.Lands || p.Target != link.Target {
				t.Errorf("picture of line %d lands %v at %v; its text link %v at %v", i, p.Lands, p.Target, link.Lands, link.Target)
			}
			compared++
			if p.Lands {
				landed++
			}
		}
	}
	if compared != 3 || landed != 2 {
		t.Errorf("%d pictures compared, %d landing; want 3 and 2\n%s", compared, landed, show(lines))
	}
	if target := texts["#t"].Target; target.Offset != 5 {
		t.Errorf("the link lands at %v, not on the word target", target)
	}
}

// The pictures of a book that breaks off are kept (#195): those after its
// last line, and those of the line it breaks off in, which is not added,
// stand after the last line there is.
func TestPicturesOfADamagedBook(t *testing.T) {
	const head = `<?xml version="1.0" encoding="UTF-8"?>
<FictionBook xmlns:l="http://www.w3.org/1999/xlink"><description><title-info>` +
		`<book-title>Cut</book-title></title-info></description><body>`
	_, lines, err := ParseBook(testsupport.TempFile(t, "book.fb2",
		[]byte(head+`<section><p>One.</p><image l:href="#a"/><p>Two <image l:href="#b"/>and`)), true)
	if err == nil {
		t.Fatal("a book cut off is read without an error")
	}
	if got := picturesIn(lines); got != "1 after #a; 1 after #b" {
		t.Errorf("pictures %q\n%s", got, show(lines))
	}
}

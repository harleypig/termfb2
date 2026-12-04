package epub

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/harleypig/termreader/internal/fb2text"
	"github.com/harleypig/termreader/internal/testsupport"
)

// styledForm parses data with the normal form of its styles.
func styledForm(t testing.TB, data []byte) ([]fb2text.Line, *fb2text.Styles) {
	t.Helper()
	_, lines, table, err := ParseStyles(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	return lines, table
}

// describeForm returns the form of the lines in words, one string a line
// that has a look: its text and its block's look, then each stretch, its
// text and what differs.
func describeForm(lines []fb2text.Line, table *fb2text.Styles) []string {
	var out []string
	for i, l := range lines {
		f := table.Lines[i]
		if f.Style == 0 && len(f.Styles) == 0 {
			continue
		}
		s := fmt.Sprintf("%q block: %s", l.Text, table.Table[f.Style].Describe())
		for _, st := range f.Styles {
			s += fmt.Sprintf(" | %q: %s", l.Text[st.Start:st.End], table.Table[st.Style].DescribeAgainst(table.Table[f.Style]))
		}
		out = append(out, s)
	}
	return out
}

// checkForm fails t unless the table has the form of every line, each look
// in the table and each stretch within its line's text.
func checkForm(t testing.TB, name string, lines []fb2text.Line, table *fb2text.Styles) {
	t.Helper()
	if len(table.Lines) != len(lines) {
		t.Fatalf("%s: the form of %d lines, for %d lines", name, len(table.Lines), len(lines))
	}
	for i, f := range table.Lines {
		text := lines[i].Text
		if f.Style < 0 || f.Style >= len(table.Table) {
			t.Fatalf("%s: look %d of %q, past the table", name, f.Style, text)
		}
		for _, s := range f.Styles {
			if s.Start < 0 || s.End > len(text) || s.Start >= s.End || s.Style <= 0 || s.Style >= len(table.Table) {
				t.Fatalf("%s: stretch %v of %q", name, s, text)
			}
		}
	}
}

// The worked example of the proposal on #190 gives the form it shows, with
// the indent its own stylesheet gives every paragraph (the proposal left it
// out of three lines). Falsifiers: a descendant selector not read leaves
// "Demeter" italic; the stylesheet not winning over the base leaves "last
// night" bold; the space of the blockquote not carried to its lines loses
// "space above", "left" and "right"; a class's display: none taking the
// text out loses the hidden line; the author's note's border and padding
// not carried to its paragraph.
func TestFormWorkedExample(t *testing.T) {
	lines, table := styledForm(t, testsupport.BuildKind(t, "epub-style-example").Data)
	got := describeForm(lines, table)
	want := []string{
		`"Dear Mina, the Demeter came in last night." block: italic, indent 1em, space above 1em, space below 0, left 2.5em, right 2.5em` +
			` | "Demeter": upright | "last night": small capitals, not bold`,
		`"J. H." block: italic, right, indent 1em, space above 0, space below 1em, left 2.5em, right 2.5em`,
		`"Title, for screen readers only." block: indent 1em, space above 0, space below 0, left 0, right 0, left out`,
		`"Thanks for reading! Ping." block: indent 1em, space above 0, space below 0, left 0, right 0, border all sides 1px solid, padding 0.5em` +
			` | "Ping.": colour #33aa77, face monospace`,
	}
	// the chapter titles before them are centred by the base
	if len(got) < len(want) || !reflect.DeepEqual(got[len(got)-len(want):], want) {
		t.Errorf("form:\n%s\nwant it to end with:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for _, p := range table.PassedOver {
		t.Errorf("passed over: %v", p)
	}
}

// Every kind of rule the form reads, and what it passes over. Falsifiers
// are named on each line of want.
func TestFormCascade(t *testing.T) {
	lines, table := styledForm(t, testsupport.BuildKind(t, "epub-style-cascade").Data)
	got := describeForm(lines, table)
	want := []string{
		// the later rule of one specificity wins (not bold); !important
		// over the style attribute (italic); a descendant (red); the
		// imported stylesheet (the span underlined)
		`"One two three." block: italic, not bold, colour #ff0000 | "two": underline`,
		// a list keeps its readable part (capitals); @media screen read and
		// print skipped (1.5em, not 3em); a <style> element (centred); the
		// print stylesheet not read (no left 9em)
		`"Four." block: not bold, capitals, size 1.5em, centred`,
		// a declaration that cannot be read drops alone (bold stands); a
		// property outside the form kept as name and value
		`"Five six." block: bold, letter-spacing: 0.1em | "six": italic, capitals`,
	}
	if len(got) < len(want) || !reflect.DeepEqual(got[len(got)-len(want):], want) {
		t.Errorf("form:\n%s\nwant it to end with:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	passed := fmt.Sprint(table.PassedOver)
	for _, p := range []string{"missing.css not in the book", "cascade.css 2 selectors of kinds not read yet"} {
		if !strings.Contains(passed, p) {
			t.Errorf("passed over %s, want %q in it", passed, p)
		}
	}
}

// The form changes nothing but itself: for every EPUB kind and the books of
// the box tests, the lines with the form are those without it but for
// Style and Styles, so the boxes are the same, and FormatRows makes the
// same rows of them, so the screen is the same byte for byte. Falsifier:
// the form taking text out, or the display reading Style.
func TestFormSameScreen(t *testing.T) {
	books := map[string][]byte{
		"webToEpub":  styledBook(t, webToEpubCSS, `<h1>C</h1>`+webToEpubNote+`<p>Text.</p>`+webToEpubNote),
		"stylesheet": styledBook(t, `.n { border: 1px solid }`, twoParagraphs),
		"golden":     goldenBook(t),
	}
	for _, k := range testsupport.Kinds {
		if _, skip := testsupport.NotRead[k.Name]; !skip && k.Format == testsupport.EPUBFormat {
			books[k.Name] = testsupport.BuildKind(t, k.Name).Data
		}
	}
	styled := 0
	for name, data := range books {
		_, plain, _, plainErr := ParseContents(bytes.NewReader(data), int64(len(data)))
		_, lines, table, err := ParseStyles(bytes.NewReader(data), int64(len(data)))
		if (err == nil) != (plainErr == nil) {
			t.Errorf("%s: error %v with the form, %v without", name, err, plainErr)
		}
		if !reflect.DeepEqual(lines, plain) {
			t.Errorf("%s: the lines differ with the form and without", name)
			continue
		}
		checkForm(t, name, lines, table)
		for _, f := range table.Lines {
			if f.Style != 0 || len(f.Styles) > 0 {
				styled++
				break
			}
		}
		for _, width := range []int{20, 60} {
			for _, justify := range []bool{false, true} {
				want, _ := fb2text.FormatRows(plain, width, justify)
				got, _ := fb2text.FormatRows(lines, width, justify)
				if !reflect.DeepEqual(got, want) {
					t.Errorf("%s at %d: the rows differ with the form", name, width)
				}
			}
		}
	}
	// the check reads books with a form: every book with a heading has one
	if styled < 10 {
		t.Errorf("%d books have a form, want at least 10", styled)
	}
}

// A book with no stylesheet gives the form FB2 gives the same book: one
// base for both. Falsifier: a mark kind whose base look differs between the
// two parsers.
func TestFormFB2LikeEPUB(t *testing.T) {
	shared := 0
	defer func() {
		// emphasis, strong and code stand alone in both books (struck text
		// in the EPUB book runs on into del, so it is not alone)
		if shared < 3 {
			t.Errorf("%d mark kinds compared, want the loop to read the shared ones", shared)
		}
	}()
	for _, pair := range [][2]string{{"epub-plain", "fb2-plain"}, {"epub-styles", "fb2-styles"}} {
		lines, table := styledForm(t, testsupport.BuildKind(t, pair[0]).Data)
		got := describeForm(lines, table)

		k := testsupport.BuildKind(t, pair[1])
		_, fb2Lines, err := fb2text.ParseBook(testsupport.TempFile(t, "book.fb2", k.Data), true)
		if err != nil {
			t.Fatal(err)
		}
		fb2Table := fb2text.FormOfMarks(fb2Lines)
		want := describeForm(fb2Lines, fb2Table)
		// the look of each mark kind alone over a stretch, in both books,
		// whose text differs
		gotMarks, wantMarks := markLooks(lines, table), markLooks(fb2Lines, fb2Table)
		for kind, look := range wantMarks {
			if g, ok := gotMarks[kind]; ok {
				shared++
				if g != look {
					t.Errorf("%s: %v is %q in the EPUB form, %q in FB2's", pair[0], kind, g, look)
				}
			}
		}
		if pair[0] == "epub-plain" && !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n%s\n%s:\n%s", pair[0], strings.Join(got, "\n"), pair[1], strings.Join(want, "\n"))
		}
		if len(got) == 0 || len(want) == 0 {
			t.Errorf("%s, %s: no form", pair[0], pair[1])
		}
	}
}

// markLooks returns the look of each mark kind described, at a character
// that mark alone covers, no other mark: that of the stretch over it, or
// "" if there is none, so a mark the form gives no look reads as such.
func markLooks(lines []fb2text.Line, table *fb2text.Styles) map[fb2text.MarkKind]string {
	out := map[fb2text.MarkKind]string{}
	for i, l := range lines {
		for _, m := range l.Marks {
			for at := m.Start; at < m.End; at++ {
				alone := l.Text[at] != ' '
				for _, o := range l.Marks {
					if o != m && o.Start <= at && at < o.End {
						alone = false
					}
				}
				if !alone {
					continue
				}
				look := ""
				for _, s := range table.Lines[i].Styles {
					if s.Start <= at && at < s.End {
						look = table.Table[s.Style].Describe()
					}
				}
				// two tags of one kind (code and tt) with different looks
				// read as neither
				if was, ok := out[m.Kind]; ok && was != look {
					look = was + " and " + look
				}
				out[m.Kind] = look
				break
			}
		}
	}
	return out
}

// What the form passes over, and that a crafted book stays bounded.
func TestFormBounds(t *testing.T) {
	t.Run("nesting", func(t *testing.T) {
		deep := strings.Repeat(`<div class="a">`, 5000) + "<p>Deep.</p>" + strings.Repeat("</div>", 5000)
		data := styledBook(t, `.a { font-style: italic } .a .a .a p { font-weight: bold }`, deep)
		lines, table := styledForm(t, data)
		if !strings.Contains(fmt.Sprint(table.PassedOver), "nested more than") {
			t.Errorf("passed over %v, want the nesting", table.PassedOver)
		}
		if got := describeForm(lines, table); len(got) != 1 || !strings.Contains(got[0], "italic") {
			t.Errorf("form %q, want the deep line italic", got)
		}
	})
	// Rules that all match every paragraph spend the work, which stops
	// within its bound; the bound is lowered here so that the race detector
	// does not make the test slow, and the counter is what the test pins.
	// At the real bound, 30,000 such rules over 3,000 paragraphs stopped in
	// 0.4 s (2026-12-04). Falsifier: a matching rule or a style attribute not
	// counted, or the count not checked before a step.
	t.Run("work", func(t *testing.T) {
		old := maxFormWork
		maxFormWork = 1 << 20
		defer func() { maxFormWork = old }()
		var css strings.Builder
		for i := range 2000 {
			fmt.Fprintf(&css, "div p.x { margin-left: %dpx }\n", i)
		}
		// each paragraph's own style attribute, so that none takes the look
		// of one before it (formMemo) and each is matched
		var body strings.Builder
		for i := range 300 {
			fmt.Fprintf(&body, `<div><div><p class="x" style="color: red; z-index: %d">Text.</p></div></div>`, i)
		}
		doc := []byte(`<html><head><style>` + css.String() + `</style></head><body>` + body.String() + `</body></html>`)
		form := &formBook{table: fb2text.NewStyles(), sheets: func(string, string) []*cssSheet { return nil }}
		start := time.Now()
		convertDocumentForm(doc, true, &boxFinder{}, form)
		if !form.spent || form.work > maxFormWork {
			t.Errorf("spent %v, work %d of %d", form.spent, form.work, maxFormWork)
		}
		if !strings.Contains(fmt.Sprint(form.table.PassedOver), "work of matching") {
			t.Errorf("passed over %v, want the work", form.table.PassedOver)
		}
		// room for a runner many times slower than this machine
		if d := time.Since(start); d > 30*time.Second {
			t.Errorf("took %v", d)
		}
	})
	t.Run("looks", func(t *testing.T) {
		old := fb2text.MaxStyles
		fb2text.MaxStyles = 3
		defer func() { fb2text.MaxStyles = old }()
		data := styledBook(t, "", `<p style="color: red">a</p><p style="color: blue">b</p><p style="color: green">c</p><p style="color: navy">d</p>`)
		_, table := styledForm(t, data)
		// the empty look is not one of them, so the count printed and the
		// bound agree
		if len(table.Table)-1 != 3 || !strings.Contains(fmt.Sprint(table.PassedOver), "more than 3 distinct looks") {
			t.Errorf("%d looks, passed over %v", len(table.Table)-1, table.PassedOver)
		}
	})
	t.Run("large", func(t *testing.T) {
		big := strings.Repeat("p { color: red }\n", (maxStyleSize/17)+10)
		data := styledBook(t, big, twoParagraphs)
		_, table := styledForm(t, data)
		if !strings.Contains(fmt.Sprint(table.PassedOver), "larger than 1 MiB") {
			t.Errorf("passed over %v, want the size", table.PassedOver)
		}
	})
}

// BenchmarkForm measures what the form costs over the parse the reader
// opens a book with, on the largest EPUB of the test books and on the
// worked example.
func BenchmarkForm(b *testing.B) {
	// a large honest book: 20,000 paragraphs in letters and notes, each with
	// emphasis and a span, under 200 rules of every kind the form reads
	var css, body strings.Builder
	css.WriteString(testsupport.StyleExampleCSS)
	for i := range 200 {
		fmt.Fprintf(&css, ".c%d { margin-left: %dpx } div .c%d i { font-weight: bold }\n", i, i, i)
	}
	for i := range 20000 {
		fmt.Fprintf(&body, `<blockquote class="letter"><div><p class="c%d">Words of a paragraph, <i>some</i> and <span class="radio">more</span> words.</p></div></blockquote>`, i%200)
	}
	books := map[string][]byte{"large": styledBook(b, css.String(), body.String())}
	for _, name := range []string{"epub-document-too-large", "epub-style-example"} {
		books[name] = testsupport.BuildKind(b, name).Data
	}
	for name, data := range books {
		b.Run(name+"/without", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_, _, _, _ = ParseContents(bytes.NewReader(data), int64(len(data)))
			}
		})
		b.Run(name+"/with", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_, _, _, _ = ParseStyles(bytes.NewReader(data), int64(len(data)))
			}
		})
	}
}

// FuzzFormSheet reads any stylesheet, as a <style> element and a style
// attribute, without changing the text of the document.
func FuzzFormSheet(f *testing.F) {
	f.Add(testsupport.StyleExampleCSS)
	f.Add(testsupport.StyleCascadeCSS)
	f.Add(`@media screen { p { font: italic bold 1em/2 serif; border: 1px solid #abc } } p:not(.x) { color: rgb(1,2,3) }`)
	f.Fuzz(func(t *testing.T, css string) {
		css = strings.ReplaceAll(css, "</", "")
		doc := []byte(`<html><head><style>` + css + `</style></head><body>` +
			`<div class="a b"><p class="c" style="` + strings.ReplaceAll(css, `"`, "") + `">One <i>two</i> three.</p></div></body></html>`)
		plain := convertDocument(doc, true, &boxFinder{})
		table := fb2text.NewStyles()
		form := &formBook{table: table, sheets: func(string, string) []*cssSheet { return nil }}
		styled := convertDocumentForm(doc, true, &boxFinder{}, form)
		if !reflect.DeepEqual(styled.lines, plain.lines) {
			t.Fatalf("the lines differ with the form")
		}
		table.Lines = styled.forms
		checkForm(t, "fuzz", styled.lines, table)
	})
}

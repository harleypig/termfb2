package epub

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/harleypig/termreader/internal/fb2text"

	"github.com/harleypig/termreader/internal/testsupport"
)

// The lines that are expected are written as ln reads them.
const (
	on  = "{{emon}}"
	off = "{{emoff}}"
	nb  = "\xc2\xa0"
)

func TestConvertHTML(t *testing.T) {
	tests := []struct {
		name string
		html string
		want []string
	}{
		// paragraphs and white space
		{"paragraphs", `<p>One.</p><p>Two.</p>`, []string{"One.", "Two."}},
		{"white space is squeezed", "<p>  a \n\t b\r\n c  </p>", []string{"a b c"}},
		{"white space between blocks is nothing", "<p>a</p>\n   \n<p>b</p>\n", []string{"a", "b"}},
		{"no elements at all", "just text", []string{"just text"}},
		{"nothing", "", nil},
		{"an empty paragraph is no line", `<p>a</p><p></p><p>  </p><p>b</p>`, []string{"a", "b"}},
		{"text around inline elements", `<p>See <a href="n.xhtml#n1">note<sup>1</sup></a>, H<sub>2</sub>O and <span class="x">this</span>.</p>`,
			[]string{"See note1, H2O and this."}},
		{"space only between two inline elements (#76)", `<p><em>a</em> <strong>b</strong></p>`,
			[]string{on + "a" + off + " " + on + "b" + off}},
		{"space at the end of an inline element", `<p><span>a </span>b<span> c</span></p>`, []string{"a b c"}},
		{"line break in the source between inline elements", "<p><span>a</span>\n<span>b</span></p>", []string{"a b"}},
		{"unknown elements are inline", `<p>a<blink>b</blink><x-y>c</x-y></p>`, []string{"abc"}},

		// emphasis
		{"emphasis", `<p>An <em>em</em>, an <i>i</i>, a <strong>strong</strong> and a <b>b</b>.</p>`,
			[]string{"An " + on + "em" + off + ", an " + on + "i" + off + ", a " + on + "strong" + off + " and a " + on + "b" + off + "."}},
		{"nested emphasis is one pair", `<p><b><i>both</i> bold</b> none</p>`, []string{on + "both bold" + off + " none"}},
		{"emphasis with a space inside its end", `<p><em>x </em>y</p>`, []string{on + "x" + off + " y"}},
		{"emphasis over a line break", `<p><em>a<br/>b</em></p>`, []string{on + "a" + off, on + "b" + off}},
		{"emphasis over paragraphs", `<i><p>a</p><p>b</p></i><p>c</p>`, []string{on + "a" + off, on + "b" + off, "c"}},
		{"empty emphasis is no line", `<p><em></em></p><p><b> </b></p>`, nil},
		{"emphasis that is not closed ends with its block", `<div><p><b>a</p></div><p>b</p>`, []string{on + "a" + off, "b"}},

		// line breaks and empty lines
		{"br", `<p>a<br/>b<br>c</p>`, []string{"a", "b", "c"}},
		{"two br are an empty line", `<p>a<br/><br/>b</p>`, []string{"a", "", "b"}},
		{"br at the end of a paragraph is nothing", `<p>a<br/></p><p>b</p>`, []string{"a", "b"}},
		{"a paragraph with a br only", `<p>a</p><p><br/></p><p>b</p>`, []string{"a", "", "b"}},
		{"end tag of br", `<p>a</br>b</p>`, []string{"a", "b"}},
		{"hr", `<p>a</p><hr/><p>b</p>`, []string{"a", "", "b"}},
		{"hr inside a paragraph", `<p>a<hr>b</p>`, []string{"a", "", "b"}},
		{"a paragraph of non-breaking spaces", `<p>a</p><p>&nbsp;</p><p>b</p>`, []string{"a", "", "b"}},
		{"only one empty line in a row", `<p>a</p><p>&nbsp;</p><hr/><br/><br/><p>&#160; &#xa0;</p><p>b</p>`, []string{"a", "", "b"}},
		{"no empty line at the beginning or the end", `<hr/><br/><p>&nbsp;</p><p>a</p><p>&nbsp;</p><hr/><br/>`, []string{"a"}},
		{"nothing but empty lines", `<hr/><p>&nbsp;</p><br/>`, nil},

		// non-breaking spaces and characters that are not shown
		{"non-breaking space inside", `<p>5&nbsp;km and&nbsp;&nbsp;more</p>`, []string{"5" + nb + "km and" + nb + nb + "more"}},
		{"non-breaking spaces at the edges", `<p>&nbsp;&nbsp;indented&nbsp;</p>`, []string{"indented"}},
		{"non-breaking space next to a space", `<p>a&nbsp; b &nbsp;c</p>`, []string{"a b c"}},
		{"characters that are not shown", "<p>hy\xc2\xadphen, zero\xe2\x80\x8bwidth, \xef\xbb\xbfmark, bell\a, esc\x1b[1m, c1\u0085.</p>",
			[]string{"hyphen, zerowidth, mark, bell, esc[1m, c1."}},
		{"invalid UTF-8 comes through as something", "<p>a\xffb</p>", []string{"a\xef\xbf\xbdb"}},

		// entities
		{"entities", `<p>&lt;tag&gt; &amp; &quot;q&quot; &mdash; &eacute;&#233;&#xE9; &hellip; &copy;</p>`,
			[]string{`<tag> & "q" — ééé … ©`}},
		{"sloppy entities", `<p>AT&T, &bogus; &amp &#x110000; a < b</p>`, []string{"AT&T, &bogus; & \xef\xbf\xbd a < b"}},

		// headings and sections
		{"heading at the beginning", `<h1>Chapter</h1><p>Text.</p>`, []string{"{{title}}Chapter", "Text."}},
		{"all heading levels", `<h1>1</h1><h2>2</h2><h3>3</h3><h4>4</h4><h5>5</h5><h6>6</h6>`,
			[]string{"{{title}}1", "{{title}}2", "{{title}}3", "{{title}}4", "{{title}}5", "{{title}}6"}},
		{"heading in the middle starts a section", `<p>Before.</p><h2>Next</h2><p>After.</p>`,
			[]string{"Before.", "{{section}}", "{{title}}Next", "After."}},
		{"headings in a row are one title", `<h1>Part</h1><p>x</p><h1>Chapter 1</h1><h2>The Start</h2><p>y</p>`,
			[]string{"{{title}}Part", "x", "{{section}}", "{{title}}Chapter 1", "{{title}}The Start", "y"}},
		{"heading with a line break", `<p>x</p><h1>Chapter 1<br/>The <em>Start</em></h1>`,
			[]string{"x", "{{section}}", "{{title}}Chapter 1", "{{title}}The " + on + "Start" + off}},
		{"no empty line before a section", `<p>x</p><hr/><p>&nbsp;</p><h1>T</h1>`, []string{"x", "{{section}}", "{{title}}T"}},
		{"heading in a wrapper", `<div class="chapter"><header><h1><span>T</span></h1></header><p>x</p></div>`, []string{"{{title}}T", "x"}},
		{"h7 is not a heading", `<h7>x</h7><hx>y</hx>`, []string{"xy"}},
		{"paragraph inside a heading", `<h1>T<p>sub</p></h1><p>x</p>`, []string{"{{title}}T", "{{title}}sub", "x"}},

		// blocks
		{"nested blocks", `<div>a<div>b<p>c</p>d</div>e</div>`, []string{"a", "b", "c", "d", "e"}},
		{"all kinds of blocks", `<section><article><header>a</header><main>b</main><aside>c</aside><footer>d</footer></article></section>` +
			`<address>e</address><figure><img src="x.png"/><figcaption>f</figcaption></figure><center>g</center>` +
			`<details><summary>h</summary>i</details><form><fieldset>j</fieldset></form>`,
			[]string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"}},
		{"blockquote is paragraphs", `<p>a</p><blockquote><p>q1</p><p>q2</p></blockquote><blockquote>q3</blockquote><p>b</p>`,
			[]string{"a", "q1", "q2", "q3", "b"}},
		{"definition list", `<dl><dt>Term</dt><dd>Meaning one.</dd><dd>Meaning two.</dd><dt>Other<dd>Not closed.</dl>`,
			[]string{"Term", "Meaning one.", "Meaning two.", "Other", "Not closed."}},

		// lists
		{"unordered list", `<ul><li>a</li><li>b</li></ul>`, []string{"- a", "- b"}},
		{"ordered list", `<ol><li>a</li><li>b</li><li>c</li></ol>`, []string{"1. a", "2. b", "3. c"}},
		{"ordered list with a start", `<ol start="7"><li>a</li><li>b</li></ol><ol start="x"><li>c</li></ol><ol start=" -1 "><li>d</li><li>e</li></ol>`,
			[]string{"7. a", "8. b", "1. c", "-1. d", "0. e"}},
		{"nested lists", `<ol><li>a<ul><li>b</li><li>c</li></ul></li><li>d<ol><li>e</li></ol></li><li>f</li></ol>`,
			[]string{"1. a", "- b", "- c", "2. d", "1. e", "3. f"}},
		{"list items that are not closed", `<ul><li>a<li>b<li><em>c</em></ul><p>d</p>`, []string{"- a", "- b", "- " + on + "c" + off, "d"}},
		{"paragraphs in a list item", `<ul><li><p>a</p><p>more</p></li><li><p>b</p></li></ul>`, []string{"- a", "more", "- b"}},
		{"empty list items", `<ul><li></li><li> </li><li>a</li><li></li></ul><p>b</p>`, []string{"- a", "b"}},
		{"list item without a list", `<li>a</li><menu><li>b</li></menu><dir><li>c</li></dir>`, []string{"- a", "- b", "- c"}},
		{"the marker is not emphasised", `<ol><li><b>a</b></li></ol>`, []string{"1. " + on + "a" + off}},

		// tables
		{"table", `<table><caption>Cap</caption><thead><tr><th>Name</th><th>Age</th></tr></thead>` +
			`<tbody><tr><td>Ann</td><td>30</td></tr><tr><td>Bob</td><td></td><td>x</td></tr></tbody></table><p>after</p>`,
			[]string{"Cap", "Name | Age", "Ann | 30", "Bob | x", "after"}},
		{"table with white space", "<table>\n <tr>\n  <td> a </td>\n  <td> b </td>\n </tr>\n</table>", []string{"a | b"}},
		// a cell after one with text keeps its separator where a block has
		// begun a line of its own (#160); the first cell of a row has none
		{"cells with blocks", `<table><tr><td><p>a</p><p>b</p></td><td><p>c</p></td><td>d</td></tr></table>`, []string{"a", "b", "| c", "| d"}},
		{"a block in the second cell", `<table><tr><td>a</td><td><p>b</p>c</td><td>d</td></tr><tr><td><div>e</div></td><td>f</td></tr></table>`,
			[]string{"a", "| b", "c | d", "e", "| f"}},
		{"a list in a cell", `<table><tr><td>a</td><td><ul><li>b</li></ul></td></tr></table>`, []string{"a", "| - b"}},
		{"empty cells owe no separator", `<table><tr><td></td><td><p>a</p></td></tr><tr><td>b</td><td><p></p></td></tr></table><p>after</p>`,
			[]string{"a", "b", "after"}},
		{"table without rows closed", `<table><tr><td>a<td>b<tr><td>c</table>`, []string{"a | b", "c"}},
		{"emphasis ends before the cell separator", `<table><tr><td><b>a</b></td><td>b</td></tr></table>`, []string{on + "a" + off + " | b"}},

		// pre
		{"pre keeps lines and spaces", "<pre>\nfirst\n  second   line\n\n\tthird\n</pre><p>after</p>",
			[]string{"first", "  second   line", "", "    third", "after"}},
		{"pre with code and breaks", "<pre><code>a = 1;\r\nb  =  2;</code><br/>c</pre>", []string{"a = 1;", "b  =  2;", "c"}},
		{"pre with spaces at the ends of lines", "<pre>a  \n   \nb\xc2\xa0\xc2\xa0c  </pre>", []string{"a", "", "b" + nb + nb + "c"}},
		{"pre with emphasis", "<pre>a <b>b\nc</b> d</pre>", []string{"a " + on + "b" + off, on + "c" + off + " d"}},
		{"text after pre is squeezed again", "<pre>a  b</pre><p>c  d</p><pre>\n\ne</pre>", []string{"a  b", "c d", "", "e"}},

		// epigraphs
		{"epigraph by class", `<div class="epigraph"><p>Words.</p><p class="attribution">Somebody</p></div><p>Text.</p>`,
			[]string{"{{epi}}Words.", "{{epiauth}}Somebody", "Text."}},
		{"epigraph by epub:type", `<blockquote epub:type="epigraph"><p>Words.</p><footer>Somebody</footer></blockquote><p>Text.</p>`,
			[]string{"{{epi}}Words.", "{{epiauth}}Somebody", "Text."}},
		{"epigraph in upper case and among other classes", `<p class="first Chapter-Epigraph x">Words.<br/><cite>A Book</cite></p>`,
			[]string{"{{epi}}Words.", "{{epiauth}}A Book"}},
		{"cite inside a line of an epigraph", `<p class="epigraph">Words, <cite>A Book</cite></p><p class="epigraph-source">S</p><p><span class="author">A</span></p>`,
			[]string{"{{epi}}Words, A Book", "{{epiauth}}S", "A"}},
		{"heading in an epigraph is a title", `<div class="epigraph"><h3>T</h3><p>x</p></div>`, []string{"{{title}}T", "{{epi}}x"}},

		{"no epigraph in a table of contents", `<nav epub:type="toc"><ol><li><a epub:type="epigraph" href="e.xhtml">Epigraph</a></li>` +
			`<li class="epigraph">Other</li></ol></nav><nav class="epigraph">x</nav><p><a class="epigraph">y</a></p>`,
			[]string{"1. Epigraph", "2. Other", "x", "{{epi}}y"}},
		{"epigraph as a word of a class", `<ol><li class="toc-Epigraph-rw">Extracts</li></ol><p class="x epigraphe">a</p><p class="my_epigraph">b</p>` +
			`<p epub:type="bodymatter z3998:epigraph">c</p><p class="notepigraphic">d</p>`,
			[]string{"1. Extracts", "{{epi}}a", "{{epi}}b", "{{epi}}c", "d"}},

		// q
		{"q", `<p>She said <q>hello <q>you</q> </q> and left. <q></q></p>`, []string{`She said "hello "you"" and left. ""`}},

		// what leaves nothing
		{"head, script and style", `<html><head><title>T</title><style>p { color: red }</style><script>var a = "<p>x</p>";</script></head>` +
			`<body><script type="text/javascript">document.write("no")</script><style>b{}</style><p>Text.</p></body></html>`, []string{"Text."}},
		{"images and media", `<p>a<img src="x.png" alt="picture"/>b</p><svg xmlns="http://www.w3.org/2000/svg"><title>t</title><g><text>svg</text></g></svg>` +
			`<math><mi>x</mi></math><audio controls="">no audio</audio><video><source src="v.mp4"/>no video</video><object data="x"><p>no object</p></object>` +
			`<iframe src="x">no frame</iframe><canvas>no canvas</canvas><noscript><p>no script</p></noscript><p>c</p>`, []string{"ab", "c"}},
		{"form controls", `<p>a<select><option>o</option></select><textarea>t</textarea><button>b</button><input value="i"/>b</p>`, []string{"ab"}},
		{"hidden", `<p hidden="hidden">no</p><div hidden><p>no</p></div><p style="DISPLAY : none">no</p><p style="color:red; display:none;">no</p><p style="display:block">yes</p>`,
			[]string{"yes"}},
		{"page breaks", `<p>before <span epub:type="pagebreak" title="12" id="p12">12</span>after<span epub:type="pagebreak" id="p13"/>.</p>`, []string{"before after."}},
		{"navigation document", `<nav epub:type="toc"><h1>Contents</h1><ol><li><a href="c1.xhtml">One</a></li><li><a href="c2.xhtml">Two</a></li></ol></nav>` +
			`<nav epub:type="page-list"><ol><li><a href="c1.xhtml#p1">1</a></li></ol></nav><nav epub:type="landmarks" hidden=""><ol><li>Cover</li></ol></nav>`,
			[]string{"{{title}}Contents", "1. One", "2. Two"}},
		{"comments, doctype, processing instructions", `<?xml version="1.0"?><!DOCTYPE html><!-- <p>no</p> --><p>a<!-- no -->b<?php no ?></p>`, []string{"ab"}},
		{"ruby parentheses", `<p><ruby>kan<rp>(</rp><rt>ji</rt><rp>)</rp></ruby></p>`, []string{"kanji"}},
		{"nested skipped elements", `<svg><g><svg><g></g></svg><text>no</text></g></svg><p>yes</p>`, []string{"yes"}},

		// XHTML: an element can be closed in its start tag
		{"self-closing title", `<html><head><title/></head><body><p>Text.</p></body></html>`, []string{"Text."}},
		{"self-closing script and style", `<script src="a.js"/><style/><textarea/><p>Text.</p>`, []string{"Text."}},
		{"self-closing anchor", `<p><a id="p1"/>Text <i/>plain.</p><div/><p/>Next.`, []string{"Text plain.", "Next."}},
		{"self-closing blocks end a line", `a<div/>b<p/>c<li/>d<h1/>e<pre/>f  g<ul/>h<td/><q/>`, []string{"a", "b", "c", "d", "e", "f g", "h"}},
		{"self-closing elements in skipped content", `<svg><g/><br/><path d=""/>no</svg>yes`, []string{"yes"}},
		{"CDATA", `<p><![CDATA[a < b & c]]></p><script><![CDATA[ no ]]></script>`, []string{"a < b & c"}},
		{"namespace prefixes", `<html:p xmlns:html="http://www.w3.org/1999/xhtml">a</html:p><html:h1>T</html:h1><svg:svg><svg:text>no</svg:text></svg:svg><epub:switch><epub:case>b</epub:case></epub:switch>`,
			[]string{"a", "{{section}}", "{{title}}T", "b"}},
		{"upper case tags", `<P>a<BR>b</P><H1>T</H1><SCRIPT>no</SCRIPT>`, []string{"a", "b", "{{section}}", "{{title}}T"}},

		// sloppy HTML
		{"paragraphs that are not closed", `<p>one<p>two<div>three</div>four<p class="epigraph">five<p>six`,
			[]string{"one", "two", "three", "four", "{{epi}}five", "six"}},
		{"inline element open over a paragraph that is not closed", `<p>a<span>b<p>c</span>d`, []string{"ab", "cd"}},
		{"head that is not closed", `<html><head><title>T</title><meta charset="utf-8"><body><p>Text.</p></body></html>`, []string{"Text."}},
		{"end tags without start tags", `</div></p></span>a</b></li></br>b</h1></body></html>c</svg></head>`, []string{"a", "", "b", "c"}},
		{"end tags in the wrong order", `<p><b><i>a</b>b</i>c</p><div><p>d</div>e</p>f`, []string{on + "a" + off + "bc", "d", "e", "f"}},
		{"an end tag closes what is open inside", `<div><ul><li><b>a</div><p>b</p><li>c</li>`, []string{"- " + on + "a" + off, "b", "- c"}},
		{"end tag inside skipped content for an element outside", `<div>a<svg><g>no</div>b`, []string{"a", "b"}},
		{"stray end tags in skipped content", `<svg></p></br></div>no</svg>yes`, []string{"yes"}},
		{"tag that is cut off", `<p>a</p><p>b <em>c</em> <a href="x`, []string{"a", "b " + on + "c" + off}},
		{"attributes without sense", `<p class= style hidden-x="" ===>a</p><ol start><li>b</li></ol>`, []string{"a", "1. b"}},
		{"text after the end of the document", `<html><body><p>a</p></body></html>b<p>c</p>`, []string{"a", "b", "c"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := convertHTML([]byte(tt.html))
			checkLines(t, got, tt.want...)
		})
	}
}

// The same document as a whole page: what is in the head and between the
// elements of the page leaves nothing.
func TestConvertPage(t *testing.T) {
	got := convertHTML([]byte(testsupport.XHTML("", "<h1>Chapter</h1><p>Text.</p>")))
	checkLines(t, got, "{{title}}Chapter", "Text.")
}

// Elements nested deeper than any stack of function calls could follow, and
// documents that would take very long if every tag looked at all the open
// elements: the converter keeps no tree and looks at nothing twice.
func TestConvertDeepAndLong(t *testing.T) {
	const n = 200_000
	tests := []struct {
		name string
		html string
		want []string
	}{
		{"deep blocks", strings.Repeat("<div>", n) + "deep" + strings.Repeat("</div>", n), []string{"deep"}},
		{"deep blocks, not closed", strings.Repeat("<div><p><span>", n) + "deep", []string{"deep"}},
		{"deep inline elements", "<p>" + strings.Repeat("<b><i><span>", n) + "deep" + strings.Repeat("</span>", n) + "</p>x",
			[]string{on + "deep" + off, "x"}},
		{"deep lists", strings.Repeat("<ul><li>", n) + "deep" + strings.Repeat("</li></ul>", n), []string{"- deep"}},
		{"deep skipped content", "<svg>" + strings.Repeat("<g>", n) + "no" + strings.Repeat("</g>", n) + "</svg>yes", []string{"yes"}},
		{"many end tags for nothing", strings.Repeat("<span>", n) + "a" + strings.Repeat("</b></div></li>", n), []string{"a"}},
		{"many list items under deep spans", "<ul><li>" + strings.Repeat("<span>", n) + strings.Repeat("<li/>", n) + "a", []string{"- a"}},
		{"many paragraphs that are not closed", strings.Repeat("<span>", n) + strings.Repeat("<p>", n) + "a", []string{"a"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			start := time.Now()
			got := convertHTML([]byte(tt.html))
			checkLines(t, got, tt.want...)
			if took := time.Since(start); took > 20*time.Second {
				t.Errorf("took %v", took)
			}
		})
	}
}

func FuzzConvertHTML(f *testing.F) {
	for _, seed := range []string{
		testsupport.XHTML("", `<h1>T</h1><p>a <em>b</em> c</p>`),
		`<ul><li>a<ol start="3"><li>b</ol></ul><table><tr><td>a<td>b</table>`,
		`<pre> a\n b</pre><p class="epigraph">e<cite>c</cite></p><q>q</q>`,
		`<svg><g/></svg><title/><p hidden>x</p></br></p><hr>&nbsp;<br><br>`,
		"<p>a<p>b</div></li><h1>t<h2>u</h1><![CDATA[x]]><!-- c -->",
		"<p>{{title}}a</p><hr><h1>{{section}}</h1><p><em>{{emon}}</em>}} <b>é</b></p>",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, doc string) {
		lines := convertHTML([]byte(doc))
		for i, line := range lines {
			switch line.Kind {
			case fb2text.EmptyLine:
				if i == 0 || i == len(lines)-1 || lines[i-1].Kind == fb2text.EmptyLine || lines[i-1].Kind == fb2text.SectionStart {
					t.Fatalf("empty line %d where none belongs:\n%s", i, show(lines))
				}
				fallthrough
			case fb2text.SectionStart:
				if line.Text != "" || len(line.Emphasis) != 0 {
					t.Fatalf("line %d has text and should have none: %v", i, line)
				}
				continue
			case fb2text.Paragraph, fb2text.Title, fb2text.Epigraph, fb2text.EpigraphAuthor:
			default:
				t.Fatalf("line %d is of an unknown kind: %v", i, line)
			}

			if line.Text == "" {
				t.Fatalf("line %d has no text: %v", i, line)
			}
			if strings.HasSuffix(line.Text, " ") {
				t.Fatalf("line %q ends with a space", line.Text)
			}
			// the emphasised parts are parts of the text, one after the other
			end := 0
			for _, span := range line.Emphasis {
				if span.Start < end || span.Start >= span.End || span.End > len(line.Text) {
					t.Fatalf("emphasis from %d to %d does not fit, after %d in %d bytes: %v", span.Start, span.End, end, len(line.Text), line)
				}
				if !utf8.RuneStart(line.Text[span.Start]) || (span.End < len(line.Text) && !utf8.RuneStart(line.Text[span.End])) {
					t.Fatalf("emphasis from %d to %d splits a character: %v", span.Start, span.End, line)
				}
				end = span.End
			}
		}
	})
}

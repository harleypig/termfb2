// The fuzz tests of the parser and the formatter (#54). Their seeds run as
// ordinary tests with every go test. To fuzz one of them for real, name it
// and give it a time:
//
//	go test -run '^$' -fuzz '^FuzzParseBook$' -fuzztime 60s -fuzzminimizetime 0 ./internal/fb2text
//
// and the same with FuzzFormatBook, FuzzPlaceAcrossWidths or FuzzJustify. An input that fails is
// written to testdata/fuzz/<name of the test>/ and is then run with the seeds
// by every go test, until it is removed. The scheduled workflow fuzz.yml runs
// each of them once a week.

package fb2text

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/harleypig/termreader/internal/testsupport"
)

// The largest book FuzzParseBook lets the parser read, unpacked. Small, so
// that an input that unpacks to much more (a gzip or zip bomb) is cut off at
// once and costs the fuzzer nothing.
const fuzzMaxBookSize = 1 << 20

// How long one parse may take before FuzzParseBook calls it a hang. Far
// above what a book of fuzzMaxBookSize takes, also with the race detector.
const fuzzParseTimeout = 20 * time.Second

// fuzzZip returns a zip archive that holds content as book.fb2.
func fuzzZip(tb testing.TB, content []byte) []byte {
	tb.Helper()
	return testsupport.Zip(tb, "book.fb2", string(content))
}

// fuzzBooks returns the content of the books in testdata, the seeds every
// target here starts from.
func fuzzBooks(f *testing.F) [][]byte {
	f.Helper()
	names, err := filepath.Glob(filepath.Join("testdata", "*.fb2"))
	if err != nil {
		f.Fatal(err)
	}
	// A glob that matches nothing would leave the targets with only their
	// small seeds, and nothing would say so.
	if len(names) == 0 {
		f.Fatal("no books in testdata")
	}
	var books [][]byte
	for _, name := range names {
		content, err := os.ReadFile(name)
		if err != nil {
			f.Fatal(err)
		}
		books = append(books, content)
	}
	return books
}

// checkLinesShape fails the test if a line breaks what ParseBook promises
// of its lines: a SectionStart and an EmptyLine have no text, every other
// line has some, a known kind, valid UTF-8 and no space at its ends, and its
// emphasised parts are parts of the text, one after the other, that neither
// begin nor end with a space nor split a character.
func checkLinesShape(t *testing.T, lines []Line) {
	t.Helper()
	for i, line := range lines {
		switch line.Kind {
		case SectionStart, EmptyLine:
			if line.Text != "" || len(line.Emphasis) != 0 {
				t.Fatalf("line %d has text and should have none: %v", i, line)
			}
			continue
		case Paragraph, Title, Epigraph, EpigraphAuthor:
		default:
			t.Fatalf("line %d is of an unknown kind: %v", i, line)
		}

		if line.Text == "" {
			t.Fatalf("line %d has no text: %v", i, line)
		}
		if !utf8.ValidString(line.Text) {
			t.Fatalf("line %d is not valid UTF-8: %q", i, line.Text)
		}
		if strings.HasPrefix(line.Text, " ") || strings.HasSuffix(line.Text, " ") {
			t.Fatalf("line %d begins or ends with a space: %q", i, line.Text)
		}
		end := 0
		for _, span := range line.Emphasis {
			if span.Start < end || span.Start >= span.End || span.End > len(line.Text) {
				t.Fatalf("emphasis from %d to %d does not fit, after %d in %d bytes: %v",
					span.Start, span.End, end, len(line.Text), line)
			}
			part := line.Text[span.Start:span.End]
			if strings.HasPrefix(part, " ") || strings.HasSuffix(part, " ") {
				t.Fatalf("emphasis from %d to %d begins or ends with a space: %v", span.Start, span.End, line)
			}
			if !utf8.RuneStart(line.Text[span.Start]) ||
				(span.End < len(line.Text) && !utf8.RuneStart(line.Text[span.End])) {
				t.Fatalf("emphasis from %d to %d splits a character: %v", span.Start, span.End, line)
			}
			end = span.End
		}
	}
}

// parseWithTimeout runs ParseBook and fails the test if it does not return
// within fuzzParseTimeout. A parse that hangs is left running: the test
// fails, and the fuzzer keeps the input.
func parseWithTimeout(t *testing.T, path string, parseBody bool) ([]Line, error) {
	t.Helper()
	type result struct {
		lines []Line
		err   error
	}
	done := make(chan result, 1)
	go func() {
		_, lines, err := ParseBook(path, parseBody)
		done <- result{lines, err}
	}()
	select {
	case r := <-done:
		return r.lines, r.err
	case <-time.After(fuzzParseTimeout):
		t.Fatalf("ParseBook did not return within %v", fuzzParseTimeout)
		return nil, nil
	}
}

// Whatever bytes a file holds, plain, in a zip archive or packed with gzip,
// reading it ends without a panic. Lines come together with an error only
// for a damaged book, and a DamagedError carries its cause. The lines are
// what ParseBook promises (checkLinesShape), and they hold no more text than
// the limit lets through.
//
// "An error or lines", as #54 put it, is not asserted: a file that is
// well-formed XML but no book gives neither, on purpose (see ParseBook).
func FuzzParseBook(f *testing.F) {
	old := maxBookSize
	maxBookSize = fuzzMaxBookSize
	f.Cleanup(func() { maxBookSize = old })

	for _, content := range fuzzBooks(f) {
		f.Add(content, true)
		f.Add(content, false)
	}
	// From TestParseBook, TestParseBookErrors and TestParseBookHTMLEntities.
	for _, seed := range []string{
		book,
		book[:strings.Index(book, "Last paragraph")],
		strings.Replace(book, "</emphasis>", "</strong>", 1),
		`<?xml version="1.0" encoding="no-such-encoding"?><FictionBook/>`,
		`<?xml version="1.0" encoding="windows-1251"?><FictionBook><body><p>` + "\xcf\xf0\xe8" + `</p></body></FictionBook>`,
		"<FictionBook><body><section><p>Text.</p>\x00\x01<<<",
		"<FictionBook><body><p>a&nbsp;b&mdash;c&amp;d&#160;&#x2014;</p><p>&nosuch;</p></body></FictionBook>",
		"<FictionBook><body><title><p>T</p></title><epigraph><p>E</p><text-author>A</text-author></epigraph>" +
			"<p>a<emphasis> b </emphasis>c<strong>d</strong><a>[1]</a></p><empty-line/><p>&#160;</p></body></FictionBook>",
		"<FictionBook><body>" + strings.Repeat("<section>", 2000) + "<p>deep</p></body></FictionBook>",
		"",
		"Just some notes.\nNot a book.\n",
		"<html><body><section><p>Not a book</p><empty-line/></section></body></html>",
		"PK\x03\x04 this is not an archive",
		"\x1f\x8b\x08\xff\xff",
	} {
		f.Add([]byte(seed), true)
	}
	// A gzip file and a zip archive that unpack to twice the limit: the
	// parser must stop at the limit.
	bomb := []byte("<FictionBook><body><p>" + strings.Repeat("a", 2*fuzzMaxBookSize) + "</p></body></FictionBook>")
	f.Add(testsupport.Gzip(f, bomb), true)
	f.Add(fuzzZip(f, bomb), true)
	// A zip archive without a book, and a gzip file cut short.
	f.Add([]byte(testsupport.Gzip(f, []byte(book))[:100]), true)

	f.Fuzz(func(t *testing.T, data []byte, parseBody bool) {
		dir := t.TempDir()
		packings := []struct {
			name    string
			content []byte
		}{
			{"plain", data},
			{"zip", fuzzZip(t, data)},
			{"gzip", testsupport.Gzip(t, data)},
		}
		for _, p := range packings {
			path := filepath.Join(dir, p.name+".fb2")
			if err := os.WriteFile(path, p.content, 0o644); err != nil {
				t.Fatal(err)
			}

			lines, err := parseWithTimeout(t, path, parseBody)

			var damaged *DamagedError
			isDamaged := errors.As(err, &damaged)
			if isDamaged && damaged.Err == nil {
				t.Fatalf("%s: a DamagedError without its cause", p.name)
			}
			if err != nil && !isDamaged && len(lines) > 0 {
				t.Fatalf("%s: %d lines together with the error %v", p.name, len(lines), err)
			}

			checkLinesShape(t, lines)

			size := 0
			for _, line := range lines {
				size += len(line.Text)
			}
			if size > fuzzMaxBookSize {
				t.Fatalf("%s: %d bytes of text from a book limited to %d", p.name, size, fuzzMaxBookSize)
			}
		}
	})
}

// fuzzLines turns a fuzzed string into lines for the formatter: every line of
// the string is one Line, its first byte gives the kind and the rest is the
// text. The lines are what a parser can give: a SectionStart and an
// EmptyLine have no text, every other line has some, in valid UTF-8. Kinds
// beyond the known ones are made as well; FormatBook takes them as
// paragraphs.
func fuzzLines(s string) []Line {
	var lines []Line
	for _, row := range strings.Split(s, "\n") {
		if row == "" {
			continue
		}
		line := Line{Kind: LineKind(row[0] % 8)}
		if line.Kind != SectionStart && line.Kind != EmptyLine {
			line.Text = strings.ToValidUTF8(row[1:], "�")
			if line.Text == "" {
				continue
			}
		}
		lines = append(lines, line)
	}
	return lines
}

// unfuzzLines is the reverse of fuzzLines, for seeds.
func unfuzzLines(lines []Line) string {
	var out strings.Builder
	for _, line := range lines {
		out.WriteByte(byte(line.Kind))
		out.WriteString(line.Text)
		out.WriteByte('\n')
	}
	return out.String()
}

// fuzzWidth turns a fuzzed integer into a width from below zero to a few
// hundred. Wider is not tried: every line of a centred title or an epigraph
// is as long as the width, so a width of a billion asks for that much
// memory, which is what was asked and no fault.
func fuzzWidth(w int) int {
	return w % 400
}

// letters is the text with its spaces left out: the formatter breaks lines
// at spaces, adds spaces and cuts long words, and does nothing else to the
// text.
func letters(s string) string {
	return strings.ReplaceAll(s, " ", "")
}

// Whatever lines a parser gives, at any width, justified or not, the
// formatter does not panic. Below MinWidth it gives ErrTooNarrow and no
// text, otherwise no error. All of the text is shown, in its order, and
// nothing but spaces is added: this is what is left of "no {{...}} tag in
// the output" since the kind of a line is held beside its text (#89), and it
// holds as well for a text that holds such brackets itself.
//
// No formatted row is wider than the width, counted in terminal cells (#49,
// the property #54 waited for).
func FuzzFormatBook(f *testing.F) {
	for _, content := range fuzzBooks(f) {
		path := filepath.Join(f.TempDir(), "book.fb2")
		if err := os.WriteFile(path, content, 0o644); err != nil {
			f.Fatal(err)
		}
		_, parsed, err := ParseBook(path, true)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(unfuzzLines(parsed), 30, false)
		f.Add(unfuzzLines(parsed), MinWidth, true)
	}
	// From TestFormatBook, TestFormatBookWidth and TestFormatBookBrackets.
	brackets := "{{title}}{{emon}}text{{emoff}} with {{name}} and {{section}} and }} and {{ in it"
	for _, seed := range []struct {
		lines   []Line
		width   int
		justify bool
	}{
		{lns("{{title}}Title"), 21, false},
		{lns("{{epi}}Epigraph"), 20, false},
		{lns("{{section}}", "A paragraph."), 40, false},
		{lns(strings.Repeat("word ", 30)), 40, true},
		{lns("some text to format"), MinWidth - 1, false},
		{lns("some text to format"), -5, false},
		{lns("{{epi}}" + strings.Repeat("epigraph ", 12)), 25, false},
		{lns("{{epi}}"+strings.Repeat("epigraph ", 12), "", "{{epiauth}}Somebody"), 31, true},
		{[]Line{{Kind: Title, Text: brackets}, {Kind: Paragraph, Text: brackets}, {Kind: Epigraph, Text: brackets}}, 33, true},
		{lns("я ты он " + strings.Repeat("очень-длинное-слово", 5)), MinWidth, true},
	} {
		f.Add(unfuzzLines(seed.lines), seed.width, seed.justify)
	}

	f.Fuzz(func(t *testing.T, text string, width int, justify bool) {
		lines, width := fuzzLines(text), fuzzWidth(width)

		got, err := FormatBook(lines, width, justify)
		if width < MinWidth {
			if !errors.Is(err, ErrTooNarrow) || got != nil {
				t.Fatalf("width %d: %d lines and error %v, want ErrTooNarrow", width, len(got), err)
			}
			return
		}
		if err != nil {
			t.Fatalf("width %d: %v", width, err)
		}

		var want strings.Builder
		for _, line := range lines {
			want.WriteString(line.Text)
		}
		if shown := letters(strings.Join(got, "")); shown != letters(want.String()) {
			t.Fatalf("width %d, justify %v: shown is\n%q\nwant all of\n%q", width, justify, shown, letters(want.String()))
		}
		for i, row := range got {
			if cells := cellsOf(row, TerminalCells); cells > width {
				t.Fatalf("width %d, justify %v: row %d %q takes %d cells", width, justify, i+1, row, cells)
			}
		}
	})
}

// A place in a book taken from a row at one width is found at any other
// width, exactly (#118): RowOf gives the row of the other width that holds
// the same character of the same line of the book, which no share of the
// rows can do. Every row tells truly where it comes from: its text, without
// spaces, begins the text of its line from its Offset on. The rows of a book
// are in the order of their places, which RowOf counts on.
func FuzzPlaceAcrossWidths(f *testing.F) {
	for _, content := range fuzzBooks(f) {
		path := filepath.Join(f.TempDir(), "book.fb2")
		if err := os.WriteFile(path, content, 0o644); err != nil {
			f.Fatal(err)
		}
		_, parsed, err := ParseBook(path, true)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(unfuzzLines(parsed), 30, 80, false)
		f.Add(unfuzzLines(parsed), 120, MinWidth, true)
	}
	for _, seed := range []struct {
		lines  []Line
		widths [2]int
	}{
		{lns(strings.Repeat("word ", 60), strings.Repeat("longer words ", 40)), [2]int{40, 25}},
		{lns("{{title}}"+strings.Repeat("Title ", 20), "{{section}}", strings.Repeat("text ", 50)), [2]int{21, 67}},
		{lns("{{epi}}"+strings.Repeat("epigraph ", 12), "", "{{epiauth}}Somebody"), [2]int{31, 90}},
		{lns("я ты он "+strings.Repeat("очень-длинное-слово ", 9), "中文字 "+strings.Repeat("中文", 30)), [2]int{MinWidth, 33}},
	} {
		f.Add(unfuzzLines(seed.lines), seed.widths[0], seed.widths[1], true)
	}

	f.Fuzz(func(t *testing.T, text string, from, to int, justify bool) {
		lines := fuzzLines(text)
		from, to = MinWidth+abs(fuzzWidth(from))%200, MinWidth+abs(fuzzWidth(to))%200

		before, err := FormatRows(lines, from, justify)
		if err != nil {
			t.Fatal(err)
		}
		after, err := FormatRows(lines, to, justify)
		if err != nil {
			t.Fatal(err)
		}
		checkRowOrigins(t, lines, after, to)

		for i, r := range before {
			j := RowOf(after, r.Line, r.Offset)
			found := after[j]
			if found.Line != r.Line || found.Offset > r.Offset ||
				(j+1 < len(after) && after[j+1].Line == r.Line && after[j+1].Offset <= r.Offset) {
				t.Fatalf("row %d at width %d begins at line %d, character %d; at width %d RowOf gives row %d, %+v, which does not hold it",
					i, from, r.Line, r.Offset, to, j, found)
			}
		}
	})
}

// checkRowOrigins fails the test if a row does not come from where it says
// (see FuzzPlaceAcrossWidths), or the rows are not in the order of their
// places.
func checkRowOrigins(t *testing.T, lines []Line, rows []Row, width int) {
	t.Helper()
	for i, r := range rows {
		if r.Line < 0 || r.Line >= len(lines) {
			t.Fatalf("width %d: row %d %+v is of no line of the book", width, i, r)
		}
		chars := []rune(lines[r.Line].Text)
		if r.Offset < 0 || r.Offset > len(chars) ||
			!strings.HasPrefix(letters(string(chars[r.Offset:])), letters(r.Text)) {
			t.Fatalf("width %d: row %d %+v is not the text of line %d from character %d: %q",
				width, i, r, r.Line, r.Offset, lines[r.Line].Text)
		}
		if i > 0 {
			p := rows[i-1]
			if r.Line < p.Line || (r.Line == p.Line && r.Offset < p.Offset) {
				t.Fatalf("width %d: row %d %+v comes before row %d %+v", width, i, r, i-1, p)
			}
		}
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// Justify keeps the words of a string in their order and adds nothing but
// spaces. A string that takes fewer cells than the width and has a space
// comes out exactly as wide as the width, in cells.
func FuzzJustify(f *testing.F) {
	// From TestJustify.
	for _, seed := range []struct {
		s     string
		width int
	}{
		{"a b c", 7},
		{"a b c d", 8},
		{"abcde", 10},
		{"a b c", 5},
		{"a b c", 3},
		{"", 5},
		{"я ты он", 9},
		{"the quick brown fox jumps", 40},
		{" a b ", 9},
	} {
		f.Add(seed.s, seed.width)
	}

	f.Fuzz(func(t *testing.T, s string, width int) {
		// Justify takes the text of a line, which is valid UTF-8.
		if !utf8.ValidString(s) {
			return
		}
		width = fuzzWidth(width)

		got := Justify(s, width)

		if !equalWords(got, s) {
			t.Fatalf("Justify(%q, %d) = %q: the words changed", s, width, got)
		}
		if letters(got) != letters(s) {
			t.Fatalf("Justify(%q, %d) = %q: more than spaces added", s, width, got)
		}
		if cellsOf(s, TerminalCells) < width && strings.Contains(s, " ") {
			checkJustifiedWidth(t, s, width, got)
		}
	})
}

func checkJustifiedWidth(t *testing.T, s string, width int, got string) {
	t.Helper()
	if cells := cellsOf(got, TerminalCells); cells != width {
		t.Fatalf("Justify(%q, %d) = %q, %d cells wide", s, width, got, cells)
	}
}

// Inputs the fuzzer found that failed (#54), kept as tests.
func TestJustifyFuzzFindings(t *testing.T) {
	tests := []struct {
		name  string
		s     string
		width int
	}{
		// Each space after the first of a run counted as a gap that had
		// already had its share, so the spaces left over were never added.
		{"two spaces in a row", "0  0", 9},
		{"a space at each end", " a b ", 9},
		{"wide characters", "中 文  字", 12},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkJustifiedWidth(t, tt.s, tt.width, Justify(tt.s, tt.width))
		})
	}
}

// equalWords tells whether a and b hold the same words, separated by
// spaces, in the same order.
func equalWords(a, b string) bool {
	words := func(s string) []string {
		return strings.FieldsFunc(s, func(r rune) bool { return r == ' ' })
	}
	wa, wb := words(a), words(b)
	if len(wa) != len(wb) {
		return false
	}
	for i := range wa {
		if wa[i] != wb[i] {
			return false
		}
	}
	return true
}

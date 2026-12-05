package app

import (
	"reflect"
	"strings"
	"testing"

	cf "github.com/harleypig/termreader/internal/config"
	fbutils "github.com/harleypig/termreader/internal/fb2text"
	"github.com/harleypig/termreader/internal/testsupport"
)

// stylesheetKinds are the test books whose looks come from a stylesheet or
// a style attribute, and so differ with the looks part of readerBookStyles
// on; every other book looks as it did before the part was built.
var stylesheetKinds = map[string]bool{"epub-style-example": true, "epub-style-cascade": true, "epub-style-looks": true}

// shownBook formats book as a session with conf shows it at width, and
// returns its rows and the stretches TextStyles gives them.
func shownBook(t *testing.T, conf cf.Config, book *Book, width int) ([]fbutils.Row, [][]Styled) {
	t.Helper()
	s := &Session{conf: conf}
	rows, err := s.formatRows(book, width)
	if err != nil {
		t.Fatal(err)
	}
	s.book, s.lines = *book, rows
	return rows, s.TextStyles(0, len(rows))
}

// The pins of step 2, over every test book that reads, at two widths:
//
//   - with the looks part on, every FB2 book and every EPUB book without
//     a stylesheet is drawn as it was before it was built: the same rows
//     and the same stretches in the same looks as a book read without its
//     styles (ReadBook, the path of master);
//   - with readerBookStyles off, every book is drawn as master draws it
//     with readerBoxes off: off takes the boxes as well as the looks;
//   - on or off, the text is the same: rows, lines, places and contents.
//
// Falsifier: a base look that differs from the look its tag had (Code
// read as no face, say), marks of the form on an FB2 book, the form's
// marks shown with the part off, or a form that changes a line's text.
func TestLooksPins(t *testing.T) {
	var on, off cf.Config
	if err := off.SetOption("readerBookStyles = off"); err != nil {
		t.Fatal(err)
	}
	for _, kind := range testsupport.Kinds {
		if kind.Outcome == testsupport.Refused {
			continue
		}
		built := testsupport.BuildKind(t, kind.Name)
		path := testsupport.TempFile(t, built.Name, built.Data)
		plain, err := ReadBook(path)
		if err != nil {
			t.Fatalf("%s: %v", kind.Name, err)
		}
		looked, err := ReadBookLooks(path, true)
		if err != nil {
			t.Fatalf("%s with looks: %v", kind.Name, err)
		}
		// a structural pin of the cost with the part off: the book is read
		// by the call master makes (ParseBookContents) and no form is made,
		// which a measure of allocations could only approach, with slack
		if plain.form != nil || plain.looked != nil {
			t.Errorf("%s: read with the form with the looks part off", kind.Name)
		}
		if strings.HasPrefix(kind.Name, "fb2") != (looked.form == nil) {
			t.Errorf("%s: read with the form %v", kind.Name, looked.form != nil)
		}
		if !reflect.DeepEqual(looked.parsed, plain.parsed) || !reflect.DeepEqual(looked.toc, plain.toc) {
			t.Errorf("%s: the lines or the contents differ when read with the form", kind.Name)
		}

		for _, width := range []int{fbutils.MinWidth, 60} {
			// off takes the boxes away as well, so its rows are those of
			// the book read without its styles and shown without boxes
			wantRows, wantStyles := shownBook(t, on, plain, width)
			wantOffRows, wantOffStyles := shownBook(t, off, plain, width)
			rowsOn, stylesOn := shownBook(t, on, looked, width)
			rowsOff, stylesOff := shownBook(t, off, looked, width)
			if len(rowsOn) != len(wantRows) || len(rowsOff) != len(wantOffRows) {
				t.Fatalf("%s at %d: %d rows on, %d off, want %d and %d", kind.Name, width, len(rowsOn), len(rowsOff), len(wantRows), len(wantOffRows))
			}
			for i, w := range wantRows {
				a := rowsOn[i]
				if a.Text != w.Text || a.Line != w.Line || a.Offset != w.Offset || a.Frame != w.Frame || a.Indent != w.Indent {
					t.Fatalf("%s at %d: row %d is %q on, %q before", kind.Name, width, i, a.Text, w.Text)
				}
			}
			for i, w := range wantOffRows {
				if b := rowsOff[i]; b.Text != w.Text || b.Line != w.Line || b.Offset != w.Offset || b.Frame != w.Frame {
					t.Fatalf("%s at %d: row %d is %q off, %q before", kind.Name, width, i, b.Text, w.Text)
				}
			}
			if !reflect.DeepEqual(stylesOff, wantOffStyles) {
				t.Errorf("%s at %d: with the looks part off the stretches differ", kind.Name, width)
			}
			if !stylesheetKinds[kind.Name] && !reflect.DeepEqual(stylesOn, wantStyles) {
				t.Errorf("%s at %d: with the looks part on the stretches differ\n%v\nwant\n%v", kind.Name, width, stylesOn, wantStyles)
			}
			if stylesheetKinds[kind.Name] && reflect.DeepEqual(stylesOn, wantStyles) {
				t.Errorf("%s at %d: its stylesheet changes no look", kind.Name, width)
			}
		}
	}
}

// What a look of the form is shown as, property by property: the table
// of the brief of step 2. Falsifier: any row of the mapping changed.
func TestLookOfStyle(t *testing.T) {
	type c struct {
		style   fbutils.Style
		kinds   []cf.StyleKind
		letters Letters
	}
	for _, tt := range []c{
		{fbutils.Style{Slant: "italic"}, []cf.StyleKind{cf.StyleItalic}, LettersAsWritten},
		{fbutils.Style{Slant: "oblique"}, []cf.StyleKind{cf.StyleItalic}, LettersAsWritten},
		{fbutils.Style{Slant: "upright"}, nil, LettersAsWritten},
		{fbutils.Style{Weight: 600}, []cf.StyleKind{cf.StyleBold}, LettersAsWritten},
		{fbutils.Style{Weight: 500}, nil, LettersAsWritten},
		{fbutils.Style{Weight: 400}, nil, LettersAsWritten},
		{fbutils.Style{Lines: "underline line-through overline"}, []cf.StyleKind{cf.StyleUnderline, cf.StyleStruck}, LettersAsWritten},
		{fbutils.Style{Lines: "overline"}, nil, LettersAsWritten},
		{fbutils.Style{Lines: "none"}, nil, LettersAsWritten},
		{fbutils.Style{Face: "monospace"}, []cf.StyleKind{cf.StyleFixed}, LettersAsWritten},
		{fbutils.Style{Face: "Courier New, monospace"}, []cf.StyleKind{cf.StyleFixed}, LettersAsWritten},
		{fbutils.Style{Face: "Georgia, monospace"}, nil, LettersAsWritten},
		{fbutils.Style{SmallCaps: "small-caps", Transform: "lowercase"}, []cf.StyleKind{cf.StyleSmallCaps}, LettersUpper},
		{fbutils.Style{SmallCaps: "normal"}, nil, LettersAsWritten},
		{fbutils.Style{Transform: "uppercase"}, nil, LettersUpper},
		{fbutils.Style{Transform: "lowercase"}, nil, LettersLower},
		{fbutils.Style{Transform: "capitalize"}, nil, LettersTitle},
		{fbutils.Style{Color: "#ff0000", Size: fbutils.Length{Num: 2, Unit: "em", Said: true}}, nil, LettersAsWritten},
	} {
		var want styleSet
		for _, k := range tt.kinds {
			want = want.with(k)
		}
		if got := lookOfStyle(tt.style); got.kinds != want || got.letters != tt.letters {
			t.Errorf("%+v: %b %d, want %b %d", tt.style, got.kinds, got.letters, want, tt.letters)
		}
	}
}

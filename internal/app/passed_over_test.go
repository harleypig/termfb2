package app

import (
	"testing"

	fbutils "github.com/harleypig/termreader/internal/fb2text"
	"github.com/harleypig/termreader/internal/testsupport"
)

// cascadeNotice is what the bottom line says as epub-style-cascade opens
// with -show-passed-over: its stylesheet's unread selectors first, of the
// two parts passed over.
const cascadeNotice = "styles: 2 passed over, first: OEBPS/cascade.css: 2 selectors of kinds not read yet " +
	"(an id, a child or sibling, an attribute, a pseudo-class or pseudo-element)"

// The notice of what of a book's styles was passed over (#190, decision
// 5): the first part and why, the count first where there are more.
// Falsifier: the count left out, or put after the reason where a cut line
// loses it; a notice for a book with nothing passed over.
func TestPassedOverNotice(t *testing.T) {
	one := []fbutils.PassedOver{{What: "missing.css", Why: "not in the book"}}
	three := append(one, fbutils.PassedOver{What: "a.css", Why: "larger than 1 MiB"}, fbutils.PassedOver{What: "b.css", Why: "not UTF-8"})
	for _, tt := range []struct {
		name string
		form *fbutils.Styles
		want string
	}{
		{"no form", nil, ""},
		{"nothing passed over", fbutils.NewStyles(), ""},
		{"one", &fbutils.Styles{PassedOver: one}, "styles: 1 passed over: missing.css: not in the book"},
		{"three", &fbutils.Styles{PassedOver: three}, "styles: 3 passed over, first: missing.css: not in the book"},
	} {
		if got := PassedOverNotice(tt.form); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
}

// A session told to (TellPassedOver) says as a book opens what of its
// styles was passed over, in the first view only, with the looks part of
// readerBookStyles on and off (the form is read for it then, and not
// drawn); a session not told says nothing, and a book with nothing passed
// over, an FB2 book among them, says nothing.
//
// Falsifier: TellPassedOver not reaching the open (restorePlace), the form
// not read with the looks part off (ReadsForm), its marks drawn then, or
// the notice in a second view.
func TestPassedOverToldAsTheBookOpens(t *testing.T) {
	cascade := testsupport.BuildKind(t, "epub-style-cascade")
	example := testsupport.BuildKind(t, "epub-style-example")
	fb2 := testsupport.BuildKind(t, "fb2-styles")
	for _, tt := range []struct {
		name, bookStyles string
		tell             bool
		book             testsupport.Built
		want             string
	}{
		{"told, looks on", "on", true, cascade, cascadeNotice},
		{"told, looks off", "off", true, cascade, cascadeNotice},
		{"told, boxes alone", "boxes", true, cascade, cascadeNotice},
		{"not told", "on", false, cascade, ""},
		{"told, nothing passed over", "on", true, example, ""},
		{"told, an FB2 book", "on", true, fb2, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := sessionIn(t, t.TempDir(), false)
			if err := s.conf.SetOption("readerBookStyles = " + tt.bookStyles); err != nil {
				t.Fatal(err)
			}
			if tt.tell {
				s.TellPassedOver()
			}
			path := testsupport.TempFile(t, tt.book.Name, tt.book.Data)
			book, err := ReadBookLooks(s.ChooseBook(path), s.ReadsForm())
			if err != nil {
				t.Fatal(err)
			}
			view, err := s.Start(book, 80, 22)
			if err != nil {
				t.Fatal(err)
			}
			if view.PlaceNotice != tt.want {
				t.Errorf("the first view says %q, want %q", view.PlaceNotice, tt.want)
			}
			if again := s.view(); again.PlaceNotice != "" {
				t.Errorf("the second view says %q too", again.PlaceNotice)
			}
			if !s.conf.BookStyles.Looks() {
				for row := range s.lines {
					for _, m := range s.lines[row].Marks {
						if m.Look != 0 {
							t.Fatalf("row %d has a mark of the form with the looks part off: %+v", row, m)
						}
					}
				}
			}
		})
	}
}

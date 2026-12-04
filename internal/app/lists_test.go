package app

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	cf "github.com/harleypig/termreader/internal/config"
	fbutils "github.com/harleypig/termreader/internal/fb2text"
	"github.com/harleypig/termreader/internal/testsupport"
)

// The items of a list of an EPUB stand directly under each other, with the
// space between paragraphs on (#160): no row between two items, a nested
// list's included, and the rows before and after the whole list stay, as
// do the row between two lists and the one between two paragraphs of one
// item. The space adds rows and nothing else, so the rows of text are those
// without space, line and offset alike: a place saved in the book stays
// where it was. Goes red if the reader puts a row of space between two
// items again, leaves out one of the rows that stay, or if the space moves
// a row of text.
func TestListItemsStandUnderEachOther(t *testing.T) {
	built := testsupport.BuildKind(t, "epub-lists")
	book, err := ReadBook(testsupport.TempFile(t, built.Name, built.Data))
	if err != nil {
		t.Fatal(err)
	}

	rowsAt := func(space int) []fbutils.Row {
		t.Helper()
		s := &Session{conf: cf.Config{ParagraphSpace: space}}
		rows, err := s.formatRows(book.parsed, 80)
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}

	var shown []string
	for _, r := range rowsAt(1) {
		if r.Frame == fbutils.Space {
			shown = append(shown, "space")
		} else {
			shown = append(shown, strings.TrimSpace(r.Text))
		}
	}
	from, to := slices.Index(shown, "Before the lists."), slices.Index(shown, "After the lists.")
	if from < 0 || to < from {
		t.Fatalf("no list between the paragraphs in\n%q", shown)
	}
	want := []string{
		"Before the lists.", "space", "- Apples", "- Stone fruit", "- Plums", "- Cherries", "- Grapes",
		"space", "1. First step.", "space", "Its second paragraph.", "2. Second step.", "space", "After the lists.",
	}
	if got := shown[from : to+1]; !reflect.DeepEqual(got, want) {
		t.Errorf("rows\n%q\nwant\n%q", got, want)
	}

	text := slices.DeleteFunc(rowsAt(1), func(r fbutils.Row) bool { return r.Frame == fbutils.Space })
	if plain := rowsAt(0); !reflect.DeepEqual(text, plain) {
		t.Errorf("the rows of text with space differ from those without")
	}
}

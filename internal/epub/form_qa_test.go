package epub

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/fb2text"
	"github.com/harleypig/termreader/internal/testsupport"
)

// Each tag that makes a mark gets, from a book with no stylesheet, the look
// the base gives its mark (fb2text.BaseMarkLook) and nothing else, and a
// mark the base gives no look adds no stretch. This is the half of "the two
// parsers share one base" that TestFormFB2LikeEPUB does not reach: it
// compares only the plain books, whose marks are emphasis and strong, so
// the EPUB form dropping the base of code, s, del or u (seen: a baseLook
// that returns the empty style for them) left it green.
//
// Falsifiers: baseLook not starting from BaseMarkLook for a tag (the
// stretch has no look, or the wrong one); the form giving a stretch to a
// mark the base says nothing about (sub, small, mark); a tag of markTags
// no longer read as a mark. What it does not cover: nesting, where a
// stylesheet would change the look, and the block's own look.
func TestFormBaseOfEachTag(t *testing.T) {
	tags := make([]string, 0, len(markTags))
	for tag := range markTags {
		tags = append(tags, tag)
	}
	slices.Sort(tags)
	// the loop must read every tag, or a lost map reads as a pass
	if len(tags) < 10 {
		t.Fatalf("%d mark tags, want the whole table", len(tags))
	}

	for _, tag := range tags {
		body := fmt.Sprintf("<p>a <%s>MARKED</%s> b</p>", tag, tag)
		lines, table := styledForm(t, styledBook(t, "", body))
		want := fb2text.BaseMarkLook(markTags[tag])

		var found bool
		for _, l := range lines {
			at := strings.Index(l.Text, "MARKED")
			if at < 0 {
				continue
			}
			found = true
			var got []fb2text.Style
			for _, s := range l.Styles {
				if s.Start < at+len("MARKED") && at < s.End {
					got = append(got, table.Table[s.Style])
				}
			}
			switch {
			case want == (fb2text.Style{}) && len(got) != 0:
				t.Errorf("<%s>: stretch %q, want none (the base gives its mark no look)", tag, got[0].Describe())
			case want != (fb2text.Style{}) && (len(got) != 1 || got[0] != want):
				t.Errorf("<%s>: stretches %v, want one of %q", tag, got, want.Describe())
			}
		}
		if !found {
			t.Errorf("<%s>: the marked text is in no line", tag)
		}
	}
}

// A book with no stylesheet has the form FormOfMarks gives its lines: the
// EPUB form of a tag and the form the FB2 parser's path gives a mark are
// one base, on every EPUB test book that carries no stylesheet. Falsifier:
// either side changing a tag's look, or a line's (a heading no longer
// centred in one of them). The books with a stylesheet are left out, since
// there the two are meant to differ; the count below keeps the loop from
// reading nothing.
func TestFormNoSheetIsFormOfMarks(t *testing.T) {
	compared := 0
	for _, k := range testsupport.Kinds {
		if k.Format != testsupport.EPUBFormat || k.Group != testsupport.Works {
			continue
		}
		data := testsupport.BuildKind(t, k.Name).Data
		lines, table := styledForm(t, data)
		if len(table.Origins) > 0 && hasSheetOrigin(table) {
			continue
		}
		got := describeForm(lines, table)
		marks := withoutForm(lines)
		want := describeForm(marks, fb2text.FormOfMarks(marks))
		if !slices.Equal(got, want) {
			t.Errorf("%s:\nform:\n%s\nform of marks:\n%s", k.Name, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		compared++
	}
	if compared < 5 {
		t.Errorf("compared %d books, want the EPUB test books without a stylesheet", compared)
	}
}

// hasSheetOrigin tells whether any look of the table comes from the book's
// own styles rather than from the base.
func hasSheetOrigin(table *fb2text.Styles) bool {
	for _, origins := range table.Origins {
		for _, o := range origins {
			if !strings.HasPrefix(o, "base: ") {
				return true
			}
		}
	}
	return len(table.PassedOver) > 0
}

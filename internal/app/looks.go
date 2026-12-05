package app

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	cf "github.com/harleypig/termreader/internal/config"
	"github.com/harleypig/termreader/internal/epub"
	fbutils "github.com/harleypig/termreader/internal/fb2text"
)

// The looks of an EPUB book's styles (#190, step 2): with the looks part of
// readerBookStyles on, an EPUB book is read with the normal form of its
// styles (fbutils.Styles), and its text is drawn in the looks the form
// gives rather than in those of its tags. The form already starts from the
// looks of the tags (fbutils.BaseMarkLook), so a book without a stylesheet
// or a style attribute looks as it does with the part off.
//
// The form reaches the screen as marks: each line is given in place of its
// tags' marks one mark for each stretch of the form, and one for each part
// of its text in no stretch, with the look of its block, each carrying the
// number of its look in the form's table (fbutils.Mark.Look). FormatLayout
// cuts them to rows as it does every mark, and TextStyles turns the look
// into kinds of text (readerStyles):
//
//   - slant italic or oblique: italic; upright cancels it.
//   - weight 600 or more: bold; normal cancels it. Both: bolditalic.
//   - lines underline and line-through: underline and struck. Overline is
//     not shown: the terminal library the display draws with has no such
//     attribute.
//   - a face that is monospace, or whose first face names a fixed-width
//     family: fixed.
//   - small capitals: smallcaps, drawn in capitals letter for letter.
//   - changed letters (uppercase, lowercase, capitalize): drawn so, with no
//     look of their own.
//
// Colour, face, size and the rest are not shown. Capitals are drawn, never
// written into the text: a letter whose capital is another width or more
// than one letter is drawn as it is, so search, copying and the place in
// the book see the book's own letters.
//
// An FB2 book has no stylesheet, and its looks are those of its tags with
// the part on or off: it is read and drawn as it always was.

// Letters is how the letters of a stretch are drawn: as the book writes
// them, or changed by its styles. The text itself is never changed.
type Letters uint8

// The ways letters are drawn.
const (
	// LettersAsWritten draws the letters as the book writes them.
	LettersAsWritten Letters = iota
	// LettersUpper draws each letter as its capital: text-transform
	// uppercase, and small capitals.
	LettersUpper
	// LettersLower draws each letter as its small letter.
	LettersLower
	// LettersTitle draws the first letter of each word as its capital.
	LettersTitle
)

// formLook is what a look of the form is shown as: its kinds of text, and
// how its letters are drawn.
type formLook struct {
	kinds   styleSet
	letters Letters
}

// lookOfStyle returns what a look of the form is shown as. Only the
// properties of a stretch (fbutils.Style.Run) are read.
func lookOfStyle(s fbutils.Style) formLook {
	var l formLook
	if s.Slant == "italic" || s.Slant == "oblique" {
		l.kinds = l.kinds.with(cf.StyleItalic)
	}
	if s.Weight >= 600 {
		l.kinds = l.kinds.with(cf.StyleBold)
	}
	if strings.Contains(s.Lines, "underline") {
		l.kinds = l.kinds.with(cf.StyleUnderline)
	}
	if strings.Contains(s.Lines, "line-through") {
		l.kinds = l.kinds.with(cf.StyleStruck)
	}
	if fixedFace(s.Face) {
		l.kinds = l.kinds.with(cf.StyleFixed)
	}

	switch {
	case s.SmallCaps == "small-caps":
		l.kinds, l.letters = l.kinds.with(cf.StyleSmallCaps), LettersUpper
	case s.Transform == "uppercase":
		l.letters = LettersUpper
	case s.Transform == "lowercase":
		l.letters = LettersLower
	case s.Transform == "capitalize":
		l.letters = LettersTitle
	}
	return l
}

// fixedFaces are fixed-width families a book names, in lower case, beside
// the generic monospace.
var fixedFaces = []string{
	"monospace", "ui-monospace", "courier", "courier new", "consolas", "menlo", "monaco",
	"lucida console", "lucida sans typewriter", "andale mono", "dejavu sans mono",
	"liberation mono", "noto mono", "noto sans mono", "source code pro", "fira mono",
	"fira code", "inconsolata", "ubuntu mono", "droid sans mono", "roboto mono",
	"sf mono", "cascadia mono", "cascadia code", "jetbrains mono", "ibm plex mono",
	"pt mono", "fixed", "fixedsys", "typewriter",
}

// fixedFace tells whether the first face of a list of faces as the form
// gives it ("Courier New, monospace") is fixed-width: the generic
// monospace, or a family known to be. The first is the face the book asks
// for; the rest are what to use without it.
func fixedFace(faces string) bool {
	first, _, _ := strings.Cut(faces, ",")
	first = strings.ToLower(strings.TrimSpace(first))
	return first != "" && slices.Contains(fixedFaces, first)
}

// formLooks returns what each look of the table is shown as, by its number.
func formLooks(table *fbutils.Styles) []formLook {
	looks := make([]formLook, len(table.Table))
	for n, s := range table.Table {
		looks[n] = lookOfStyle(s)
	}
	return looks
}

// setForm gives the book the form of its styles: what each look is shown
// as, and marks made from it for the lines whose looks differ from those
// of their tags. Of the form itself only what was passed over is kept: the
// table and the form of each line are not needed once the marks are made.
func (b *Book) setForm(form *fbutils.Styles) {
	b.shownAs = formLooks(form)
	b.looked = lookedMarks(b.parsed, form, b.shownAs)
	b.form = &fbutils.Styles{PassedOver: form.PassedOver}
}

// noMarks is the marks of a line the form gives no look where its tags
// give one: not nil, so that it is told from a line that keeps its own.
var noMarks = []fbutils.Mark{}

// lookedMarks returns, for each line of a book by its index, marks made
// from the form of its styles: one for each stretch, and one for each part
// of its text in no stretch where its block's look shows (the package notes
// above); looks is what each look is shown as. A line whose marks would
// draw it as the marks of its tags do (sameLooks), or that has the looks of
// its tags (fbutils.LineLook.Tags, or past the form's lines), has nil and
// keeps its own; the result is nil where every line does, so that a book
// whose styles change no look keeps no second copy of anything. parsed is
// not changed.
func lookedMarks(parsed []fbutils.Line, form *fbutils.Styles, looks []formLook) [][]fbutils.Mark {
	shows := func(n int) bool { return n > 0 && n < len(looks) && looks[n] != formLook{} }

	var out [][]fbutils.Mark
	for i := range parsed {
		l := &parsed[i]
		if i >= len(form.Lines) || form.Lines[i].Tags || l.Text == "" {
			continue
		}

		ll := form.Lines[i]
		block := shows(ll.Style)
		var marks []fbutils.Mark
		at := 0
		gap := func(end int) {
			if block && at < end {
				marks = append(marks, fbutils.Mark{Span: fbutils.Span{Start: at, End: end}, Look: int32(ll.Style)})
			}
		}
		for _, st := range ll.Styles {
			if st.Start < at || st.End > len(l.Text) || st.Start >= st.End {
				continue
			}
			gap(st.Start)
			marks = append(marks, fbutils.Mark{Span: st.Span, Look: int32(st.Style)})
			at = st.End
		}
		gap(len(l.Text))
		if sameLooks(l.Marks, marks, looks) {
			continue
		}

		if out == nil {
			out = make([][]fbutils.Mark, len(parsed))
		}
		if marks == nil {
			marks = noMarks
		}
		out[i] = marks
	}
	return out
}

// sameLooks tells whether a line drawn with the marks form, made from the
// form of the book's styles, looks as it does drawn with the marks of its
// tags, tags: every part of its text in the same kinds of text, and no
// letters drawn changed. TextStyles then gives both the same stretches, as
// both put the kinds of a part together with lookOf.
func sameLooks(tags, form []fbutils.Mark, looks []formLook) bool {
	type edge struct {
		at    int
		kinds styleSet
		delta int
		side  int
	}

	var edges []edge
	for _, m := range tags {
		if kind, ok := markStyles[m.Kind]; ok && m.Start < m.End {
			k := styleSet(0).with(kind)
			edges = append(edges, edge{m.Start, k, 1, 0}, edge{m.End, k, -1, 0})
		}
	}
	for _, m := range form {
		if m.Look <= 0 || int(m.Look) >= len(looks) || m.Start >= m.End {
			continue
		}
		fl := looks[m.Look]
		if fl.letters != LettersAsWritten {
			return false
		}
		if fl.kinds != 0 {
			edges = append(edges, edge{m.Start, fl.kinds, 1, 1}, edge{m.End, fl.kinds, -1, 1})
		}
	}
	slices.SortFunc(edges, func(a, b edge) int { return cmp.Compare(a.at, b.at) })

	// how many marks of each kind are open on each side, between one place
	// where a mark begins or ends and the next
	var open [2][32]int
	for i := 0; i < len(edges); {
		at := edges[i].at
		for ; i < len(edges) && edges[i].at == at; i++ {
			e := edges[i]
			for _, kind := range allStyles {
				if e.kinds.has(kind) {
					open[e.side][kind] += e.delta
				}
			}
		}
		for _, kind := range allStyles {
			if (open[0][kind] > 0) != (open[1][kind] > 0) {
				return false
			}
		}
	}
	return true
}

// lookedMarksOf gives the marks of a line made from the form of the book's
// styles, for fbutils.Layout.Marks: ok is false for a line that keeps its
// own.
func (b *Book) lookedMarksOf(line int) ([]fbutils.Mark, bool) {
	if line < len(b.looked) && b.looked[line] != nil {
		return b.looked[line], true
	}
	return nil, false
}

// readForm reads the form of the current book's styles where it was read
// without them, as when the looks part of readerBookStyles is turned on
// while an EPUB book is open. Where the book cannot be read again, or its
// text is no longer that of the lines shown, it stays without them.
func (s *Session) readForm() {
	b := &s.book
	if b.form != nil || b.format != "EPUB" || len(b.parsed) == 0 {
		return
	}

	_, lines, _, form, err := epub.ParseBookContentsStyles(b.FileName)
	if form == nil || len(lines) != len(b.parsed) {
		return
	}
	if err != nil && b.damage == nil {
		return
	}
	for i := range lines {
		if lines[i].Text != b.parsed[i].Text {
			return
		}
	}
	b.setForm(form)
}

// rowFormStyles is rowStyles for the marks of a row made from the form of
// a book's styles, which never overlap: each in what its look is shown as.
func rowFormStyles(marks []fbutils.RowMark, styles cf.Styles, looks []formLook) []Styled {
	var out []Styled
	for _, m := range marks {
		if m.Look <= 0 || int(m.Look) >= len(looks) || m.Start >= m.End {
			continue
		}
		fl := looks[m.Look]
		look := lookOf(fl.kinds, styles)
		if look.Plain() && fl.letters == LettersAsWritten {
			continue
		}
		if n := len(out); n > 0 && out[n-1].End == m.Start && out[n-1].Look == look && out[n-1].Letters == fl.letters {
			out[n-1].End = m.End
			continue
		}
		out = append(out, Styled{Start: m.Start, End: m.End, Look: look, Letters: fl.letters})
	}
	return out
}

// TellPassedOver makes every book the session opens from now on, the first
// one and those from the library, say on the bottom line of the reader
// what of its styles was passed over and why (PassedOverNotice), for the
// command-line option -show-passed-over. It is no setting: nothing of it
// is saved or read from the settings file.
//
// An EPUB book is read with the form of its styles for it also where the
// looks part of readerBookStyles is off (ReadsForm): the notice is what
// was asked for, and the form is not drawn then (shownLines).
func (s *Session) TellPassedOver() {
	s.tellPassedOver = true
}

// ReadsForm tells whether an EPUB book is to be read with the normal form
// of its styles (ReadBookLooks): for the looks part of readerBookStyles, or
// for TellPassedOver.
func (s *Session) ReadsForm() bool {
	return s.conf.BookStyles.Looks() || s.tellPassedOver
}

// passedOverNotice is what the bottom line says as the current book opens
// where TellPassedOver was asked for; "" where it was not, or nothing was
// passed over.
func (s *Session) passedOverNotice() string {
	if !s.tellPassedOver {
		return ""
	}
	return PassedOverNotice(s.book.form)
}

// PassedOverNotice says what of a book's styles was passed over: the first
// part and why, and how many there are where there are more, the count
// first so that a cut line keeps it. "" for a book read without its form,
// or with nothing passed over. -styles prints them all.
func PassedOverNotice(form *fbutils.Styles) string {
	if form == nil || len(form.PassedOver) == 0 {
		return ""
	}

	first := form.PassedOver[0]
	head := "styles: 1 passed over: "
	if n := len(form.PassedOver); n > 1 {
		head = "styles: " + strconv.Itoa(n) + " passed over, first: "
	}
	return head + first.What + ": " + first.Why
}

package app

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/harleypig/termreader/internal/epub"
	fbutils "github.com/harleypig/termreader/internal/fb2text"
)

// WriteStyles writes to w what a book asks its text to look like (#190):
// the looks of the normal form of its styles, each with where it came
// from; what of its stylesheets was passed over, and why; and each line
// that has a look, with its block's look and each stretch whose look
// differs. An EPUB book's looks come from its stylesheets over the base;
// an FB2 book's from its tags through the same base. The book is read
// whole and nothing is written but to w. A damaged book is printed as far
// as it was read, and the damage is said under what was passed over.
func WriteStyles(w io.Writer, fileName string) error {
	if err := CheckBookFile(fileName); err != nil {
		return err
	}
	isZip, other := sniff(fileName)
	if other != "" {
		return bookError(fileName, &notBookError{&UnsupportedFormatError{Format: other}})
	}

	format := "FB2"
	var lines []fbutils.Line
	var table *fbutils.Styles
	err := epub.ErrNotEPUB
	if isZip {
		_, lines, table, err = epub.ParseBookStyles(fileName)
	}
	if errors.Is(err, epub.ErrNotEPUB) {
		_, lines, err = fbutils.ParseBook(fileName, true)
		table = fbutils.FormOfMarks(lines)
	} else {
		format = "EPUB"
	}
	if err != nil {
		var damaged *fbutils.DamagedError
		if !errors.As(err, &damaged) || len(lines) == 0 {
			return bookError(fileName, notBook(format, fileName, err))
		}
		table.PassOver(fileName, "the book is damaged, and what follows is what was read before it: "+damaged.Err.Error())
	}

	fmt.Fprintf(w, "Styles of %s (%s)\n\n", fileName, format)
	fmt.Fprintf(w, "Looks: %d\n", len(table.Table)-1)
	for n := 1; n < len(table.Table); n++ {
		look := table.Table[n].Describe()
		if look == "" {
			look = "(says nothing)"
		}
		fmt.Fprintf(w, "  style %d: %s\n", n, look)
		if len(table.Origins[n]) > 0 {
			fmt.Fprintf(w, "    from: %s\n", strings.Join(table.Origins[n], ", "))
		}
	}

	if len(table.PassedOver) == 0 {
		fmt.Fprint(w, "\nPassed over: nothing\n")
	} else {
		fmt.Fprint(w, "\nPassed over:\n")
		for _, p := range table.PassedOver {
			fmt.Fprintf(w, "  %s: %s\n", p.What, p.Why)
		}
	}

	fmt.Fprint(w, "\nLines:\n")
	for i, l := range lines {
		if l.Style == 0 && len(l.Styles) == 0 {
			continue
		}
		block := table.Table[l.Style]
		fmt.Fprintf(w, "line %d %q\n", i+1, l.Text)
		if l.Style != 0 {
			fmt.Fprintf(w, "     block: %s [style %d]\n", block.Describe(), l.Style)
		}
		for _, s := range l.Styles {
			fmt.Fprintf(w, "     %q: %s [style %d]%s\n", l.Text[s.Start:s.End],
				table.Table[s.Style].DescribeAgainst(block), s.Style, marksOver(l.Marks, s.Span))
		}
	}
	return nil
}

// marksOver returns the kinds of the marks over a part of a line, as
// " (mark: italic)", or "" for none.
func marksOver(marks []fbutils.Mark, at fbutils.Span) string {
	var kinds []string
	for _, m := range marks {
		if m.Start < at.End && at.Start < m.End {
			kinds = append(kinds, m.Kind.String())
		}
	}
	switch len(kinds) {
	case 0:
		return ""
	case 1:
		return " (mark: " + kinds[0] + ")"
	}
	return " (marks: " + strings.Join(kinds, ", ") + ")"
}

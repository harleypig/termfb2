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
// from and how many lines use it; what of its stylesheets was passed over,
// and why; and the lines by their looks. A run of lines whose block has
// one look and no stretch of another is one entry; a line with stretches
// is written in full, each stretch with its look. Lines with no look are
// left out. An EPUB book's looks come from its stylesheets over the base;
// an FB2 book's from its tags through the same base. The book is read
// whole and nothing is written but to w. A file that is not a book is
// refused as the reader refuses it. A damaged book is printed as far as it
// was read, and the damage is said under what was passed over.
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
		if errors.Is(err, fbutils.ErrNoBookInArchive) {
			err = fmt.Errorf("%w and is not an EPUB book", err)
		}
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
	if len(lines) == 0 {
		return bookError(fileName, notBook(format, fileName, fmt.Errorf("no %s text found", format)))
	}

	uses := make([]int, len(table.Table))
	for _, f := range table.Lines {
		seen := map[int]bool{f.Style: true}
		uses[f.Style]++
		for _, s := range f.Styles {
			if !seen[s.Style] {
				seen[s.Style] = true
				uses[s.Style]++
			}
		}
	}

	fmt.Fprintf(w, "Styles of %s (%s)\n\n", fileName, format)
	fmt.Fprintf(w, "Looks: %d\n", len(table.Table)-1)
	for n := 1; n < len(table.Table); n++ {
		look := table.Table[n].Describe()
		if look == "" {
			look = "(says nothing)"
		}
		fmt.Fprintf(w, "  style %d (%s): %s\n", n, plural(uses[n], "line"), look)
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
	for i := 0; i < len(table.Lines) && i < len(lines); i++ {
		f := table.Lines[i]
		if f.Style == 0 && len(f.Styles) == 0 {
			continue
		}
		block := table.Table[f.Style]
		if len(f.Styles) > 0 {
			fmt.Fprintf(w, "line %d %q\n", i+1, lines[i].Text)
			if f.Style != 0 {
				fmt.Fprintf(w, "     block: %s [style %d]\n", block.Describe(), f.Style)
			}
			for _, s := range f.Styles {
				fmt.Fprintf(w, "     %q: %s [style %d]%s\n", lines[i].Text[s.Start:s.End],
					table.Table[s.Style].DescribeAgainst(block), s.Style, marksOver(lines[i].Marks, s.Span))
			}
			continue
		}

		// the run goes on over lines with no look, and ends at its last
		// line with this one
		last := i
		for j := i + 1; j < len(table.Lines) && j < len(lines); j++ {
			g := table.Lines[j]
			if len(g.Styles) > 0 || (g.Style != 0 && g.Style != f.Style) {
				break
			}
			if g.Style == f.Style {
				last = j
			}
		}
		if last == i {
			fmt.Fprintf(w, "line %d: block %s [style %d]\n", i+1, block.Describe(), f.Style)
		} else {
			fmt.Fprintf(w, "lines %d-%d: block %s [style %d]\n", i+1, last+1, block.Describe(), f.Style)
		}
		i = last
	}
	return nil
}

// plural returns n and the noun, with an s for any n but 1.
func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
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

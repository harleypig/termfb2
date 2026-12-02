// The kinds of book read by the program's own readers. An external test
// package: package testsupport cannot import the readers, whose tests
// import it.
package testsupport_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/app"
	"github.com/harleypig/termreader/internal/epub"
	"github.com/harleypig/termreader/internal/fb2text"
	"github.com/harleypig/termreader/internal/testsupport"
)

// Every kind in the list, written to a file and read as the program reads
// a book (app.ReadBook, which tells the format from the content), then by
// the parser of its format:
//
//   - a book that reads gives the description and the lines it was built
//     from, with no error;
//   - a partial one is opened, and its parser returns a *DamagedError with
//     the lines before the damage;
//   - a refused one is not opened, with the error its kind says.
//
// Goes red on a working kind whose text or description does not come back,
// a packing the program does not recognise (the other parser fails it), a
// broken kind that reads without complaint, and a broken kind that fails
// in another way than its line says.
func TestKindsRead(t *testing.T) {
	for _, kind := range testsupport.Kinds {
		t.Run(kind.Name, func(t *testing.T) {
			if why := testsupport.NotRead[kind.Name]; why != "" {
				t.Skip(why)
			}
			built := testsupport.BuildKind(t, kind.Name)
			path := testsupport.TempFile(t, built.Name, built.Data)

			book, err := app.ReadBook(path)
			if kind.Outcome == testsupport.Refused {
				switch {
				case err == nil:
					t.Errorf("opened, want refused with %q", built.Err)
				case !strings.Contains(err.Error(), built.Err):
					t.Errorf("refused with %q, want %q in it", err, built.Err)
				}
				return
			}
			if err != nil {
				t.Fatalf("refused with %q, want %s", err, kind.Outcome)
			}
			if got := kindInfoOf(book.Info); got != built.Info {
				t.Errorf("program's description %+v, want %+v", got, built.Info)
			}

			parse := fb2text.ParseBook
			if kind.Format == testsupport.EPUBFormat {
				parse = epub.ParseBook
			}
			info, parsed, err := parse(path, true)
			if got := kindInfoOf(info); got != built.Info {
				t.Errorf("parser's description %+v, want %+v", got, built.Info)
			}
			got := linesOf(parsed)

			if kind.Outcome == testsupport.Reads {
				if err != nil {
					t.Errorf("error %q, want none", err)
				}
				sameBookLines(t, got, built.Lines)
				return
			}

			var damaged *fb2text.DamagedError
			if !errors.As(err, &damaged) || !strings.Contains(err.Error(), built.Err) {
				t.Errorf("error %v, want a damaged book with %q", err, built.Err)
			}
			if built.Prefix {
				if len(got) == 0 || len(got) > len(built.Lines) {
					t.Fatalf("%d lines, want from 1 to %d", len(got), len(built.Lines))
				}
				sameBookLines(t, got, built.Lines[:len(got)])
				return
			}
			sameBookLines(t, got, built.Lines)
		})
	}
}

// kindInfoOf returns a description as package testsupport writes it.
func kindInfoOf(i fb2text.BookInfo) testsupport.Info {
	return testsupport.Info{
		FirstName: i.FirstName, LastName: i.LastName, Title: i.Title,
		Sequence: i.Sequence, SequenceNumber: i.SequenceNumber, Language: i.Language, Genre: i.Genre,
	}
}

// linesOf returns lines as package testsupport writes them.
func linesOf(lines []fb2text.Line) []testsupport.Line {
	kinds := map[fb2text.LineKind]testsupport.LineKind{
		fb2text.SectionStart: testsupport.SectionStart, fb2text.Title: testsupport.TitleLine,
		fb2text.Paragraph: testsupport.ParagraphLine, fb2text.EmptyLine: testsupport.EmptyLine,
	}
	out := make([]testsupport.Line, 0, len(lines))
	for _, l := range lines {
		kind, ok := kinds[l.Kind]
		if !ok {
			kind = testsupport.LineKind(fmt.Sprintf("kind %d", l.Kind))
		}
		line := testsupport.Line{Kind: kind, Text: l.Text}
		for _, s := range l.Emphasis {
			line.Emphasised = append(line.Emphasised, l.Text[s.Start:s.End])
		}
		out = append(out, line)
	}
	return out
}

// sameBookLines compares lines with the lines that are wanted, and shows
// the first that differs: a long book does not fit a message.
func sameBookLines(t *testing.T, got, want []testsupport.Line) {
	t.Helper()
	for i := range max(len(got), len(want)) {
		var g, w string
		if i < len(got) {
			g = got[i].String()
		}
		if i < len(want) {
			w = want[i].String()
		}
		if g != w {
			t.Errorf("line %d of %d: %.200s\nwant line %d of %d: %.200s", i, len(got), g, i, len(want), w)
			return
		}
	}
}

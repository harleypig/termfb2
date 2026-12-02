package tui

import (
	"fmt"
	"os"
	"testing"

	"github.com/harleypig/termreader/internal/common"
)

// A reason that is longer than the line under the table is shortened or left
// out, so that the name of the book that cannot be opened is whole there
// (issue #37). The reason a PDF is refused is such a reason on every system;
// on Windows a name the system does not take gives another one.
func TestLibraryEnterOnABookWithALongReason(t *testing.T) {
	tests := []struct {
		cols int
		want string
	}{
		{80, "cannot open book: it is a PDF document; termreader reads FB2... (paper.pdf)"},
		{40, "cannot open book (paper.pdf)"},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%d columns", tt.cols), func(t *testing.T) {
			s := openLibrary(t, bookOptions{
				first: "Anna", last: "Scribe", title: "Tale", paragraphs: []string{"One."},
				cols: tt.cols, rows: 24,
				records: []common.BookRecord{{FilePath: "paper.pdf", FirstName: "Wilma", LastName: "Writer", Title: "Paper"}},
			})
			if err := os.WriteFile(s.file("paper.pdf"), []byte("%PDF-1.7\n"), 0o644); err != nil {
				t.Fatal(err)
			}

			s.press("Down")
			s.wantSelected("2", "Writer, Wilma", "Writer, Wilma")
			s.press("Enter")
			if !s.display.libraryOpen {
				t.Fatal("the library closed on a book that cannot be opened")
			}
			if got := s.status(); got != tt.want {
				t.Errorf("the line under the table is\n%q, want\n%q", got, tt.want)
			}
		})
	}
}

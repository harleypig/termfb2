package fb2text

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// BenchmarkParseLongParagraph parses a book of one paragraph of n pieces of
// text, each in emphasis: every piece is added to the text of the line on
// its own (lineBuilder.add), which is where the cost of a very long
// paragraph would grow with the square of its length.
func BenchmarkParseLongParagraph(b *testing.B) {
	for _, n := range []int{1_000, 10_000, 100_000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			piece := "<emphasis>word</emphasis> and more "
			book := "<FictionBook><body><section><p>" + strings.Repeat(piece, n) +
				"</p></section></body></FictionBook>"
			file := filepath.Join(b.TempDir(), "long.fb2")
			if err := os.WriteFile(file, []byte(book), 0o644); err != nil {
				b.Fatal(err)
			}
			b.SetBytes(int64(len(book)))
			b.ReportAllocs()
			for b.Loop() {
				if _, _, err := ParseBook(file, true); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

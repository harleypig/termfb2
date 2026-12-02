package fb2text

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden files with the current output")

// The golden files hold everything the package produces for a book: the
// description, the parsed lines, and the formatted text for several widths
// with and without justification. They make any change of the output visible.
// No row of a rendering may be wider than its width, measured in cells.
//
// To accept a change on purpose: go test ./internal/fb2text -update
func TestGolden(t *testing.T) {
	for _, name := range []string{"english", "russian", "inline", "description"} {
		t.Run(name, func(t *testing.T) {
			got := goldenOutput(t, filepath.Join("testdata", name+".fb2"))
			goldenPath := filepath.Join("testdata", name+".golden")

			if *update {
				if err := os.WriteFile(goldenPath, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}

			want, err := os.ReadFile(goldenPath)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("output differs from %s:\n%s", goldenPath, firstDifference(got, string(want)))
			}
		})
	}
}

func goldenOutput(t *testing.T, bookPath string) string {
	t.Helper()
	var out strings.Builder

	info, parsed, err := ParseBook(bookPath, true)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(&out, "== info\n%+v\n", info)

	out.WriteString("== parsed\n")
	out.WriteString(show(parsed))

	for _, width := range []int{30, 33, 80, 20, 25} {
		for _, justify := range []bool{false, true} {
			fmt.Fprintf(&out, "== width %d justify %v\n", width, justify)
			lines, err := FormatBook(parsed, width, justify)
			if err != nil {
				t.Fatal(err)
			}
			for i, line := range lines {
				if w := cellsOf(line, TerminalCells); w > width {
					t.Errorf("%s, width %d, justify %v: row %d %q takes %d cells", bookPath, width, justify, i+1, line, w)
				}
				fmt.Fprintf(&out, "|%s|\n", line)
			}
		}
	}

	return out.String()
}

func firstDifference(got, want string) string {
	gotLines, wantLines := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := 0; i < len(gotLines) || i < len(wantLines); i++ {
		var g, w string
		if i < len(gotLines) {
			g = gotLines[i]
		}
		if i < len(wantLines) {
			w = wantLines[i]
		}
		if g != w {
			return fmt.Sprintf("line %d:\n got  %q\n want %q", i+1, g, w)
		}
	}
	return "no difference found"
}

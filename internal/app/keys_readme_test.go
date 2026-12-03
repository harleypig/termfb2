package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The README's Hotkeys section shows what `termreader -h` prints of the
// keys, and says that both come from one list in the program. The block in
// the README is written by hand, so this test is what keeps that true: it
// goes red when a key's line changes in keys.go and the README is left as
// it was, and the other way round.
//
// What it compares: the first fenced block under "# Hotkeys" in README.md,
// line for line, with KeysText less its first empty line. What it does not
// cover: the README's prose about the keys around the block, and how long a
// help line may be (two other tests hold that).
func TestReadmeHotkeysAreKeysText(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}

	readme, err := readmeHotkeys(string(data))
	if err != nil {
		t.Fatalf("README.md: %v", err)
	}

	program := strings.TrimPrefix(KeysText(), "\n")
	if readme == program {
		return
	}

	t.Errorf("the Hotkeys block of README.md is not what KeysText prints.\n"+
		"Change README.md to match internal/app/keys.go, unless the change "+
		"to the keys is the mistake.\n"+
		"Lines marked - are only in README.md, + only in KeysText:\n%s",
		lineDiff(readme, program))
}

// readmeHotkeys returns the text of the first fenced block after the
// "# Hotkeys" heading of a README, each line ending in "\n". Line ends are
// made "\n" first: git may check README.md out with "\r\n" on Windows.
func readmeHotkeys(readme string) (string, error) {
	lines := strings.Split(strings.ReplaceAll(readme, "\r\n", "\n"), "\n")

	i := 0
	for i < len(lines) && lines[i] != "# Hotkeys" {
		i++
	}
	if i == len(lines) {
		return "", errors.New("no line \"# Hotkeys\"")
	}

	for i < len(lines) && lines[i] != "```" {
		i++
	}
	if i == len(lines) {
		return "", errors.New("no fenced block under \"# Hotkeys\"")
	}

	var block strings.Builder
	for i++; i < len(lines); i++ {
		if lines[i] == "```" {
			return block.String(), nil
		}
		block.WriteString(lines[i] + "\n")
	}

	return "", errors.New("the fenced block under \"# Hotkeys\" is not closed")
}

// lineDiff shows how the lines of b differ from those of a: a line only in
// a is marked "-", a line only in b "+", and a line in both " ". It keeps
// the longest run of lines the two have in common, in order, so one changed
// line shows as one "-" and one "+" rather than as everything after it.
// The lines in both are shown only near a change. The help is under a
// hundred lines, so the table of n*m lengths costs nothing.
func lineDiff(a, b string) string {
	x := strings.Split(strings.TrimSuffix(a, "\n"), "\n")
	y := strings.Split(strings.TrimSuffix(b, "\n"), "\n")

	// common[i][j] is how many lines x[i:] and y[j:] have in common
	common := make([][]int, len(x)+1)
	for i := range common {
		common[i] = make([]int, len(y)+1)
	}
	for i := len(x) - 1; i >= 0; i-- {
		for j := len(y) - 1; j >= 0; j-- {
			if x[i] == y[j] {
				common[i][j] = common[i+1][j+1] + 1
			} else {
				common[i][j] = max(common[i+1][j], common[i][j+1])
			}
		}
	}

	var marked []string
	i, j := 0, 0
	for i < len(x) || j < len(y) {
		switch {
		case i < len(x) && j < len(y) && x[i] == y[j]:
			marked = append(marked, "  "+x[i])
			i++
			j++

		case i < len(x) && (j == len(y) || common[i+1][j] >= common[i][j+1]):
			marked = append(marked, "- "+x[i])
			i++

		default:
			marked = append(marked, "+ "+y[j])
			j++
		}
	}

	// Only the changed lines and three lines around each are shown; "..."
	// stands for the lines left out.
	const around = 3
	var out strings.Builder
	shown := -1
	for k, line := range marked {
		if line[0] == ' ' {
			continue
		}
		from := max(k-around, shown+1)
		if from > shown+1 {
			out.WriteString("...\n")
		}
		for _, l := range marked[from : k+1] {
			out.WriteString(l + "\n")
		}
		shown = k
		for shown+1 < len(marked) && shown < k+around && marked[shown+1][0] == ' ' {
			shown++
			out.WriteString(marked[shown] + "\n")
		}
	}
	if shown < len(marked)-1 {
		out.WriteString("...\n")
	}

	return out.String()
}

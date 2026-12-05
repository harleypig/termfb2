package epub

import (
	"strings"
	"testing"
)

// One selector passed over is told in the singular, more in the plural;
// -styles and the reader's notice both say it so. Falsifier: "1 selectors
// of kinds not read yet".
func TestPassedSelectorsCount(t *testing.T) {
	for n, want := range map[int]string{
		1: "1 selector of a kind not read yet (",
		2: "2 selectors of kinds not read yet (",
	} {
		if got := passedSelectors(n); !strings.HasPrefix(got, want) {
			t.Errorf("%d: %q, want it to begin %q", n, got, want)
		}
	}
}

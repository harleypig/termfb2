package fb2text

import (
	"errors"
	"os"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// largeBooksEnv names the variable that runs the tests that read a book as
// large as the limit. Reading one takes some 3.5 s, and 40 s under -race,
// so they run in the weekly cross-platform run and by hand, not in every
// test run.
const largeBooksEnv = "TERMREADER_TEST_LARGE_BOOKS"

// The largest book that is read is 256 MiB (#119), as the README says. The
// tests of the limit set a smaller one, so this is what holds its value.
// Goes red if the limit changes.
func TestMaxBookSize(t *testing.T) {
	if maxBookSize != 256<<20 {
		t.Errorf("maxBookSize = %d, want 256 MiB", maxBookSize)
	}
}

// A book of exactly 256 MiB unpacked is read from end to end, whole, and
// one a byte larger is damaged where the limit is (#160), read with the
// limit as it is. Goes red if the limit is lowered, or raised, or if the
// last byte of a book that fits is lost. Runs with largeBooksEnv set:
//
//	TERMREADER_TEST_LARGE_BOOKS=1 go test -run TestBookAtTheSizeLimit ./internal/fb2text
func TestBookAtTheSizeLimit(t *testing.T) {
	if os.Getenv(largeBooksEnv) == "" {
		t.Skipf("reads two books of 256 MiB: set %s=1 to run it", largeBooksEnv)
	}

	t.Run("exactly the limit", func(t *testing.T) {
		built := testsupport.FB2OfSize(t, 256<<20)
		info, lines, err := ParseBook(testsupport.TempFile(t, built.Name, built.Data), true)
		if err != nil {
			t.Fatalf("error = %v, want none", err)
		}
		if info.Title != built.Info.Title {
			t.Errorf("title %q, want %q", info.Title, built.Info.Title)
		}
		if len(lines) != len(built.Lines) {
			t.Errorf("%d lines, want %d", len(lines), len(built.Lines))
		}
	})

	t.Run("one byte more", func(t *testing.T) {
		built := testsupport.FB2OfSize(t, 256<<20+1)
		_, lines, err := ParseBook(testsupport.TempFile(t, built.Name, built.Data), true)
		var damaged *DamagedError
		if !errors.As(err, &damaged) || !errors.Is(err, ErrTooLarge) {
			t.Fatalf("error = %v, want a DamagedError for a book that is too large", err)
		}
		if len(lines) != len(built.Lines) {
			t.Errorf("%d lines, want the %d before the limit", len(lines), len(built.Lines))
		}
	})
}

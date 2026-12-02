// The fuzz tests of the position and path maths (#54). Their seeds run as
// ordinary tests with every go test. To fuzz one of them for real, name it
// and give it a time:
//
//	go test -run '^$' -fuzz '^FuzzScalePosition$' -fuzztime 60s -fuzzminimizetime 0 ./internal/app
//
// and the same with FuzzBookPath. An input that fails is written to
// testdata/fuzz/<name of the test>/ and is then run with the seeds by every
// go test, until it is removed. The scheduled workflow fuzz.yml runs each of
// them once a week.

package app

import (
	"math"
	"path/filepath"
	"testing"

	cf "github.com/harleypig/termreader/internal/config"
)

// For any integers, the position ScalePosition gives is a line of the book:
// from 0 to lines-1, and 0 for a book without lines. A position before the
// start stays at the start, and one at or past the end of a known length
// goes to the last line.
func FuzzScalePosition(f *testing.F) {
	// From TestScalePosition. As int64, so that the file builds where an int
	// has 32 bits; a seed that does not fit an int there is left out.
	for _, seed := range [][3]int64{
		{50, 200, 200}, {0, 200, 200}, {199, 200, 200}, {30, 300, 600},
		{50, 100, 200}, {300, 400, 200}, {100, 201, 101}, {0, 100, 250},
		{99, 100, 250}, {249, 250, 100}, {98, 100, 250}, {248, 250, 100},
		{1, 1000, 10}, {100, 100, 250}, {1 << 40, 100, 250}, {-1, 100, 250},
		{-1 << 40, 100, 250}, {7, 0, 250}, {250, 0, 250}, {-7, 0, 250},
		{7, -100, 250}, {0, 1, 250}, {1, 1, 250}, {1, 2, 250}, {50, 100, 1},
		{99, 100, 1}, {50, 100, 2}, {99, 100, 2}, {50, 100, 0}, {50, 100, -5},
		{0, 0, 0}, {1 << 30, 1 << 31, 1 << 31},
	} {
		position, total, lines := int(seed[0]), int(seed[1]), int(seed[2])
		if int64(position) == seed[0] && int64(total) == seed[1] && int64(lines) == seed[2] {
			f.Add(position, total, lines)
		}
	}

	f.Fuzz(func(t *testing.T, position, total, lines int) {
		checkScaledPosition(t, position, total, lines)
	})
}

func checkScaledPosition(t *testing.T, position, total, lines int) {
	t.Helper()
	got := ScalePosition(position, total, lines)

	if lines <= 0 {
		if got != 0 {
			t.Fatalf("ScalePosition(%d, %d, %d) = %d, want 0 for a book without lines", position, total, lines, got)
		}
		return
	}
	if got < 0 || got > lines-1 {
		t.Fatalf("ScalePosition(%d, %d, %d) = %d, outside 0..%d", position, total, lines, got, lines-1)
	}
	if position <= 0 && got != 0 {
		t.Fatalf("ScalePosition(%d, %d, %d) = %d, want 0", position, total, lines, got)
	}
	if total > 0 && position > 0 && position >= total-1 && got != lines-1 {
		t.Fatalf("ScalePosition(%d, %d, %d) = %d, want the last line %d", position, total, lines, got, lines-1)
	}
}

// Inputs found by reading ScalePosition rather than by a run of the fuzzer.
// The product position*(lines-1) did not fit an int: a book of more than
// 2^61 lines is far beyond any real one, but "any integers" is what #54
// asks. The numbers follow the size of an int, so that the case is the same
// where an int has 32 bits.
func TestScalePositionFuzzFindings(t *testing.T) {
	tests := []struct {
		name                   string
		position, total, lines int
		want                   int
	}{
		// 3 * 2^62 / 4 where an int has 64 bits: lines is 2^62 + 1, the
		// result 3 << 60
		{"product past int", 3, 5, math.MaxInt>>1 + 2, 3 * (math.MaxInt>>3 + 1)},
		// with total == lines the position does not change
		{"the largest numbers", math.MaxInt - 2, math.MaxInt, math.MaxInt, math.MaxInt - 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkScaledPosition(t, tt.position, tt.total, tt.lines)
			if got := ScalePosition(tt.position, tt.total, tt.lines); got != tt.want {
				t.Errorf("ScalePosition(%d, %d, %d) = %d, want %d", tt.position, tt.total, tt.lines, got, tt.want)
			}
		})
	}
}

// For any name, in normal and in portable mode, BookOpenPath and
// BookStoredPath give the same when applied to their own result, the stored
// name opens the same file as the name it was made from, and SameBook finds
// the two names the same book.
//
// The directory of the executable is fuzzed as well: an empty one stands for
// an executable whose directory is not known, and a relative one is taken
// from the current directory, which no test here changes.
func FuzzBookPath(f *testing.F) {
	binPath := filepath.Join(f.TempDir(), "bin")
	// From TestBookOpenPath, TestBookStoredPath and TestBookSpellings.
	for _, seed := range []string{
		"",
		filepath.Join(binPath, "books", "a.fb2"),
		rawPath(binPath, ".", "x", "..", "books", "a.fb2"),
		rawPath(binPath, "..", filepath.Base(binPath), "books", "a.fb2"),
		filepath.Join(binPath, "a.fb2"),
		"books/a.fb2",
		rawPath(".", "books", "a.fb2"),
		rawPath("..", "a.fb2"),
		rawPath(binPath, "..", "a.fb2"),
		filepath.Join(binPath+"-old", "a.fb2"),
		filepath.Join(binPath, "..books", "a.fb2"),
		binPath,
		rawPath("books", "x", "..", "a.fb2"),
	} {
		f.Add(seed, binPath, false)
		f.Add(seed, binPath, true)
	}
	f.Add("a.fb2", "", true)
	f.Add("a.fb2", "relative/bin", true)
	f.Add(filepath.Join(binPath, "a.fb2"), binPath+string(filepath.Separator)+"..", true)

	f.Fuzz(func(t *testing.T, name, binPath string, portable bool) {
		conf := &cf.Config{BinPath: binPath, Portable: portable}

		open := BookOpenPath(conf, name)
		if again := BookOpenPath(conf, open); again != open {
			t.Fatalf("BookOpenPath(%q) = %q, and that gives %q", name, open, again)
		}

		stored := BookStoredPath(conf, name)
		if again := BookStoredPath(conf, stored); again != stored {
			t.Fatalf("BookStoredPath(%q) = %q, and that gives %q", name, stored, again)
		}
		if got := BookOpenPath(conf, stored); got != open {
			t.Fatalf("stored name %q of %q opens %q, want %q", stored, name, got, open)
		}
		if !SameBook(conf, name, stored) {
			t.Fatalf("SameBook(%q, %q) = false for the stored name", name, stored)
		}
	})
}

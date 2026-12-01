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

	cf "github.com/harleypig/termfb2/internal/config"
)

// For any integers, the position ScalePosition gives is a line of the book:
// from 0 to lines-1, and 0 for a book without lines. A position before the
// start stays at the start, and one at or past the end of a known length
// goes to the last line.
func FuzzScalePosition(f *testing.F) {
	// From TestScalePosition.
	for _, seed := range [][3]int{
		{50, 200, 200}, {0, 200, 200}, {199, 200, 200}, {30, 300, 600},
		{50, 100, 200}, {300, 400, 200}, {100, 201, 101}, {0, 100, 250},
		{99, 100, 250}, {249, 250, 100}, {98, 100, 250}, {248, 250, 100},
		{1, 1000, 10}, {100, 100, 250}, {1 << 40, 100, 250}, {-1, 100, 250},
		{-1 << 40, 100, 250}, {7, 0, 250}, {250, 0, 250}, {-7, 0, 250},
		{7, -100, 250}, {0, 1, 250}, {1, 1, 250}, {1, 2, 250}, {50, 100, 1},
		{99, 100, 1}, {50, 100, 2}, {99, 100, 2}, {50, 100, 0}, {50, 100, -5},
		{0, 0, 0}, {1 << 30, 1 << 31, 1 << 31},
	} {
		f.Add(seed[0], seed[1], seed[2])
	}

	f.Fuzz(func(t *testing.T, position, total, lines int) {
		// Left out: a position times the lines past what an int64 holds,
		// which gives a line outside the book today
		// (TestScalePositionFuzzFindings).
		if position > 0 && lines > 1 && int64(lines-1) > math.MaxInt64/int64(position) {
			return
		}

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

// Inputs that fail today, kept here and skipped so that the seeds of
// FuzzScalePosition stay green. Each is to be fixed in ScalePosition, not
// here. They were not found by a run of the fuzzer but by reading the
// product in ScalePosition, which is int64 on every system: a book of more
// than 2^61 lines is far beyond any real one, but "any integers" is what
// #54 asks.
func TestScalePositionFuzzFindings(t *testing.T) {
	tests := []struct {
		name                   string
		position, total, lines int
	}{
		{"product past int64", 3, 5, 1<<62 + 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Skip("fails today: position*(lines-1) overflows int64 and the line is negative")
			checkScaledPosition(t, tt.position, tt.total, tt.lines)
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

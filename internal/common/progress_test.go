package common

import (
	"math"
	"testing"
)

func TestPercentRead(t *testing.T) {
	tests := []struct {
		line, total, want int
	}{
		// the line is counted from 0: the first line of 100 is 1%
		{0, 100, 1},
		{49, 100, 50},
		{98, 100, 99},
		{99, 100, 100},
		// rounded down
		{0, 200, 0},
		{1, 200, 1},
		{198, 200, 99},
		{199, 200, 100},
		// the numbers of issue #70: line 32 of 63 and the last line
		{31, 63, 50},
		{61, 63, 98},
		{62, 63, 100},
		// a book of one line is read
		{0, 1, 100},
		// no book
		{0, 0, 0},
		{5, 0, 0},
		{5, -1, 0},
		// a line outside the book
		{-1, 100, 1},
		{100, 100, 100},
		{1000, 100, 100},
	}
	for _, tt := range tests {
		if got := PercentRead(tt.line, tt.total); got != tt.want {
			t.Errorf("PercentRead(%d, %d) = %d, want %d", tt.line, tt.total, got, tt.want)
		}
	}
}

// Whatever the book, the percent stays between 0 and 100, never goes down
// when reading on, and is 100 at the last line and only there.
func TestPercentReadProperties(t *testing.T) {
	for total := 1; total <= 300; total++ {
		previous := 0
		for line := 0; line < total; line++ {
			got := PercentRead(line, total)
			if got < previous || got > 100 {
				t.Fatalf("PercentRead(%d, %d) = %d after %d", line, total, got, previous)
			}
			if (got == 100) != (line == total-1) {
				t.Fatalf("PercentRead(%d, %d) = %d: 100 must be the last line and only it", line, total, got)
			}
			if LastLine(line, total) != (line == total-1) {
				t.Fatalf("LastLine(%d, %d) = %v", line, total, LastLine(line, total))
			}
			previous = got
		}
	}
}

// A very long book must not overflow where int is 32 bits wide.
func TestPercentReadLongBook(t *testing.T) {
	total := math.MaxInt32
	if got := PercentRead(total/2, total); got != 50 {
		t.Errorf("PercentRead(half of %d) = %d, want 50", total, got)
	}
	if got := PercentRead(total-2, total); got != 99 {
		t.Errorf("PercentRead(the line before the last of %d) = %d, want 99", total, got)
	}
}

func TestLastLine(t *testing.T) {
	tests := []struct {
		line, total int
		want        bool
	}{
		{0, 1, true},
		{0, 2, false},
		{1, 2, true},
		{98, 100, false},
		{99, 100, true},
		{100, 100, true}, // beyond the end is the end
		{0, 0, false},    // no book, no last line
		{5, 0, false},
		{0, -1, false},
		{-1, 1, false},
	}
	for _, tt := range tests {
		if got := LastLine(tt.line, tt.total); got != tt.want {
			t.Errorf("LastLine(%d, %d) = %v, want %v", tt.line, tt.total, got, tt.want)
		}
	}
}

func TestLastLineShown(t *testing.T) {
	tests := []struct {
		line, total, rows int
		want              bool
	}{
		{0, 10, 10, true},  // the whole book on the screen
		{0, 10, 9, false},  // the last line one row below it
		{1, 10, 9, true},   // the last line in the last row
		{5, 10, 3, false},  // the middle of the book
		{9, 10, 0, true},   // no rows: the last line at the top, as LastLine
		{8, 10, 0, false},  // no rows: not the last line
		{9, 10, 5, true},   // the last line at the top
		{0, 0, 10, false},  // no book, no last line
		{0, -1, 10, false}, // no book
		{0, 10, -3, false}, // fewer than no rows: as none
		{20, 10, 30, true}, // beyond the end is the end
		{0, 1, 1, true},    // a book of one line
		{0, 1000, 999, false},
	}
	for _, tt := range tests {
		if got := LastLineShown(tt.line, tt.total, tt.rows); got != tt.want {
			t.Errorf("LastLineShown(%d, %d, %d) = %v, want %v", tt.line, tt.total, tt.rows, got, tt.want)
		}
	}
}

package testsupport

import (
	"testing"
	"time"
)

// LinearBound is the most Growth may return for work that costs what its
// input is long: four times the input is about four times the time, and
// work that costs the square of its input takes about sixteen times. The
// room between them is for a runner whose timing is noisy.
const LinearBound = 9

// Growth tells how the cost of some work grows with its input, whatever the
// speed of the machine: build makes an input of size n and returns the work
// on it, which alone is timed. It is timed at n and at 4n, the better of
// two runs each, and Growth returns how many times longer the work on 4n
// took. A time limit on one run cannot tell slow work from a slow runner
// (the race detector made linear work 40 times slower); the ratio of two
// runs on one machine can (#195).
func Growth(tb testing.TB, n int, build func(n int) func()) float64 {
	tb.Helper()
	best := func(size int) time.Duration {
		var fastest time.Duration
		for i := range 2 {
			work := build(size)
			start := time.Now()
			work()
			if took := time.Since(start); i == 0 || took < fastest {
				fastest = took
			}
		}
		// a run too short to measure would make any ratio
		return max(fastest, time.Millisecond)
	}
	small := best(n)
	large := best(4 * n)
	tb.Logf("size %d: %v, size %d: %v", n, small, 4*n, large)
	return float64(large) / float64(small)
}

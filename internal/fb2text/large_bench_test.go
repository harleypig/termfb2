package fb2text

import (
	"runtime"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// BenchmarkParseLargeBook parses testsupport.LargeBook and reports, beside
// the time and what is allocated, the heap the lines keep: "kept-B".
func BenchmarkParseLargeBook(b *testing.B) {
	file := testsupport.TempFile(b, "large.fb2", testsupport.FB2(b, testsupport.LargeBook(b)))
	b.ReportAllocs()
	var kept uint64
	for b.Loop() {
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		_, lines, err := ParseBook(file, true)
		if err != nil {
			b.Fatal(err)
		}
		runtime.GC()
		runtime.ReadMemStats(&after)
		kept = after.HeapAlloc - before.HeapAlloc
		runtime.KeepAlive(lines)
	}
	b.ReportMetric(float64(kept), "kept-B")
}

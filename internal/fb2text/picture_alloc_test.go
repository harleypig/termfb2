package fb2text

import (
	"runtime"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// Pictures allocate what the book is long (#160), a steadier measure than
// the time of TestPicturesCostTheirLength, which a noisy machine moves: the
// bytes allocated by reading the books of pictureBooks at n and at 4n
// pictures. Four times the pictures may allocate at most six times as much.
//
// Goes red if a line that is not added carries its waiting pictures by
// copying them (reset), which allocates the square of them, and if the
// line is counted again for each picture (textOffset). That second break
// allocates only because utf8.RuneCount copies a text past its first
// character that is not ASCII, as the 漢 of the paragraph is (Go 1.26):
// the time of TestPicturesCostTheirLength still guards it if that changes.
func TestPicturesAllocateTheirLength(t *testing.T) {
	const head = `<?xml version="1.0" encoding="UTF-8"?>
<FictionBook xmlns:l="http://www.w3.org/1999/xlink"><description><title-info>` +
		`<book-title>Inline</book-title></title-info></description><body>`

	for name, book := range pictureBooks {
		t.Run(name, func(t *testing.T) {
			allocated := func(n int) uint64 {
				path := testsupport.TempFile(t, "book.fb2", []byte(head+book(n)+`</body></FictionBook>`))
				var before, after runtime.MemStats
				runtime.GC()
				runtime.ReadMemStats(&before)
				_, lines, err := ParseBook(path, true)
				runtime.ReadMemStats(&after)
				if err != nil {
					t.Fatal(err)
				}
				count := 0
				for _, l := range lines {
					count += len(l.Pictures)
				}
				if count != n {
					t.Fatalf("%d pictures, want %d", count, n)
				}
				return after.TotalAlloc - before.TotalAlloc
			}
			const n = 2000
			small, large := allocated(n), allocated(4*n)
			t.Logf("%d pictures: %d bytes, %d pictures: %d bytes", n, small, 4*n, large)
			if growth := float64(large) / float64(small); growth > 6 {
				t.Errorf("four times the pictures allocated %.1f times as much, want at most 6", growth)
			}
		})
	}
}

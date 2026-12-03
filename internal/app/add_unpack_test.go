package app

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// A zip archive below a directory named to -add that holds a .fb2 file
// packed in a way the reader does not know names a book all the same, so it
// is counted and told with the books that could not be read, as it is when
// the archive is named (issue #160). An archive whose only file packed that
// way is no .fb2 is still no book, and passed over.
//
// Goes red if fb2text.IsFB2 says no to an archive whose .fb2 file cannot be
// unpacked: the archive is then passed over in silence.
func TestAddBooksArchiveThatCannotBeUnpacked(t *testing.T) {
	const reason = "zip: unsupported compression algorithm"
	book := string(readSampleBook(t))

	tests := []struct {
		name    string
		content []byte
		want    AddedBooks
		told    bool
	}{
		{"book.fb2 packed in an unknown way",
			testsupport.UnknownMethodZip(t, "book.fb2", book), AddedBooks{Unreadable: 1}, true},
		{"readme.txt packed in an unknown way",
			testsupport.UnknownMethodZip(t, "readme.txt", "Nothing.\n"), AddedBooks{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, home := systemDirs(t)
			conf := addConf(t, filepath.Join(home, "conf"))
			path := testsupport.WriteFile(t, filepath.Join(home, "books", "book.zip"), tt.content)

			counts, told, err := addAll(t, conf, filepath.Dir(path))
			if err != nil {
				t.Fatalf("AddBooks: %v", err)
			}
			var wantTold []string
			if tt.told {
				wantTold = []string{"cannot add " + path + ": " + reason}
			}
			if counts != tt.want || !reflect.DeepEqual(told, wantTold) {
				t.Errorf("-add of its directory: counts %+v, told %q; want %+v, %q", counts, told, tt.want, wantTold)
			}
		})
	}

	// Named, the archive with the book is told as it was before.
	_, home := systemDirs(t)
	path := testsupport.WriteFile(t, filepath.Join(home, "book.zip"), tests[0].content)
	_, err := ReadBook(path)
	if want := "cannot open book " + path + ": " + reason; err == nil || err.Error() != want {
		t.Errorf("opened by name: %v, want %q", err, want)
	}
}

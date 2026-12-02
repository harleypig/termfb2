package app

import (
	"path/filepath"
	"testing"
)

// More cases of adding books to the library without opening them (issue
// #162), from the testing evaluation of the change.
//
// — agent-authored

// One run that reaches a book more than once, by naming it twice, by naming
// a directory twice, or by naming a book and the directory that holds it,
// makes one record of it: the later ones find the record the first one
// made and count the book as in the library already.
//
// Goes red if a book reached twice in one run is added twice (two records
// for one path, which the next start never merges), or if the later
// reaches are counted as added or as unreadable rather than as present.
// It does not cover two spellings that resolve to one file through a
// symbolic link; see TestAddBooksLinks.
//
// — agent-authored
func TestAddBooksTwiceInOneRun(t *testing.T) {
	_, home := systemDirs(t)
	conf := addConf(t, filepath.Join(home, "conf"))
	books := filepath.Join(home, "books")
	book := filepath.Join(books, "a.fb2")
	copySampleBook(t, book)

	counts, told, err := addAll(t, conf, book, books, books, book)
	if err != nil {
		t.Fatalf("AddBooks: %v", err)
	}
	if counts != (AddedBooks{Added: 1, Present: 3}) || len(told) != 0 {
		t.Errorf("counts %+v, told %q; want 1 added, 3 present and nothing told", counts, told)
	}
	if records := libraryOf(t, conf); len(records) != 1 || records[0].FilePath != book {
		t.Errorf("records %+v, want the one of %s", records, book)
	}
}

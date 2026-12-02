package db

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/common"
)

// A book saved with its last line on the screen of the reader is at its end
// (issue #112), though the line saved is the line at the top: it is
// completed, it is at 100% in the "Done" column and in its order, and it
// keeps that when the library is read again.

func TestSavedAtTheEnd(t *testing.T) {
	tests := []struct {
		name string
		// before is the line the book is saved at first, -1 for a new book
		before int
	}{
		{"a new book", -1},
		{"a book read before", 10},
		{"a book saved at the same line before", 85},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			d := openDb(t, dir)
			if tt.before >= 0 {
				addBook(d, pathFoundation, "Isaac", "Asimov", "Foundation", "sf", "", tt.before, 100)
			}
			if err := d.SaveBookPlace(pathFoundation, 85, 100, common.Place{}, true, true, &common.BookRecord{Title: "Foundation"}); err != nil {
				t.Fatalf("SaveBookPlace: %v", err)
			}

			for _, lib := range []*FileDb{d, openDb(t, dir)} {
				b, _ := lib.BookByFilePath(pathFoundation)
				if b.LineLast != 85 || b.LineTotal != 100 || !b.AtEnd || b.Completed == "" {
					t.Errorf("record = %+v, want line 85 of 100, at the end and completed", b)
				}
				if got := percentRead(&b); got != 100 {
					t.Errorf("percentRead = %d, want 100", got)
				}
			}
		})
	}
}

// Read on from the end, the book is no longer at it, and its percent is its
// line's again; the completion time stays.
func TestReadAgainAfterTheEnd(t *testing.T) {
	dir := t.TempDir()
	d := openDb(t, dir)
	if err := d.SaveBookPlace(pathFoundation, 85, 100, common.Place{}, true, true, &common.BookRecord{Title: "Foundation"}); err != nil {
		t.Fatal(err)
	}
	completed := d.books[0].Completed

	if err := d.SaveBookPlace(pathFoundation, 85, 100, common.Place{}, false, false, nil); err != nil {
		t.Fatal(err)
	}
	for _, lib := range []*FileDb{d, openDb(t, dir)} {
		b, _ := lib.BookByFilePath(pathFoundation)
		if b.AtEnd || b.Completed != completed || percentRead(&b) != common.PercentRead(85, 100) {
			t.Errorf("record = %+v, want it not at the end, completed at %s", b, completed)
		}
	}
}

// A book that is not at its end has no AtEnd in its record file, so that
// the file has the fields records had before; and saving it at the end of
// it again writes nothing.
func TestAtEndIsWrittenOnlyWhenSet(t *testing.T) {
	dir := t.TempDir()
	d := openDb(t, dir)
	addBook(d, pathFoundation, "Isaac", "Asimov", "Foundation", "sf", "", 10, 100)
	recordPath := filepath.Join(booksDir(dir), d.books[0].Id+".json")
	if data, err := os.ReadFile(recordPath); err != nil || strings.Contains(string(data), "AtEnd") {
		t.Errorf("the record of a book not at its end names AtEnd (error %v):\n%s", err, data)
	}

	if err := d.SaveBookPlace(pathFoundation, 85, 100, common.Place{}, true, true, nil); err != nil {
		t.Fatal(err)
	}
	onDisk, err := os.ReadFile(recordPath)
	if err != nil || !strings.Contains(string(onDisk), `"AtEnd": true`) {
		t.Fatalf("the record at the end does not say so (error %v):\n%s", err, onDisk)
	}
	if err := d.SaveBookPlace(pathFoundation, 85, 100, common.Place{}, true, true, nil); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(recordPath); string(data) != string(onDisk) {
		t.Errorf("the record was written again with nothing changed:\n%s", data)
	}
}

// Sorted by "Done", a book at its end is with the books at their last line,
// after one that is near it.
func TestSortByDoneAtTheEnd(t *testing.T) {
	d := openDb(t, t.TempDir())
	addBook(d, pathDandelion, "Ray", "Bradbury", "Dandelion Wine", "prose", "", 98, 100)
	addBook(d, pathChildhood, "Arthur", "Clarke", "Childhood's End", "sf", "", 0, 100)
	if err := d.SaveBookPlace(pathFoundation, 50, 100, common.Place{}, true, true, &common.BookRecord{Title: "Foundation"}); err != nil {
		t.Fatal(err)
	}
	d.SetSortMode(common.FIELD_PERCENT, true)
	checkTitles(t, "by percent", d.FilteredBooks(), "Childhood's End", "Dandelion Wine", "Foundation")
}

// Of the records of one book that are merged, one at its end is read the
// furthest.
func TestFurtherReadAtTheEnd(t *testing.T) {
	atEnd := &common.BookRecord{LineLast: 50, LineTotal: 100, AtEnd: true}
	near := &common.BookRecord{LineLast: 98, LineTotal: 100}
	if !furtherRead(atEnd, near) {
		t.Error("a record at its end is not read further than one near it")
	}
	if furtherRead(near, atEnd) {
		t.Error("a record near its end is read further than one at it")
	}
}

// A record at its last line, as earlier versions saved it, is at its end
// already: saving it there at the end writes nothing new.
func TestLastLineAtTheEndWritesNothing(t *testing.T) {
	dir := t.TempDir()
	writeRecord(t, dir, common.BookRecord{
		Id: "00000000-0000-4000-8000-000000000001", FilePath: pathFoundation, Title: "Foundation",
		Added: "2020-01-02T03:04:05Z", Completed: "2020-06-06T10:00:00Z", LineLast: 99, LineTotal: 100,
	})
	recordPath := filepath.Join(booksDir(dir), "00000000-0000-4000-8000-000000000001.json")
	onDisk, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatal(err)
	}

	d := openDb(t, dir)
	if err := d.SaveBookPlace(pathFoundation, 99, 100, common.Place{}, true, true, nil); err != nil {
		t.Fatalf("SaveBookPlace: %v", err)
	}
	if data, _ := os.ReadFile(recordPath); string(data) != string(onDisk) {
		t.Errorf("the record at its last line was written again:\n%s", data)
	}
}

// A book whose last line is on the screen but that is not completed yet, as
// a book that fits the reader before a key, is read to its end: its record
// says so and is at 100%, without a completion time. The time is set when it
// is saved completed.
func TestShownToTheEndBeforeItIsCompleted(t *testing.T) {
	dir := t.TempDir()
	d := openDb(t, dir)
	if err := d.SaveBookPlace(pathFoundation, 0, 3, common.Place{}, true, false, &common.BookRecord{Title: "Foundation"}); err != nil {
		t.Fatalf("SaveBookPlace: %v", err)
	}
	for _, lib := range []*FileDb{d, openDb(t, dir)} {
		b, _ := lib.BookByFilePath(pathFoundation)
		if b.LineLast != 0 || b.LineTotal != 3 || !b.AtEnd || b.Completed != "" {
			t.Errorf("record = %+v, want line 0 of 3, at the end and not completed", b)
		}
		if got := percentRead(&b); got != 100 {
			t.Errorf("percentRead = %d, want 100", got)
		}
	}

	if err := d.SaveBookPlace(pathFoundation, 0, 3, common.Place{}, true, true, nil); err != nil {
		t.Fatalf("SaveBookPlace: %v", err)
	}
	for _, lib := range []*FileDb{d, openDb(t, dir)} {
		if b, _ := lib.BookByFilePath(pathFoundation); !b.AtEnd || b.Completed == "" {
			t.Errorf("record = %+v, want it at the end and completed", b)
		}
	}
}

// A record at its last line, as earlier versions saved it, is not written
// again when it is saved there with its last line shown, completed or not.
func TestLastLineShownWritesNothing(t *testing.T) {
	tests := []struct {
		name      string
		completed bool
	}{
		{"not completed", false},
		{"completed", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeRecord(t, dir, common.BookRecord{
				Id: "00000000-0000-4000-8000-000000000001", FilePath: pathFoundation, Title: "Foundation",
				Added: "2020-01-02T03:04:05Z", Completed: "2020-06-06T10:00:00Z", LineLast: 99, LineTotal: 100,
			})
			recordPath := filepath.Join(booksDir(dir), "00000000-0000-4000-8000-000000000001.json")
			onDisk, err := os.ReadFile(recordPath)
			if err != nil {
				t.Fatal(err)
			}

			d := openDb(t, dir)
			if err := d.SaveBookPlace(pathFoundation, 99, 100, common.Place{}, true, tt.completed, nil); err != nil {
				t.Fatalf("SaveBookPlace: %v", err)
			}
			if data, _ := os.ReadFile(recordPath); string(data) != string(onDisk) {
				t.Errorf("the record at its last line was written again:\n%s", data)
			}
		})
	}
}

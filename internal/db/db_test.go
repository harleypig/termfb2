package db

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/harleypig/termreader/internal/common"
)

func TestEmptyDatabase(t *testing.T) {
	d := openDb(t, t.TempDir())

	if n := len(d.FilteredBooks()); n != 0 {
		t.Errorf("FilteredBooks has %d entries, want 0", n)
	}
	if _, found := d.BookByFilePath(pathFoundation); found {
		t.Error("BookByFilePath found a book in an empty database")
	}

	// None of these may panic on an empty database.
	d.SetFilter("abc")
	d.SetSortMode(common.FIELD_TITLE, false)
	d.DeleteBookByIndex(0)
	d.DeleteBookByIndex(-1)
	d.ReadDatabase()

	if got := d.Filter(); got != "abc" {
		t.Errorf("Filter() = %q, want %q", got, "abc")
	}
}

func TestAddBookPersists(t *testing.T) {
	dir := t.TempDir()
	before := time.Now().Add(-time.Minute)

	d := openDb(t, dir)
	addBook(d, pathFoundation, "Isaac", "Asimov", "Foundation", "sf", "Foundation", 7, 300)
	addBook(d, pathDandelion, "Ray", "Bradbury", "Dandelion Wine", "prose", "Green Town", 0, 100)

	d = openDb(t, dir)
	if n := len(d.FilteredBooks()); n != 2 {
		t.Fatalf("reopened database has %d books, want 2", n)
	}

	b, found := d.BookByFilePath(pathFoundation)
	if !found {
		t.Fatal("book not found by file path after reopening")
	}
	if b.FirstName != "Isaac" || b.LastName != "Asimov" || b.Title != "Foundation" ||
		b.Genre != "sf" || b.Sequence != "Foundation" || b.Language != "en" {
		t.Errorf("metadata not preserved: %+v", b)
	}
	if b.FilePath != pathFoundation || b.LineLast != 7 || b.LineTotal != 300 {
		t.Errorf("got path %q position %d/%d, want %q 7/300", b.FilePath, b.LineLast, b.LineTotal, pathFoundation)
	}
	if b.Completed != "" {
		t.Errorf("Completed = %q, want empty for an unfinished book", b.Completed)
	}

	added, err := time.Parse(time.RFC3339, b.Added)
	if err != nil {
		t.Fatalf("Added = %q is not RFC 3339: %v", b.Added, err)
	}
	if added.Before(before) || added.After(time.Now().Add(time.Minute)) {
		t.Errorf("Added = %v is not close to now", added)
	}

	other, _ := d.BookByFilePath(pathDandelion)
	if b.Id == "" || other.Id == "" || b.Id == other.Id {
		t.Errorf("book IDs must be non-empty and unique, got %q and %q", b.Id, other.Id)
	}
}

func TestUpdateProgressPersists(t *testing.T) {
	dir := t.TempDir()
	d := openDb(t, dir)
	addBook(d, pathFoundation, "Isaac", "Asimov", "Foundation", "sf", "", 0, 100)

	d = openDb(t, dir)
	original, _ := d.BookByFilePath(pathFoundation)
	// Metadata passed on update is ignored; only the position changes.
	d.SaveBookPlace(pathFoundation, 42, 120, common.Place{}, false, false, &common.BookRecord{Title: "Other"})

	d = openDb(t, dir)
	b, found := d.BookByFilePath(pathFoundation)
	if !found {
		t.Fatal("book disappeared after update")
	}
	if n := len(d.FilteredBooks()); n != 1 {
		t.Errorf("update created a duplicate: %d books, want 1", n)
	}
	if b.LineLast != 42 || b.LineTotal != 120 {
		t.Errorf("position = %d/%d, want 42/120", b.LineLast, b.LineTotal)
	}
	if b.Title != "Foundation" || b.Id != original.Id || b.Added != original.Added {
		t.Errorf("update changed identity or metadata: %+v (was %+v)", b, original)
	}
	if b.Completed != "" {
		t.Errorf("Completed = %q, want empty before the last line is reached", b.Completed)
	}

	// Reaching the last line marks the book completed.
	d.SaveBookPlace(pathFoundation, 119, 120, common.Place{}, false, false, &common.BookRecord{})
	d = openDb(t, dir)
	b, _ = d.BookByFilePath(pathFoundation)
	if _, err := time.Parse(time.RFC3339, b.Completed); err != nil {
		t.Fatalf("Completed = %q is not RFC 3339: %v", b.Completed, err)
	}
	completed := b.Completed

	// Rereading and finishing again keeps the first completion date.
	d.SaveBookPlace(pathFoundation, 5, 120, common.Place{}, false, false, &common.BookRecord{})
	d = openDb(t, dir)
	d.SaveBookPlace(pathFoundation, 119, 120, common.Place{}, false, false, &common.BookRecord{})
	d = openDb(t, dir)
	b, _ = d.BookByFilePath(pathFoundation)
	if b.Completed != completed {
		t.Errorf("Completed changed from %q to %q", completed, b.Completed)
	}
}

func TestDeleteBook(t *testing.T) {
	dir := newLibrary(t)
	d := openDb(t, dir)

	// Out-of-range indexes are ignored.
	d.DeleteBookByIndex(-1)
	d.DeleteBookByIndex(3)
	if n := len(d.FilteredBooks()); n != 3 {
		t.Fatalf("out-of-range delete removed a book: %d left", n)
	}

	// The index refers to the filtered, sorted view.
	d.SetFilter("wine")
	d.DeleteBookByIndex(0)
	checkTitles(t, "filtered view after delete", d.FilteredBooks())
	d.SetFilter("")
	checkTitles(t, "after delete", d.FilteredBooks(), "Foundation", "Childhood's End")
	d = openDb(t, dir)
	checkTitles(t, "after delete and reopen", d.FilteredBooks(), "Foundation", "Childhood's End")
	if _, found := d.BookByFilePath(pathDandelion); found {
		t.Error("deleted book is still found by file path after reopening")
	}

	// Deleting the last row.
	d.DeleteBookByIndex(1)
	d = openDb(t, dir)
	checkTitles(t, "after deleting the last row", d.FilteredBooks(), "Foundation")
}

// The tests below check the in-memory state right after a change, without
// reopening the database (issue #3).

func TestNewBookVisibleWithoutReopen(t *testing.T) {
	d := openDb(t, t.TempDir())
	addBook(d, pathFoundation, "Isaac", "Asimov", "Foundation", "sf", "", 0, 100)
	checkTitles(t, "after add", d.FilteredBooks(), "Foundation")
}

func TestUpdateVisibleWithoutReopen(t *testing.T) {
	d := openDb(t, newLibrary(t))
	d.SaveBookPlace(pathFoundation, 75, 100, common.Place{}, false, false, &common.BookRecord{})

	if b, _ := d.BookByFilePath(pathFoundation); b.LineLast != 75 {
		t.Errorf("BookByFilePath position = %d, want 75", b.LineLast)
	}
	if b := d.FilteredBooks()[0]; b.LineLast != 75 {
		t.Errorf("FilteredBooks position = %d, want 75", b.LineLast)
	}
}

func TestDeletedBookNotFoundWithoutReopen(t *testing.T) {
	d := openDb(t, newLibrary(t))
	d.DeleteBookByIndex(0)
	if _, found := d.BookByFilePath(pathFoundation); found {
		t.Error("deleted book is still found by file path")
	}
}

func TestCompletionVisibleWithoutReopen(t *testing.T) {
	d := openDb(t, newLibrary(t))
	d.SetSortMode(common.FIELD_COMPLETED, false)
	d.SaveBookPlace(pathDandelion, 99, 100, common.Place{}, false, false, &common.BookRecord{})

	b, _ := d.BookByFilePath(pathDandelion)
	if _, err := time.Parse(time.RFC3339, b.Completed); err != nil {
		t.Errorf("Completed = %q is not RFC 3339: %v", b.Completed, err)
	}
	// Foundation is the only book left that is not completed.
	if books := d.FilteredBooks(); books[2].Title != "Foundation" {
		t.Errorf("last by completion is %q, want Foundation", books[2].Title)
	}
}

func TestDeleteThenAddSamePath(t *testing.T) {
	dir := newLibrary(t)
	d := openDb(t, dir)
	old, _ := d.BookByFilePath(pathFoundation)

	d.DeleteBookByIndex(0)
	checkTitles(t, "after delete", d.FilteredBooks(), "Dandelion Wine", "Childhood's End")

	// Updating another book must not bring the deleted one back.
	d.SaveBookPlace(pathDandelion, 5, 100, common.Place{}, false, false, &common.BookRecord{})
	if n := countRecords(t, dir); n != 2 {
		t.Errorf("library has %d records after delete, want 2", n)
	}

	// The same file opened again is a new book: new metadata, new progress.
	addBook(d, pathFoundation, "Isaac", "Asimov", "Foundation (2nd ed.)", "sf", "", 3, 200)
	checkTitles(t, "after adding again", d.FilteredBooks(),
		"Foundation (2nd ed.)", "Dandelion Wine", "Childhood's End")
	b, found := d.BookByFilePath(pathFoundation)
	if !found {
		t.Fatal("book added again is not found by file path")
	}
	if b.LineLast != 3 || b.LineTotal != 200 || b.Title != "Foundation (2nd ed.)" {
		t.Errorf("book added again kept old data: %+v", b)
	}
	if b.Id == "" || b.Id == old.Id {
		t.Errorf("book added again has ID %q, want a new one (old %q)", b.Id, old.Id)
	}

	// Later updates go to the new record and do not create another one.
	d.SaveBookPlace(pathFoundation, 10, 200, common.Place{}, false, false, &common.BookRecord{})
	if n := countRecords(t, dir); n != 3 {
		t.Errorf("library has %d records, want 3", n)
	}
	d = openDb(t, dir)
	checkTitles(t, "after reopen", d.FilteredBooks(),
		"Foundation (2nd ed.)", "Dandelion Wine", "Childhood's End")
	if b, _ := d.BookByFilePath(pathFoundation); b.LineLast != 10 {
		t.Errorf("position after reopen = %d, want 10", b.LineLast)
	}
}

func TestReadDatabaseTwice(t *testing.T) {
	dir := newLibrary(t)
	d := openDb(t, dir)
	d.ReadDatabase()
	d.ReadDatabase()
	checkTitles(t, "read three times", d.FilteredBooks(), "Foundation", "Dandelion Wine", "Childhood's End")

	// Rereading picks up what another instance saved and drops what it
	// deleted, and keeps the filter and the sort mode.
	other := openDb(t, dir)
	other.DeleteBookByIndex(0) // Foundation
	other.SaveBookPlace(pathDandelion, 40, 100, common.Place{}, false, false, &common.BookRecord{})

	d.SetSortMode(common.FIELD_TITLE, true)
	d.SetFilter("d")
	d.ReadDatabase()
	checkTitles(t, "reread with a filter", d.FilteredBooks(), "Childhood's End", "Dandelion Wine")
	if _, found := d.BookByFilePath(pathFoundation); found {
		t.Error("a book deleted on disk is still found after rereading")
	}
	if b, _ := d.BookByFilePath(pathDandelion); b.LineLast != 40 {
		t.Errorf("position after rereading = %d, want 40", b.LineLast)
	}

	// Changes made after rereading still update one record each.
	d.SaveBookPlace(pathDandelion, 41, 100, common.Place{}, false, false, &common.BookRecord{})
	if n := countRecords(t, dir); n != 2 {
		t.Errorf("library has %d records, want 2", n)
	}
}

func TestReturnedBooksAreCopies(t *testing.T) {
	d := openDb(t, newLibrary(t))

	b, _ := d.BookByFilePath(pathFoundation)
	b.LineLast = 1
	d.FilteredBooks()[0].Title = "Changed"
	d.SetSortMode(common.FIELD_AUTHOR, false)

	checkTitles(t, "after changing returned records", d.FilteredBooks(),
		"Childhood's End", "Dandelion Wine", "Foundation")
	if b, _ := d.BookByFilePath(pathFoundation); b.LineLast != 50 {
		t.Errorf("position = %d, want 50", b.LineLast)
	}
}

// The tests below check what happens when the disk does not cooperate
// (issue #6). File permissions do not stop a write on every platform, so the
// failures are forced with a file where a directory is needed, or a
// directory where a file is needed.

func TestCorruptRecordIsSkipped(t *testing.T) {
	dir := newLibrary(t)
	bad := filepath.Join(booksDir(dir), "corrupt.json")
	if err := os.WriteFile(bad, []byte("{ not json"), 0644); err != nil {
		t.Fatal(err)
	}
	// valid JSON of the wrong shape is damaged as well
	if err := os.WriteFile(filepath.Join(booksDir(dir), "array.json"), []byte("[1, 2]"), 0644); err != nil {
		t.Fatal(err)
	}

	d, err := InitDb(dir)
	if d == nil {
		t.Fatal("InitDb returned no library next to a corrupt record")
	}
	if n := len(d.FilteredBooks()); n != 3 {
		t.Errorf("loaded %d books next to a corrupt record, want 3", n)
	}

	// The skipped records are reported by name, on one line.
	var skipped *SkippedRecordsError
	if !errors.As(err, &skipped) {
		t.Fatalf("InitDb error = %v, want a *SkippedRecordsError", err)
	}
	if got := strings.Join(skipped.Files, " "); got != "array.json corrupt.json" {
		t.Errorf("skipped files = %q, want %q", got, "array.json corrupt.json")
	}
	msg := err.Error()
	if !strings.Contains(msg, "corrupt.json") || !strings.Contains(msg, "array.json") ||
		!strings.Contains(msg, booksDir(dir)) || strings.Contains(msg, "\n") {
		t.Errorf("message %q must name the files and their directory on one line", msg)
	}

	// The library works as usual and the damaged file is left for the user.
	if err := d.SaveBookPlace(pathFoundation, 60, 100, common.Place{}, false, false, nil); err != nil {
		t.Errorf("update next to a corrupt record: %v", err)
	}
	if err := d.DeleteBookByIndex(1); err != nil {
		t.Errorf("delete next to a corrupt record: %v", err)
	}
	if data, err := os.ReadFile(bad); err != nil || string(data) != "{ not json" {
		t.Errorf("corrupt record was changed: %q, %v", data, err)
	}

	// Rereading reports the same records again.
	if err := d.ReadDatabase(); !errors.As(err, &skipped) || len(skipped.Files) != 2 {
		t.Errorf("ReadDatabase error = %v, want a *SkippedRecordsError for 2 files", err)
	}
	checkTitles(t, "reread next to a corrupt record", d.FilteredBooks(), "Foundation", "Childhood's End")
}

func TestSkippedRecordsErrorMessage(t *testing.T) {
	one := &SkippedRecordsError{Dir: "lib", Files: []string{"a.json"}}
	if got, want := one.Error(), "skipped 1 damaged library record(s) in lib: a.json"; got != want {
		t.Errorf("message = %q, want %q", got, want)
	}

	// A long list is cut so that the message stays readable.
	var files []string
	for i := 0; i < maxSkippedNames+5; i++ {
		files = append(files, fmt.Sprintf("r%02d.json", i))
	}
	msg := (&SkippedRecordsError{Dir: "lib", Files: files}).Error()
	last := fmt.Sprintf("r%02d.json", maxSkippedNames-1)
	cut := fmt.Sprintf("r%02d.json", maxSkippedNames)
	if !strings.HasPrefix(msg, fmt.Sprintf("skipped %d damaged", len(files))) ||
		!strings.HasSuffix(msg, last+" and 5 more") || strings.Contains(msg, cut) {
		t.Errorf("message = %q, want %d names and the number of the others", msg, maxSkippedNames)
	}
}

func TestUpdateWhenLibraryCannotBeWritten(t *testing.T) {
	// The configuration directory is a file, so nothing can be created in it.
	notADir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notADir, nil, 0644); err != nil {
		t.Fatal(err)
	}

	// That is reported when the library is opened, on every platform, and the
	// library that is returned is empty but usable.
	d, err := InitDb(notADir)
	if err == nil {
		t.Error("opening a library below a file returned no error")
	}
	if d == nil {
		t.Fatal("InitDb returned no library")
	}

	err = d.SaveBookPlace(pathFoundation, 0, 100, common.Place{}, false, false, &common.BookRecord{Title: "Foundation"})
	if err == nil {
		t.Fatal("adding a book to a library that cannot be written returned no error")
	}
	if !strings.Contains(err.Error(), pathFoundation) {
		t.Errorf("error %q does not name the book", err)
	}

	// A book that was not saved is not shown either.
	if n := len(d.FilteredBooks()); n != 0 {
		t.Errorf("FilteredBooks has %d books after a failed save, want 0", n)
	}
	if _, found := d.BookByFilePath(pathFoundation); found {
		t.Error("a book that was not saved is found by file path")
	}
	if err := d.DeleteBookByIndex(0); err != nil {
		t.Errorf("delete in an empty library: %v", err)
	}

	reopened, _ := InitDb(notADir)
	if n := len(reopened.FilteredBooks()); n != 0 {
		t.Errorf("found %d books in a library that cannot be written, want 0", n)
	}
}

func TestUpdateFailureKeepsMemoryUnchanged(t *testing.T) {
	dir := newLibrary(t)
	d := openDb(t, dir)
	d.SetSortMode(common.FIELD_PERCENT, true)
	before := d.FilteredBooks()
	checkTitles(t, "before", before, "Dandelion Wine", "Foundation", "Childhood's End")
	book, _ := d.BookByFilePath(pathDandelion)

	// A record is written to a temporary file first. A directory with that
	// name makes the write fail.
	recordPath := filepath.Join(booksDir(dir), book.Id+".json")
	onDisk, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(recordPath+".tmp", 0755); err != nil {
		t.Fatal(err)
	}

	// Reaching the last line would also set the completion date.
	err = d.SaveBookPlace(pathDandelion, 99, 100, common.Place{}, false, false, &common.BookRecord{})
	if err == nil {
		t.Fatal("update that cannot be written returned no error")
	}
	if !strings.Contains(err.Error(), pathDandelion) {
		t.Errorf("error %q does not name the book", err)
	}

	if got, _ := d.BookByFilePath(pathDandelion); !reflect.DeepEqual(got, book) {
		t.Errorf("record in memory changed after a failed save:\n got  %+v\n want %+v", got, book)
	}
	if got := d.FilteredBooks(); !reflect.DeepEqual(got, before) {
		t.Errorf("list changed after a failed save:\n got  %+v\n want %+v", got, before)
	}
	if data, err := os.ReadFile(recordPath); err != nil || string(data) != string(onDisk) {
		t.Errorf("record on disk changed after a failed save (error %v)", err)
	}

	// Once the disk works again the same update goes through.
	if err := os.Remove(recordPath + ".tmp"); err != nil {
		t.Fatal(err)
	}
	if err := d.SaveBookPlace(pathDandelion, 99, 100, common.Place{}, false, false, &common.BookRecord{}); err != nil {
		t.Fatalf("update after the disk recovered: %v", err)
	}
	if got, _ := openDb(t, dir).BookByFilePath(pathDandelion); got.LineLast != 99 || got.Completed == "" {
		t.Errorf("saved record = %+v, want position 99 and a completion date", got)
	}
}

func TestUpdateWithoutBookInfo(t *testing.T) {
	d := openDb(t, newLibrary(t))

	// A new book cannot be added without its details; this used to panic.
	if err := d.SaveBookPlace("/books/new.fb2", 1, 10, common.Place{}, false, false, nil); err == nil {
		t.Error("adding a book without details returned no error")
	}
	if _, found := d.BookByFilePath("/books/new.fb2"); found {
		t.Error("a book without details was added")
	}
	if n := len(d.FilteredBooks()); n != 3 {
		t.Errorf("library has %d books, want 3", n)
	}

	// A book that is in the library does not need them.
	if err := d.SaveBookPlace(pathFoundation, 51, 100, common.Place{}, false, false, nil); err != nil {
		t.Errorf("update of a known book without details: %v", err)
	}
	if b, _ := d.BookByFilePath(pathFoundation); b.LineLast != 51 {
		t.Errorf("position = %d, want 51", b.LineLast)
	}
}

func TestDeleteFailureKeepsBook(t *testing.T) {
	dir := newLibrary(t)
	d := openDb(t, dir)
	book, _ := d.BookByFilePath(pathFoundation)

	// A directory that is not empty in place of the record cannot be removed
	// the way a record is.
	recordPath := filepath.Join(booksDir(dir), book.Id+".json")
	if err := os.Remove(recordPath); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(recordPath, "sub"), 0755); err != nil {
		t.Fatal(err)
	}

	err := d.DeleteBookByIndex(0)
	if err == nil {
		t.Fatal("delete that cannot be done on disk returned no error")
	}
	if !strings.Contains(err.Error(), "Foundation") {
		t.Errorf("error %q does not name the book", err)
	}
	checkTitles(t, "after a failed delete", d.FilteredBooks(), "Foundation", "Dandelion Wine", "Childhood's End")
	if _, found := d.BookByFilePath(pathFoundation); !found {
		t.Error("a book that could not be deleted is not found by file path")
	}
}

func TestDeleteBookWhoseRecordIsGone(t *testing.T) {
	dir := newLibrary(t)
	d := openDb(t, dir)
	book, _ := d.BookByFilePath(pathFoundation)
	if err := os.Remove(filepath.Join(booksDir(dir), book.Id+".json")); err != nil {
		t.Fatal(err)
	}

	// Nothing is left to remove from disk, so the delete is done.
	if err := d.DeleteBookByIndex(0); err != nil {
		t.Errorf("delete of a book whose record is already gone: %v", err)
	}
	checkTitles(t, "after delete", d.FilteredBooks(), "Dandelion Wine", "Childhood's End")
}

func TestReadDatabaseWhenLibraryCannotBeRead(t *testing.T) {
	dir := newLibrary(t)
	d := openDb(t, dir)

	// Put a file where the directory of the records is.
	if err := os.Rename(booksDir(dir), booksDir(dir)+".moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(booksDir(dir), nil, 0644); err != nil {
		t.Fatal(err)
	}

	// Rereading fails and keeps what was loaded before.
	err := d.ReadDatabase()
	if err == nil {
		t.Fatal("ReadDatabase of a library that cannot be read returned no error")
	}
	var skipped *SkippedRecordsError
	if errors.As(err, &skipped) {
		t.Errorf("error %v is a warning about skipped records, want a failure", err)
	}
	checkTitles(t, "after a failed reread", d.FilteredBooks(), "Foundation", "Dandelion Wine", "Childhood's End")

	// Opening it reports the same failure, with an empty library.
	fresh, err := InitDb(dir)
	if err == nil {
		t.Error("InitDb of a library that cannot be read returned no error")
	}
	if fresh == nil {
		t.Fatal("InitDb returned no library")
	}
	if n := len(fresh.FilteredBooks()); n != 0 {
		t.Errorf("library that cannot be read has %d books, want 0", n)
	}
	if _, found := fresh.BookByFilePath(pathFoundation); found {
		t.Error("a book was found in a library that cannot be read")
	}
}

func TestReadDatabaseAfterLibraryIsRemoved(t *testing.T) {
	dir := newLibrary(t)
	d := openDb(t, dir)
	if err := os.RemoveAll(booksDir(dir)); err != nil {
		t.Fatal(err)
	}

	// A library that does not exist is empty, not broken.
	if err := d.ReadDatabase(); err != nil {
		t.Errorf("ReadDatabase without a library directory: %v", err)
	}
	if n := len(d.FilteredBooks()); n != 0 {
		t.Errorf("library has %d books after its directory was removed, want 0", n)
	}
	if _, found := d.BookByFilePath(pathFoundation); found {
		t.Error("a book is still found after the library was removed")
	}
}

func TestRecordWithoutIDIsSkipped(t *testing.T) {
	dir := newLibrary(t)
	booksDir := filepath.Join(dir, common.DBFILE, common.DBCOLLECTION)
	for name, content := range map[string]string{
		"empty-object.json": "{}",
		"no-id.json":        "{\"FilePath\": \"/books/no-id.fb2\", \"Title\": \"No ID\"}",
	} {
		if err := os.WriteFile(filepath.Join(booksDir, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	d, err := InitDb(dir)

	var skipped *SkippedRecordsError
	if !errors.As(err, &skipped) {
		t.Fatalf("InitDb error = %v, want a SkippedRecordsError", err)
	}
	if got := strings.Join(skipped.Files, " "); got != "empty-object.json no-id.json" {
		t.Errorf("skipped files = %q, want the two records without an ID", got)
	}
	checkTitles(t, "books next to records without an ID", d.FilteredBooks(),
		"Foundation", "Dandelion Wine", "Childhood's End")
	if _, found := d.BookByFilePath("/books/no-id.fb2"); found {
		t.Error("a record without an ID is in the library")
	}
}

func TestLibraryDirectoryMissingOrBlocked(t *testing.T) {
	base := t.TempDir()
	file := filepath.Join(base, "file")
	if err := os.WriteFile(file, nil, 0644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		dir     string
		wantErr bool
	}{
		{"nothing there yet", filepath.Join(base, "new"), false},
		{"nothing there yet, several levels down", filepath.Join(base, "a", "b", "c"), false},
		{"the configuration directory is a file", file, true},
		{"a parent of the configuration directory is a file", filepath.Join(file, "conf"), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, err := InitDb(tt.dir)
			if (err != nil) != tt.wantErr {
				t.Errorf("InitDb error = %v, want an error: %v", err, tt.wantErr)
			}
			if d == nil || len(d.FilteredBooks()) != 0 {
				t.Error("want an empty library in every case")
			}
		})
	}

	// The books directory itself is a file.
	conf := filepath.Join(base, "conf")
	if err := os.MkdirAll(filepath.Join(conf, common.DBFILE), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(conf, common.DBFILE, common.DBCOLLECTION), nil, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := InitDb(conf); err == nil {
		t.Error("a file in place of the books directory returned no error")
	}
}

// A book that is at its last line when its record is created is completed
// (issue #70): Completed used to be set only when an existing record was
// updated.
func TestNewBookAtTheLastLineIsCompleted(t *testing.T) {
	dir := t.TempDir()
	d := openDb(t, dir)
	addBook(d, pathFoundation, "Isaac", "Asimov", "Foundation", "sf", "", 99, 100)
	addBook(d, pathDandelion, "Ray", "Bradbury", "Dandelion Wine", "prose", "", 98, 100)
	addBook(d, pathChildhood, "Arthur", "Clarke", "Childhood's End", "sf", "", 0, 1)

	for _, lib := range []*FileDb{d, openDb(t, dir)} {
		b, _ := lib.BookByFilePath(pathFoundation)
		if _, err := time.Parse(time.RFC3339, b.Completed); err != nil {
			t.Errorf("new book at its last line: Completed = %q is not RFC 3339: %v", b.Completed, err)
		}
		if b.Completed != b.Added {
			t.Errorf("Completed = %q, Added = %q; want the same time, both are now", b.Completed, b.Added)
		}
		if b, _ := lib.BookByFilePath(pathDandelion); b.Completed != "" {
			t.Errorf("new book at the line before the last: Completed = %q, want it empty", b.Completed)
		}
		if b, _ := lib.BookByFilePath(pathChildhood); b.Completed == "" {
			t.Error("new book of one line: Completed is empty")
		}
	}
}

// A record that is at its last line without a completion time - saved by a
// version that did not set it for a new record - gets the time the next time
// the book is saved, although its position has not changed (issue #70).
func TestUnchangedPositionAtTheLastLineIsCompleted(t *testing.T) {
	dir := t.TempDir()
	old := common.BookRecord{
		Id: "00000000-0000-4000-8000-000000000001", FilePath: pathFoundation, Title: "Foundation",
		Added: "2020-01-02T03:04:05Z", LineLast: 99, LineTotal: 100,
	}
	writeRecord(t, dir, old)

	d := openDb(t, dir)
	if err := d.SaveBookPlace(pathFoundation, 99, 100, common.Place{}, false, false, &common.BookRecord{}); err != nil {
		t.Fatalf("SaveBookPlace: %v", err)
	}

	for _, lib := range []*FileDb{d, openDb(t, dir)} {
		b, _ := lib.BookByFilePath(pathFoundation)
		if _, err := time.Parse(time.RFC3339, b.Completed); err != nil {
			t.Fatalf("Completed = %q is not RFC 3339: %v", b.Completed, err)
		}
		want := old
		want.Completed = b.Completed
		// and the place, which a record of an earlier version gets with
		// its first save
		want.Place = &common.Place{}
		if !reflect.DeepEqual(b, want) {
			t.Errorf("record = %+v, want only Completed and the place set: %+v", b, want)
		}
	}
}

// Once set, the completion time is never changed: not by saving the same
// position again, not by reading the book again, and not by a new length.
func TestCompletedIsNeverChanged(t *testing.T) {
	const completed = "2020-06-06T10:00:00Z"
	dir := t.TempDir()
	writeRecord(t, dir, common.BookRecord{
		Id: "00000000-0000-4000-8000-000000000001", FilePath: pathFoundation, Title: "Foundation",
		Added: "2020-01-02T03:04:05Z", Completed: completed, LineLast: 99, LineTotal: 100,
	})
	recordPath := filepath.Join(booksDir(dir), "00000000-0000-4000-8000-000000000001.json")
	onDisk, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatal(err)
	}

	d := openDb(t, dir)
	// the same position: nothing to save, the file is not written again
	if err := d.SaveBookPlace(pathFoundation, 99, 100, common.Place{}, false, false, &common.BookRecord{}); err != nil {
		t.Fatalf("SaveBookPlace: %v", err)
	}
	if data, err := os.ReadFile(recordPath); err != nil || string(data) != string(onDisk) {
		t.Errorf("the record file changed although nothing did (error %v):\n%s", err, data)
	}

	for _, step := range []struct{ pos, length int }{
		{0, 100}, {99, 100}, {40, 80}, {79, 80}, {79, 80}, {10, 80},
	} {
		if err := d.SaveBookPlace(pathFoundation, step.pos, step.length, common.Place{}, false, false, &common.BookRecord{}); err != nil {
			t.Fatalf("SaveBookPlace(%d, %d): %v", step.pos, step.length, err)
		}
		for _, lib := range []*FileDb{d, openDb(t, dir)} {
			b, _ := lib.BookByFilePath(pathFoundation)
			if b.Completed != completed || b.LineLast != step.pos || b.LineTotal != step.length {
				t.Fatalf("at %d/%d: record is at %d/%d with Completed = %q, want it kept as %q",
					step.pos, step.length, b.LineLast, b.LineTotal, b.Completed, completed)
			}
		}
	}
}

// A book that is not at its last line is not completed by being saved, new
// or not.
func TestUnfinishedBookIsNotCompleted(t *testing.T) {
	dir := t.TempDir()
	d := openDb(t, dir)
	addBook(d, pathFoundation, "Isaac", "Asimov", "Foundation", "sf", "", 0, 100)
	for _, pos := range []int{0, 50, 98, 98} {
		if err := d.SaveBookPlace(pathFoundation, pos, 100, common.Place{}, false, false, &common.BookRecord{}); err != nil {
			t.Fatal(err)
		}
		if b, _ := openDb(t, dir).BookByFilePath(pathFoundation); b.Completed != "" {
			t.Fatalf("at line %d of 100: Completed = %q, want it empty", pos+1, b.Completed)
		}
	}
}

// A save that fails names the book and the library, not the temporary file
// the record is written to first (issue #70).
func TestFailedSaveDoesNotNameTheTemporaryFile(t *testing.T) {
	dir := newLibrary(t)
	d := openDb(t, dir)
	book, _ := d.BookByFilePath(pathDandelion)

	// A directory in the place of the temporary file makes the write fail.
	tmpPath := filepath.Join(booksDir(dir), book.Id+".json.tmp")
	if err := os.Mkdir(tmpPath, 0755); err != nil {
		t.Fatal(err)
	}

	err := d.SaveBookPlace(pathDandelion, 40, 100, common.Place{}, false, false, &common.BookRecord{})
	if err == nil {
		t.Fatal("update that cannot be written returned no error")
	}
	msg := err.Error()
	if strings.Contains(msg, ".tmp") || strings.Contains(msg, book.Id) {
		t.Errorf("error %q names the temporary file or the record ID", msg)
	}
	if want := "cannot save the progress of " + pathDandelion + ": cannot write to " + booksDir(dir) + ": "; !strings.HasPrefix(msg, want) {
		t.Errorf("error = %q, want it to begin with %q", msg, want)
	}
	if strings.Contains(msg, "\n") {
		t.Errorf("error %q is more than one line", msg)
	}
}

// Added and Completed are saved in UTC, whatever the local zone is (issue
// #119): a time with the local offset sorts by the clock on the wall.
func TestTimesAreSavedInUTC(t *testing.T) {
	dir := t.TempDir()
	d := openDb(t, dir)
	west := time.FixedZone("UTC-7", -7*60*60)
	d.now = func() time.Time { return time.Date(2026, 11, 30, 18, 14, 45, 0, west) }
	addBook(d, pathFoundation, "Isaac", "Asimov", "Foundation", "sf", "", 99, 100)

	const want = "2026-12-01T01:14:45Z"
	for _, lib := range []*FileDb{d, openDb(t, dir)} {
		b, _ := lib.BookByFilePath(pathFoundation)
		if b.Added != want || b.Completed != want {
			t.Errorf("Added = %q, Completed = %q; want both %q", b.Added, b.Completed, want)
		}
	}
}

// A record that is in the library takes the number of the book in its series
// when the book is saved again: a record written before the number was kept
// gets it when its book is next opened (#36). Only the number is taken, and
// only for the series the record has.
func TestUpdateGivesARecordItsNumber(t *testing.T) {
	const path = "/books/f2.fb2"
	tests := []struct {
		name       string
		info       *common.BookRecord
		wantNumber string
	}{
		{"the number of its series", &common.BookRecord{Sequence: "Foundation", SequenceNumber: "2"}, "2"},
		{"no details", nil, ""},
		{"another series", &common.BookRecord{Sequence: "Empire", SequenceNumber: "2"}, ""},
		{"no number", &common.BookRecord{Sequence: "Foundation"}, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			d := openDb(t, dir)
			addToSeries(d, path, "Two", "Foundation", "")

			// the same position: only the number can make it save the record
			if err := d.SaveBookPlace(path, 0, 100, common.Place{}, false, false, test.info); err != nil {
				t.Fatal(err)
			}
			b, _ := openDb(t, dir).BookByFilePath(path)
			if b.Sequence != "Foundation" || b.SequenceNumber != test.wantNumber {
				t.Errorf("saved series = %q, number %q; want %q, %q", b.Sequence, b.SequenceNumber, "Foundation", test.wantNumber)
			}
			if b, _ := d.BookByFilePath(path); b.SequenceNumber != test.wantNumber {
				t.Errorf("number in memory = %q, want %q", b.SequenceNumber, test.wantNumber)
			}
		})
	}

	// A number that is already there is not written again.
	dir := t.TempDir()
	d := openDb(t, dir)
	addToSeries(d, path, "Two", "Foundation", "2")
	b, _ := d.BookByFilePath(path)
	record := filepath.Join(booksDir(dir), b.Id+".json")
	if err := os.Remove(record); err != nil {
		t.Fatal(err)
	}
	if err := d.SaveBookPlace(path, 0, 100, common.Place{}, false, false, &common.BookRecord{Sequence: "Foundation", SequenceNumber: "2"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(record); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the record was written again for the same number: %v", err)
	}
}

// The place of a book, the same at every width, is saved beside its line
// and number of lines and read back (#118). A record of an earlier version
// has no place; it is read as it is, is not written for a save at the line
// it has, and gets the place the next time it is written. Once it has it,
// saving the same place again writes nothing, and another place at the
// same line is written.
func TestPlaceIsSavedBesideTheLine(t *testing.T) {
	dir := t.TempDir()
	writeRecord(t, dir, common.BookRecord{
		Id: "00000000-0000-4000-8000-000000000001", FilePath: pathFoundation, Title: "Foundation",
		Added: "2020-01-02T03:04:05Z", LineLast: 40, LineTotal: 100,
	})
	recordPath := filepath.Join(booksDir(dir), "00000000-0000-4000-8000-000000000001.json")

	d := openDb(t, dir)
	if b, _ := d.BookByFilePath(pathFoundation); b.Place != nil || b.LineLast != 40 || b.LineTotal != 100 {
		t.Fatalf("record of an earlier version = %+v, want line 40 of 100 and no place", b)
	}
	onDisk, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatal(err)
	}

	place := common.Place{Paragraph: 12, Offset: 345}
	if err := d.SaveBookPlace(pathFoundation, 40, 100, place, false, false, nil); err != nil {
		t.Fatalf("SaveBookPlace: %v", err)
	}
	if data, _ := os.ReadFile(recordPath); string(data) != string(onDisk) {
		t.Errorf("the record of an earlier version was written for a save at its line:\n%s", data)
	}

	if err := d.SaveBookPlace(pathFoundation, 41, 100, place, false, false, nil); err != nil {
		t.Fatalf("SaveBookPlace: %v", err)
	}
	for _, lib := range []*FileDb{d, openDb(t, dir)} {
		b, _ := lib.BookByFilePath(pathFoundation)
		if b.Place == nil || *b.Place != place || b.LineLast != 41 || b.LineTotal != 100 {
			t.Errorf("record = %+v (place %v), want line 41 of 100 at %+v", b, b.Place, place)
		}
	}

	onDisk, err = os.ReadFile(recordPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SaveBookPlace(pathFoundation, 41, 100, place, false, false, nil); err != nil {
		t.Fatalf("SaveBookPlace: %v", err)
	}
	if data, _ := os.ReadFile(recordPath); string(data) != string(onDisk) {
		t.Errorf("the same place was written again:\n%s", data)
	}
	other := common.Place{Paragraph: 12, Offset: 400}
	if err := d.SaveBookPlace(pathFoundation, 41, 100, other, false, false, nil); err != nil {
		t.Fatalf("SaveBookPlace: %v", err)
	}
	if b, _ := openDb(t, dir).BookByFilePath(pathFoundation); b.Place == nil || *b.Place != other {
		t.Errorf("another place at the same line: record has %v, want %+v", b.Place, other)
	}
	place = other

	// A copy the library hands out shares nothing with it. A save that lost
	// the place has been reported above; with no place there is no copy to
	// change, so the test stops here rather than panic on it.
	b, _ := d.BookByFilePath(pathFoundation)
	if b.Place == nil {
		t.Fatalf("the library holds no place to hand out a copy of")
	}
	b.Place.Offset = 0
	if again, _ := d.BookByFilePath(pathFoundation); again.Place == nil || again.Place.Offset != place.Offset {
		t.Errorf("a change of a copy changed the library: place %v", again.Place)
	}
}

package db

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/common"
)

// MergeBooks with one path moves a record to another path, on disk and in
// memory, and keeps the rest of it.
func TestMergeBooksMovesOneRecord(t *testing.T) {
	const newPath = "/library/a/foundation.fb2"
	dir := newLibrary(t)
	d := openDb(t, dir)
	d.SetSortMode(common.FIELD_FILEPATH, true)
	checkTitles(t, "before", d.FilteredBooks(), "Foundation", "Dandelion Wine", "Childhood's End")
	before, _ := d.BookByFilePath(pathFoundation)

	if err := d.MergeBooks([]string{pathFoundation}, newPath); err != nil {
		t.Fatalf("MergeBooks: %v", err)
	}

	want := before
	want.FilePath = newPath
	for _, lib := range []struct {
		name string
		d    *FileDb
	}{{"in memory", d}, {"on disk", openDb(t, dir)}} {
		if _, found := lib.d.BookByFilePath(pathFoundation); found {
			t.Errorf("%s: the old path still has a record", lib.name)
		}
		if got, found := lib.d.BookByFilePath(newPath); !found || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: record = %+v, want %+v", lib.name, got, want)
		}
		if n := len(lib.d.Books()); n != 3 {
			t.Errorf("%s: %d books, want 3", lib.name, n)
		}
	}
	// "/library" sorts after "/books"
	checkTitles(t, "after", d.FilteredBooks(), "Dandelion Wine", "Childhood's End", "Foundation")

	// a later update goes to the record under its new path
	if err := d.SaveBookPlace(newPath, 60, 100, common.Place{}, false, false, nil); err != nil {
		t.Fatalf("SaveBookPlace: %v", err)
	}
	if got, _ := openDb(t, dir).BookByFilePath(newPath); got.LineLast != 60 || got.Id != before.Id {
		t.Errorf("record after the update = %+v, want line 60 and ID %s", got, before.Id)
	}
}

// A record that cannot be written keeps its old path, in memory and on
// disk.
func TestMoveFailureKeepsMemoryUnchanged(t *testing.T) {
	const newPath = "/library/foundation.fb2"
	dir := newLibrary(t)
	d := openDb(t, dir)
	book, _ := d.BookByFilePath(pathFoundation)
	recordPath := filepath.Join(booksDir(dir), book.Id+".json")
	if err := os.Mkdir(recordPath+".tmp", 0755); err != nil {
		t.Fatal(err)
	}

	err := d.MergeBooks([]string{pathFoundation}, newPath)
	if err == nil || !strings.Contains(err.Error(), newPath) {
		t.Fatalf("error = %v, want one that names %s", err, newPath)
	}
	for _, lib := range []struct {
		name string
		d    *FileDb
	}{{"in memory", d}, {"on disk", openDb(t, dir)}} {
		if got, found := lib.d.BookByFilePath(pathFoundation); !found || !reflect.DeepEqual(got, book) {
			t.Errorf("%s: record under the old path = %+v, want %+v", lib.name, got, book)
		}
		if _, found := lib.d.BookByFilePath(newPath); found {
			t.Errorf("%s: the new path has a record", lib.name)
		}
	}
}

// putRecords writes records as they are, IDs included, to a new library and
// returns its directory.
func putRecords(t *testing.T, records ...common.BookRecord) string {
	t.Helper()
	dir := t.TempDir()
	store := &jsonStore{dir: booksDir(dir)}
	for _, r := range records {
		if err := store.write(r.Id, &r); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// MergeBooks makes one record of several of one book: the furthest
// progress, the earliest Added, any Completed, and the series of whichever
// has it (#42).
func TestMergeBooks(t *testing.T) {
	const (
		oldA, oldB, canonical = "books/a.fb2", "/bin/./books/a.fb2", "/bin/books/a.fb2"
		other                 = "/books/other.fb2"
	)
	// a is at line 30 of 100, b at line 20 of 50, which is further on
	a := common.BookRecord{
		Id: "a", FilePath: oldA, Title: "A", LineLast: 30, LineTotal: 100,
		Added: "2020-05-01T10:00:00Z", Sequence: "Saga", SequenceNumber: "3",
	}
	b := common.BookRecord{
		Id: "b", FilePath: oldB, Title: "B", LineLast: 20, LineTotal: 50,
		Added: "2021-01-01T10:00:00Z", Completed: "", Sequence: "Saga",
	}
	c := common.BookRecord{
		Id: "c", FilePath: canonical, Title: "C", LineLast: 1, LineTotal: 50,
		Added: "not a time", Completed: "2022-02-02T10:00:00Z",
	}
	o := common.BookRecord{Id: "o", FilePath: other, Title: "Other", LineLast: 5, LineTotal: 10}

	tests := []struct {
		name    string
		records []common.BookRecord
		paths   []string
		newPath string
		want    common.BookRecord
	}{
		{
			"two old records to a new path", []common.BookRecord{a, b, o}, []string{oldA, oldB}, canonical,
			common.BookRecord{
				Id: "b", FilePath: canonical, Title: "B", LineLast: 20, LineTotal: 50,
				Added: a.Added, Sequence: "Saga", SequenceNumber: "3",
			},
		},
		{
			"into the record under the new path", []common.BookRecord{a, b, c, o}, []string{oldA, oldB, canonical}, canonical,
			common.BookRecord{
				Id: "c", FilePath: canonical, Title: "B", LineLast: 20, LineTotal: 50,
				Added: a.Added, Completed: c.Completed, Sequence: "Saga", SequenceNumber: "3",
			},
		},
		{
			// b has the series without a number and comes first
			"the series with its number", []common.BookRecord{a, b, o}, []string{oldB, oldA}, canonical,
			common.BookRecord{
				Id: "b", FilePath: canonical, Title: "B", LineLast: 20, LineTotal: 50,
				Added: a.Added, Sequence: "Saga", SequenceNumber: "3",
			},
		},
		{
			"one record is moved", []common.BookRecord{a, o}, []string{oldA}, canonical,
			func() common.BookRecord { r := a; r.FilePath = canonical; return r }(),
		},
		{
			// two records under the one path, as a reader running beside
			// -add can leave: the records are loaded in the order of their
			// IDs, and the path's index has the last, c2
			"two records under one path", []common.BookRecord{c, func() common.BookRecord { r := b; r.Id, r.FilePath = "c2", canonical; return r }(), o},
			[]string{canonical, canonical}, canonical,
			common.BookRecord{
				Id: "c2", FilePath: canonical, Title: "B", LineLast: 20, LineTotal: 50,
				Added: b.Added, Completed: c.Completed, Sequence: "Saga",
			},
		},
		{
			// three records under the one path: every one of them is
			// merged, not only the two the index and the first lookup
			// give. Further is c2 (b's 20 of 50); the earliest Added that
			// can be read is c3's (a's); the number is c3's, the first of
			// c, c2, c3 with one; the ID is c3's, the last loaded. Goes red
			// as a third record left beside the merged one if MergeBooks
			// takes a path's records from the index again.
			"three records under one path", []common.BookRecord{
				c,
				func() common.BookRecord { r := b; r.Id, r.FilePath = "c2", canonical; return r }(),
				func() common.BookRecord { r := a; r.Id, r.FilePath = "c3", canonical; return r }(),
				o,
			},
			[]string{canonical, canonical, canonical}, canonical,
			common.BookRecord{
				Id: "c3", FilePath: canonical, Title: "B", LineLast: 20, LineTotal: 50,
				Added: a.Added, Completed: c.Completed, Sequence: "Saga", SequenceNumber: "3",
			},
		},
		{
			// two records under the one path and a third under another
			// spelling of it, the group tidyLibrary hands on in the order
			// of the IDs (b, c, c2). Further is b; the ID is c2's, the
			// record the index has under the new path; the number is c2's,
			// the first with one. Goes red if a path's records are taken
			// from the index (one per path) again. Taking them twice is
			// not seen here, nor anywhere: the merge of a record with
			// itself changes nothing, and its second removal finds no file.
			"two records under one path and one under another spelling", []common.BookRecord{
				b, c,
				func() common.BookRecord { r := a; r.Id, r.FilePath = "c2", canonical; return r }(),
				o,
			},
			[]string{oldB, canonical, canonical}, canonical,
			common.BookRecord{
				Id: "c2", FilePath: canonical, Title: "B", LineLast: 20, LineTotal: 50,
				Added: a.Added, Completed: c.Completed, Sequence: "Saga", SequenceNumber: "3",
			},
		},
		{
			"an Added that cannot be read loses", []common.BookRecord{b, c, o}, []string{oldB, canonical}, canonical,
			common.BookRecord{
				Id: "c", FilePath: canonical, Title: "B", LineLast: 20, LineTotal: 50,
				Added: b.Added, Completed: c.Completed, Sequence: "Saga",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := putRecords(t, tt.records...)
			d := openDb(t, dir)
			if err := d.MergeBooks(tt.paths, tt.newPath); err != nil {
				t.Fatalf("MergeBooks: %v", err)
			}
			for _, lib := range []struct {
				name string
				d    *FileDb
			}{{"in memory", d}, {"on disk", openDb(t, dir)}} {
				books := lib.d.Books()
				if len(books) != 2 {
					t.Errorf("%s: %d records, want the merged one and the other book: %+v", lib.name, len(books), books)
				}
				if got, _ := lib.d.BookByFilePath(tt.newPath); !reflect.DeepEqual(got, tt.want) {
					t.Errorf("%s: merged record\n got  %+v\n want %+v", lib.name, got, tt.want)
				}
				if got, _ := lib.d.BookByFilePath(other); !reflect.DeepEqual(got, o) {
					t.Errorf("%s: the other book changed: %+v", lib.name, got)
				}
			}
		})
	}
}

// MergeBooks refuses records that are not there and a new path that has
// the record of another book, and changes nothing then; nor when the merged
// record cannot be written.
func TestMergeBooksRefused(t *testing.T) {
	a := common.BookRecord{Id: "a", FilePath: "books/a.fb2", LineLast: 3, LineTotal: 10}
	b := common.BookRecord{Id: "b", FilePath: "/bin/./books/a.fb2", LineLast: 5, LineTotal: 10}
	o := common.BookRecord{Id: "o", FilePath: "/bin/books/a.fb2", Title: "another book"}

	tests := []struct {
		name    string
		paths   []string
		newPath string
		block   string // the ID of a record whose write is made to fail
		wantErr string
	}{
		{"a path without a record", []string{a.FilePath, "/none.fb2"}, "/bin/new.fb2", "", "/none.fb2 is not in the library"},
		{"the new path has another record", []string{a.FilePath, b.FilePath}, o.FilePath, "", "has another record already"},
		{"the merged record cannot be written", []string{a.FilePath, b.FilePath}, "/bin/new.fb2", "b", "cannot merge the library records of /bin/new.fb2"},
		{"a moved record cannot be written", []string{a.FilePath}, "/bin/new.fb2", "a", "cannot move the library record of books/a.fb2 to /bin/new.fb2"},
		{"no paths", nil, "/bin/new.fb2", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := putRecords(t, a, b, o)
			d := openDb(t, dir)
			before := d.Books()
			if tt.block != "" {
				if err := os.Mkdir(filepath.Join(booksDir(dir), tt.block+".json.tmp"), 0o755); err != nil {
					t.Fatal(err)
				}
			}

			err := d.MergeBooks(tt.paths, tt.newPath)
			if tt.wantErr == "" && err != nil {
				t.Errorf("error = %v, want none", err)
			}
			if tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Errorf("error = %v, want one that says %q", err, tt.wantErr)
			}
			if got := d.Books(); !reflect.DeepEqual(got, before) {
				t.Errorf("library in memory changed:\n got  %+v\n want %+v", got, before)
			}
			if got := openDb(t, dir).Books(); !reflect.DeepEqual(got, before) {
				t.Errorf("library on disk changed:\n got  %+v\n want %+v", got, before)
			}
		})
	}
}

// A second record that cannot be removed stays beside the merged one, and
// the error says so.
func TestMergeBooksRemoveFails(t *testing.T) {
	a := common.BookRecord{Id: "a", FilePath: "books/a.fb2", LineLast: 3, LineTotal: 10}
	b := common.BookRecord{Id: "b", FilePath: "/bin/./books/a.fb2", LineLast: 5, LineTotal: 10}
	dir := putRecords(t, a, b)
	d := openDb(t, dir)
	// a directory that is not empty cannot be removed like a file
	recordA := filepath.Join(booksDir(dir), "a.json")
	if err := os.Remove(recordA); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(recordA, "x"), 0o755); err != nil {
		t.Fatal(err)
	}

	err := d.MergeBooks([]string{a.FilePath, b.FilePath}, "/bin/books/a.fb2")
	if err == nil || !strings.Contains(err.Error(), "cannot remove a second library record") {
		t.Errorf("error = %v, want one that says the second record was not removed", err)
	}
	if got, found := d.BookByFilePath(a.FilePath); !found || !reflect.DeepEqual(got, a) {
		t.Errorf("record that could not be removed = %+v (found %v), want %+v", got, found, a)
	}
	if got, found := d.BookByFilePath("/bin/books/a.fb2"); !found || got.Id != "b" || got.LineLast != 5 {
		t.Errorf("merged record = %+v (found %v), want b at line 5", got, found)
	}
}

func TestFurtherRead(t *testing.T) {
	big := int64(math.MaxInt)
	// int64, so that the cases past 32 bits are written once; where an int
	// has 32 bits they are skipped (#52)
	tests := []struct {
		name                         string
		last1, total1, last2, total2 int64
		want                         bool
	}{
		{"a larger share of fewer lines", 20, 50, 30, 100, true},
		{"a smaller share of more lines", 30, 100, 20, 50, false},
		{"the same share", 10, 21, 20, 41, false},
		{"at the end against near it", 49, 50, 98, 100, true},
		{"past the end counts as the end", 80, 50, 49, 50, false},
		{"a book of one line read", 0, 1, 5, 10, true},
		{"no number of lines", 5, 0, 0, 10, false},
		{"a negative line", -5, 10, 0, 10, false},
		{"products past 64 bits", big - 2, big, big - 3, big, true},
		// the low 64 bits of the products compare the other way
		{"high halves decide", 4355693531291048100, 5193743734873177028, 3501332431411006492, 5699294076718560316, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			last1, total1, last2, total2 := int(tt.last1), int(tt.total1), int(tt.last2), int(tt.total2)
			if int64(last1) != tt.last1 || int64(total1) != tt.total1 || int64(last2) != tt.last2 || int64(total2) != tt.total2 {
				t.Skip("the numbers do not fit an int of this system")
			}
			b1 := &common.BookRecord{LineLast: last1, LineTotal: total1}
			b2 := &common.BookRecord{LineLast: last2, LineTotal: total2}
			if got := furtherRead(b1, b2); got != tt.want {
				t.Errorf("furtherRead(%d/%d, %d/%d) = %v, want %v", tt.last1, tt.total1, tt.last2, tt.total2, got, tt.want)
			}
		})
	}
}

func TestEarlierTime(t *testing.T) {
	tests := []struct {
		t, than string
		want    bool
	}{
		{"2020-01-01T00:00:00Z", "2021-01-01T00:00:00Z", true},
		{"2021-01-01T00:00:00Z", "2020-01-01T00:00:00Z", false},
		// the same moment in another zone is not earlier
		{"2020-01-01T02:00:00+02:00", "2020-01-01T00:00:00Z", false},
		{"2020-01-01T00:00:00Z", "", true},
		{"", "2020-01-01T00:00:00Z", false},
		{"", "", false},
		{"2020-01-01T00:00:00Z", "garbage", true},
		{"garbage", "2020-01-01T00:00:00Z", false},
		{"a", "b", true},
	}
	for _, tt := range tests {
		if got := earlierTime(tt.t, tt.than); got != tt.want {
			t.Errorf("earlierTime(%q, %q) = %v, want %v", tt.t, tt.than, got, tt.want)
		}
	}
}

package db

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/harleypig/termfb2/internal/common"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// FileDb is the library: the books that were opened, with their reading
// progress, stored as one file per book.
//
// books is the only place the records live in memory. byPath, view and
// filtered are derived from it by rebuild, which every change to books, the
// filter or the sort mode must call; nothing else may write to them.
type FileDb struct {
	store *jsonStore

	// books holds every record, in the order it was loaded or added.
	books []*common.BookRecord

	// byPath finds a record of books by its file path.
	byPath map[string]*common.BookRecord
	// view is the records of books that match the filter, in sort order.
	view []*common.BookRecord
	// filtered is a copy of the records of view, handed out to callers.
	filtered []common.BookRecord

	filter   string
	sortMode string
	sortAsc  bool

	// now tells the time that is saved as Added and Completed.
	now func() time.Time
	// collator compares the texts of the books in the order a reader
	// expects rather than by their bytes: letter case does not count, and
	// the letters of every script are in the root order of Unicode. Like
	// the rest of FileDb it must not be used by two goroutines at once.
	collator *collate.Collator
}

// maxSkippedNames limits how many file names a SkippedRecordsError lists, so
// that its message stays one readable line.
const maxSkippedNames = 10

// SkippedRecordsError reports record files that could not be read or parsed
// when the library was loaded. It is a warning rather than a failure: every
// other record was loaded and the library can be used. The files are left on
// disk as they are.
type SkippedRecordsError struct {
	// Dir is the directory of the record files.
	Dir string
	// Files are the names of the skipped files in Dir.
	Files []string
}

func (e *SkippedRecordsError) Error() string {
	names := e.Files
	more := ""
	if len(names) > maxSkippedNames {
		more = fmt.Sprintf(" and %d more", len(names)-maxSkippedNames)
		names = names[:maxSkippedNames]
	}
	return fmt.Sprintf("skipped %d damaged library record(s) in %s: %s%s",
		len(e.Files), e.Dir, strings.Join(names, ", "), more)
}

// InitDb opens the library stored below dbPath and reads it. The returned
// library is never nil. The error is the one of ReadDatabase.
func InitDb(dbPath string) (*FileDb, error) {
	db := new(FileDb)
	db.sortMode = common.FIELD_AUTHOR
	db.sortAsc = true
	db.now = time.Now
	db.collator = collate.New(language.Und, collate.IgnoreCase)
	db.store = &jsonStore{dir: filepath.Join(dbPath, common.DBFILE, common.DBCOLLECTION)}
	db.rebuild()

	return db, db.ReadDatabase()
}

// ReadDatabase replaces the books in memory with the ones on disk. A library
// that does not exist yet is empty and not an error.
//
// If the library cannot be read at all, the error says why and the books in
// memory stay as they were. If only some records cannot be read or parsed,
// the others are loaded and a *SkippedRecordsError names the ones left out.
func (db *FileDb) ReadDatabase() error {
	records, err := db.store.readAll()
	if err != nil && !db.store.absent(err) {
		return fmt.Errorf("cannot read the library: %w", err)
	}

	var skipped []string
	db.books = make([]*common.BookRecord, 0, len(records))
	for _, r := range records {
		b := common.BookRecord{}
		// A record without an ID cannot be saved or removed again, so it is
		// as damaged as one that cannot be parsed.
		if r.err != nil || json.Unmarshal(r.data, &b) != nil || b.Id == "" {
			skipped = append(skipped, r.name)
			continue
		}
		db.books = append(db.books, &b)
	}
	db.rebuild()

	if len(skipped) > 0 {
		return &SkippedRecordsError{Dir: db.store.dir, Files: skipped}
	}
	return nil
}

// UpdateBookInDb saves the reading position of a book, adding the book to the
// library, with the details from bookInfo, if it is not there yet. bookInfo is
// not used for a book that is already in the library.
//
// pos is the line the book is left at, counted from 0, and length the number
// of its lines. A book whose position is its last line is completed: the time
// this is first seen is saved as Completed, whether the record is new, has
// just reached that line, or was saved at that line earlier without the time.
// Once set, Completed is never changed. Both times are saved in UTC.
//
// If the record cannot be written, the error is returned and the library in
// memory is left as it was, so it never shows progress that was not saved.
func (db *FileDb) UpdateBookInDb(bookPath string, pos, length int, bookInfo *common.BookRecord) error {
	now := db.now().UTC().Format(time.RFC3339)
	atEnd := common.LastLine(pos, length)

	book, found := db.byPath[bookPath]
	if found {
		completeNow := atEnd && book.Completed == ""
		if book.LineLast == pos && book.LineTotal == length && !completeNow {
			return nil
		}

		// Change a copy: the record in memory is replaced only after the copy
		// is on disk.
		updated := *book
		updated.LineLast = pos
		updated.LineTotal = length
		if completeNow {
			updated.Completed = now
		}

		if err := db.store.write(updated.Id, &updated); err != nil {
			return fmt.Errorf("cannot save the progress of %s: %w", bookPath, err)
		}
		*book = updated
	} else {
		if bookInfo == nil {
			return fmt.Errorf("cannot add %s to the library: no book details", bookPath)
		}

		book = &common.BookRecord{}
		book.Id = newID()
		book.Title = bookInfo.Title
		book.FirstName = bookInfo.FirstName
		book.LastName = bookInfo.LastName
		book.Sequence = bookInfo.Sequence
		book.Language = bookInfo.Language
		book.Genre = bookInfo.Genre
		book.FilePath = bookPath
		book.Added = now
		book.LineLast = pos
		book.LineTotal = length
		if atEnd {
			book.Completed = now
		}

		if err := db.store.write(book.Id, book); err != nil {
			return fmt.Errorf("cannot add %s to the library: %w", bookPath, err)
		}
		db.books = append(db.books, book)
	}

	// The change can move the book in the sort order, or in or out of the
	// filtered view.
	db.rebuild()
	return nil
}

// rebuild derives the path index and the filtered, sorted view from books.
func (db *FileDb) rebuild() {
	db.byPath = make(map[string]*common.BookRecord, len(db.books))
	for _, b := range db.books {
		db.byPath[b.FilePath] = b
	}

	db.view = db.bookFilter()
	db.bookArraySort()

	// Callers get copies, so they cannot change the library through them, and
	// a new slice every time, so one they still hold is not changed under them.
	db.filtered = make([]common.BookRecord, 0, len(db.view))
	for _, b := range db.view {
		db.filtered = append(db.filtered, *b)
	}
}

// bookFilter returns the books that match the current filter.
func (db *FileDb) bookFilter() []*common.BookRecord {
	list := make([]*common.BookRecord, 0)

	if len(db.books) == 0 {
		return list
	}

	flt := strings.ToLower(db.filter)
	for _, b := range db.books {
		if db.filter == "" {
			list = append(list, b)
		} else {
			if strings.Contains(strings.ToLower(b.FirstName), flt) ||
				strings.Contains(strings.ToLower(b.LastName), flt) ||
				strings.Contains(strings.ToLower(b.Title), flt) ||
				strings.Contains(strings.ToLower(b.FilePath), flt) ||
				strings.Contains(strings.ToLower(b.Sequence), flt) ||
				strings.Contains(strings.ToLower(b.Genre), flt) {
				list = append(list, b)
			}
		}
	}

	return list
}

// compareByAuthorTitleSequence is the default book order: by the author's
// last and first name, then the title, then the sequence, compared with the
// collator. Books that are equal in all four that way, such as two that
// differ only in letter case, are ordered by the bytes of the same four, so
// their order does not depend on the order the records were loaded in. It
// reports whether b1 must be placed before b2 for the given direction.
func (db *FileDb) compareByAuthorTitleSequence(b1, b2 *common.BookRecord, asc bool) bool {
	pairs := [][2]string{
		{b1.LastName, b2.LastName},
		{b1.FirstName, b2.FirstName},
		{b1.Title, b2.Title},
		{b1.Sequence, b2.Sequence},
	}

	for _, compare := range []func(s1, s2 string) int{db.collator.CompareString, strings.Compare} {
		for _, p := range pairs {
			if c := compare(p[0], p[1]); c != 0 {
				return (c < 0) == asc
			}
		}
	}

	return false
}

// percentRead returns how much of a book is read, from 0 to 100: the number
// the "Done" column shows, so sorting by it gives the order of that column.
func percentRead(b *common.BookRecord) int {
	return common.PercentRead(b.LineLast, b.LineTotal)
}

// compareByField compares two books by the field of a sort mode. It returns
// a negative number, zero or a positive number, like strings.Compare. Texts
// are compared with the collator. Sorting by author, and any unknown mode,
// has no field of its own and returns zero.
func (db *FileDb) compareByField(b1, b2 *common.BookRecord, field string) int {
	switch field {
	case common.FIELD_GENRE:
		return db.collator.CompareString(b1.Genre, b2.Genre)
	case common.FIELD_TITLE:
		return db.collator.CompareString(b1.Title, b2.Title)
	case common.FIELD_ADDED:
		return compareTimes(b1.Added, b2.Added)
	case common.FIELD_COMPLETED:
		return compareTimes(b1.Completed, b2.Completed)
	case common.FIELD_PERCENT:
		return percentRead(b1) - percentRead(b2)
	case common.FIELD_SEQUENCE:
		// Sequence is the name of the series. The number of the book in the
		// series is not stored, so there is nothing numeric to order by.
		return db.collator.CompareString(b1.Sequence, b2.Sequence)
	case common.FIELD_FILEPATH:
		return db.collator.CompareString(b1.FilePath, b2.FilePath)
	}

	return 0
}

// compareTimes compares two saved times by when they were, whatever zone
// offset they were saved with: records of earlier versions have the local
// offset. A time that is empty or cannot be read comes before every time
// that can; two such times are compared as text.
func compareTimes(t1, t2 string) int {
	time1, err1 := time.Parse(time.RFC3339, t1)
	time2, err2 := time.Parse(time.RFC3339, t2)
	switch {
	case err1 == nil && err2 == nil:
		return time1.Compare(time2)
	case err1 == nil:
		return 1
	case err2 == nil:
		return -1
	}

	return strings.Compare(t1, t2)
}

// bookArraySort sorts the view by the current sort mode. Books that are equal
// in that mode are put in the default order.
func (db *FileDb) bookArraySort() {
	sort.SliceStable(db.view, func(i, j int) bool {
		b1, b2 := db.view[i], db.view[j]
		if c := db.compareByField(b1, b2, db.sortMode); c != 0 {
			return (c < 0) == db.sortAsc
		}

		return db.compareByAuthorTitleSequence(b1, b2, db.sortAsc)
	})
}

func (db *FileDb) SetFilter(filter string) {
	if filter == db.filter {
		return
	}

	db.filter = filter
	db.rebuild()
}

func (db *FileDb) Filter() string {
	return db.filter
}

// FilteredBooks returns the books that match the filter, in sort order. The
// result is a snapshot: a change to the library replaces it and leaves a
// slice returned earlier as it was.
func (db *FileDb) FilteredBooks() []common.BookRecord {
	return db.filtered
}

// DeleteBookByIndex deletes a book by its index in FilteredBooks. An index
// outside the list deletes nothing and is not an error.
//
// If the record cannot be removed from disk, the error is returned and the
// book stays in the library. A record that is already gone from disk is not
// an error: the book is dropped from memory as asked.
func (db *FileDb) DeleteBookByIndex(index int) error {
	if index < 0 || index >= len(db.view) {
		return nil
	}

	book := db.view[index]
	if err := db.store.remove(book.Id); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("cannot remove '%s' from the library: %w", book.Title, err)
	}

	for i, b := range db.books {
		if b == book {
			db.books = append(db.books[:i], db.books[i+1:]...)
			break
		}
	}
	db.rebuild()
	return nil
}

func (db *FileDb) SetSortMode(field string, asc bool) {
	if field != db.sortMode || asc != db.sortAsc {
		db.sortMode = field
		db.sortAsc = asc
		db.rebuild()
	}
}

// SortMode returns the field the books are sorted by and whether the order
// is ascending, as set with SetSortMode.
func (db *FileDb) SortMode() (field string, asc bool) {
	return db.sortMode, db.sortAsc
}

func (db *FileDb) BookByFilePath(filePath string) (common.BookRecord, bool) {
	b, found := db.byPath[filePath]
	if !found {
		return common.BookRecord{}, false
	}
	return *b, true
}

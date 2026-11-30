package db

import (
	"encoding/json"
	"fmt"
	"github.com/harleypig/termfb2/internal/common"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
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
}

func InitDb(dbPath string) *FileDb {
	db := new(FileDb)
	db.sortMode = common.FIELD_AUTHOR
	db.sortAsc = true
	db.store = &jsonStore{dir: filepath.Join(dbPath, common.DBFILE, common.DBCOLLECTION)}

	db.ReadDatabase()

	return db
}

func (db *FileDb) ReadDatabase() {
	records, err := db.store.readAll()
	if err != nil {
		return
	}

	db.books = make([]*common.BookRecord, 0, len(records))
	for _, r := range records {
		b := common.BookRecord{}
		if err := json.Unmarshal(r, &b); err != nil {
			fmt.Printf("Failed to parse book list: %v\n", err)
			os.Exit(1)
		}
		db.books = append(db.books, &b)
	}
	db.rebuild()
}

func (db *FileDb) UpdateBookInDb(bookPath string, pos, length int, bookInfo *common.BookRecord) {
	book, found := db.byPath[bookPath]
	if found {
		if book.LineLast == pos && book.LineTotal == length {
			return
		}

		book.LineLast = pos
		book.LineTotal = length
		if pos+1 == length && book.Completed == "" {
			t := time.Now()
			book.Completed = t.Format(time.RFC3339)
		}
	} else {
		book = &common.BookRecord{}
		book.Id = newID()
		book.Title = bookInfo.Title
		book.FirstName = bookInfo.FirstName
		book.LastName = bookInfo.LastName
		book.Sequence = bookInfo.Sequence
		book.Language = bookInfo.Language
		book.Genre = bookInfo.Genre
		book.FilePath = bookPath
		t := time.Now()
		book.Added = t.Format(time.RFC3339)
		book.LineLast = pos
		book.LineTotal = length
		db.books = append(db.books, book)
	}

	db.store.write(book.Id, book)
	// The change can move the book in the sort order, or in or out of the
	// filtered view.
	db.rebuild()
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
// last and first name, then the title, then the sequence. It reports whether
// b1 must be placed before b2 for the given direction.
func compareByAuthorTitleSequence(b1, b2 *common.BookRecord, asc bool) bool {
	for _, c := range []int{
		strings.Compare(b1.LastName, b2.LastName),
		strings.Compare(b1.FirstName, b2.FirstName),
		strings.Compare(b1.Title, b2.Title),
		strings.Compare(b1.Sequence, b2.Sequence),
	} {
		if c != 0 {
			return (c < 0) == asc
		}
	}

	return false
}

// percentRead returns how much of a book is read, from 0 to 100.
func percentRead(b *common.BookRecord) int {
	if b.LineTotal == 0 {
		return 0
	}

	return b.LineLast * 100 / b.LineTotal
}

// compareByField compares two books by the field of a sort mode. It returns
// a negative number, zero or a positive number, like strings.Compare. Sorting
// by author, and any unknown mode, has no field of its own and returns zero.
func compareByField(b1, b2 *common.BookRecord, field string) int {
	switch field {
	case common.FIELD_GENRE:
		return strings.Compare(b1.Genre, b2.Genre)
	case common.FIELD_TITLE:
		return strings.Compare(b1.Title, b2.Title)
	case common.FIELD_ADDED:
		return strings.Compare(b1.Added, b2.Added)
	case common.FIELD_COMPLETED:
		return strings.Compare(b1.Completed, b2.Completed)
	case common.FIELD_PERCENT:
		return percentRead(b1) - percentRead(b2)
	case common.FIELD_SEQUENCE:
		// Sequence is the name of the series. The number of the book in the
		// series is not stored, so there is nothing numeric to order by.
		return strings.Compare(b1.Sequence, b2.Sequence)
	case common.FIELD_FILEPATH:
		return strings.Compare(b1.FilePath, b2.FilePath)
	}

	return 0
}

// bookArraySort sorts the view by the current sort mode. Books that are equal
// in that mode are put in the default order.
func (db *FileDb) bookArraySort() {
	sort.SliceStable(db.view, func(i, j int) bool {
		b1, b2 := db.view[i], db.view[j]
		if c := compareByField(b1, b2, db.sortMode); c != 0 {
			return (c < 0) == db.sortAsc
		}

		return compareByAuthorTitleSequence(b1, b2, db.sortAsc)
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

// DeleteBookByIndex deletes a book by its index in FilteredBooks.
func (db *FileDb) DeleteBookByIndex(index int) {
	if index < 0 || index >= len(db.view) {
		return
	}

	book := db.view[index]
	db.store.remove(book.Id)

	for i, b := range db.books {
		if b == book {
			db.books = append(db.books[:i], db.books[i+1:]...)
			break
		}
	}
	db.rebuild()
}

func (db *FileDb) SetSortMode(field string, asc bool) {
	if field != db.sortMode || asc != db.sortAsc {
		db.sortMode = field
		db.sortAsc = asc
		db.rebuild()
	}
}

func (db *FileDb) BookByFilePath(filePath string) (common.BookRecord, bool) {
	b, found := db.byPath[filePath]
	if !found {
		return common.BookRecord{}, false
	}
	return *b, true
}

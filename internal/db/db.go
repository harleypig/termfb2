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

type FileDb struct {
	store *jsonStore

	bookMap      map[string]common.BookRecord
	bookList     []common.BookRecord
	bookFiltered []common.BookRecord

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

	db.bookMap = make(map[string]common.BookRecord, 0)
	db.bookList = make([]common.BookRecord, 0)
	db.bookFiltered = make([]common.BookRecord, 0)
	for _, r := range records {
		b := common.BookRecord{}
		if err := json.Unmarshal(r, &b); err != nil {
			fmt.Printf("Failed to parse book list: %v\n", err)
			os.Exit(1)
		}
		db.bookMap[b.FilePath] = b
		db.bookList = append(db.bookList, b)
		db.bookFiltered = append(db.bookFiltered, b)
	}
	db.bookArraySort()
}

func (db *FileDb) UpdateBookInDb(bookPath string, pos, length int, bookInfo *common.BookRecord) {
	book, found := db.bookMap[bookPath]
	if found {
		if book.LineLast != pos || book.LineTotal != length {
			book.LineLast = pos
			book.LineTotal = length
			if pos+1 == length && book.Completed == "" {
				t := time.Now()
				book.Completed = t.Format(time.RFC3339)
			}
			db.store.write(book.Id, &book)
		}
	} else {
		var book common.BookRecord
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
		if db.bookMap == nil {
			db.bookMap = make(map[string]common.BookRecord, 0)
		}
		db.bookMap[book.FilePath] = book
		db.store.write(book.Id, &book)
	}
}

func (db *FileDb) bookFilter() []common.BookRecord {
	list := make([]common.BookRecord, 0)

	if len(db.bookList) == 0 {
		return list
	}

	flt := strings.ToLower(db.filter)
	for _, b := range db.bookList {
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

// bookArraySort sorts the filtered list by the current sort mode. Books that
// are equal in that mode are put in the default order.
func (db *FileDb) bookArraySort() {
	sort.SliceStable(db.bookFiltered, func(i, j int) bool {
		b1, b2 := &db.bookFiltered[i], &db.bookFiltered[j]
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
	db.bookFiltered = db.bookFilter()
	db.bookArraySort()
}

func (db *FileDb) Filter() string {
	return db.filter
}

func (db *FileDb) FilteredBooks() []common.BookRecord {
	return db.bookFiltered
}

func (db *FileDb) DeleteBookByIndex(index int) {
	if index < 0 || index >= len(db.bookFiltered) {
		return
	}

	book := db.bookFiltered[index]
	db.store.remove(book.Id)
	if index == len(db.bookFiltered)-1 {
		db.bookFiltered = db.bookFiltered[:index]
	} else {
		db.bookFiltered = append(db.bookFiltered[:index], db.bookFiltered[index+1:]...)
	}

	ind := -1
	for i, b := range db.bookList {
		if b.Id == book.Id {
			ind = i
			break
		}
	}
	if ind != -1 {
		if ind == len(db.bookList)-1 {
			db.bookList = db.bookList[:ind]
		} else {
			db.bookList = append(db.bookList[:ind], db.bookList[ind+1:]...)
		}
	}
}

func (db *FileDb) SetSortMode(field string, asc bool) {
	if field != db.sortMode || asc != db.sortAsc {
		db.sortMode = field
		db.sortAsc = asc

		if len(db.bookFiltered) > 0 {
			db.bookArraySort()
		}
	}
}

func (db *FileDb) BookByFilePath(filePath string) (common.BookRecord, bool) {
	b, found := db.bookMap[filePath]
	return b, found
}

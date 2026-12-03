package db

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/harleypig/termreader/internal/common"
	"io/fs"
	"math/bits"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"golang.org/x/text/cases"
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

// SaveBookPlace saves the reading position of a book, adding the book to the
// library, with the details from bookInfo, if it is not there yet. Of a book
// that is already in the library, only the number of the book in its series
// is taken from bookInfo, and only if the series is the one of the record:
// so a record written before the number was kept gets it when its book is
// next opened. bookInfo may be nil for such a book.
//
// pos is the line the book is left at, counted from 0, and length the number
// of its lines; place is the same place at every width
// (common.BookRecord.Place). A record of an earlier version, which has no
// place, gets it the next time it is written: when the line, the number of
// lines or anything else it keeps changes. Saved at the line it has, with
// nothing else to change, it is not written, as before.
//
// lastShown tells that the reader showed the last line of the book: the
// record keeps it (common.BookRecord.AtEnd) when that line is below pos,
// and the book is read to its end. completed tells that the book
// is completed; a book whose position is its last line is completed too.
// The time this is first seen is saved as Completed, whether the record is
// new, has just been completed, or was saved at the end earlier without the
// time. Once set, Completed is never changed. Both times are saved in UTC.
//
// The place has the size and the time of the file of the book
// (common.Place.FileSize, FileTime): a record whose place has other ones is
// written, and is of that file from then on (common.BookRecord.FileChanged
// is cleared).
//
// If the record cannot be written, the error is returned and the library in
// memory is left as it was, so it never shows progress that was not saved.
func (db *FileDb) SaveBookPlace(bookPath string, pos, length int, place common.Place, lastShown, completed bool, bookInfo *common.BookRecord) error {
	now := db.now().UTC().Format(time.RFC3339)
	completed = completed || common.LastLine(pos, length)
	// A record at its last line is at its end without the field, as the
	// records of earlier versions are, so it is not written again for it.
	atEnd := lastShown && !common.LastLine(pos, length)

	book, found := db.byPath[bookPath]
	if found {
		completeNow := completed && book.Completed == ""
		newNumber := bookInfo != nil && bookInfo.Sequence == book.Sequence &&
			bookInfo.SequenceNumber != book.SequenceNumber
		// A place saved before marks and the file of the book were kept is
		// the same without them, so that opening its book does not write the
		// record only for those; unless the file has changed since, which the
		// place has to say from now on.
		samePlace := !book.FileChanged && (book.Place == nil ||
			!book.Place.Stamped() && book.Place.Paragraph == place.Paragraph && book.Place.Offset == place.Offset)
		if book.Place != nil && book.Place.Stamped() {
			samePlace = *book.Place == place
		}
		if book.LineLast == pos && book.LineTotal == length && samePlace && book.AtEnd == atEnd && !completeNow && !newNumber {
			return nil
		}

		// Change a copy: the record in memory is replaced only after the copy
		// is on disk.
		updated := *book
		updated.LineLast = pos
		updated.LineTotal = length
		updated.Place = &place
		updated.AtEnd = atEnd
		updated.FileChanged = false
		if completeNow {
			updated.Completed = now
		}
		if newNumber {
			updated.SequenceNumber = bookInfo.SequenceNumber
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
		book.SequenceNumber = bookInfo.SequenceNumber
		book.Language = bookInfo.Language
		book.Genre = bookInfo.Genre
		book.FilePath = bookPath
		book.Added = now
		book.LineLast = pos
		book.LineTotal = length
		book.Place = &place
		book.AtEnd = atEnd
		if completed {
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
		db.filtered = append(db.filtered, recordCopy(b))
	}
}

// bookFilter returns the books that match the current filter.
func (db *FileDb) bookFilter() []*common.BookRecord {
	list := make([]*common.BookRecord, 0)

	if len(db.books) == 0 {
		return list
	}

	// Letter case is folded fully, so that ß matches SS. A Caser keeps
	// state, so this one is the filter's own.
	fold := cases.Fold()
	flt := fold.String(db.filter)
	for _, b := range db.books {
		if db.filter == "" {
			list = append(list, b)
		} else {
			if strings.Contains(fold.String(b.FirstName), flt) ||
				strings.Contains(fold.String(b.LastName), flt) ||
				strings.Contains(fold.String(b.Title), flt) ||
				strings.Contains(fold.String(b.FilePath), flt) ||
				strings.Contains(fold.String(b.SequenceText()), flt) ||
				strings.Contains(fold.String(b.Genre), flt) {
				list = append(list, b)
			}
		}
	}

	return list
}

// compareByAuthorTitleSequence is the default book order: by the author's
// last and first name, then the title, then the sequence, compared with the
// collator, and then the number in the sequence (see compareSequenceNumbers).
// Books that are equal in all five that way, such as two that differ only in
// letter case, are ordered by the bytes of the same five, so their order
// does not depend on the order the records were loaded in. It reports
// whether b1 must be placed before b2 for the given direction.
func (db *FileDb) compareByAuthorTitleSequence(b1, b2 *common.BookRecord, asc bool) bool {
	pairs := [][2]string{
		{b1.LastName, b2.LastName},
		{b1.FirstName, b2.FirstName},
		{b1.Title, b2.Title},
		{b1.Sequence, b2.Sequence},
	}

	passes := []struct{ text, number func(s1, s2 string) int }{
		{db.collator.CompareString, compareSequenceNumbers},
		{strings.Compare, strings.Compare},
	}
	for _, pass := range passes {
		for _, p := range pairs {
			if c := pass.text(p[0], p[1]); c != 0 {
				return (c < 0) == asc
			}
		}
		if c := pass.number(b1.SequenceNumber, b2.SequenceNumber); c != 0 {
			return (c < 0) == asc
		}
	}

	return false
}

// compareSequenceNumbers compares the numbers of two books in a series, like
// strings.Compare. A number such as "2" or "1.5" is compared by its value,
// so 2 comes before 10 and "2" and "2.0" are equal. No number comes before
// every number: the books of a series that have none are usually the ones
// outside its order, such as a companion book, and a record written before
// the number was kept has none until its book is opened again. A number that
// is not a decimal number, such as "II" or the "2.2.1" EPUB 3 allows, cannot
// be placed among them and comes after them; two such are compared as text.
func compareSequenceNumbers(n1, n2 string) int {
	kind := func(n string) int {
		if n == "" {
			return 0
		}
		if _, _, ok := splitDecimal(n); ok {
			return 1
		}
		return 2
	}

	k1, k2 := kind(n1), kind(n2)
	if k1 != k2 {
		return k1 - k2
	}
	if k1 != 1 {
		return strings.Compare(n1, n2)
	}

	whole1, frac1, _ := splitDecimal(n1)
	whole2, frac2, _ := splitDecimal(n2)
	if len(whole1) != len(whole2) {
		return len(whole1) - len(whole2)
	}
	if c := strings.Compare(whole1, whole2); c != 0 {
		return c
	}

	return strings.Compare(frac1, frac2)
}

// splitDecimal splits a decimal number of digits, with or without a point
// and more digits after it, into the digits before the point without the
// zeros they begin with and the digits after it without the zeros they end
// with. So the parts of two numbers compare as the numbers do, however long
// they are: the whole parts by length and then as text, the fractions as
// text. ok is false if n is not such a number.
func splitDecimal(n string) (whole, frac string, ok bool) {
	whole, frac, point := strings.Cut(n, ".")
	allDigits := func(s string) bool {
		for _, c := range s {
			if c < '0' || c > '9' {
				return false
			}
		}
		return s != ""
	}
	if !allDigits(whole) || (point && !allDigits(frac)) {
		return "", "", false
	}

	return strings.TrimLeft(whole, "0"), strings.TrimRight(frac, "0"), true
}

// percentRead returns how much of a book is read, from 0 to 100
// (common.BookRecord.Percent): the number the "Done" column shows, so sorting
// by it gives the order of that column.
func percentRead(b *common.BookRecord) int {
	return b.Percent()
}

// compareByField compares two books by the field of a sort mode. It returns
// a negative number, zero or a positive number, like strings.Compare. Texts
// are compared with the collator. Sorting by author, and any unknown mode,
// has no field of its own and returns zero.
func (db *FileDb) compareByField(b1, b2 *common.BookRecord, field string) int {
	switch field {
	case common.FIELD_GENRE:
		return db.collator.CompareString(b1.Genre, b2.Genre)
	case common.FIELD_LANGUAGE:
		return db.collator.CompareString(b1.Language, b2.Language)
	case common.FIELD_TITLE:
		return db.collator.CompareString(b1.Title, b2.Title)
	case common.FIELD_ADDED:
		return compareTimes(b1.Added, b2.Added)
	case common.FIELD_COMPLETED:
		return compareTimes(b1.Completed, b2.Completed)
	case common.FIELD_PERCENT:
		return percentRead(b1) - percentRead(b2)
	case common.FIELD_SEQUENCE:
		// by the name of the series, and in one series by the number
		if c := db.collator.CompareString(b1.Sequence, b2.Sequence); c != 0 {
			return c
		}
		return compareSequenceNumbers(b1.SequenceNumber, b2.SequenceNumber)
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

// Books returns every book of the library, whatever the filter, in the order
// the records were loaded or added. Like FilteredBooks it is a snapshot.
func (db *FileDb) Books() []common.BookRecord {
	books := make([]common.BookRecord, 0, len(db.books))
	for _, b := range db.books {
		books = append(books, recordCopy(b))
	}
	return books
}

// MergeBooks makes one record of the records under paths, which are all of
// one book, and keeps it under newPath. It is for the records that earlier
// versions saved for one book under one or several spellings of its name
// other than newPath: with one path it changes the path of that record and
// nothing else.
//
// The merged record is the one with the furthest progress, as a share of
// its lines, with its details and its position. To that it gets the
// earliest Added, the earliest Completed of any of them, and the series
// name and number of the first record that has a number, or else a name.
// It keeps the ID of the record under newPath if there is one (of several
// under it, the one loaded or added last, which byPath holds), or else of
// the record with the furthest progress.
//
// newPath must be one of paths or have no record. It is an error if a path
// has no record. The merged record is written first and the others are
// removed after; if the write fails nothing is changed. If a removal fails,
// the error is returned and that record stays in the library, beside the
// merged one.
func (db *FileDb) MergeBooks(paths []string, newPath string) error {
	what := "cannot merge the library records of " + newPath
	if len(paths) == 1 {
		what = "cannot move the library record of " + paths[0] + " to " + newPath
	}

	// Every record under a path, in the order of paths: two records can have
	// one path (a reader and -add at the same time), and the index of the
	// paths has only one of them.
	books := make([]*common.BookRecord, 0, len(paths))
	for i, p := range paths {
		if _, found := db.byPath[p]; !found {
			return fmt.Errorf("%s: %s is not in the library", what, p)
		}
		if slices.Contains(paths[:i], p) {
			continue
		}
		for _, b := range db.books {
			if b.FilePath == p {
				books = append(books, b)
			}
		}
	}
	if len(books) == 0 {
		return nil
	}

	kept := books[0]
	for _, b := range books[1:] {
		if furtherRead(b, kept) {
			kept = b
		}
	}
	// The merged record is written over the record that is under newPath
	// already, if there is one, so that no two records ever have that path.
	target := kept
	if b, taken := db.byPath[newPath]; taken {
		if !slices.Contains(books, b) {
			return fmt.Errorf("%s: it has another record already", what)
		}
		target = b
	}
	merged := *kept
	merged.Id = target.Id
	merged.FilePath = newPath
	for _, b := range books {
		if earlierTime(b.Added, merged.Added) {
			merged.Added = b.Added
		}
		if earlierTime(b.Completed, merged.Completed) {
			merged.Completed = b.Completed
		}
	}
	series := slices.IndexFunc(books, func(b *common.BookRecord) bool {
		return b.Sequence != "" && b.SequenceNumber != ""
	})
	if series < 0 {
		series = slices.IndexFunc(books, func(b *common.BookRecord) bool { return b.Sequence != "" })
	}
	if series >= 0 {
		merged.Sequence, merged.SequenceNumber = books[series].Sequence, books[series].SequenceNumber
	}

	if err := db.store.write(merged.Id, &merged); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	*target = merged

	var removeErr error
	for _, b := range books {
		if b == target {
			continue
		}
		if err := db.store.remove(b.Id); err != nil && !errors.Is(err, fs.ErrNotExist) {
			removeErr = fmt.Errorf("cannot remove a second library record of %s: %w", newPath, err)
			continue
		}
		db.books = slices.DeleteFunc(db.books, func(x *common.BookRecord) bool { return x == b })
	}

	// The path is a column of the list: the book can move in the sort order,
	// or in or out of the filtered view.
	db.rebuild()
	return removeErr
}

// NoteBookFile tells the library the size and the time of the file of the
// book of the record with this FilePath, as it is now, and returns whether
// the file has changed since the place of the record was saved; it is kept
// in the record in memory (common.BookRecord.FileChanged) and changes the
// order of a list sorted by how much is read. It is false for a path the
// library does not have.
//
// A place that has the size and the time of the file is compared with
// them. A record of an earlier version has none: its file has changed if it
// is newer than the record, which is written whenever its place is saved.
func (db *FileDb) NoteBookFile(filePath string, size int64, modTime time.Time) bool {
	book, found := db.byPath[filePath]
	if !found {
		return false
	}

	var changed bool
	if book.Place != nil && book.Place.Stamped() {
		nowSize, nowTime := size, modTime.UTC().Format(time.RFC3339Nano)
		changed = nowSize != book.Place.FileSize || nowTime != book.Place.FileTime
	} else if info, err := os.Stat(filepath.Join(db.store.dir, book.Id+recordExt)); err == nil {
		changed = modTime.After(info.ModTime())
	}

	if changed != book.FileChanged {
		book.FileChanged = changed
		db.rebuild()
	}
	return changed
}

// furtherRead tells whether b1 is read further than b2, as a share of its
// lines: the line it is at of the last line. A record at its end
// (common.BookRecord.AtEnd) or at its last line is read to the end, and one
// without a number of lines is not read. A record whose book file has
// changed since (common.BookRecord.FileChanged) is never read to the end:
// it is at the line before the last at the most. The
// shares are compared in 128 bits, so that no product overflows.
func furtherRead(b1, b2 *common.BookRecord) bool {
	share := func(b *common.BookRecord) (line, of uint64) {
		switch {
		case b.FileChanged && b.LineTotal > 1 && b.LineLast > 0:
			return uint64(min(b.LineLast, b.LineTotal-2)), uint64(b.LineTotal - 1)
		case b.FileChanged:
			return 0, 1
		case b.AtEnd && b.LineTotal > 0, common.LastLine(b.LineLast, b.LineTotal):
			return 1, 1
		case b.LineTotal <= 0 || b.LineLast <= 0:
			return 0, 1
		}
		return uint64(b.LineLast), uint64(b.LineTotal - 1)
	}
	line1, of1 := share(b1)
	line2, of2 := share(b2)

	hi1, lo1 := bits.Mul64(line1, of2)
	hi2, lo2 := bits.Mul64(line2, of1)
	return hi1 > hi2 || hi1 == hi2 && lo1 > lo2
}

// earlierTime tells whether the saved time t is earlier than than. An empty
// t is never earlier, and an empty than is later than any t that is not. A
// time that can be read is earlier than one that cannot.
func earlierTime(t, than string) bool {
	if t == "" || than == "" {
		return t != ""
	}

	_, err1 := time.Parse(time.RFC3339, t)
	_, err2 := time.Parse(time.RFC3339, than)
	if (err1 == nil) != (err2 == nil) {
		return err1 == nil
	}
	return compareTimes(t, than) < 0
}

// DeleteBookByIndex deletes a book by its index in FilteredBooks. An index
// outside the list deletes nothing and is not an error.
//
// If the record cannot be removed from disk, the error is returned and the
// book stays in the library. A record that is already gone from disk is not
// an error: the book is dropped from memory as asked.
//
// The book that is open in the reader is deleted like any other: the
// library does not know which book that is. The session does, and refuses
// it before it calls this (app.Session.RemoveAskedBook).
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
	return recordCopy(b), true
}

// recordCopy returns a copy of a record of the library that shares nothing
// with it, its place included, so that a caller cannot change the library
// through it.
func recordCopy(b *common.BookRecord) common.BookRecord {
	c := *b
	if b.Place != nil {
		place := *b.Place
		c.Place = &place
	}
	return c
}

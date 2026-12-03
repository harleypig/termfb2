package common

import (
	"io/fs"
	"time"
)

type BookRecord struct {
	// internal
	FilePath  string
	Id        string
	Added     string
	Completed string
	LineLast  int
	LineTotal int
	// Place is where the book is read, the same at every width (see
	// Place): the text at the top of the reader that LineLast is the line
	// of at the width the book was read at. A record written before the
	// place was kept has none, and its book is opened by LineLast and
	// LineTotal then; it gets one when that book's place is next saved.
	Place *Place `json:",omitempty"`
	// AtEnd is set when the book was saved with its last line on the
	// screen, below the line at the top (LineLast): the book is read to its
	// end (see Percent), whether or not it is Completed. It is not written
	// when it is not set, so that the records of books that are not at their
	// end keep the fields records had before.
	AtEnd bool `json:",omitempty"`
	// FileChanged tells that the file of the book is not the one the place
	// was saved in (see Place): it was made again since, perhaps with more
	// text. It is known only while the program runs and is never saved; the
	// record is not read to its end then (Percent), until the book is opened
	// and its place saved again.
	FileChanged bool `json:"-"`
	// from FB2
	FirstName string
	LastName  string
	Title     string
	Sequence  string
	// SequenceNumber is the number of the book in Sequence, as the book
	// gives it. It is empty if the book gives none, and in a record written
	// before the number was kept, until the book is opened again. An empty
	// one is not written, so that a record of a book without a number keeps
	// the fields records had before.
	SequenceNumber string `json:",omitempty"`
	Language       string
	Genre          string

	// _ makes == on a record a compile error: with Place a pointer it
	// compares where two places are, not what they hold.
	_ [0]func()
}

// Place is a place in a book that means the same text at every width:
// which line of the book as it was read (a paragraph, a line of a title,
// and so on), counted from 0, and which character of it, counted in
// characters (runes) from 0. LineLast and LineTotal of a record, and the
// line and the number of lines of the last file, say where a book was read
// only at the width it was read at.
//
// Mark is a fingerprint of the text the place is in and of its neighbours,
// which keeps the place on that text when the file of the book is made
// again with more or other text; empty in a place saved before marks were
// kept, and while the place is not saved. It is not written when it is
// empty.
//
// FileSize and FileTime are the size of the file of the book in bytes and
// the time it was last changed (RFC 3339 with nanoseconds, in UTC; see
// FileStamp) when the place was saved, so that a file that has been made
// again since is known. Both are empty in a place saved before they were
// kept, and while the place is not saved. They are not written when they
// are empty.
type Place struct {
	Paragraph int
	Offset    int
	Mark      string `json:",omitempty"`
	FileSize  int64  `json:",omitempty"`
	FileTime  string `json:",omitempty"`
}

// FileStamp returns the size and the time of a file as a place keeps them
// (Place.FileSize, Place.FileTime).
func FileStamp(info fs.FileInfo) (size int64, modTime string) {
	return info.Size(), info.ModTime().UTC().Format(time.RFC3339Nano)
}

// Stamped tells whether the place has the size and the time of the file of
// its book.
func (p Place) Stamped() bool {
	return p.FileTime != ""
}

// SequenceText returns the series of the book as the library shows it: the
// name and the number, as "Foundation #2", or the name alone if there is no
// number.
func (b BookRecord) SequenceText() string {
	if b.Sequence == "" || b.SequenceNumber == "" {
		return b.Sequence
	}

	return b.Sequence + " #" + b.SequenceNumber
}

// Percent returns how much of the book is read, from 0 to 100: 100 for a
// record saved at the end of its book (AtEnd), else PercentRead of its line
// and number of lines. The "Done" column of the library and its order use
// it.
//
// A book whose file has changed since (FileChanged) is not read to its end,
// whatever was saved: "read to the end" was of the file as it was. It is
// PercentRead, and 99 at the most.
func (b BookRecord) Percent() int {
	if b.FileChanged {
		return min(PercentRead(b.LineLast, b.LineTotal), 99)
	}
	if b.AtEnd && b.LineTotal > 0 {
		return 100
	}
	return PercentRead(b.LineLast, b.LineTotal)
}

// BookDb is the library of books. The methods that read or write the disk
// return an error; after a failed write the library is unchanged.
type BookDb interface {
	ReadDatabase() error
	SetFilter(filter string)
	Filter() string
	FilteredBooks() []BookRecord
	Books() []BookRecord
	DeleteBookByIndex(index int) error
	SaveBookPlace(bookPath string, position, length int, place Place, lastShown, completed bool, bookInfo *BookRecord) error
	NoteBookFile(filePath string, size int64, modTime time.Time) bool
	SetSortMode(field string, asc bool)
	SortMode() (field string, asc bool)
	BookByFilePath(filePath string) (BookRecord, bool)
	MergeBooks(paths []string, newPath string) error
}

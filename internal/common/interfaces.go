package common

type BookRecord struct {
	// internal
	FilePath  string
	Id        string
	Added     string
	Completed string
	LineLast  int
	LineTotal int
	// AtEnd is set when the book was saved with its last line on the
	// screen, below the line at the top (LineLast): the book is read to its
	// end (see Percent), whether or not it is Completed. It is not written
	// when it is not set, so that the records of books that are not at their
	// end keep the fields records had before.
	AtEnd bool `json:",omitempty"`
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
func (b BookRecord) Percent() int {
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
	UpdateBookInDb(bookPath string, position, length int, atEnd bool, bookInfo *BookRecord) error
	SetSortMode(field string, asc bool)
	SortMode() (field string, asc bool)
	BookByFilePath(filePath string) (BookRecord, bool)
	MergeBooks(paths []string, newPath string) error
}

// PlaceSaver is a BookDb that tells apart, when it saves the place of a book,
// that its last line is on the screen (lastShown) and that it is completed.
// A book that fits the reader shows its last line as soon as it is opened,
// but it is completed only once a key has moved or tried to move in it.
//
// TODO: fold SaveBookPlace into BookDb, in place of UpdateBookInDb, once the
// tests that implement and call BookDb can be changed with it (issue #112).
type PlaceSaver interface {
	SaveBookPlace(bookPath string, position, length int, lastShown, completed bool, bookInfo *BookRecord) error
}

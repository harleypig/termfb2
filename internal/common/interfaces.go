package common

type BookRecord struct {
	// internal
	FilePath  string
	Id        string
	Added     string
	Completed string
	LineLast  int
	LineTotal int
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

// BookDb is the library of books. The methods that read or write the disk
// return an error; after a failed write the library is unchanged.
type BookDb interface {
	ReadDatabase() error
	SetFilter(filter string)
	Filter() string
	FilteredBooks() []BookRecord
	Books() []BookRecord
	DeleteBookByIndex(index int) error
	UpdateBookInDb(bookPath string, position, length int, bookInfo *BookRecord) error
	SetSortMode(field string, asc bool)
	SortMode() (field string, asc bool)
	BookByFilePath(filePath string) (BookRecord, bool)
	MergeBooks(paths []string, newPath string) error
}

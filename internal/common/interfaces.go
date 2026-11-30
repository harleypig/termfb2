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
	Language  string
	Genre     string
}

// BookDb is the library of books. The methods that read or write the disk
// return an error; after a failed write the library is unchanged.
type BookDb interface {
	ReadDatabase() error
	SetFilter(filter string)
	Filter() string
	FilteredBooks() []BookRecord
	DeleteBookByIndex(index int) error
	UpdateBookInDb(bookPath string, position, length int, bookInfo *BookRecord) error
	SetSortMode(field string, asc bool)
	SortMode() (field string, asc bool)
	BookByFilePath(filePath string) (BookRecord, bool)
}

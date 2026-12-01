package app

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	cf "github.com/harleypig/termfb2/internal/config"
	"github.com/harleypig/termfb2/internal/epub"
	fbutils "github.com/harleypig/termfb2/internal/fb2text"
)

// ErrNoBook is returned when there is nothing to open: no file was given on
// the command line and no last opened book is known.
var ErrNoBook = errors.New("no book to open")

// bookError describes why a book file cannot be used. The operating system
// error is kept in the chain, without the system call name in the text.
func bookError(fileName string, err error) error {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		err = pathErr.Err
	}

	return &bookOpenError{fileName: fileName, reason: err}
}

// bookOpenError is the error of bookError. It keeps the file and the reason
// apart, so that a status line can show them in another order than the
// message does (StatusText).
type bookOpenError struct {
	fileName string
	reason   error
}

func (e *bookOpenError) Error() string {
	return "cannot open book " + e.fileName + ": " + e.reason.Error()
}

func (e *bookOpenError) Unwrap() error {
	return e.reason
}

// CheckBookFile tells whether fileName can be opened as a book file: it must
// exist, be a file and be readable. It does not look at the content, so it is
// cheap enough to call before the terminal UI starts. An empty name gives
// ErrNoBook.
func CheckBookFile(fileName string) error {
	if fileName == "" {
		return ErrNoBook
	}

	stat, err := os.Stat(fileName)
	if err != nil {
		return bookError(fileName, err)
	}
	if stat.IsDir() {
		return bookError(fileName, errors.New("it is a directory"))
	}

	file, err := os.Open(fileName)
	if err != nil {
		return bookError(fileName, err)
	}
	file.Close()

	return nil
}

// Book is a book that was read from a file and is not formatted yet. Reading
// needs no terminal, so a file that is not a usable book can be reported
// before the terminal UI starts; formatting needs the width of the reader.
type Book struct {
	// FileName is the name the book was read from.
	FileName string
	// Info is the description of the book.
	Info fbutils.BookInfo

	// the text as the parser returned it, for FormatBook
	parsed []fbutils.Line
}

// The first bytes of the files that are told apart before a parser is
// chosen.
var (
	zipMagic  = []byte("PK\x03\x04")
	pdfMagic  = []byte("%PDF-")
	djvuMagic = []byte("AT&TFORM")
	// at byte 60 of a Mobipocket file, which is what Kindle books are
	mobiMagic  = []byte("BOOKMOBI")
	mobiOffset = 60
)

// UnsupportedFormatError is returned by ReadBook for a file of a known
// format that is not a book format the reader understands.
type UnsupportedFormatError struct {
	// Format names what the file is, with its article: "a PDF document".
	Format string
}

func (e *UnsupportedFormatError) Error() string {
	return "it is " + e.Format + "; termfb2 reads FB2 and EPUB books"
}

// sniff reads the beginning of a file and tells what can be told from it:
// whether it is a zip archive, and the name of its format if it is one the
// reader knows but cannot read.
func sniff(fileName string) (isZip bool, other string) {
	file, err := os.Open(fileName)
	if err != nil {
		return false, ""
	}
	defer file.Close()

	head := make([]byte, mobiOffset+len(mobiMagic))
	n, _ := io.ReadFull(file, head)
	head = head[:n]

	switch {
	case bytes.HasPrefix(head, zipMagic):
		return true, ""
	case bytes.HasPrefix(head, pdfMagic):
		return false, "a PDF document"
	case bytes.HasPrefix(head, djvuMagic):
		return false, "a DjVu document"
	case len(head) > mobiOffset && bytes.Equal(head[mobiOffset:], mobiMagic):
		return false, "a Kindle book (MOBI or AZW)"
	}
	return false, ""
}

// ReadBook reads and parses a book, FB2 or EPUB. Which of the two a file is
// is told from its content, not from its name: a zip archive that is an EPUB
// is read as one, any other file is left to the FB2 parser, which reads
// plain, zipped and gzipped FB2.
//
// A book that is damaged is still read if some text could be read: many
// books in circulation are slightly broken, and most of such a book is
// better than none. Without any text the damage is the error. A file that is
// not a book at all has no text either, and that is an error as well; a PDF,
// DjVu or Kindle file is named as what it is (*UnsupportedFormatError). An
// empty file name gives ErrNoBook.
func ReadBook(fileName string) (*Book, error) {
	if err := CheckBookFile(fileName); err != nil {
		return nil, err
	}

	isZip, other := sniff(fileName)
	if other != "" {
		return nil, bookError(fileName, &UnsupportedFormatError{Format: other})
	}

	format := "FB2"
	var info fbutils.BookInfo
	var parsed []fbutils.Line
	err := epub.ErrNotEPUB
	if isZip {
		info, parsed, err = epub.ParseBook(fileName, true)
	}
	if errors.Is(err, epub.ErrNotEPUB) {
		info, parsed, err = fbutils.ParseBook(fileName, true)
		if errors.Is(err, fbutils.ErrNoBookInArchive) {
			err = fmt.Errorf("%w and is not an EPUB book", err)
		}
	} else {
		format = "EPUB"
	}

	if err != nil {
		var damaged *fbutils.DamagedError
		if !errors.As(err, &damaged) || len(parsed) == 0 {
			return nil, bookError(fileName, err)
		}
	}
	if len(parsed) == 0 {
		return nil, bookError(fileName, fmt.Errorf("no %s text found", format))
	}

	return &Book{FileName: fileName, Info: info, parsed: parsed}, nil
}

// SetBook formats a book for the given text width and makes it the book that
// is shown. If the book cannot be formatted, an error is returned and the
// current book is left as it is.
func SetBook(conf *cf.Config, book *Book, width int) error {
	lines, err := fbutils.FormatBook(book.parsed, width, conf.Justify)
	if err != nil {
		return bookError(book.FileName, err)
	}
	if len(lines) == 0 {
		return bookError(book.FileName, errors.New("no FB2 text found"))
	}

	conf.Info = book.Info
	conf.Lines = lines

	return nil
}

// OpenBook reads a book and formats it for the given text width. If the book
// cannot be read an error is returned and the current book is left as it is.
func OpenBook(conf *cf.Config, fileName string, width int) error {
	book, err := ReadBook(fileName)
	if err != nil {
		return err
	}

	return SetBook(conf, book, width)
}

// BookLine returns the formatted line of the current book to draw. A line
// outside the book is empty.
func BookLine(conf *cf.Config, ind int) string {
	if ind < 0 || ind >= len(conf.Lines) {
		return ""
	}

	return conf.Lines[ind]
}

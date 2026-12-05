package app

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/harleypig/termreader/internal/epub"
	fbutils "github.com/harleypig/termreader/internal/fb2text"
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

	// format is "FB2" or "EPUB", as the messages about the book name it
	format string
	// the text as the parser returned it, for FormatBook
	parsed []fbutils.Line
	// damage is why the text is not all of the book; nil if it is
	damage *DamagedBookError
	// toc is the table of contents (contents.go); empty for a book that
	// has none
	toc bookContents
	// form is what is kept of the normal form of the book's styles, what
	// of them was passed over; shownAs what each of its looks is shown as;
	// and looked the marks made from it for each line, by its index, whose
	// looks differ from those of its tags (looks.go). form is nil for a book
	// read without it, and looked where no line's looks differ.
	form    *fbutils.Styles
	shownAs []formLook
	looked  [][]fbutils.Mark
}

// DamagedBookError says that a book is shown in part only: it is damaged, or
// larger than the parsers read, and the text that could be read is all the
// reader has (ReadBook). It is no failure of the program, which shows the
// book: Finish tells it so that it is still to be read after the program
// has ended, as the reader shows it where the text ends (Notice).
type DamagedBookError struct {
	// FileName is the name the book was read from.
	FileName string
	// EPUB is true for an EPUB book. Its text goes on after a document that
	// cannot be read, so what is missing may be anywhere in it; the text of
	// an FB2 book ends where the damage is.
	EPUB bool
	// Err is the cause: the error of the parser inside its
	// *fb2text.DamagedError.
	Err error
}

// describe returns what is wrong with the book, what that means for its
// text, and the cause. ending is what the text of an FB2 book does, in the
// words of the place it is told at.
//
// A book that is larger than the parsers read (fbutils.ErrTooLarge) is not
// called damaged: it is too large, and of an EPUB book the part where the
// limit was reached is named.
func (e *DamagedBookError) describe(ending string) string {
	if e.EPUB {
		ending = "a part of its text is missing"
	}
	if errors.Is(e.Err, fbutils.ErrTooLarge) {
		text := "is too large to be read whole and " + ending
		part := strings.TrimSuffix(strings.TrimSuffix(e.Err.Error(), fbutils.ErrTooLarge.Error()), ": ")
		if part != "" {
			text += ": " + part
		}
		return text
	}
	return "is damaged and " + ending + ": " + e.Err.Error()
}

func (e *DamagedBookError) Error() string {
	return "the book " + e.FileName + " " + e.describe("its text ends early")
}

func (e *DamagedBookError) Unwrap() error {
	return e.Err
}

// Notice returns what the reader shows where the text of the book ends: the
// same as the error, said of the place where it is shown.
func (e *DamagedBookError) Notice() string {
	return "The book " + e.describe("its text ends here")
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
	return "it is " + e.Format + "; termreader reads FB2 and EPUB books"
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
// better than none. The book says so then (see DamagedBookError), and the
// session tells it (issue #117). Without any text the damage is the error.
// A file that is not a book at all has no text either, and that is an error
// as well; a PDF, DjVu or Kindle file is named as what it is
// (*UnsupportedFormatError). An empty file name gives ErrNoBook.
func ReadBook(fileName string) (*Book, error) {
	return ReadBookLooks(fileName, false)
}

// ReadBookLooks is ReadBook, and with looks reads an EPUB book's normal
// form of its styles in the same pass, for the looks part of
// readerBookStyles (looks.go). An FB2 book is read as ReadBook reads it
// either way: its looks are those of its tags.
func ReadBookLooks(fileName string, looks bool) (*Book, error) {
	if err := CheckBookFile(fileName); err != nil {
		return nil, err
	}

	isZip, other := sniff(fileName)
	if other != "" {
		return nil, bookError(fileName, &notBookError{&UnsupportedFormatError{Format: other}})
	}

	format := "FB2"
	var info fbutils.BookInfo
	var parsed []fbutils.Line
	var toc []fbutils.ContentsEntry
	var form *fbutils.Styles
	err := epub.ErrNotEPUB
	switch {
	case isZip && looks:
		info, parsed, toc, form, err = epub.ParseBookContentsStyles(fileName)
	case isZip:
		info, parsed, toc, err = epub.ParseBookContents(fileName)
	}
	if errors.Is(err, epub.ErrNotEPUB) {
		info, parsed, toc, err = fbutils.ParseBookContents(fileName)
		if errors.Is(err, fbutils.ErrNoBookInArchive) {
			err = fmt.Errorf("%w and is not an EPUB book", err)
		}
	} else {
		format = "EPUB"
	}

	var damage *DamagedBookError
	if err != nil {
		var damaged *fbutils.DamagedError
		if !errors.As(err, &damaged) || len(parsed) == 0 {
			return nil, bookError(fileName, notBook(format, fileName, err))
		}
		damage = &DamagedBookError{FileName: fileName, EPUB: format == "EPUB", Err: damaged.Err}
	}
	if len(parsed) == 0 {
		return nil, bookError(fileName, notBook(format, fileName, fmt.Errorf("no %s text found", format)))
	}

	book := &Book{FileName: fileName, Info: info, format: format, parsed: parsed, damage: damage, toc: contentsOf(toc)}
	if format == "EPUB" && form != nil {
		book.setForm(form)
	}
	return book, nil
}

// notBookError marks the reason a file cannot be read as a book as one that
// says it is no book at all, rather than a book that cannot be read: adding
// a directory (AddBooks) passes over such a file without a word. The message
// and the chain are those of the reason.
type notBookError struct {
	err error
}

func (e *notBookError) Error() string {
	return e.err.Error()
}

func (e *notBookError) Unwrap() error {
	return e.err
}

// notBook returns err, the reason the file fileName read with the parser of
// format gave no text, marked as a *notBookError if nothing shows the file
// was meant to be a book. A file the EPUB parser took is one; any other
// file is one if its content says it is an FB2 book (fbutils.IsFB2),
// however early it is damaged. A picture, a text file, XML of another kind
// or an archive of something else does not.
func notBook(format, fileName string, err error) error {
	if format == "FB2" && !fbutils.IsFB2(fileName) {
		return &notBookError{err}
	}
	return err
}

// CheckRows returns the error Start would return for a book read with
// ReadBook that formats to no rows, a book of nothing but the start of a
// section, such as a cut FB2 book with a section begun and no text; nil if
// it has rows. It lets a caller refuse such a book before it sets up a
// terminal, and costs a look at each line, not a formatting.
func (s *Session) CheckRows(book *Book) error {
	if !s.hasRows(book.parsed) {
		return noRowsError(book)
	}
	return nil
}

// hasRows tells whether the lines of a book format to any row at any width,
// as fbutils.FormatLayout makes them (TestHasRowsAsFormatted ties the two):
// every line gives a row but the start of a section that nothing comes
// before, and a line in a box gives the box's frame where boxes are shown.
func (s *Session) hasRows(parsed []fbutils.Line) bool {
	for _, line := range parsed {
		if line.Kind != fbutils.SectionStart || line.Box != 0 && !s.conf.NoBoxes {
			return true
		}
	}
	return false
}

// noRowsError is the error for a book that formats to no rows, named by the
// format of its file as ReadBook names a book with no text.
func noRowsError(book *Book) error {
	return bookError(book.FileName, fmt.Errorf("no %s text found", book.format))
}

// bookRows formats a book for the given text width; an error that names the
// book if it cannot be formatted or gives no rows.
func (s *Session) bookRows(book *Book, width int) ([]fbutils.Row, error) {
	lines, err := s.formatRows(book, width)
	if err != nil {
		return nil, bookError(book.FileName, err)
	}
	if len(lines) == 0 {
		return nil, noRowsError(book)
	}
	return lines, nil
}

// setBook formats a book for the given text width and makes it the book that
// is shown. If the book cannot be formatted, an error is returned and the
// current book is left as it is.
func (s *Session) setBook(book *Book, width int) error {
	lines, err := s.bookRows(book, width)
	if err != nil {
		return err
	}

	s.book = *book
	s.lines, s.width = lines, width
	if book.damage != nil {
		s.failures = append(s.failures, book.damage)
	}

	return nil
}

// openBook reads a book and formats it for the given text width. If the book
// cannot be read an error is returned and the current book is left as it is.
func (s *Session) openBook(fileName string, width int) error {
	book, err := ReadBookLooks(fileName, s.ReadsForm())
	if err != nil {
		return err
	}

	return s.setBook(book, width)
}

// BookLine returns the formatted line of the current book to draw. A line
// outside the book is empty.
func (s *Session) BookLine(ind int) string {
	if ind < 0 || ind >= len(s.lines) {
		return ""
	}

	return s.lines[ind].Text
}

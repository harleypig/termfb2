package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	cf "github.com/harleypig/termfb2/internal/config"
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

	return fmt.Errorf("cannot open book %s: %w", fileName, err)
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

// readBook parses a book and formats it for the given text width.
//
// A book whose XML is damaged is still opened if some text could be read
// before the damage: many FB2 files in circulation are slightly broken, and
// most of such a book is better than none. Without any text the damage is
// the error. A file that is not an FB2 book at all has no text either, and
// that is an error as well.
func readBook(fileName string, width int, justify bool) (info fbutils.BookInfo, lines []string, err error) {
	if err = CheckBookFile(fileName); err != nil {
		return info, nil, err
	}

	info, parsed, err := fbutils.ParseBook(fileName, true)
	if err != nil {
		var damaged *fbutils.DamagedError
		if !errors.As(err, &damaged) || len(parsed) == 0 {
			return fbutils.BookInfo{}, nil, bookError(fileName, err)
		}
	}

	lines, err = fbutils.FormatBook(parsed, width, justify)
	if err != nil {
		return fbutils.BookInfo{}, nil, bookError(fileName, err)
	}
	if len(lines) == 0 {
		return fbutils.BookInfo{}, nil, bookError(fileName, errors.New("no FB2 text found"))
	}

	return info, lines, nil
}

// OpenBook parses a book and formats it for the given text width. If the book
// cannot be read an error is returned and the current book is left as it is.
func OpenBook(conf *cf.Config, fileName string, width int) error {
	info, lines, err := readBook(fileName, width, conf.Justify)
	if err != nil {
		return err
	}

	conf.Info = info
	conf.Lines = lines

	return nil
}

// BookLine returns the formatted line of the current book to draw. A line
// outside the book is empty.
func BookLine(conf *cf.Config, ind int) string {
	if ind < 0 || ind >= len(conf.Lines) {
		return ""
	}

	return conf.Lines[ind]
}

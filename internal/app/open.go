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

// readBook parses a book and formats it for the given text width. The parser
// reports nothing for a file it cannot read and panics on some input, so both
// cases are turned into an error here. A book without any text is an error as
// well: that is what the parser returns for a file that is not FB2.
func readBook(fileName string, width int, justify bool) (info fbutils.BookInfo, lines []string, err error) {
	if err = CheckBookFile(fileName); err != nil {
		return info, nil, err
	}

	defer func() {
		if r := recover(); r != nil {
			info, lines = fbutils.BookInfo{}, nil
			// The parser panics with a text for the problems it detects;
			// anything else is a failure inside it (for example a zip
			// archive without a .fb2 file).
			reason, ok := r.(string)
			if !ok {
				reason = "not a valid FB2 book"
			}
			err = bookError(fileName, errors.New(reason))
		}
	}()

	info, parsed := fbutils.ParseBook(fileName, true)
	lines = fbutils.FormatBook(parsed, width, justify)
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

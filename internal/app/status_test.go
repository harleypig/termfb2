package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

// The message of Windows for a file that is not there: long enough to push
// the end of the old status line out of a window of 80 columns.
const windowsNoFile = "The system cannot find the file specified."

// The message of Windows for a name it does not take, such as one with a
// colon in it: alone longer than a line of 80 columns (issue #37).
const windowsBadName = "The filename, directory name, or volume label syntax is incorrect."

func TestStatusTextOfABookThatCannotBeOpened(t *testing.T) {
	const windowsBook = `C:\0-1234567\TestLibraryEnterOnAVanishedBook123\001\gone.fb2`
	const linuxBook = "/tmp/TestLibraryEnterOnAVanishedBook123/001/gone.fb2"

	tests := []struct {
		name  string
		err   error
		width int
		want  string
	}{
		{
			"the whole name fits",
			bookError("/books/gone.fb2", errors.New("no such file or directory")),
			78,
			"cannot open book: no such file or directory (/books/gone.fb2)",
		},
		{
			"exactly as wide as the line",
			bookError("/books/gone.fb2", errors.New("no such file or directory")),
			61,
			"cannot open book: no such file or directory (/books/gone.fb2)",
		},
		{
			"one character too long: the first directory goes",
			bookError("/books/old/gone.fb2", errors.New("no such file or directory")),
			64,
			"cannot open book: no such file or directory (.../old/gone.fb2)",
		},
		{
			"Linux, 80 columns: the last directory is kept",
			bookError(linuxBook, errors.New("no such file or directory")),
			78,
			"cannot open book: no such file or directory (.../001/gone.fb2)",
		},
		{
			"Windows, 80 columns: only the name of the file fits",
			bookError(windowsBook, errors.New(windowsNoFile)),
			78,
			"cannot open book: " + windowsNoFile + " (gone.fb2)",
		},
		{
			"Windows, 100 columns: the last directory is kept",
			bookError(windowsBook, errors.New(windowsNoFile)),
			98,
			"cannot open book: " + windowsNoFile + ` (...\001\gone.fb2)`,
		},
		{
			"Windows, a reason longer than 80 columns: it is shortened",
			bookError(windowsBook, errors.New(windowsBadName)),
			78,
			"cannot open book: The filename, directory name, or volume label... (gone.fb2)",
		},
		{
			"Windows, a reason longer than 80 columns, 40 columns: it is left out",
			bookError(windowsBook, errors.New(windowsBadName)),
			38,
			"cannot open book (gone.fb2)",
		},
		{
			"a reason that fits whole after its last word is not cut",
			bookError(windowsBook, errors.New(windowsBadName)),
			95,
			"cannot open book: " + windowsBadName + " (gone.fb2)",
		},
		{
			"one character too narrow for the whole reason: its last word goes",
			bookError(windowsBook, errors.New(windowsBadName)),
			94,
			"cannot open book: The filename, directory name, or volume label syntax is... (gone.fb2)",
		},
		{
			"the punctuation after the last word shown goes with the rest",
			bookError("/books/gone.fb2", errors.New("The filename, directory name, or volume label syntax is incorrect.")),
			45,
			"cannot open book: The filename... (gone.fb2)",
		},
		{
			"less than the shortest reason is shown: it is left out",
			bookError("/books/gone.fb2", errors.New("The filename, directory name, or volume label syntax is incorrect.")),
			44,
			"cannot open book (gone.fb2)",
		},
		{
			"a reason without a space in it is left out",
			bookError("/books/gone.fb2", errors.New(strings.Repeat("x", 80))),
			78,
			"cannot open book (gone.fb2)",
		},
		{
			"too narrow for the name: the end of the name is kept",
			bookError(windowsBook, errors.New(windowsNoFile)),
			25,
			"cannot open book (...fb2)",
		},
		{
			"exactly as wide as the text without the reason",
			bookError(windowsBook, errors.New(windowsNoFile)),
			27,
			"cannot open book (gone.fb2)",
		},
		{
			"one character of the name",
			bookError(windowsBook, errors.New(windowsNoFile)),
			23,
			"cannot open book (...2)",
		},
		{
			"no room for any of the name",
			bookError(windowsBook, errors.New(windowsNoFile)),
			22,
			"cannot open book (gone.fb2)",
		},
		{
			"a long name of a file: its end",
			bookError("/books/"+strings.Repeat("long name ", 6)+"of a book.fb2", errors.New(windowsBadName)),
			38,
			"cannot open book (...me of a book.fb2)",
		},
		{
			"the system call and the name the system adds are not shown",
			bookError("/books/gone.fb2", &fs.PathError{Op: "open", Path: "/books/gone.fb2", Err: fs.ErrNotExist}),
			78,
			"cannot open book: file does not exist (/books/gone.fb2)",
		},
		{
			"a name with spaces",
			bookError(`C:\Users\A Reader\My Books\War and Peace.fb2`, errors.New(windowsNoFile)),
			80,
			"cannot open book: " + windowsNoFile + " (War and Peace.fb2)",
		},
		{
			"a name with spaces, 80 columns: the reason is shortened",
			bookError(`C:\Users\A Reader\My Books\War and Peace.fb2`, errors.New(windowsNoFile)),
			78,
			"cannot open book: The system cannot find the file... (War and Peace.fb2)",
		},
		{
			"a reason with a punctuation mark of its own",
			bookError("/books/paper.pdf", &UnsupportedFormatError{Format: "a PDF document"}),
			94,
			"cannot open book: it is a PDF document; termreader reads FB2 and EPUB books (/books/paper.pdf)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := StatusText(tt.err, tt.width); got != tt.want {
				t.Errorf("StatusText(%q, %d) =\n%q, want\n%q", tt.err, tt.width, got, tt.want)
			}
		})
	}
}

// The message that is printed when the program cannot start is the one it
// always was: the status line is another view of the same error.
func TestStatusTextLeavesTheMessageAlone(t *testing.T) {
	err := bookError(`C:\books\gone.fb2`, errors.New(windowsNoFile))
	StatusText(err, 20)

	if want := `cannot open book C:\books\gone.fb2: ` + windowsNoFile; err.Error() != want {
		t.Errorf("message = %q, want %q", err.Error(), want)
	}
}

// A real missing file, with the message of the system the test runs on: the
// reason is whole in a line of 78 characters, which it was not on Windows.
func TestStatusTextOfAMissingFile(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "a directory with a rather long name", "another one", "gone.fb2")
	_, err := os.Stat(missing)
	if err == nil {
		t.Fatal("the file is there")
	}
	var pathErr *fs.PathError
	if !errors.As(err, &pathErr) {
		t.Fatalf("os.Stat: %v", err)
	}
	reason := pathErr.Err.Error()

	_, err = ReadBook(missing)
	got := StatusText(err, 78)

	if !strings.HasPrefix(got, "cannot open book: "+reason+" (") || !strings.HasSuffix(got, "gone.fb2)") {
		t.Errorf("status = %q, want the reason %q and then the file", got, reason)
	}
	if n := utf8.RuneCountInString(got); n > 78 {
		t.Errorf("status is %d characters long, want at most 78: %q", n, got)
	}
}

func TestStatusTextOfOtherErrors(t *testing.T) {
	denied := errors.New("Access is denied.")
	progress := fmt.Errorf(`cannot save the progress of %s: %w`, `C:\Users\reader\Books\Novels\War and Peace.fb2`,
		fmt.Errorf(`cannot write to %s: %w`, `C:\Users\reader\AppData\Roaming\termreader\book.db\books`, denied))
	last := fmt.Errorf("cannot save the last opened book: %w",
		&fs.PathError{Op: "open", Path: "/home/reader/.config/termreader/last.tmp", Err: fs.ErrPermission})
	remove := fmt.Errorf("cannot remove '%s' from the library: %w", "Villette",
		&fs.PathError{Op: "remove", Path: `C:\Users\reader\AppData\Roaming\termreader\book.db\books\0123456789abcdef.json`, Err: denied})

	tests := []struct {
		name  string
		err   error
		width int
		want  string
	}{
		{"no error", nil, 78, ""},
		{
			"no file name in it",
			errors.New("'Foundation' is open in the reader and cannot be removed from the library"),
			40,
			"'Foundation' is open in the reader and cannot be removed from the library",
		},
		{
			"a failed save that fits",
			progress,
			200,
			`cannot save the progress of C:\Users\reader\Books\Novels\War and Peace.fb2: cannot write to C:\Users\reader\AppData\Roaming\termreader\book.db\books: Access is denied.`,
		},
		{
			"a failed save: the name with more directories loses more",
			progress,
			138,
			`cannot save the progress of ...\reader\Books\Novels\War and Peace.fb2: cannot write to ...\termreader\book.db\books: Access is denied.`,
		},
		{
			"a failed save: one name keeps a directory",
			progress,
			100,
			`cannot save the progress of ...\Novels\War and Peace.fb2: cannot write to books: Access is denied.`,
		},
		{
			"a failed save: no directories are left",
			progress,
			78,
			`cannot save the progress of War and Peace.fb2: cannot write to books: Access is denied.`,
		},
		{
			"the last opened book",
			last,
			83,
			"cannot save the last opened book: open .../termreader/last.tmp: permission denied",
		},
		{
			"a failed delete",
			remove,
			78,
			`cannot remove 'Villette' from the library: remove 0123456789abcdef.json: Access is denied.`,
		},
		{
			"two failures in one line",
			JoinErrors(last, progress),
			193,
			`cannot save the last opened book: open .../termreader/last.tmp: permission denied; cannot save the progress of ...\Novels\War and Peace.fb2: cannot write to ...\book.db\books: Access is denied.`,
		},
		{
			"a book that cannot be opened, joined with another failure",
			JoinErrors(bookError("/books/gone.fb2", fs.ErrNotExist), last),
			200,
			"cannot open book: file does not exist (/books/gone.fb2); cannot save the last opened book: open /home/reader/.config/termreader/last.tmp: permission denied",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := StatusText(tt.err, tt.width); got != tt.want {
				t.Errorf("StatusText(%v, %d) =\n%q, want\n%q", tt.err, tt.width, got, tt.want)
			}
		})
	}
}

func TestShortenPaths(t *testing.T) {
	tests := []struct {
		name  string
		text  string
		width int
		want  string
	}{
		{"empty", "", 10, ""},
		{"fits", "open /a/b/c.fb2: gone", 21, "open /a/b/c.fb2: gone"},
		{"no width at all", "open /a/b/c.fb2: gone", 0, "open c.fb2: gone"},
		{"a negative width", "open /a/b/c.fb2: gone", -1, "open c.fb2: gone"},
		{"no file name", "something went wrong", 5, "something went wrong"},
		{"a relative name stays", "open books/sub/c.fb2: gone", 5, "open books/sub/c.fb2: gone"},

		{"one directory less", "open /aaaa/bbbb/cccc/d.fb2: gone", 31, "open .../bbbb/cccc/d.fb2: gone"},
		{"two directories less", "open /aaaa/bbbb/cccc/d.fb2: gone", 29, "open .../cccc/d.fb2: gone"},
		{"only the name", "open /aaaa/bbbb/cccc/d.fb2: gone", 24, "open d.fb2: gone"},
		// "..." is longer than the directory it stands for, so the next one
		// goes as well
		{"a short first directory", "open /a/bbbbbbbb/c.fb2: gone", 27, "open c.fb2: gone"},

		{"a file in the root directory", "open /c.fb2: gone", 16, "open c.fb2: gone"},
		{"a drive", `open C:\dir\sub\c.fb2: gone`, 26, `open ...\sub\c.fb2: gone`},
		{"a file in the root of a drive", `open C:\c.fb2: gone`, 18, "open c.fb2: gone"},
		{"a drive with slashes", "open C:/dir/sub/c.fb2: gone", 26, "open .../sub/c.fb2: gone"},
		{"a network share", `open \\server\share\dir\c.fb2: gone`, 34, `open ...\share\dir\c.fb2: gone`},
		{"a name with spaces", "open /my books/old ones/war and peace.fb2: gone", 46, "open .../old ones/war and peace.fb2: gone"},
		{"words after the name", "cannot add /books/old/c.fb2 to the library: full", 47, "cannot add .../old/c.fb2 to the library: full"},
		{"at the start of the text", "/books/old/c.fb2: gone", 21, ".../old/c.fb2: gone"},
		{"at the end of the text", "gone: /books/old/c.fb2", 21, "gone: .../old/c.fb2"},
		{"in brackets", "gone (/books/old/c.fb2)", 22, "gone (.../old/c.fb2)"},
		{"in quotation marks", "gone: '/books/old/c.fb2'", 23, "gone: '.../old/c.fb2'"},

		{"a slash that is no file name", "input/output error", 5, "input/output error"},
		{"a slash between words", "this and / or that", 5, "this and / or that"},
		{"an address", "see http://example.org/a/b", 5, "see http://example.org/a/b"},
		{"a slash in the reason", "open /aaaa/bbbb/c.fb2: input/output error", 30, "open c.fb2: input/output error"},

		{"two names, the longer one first", "rename /conf/dir/last.tmp /conf/dir/last: denied", 47, "rename .../dir/last.tmp /conf/dir/last: denied"},
		{"two names, then the other", "rename /conf/dir/last.tmp /conf/dir/last: denied", 45, "rename .../dir/last.tmp .../dir/last: denied"},
		{"two names, nothing left", "rename /conf/dir/last.tmp /conf/dir/last: denied", 10, "rename last.tmp last: denied"},

		{"characters, not bytes", "открыть /книги/старые/война.fb2: нет", 34, "открыть .../старые/война.fb2: нет"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ShortenPaths(tt.text, tt.width)
			if got != tt.want {
				t.Errorf("ShortenPaths(%q, %d) =\n%q, want\n%q", tt.text, tt.width, got, tt.want)
			}
			// never longer than it was, and as wide as asked for if that is
			// possible at all
			if utf8.RuneCountInString(got) > utf8.RuneCountInString(tt.text) {
				t.Errorf("ShortenPaths(%q, %d) = %q, longer than the text", tt.text, tt.width, got)
			}
		})
	}
}

// Shortening stops as soon as the text fits: a wider line never shows less
// of a file name than a narrower one.
func TestShortenPathsKeepsWhatFits(t *testing.T) {
	const text = `cannot save the progress of C:\Users\reader\Books\Novels\War and Peace.fb2: cannot write to C:\Users\reader\AppData\Roaming\termreader\book.db\books: Access is denied.`
	previous := ""
	for width := 0; width <= utf8.RuneCountInString(text)+1; width++ {
		got := ShortenPaths(text, width)
		n := utf8.RuneCountInString(got)
		if n < utf8.RuneCountInString(previous) {
			t.Errorf("width %d: %q is shorter than %q at width %d", width, got, previous, width-1)
		}
		if width >= 87 && n > width {
			t.Errorf("width %d: %q is %d characters long", width, got, n)
		}
		previous = got
	}
	if previous != text {
		t.Errorf("at its own width the text is %q", previous)
	}
}

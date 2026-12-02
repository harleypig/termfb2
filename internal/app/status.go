package app

import (
	"strings"
	"unicode/utf8"
)

// StatusText returns the message of an error for a status line that is width
// characters wide: the bottom line of the library.
//
// Such a line shows the beginning of a text that is too long for it, and a
// message with the full name of a file in it often is: "cannot open book",
// the name, and then the reason, of which the end was not shown (issue #86).
// So this is done:
//
//   - For a book that cannot be opened the reason comes before the name of
//     the file: "cannot open book: REASON (FILE)". The reader has chosen the
//     book in the list a moment ago; what is new is the reason.
//   - If the text is still too long, the file names in it are shortened as
//     far as it takes, in any message: see ShortenPaths.
//   - If a book that cannot be opened is still too long without the
//     directories of its file, the reason is shortened or left out, so that
//     the name of the file stays whole: see shortBookError. Some reasons of
//     Windows alone are longer than a line of 80 columns.
//
// Any other text that is too long without its directories is returned as it
// is then; the line shows its beginning. The message of the error itself is
// not changed: it is what is printed when there is room for it.
func StatusText(err error, width int) string {
	if err == nil {
		return ""
	}

	text := ShortenPaths(statusMessage(err), width)
	if e, ok := err.(*bookOpenError); ok && utf8.RuneCountInString(text) > width {
		return shortBookError(e, width)
	}
	return text
}

// Parts of the status text of a book that cannot be opened.
const (
	bookErrorStart = "cannot open book"
	// reasonEllipsis ends a reason of which the end is left out.
	reasonEllipsis = "..."
	// reasonMinimum is the least number of characters of a shortened reason
	// that are shown: fewer tell nothing, and the reason is left out then.
	reasonMinimum = 12
)

// shortBookError returns the status text of a book that cannot be opened for
// a line that is too narrow for the reason and the name of the file without
// its directories. The first of these that fits is returned:
//
//   - the beginning of the reason, up to the end of a word and at least
//     reasonMinimum characters long, and "...":
//     "cannot open book: The filename, directory name... (FILE)";
//   - no reason: "cannot open book (FILE)";
//   - as much of the end of the name of the file as fits, after "...":
//     "cannot open book (...ILE)".
//
// If not even one character of the name fits, the text without the reason is
// returned; the line shows its beginning.
func shortBookError(e *bookOpenError, width int) string {
	name := ShortenPaths(e.fileName, 0)
	nameEnd := " (" + name + ")"

	// room for the reason with its ellipsis
	room := width - utf8.RuneCountInString(bookErrorStart+": "+nameEnd) - len(reasonEllipsis)
	if reason := reasonStart(e.reason.Error(), room); utf8.RuneCountInString(reason) >= reasonMinimum {
		return bookErrorStart + ": " + reason + reasonEllipsis + nameEnd
	}

	text := bookErrorStart + nameEnd
	room = width - utf8.RuneCountInString(bookErrorStart+" (...)")
	if utf8.RuneCountInString(text) <= width || room < 1 {
		return text
	}
	runes := []rune(name)
	return bookErrorStart + " (" + pathEllipsis + string(runes[len(runes)-room:]) + ")"
}

// reasonStart returns the longest beginning of a reason that ends with a
// word and is at most room characters long, without the punctuation after
// that word; empty if not even the first word fits.
func reasonStart(reason string, room int) string {
	start := ""
	for i, r := range reason {
		if r != ' ' {
			continue
		}
		if utf8.RuneCountInString(reason[:i]) > room {
			break
		}
		start = reason[:i]
	}
	return strings.TrimRight(start, ",;:.")
}

// statusMessage is the message of an error in the order of a status line.
func statusMessage(err error) string {
	switch e := err.(type) {
	case joinedError:
		msgs := make([]string, len(e))
		for i, part := range e {
			msgs[i] = statusMessage(part)
		}
		return strings.Join(msgs, "; ")
	case *bookOpenError:
		return "cannot open book: " + e.reason.Error() + " (" + e.fileName + ")"
	}
	return err.Error()
}

// pathEllipsis stands for the directories that were left out of a file name.
// Three full stops and not the one character for it: not every font of the
// Windows console has that one.
const pathEllipsis = "..."

// ShortenPaths makes a text at most width characters long, as far as leaving
// out directories of the file names in it can do that. A text that fits is
// returned as it is.
//
// The directories are left out from the front, one at a time and from the
// name that has the most left, and "..." is put in their place:
// C:\Users\reader\Books\Novels\book.fb2 becomes ...\Books\Novels\book.fb2,
// then ...\Novels\book.fb2, and at last book.fb2. What comes last in a name
// tells the most about a file.
//
// A file name is found by how it begins, after a space, a bracket or a
// quotation mark: with a slash, with a drive letter (C:\ or C:/), or with two
// backslashes. It ends where the message goes on, at ": " or "; ", or at the
// end of the text; so a name may have spaces in it. Both kinds of names are
// found on every system. A name that is relative is not found, and stays as
// it is.
func ShortenPaths(text string, width int) string {
	if utf8.RuneCountInString(text) <= width {
		return text
	}

	parts := splitPaths(text)
	for {
		// the name with the longest directories still in it
		longest, length := -1, 0
		for i := range parts {
			if n := parts[i].dirLength(); n > length {
				longest, length = i, n
			}
		}
		if longest < 0 {
			break
		}
		parts[longest].dropped++

		if textLength(parts) <= width {
			break
		}
	}

	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.directories())
		b.WriteString(p.rest)
	}
	return b.String()
}

// textPart is a piece of a text: the directories of a file name, if the
// piece begins with one, and what follows them up to the next file name.
type textPart struct {
	// dirs are the directories, each with the separator after it. The root
	// (/, C:\ or \\) is one piece with the first directory.
	dirs []string
	// dropped is how many of dirs are left out.
	dropped int
	// rest is the name of the file and the text after it.
	rest string
}

// directories returns the directories of the part as they are shown.
func (p *textPart) directories() string {
	switch {
	case p.dropped == 0:
		return strings.Join(p.dirs, "")
	case p.dropped >= len(p.dirs):
		return ""
	}
	// the separator of the name itself
	last := p.dirs[p.dropped-1]
	return pathEllipsis + last[len(last)-1:] + strings.Join(p.dirs[p.dropped:], "")
}

// dirLength is the number of characters of directories(), or 0 if nothing
// more can be left out.
func (p *textPart) dirLength() int {
	if p.dropped >= len(p.dirs) {
		return 0
	}
	return utf8.RuneCountInString(p.directories())
}

func textLength(parts []textPart) int {
	n := 0
	for i := range parts {
		n += utf8.RuneCountInString(parts[i].directories()) + utf8.RuneCountInString(parts[i].rest)
	}
	return n
}

func isSeparator(c byte) bool {
	return c == '/' || c == '\\'
}

// rootLength returns the length of the root of an absolute file name that
// begins at text[i], or 0 if none begins there.
func rootLength(text string, i int) int {
	if i > 0 && !strings.ContainsRune(" ('\"", rune(text[i-1])) {
		return 0
	}
	rest := text[i:]
	switch {
	case len(rest) >= 3 && isLetter(rest[0]) && rest[1] == ':' && isSeparator(rest[2]):
		return 3
	case strings.HasPrefix(rest, `\\`):
		return 2
	case len(rest) >= 2 && rest[0] == '/' && rest[1] != '/' && rest[1] != ' ':
		return 1
	}
	return 0
}

func isLetter(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// splitPaths cuts a text at the file names in it.
func splitPaths(text string) []textPart {
	var parts []textPart
	var part textPart
	// Of the part that is being read: where it begins, where the root of
	// its file name ends (the beginning, if it has none), and where its
	// directories end.
	start, rootEnd, dirsEnd := 0, 0, 0
	// whether the file name of the part may still go on
	inName := false

	flush := func(end int) {
		if len(part.dirs) == 0 && rootEnd > start {
			// a file in the root directory
			part.dirs, dirsEnd = []string{text[start:rootEnd]}, rootEnd
		}
		if end > start {
			part.rest = text[dirsEnd:end]
			parts = append(parts, part)
		}
		part = textPart{}
		start, rootEnd, dirsEnd, inName = end, end, end, false
	}

	for i := 0; i < len(text); i++ {
		if root := rootLength(text, i); root > 0 {
			flush(i)
			rootEnd, inName = i+root, true
			// the root goes with the directory after it
			i += root - 1
			continue
		}
		if !inName {
			continue
		}
		switch {
		case strings.HasPrefix(text[i:], ": "), strings.HasPrefix(text[i:], "; "):
			inName = false
		case isSeparator(text[i]):
			part.dirs = append(part.dirs, text[dirsEnd:i+1])
			dirsEnd = i + 1
		}
	}
	flush(len(text))

	return parts
}

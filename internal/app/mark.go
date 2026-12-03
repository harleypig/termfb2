package app

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/harleypig/termreader/internal/common"
	fbutils "github.com/harleypig/termreader/internal/fb2text"
)

// The mark of a place is what keeps it on its text when the file of the
// book is made again with more or other text (issue #173): the paragraph at
// the saved number is checked against it, and if it is another text the
// book is searched for the marked one.
//
// The mark is three fingerprints joined by dots: of the line of the book
// the place is in, of the nearest line before it that has text, and of the
// nearest line after it that has text. A fingerprint that does not exist
// (no such line, or a line without text) is empty, so a mark always has
// two dots. Its definition is saved in the library and in the last file and
// must never change: TestTextMarkKnownValues pins it.

// textMark returns the fingerprint of the text of a line of a book: the
// first 8 bytes of the SHA-256 of the text, as 16 lowercase hexadecimal
// digits. The text is taken as the parser gives it (fb2text.Line.Text,
// without its emphasis or kind), and white space is normalised first: every
// run of Unicode white space becomes one space, and there is none at the
// start or the end. Nothing else is changed: not the case, not the Unicode
// normalisation form. A text that is only white space has the empty
// fingerprint.
func textMark(text string) string {
	normal := strings.Join(strings.Fields(text), " ")
	if normal == "" {
		return ""
	}

	sum := sha256.Sum256([]byte(normal))
	return hex.EncodeToString(sum[:8])
}

// placeMark returns the mark of the place at a line of the book (see
// above); the empty string for a line outside it.
func placeMark(lines []fbutils.Line, line int) string {
	if line < 0 || line >= len(lines) {
		return ""
	}

	var before, after string
	for i := line - 1; i >= 0 && before == ""; i-- {
		before = textMark(lines[i].Text)
	}
	for i := line + 1; i < len(lines) && after == ""; i++ {
		after = textMark(lines[i].Text)
	}
	return textMark(lines[line].Text) + "." + before + "." + after
}

// followMark returns where a saved place is in the book as it is now, and
// whether its mark decided that. A place without a mark, or one whose mark
// is that of the line at its number, is where it was: this is what a book
// whose file has not changed gives. Else the book is searched:
//
//  1. A line with the text of the place: the one whose neighbours agree
//     with the mark best, and of those the nearest to the saved number, the
//     earlier of two as near. The character in it stays. A line without
//     text is taken so only if a neighbour agrees.
//  2. Else, the text of the place has been changed: the line after the
//     nearest line with the text of the neighbour before, or the line
//     before the nearest one with the text of the neighbour after,
//     whichever is nearer to the saved number. The character is kept as
//     far as that line is long.
//  3. Else the saved number decides, as for a place without a mark.
func followMark(lines []fbutils.Line, place common.Place) (common.Place, bool) {
	parts := strings.Split(place.Mark, ".")
	if len(parts) != 3 || placeMark(lines, place.Paragraph) == place.Mark {
		return place, false
	}
	own, before, after := parts[0], parts[1], parts[2]

	marks := make([]string, len(lines))
	for i, l := range lines {
		marks[i] = textMark(l.Text)
	}
	// prev[i] and next[i] are the nearest lines before and after i that
	// have text; -1 and len(lines) where there is none.
	prev, next := make([]int, len(lines)), make([]int, len(lines))
	last := -1
	for i := range lines {
		prev[i] = last
		if marks[i] != "" {
			last = i
		}
	}
	last = len(lines)
	for i := len(lines) - 1; i >= 0; i-- {
		next[i] = last
		if marks[i] != "" {
			last = i
		}
	}
	markAt := func(i int) string {
		if i < 0 || i >= len(lines) {
			return ""
		}
		return marks[i]
	}

	// nearer tells whether line i is nearer to the saved number than line
	// j, or as near and earlier; any line is nearer than none (-1).
	nearer := func(i, j int) bool {
		if j < 0 {
			return true
		}
		di, dj := abs(i-place.Paragraph), abs(j-place.Paragraph)
		return di < dj || di == dj && i < j
	}

	best, bestScore := -1, -1
	for i := range lines {
		if marks[i] != own {
			continue
		}
		score := 0
		if markAt(prev[i]) == before {
			score++
		}
		if markAt(next[i]) == after {
			score++
		}
		if own == "" && score == 0 {
			continue
		}
		if score > bestScore || score == bestScore && nearer(i, best) {
			best, bestScore = i, score
		}
	}
	if best >= 0 {
		return common.Place{Paragraph: best, Offset: place.Offset}, true
	}

	best = -1
	for i := range lines {
		if marks[i] == "" {
			continue
		}
		if before != "" && marks[i] == before && next[i] < len(lines) && nearer(next[i], best) {
			best = next[i]
		}
		if after != "" && marks[i] == after && prev[i] >= 0 && nearer(prev[i], best) {
			best = prev[i]
		}
	}
	if best >= 0 {
		length := len([]rune(lines[best].Text))
		return common.Place{Paragraph: best, Offset: min(place.Offset, length)}, true
	}

	return place, false
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

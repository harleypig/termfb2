package common

// PercentRead returns how much of a book is read, from 0 to 100. line is the
// line at the top of the reader, counted from 0, and total is the number of
// lines of the book: reading line 1 of 100 is 1% and the last line is 100%.
// The result is rounded down, so only the last line is 100%.
//
// It is the one place the percent is computed: the reader's title, the "Done"
// column of the library and the order of that column all use it, so they
// cannot disagree.
//
// A book without lines (total 0 or less) is 0% read. A line outside the book
// is limited to its first or last line.
func PercentRead(line, total int) int {
	if total <= 0 {
		return 0
	}
	if line < 0 {
		line = 0
	}
	if line >= total-1 {
		return 100
	}

	// int64 keeps the product from overflowing where int is 32 bits wide
	return int((int64(line) + 1) * 100 / int64(total))
}

// LastLine tells whether line, counted from 0, is the last line of a book of
// total lines, or beyond it: the book is read to its end. A book without
// lines has no last line.
func LastLine(line, total int) bool {
	return total > 0 && line >= total-1
}

// Package fb2text reads FB2 books and formats their text for a given width.
//
// The code was written by Vladimir Markelov and is taken from
// github.com/VladimirMarkelov/fb2text at commit 9be8135c4d78 (2019-01-31),
// the last one published there. It is kept in this repository, under its
// original MIT licence (see the LICENSE file in this directory), so that it
// can be tested and changed together with the reader.
//
// Since then it reports errors instead of panicking, reads gzip files, and
// uses only the standard library besides the charset decoder. It hands the
// text to the formatter as lines with a kind (Line) instead of text with
// marks in it, and it no longer reads a book exactly as the original did:
// spaces around a tag and at the ends of a line, tags without text, what
// stands outside a body, and which author, genre and sequence describe a
// book are read differently, each on purpose (ParseBook and BookInfo say
// how). For a book with none of that the text is still the same. The files
// in testdata show what is produced today; a change to them is a change to
// what a reader sees.
package fb2text

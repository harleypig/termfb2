// Package fb2text reads FB2 books and formats their text for a given width.
//
// The code was written by Vladimir Markelov and is taken from
// github.com/VladimirMarkelov/fb2text at commit 9be8135c4d78 (2019-01-31),
// the last one published there. It is kept in this repository, under its
// original MIT licence (see the LICENSE file in this directory), so that it
// can be tested and changed together with the reader.
//
// Since then it reports errors instead of panicking, reads gzip files, and
// uses only the standard library besides the charset decoder. The text it
// produces for a valid book is the same; testdata holds the proof.
package fb2text

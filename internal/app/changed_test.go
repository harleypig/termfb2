package app

import (
	"fmt"
	"testing"
)

// What a changed book file means beside the place (issue #173): the notice
// for a place that is a guess, and "read to the end" in the library.

// A place of an earlier version - a line and a number of lines only - in a
// book whose file has changed since is a guess, and the reader says so once;
// a place with a mark is not, and a book whose file has not changed opens
// as it did, without a word.
func TestGuessedPlaceIsTold(t *testing.T) {
	for _, format := range []string{"FB2", "EPUB"} {
		for _, from := range []string{"last", "library"} {
			for _, tt := range []struct {
				form, change string
				told         bool
			}{
				{"line", "chapter added", true},
				{"line", "paragraph added before", true},
				{"line", "same", false},
				{"place", "chapter added", false},
				{"place", "same", false},
			} {
				c := grownCase{format: format, form: tt.form, from: from, at: "end", change: tt.change}
				t.Run(c.String(), func(t *testing.T) {
					_, _, s, view := c.run(t)
					want := ""
					if tt.told {
						want = GuessNotice
					}
					if view.PlaceNotice != want {
						t.Errorf("the first view tells %q, want %q", view.PlaceNotice, want)
					}
					if again := s.ReaderResized(70, grownRows); again.PlaceNotice != "" {
						t.Errorf("the next view tells %q again, want it told once", again.PlaceNotice)
					}
				})
			}
		}
	}
}

// A book whose file has not changed opens exactly as before: at the place,
// and as a book that was read to its end.
func TestUnchangedBookOpensAsItDid(t *testing.T) {
	for _, format := range []string{"FB2", "EPUB"} {
		for _, form := range []string{"place", "line"} {
			for _, at := range []string{"end", "middle"} {
				c := grownCase{format: format, form: form, from: "library", at: at, change: "same"}
				t.Run(c.String(), func(t *testing.T) {
					left, opened, s, _ := c.run(t)
					if opened != left {
						t.Errorf("opened at %q, want %q", opened, left)
					}
					if b, _ := s.library.BookByFilePath(s.file); b.FileChanged {
						t.Errorf("record %+v: the file has changed, want not", b)
					}
				})
			}
		}
	}
}

// A book read to its end whose file has changed since - it has a chapter
// more - is not read to its end in the library until it is opened again:
// "Done" is not 100%, and it is not sorted as finished. The day it was
// completed stays.
func TestGrownBookIsNotReadToItsEnd(t *testing.T) {
	for _, format := range []string{"FB2", "EPUB"} {
		for _, form := range []string{"place", "line"} {
			for _, change := range []string{"chapter added", "same"} {
				c := grownCase{format: format, form: form, from: "library", at: "end", change: change}
				t.Run(c.String(), func(t *testing.T) {
					confDir, path, _ := c.leave(t)
					s, _ := startRows(t, confDir, sampleBookPath(t), grownRows)
					s.LibraryList()
					b, found := s.library.BookByFilePath(path)
					if !found {
						t.Fatal("the serial is not in the library")
					}
					if b.Completed == "" {
						t.Errorf("record %+v: not completed, want the day it was kept", b)
					}
					changed := change != "same"
					if b.FileChanged != changed || (b.Percent() == 100) == changed {
						t.Errorf("record of a book file that has changed %v: FileChanged %v, %d%%", changed, b.FileChanged, b.Percent())
					}
					row := LibraryCell(t, s, path)
					if want := fmt.Sprintf("%d%%", b.Percent()); row != want {
						t.Errorf("Done column %q, want %q", row, want)
					}
				})
			}
		}
	}
}

// Opened again and read to its new end, the grown book is read to its end
// again.
func TestGrownBookReadToItsNewEnd(t *testing.T) {
	c := grownCase{format: "EPUB", form: "place", from: "library", at: "end", change: "chapter added"}
	_, _, s, view := c.run(t)
	s.ReaderMoved(view.Lines-grownRows, view.Lines)
	if err := s.Finish(); err != nil {
		t.Fatal(err)
	}
	if b, _ := s.library.BookByFilePath(s.file); b.FileChanged || b.Percent() != 100 || !b.AtEnd {
		t.Errorf("record %+v: want read to its end, %d%%", b, b.Percent())
	}
}

// LibraryCell returns the text of the "Done" column of the row of a book.
func LibraryCell(t *testing.T, s *Session, path string) string {
	t.Helper()
	for col, c := range LibraryColumns() {
		if c.Title == "Done" {
			cell, _ := s.LibraryCell(rowOf(t, s, path), col)
			return cell
		}
	}
	t.Fatal("no Done column")
	return ""
}

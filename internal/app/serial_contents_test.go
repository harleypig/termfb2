package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The book the fault of issue #173 was reported from: an EPUB made from a
// web serial by a browser extension, one document per chapter, with a
// contents page near the front. Each time the serial has a new chapter the
// whole book is made again, and it changes in two places at once: a chapter
// at the end, and a line for it in the contents page. The contents page
// repeats the text of every chapter heading, so a place on a heading has a
// copy of its text earlier in the book.
//
// The grown-book matrix (grown_test.go) changes the book in one place at a
// time and has no repeated text before the place; this is the case that
// has both.

// contentsSerial returns a serial of this many chapters whose front page is
// a contents page: "Contents", then a line for each chapter with the text of
// its heading.
func contentsSerial(chapters int) serial {
	b := newSerial(chapters)
	b.front = []string{"Contents"}
	for c := range chapters {
		b.front = append(b.front, fmt.Sprintf("Chapter %d", c+1))
	}
	return b
}

// rowContext tells where a line of the open book is, as rowText does, and
// what the line after it is. A heading and its line in the contents page
// have one text; what follows each tells them apart.
func rowContext(s *Session, line int) string {
	next := "(end)"
	if line+1 < len(s.lines) {
		next = rowText(s, line+1)
	}
	return rowText(s, line) + " / " + next
}

// headingLine returns the line of the formatted book the heading of chapter
// n begins at: the last line with its text, the first being its line in the
// contents page.
func headingLine(t *testing.T, s *Session, n int) int {
	t.Helper()
	want, found := fmt.Sprintf("Chapter %d", n), -1
	for i, row := range s.lines {
		if row.Offset == 0 && s.book.parsed[row.Line].Text == want {
			found = i
		}
	}
	if found < 0 {
		t.Fatalf("no heading %q in the book", want)
	}
	return found
}

// lineWithContext returns the line of the open book whose context is the
// one given; -1 if there is none.
func lineWithContext(s *Session, context string) int {
	for i := range s.lines {
		if rowContext(s, i) == context {
			return i
		}
	}
	return -1
}

// Goes red if the place of the owner's kind of book does not follow its
// text when the book is made again with a chapter more and a contents line
// for it: a place with a mark that opens one paragraph off (the mark not
// followed, so the contents line moves every place after it) or at the copy
// of a heading's text in the contents page (a search that takes the first
// copy of the text in the book); or a place of an earlier version that is
// not told to be a guess, or opens more than the one row the contents line
// adds before it from where it was left.
//
// Not covered: a copy of the heading's text nearer to the saved number than
// the heading itself, where only the neighbours decide. That is
// TestFollowMarkRepeatedText in mark_test.go.
func TestSerialEPUBWithContentsOpensWhereItWasLeft(t *testing.T) {
	for _, format := range []string{"EPUB", "FB2"} {
		for _, form := range []string{"place", "line"} {
			for _, from := range []string{"last", "library"} {
				for _, at := range []string{"end", "heading", "middle"} {
					name := strings.Join([]string{format, form, from, at}, ", ")
					t.Run(name, func(t *testing.T) {
						confDir, path, left := leaveContentsSerial(t, format, form, at)

						var s *Session
						var view BookView
						if from == "library" {
							s, view = startRows(t, confDir, path, grownRows)
						} else {
							s, view = startRows(t, confDir, "", grownRows)
						}
						opened := rowContext(s, s.position)
						t.Logf("left at %q | opened at %q", left, opened)

						if form == "place" {
							if opened != left {
								t.Errorf("opened at %q, want %q", opened, left)
							}
							if view.PlaceNotice != "" {
								t.Errorf("the first view tells %q, want nothing: the place has a mark", view.PlaceNotice)
							}
							return
						}

						if view.PlaceNotice != GuessNotice {
							t.Errorf("the first view tells %q, want %q", view.PlaceNotice, GuessNotice)
						}
						now := lineWithContext(s, left)
						if now < 0 {
							t.Fatalf("the text left at, %q, is not in the book made again", left)
						}
						if d := s.position - now; d < -1 || d > 1 {
							t.Errorf("opened at line %d (%q), the text left at is at line %d: more than the one row of the contents line away", s.position, opened, now)
						}
					})
				}
			}
		}
	}
}

// leaveContentsSerial reads a contents serial of three chapters with the
// library on, leaves it at the end, at the heading of its last chapter, or
// in its middle, keeps what was saved in the form of this version ("place")
// or of v0.8.0 ("line"), and makes the book again with a fourth chapter and
// its contents line. It returns the directory of the configuration, the
// name of the book and the context of the line it was left at.
func leaveContentsSerial(t *testing.T, format, form, at string) (confDir, path, left string) {
	t.Helper()
	_, confDir = newTestSession(t)
	path = filepath.Join(t.TempDir(), "serial."+strings.ToLower(format))
	before := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	contentsSerial(3).write(t, format, path, before)

	s, view := startRows(t, confDir, path, grownRows)
	line := view.Lines / 2
	switch at {
	case "end":
		line = view.Lines - grownRows
	case "heading":
		line = headingLine(t, s, 3)
	}
	s.ReaderMoved(line, view.Lines)
	left = rowContext(s, line)
	if err := s.Finish(); err != nil {
		t.Fatalf("Finish: %v", err)
	}

	if form == "line" {
		oldForm(t, confDir, before.Add(time.Minute))
	}
	contentsSerial(4).write(t, format, path, before.Add(time.Hour))
	return confDir, path, left
}

// Goes red if the library shows the owner's book, read to its end and then
// made again with a chapter and a contents line more, as read to its end
// before it is opened again, or loses the day it was completed.
func TestSerialEPUBWithContentsIsNotReadToItsEnd(t *testing.T) {
	for _, form := range []string{"place", "line"} {
		t.Run(form, func(t *testing.T) {
			confDir, path, _ := leaveContentsSerial(t, "EPUB", form, "end")
			s, _ := startRows(t, confDir, sampleBookPath(t), grownRows)
			s.LibraryList()
			b, found := s.library.BookByFilePath(path)
			if !found {
				t.Fatal("the serial is not in the library")
			}
			if !b.FileChanged || b.Percent() == 100 || b.Completed == "" {
				t.Errorf("record %+v: FileChanged %v, %d%%, Completed %q; want changed, under 100%%, completed kept", b, b.FileChanged, b.Percent(), b.Completed)
			}
		})
	}
}

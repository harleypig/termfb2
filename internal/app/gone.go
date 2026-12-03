package app

import (
	"errors"
	"io/fs"
	"os"
	"sync"
	"time"
)

// Records of books whose file is gone (issue #37). The library keeps such a
// record, and its list marks the row: nothing is removed without the user,
// who has the key that removes a record. Whether a file is there is a fact
// about now and not about the record, so the session keeps it and nothing
// of it is saved.
//
// The files are looked at once, when the library is opened, and the file of
// a book again when it fails to open from the list. A look at a file on a
// drive that is slow or not there can take long (on Windows a network drive
// that does not answer takes tens of seconds for each file), so the files
// are looked at on a goroutine of their own: the start of the program does
// not wait for it, and the list waits for it at most fileCheckWait, the
// first time it is shown. What is found after that is taken the next time
// the list is asked for. A file is gone only when the system says that it
// does not exist, or that its name cannot be a name of a file (fileGone); a
// file that cannot be looked at for another reason is not marked.

// fileCheckWait is how long the list of the library waits for the look at
// the files, the first time it is shown. A variable so that a test can
// shorten it.
var fileCheckWait = time.Second

// statFile is os.Stat, a variable so that a test can make it slow.
var statFile = os.Stat

// fileChecksEnded is called once the look at the files has handed on all it
// found; a variable for DelayFileChecks.
var fileChecksEnded = func() {}

// DelayFileChecks makes the look at the files of a library that is opened
// from now on end after the list is first shown, as on a slow drive, for a
// test of a display, which cannot slow the look down itself. The list gives
// up waiting for it at once, and nothing is looked at until release is
// called; release returns once all is found, so the next list takes it.
// Release only after one library was opened. restore puts the look back as
// it was. Not for two tests at once.
func DelayFileChecks() (release, restore func()) {
	stat, wait, ended := statFile, fileCheckWait, fileChecksEnded
	held, done := make(chan struct{}), make(chan struct{})

	statFile = func(name string) (os.FileInfo, error) {
		<-held
		return stat(name)
	}
	fileCheckWait = 0
	var ending sync.Once
	fileChecksEnded = func() { ending.Do(func() { close(done) }) }

	var once sync.Once
	release = func() {
		once.Do(func() {
			close(held)
			<-done
		})
	}
	restore = func() { statFile, fileCheckWait, fileChecksEnded = stat, wait, ended }
	return release, restore
}

// GoneStatus is put in front of the text of the line under the table while
// the selected cell is in the row of a book whose file is gone.
const GoneStatus = "[file not found] "

// fileState is what the look at the file of a record found.
type fileState struct {
	// path is the FilePath of the record.
	path string
	gone bool
	// info is what the system told of the file; nil if it told nothing.
	info fs.FileInfo
}

// checkFiles begins to look at the files of the records of the library, on
// a goroutine of its own; takeFileChecks takes what it found.
func (s *Session) checkFiles() {
	var paths []string
	for _, book := range s.library.Books() {
		paths = append(paths, book.FilePath)
	}

	// room for every result, so that the goroutine never waits for the
	// session, which may never ask again
	found := make(chan fileState, len(paths))
	opened := make([]string, len(paths))
	for i, path := range paths {
		opened[i] = BookOpenPath(&s.conf, path)
	}
	// taken here, so that a test that changes statFile or nameInvalid does
	// not race with a goroutine of an earlier test
	stat, invalid, ended := statFile, nameInvalid, fileChecksEnded
	go func() {
		defer close(found)
		for i, path := range paths {
			info, err := stat(opened[i])
			if err != nil {
				info = nil
			}
			found <- fileState{path: path, gone: fileGone(err, invalid), info: info}
		}
		ended()
	}()

	s.fileChecks = found
}

// takeFileChecks takes what the look at the files has found since the last
// time. The first time it waits until the look has ended, for at most
// fileCheckWait; after that it takes only what is there.
func (s *Session) takeFileChecks() {
	if s.fileChecks == nil {
		return
	}

	// nil, which never fires, once the list has waited
	var deadline <-chan time.Time
	if !s.fileChecksWaited {
		s.fileChecksWaited = true
		timer := time.NewTimer(fileCheckWait)
		defer timer.Stop()
		deadline = timer.C
	}

	for {
		var state fileState
		var ok bool
		if deadline != nil {
			select {
			case state, ok = <-s.fileChecks:
			case <-deadline:
				return
			}
		} else {
			select {
			case state, ok = <-s.fileChecks:
			default:
				return
			}
		}

		if !ok {
			s.fileChecks = nil
			return
		}
		s.setGone(state.path, state.gone)
		// a book whose file has changed since its place was saved is not
		// read to its end (issue #173)
		if state.info != nil {
			s.library.NoteBookFile(state.path, state.info.Size(), state.info.ModTime())
		}
	}
}

// fileGone tells whether the error of a look at a file, or of opening it,
// says that the file is not there: it does not exist, or the system rejects
// its name (invalid, which is nameInvalid), so that it can never be opened.
func fileGone(err, invalid error) bool {
	return errors.Is(err, fs.ErrNotExist) || (invalid != nil && errors.Is(err, invalid))
}

// setGone records whether the file of the record with this FilePath is gone.
func (s *Session) setGone(path string, gone bool) {
	if !gone {
		delete(s.gone, path)
		return
	}

	if s.gone == nil {
		s.gone = map[string]bool{}
	}
	s.gone[path] = true
}

// bookOpened records what opening the book of a record from the list told
// about its file: err is the error of the open, nil if it opened. What the
// look at the files found before is taken first, so that it does not undo
// this later.
func (s *Session) bookOpened(path string, err error) {
	s.takeFileChecks()
	s.setGone(path, fileGone(err, nameInvalid))
}

// anyGone tells whether the file of a book of the library is gone, whatever
// the filter lets through.
func (s *Session) anyGone() bool {
	if len(s.gone) == 0 {
		return false
	}

	for _, book := range s.library.Books() {
		if s.gone[book.FilePath] {
			return true
		}
	}
	return false
}

// LibraryGone tells whether the file of the book in a row of the list of the
// library is gone, as far as the session knows (see LibraryList). It is
// false for a row outside the list.
func (s *Session) LibraryGone(row int) bool {
	book, ok := LibraryBookAt(s.library, row)

	return ok && s.gone[book.FilePath]
}

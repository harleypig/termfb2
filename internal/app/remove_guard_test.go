package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/common"
)

// The library deletes whatever row it is told to, the open book included:
// it does not know which book is open (db.FileDb.DeleteBookByIndex). No
// way through the session deletes the open book's record (#160 - the guard
// stays in the session): not the question, not an answer without one, not
// an answer about a book that has become the open book since it was asked
// about. Red if RemoveAskedBook removes the asked record without asking
// checkBookRemovable again.
func TestRemoveNeverDeletesTheOpenBook(t *testing.T) {
	dir := t.TempDir()
	books := func() []common.BookRecord {
		return []common.BookRecord{
			{Id: "1", FilePath: filepath.Join(dir, "open.fb2"), Title: "Villette"},
			{Id: "2", FilePath: filepath.Join(dir, "other.fb2"), Title: "Shirley"},
		}
	}
	const refused = "is open in the reader and cannot be removed from the library"

	t.Run("asked about the open book", func(t *testing.T) {
		fake := &fakeDb{books: books()}
		s := &Session{library: fake, file: filepath.Join(dir, "open.fb2")}
		if _, ask, err := s.AskRemoveBook(0); ask || err == nil || !strings.Contains(err.Error(), refused) {
			t.Errorf("AskRemoveBook(0) = %v, %v; want it refused", ask, err)
		}
		if _, err := s.RemoveAskedBook(); err == nil {
			t.Errorf("RemoveAskedBook after a refused question: no error")
		}
		if len(fake.deleted) != 0 {
			t.Errorf("rows %v were deleted; want none", fake.deleted)
		}
	})

	t.Run("no question", func(t *testing.T) {
		fake := &fakeDb{books: books()}
		s := &Session{library: fake, file: filepath.Join(dir, "open.fb2")}
		if _, err := s.RemoveAskedBook(); err == nil {
			t.Errorf("RemoveAskedBook without a question: no error")
		}
		if len(fake.deleted) != 0 {
			t.Errorf("rows %v were deleted; want none", fake.deleted)
		}
	})

	t.Run("the asked book is open by the answer", func(t *testing.T) {
		fake := &fakeDb{books: books()}
		s := &Session{library: fake, file: filepath.Join(dir, "open.fb2")}
		if _, ask, err := s.AskRemoveBook(1); !ask || err != nil {
			t.Fatalf("AskRemoveBook(1) = %v, %v; want the question", ask, err)
		}
		s.file = filepath.Join(dir, "other.fb2")
		if _, err := s.RemoveAskedBook(); err == nil || !strings.Contains(err.Error(), refused) {
			t.Errorf("RemoveAskedBook error = %v, want it refused", err)
		}
		if len(fake.deleted) != 0 {
			t.Errorf("rows %v were deleted; want none", fake.deleted)
		}
	})
}

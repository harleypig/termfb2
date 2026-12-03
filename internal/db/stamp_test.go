package db

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/harleypig/termreader/internal/common"
)

// The mark of a place and the size and the time of the book's file, kept
// with the place (issue #173).

// recordV080 is a record as v0.8.0 reads it: its BookRecord had these
// fields and no others, and it decoded records without
// DisallowUnknownFields.
type recordV080 struct {
	FilePath       string
	Id             string
	Added          string
	Completed      string
	LineLast       int
	LineTotal      int
	AtEnd          bool `json:",omitempty"`
	FirstName      string
	LastName       string
	Title          string
	Sequence       string
	SequenceNumber string `json:",omitempty"`
	Language       string
	Genre          string
}

const idStamp = "00000000-0000-4000-8000-000000000173"

// A place with a mark and a file is saved beside the line, inside Place,
// and v0.8.0 still reads the record: every field it has, as it was.
func TestStampIsSavedBesideTheLine(t *testing.T) {
	dir := t.TempDir()
	d := openDb(t, dir)
	place := common.Place{Paragraph: 12, Offset: 345, Mark: "0123456789abcdef.fedcba9876543210.", FileSize: 4567, FileTime: "2026-12-02T10:11:12.123456789Z"}
	info := common.BookRecord{Title: "Foundation", LastName: "Asimov", Sequence: "Foundation", SequenceNumber: "1"}
	if err := d.SaveBookPlace(pathFoundation, 40, 100, place, true, true, &info); err != nil {
		t.Fatal(err)
	}
	b, _ := d.BookByFilePath(pathFoundation)
	data, err := os.ReadFile(filepath.Join(booksDir(dir), b.Id+recordExt))
	if err != nil {
		t.Fatal(err)
	}

	var old recordV080
	if err := json.Unmarshal(data, &old); err != nil {
		t.Fatalf("v0.8.0 cannot read the record: %v\n%s", err, data)
	}
	want := recordV080{
		FilePath: pathFoundation, Id: b.Id, Added: b.Added, Completed: b.Completed, LineLast: 40, LineTotal: 100,
		AtEnd: true, LastName: "Asimov", Title: "Foundation", Sequence: "Foundation", SequenceNumber: "1",
	}
	if old != want {
		t.Errorf("v0.8.0 reads %+v, want %+v", old, want)
	}

	// the fields v0.8.0 has keep their order: the new ones are in Place
	var keys []string
	dec := json.NewDecoder(bytes.NewReader(data))
	if _, err := dec.Token(); err != nil {
		t.Fatal(err)
	}
	for dec.More() {
		key, _ := dec.Token()
		keys = append(keys, key.(string))
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			t.Fatal(err)
		}
	}
	wantKeys := []string{"FilePath", "Id", "Added", "Completed", "LineLast", "LineTotal", "Place", "AtEnd", "FirstName", "LastName", "Title", "Sequence", "SequenceNumber", "Language", "Genre"}
	if !reflect.DeepEqual(keys, wantKeys) {
		t.Errorf("fields %v, want %v", keys, wantKeys)
	}

	if got, _ := openDb(t, dir).BookByFilePath(pathFoundation); got.Place == nil || *got.Place != place {
		t.Errorf("read back %v, want %+v", got.Place, place)
	}
}

// NoteBookFile: a place with the size and the time of the file is
// compared with them; a record of an earlier version with the time of the
// record. A changed file is not read to its end, and the next save of the
// place, with the file as it is now, makes it read again.
func TestNoteBookFile(t *testing.T) {
	saved := time.Date(2026, 12, 2, 10, 11, 12, 123456789, time.UTC)
	stamped := common.Place{Paragraph: 1, Mark: "a..", FileSize: 4567, FileTime: saved.Format(time.RFC3339Nano)}

	tests := []struct {
		name    string
		place   *common.Place
		size    int64
		modTime time.Time
		changed bool
	}{
		{"the same file", &stamped, 4567, saved, false},
		{"the same file, in another time zone", &stamped, 4567, saved.In(time.FixedZone("x", 3600)), false},
		{"larger", &stamped, 5000, saved, true},
		{"newer, the same size", &stamped, 4567, saved.Add(time.Nanosecond), true},
		{"older, the same size", &stamped, 4567, saved.Add(-time.Second), true},
		{"earlier version, file older than the record", nil, 1, saved.Add(-time.Hour), false},
		{"earlier version, file newer than the record", nil, 1, saved.Add(time.Hour), true},
		{"place of #156, file newer than the record", &common.Place{Paragraph: 1}, 1, saved.Add(time.Hour), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeRecord(t, dir, common.BookRecord{
				Id: idStamp, FilePath: pathFoundation, Title: "Foundation", Added: "2020-01-02T03:04:05Z",
				Completed: "2020-01-03T03:04:05Z", LineLast: 90, LineTotal: 100, AtEnd: true, Place: tt.place,
			})
			if err := os.Chtimes(filepath.Join(booksDir(dir), idStamp+recordExt), saved, saved); err != nil {
				t.Fatal(err)
			}
			d := openDb(t, dir)
			if got := d.NoteBookFile(pathFoundation, tt.size, tt.modTime); got != tt.changed {
				t.Errorf("NoteBookFile = %v, want %v", got, tt.changed)
			}
			b, _ := d.BookByFilePath(pathFoundation)
			if b.FileChanged != tt.changed || (b.Percent() == 100) == tt.changed || b.Completed == "" {
				t.Errorf("record %+v: FileChanged %v, %d%%; want %v, read to its end %v, still completed", b, b.FileChanged, b.Percent(), tt.changed, !tt.changed)
			}
			if !tt.changed {
				return
			}

			// the place saved again, of the file as it is now
			now := common.Place{Paragraph: 1, Mark: "a..", FileSize: tt.size, FileTime: tt.modTime.UTC().Format(time.RFC3339Nano)}
			if err := d.SaveBookPlace(pathFoundation, 90, 100, now, true, false, nil); err != nil {
				t.Fatal(err)
			}
			for _, lib := range []*FileDb{d, openDb(t, dir)} {
				if b, _ := lib.BookByFilePath(pathFoundation); b.FileChanged || b.Percent() != 100 || b.Place == nil || *b.Place != now {
					t.Errorf("after the save: %+v (place %v), want read to its end at %+v", b, b.Place, now)
				}
			}
			if d.NoteBookFile(pathFoundation, tt.size, tt.modTime) {
				t.Error("after the save the file has changed, want not")
			}
		})
	}
	if (&FileDb{byPath: map[string]*common.BookRecord{}}).NoteBookFile("/no/such/book", 1, saved) {
		t.Error("a book the library does not have has changed, want not")
	}
}

// A record whose file has changed is not sorted as read to its end.
func TestFurtherReadFileChanged(t *testing.T) {
	atEnd := common.BookRecord{LineLast: 90, LineTotal: 100, AtEnd: true}
	changed := atEnd
	changed.FileChanged = true
	almost := common.BookRecord{LineLast: 95, LineTotal: 100}
	lastLine := common.BookRecord{LineLast: 99, LineTotal: 100, FileChanged: true}
	if !furtherRead(&atEnd, &changed) || furtherRead(&changed, &atEnd) {
		t.Error("a record at its end is not further than the same with a changed file")
	}
	if !furtherRead(&almost, &changed) {
		t.Error("95 of 100 is not further than a changed record at 90")
	}
	if furtherRead(&lastLine, &atEnd) || !furtherRead(&atEnd, &lastLine) {
		t.Error("a changed record at its last line is read to its end")
	}
	if furtherRead(&common.BookRecord{FileChanged: true}, &common.BookRecord{}) {
		t.Error("a changed record without lines is read")
	}
}

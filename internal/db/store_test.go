package db

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/common"
	"github.com/harleypig/termreader/internal/testsupport"
)

// A record exactly as golang-scribble wrote it in earlier versions.
const legacyID = "0b0a6f5c-1c9a-4d55-8a4e-3f1d2c7b9e10"
const legacyRecord = `{
	"FilePath": "/books/legacy.fb2",
	"Id": "0b0a6f5c-1c9a-4d55-8a4e-3f1d2c7b9e10",
	"Added": "2018-03-04T05:06:07+02:00",
	"Completed": "",
	"LineLast": 120,
	"LineTotal": 4800,
	"FirstName": "Jane",
	"LastName": "Doe",
	"Title": "Legacy Book",
	"Sequence": "Old Series",
	"Language": "en",
	"Genre": "sf"
}`

func recordFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestReadsAndUpdatesLegacyLibrary(t *testing.T) {
	confDir := t.TempDir()
	booksDir := filepath.Join(confDir, common.DBFILE, common.DBCOLLECTION)
	if err := os.MkdirAll(booksDir, 0755); err != nil {
		t.Fatal(err)
	}
	legacyPath := filepath.Join(booksDir, legacyID+".json")
	if err := os.WriteFile(legacyPath, []byte(legacyRecord), 0644); err != nil {
		t.Fatal(err)
	}

	// Things that are not records must be ignored rather than break loading.
	if err := os.WriteFile(filepath.Join(booksDir, "interrupted.json.tmp"), []byte("{"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(booksDir, "subdir"), 0755); err != nil {
		t.Fatal(err)
	}

	d := openDb(t, confDir)
	if n := len(d.FilteredBooks()); n != 1 {
		t.Fatalf("loaded %d books from a legacy library, want 1", n)
	}
	b, found := d.BookByFilePath("/books/legacy.fb2")
	if !found {
		t.Fatal("legacy book not found by file path")
	}
	want := common.BookRecord{
		FilePath: "/books/legacy.fb2", Id: legacyID, Added: "2018-03-04T05:06:07+02:00",
		LineLast: 120, LineTotal: 4800,
		FirstName: "Jane", LastName: "Doe", Title: "Legacy Book",
		Sequence: "Old Series", Language: "en", Genre: "sf",
	}
	if !reflect.DeepEqual(b, want) {
		t.Errorf("legacy record = %+v, want %+v", b, want)
	}

	// Updating must rewrite the same file, not create a second record.
	d.SaveBookPlace("/books/legacy.fb2", 240, 4800, common.Place{Paragraph: 31, Offset: 7}, false, false, &common.BookRecord{})

	var jsonFiles []string
	for _, name := range recordFiles(t, booksDir) {
		if strings.HasSuffix(name, ".json") {
			jsonFiles = append(jsonFiles, name)
		}
	}
	if len(jsonFiles) != 1 || jsonFiles[0] != legacyID+".json" {
		t.Errorf("record files after update = %v, want only %s.json", jsonFiles, legacyID)
	}

	data, err := os.ReadFile(legacyPath)
	if err != nil {
		t.Fatal(err)
	}
	// The fields are those it had, and the place is added beside them
	// (#118), so that a version that does not know it still reads the line.
	wantFile := strings.Replace(legacyRecord, `"LineLast": 120`, `"LineLast": 240`, 1)
	wantFile = strings.Replace(wantFile, `"LineTotal": 4800,`, "\"LineTotal\": 4800,\n\t\"Place\": {\n\t\t\"Paragraph\": 31,\n\t\t\"Offset\": 7\n\t},", 1)
	if string(data) != wantFile {
		t.Errorf("updated file does not keep the legacy format:\n got  %s\n want %s", data, wantFile)
	}

	d = openDb(t, confDir)
	if b, _ := d.BookByFilePath("/books/legacy.fb2"); b.LineLast != 240 {
		t.Errorf("position after reopen = %d, want 240", b.LineLast)
	}
}

func TestStoreLayout(t *testing.T) {
	confDir := t.TempDir()
	booksDir := filepath.Join(confDir, common.DBFILE, common.DBCOLLECTION)

	d := openDb(t, confDir)
	addBook(d, pathFoundation, "Isaac", "Asimov", "Foundation", "sf", "", 0, 100)

	d = openDb(t, confDir)
	b, found := d.BookByFilePath(pathFoundation)
	if !found {
		t.Fatal("book not found after reopening")
	}

	// One file per book, named after its ID, with no temporary file left.
	if got, want := recordFiles(t, booksDir), b.Id+".json"; len(got) != 1 || got[0] != want {
		t.Errorf("files in %s = %v, want [%s]", booksDir, got, want)
	}

	d.DeleteBookByIndex(0)
	if got := recordFiles(t, booksDir); len(got) != 0 {
		t.Errorf("files left after delete: %v", got)
	}
}

func TestStoreErrors(t *testing.T) {
	s := &jsonStore{dir: filepath.Join(t.TempDir(), "books")}

	if _, err := s.readAll(); err == nil {
		t.Error("readAll on a missing directory returned no error")
	}
	if err := s.write("", struct{}{}); err == nil {
		t.Error("write with an empty ID returned no error")
	}
	if err := s.remove(""); err == nil {
		t.Error("remove with an empty ID returned no error")
	}
	if err := s.remove("missing"); err == nil {
		t.Error("remove of a missing record returned no error")
	}
	if err := s.write("unmarshalable", func() {}); err == nil {
		t.Error("write of a value that cannot be encoded returned no error")
	}
	if _, err := os.Stat(filepath.Join(s.dir, "unmarshalable.json")); !os.IsNotExist(err) {
		t.Error("a failed write left a record file behind")
	}
}

func TestNewID(t *testing.T) {
	uuidV4 := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

	seen := make(map[string]bool)
	for i := 0; i < 1000; i++ {
		id := newID()
		if !uuidV4.MatchString(id) {
			t.Fatalf("newID() = %q, not a version 4 UUID", id)
		}
		if seen[id] {
			t.Fatalf("newID() returned %q twice", id)
		}
		seen[id] = true
	}
}

func TestStoreWriteFailsWhenDirIsAFile(t *testing.T) {
	notADir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notADir, nil, 0644); err != nil {
		t.Fatal(err)
	}
	s := &jsonStore{dir: filepath.Join(notADir, "books")}

	if err := s.write("id", struct{}{}); err == nil {
		t.Error("write into a directory that cannot be created returned no error")
	}
}

func TestStoreAbsentWithOtherStatErrors(t *testing.T) {
	// absent tells "the library directory is not there yet, so the library
	// is empty" from "something is wrong with the place". It looks at the
	// nearest thing that exists, with errors that a real file system gives
	// only on some systems or to some users, so statPath gives them here.
	// Swaps statPath, so not parallel.
	base := t.TempDir()
	dir := filepath.Join(base, "books")
	notFound := func(name string) error {
		return &fs.PathError{Op: "stat", Path: name, Err: fs.ErrNotExist}
	}

	tests := []struct {
		name string
		// stat answers for every path, but for base if baseExists
		stat       func(name string) error
		baseExists bool
		want       bool
	}{
		{
			// The directory exists but cannot be looked at, as on Linux
			// below a directory without the right to search it. That is no
			// empty library: nothing could be saved there either. Goes red
			// if an error other than "not found" is passed over and the
			// walk goes on to the parent, which exists.
			name: "permission denied",
			stat: func(name string) error {
				return &fs.PathError{Op: "stat", Path: name, Err: fs.ErrPermission}
			},
			baseExists: true,
			want:       false,
		},
		{
			// Nothing exists up to the root of the file system, as for a
			// drive that is not there on Windows: the library is empty.
			// Goes red if the root is not noticed, see the bound below.
			name: "nothing up to the root",
			stat: notFound,
			want: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			saved := statPath
			t.Cleanup(func() { statPath = saved })
			statPath = func(name string) (fs.FileInfo, error) {
				// The walk goes up one directory per call, so a deep
				// temporary directory is still far below this. Past it the
				// root was not noticed and the walk would never end.
				calls++
				if calls > 1000 {
					t.Fatalf("absent looked at %d paths, the last %q: the walk does not stop at the root", calls, name)
				}
				if name == base && tt.baseExists {
					return os.Stat(name)
				}
				return nil, tt.stat(name)
			}

			s := &jsonStore{dir: dir}
			if got := s.absent(notFound(dir)); got != tt.want {
				t.Errorf("absent = %v, want %v", got, tt.want)
			}
		})
	}
}

// The same for the last step of a write, putting the temporary file in the
// place of the record, and the reason stays in the chain of the error.
func TestStoreWriteErrorNamesTheDirectory(t *testing.T) {
	s := &jsonStore{dir: filepath.Join(t.TempDir(), "books")}
	// A directory that is not empty in the place of the record: the
	// temporary file is written but cannot replace it.
	testsupport.DirInTheWay(t, filepath.Join(s.dir, "id.json"))

	err := s.write("id", struct{}{})
	if err == nil {
		t.Fatal("write over a directory returned no error")
	}
	msg := err.Error()
	if strings.Contains(msg, ".tmp") || strings.Contains(msg, "id.json") || strings.Contains(msg, "rename") {
		t.Errorf("error %q names the files or the system call of the write", msg)
	}
	if want := "cannot write to " + s.dir + ": "; !strings.HasPrefix(msg, want) {
		t.Errorf("error = %q, want it to begin with %q", msg, want)
	}

	var pathErr *os.PathError
	var linkErr *os.LinkError
	if errors.As(err, &pathErr) || errors.As(err, &linkErr) {
		t.Errorf("error %q still carries the path of the temporary file", msg)
	}
	if errors.Unwrap(err) == nil {
		t.Errorf("error %q has no reason in its chain", msg)
	}
	// the temporary file is not left behind (issue #37)
	if _, statErr := os.Lstat(filepath.Join(s.dir, "id.json.tmp")); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("the temporary file is still there after the failed write: %v", statErr)
	}
}

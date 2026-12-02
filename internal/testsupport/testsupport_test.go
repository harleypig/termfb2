package testsupport

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// What each archive holds, read back with the standard library. Goes red
// if a file is dropped, renamed, reordered, or stored with the wrong
// method.
func TestZip(t *testing.T) {
	for _, tt := range []struct {
		name   string
		build  func(testing.TB, ...string) []byte
		method uint16
	}{{"Zip", Zip, zip.Deflate}, {"StoredZip", StoredZip, zip.Store}} {
		t.Run(tt.name, func(t *testing.T) {
			data := tt.build(t, "a.txt", "first", "dir/b.txt", "second")
			r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, f := range r.File {
				rc, err := f.Open()
				if err != nil {
					t.Fatal(err)
				}
				content, err := io.ReadAll(rc)
				rc.Close()
				if err != nil {
					t.Fatal(err)
				}
				if f.Method != tt.method {
					t.Errorf("%s: method %d, want %d", f.Name, f.Method, tt.method)
				}
				got = append(got, f.Name, string(content))
			}
			if want := []string{"a.txt", "first", "dir/b.txt", "second"}; fmt.Sprint(got) != fmt.Sprint(want) {
				t.Errorf("files %q, want %q", got, want)
			}
		})
	}
}

// fatalTB records a call of Fatalf instead of ending the test.
type fatalTB struct {
	testing.TB
	failed bool
}

func (f *fatalTB) Helper()               {}
func (f *fatalTB) Fatalf(string, ...any) { f.failed = true }
func (f *fatalTB) Fatal(...any)          { f.failed = true }
func (f *fatalTB) TempDir() string       { return f.TB.TempDir() }

// A name without its content is a mistake in the test, not an empty file.
// Goes red if the odd string is passed over.
func TestZipOddStrings(t *testing.T) {
	tb := &fatalTB{TB: t}
	Zip(tb, "a.txt", "first", "b.txt")
	if !tb.failed {
		t.Error("Zip with a name and no content did not fail the test")
	}
}

func TestGzip(t *testing.T) {
	r, err := gzip.NewReader(bytes.NewReader(Gzip(t, []byte("text"))))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(r); err != nil || string(got) != "text" {
		t.Errorf("unpacked %q, %v; want %q", got, err, "text")
	}
}

// TempFile and WriteFile write the content where they say; WriteFile also
// makes the directory. Goes red if either returns another path or does not
// write the content.
func TestFiles(t *testing.T) {
	for name, path := range map[string]string{
		"TempFile":  TempFile(t, "a.txt", []byte("one")),
		"WriteFile": WriteFile(t, filepath.Join(t.TempDir(), "new", "a.txt"), []byte("one")),
	} {
		if got, err := os.ReadFile(path); err != nil || string(got) != "one" || filepath.Base(path) != "a.txt" {
			t.Errorf("%s: %s holds %q, %v; want a.txt holding %q", name, path, got, err, "one")
		}
	}
}

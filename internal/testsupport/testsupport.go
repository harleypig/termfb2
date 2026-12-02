// Package testsupport holds the helpers that the tests of more than one
// package use: files in a temporary directory, and archives built in the
// code. Only tests import it; scripts/ci/duplicate-helpers.sh checks that.
// A helper that one package uses stays in that package's tests.
package testsupport

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

// TempFile writes content to a file called name in a new temporary
// directory of tb and returns its path.
func TempFile(tb testing.TB, name string, content []byte) string {
	tb.Helper()
	p := filepath.Join(tb.TempDir(), name)
	if err := os.WriteFile(p, content, 0o644); err != nil {
		tb.Fatal(err)
	}
	return p
}

// Zip returns a zip archive of files, given as a name and its content, then
// the next name and its content, in that order. The files are compressed.
func Zip(tb testing.TB, files ...string) []byte {
	tb.Helper()
	return archive(tb, zip.Deflate, files)
}

// StoredZip is Zip with files that are not compressed, so that a test can
// find their content in the archive and change it.
func StoredZip(tb testing.TB, files ...string) []byte {
	tb.Helper()
	return archive(tb, zip.Store, files)
}

func archive(tb testing.TB, method uint16, files []string) []byte {
	tb.Helper()
	if len(files)%2 != 0 {
		tb.Fatalf("archive: %d strings, want a name and a content for each file", len(files))
		return nil
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i := 0; i < len(files); i += 2 {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: files[i], Method: method})
		if err != nil {
			tb.Fatal(err)
		}
		if _, err := w.Write([]byte(files[i+1])); err != nil {
			tb.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		tb.Fatal(err)
	}
	return buf.Bytes()
}

// Gzip returns content packed with gzip.
func Gzip(tb testing.TB, content []byte) []byte {
	tb.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(content); err != nil {
		tb.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		tb.Fatal(err)
	}
	return buf.Bytes()
}

// WriteFile writes data to path, making its directory first if there is
// none, and returns path.
func WriteFile(tb testing.TB, path string, data []byte) string {
	tb.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		tb.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		tb.Fatal(err)
	}
	return path
}

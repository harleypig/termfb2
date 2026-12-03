// Package testsupport holds the helpers that the tests of more than one
// package use: files in a temporary directory, archives built in the code,
// text in windows-1251, and a time as the library shows it. Only tests import it; scripts/ci/duplicate-helpers.sh checks that.
// A helper that one package uses stays in that package's tests.
package testsupport

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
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

// UnknownMethod is a compression method of a zip archive that no reader
// knows: 99 marks AES encryption, which archive/zip does not read.
const UnknownMethod uint16 = 99

// UnknownMethodZip is Zip with files packed by UnknownMethod, so that a
// reader finds them in the archive and cannot unpack them. Their content
// is stored as it is.
func UnknownMethodZip(tb testing.TB, files ...string) []byte {
	tb.Helper()
	return archive(tb, UnknownMethod, files)
}

// nopCloser is the writer of UnknownMethod, which stores what it is given.
type nopCloser struct {
	io.Writer
}

func (nopCloser) Close() error { return nil }

func archive(tb testing.TB, method uint16, files []string) []byte {
	tb.Helper()
	if len(files)%2 != 0 {
		tb.Fatalf("archive: %d strings, want a name and a content for each file", len(files))
		return nil
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	zw.RegisterCompressor(UnknownMethod, func(w io.Writer) (io.WriteCloser, error) {
		return nopCloser{w}, nil
	})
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

// Windows1251 encodes a text in windows-1251: ASCII, the Russian letters,
// the em dash and the guillemets, which is all the tests use. Any other
// character fails the test.
func Windows1251(tb testing.TB, text string) []byte {
	tb.Helper()
	out := make([]byte, 0, len(text))
	for _, r := range text {
		switch {
		case r < 0x80:
			out = append(out, byte(r))
		case r >= 'А' && r <= 'я':
			out = append(out, byte(r-'А')+0xC0)
		case r == 'Ё':
			out = append(out, 0xA8)
		case r == 'ё':
			out = append(out, 0xB8)
		case r == '—':
			out = append(out, 0x97)
		case r == '«':
			out = append(out, 0xAB)
		case r == '»':
			out = append(out, 0xBB)
		default:
			tb.Fatalf("no windows-1251 code for %q in this helper", r)
		}
	}
	return out
}

// ShownTime returns a saved time as the library shows it on the machine that
// runs the test: the date and the time to the minute in its local time zone
// (TZ is not read on Windows). A time that cannot be read gives a text no
// screen shows, so the comparison it is made for fails. The exact text in a
// given zone is the test of the app package.
func ShownTime(saved string) string {
	at, err := time.Parse(time.RFC3339, saved)
	if err != nil {
		return "a time that cannot be read: " + saved
	}
	return at.Local().Format("2006-01-02 15:04")
}

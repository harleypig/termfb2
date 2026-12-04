package epub

import (
	"archive/zip"
	"bytes"
	"io"
	"testing"
)

// withDeclaredSize returns the archive data with the size the archive
// declares for the file name changed to size, and nothing else changed:
// the bytes of the file are copied as they are, compressed.
func withDeclaredSize(t *testing.T, data []byte, name string, size uint64) []byte {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	found := false
	for _, f := range r.File {
		header := f.FileHeader
		if f.Name == name {
			header.UncompressedSize64, found = size, true
		}
		raw, err := f.OpenRaw()
		if err != nil {
			t.Fatal(err)
		}
		dst, err := w.CreateRaw(&header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(dst, raw); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatalf("no file %s in the archive", name)
	}
	return out.Bytes()
}

// A stylesheet whose archive entry declares a size that is not what it
// holds (#160): the stylesheets after it are read as before.
//
// Declared over maxStyleSize, holding little: passed over unread, so it
// costs the bound nothing and the three after it, which fill the bound
// exactly, are read. Red if the declared size is not looked at: the sheet
// is read until the archive reports it short, which costs what it holds,
// and the last of the three no longer fits (".bb.").
//
// Declared small, holding more: the zip reader stops at the size declared
// and reports the entry broken, so the sheet is not used and costs at most
// what it declares; the three after it are read. This pins what the skip
// above relies on, that a sheet cannot unpack past what it declares. Red
// with a reader that does not stop there (tried: the raw entry through
// compress/flate): the whole sheet is read and used ("bbbb").
//
// What it does not cover: an entry whose compressed bytes are themselves
// hostile (a deflate bomb) is TestBoxStylesheetTotalBounded's and the zip
// reader's; this only changes the declared size.
func TestBoxStylesheetDeclaredSizeLies(t *testing.T) {
	const size = 1000
	t.Run("declares huge, holds little", func(t *testing.T) {
		setStyleTotal(t, 3*size)
		data := withDeclaredSize(t, sheetsBook(t, 4, size), "OEBPS/s0.css", maxStyleSize+1)
		if got, want := boxed(t, data), ".bbb"; got != want {
			t.Errorf("%s, want %s", got, want)
		}
	})
	t.Run("declares exactly the most, holds little", func(t *testing.T) {
		// Read, as one of maxStyleSize is: the zip reader finds it short
		// and it is not used, but it costs what it held. Red if the skip
		// begins one byte early (< for <=): it costs nothing (".bbb").
		setStyleTotal(t, 3*size)
		data := withDeclaredSize(t, sheetsBook(t, 4, size), "OEBPS/s0.css", maxStyleSize)
		if got, want := boxed(t, data), ".bb."; got != want {
			t.Errorf("%s, want %s", got, want)
		}
	})
	t.Run("declares small, holds more", func(t *testing.T) {
		// The bound leaves room for the three and half of the first: red
		// as well if the first cost all it holds.
		setStyleTotal(t, 3*size+size/2)
		data := withDeclaredSize(t, sheetsBook(t, 4, size), "OEBPS/s0.css", size/2)
		if got, want := boxed(t, data), ".bbb"; got != want {
			t.Errorf("%s, want %s", got, want)
		}
	})
}

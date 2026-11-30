package app

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/harleypig/termfb2/internal/common"
	fbutils "github.com/harleypig/termfb2/internal/fb2text"
)

const sampleBook = "testdata/sample.fb2"

func checkSampleInfo(t *testing.T, info fbutils.BookInfo) {
	t.Helper()
	want := fbutils.BookInfo{
		FirstName: "Jane",
		LastName:  "Doe",
		Title:     "Sample Book",
		Sequence:  "Samples",
		Language:  "en",
		Genre:     "sf",
	}
	if info != want {
		t.Errorf("book info = %+v, want %+v", info, want)
	}
}

// These tests exercise the fb2text dependency the same way main() does, so a
// broken or replaced parser is caught here.

func TestParseSampleBook(t *testing.T) {
	info, lines := fbutils.ParseBook(sampleBook, true)
	checkSampleInfo(t, info)
	if len(lines) == 0 {
		t.Fatal("ParseBook returned no body lines")
	}

	for _, justify := range []bool{false, true} {
		for _, width := range []int{25, 40, 80} {
			formatted := fbutils.FormatBook(lines, width, justify)
			if len(formatted) == 0 {
				t.Fatalf("FormatBook(width=%d, justify=%v) returned no lines", width, justify)
			}
			for i, line := range formatted {
				if n := utf8.RuneCountInString(line); n > width {
					t.Errorf("width=%d justify=%v: line %d is %d runes: %q", width, justify, i, n, line)
				}
				if strings.Contains(line, "{{") {
					t.Errorf("width=%d justify=%v: line %d has a format marker: %q", width, justify, i, line)
				}
			}

			text := strings.Join(formatted, "\n")
			for _, want := range []string{"Chapter One", "lazy", "emphasised", "strong", "Final paragraph."} {
				if !strings.Contains(text, want) {
					t.Errorf("width=%d justify=%v: formatted text is missing %q", width, justify, want)
				}
			}
		}
	}
}

func TestParseBookInfoOnly(t *testing.T) {
	info, lines := fbutils.ParseBook(sampleBook, false)
	checkSampleInfo(t, info)
	if len(lines) != 0 {
		t.Errorf("parseBody=false returned %d body lines, want 0", len(lines))
	}
}

func TestParseZippedBook(t *testing.T) {
	raw, err := os.ReadFile(sampleBook)
	if err != nil {
		t.Fatal(err)
	}

	zipPath := filepath.Join(t.TempDir(), "sample.fb2.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("sample.fb2")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	info, lines := fbutils.ParseBook(zipPath, true)
	checkSampleInfo(t, info)
	if len(lines) == 0 {
		t.Error("ParseBook returned no body lines for a zipped book")
	}
}

func TestParseWindows1251Book(t *testing.T) {
	// "Привет" encoded as windows-1251.
	title := []byte{0xCF, 0xF0, 0xE8, 0xE2, 0xE5, 0xF2}
	var book []byte
	book = append(book, `<?xml version="1.0" encoding="windows-1251"?>
<FictionBook><description><title-info><book-title>`...)
	book = append(book, title...)
	book = append(book, `</book-title></title-info></description>
<body><section><p>`...)
	book = append(book, title...)
	book = append(book, `</p></section></body></FictionBook>`...)

	bookPath := filepath.Join(t.TempDir(), "cp1251.fb2")
	if err := os.WriteFile(bookPath, book, 0o644); err != nil {
		t.Fatal(err)
	}

	info, lines := fbutils.ParseBook(bookPath, true)
	if info.Title != "Привет" {
		t.Errorf("title = %q, want %q", info.Title, "Привет")
	}
	if text := strings.Join(lines, "\n"); !strings.Contains(text, "Привет") {
		t.Errorf("body %q does not contain the decoded text", text)
	}
}

func TestParseMissingBook(t *testing.T) {
	info, lines := fbutils.ParseBook(filepath.Join(t.TempDir(), "missing.fb2"), true)
	if info != (fbutils.BookInfo{}) {
		t.Errorf("info = %+v, want empty", info)
	}
	if len(lines) != 0 {
		t.Errorf("got %d lines, want 0", len(lines))
	}
	if formatted := fbutils.FormatBook(lines, 40, false); len(formatted) != 0 {
		t.Errorf("FormatBook of an empty book returned %d lines, want 0", len(formatted))
	}
}

func TestTitleForBook(t *testing.T) {
	tests := []struct {
		name string
		info fbutils.BookInfo
		want string
	}{
		{"full name", fbutils.BookInfo{FirstName: "Jane", LastName: "Doe", Title: "Sample"}, "J.Doe - Sample"},
		{"no first name", fbutils.BookInfo{LastName: "Doe", Title: "Sample"}, "Doe - Sample"},
		{"non-ASCII initial", fbutils.BookInfo{FirstName: "Лев", LastName: "Толстой", Title: "Война и мир"}, "Л.Толстой - Война и мир"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := TitleForBook(tt.info); got != tt.want {
				t.Errorf("TitleForBook() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGetBookColumnText(t *testing.T) {
	book := common.BookRecord{
		FilePath:  "/books/sample.fb2",
		Added:     "2024-01-02T03:04:05Z",
		Completed: "2024-02-03T04:05:06Z",
		LineLast:  25,
		LineTotal: 200,
		FirstName: "Jane",
		LastName:  "Doe",
		Title:     "Sample Book",
		Sequence:  "Samples",
		Genre:     "sf",
	}
	want := []string{
		"Doe, Jane",
		"Sample Book",
		"12%",
		"Samples",
		"sf",
		"2024-01-02T03:04:05Z",
		"2024-02-03T04:05:06Z",
		"/books/sample.fb2",
		"", // out of range column
	}
	for col, w := range want {
		if got := GetBookColumnText(book, col); got != w {
			t.Errorf("column %d = %q, want %q", col, got, w)
		}
	}

	book.LineTotal = 0
	if got := GetBookColumnText(book, 2); got != "0%" {
		t.Errorf("percent with zero total = %q, want %q", got, "0%")
	}
}

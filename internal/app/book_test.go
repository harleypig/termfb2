package app

import (
	"testing"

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

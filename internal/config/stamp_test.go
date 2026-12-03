package config

import (
	"bufio"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/common"
)

// readV080 reads a last file as v0.8.0 does: the name, the line and the
// number of lines, one line each, and nothing after them.
func readV080(t *testing.T, path string) (file string, position, length int) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	var lines []string
	for range 3 {
		scanner.Scan()
		lines = append(lines, strings.TrimSpace(scanner.Text()))
	}
	position, _ = strconv.Atoi(lines[1])
	length, _ = strconv.Atoi(lines[2])
	return lines[0], position, length
}

// The mark of the place and the size and the time of the book's file are
// three lines after the five of the place (issue #173): v0.8.0 reads the
// three it knows, the version of #156 the five it knows, and this one all.
func TestLastFileInfoStamp(t *testing.T) {
	dir := t.TempDir()
	conf := &Config{confPath: dir}
	place := &common.Place{Paragraph: 42, Offset: 1234, Mark: "0123456789abcdef..fedcba9876543210", FileSize: 98765, FileTime: "2026-12-02T10:11:12.5Z"}
	last := LastFileInfo{File: "book.fb2", Position: 7, Length: 300, Place: place}
	if err := conf.SaveLastFileInfo(last); err != nil {
		t.Fatal(err)
	}
	lastPath := filepath.Join(dir, common.LASTFILE)
	want := "book.fb2\n7\n300\n42\n1234\n0123456789abcdef..fedcba9876543210\n98765\n2026-12-02T10:11:12.5Z\n"
	if data, err := os.ReadFile(lastPath); err != nil || string(data) != want {
		t.Errorf("last file = %q (error %v), want %q", data, err, want)
	}
	if file, position, length := readV080(t, lastPath); file != "book.fb2" || position != 7 || length != 300 {
		t.Errorf("v0.8.0 reads %q at %d of %d, want book.fb2 at 7 of 300", file, position, length)
	}
	if got := conf.ReadLastFileInfo(); !reflect.DeepEqual(got, last) {
		t.Errorf("read back %+v (place %+v), want %+v", got, got.Place, *place)
	}

	// a mark alone, a file alone
	for _, p := range []common.Place{
		{Paragraph: 1, Offset: 2, Mark: "a.b.c"},
		{Paragraph: 1, Offset: 2, FileSize: 5, FileTime: "2026-12-02T10:11:12Z"},
	} {
		last.Place = &p
		if err := conf.SaveLastFileInfo(last); err != nil {
			t.Fatal(err)
		}
		if got := conf.ReadLastFileInfo(); !reflect.DeepEqual(got, last) {
			t.Errorf("read back %+v, want %+v", *got.Place, p)
		}
	}

	// what is not a size leaves the place without a file
	for _, content := range []string{
		"book.fb2\n7\n300\n42\n1234\nm\nx\n2026-12-02T10:11:12Z\n",
		"book.fb2\n7\n300\n42\n1234\nm\n-5\n2026-12-02T10:11:12Z\n",
		"book.fb2\n7\n300\n42\n1234\nm\n5\n",
	} {
		if err := os.WriteFile(lastPath, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		want := common.Place{Paragraph: 42, Offset: 1234, Mark: "m"}
		if got := conf.ReadLastFileInfo(); got.Place == nil || *got.Place != want {
			t.Errorf("%q: place %v, want %+v", content, got.Place, want)
		}
	}
}

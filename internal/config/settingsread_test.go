package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/common"
)

// The list of problems of a settings file is bounded (#160): a file of a
// million wrong lines printed a line for each, 354 MiB. The first
// maxProblems are listed, then one line counts the rest; a read error after
// them is still told. A line that is no option is quoted cut short.
//
// Goes red if every problem is listed, if the count of the rest is wrong
// or missing, if a problem that fits the bound is counted instead of
// listed, or if a line of 64 KiB is quoted whole.
func TestReadOptionsProblemsBounded(t *testing.T) {
	for _, c := range []struct {
		wrong     int
		wantLines int
		wantLast  string
	}{
		{maxProblems, maxProblems, fmt.Sprintf("%d:", maxProblems)},
		{maxProblems + 1, maxProblems + 1, "1 more problem is not listed"},
		{maxProblems + 1000, maxProblems + 1, "1000 more problems are not listed"},
	} {
		t.Run(fmt.Sprint(c.wrong), func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, strings.Repeat("nonsense\n", c.wrong))
			problems := mustInitConfigIn(t, dir).Problems()
			if len(problems) != c.wantLines {
				t.Fatalf("%d problems, want %d", len(problems), c.wantLines)
			}
			if last := problems[len(problems)-1].String(); !strings.Contains(last, c.wantLast) {
				t.Errorf("last problem %q, want it to hold %q", last, c.wantLast)
			}
		})
	}

	t.Run("a long line", func(t *testing.T) {
		dir := t.TempDir()
		writeConfig(t, dir, strings.Repeat("é", 30000)+"\n")
		problems := mustInitConfigIn(t, dir).Problems()
		want := `"` + strings.Repeat("é", maxQuoted) + `…" ` + notAnOption
		if len(problems) != 1 || problems[0].Text != want {
			t.Errorf("problems %.200v, want one: %.200q", problems, want)
		}
	})
}

// The read of the settings at start and the settings screen's are tried
// again while the file is refused as in use, as the save's read is (#160):
// Windows can refuse to open the file while another process replaces it.
// The refusal is made here, so the test means the same on every system:
// the errors of renameInUse are made to hold the one refused with.
//
// Goes red if either read gives up at the first refusal: the start then
// reports "cannot read the settings", or the screen takes justify for the
// default.
func TestSettingsReadsRefusedWhileInUse(t *testing.T) {
	inUse := errors.New("in use by another process")
	savedInUse, savedOpen := renameInUse, openFile
	t.Cleanup(func() { renameInUse, openFile = savedInUse, savedOpen })
	renameInUse = []error{inUse}

	calls := 0
	refuseTwice := func(path string) (*os.File, error) {
		calls++
		if calls%3 != 0 {
			return nil, &fs.PathError{Op: "open", Path: path, Err: inUse}
		}
		return os.Open(path)
	}
	openFile = refuseTwice

	dir := t.TempDir()
	writeConfig(t, dir, "justify = 1\n")
	conf := mustInitConfigIn(t, dir)
	if !conf.Justify || conf.Problems() != nil || calls != 3 {
		t.Fatalf("start: justify %v, problems %v, %d opens; want on, none, 3", conf.Justify, conf.Problems(), calls)
	}

	calls = 0
	for _, s := range conf.Settings() {
		if s.Name == "justify" && s.Source != SourceFile {
			t.Errorf("justify's source %v after the screen's read was refused, want the file", s.Source)
		}
	}
	if calls != 3 {
		t.Errorf("%d opens by the screen, want 3", calls)
	}
}

// A value this reader took from the settings file keeps the file as its
// source when the file cannot be read now (#160): it came from the file at
// start, which is still what the reader runs with. A file taken away since
// sets nothing, as before, and SettingsUnread still tells only of the start.
//
// Goes red if a value read at start shows as the default once the file
// cannot be read, if a line that set nothing at start (a wrong value) is
// counted as setting it, or if a file that is gone still counts as setting
// its options.
func TestSettingsSourceWhenTheFileCannotBeRead(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, "justify = 1\nreaderPages = sideways\n")
	conf := mustInitConfigIn(t, dir)
	path := filepath.Join(dir, common.CONFIGFILE)

	sources := func() map[string]Source {
		got := map[string]Source{}
		for _, s := range conf.Settings() {
			got[s.Name] = s.Source
		}
		return got
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	got := sources()
	if got["justify"] != SourceFile || got["readerPages"] != SourceDefault {
		t.Errorf("unreadable: justify %v, readerPages %v; want the file, the default", got["justify"], got["readerPages"])
	}
	if conf.SettingsUnread() {
		t.Error("SettingsUnread after the file became unreadable since the start")
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if got := sources(); got["justify"] != SourceDefault {
		t.Errorf("file gone: justify %v, want the default", got["justify"])
	}
}

// A save reads no file larger than maxSettingsFile (#160): it holds the
// file whole and its new text beside it, 2.1 GB for a file with a line of
// 1 GiB. The refusal says why and leaves the file as it was; a file of
// exactly maxSettingsFile bytes is saved.
//
// Goes red if the bound is off by one either way, if the save reads the
// large file whole, or if its refusal is not a *SettingsWriteError.
func TestSaveSettingsFileTooLarge(t *testing.T) {
	if testing.Short() {
		t.Skip("writes 16 MiB")
	}
	for _, c := range []struct {
		size  int64
		saved bool
	}{{maxSettingsFile, true}, {maxSettingsFile + 1, false}} {
		t.Run(fmt.Sprint(c.size), func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, "")
			path := filepath.Join(dir, common.CONFIGFILE)
			// A file of NUL bytes: one long line, which a save keeps as it is.
			if err := os.Truncate(path, c.size); err != nil {
				t.Fatal(err)
			}
			conf := mustInitConfigIn(t, dir)

			_, _, err := conf.SaveSettings([]Change{{"justify", "on"}})
			info, statErr := os.Stat(path)
			if statErr != nil {
				t.Fatal(statErr)
			}
			if c.saved {
				if err != nil || info.Size() <= c.size {
					t.Errorf("err %v, size %d; want it saved", err, info.Size())
				}
				return
			}
			var writeErr *SettingsWriteError
			if !errors.As(err, &writeErr) || !errors.Is(err, errSettingsTooLarge) || info.Size() != c.size {
				t.Errorf("err %v, size %d; want the refusal and the file unchanged", err, info.Size())
			}
			if err != nil && !strings.Contains(err.Error(), "larger than 16 MiB") {
				t.Errorf("message %q does not give the bound", err)
			}
		})
	}
}

// The settings screen reads the file line by line, as the start does
// (#160): it read it whole before, about its size again in memory. A file
// past maxSettingsFile is read too, to its last line.
//
// Goes red if Settings holds the file whole (it then allocates more than
// the file's 17 MiB), or stops before a line at the end of a large file.
func TestSettingsReadsALargeFileLineByLine(t *testing.T) {
	if testing.Short() {
		t.Skip("reads 17 MiB")
	}
	dir := t.TempDir()
	writeConfig(t, dir, "")
	file, err := os.OpenFile(filepath.Join(dir, common.CONFIGFILE), os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	// NUL bytes, as the file has a hole there, and then the line
	_, err = file.WriteAt([]byte("\njustify = 1\n"), 17<<20)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		t.Fatal(err)
	}
	conf := mustInitConfigIn(t, dir)

	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	settings := conf.Settings()
	runtime.ReadMemStats(&after)

	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 4<<20 {
		t.Errorf("Settings allocated %d bytes for a file of 17 MiB, want less than 4 MiB", allocated)
	}
	for _, s := range settings {
		if s.Name == "justify" && s.Source != SourceFile {
			t.Errorf("justify's source %v, want the file: its line is the last", s.Source)
		}
	}
}

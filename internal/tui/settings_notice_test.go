package tui

import (
	"io/fs"
	"math"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
	cf "github.com/harleypig/termreader/internal/config"
)

// A notice of the settings screen that names a file and does not fit (issue
// #168): the path gives way at its start, the name of the file stays, and
// the words before the path stay whole.

// longConfPath is a settings file deep enough not to fit in a line of 80 or
// 120 cells after the words of a notice.
var longConfPath = "/home/somebody/" + strings.Repeat("a-long-directory/", 7) + "termreader.conf"

// cells returns the number of cells text takes in the terminal.
func cells(text string) int {
	_, used := cut(text, math.MaxInt, ansi.GraphemeWidth)
	return used
}

// Goes red if a cut path loses the name of the file, the words before it
// are cut, the line is wider than its room, a two-cell character is split,
// or a control character in the path reaches the terminal.
func TestPathNoticeLine(t *testing.T) {
	for _, before := range []string{"settings saved to", "settings file made:"} {
		for _, room := range []int{78, 118} {
			got := pathNotice{before: before, path: longConfPath}.line(room, ansi.GraphemeWidth)
			if !strings.HasPrefix(got, before+" "+titleEllipsis) || !strings.HasSuffix(got, "/termreader.conf") || cells(got) > room {
				t.Errorf("%s in %d cells: %q (%d cells)", before, room, got, cells(got))
			}
		}
	}

	t.Run("fits", func(t *testing.T) {
		if got := (pathNotice{before: "settings saved to", path: "/c/termreader.conf"}).line(78, ansi.GraphemeWidth); got != "settings saved to /c/termreader.conf" {
			t.Errorf("a notice that fits is %q", got)
		}
	})

	t.Run("two-cell characters", func(t *testing.T) {
		path := "/" + strings.Repeat("目录/", 40) + "termreader.conf"
		for room := 60; room <= 63; room++ {
			got := pathNotice{before: "settings saved to", path: path}.line(room, ansi.GraphemeWidth)
			if !utf8.ValidString(got) || cells(got) > room || !strings.HasSuffix(got, "/termreader.conf") {
				t.Errorf("in %d cells: %q (%d cells)", room, got, cells(got))
			}
		}
	})

	t.Run("control character", func(t *testing.T) {
		esc := string(rune(27))
		got := pathNotice{before: "settings saved to", path: longConfPath[:30] + esc + "]0;owned" + string(rune(7)) + longConfPath[30:]}.line(78, ansi.GraphemeWidth)
		got += pathNotice{before: "settings saved to", path: "/c/" + esc + "]0;x" + string(rune(7)) + "/t.conf"}.line(78, ansi.GraphemeWidth)
		if strings.ContainsAny(got, esc+string(rune(7))) {
			t.Errorf("a control character reaches the terminal: %q", got)
		}
	})
}

// The cannot-save message in rows of the screen: a path longer than a row is
// cut to the room after the words before it (#160), so that the message
// takes two rows at 80 columns, not three; where the name of the file does
// not fit there, the path has a row of its own.
//
// Goes red if the message loses the name of the file, splits the words
// before it, has a row wider than the screen, puts a long path on a row of
// its own where it fits after the words, or squeezes the name of the file
// into a room too small for it.
func TestPathNoticeRows(t *testing.T) {
	n := pathNotice{before: "cannot save the settings to", path: longConfPath, after: ": permission denied; the file is not changed; the changes are kept for this run"}
	for _, width := range []int{25, 78, 118} {
		rows := n.rows(width, ansi.GraphemeWidth)
		joined := strings.Join(rows, "\n")
		if !strings.HasPrefix(joined, "cannot save the") || !strings.Contains(joined, "/termreader.conf:") || !strings.Contains(strings.Join(rows, " "), "kept for this run") {
			t.Errorf("in %d cells:\n%s", width, joined)
		}
		pathRow := false
		for _, row := range rows {
			if cells(row) > width {
				t.Errorf("in %d cells a row takes %d: %q", width, cells(row), row)
			}
			pathRow = pathRow || strings.Contains(row, " "+titleEllipsis) && strings.HasSuffix(row, "/termreader.conf:")
		}
		if !pathRow {
			t.Errorf("in %d cells no row holds the end of the path cut at its start after the words:\n%s", width, joined)
		}
		if width == 78 && len(rows) != 2 {
			t.Errorf("at 80 columns the message takes %d rows:\n%s", len(rows), joined)
		}
	}

	t.Run("no room after the words", func(t *testing.T) {
		n := pathNotice{before: "cannot save the settings, the words before are long, to", path: longConfPath, after: ": denied"}
		rows := n.rows(60, ansi.GraphemeWidth)
		if len(rows) != 3 || !strings.HasPrefix(rows[1], titleEllipsis) || !strings.HasSuffix(rows[1], "/termreader.conf:") || cells(rows[1]) > 60 {
			t.Errorf("in 60 cells:\n%s", strings.Join(rows, "\n"))
		}
	})
}

// The cannot-save message names the settings file once: the reason of the
// system comes without its own copy of a path, a file made beside the
// settings file or the two of a rename.
//
// Goes red if a path of the system's error is in the message, or the
// settings file is not in it once.
func TestSettingsCannotSaveNamesThePathOnce(t *testing.T) {
	for name, reason := range map[string]error{
		"open":   &fs.PathError{Op: "open", Path: longConfPath + ".123.tmp", Err: fs.ErrPermission},
		"rename": &os.LinkError{Op: "rename", Old: longConfPath + ".123.tmp", New: longConfPath, Err: fs.ErrPermission},
	} {
		t.Run(name, func(t *testing.T) {
			s := leavingAt(t)
			d := s.display.saveFailed(&cf.SettingsWriteError{Path: longConfPath, Err: reason}, false)
			got := d.settings.notice.text()
			want := "cannot save the settings to " + longConfPath + ": permission denied; the file is not changed; the changes are kept for this run"
			if got != want {
				t.Errorf("the message is\n%q, want\n%q", got, want)
			}
			if rows := d.settings.notice.rows(78, ansi.GraphemeWidth); len(rows) > 3 {
				t.Errorf("at 80 columns the message takes %d rows:\n%s", len(rows), strings.Join(rows, "\n"))
			}
		})
	}
}

// The bottom line of the reader after a save to a file deep in its
// directories.
//
// Goes red if drawKeyHint cuts the settings notice at its end.
func TestSettingsNoticeKeepsTheFileName(t *testing.T) {
	s := openBook(t, bookOptions{})
	s.display.settingsNotice = pathNotice{before: "settings saved to", path: longConfPath}
	if got := s.bottomText(); !strings.HasPrefix(got, "settings saved to ") || !strings.HasSuffix(got, "termreader.conf") {
		t.Errorf("the bottom line is %q", got)
	}
}

package config

import (
	"strings"
	"testing"
)

// readerMouse, from the file and from the command line (issue #147): select
// leaves the mouse of the reader to the terminal, page takes it, and page is
// the default.
func TestReaderMouseOption(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    bool
	}{
		{"default", "", false},
		{"select", "readerMouse = select\n", true},
		{"page", "readerMouse = page\n", false},
		{"any letter case", "READERMOUSE = Select\n", true},
		{"the last line counts", "readerMouse = select\nreaderMouse = page\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, tt.content)
			conf := &Config{settingsPath: dir}
			if problems := conf.readOptions(); len(problems) != 0 {
				t.Fatalf("problems: %v", problems)
			}
			if conf.MouseSelects != tt.want {
				t.Errorf("MouseSelects = %v, want %v", conf.MouseSelects, tt.want)
			}
		})
	}
}

// A value that is neither select nor page is a problem, and leaves the
// option as it was.
func TestReaderMouseOptionWrongValue(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, "readerMouse = select\nreaderMouse = drag\n")
	conf := &Config{settingsPath: dir}
	problems := conf.readOptions()
	if len(problems) != 1 {
		t.Fatalf("problems = %v, want one", problems)
	}
	if got, want := problems[0].Text, `readerMouse = "drag" is neither select nor page. It stays select`; got != want {
		t.Errorf("problem = %q, want %q", got, want)
	}
	if !conf.MouseSelects {
		t.Error("MouseSelects = false after a wrong value, want what the line before set")
	}
}

// On the command line the option is set over the file, and a wrong value is
// an error.
func TestReaderMouseSetOption(t *testing.T) {
	conf := &Config{}
	if err := conf.SetOption("readerMouse=select"); err != nil {
		t.Fatal(err)
	}
	if !conf.MouseSelects {
		t.Error("MouseSelects = false after -o readerMouse=select")
	}
	err := conf.SetOption("readerMouse=both")
	if err == nil || !strings.Contains(err.Error(), "neither select nor page") {
		t.Errorf("SetOption(readerMouse=both) = %v, want an error naming the values", err)
	}
	if !conf.MouseSelects {
		t.Error("a wrong value changed the option")
	}
}

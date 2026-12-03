package config

import (
	"strings"
	"testing"
)

// readerBoxes, from the file and from the command line (issue #172): on by
// default, and off for whoever wants the text without boxes.
func TestReaderBoxesOption(t *testing.T) {
	tests := []struct {
		name    string
		content string
		off     bool
	}{
		{"default", "", false},
		{"off", "readerBoxes = 0\n", true},
		{"off as a word", "readerBoxes = off\n", true},
		{"on", "readerBoxes = on\n", false},
		{"any letter case", "READERBOXES = False\n", true},
		{"the last line counts", "readerBoxes = 0\nreaderBoxes = 1\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, tt.content)
			conf := &Config{settingsPath: dir, NoBoxes: true}
			if problems := conf.readOptions(); len(problems) != 0 {
				t.Fatalf("problems: %v", problems)
			}
			if conf.NoBoxes != tt.off {
				t.Errorf("NoBoxes = %v, want %v", conf.NoBoxes, tt.off)
			}
		})
	}
}

// A value that is not on or off is a problem, and leaves the option as it
// was.
func TestReaderBoxesOptionWrongValue(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, "readerBoxes = 0\nreaderBoxes = frames\n")
	conf := &Config{settingsPath: dir}
	problems := conf.readOptions()
	if len(problems) != 1 {
		t.Fatalf("problems = %v, want one", problems)
	}
	want := `readerBoxes = "frames" is not on or off; use 1, on or true, or 0, off or false. It stays off`
	if got := problems[0].Text; got != want {
		t.Errorf("problem = %q, want %q", got, want)
	}
	if !conf.NoBoxes {
		t.Error("NoBoxes = false after a wrong value, want what the line before set")
	}
}

// On the command line the option is set over the file, and a wrong value is
// an error.
func TestReaderBoxesSetOption(t *testing.T) {
	conf := &Config{}
	if err := conf.SetOption("readerBoxes=off"); err != nil {
		t.Fatal(err)
	}
	if !conf.NoBoxes {
		t.Error("NoBoxes = false after -o readerBoxes=off")
	}
	err := conf.SetOption("readerBoxes=maybe")
	if err == nil || !strings.Contains(err.Error(), "is not on or off") {
		t.Errorf("SetOption(readerBoxes=maybe) = %v, want an error naming the values", err)
	}
	if !conf.NoBoxes {
		t.Error("a wrong value changed the option")
	}
}

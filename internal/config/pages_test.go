package config

import (
	"strings"
	"testing"
)

// readerPages, from the file and from the command line (issue #121): auto,
// one and two, in any letter case, and auto is the default.
func TestReaderPagesOption(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    Pages
	}{
		{"default", "", PagesAuto},
		{"auto", "readerPages = auto\n", PagesAuto},
		{"one", "readerPages = one\n", PagesOne},
		{"two", "readerPages = two\n", PagesTwo},
		{"any letter case", "READERPAGES = Two\n", PagesTwo},
		{"the last line counts", "readerPages = two\nreaderPages = one\n", PagesOne},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, tt.content)
			conf := &Config{settingsPath: dir}
			if problems := conf.readOptions(); len(problems) != 0 {
				t.Fatalf("problems: %v", problems)
			}
			if conf.Pages != tt.want {
				t.Errorf("Pages = %v, want %v", conf.Pages, tt.want)
			}
		})
	}
}

// A value that is none of auto, one and two is a problem, and leaves the
// option as it was.
func TestReaderPagesOptionWrongValue(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, "readerPages = two\nreaderPages = 3\n")
	conf := &Config{settingsPath: dir}
	problems := conf.readOptions()
	if len(problems) != 1 {
		t.Fatalf("problems = %v, want one", problems)
	}
	if got, want := problems[0].Text, `readerPages = "3" is none of auto, one and two. It stays two`; got != want {
		t.Errorf("problem = %q, want %q", got, want)
	}
	if conf.Pages != PagesTwo {
		t.Errorf("Pages = %v after a wrong value, want what the line before set", conf.Pages)
	}
}

// On the command line the option is set over the file, and a wrong value is
// an error.
func TestReaderPagesSetOption(t *testing.T) {
	conf := &Config{}
	if err := conf.SetOption("readerPages=one"); err != nil {
		t.Fatal(err)
	}
	if conf.Pages != PagesOne {
		t.Errorf("Pages = %v after -o readerPages=one", conf.Pages)
	}
	err := conf.SetOption("readerPages=both")
	if err == nil || !strings.Contains(err.Error(), "none of auto, one and two") {
		t.Errorf("SetOption(readerPages=both) = %v, want an error naming the values", err)
	}
	if conf.Pages != PagesOne {
		t.Error("a wrong value changed the option")
	}
}

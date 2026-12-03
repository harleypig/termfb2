package config

import (
	"strings"
	"testing"
)

// readerSearch, from the file and from the command line (issue #175):
// regexp makes what is typed into the search of the reader a regular
// expression, text keeps it plain text, and text is the default.
func TestReaderSearchOption(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    bool
	}{
		{"default", "", false},
		{"regexp", "readerSearch = regexp\n", true},
		{"text", "readerSearch = text\n", false},
		{"any letter case", "READERSEARCH = RegExp\n", true},
		{"the last line counts", "readerSearch = regexp\nreaderSearch = text\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, tt.content)
			conf := &Config{settingsPath: dir}
			if problems := conf.readOptions(); len(problems) != 0 {
				t.Fatalf("problems: %v", problems)
			}
			if conf.SearchRegexp != tt.want {
				t.Errorf("SearchRegexp = %v, want %v", conf.SearchRegexp, tt.want)
			}
		})
	}
}

// A value that is neither text nor regexp is a problem, and leaves the
// option as it was.
func TestReaderSearchOptionWrongValue(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, "readerSearch = regexp\nreaderSearch = glob\n")
	conf := &Config{settingsPath: dir}
	problems := conf.readOptions()
	if len(problems) != 1 {
		t.Fatalf("problems = %v, want one", problems)
	}
	if got, want := problems[0].Text, `readerSearch = "glob" is neither text nor regexp. It stays regexp`; got != want {
		t.Errorf("problem = %q, want %q", got, want)
	}
	if !conf.SearchRegexp {
		t.Error("SearchRegexp = false after a wrong value, want what the line before set")
	}
}

// On the command line the option is set over the file, and a wrong value is
// an error.
func TestReaderSearchSetOption(t *testing.T) {
	conf := &Config{}
	if err := conf.SetOption("readerSearch=regexp"); err != nil {
		t.Fatal(err)
	}
	if !conf.SearchRegexp {
		t.Error("SearchRegexp = false after -o readerSearch=regexp")
	}
	err := conf.SetOption("readerSearch=words")
	if err == nil || !strings.Contains(err.Error(), "neither text nor regexp") {
		t.Errorf("SetOption(readerSearch=words) = %v, want an error naming the values", err)
	}
	if !conf.SearchRegexp {
		t.Error("a wrong value changed the option")
	}
}

package config

import (
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/fb2text"
)

// readerMaxWidth, from the file and from the command line (issue #163): a
// width of at least the narrowest the book can be formatted for, or 0 or
// nothing for no limit, which is the default.
func TestReaderMaxWidthOption(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    int
	}{
		{"default", "", 0},
		{"a width", "readerMaxWidth = 80\n", 80},
		{"the narrowest", "readerMaxWidth = 20\n", fb2text.MinWidth},
		{"0 is no limit", "readerMaxWidth = 80\nreaderMaxWidth = 0\n", 0},
		{"no value is no limit", "readerMaxWidth = 80\nreaderMaxWidth =\n", 0},
		{"any letter case", "READERMAXWIDTH = 100\n", 100},
		{"the last line counts", "readerMaxWidth = 100\nreaderMaxWidth = 70\n", 70},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, tt.content)
			conf := &Config{settingsPath: dir}
			if problems := conf.readOptions(); len(problems) != 0 {
				t.Fatalf("problems: %v", problems)
			}
			if conf.MaxPageWidth != tt.want {
				t.Errorf("MaxPageWidth = %d, want %d", conf.MaxPageWidth, tt.want)
			}
		})
	}
}

// A width below the narrowest, a negative one and one that is no number
// are problems, and leave the option as it was.
func TestReaderMaxWidthOptionWrongValue(t *testing.T) {
	tests := []struct {
		content string
		want    string
		stays   int
	}{
		{"readerMaxWidth = 80\nreaderMaxWidth = 19\n", `readerMaxWidth = "19" is neither 0 nor a width of 20 or more. It stays 80`, 80},
		{"readerMaxWidth = -5\n", `readerMaxWidth = "-5" is neither 0 nor a width of 20 or more. It stays 0, no limit`, 0},
		{"readerMaxWidth = 60\nreaderMaxWidth = wide\n", `readerMaxWidth = "wide" is neither 0 nor a width of 20 or more. It stays 60`, 60},
	}
	for _, tt := range tests {
		dir := t.TempDir()
		writeConfig(t, dir, tt.content)
		conf := &Config{settingsPath: dir}
		problems := conf.readOptions()
		if len(problems) != 1 {
			t.Fatalf("%q: problems = %v, want one", tt.content, problems)
		}
		if got := problems[0].Text; got != tt.want {
			t.Errorf("problem = %q, want %q", got, tt.want)
		}
		if conf.MaxPageWidth != tt.stays {
			t.Errorf("%q: MaxPageWidth = %d after a wrong value, want %d", tt.content, conf.MaxPageWidth, tt.stays)
		}
	}
}

// On the command line the option is set over the file, and a wrong value is
// an error.
func TestReaderMaxWidthSetOption(t *testing.T) {
	conf := &Config{}
	if err := conf.SetOption("readerMaxWidth=90"); err != nil {
		t.Fatal(err)
	}
	if conf.MaxPageWidth != 90 {
		t.Errorf("MaxPageWidth = %d after -o readerMaxWidth=90", conf.MaxPageWidth)
	}
	err := conf.SetOption("readerMaxWidth=10")
	if err == nil || !strings.Contains(err.Error(), "neither 0 nor a width of 20 or more") {
		t.Errorf("SetOption(readerMaxWidth=10) = %v, want an error naming the values", err)
	}
	if conf.MaxPageWidth != 90 {
		t.Error("a wrong value changed the option")
	}
}

package config

import (
	"strings"
	"testing"
)

// readerParagraphSpace and readerMargin (issue #187): a number from 0 to a
// small limit, 1 by default.
func TestSpacingOptions(t *testing.T) {
	tests := []struct {
		name          string
		content       string
		space, margin int
	}{
		{"default", "", 1, 1},
		{"none", "readerParagraphSpace = 0\nreaderMargin = 0\n", 0, 0},
		{"the most", "readerParagraphSpace = 2\nreaderMargin = 4\n", MaxParagraphSpace, MaxMargin},
		{"any letter case", "READERPARAGRAPHSPACE = 2\nreadermargin = 3\n", 2, 3},
		{"the last line counts", "readerMargin = 3\nreaderMargin = 0\n", 1, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, tt.content)
			conf := &Config{settingsPath: dir}
			if problems := conf.readOptions(); len(problems) != 0 {
				t.Fatalf("problems: %v", problems)
			}
			if conf.ParagraphSpace != tt.space || conf.Margin != tt.margin {
				t.Errorf("space %d margin %d, want %d and %d", conf.ParagraphSpace, conf.Margin, tt.space, tt.margin)
			}
		})
	}
}

// A number out of bounds, no number and nothing are problems, and leave the
// option as it was.
func TestSpacingOptionsWrongValue(t *testing.T) {
	tests := []struct {
		content string
		want    string
		space   int
		margin  int
	}{
		{"readerParagraphSpace = 0\nreaderParagraphSpace = 3\n", `readerParagraphSpace = "3" is not a number from 0 to 2. It stays 0`, 0, 1},
		{"readerParagraphSpace = -1\n", `readerParagraphSpace = "-1" is not a number from 0 to 2. It stays 1`, 1, 1},
		{"readerMargin = 2\nreaderMargin = 5\n", `readerMargin = "5" is not a number from 0 to 4. It stays 2`, 1, 2},
		{"readerMargin = wide\n", `readerMargin = "wide" is not a number from 0 to 4. It stays 1`, 1, 1},
		{"readerMargin =\n", `readerMargin = "" is not a number from 0 to 4. It stays 1`, 1, 1},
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
		if conf.ParagraphSpace != tt.space || conf.Margin != tt.margin {
			t.Errorf("%q: space %d margin %d, want %d and %d", tt.content, conf.ParagraphSpace, conf.Margin, tt.space, tt.margin)
		}
	}
}

// On the command line the options are set over the file, and a wrong value
// is an error.
func TestSpacingSetOption(t *testing.T) {
	conf := &Config{}
	if err := conf.SetOption("readerMargin=3"); err != nil {
		t.Fatal(err)
	}
	if err := conf.SetOption("readerParagraphSpace=2"); err != nil {
		t.Fatal(err)
	}
	if conf.Margin != 3 || conf.ParagraphSpace != 2 {
		t.Errorf("margin %d space %d after -o", conf.Margin, conf.ParagraphSpace)
	}
	err := conf.SetOption("readerMargin=9")
	if err == nil || !strings.Contains(err.Error(), "not a number from 0 to 4") {
		t.Errorf("SetOption(readerMargin=9) = %v, want an error naming the values", err)
	}
	if conf.Margin != 3 {
		t.Error("a wrong value changed the option")
	}
}

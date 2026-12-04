package config

import "testing"

// readerEndSpace (issue #227): a whole number of percent from 0 to 50, 10
// by default, read from the file and from -o; anything else is refused the
// way the other numbers are, and leaves the option as it was.
//
// Goes red if the default is not 10, if 0 or 50 is refused, or if 51, -1, a
// word, a fraction or nothing is taken.
func TestEndSpaceOption(t *testing.T) {
	for _, tt := range []struct {
		content string
		want    int
		problem string
	}{
		{"", 10, ""},
		{"readerEndSpace = 0\n", 0, ""},
		{"readerEndSpace = 1\n", 1, ""},
		{"READERENDSPACE = 50\n", 50, ""},
		{"readerEndSpace = 20\nreaderEndSpace = 51\n", 20, `readerEndSpace = "51" is not a number from 0 to 50. It stays 20`},
		{"readerEndSpace = -1\n", 10, `readerEndSpace = "-1" is not a number from 0 to 50. It stays 10`},
		{"readerEndSpace = ten\n", 10, `readerEndSpace = "ten" is not a number from 0 to 50. It stays 10`},
		{"readerEndSpace = 12.5\n", 10, `readerEndSpace = "12.5" is not a number from 0 to 50. It stays 10`},
		{"readerEndSpace =\n", 10, `readerEndSpace = "" is not a number from 0 to 50. It stays 10`},
		{"readerEndSpace = 10%\n", 10, `readerEndSpace = "10%" is not a number from 0 to 50. It stays 10`},
	} {
		dir := t.TempDir()
		writeConfig(t, dir, tt.content)
		conf := &Config{settingsPath: dir}
		problems := conf.readOptions()
		switch {
		case tt.problem == "" && len(problems) != 0:
			t.Errorf("%q: problems %v, want none", tt.content, problems)
		case tt.problem != "" && (len(problems) != 1 || problems[0].Text != tt.problem):
			t.Errorf("%q: problems %v, want %q", tt.content, problems, tt.problem)
		}
		if conf.EndSpace != tt.want {
			t.Errorf("%q: readerEndSpace %d, want %d", tt.content, conf.EndSpace, tt.want)
		}
	}

	conf := &Config{EndSpace: 10}
	if err := conf.SetOption("readerEndSpace=0"); err != nil || conf.EndSpace != 0 {
		t.Errorf("-o readerEndSpace=0: %v, %d", err, conf.EndSpace)
	}
	for _, value := range []string{"51", "-1", "ten", "", "10%", "5.5"} {
		err := conf.SetOption("readerEndSpace=" + value)
		want := `readerEndSpace = "` + value + `" is not a number from 0 to 50`
		if err == nil || err.Error() != want || conf.EndSpace != 0 {
			t.Errorf("-o readerEndSpace=%s: %v, %d; want %q and 0", value, err, conf.EndSpace, want)
		}
	}
}

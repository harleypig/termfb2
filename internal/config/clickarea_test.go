package config

import "testing"

// readerClickArea (issue #225): a whole number of percent from 0 to 50, 10
// by default, read from the file and from -o; anything else is refused the
// way the other numbers are, and leaves the option as it was.
//
// Goes red if the default is not 10, if 0 or 50 is refused, or if 51, -1, a
// word, a fraction or nothing is taken.
func TestClickAreaOption(t *testing.T) {
	for _, tt := range []struct {
		content string
		want    int
		problem string
	}{
		{"", DefaultClickArea, ""},
		{"readerClickArea = 0\n", 0, ""},
		{"readerClickArea = 1\n", 1, ""},
		{"READERCLICKAREA = 50\n", 50, ""},
		{"readerClickArea = 20\nreaderClickArea = 51\n", 20, `readerClickArea = "51" is not a number from 0 to 50. It stays 20`},
		{"readerClickArea = -1\n", 10, `readerClickArea = "-1" is not a number from 0 to 50. It stays 10`},
		{"readerClickArea = ten\n", 10, `readerClickArea = "ten" is not a number from 0 to 50. It stays 10`},
		{"readerClickArea = 12.5\n", 10, `readerClickArea = "12.5" is not a number from 0 to 50. It stays 10`},
		{"readerClickArea =\n", 10, `readerClickArea = "" is not a number from 0 to 50. It stays 10`},
		{"readerClickArea = 10%\n", 10, `readerClickArea = "10%" is not a number from 0 to 50. It stays 10`},
		// past what an int holds: refused, not wrapped round into the range
		{"readerClickArea = 18446744073709551626\n", 10,
			`readerClickArea = "18446744073709551626" is not a number from 0 to 50. It stays 10`},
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
		if conf.ClickArea != tt.want {
			t.Errorf("%q: readerClickArea %d, want %d", tt.content, conf.ClickArea, tt.want)
		}
	}

	conf := &Config{ClickArea: DefaultClickArea}
	if err := conf.SetOption("readerClickArea=0"); err != nil || conf.ClickArea != 0 {
		t.Errorf("-o readerClickArea=0: %v, %d", err, conf.ClickArea)
	}
	for _, value := range []string{"51", "-1", "ten", "", "10%", "5.5", "18446744073709551626"} {
		err := conf.SetOption("readerClickArea=" + value)
		want := `readerClickArea = "` + value + `" is not a number from 0 to 50`
		if err == nil || err.Error() != want || conf.ClickArea != 0 {
			t.Errorf("-o readerClickArea=%s: %v, %d; want %q and 0", value, err, conf.ClickArea, want)
		}
	}
}

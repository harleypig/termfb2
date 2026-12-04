package config

import (
	"errors"
	"os"
	"strings"
	"testing"
)

// readerEndMark (issue #227): on by default, which shows DefaultEndMark;
// off, written as every on/off option is, shows nothing; any other value
// is the text itself, and a value in double quotes is the text between
// them, so that the words on and off and spaces at the ends can be shown.
// An empty value is refused and leaves the option as it was.
//
// Goes red if the default text is not "--- END OF FILE ---", if off or 0
// still shows a text, if a text is changed (dashes added, letter case or
// inner spaces lost), if the quotes are kept or not taken off, or if an
// empty value is taken.
func TestEndMarkOption(t *testing.T) {
	for _, tt := range []struct {
		content string
		text    string
		plain   bool
		problem string
	}{
		{"", DefaultEndMark, true, ""},
		{"readerEndMark = on\n", DefaultEndMark, true, ""},
		{"readerEndMark = ON\n", DefaultEndMark, true, ""},
		{"readerEndMark = 1\n", DefaultEndMark, true, ""},
		{"readerEndMark = off\n", "", true, ""},
		{"READERENDMARK = 0\n", "", true, ""},
		{"readerEndMark = false\n", "", true, ""},
		{"readerEndMark = * * *\n", "* * *", false, ""},
		{"readerEndMark =   The  End  \n", "The  End", false, ""},
		{"readerEndMark = \"off\"\n", "off", false, ""},
		{"readerEndMark = \"on\"\n", "on", false, ""},
		{"readerEndMark = \"  fin  \"\n", "  fin  ", false, ""},
		{"readerEndMark = \"\"\n", "", false, ""},
		{"readerEndMark = \"a \"quoted\" end\"\n", "a \"quoted\" end", false, ""},
		// one quote alone is text like any other
		{"readerEndMark = \"\n", "\"", false, ""},
		{"readerEndMark = \"open\n", "\"open", false, ""},
		{"readerEndMark = Fin\nreaderEndMark =\n", "Fin", false, `readerEndMark = "" is empty; use on, off or the text to show. It stays "Fin"`},
		{"readerEndMark =\n", DefaultEndMark, true, `readerEndMark = "" is empty; use on, off or the text to show. It stays "on"`},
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
		if got := conf.EndMark.Text(); got != tt.text {
			t.Errorf("%q: the text is %q, want %q", tt.content, got, tt.text)
		}
		if got := conf.EndMark.Plain(); got != tt.plain {
			t.Errorf("%q: Plain() = %v, want %v", tt.content, got, tt.plain)
		}
	}

	conf := &Config{}
	if err := conf.SetOption("readerEndMark=off"); err != nil || conf.EndMark.Text() != "" {
		t.Errorf("-o readerEndMark=off: %v, %q", err, conf.EndMark.Text())
	}
	if err := conf.SetOption("readerEndMark=~ fin ~"); err != nil || conf.EndMark.Text() != "~ fin ~" {
		t.Errorf("-o readerEndMark=~ fin ~: %v, %q", err, conf.EndMark.Text())
	}
	err := conf.SetOption("readerEndMark=")
	if want := `readerEndMark = "" is empty; use on, off or the text to show`; err == nil || err.Error() != want || conf.EndMark.Text() != "~ fin ~" {
		t.Errorf("-o readerEndMark=: %v, %q; want %q and the text as it was", err, conf.EndMark.Text(), want)
	}
}

// The quotes of readerEndMark are its own: a value of another option that
// is in double quotes reads as it did, quotes and all. Goes red if the
// quotes are taken off in setOption for every option.
func TestEndMarkQuotesAreItsOwn(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, "readerTopLine = \"title\"\n")
	conf := &Config{settingsPath: dir}
	problems := conf.readOptions()
	if len(problems) != 1 || !strings.Contains(problems[0].Text, `"\"title\"" is none of`) {
		t.Errorf("readerTopLine in quotes: problems %v, want the quoted name refused as before", problems)
	}
}

// The list of settings: on and off are plain values the list sets and
// saves, written in the spelling of the line they replace; a text is
// listed as it is written, as set in the file, and is not changed through
// the list. Goes red if a text is shown as on, or is overwritten by a
// switch of the list.
func TestEndMarkInTheList(t *testing.T) {
	dir := t.TempDir()
	conf := mustInitConfigIn(t, dir)
	for _, s := range conf.Settings() {
		if s.Name == "readerEndMark" && (s.Expressive || s.Value != "on" || s.Default != "on" || s.Kind != KindOnOff) {
			t.Errorf("the default is listed as %+v", s)
		}
	}

	for _, tt := range []struct {
		value, line, text string
	}{
		{"off", "readerEndMark = off", ""},
		{"on", "readerEndMark = on", DefaultEndMark},
	} {
		path, _, err := conf.SaveSettings([]Change{{"readerEndMark", tt.value}})
		if err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(path)
		// the explanation in the file quotes the option too, after ##
		if !strings.Contains(string(data), "\n"+tt.line+"\n") || strings.Count(string(data), "\nreaderEndMark =") != 1 {
			t.Errorf("saved %s: the file has no line %q, or more than one", tt.value, tt.line)
		}
		conf = mustInitConfigIn(t, dir)
		if got := conf.EndMark.Text(); got != tt.text {
			t.Errorf("saved %s: read back %q, want %q", tt.value, got, tt.text)
		}
	}

	for _, written := range []string{"* * *", `"off"`, `"1"`} {
		writeConfig(t, dir, "readerEndMark = "+written+"\n")
		conf = mustInitConfigIn(t, dir)
		for _, s := range conf.Settings() {
			if s.Name == "readerEndMark" && (!s.Expressive || s.Value != written || s.Source != SourceFile) {
				t.Errorf("readerEndMark = %s is listed as %+v, want it as written, expressive, from the file", written, s)
			}
		}
		var expressive *ExpressiveError
		if _, _, err := conf.SaveSettings([]Change{{"readerEndMark", "off"}}); !errors.As(err, &expressive) {
			t.Errorf("readerEndMark = %s: SaveSettings = %v, want an ExpressiveError", written, err)
		}
		if _, err := conf.WithChanges([]Change{{"readerEndMark", "off"}}, false); !errors.As(err, &expressive) {
			t.Errorf("readerEndMark = %s: WithChanges = %v, want an ExpressiveError", written, err)
		}
		if data, _ := os.ReadFile(conf.SettingsFile()); string(data) != "readerEndMark = "+written+"\n" {
			t.Errorf("readerEndMark = %s: the file was changed: %q", written, data)
		}
	}
}

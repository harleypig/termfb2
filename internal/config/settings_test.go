package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/harleypig/termreader"
	"github.com/harleypig/termreader/internal/common"
)

// settingsNotListed are the options the reader knows that the list leaves
// out on purpose, each with why.
var settingsNotListed = map[string]string{}

// readerOptionNames returns the names of the options the reader takes, from
// the one list setOption reads.
func readerOptionNames() []string {
	names := make([]string, len(readerOptions))
	for i, opt := range readerOptions {
		names[i] = opt.name
	}
	return names
}

// Goes red when an option the reader takes is not taken by setOption, is
// missing from the message for an unknown option, or has no line
// "#name = ..." in the example file (the settings list is
// TestSettingsListEveryOption's).
func TestReaderOptionsEverywhere(t *testing.T) {
	var unknown string
	(&Config{}).setOption("noSuchOption = 1", func(format string, args ...any) {
		unknown = fmt.Sprintf(format, args...)
	}, true)

	for _, name := range readerOptionNames() {
		var problems []string
		report := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }
		if !(&Config{}).setOption(name+" = x", report, true) ||
			(len(problems) > 0 && strings.HasPrefix(problems[0], "unknown option")) {
			t.Errorf("setOption does not take %s: %v", name, problems)
		}

		if !regexp.MustCompile(`[ ,]` + name + `(,| and |$)`).MatchString(unknown) {
			t.Errorf("the message for an unknown option does not name %s: %q", name, unknown)
		}

		if !regexp.MustCompile(`(?m)^#` + name + ` = `).MatchString(termreader.ConfigExample) {
			t.Errorf("the example file has no line \"#%s = ...\"", name)
		}
	}
}

// Goes red when an option the reader knows has neither a row in the list
// nor a reason in settingsNotListed, or a row names no option.
func TestSettingsListEveryOption(t *testing.T) {
	known := readerOptionNames()
	for _, name := range known {
		_, listed := findRow(name)
		if _, why := settingsNotListed[name]; !listed && !why {
			t.Errorf("the reader knows %s, but the list has no row for it and settingsNotListed no reason", name)
		}
	}

	for _, row := range settingRows {
		found := false
		for _, name := range known {
			found = found || name == row.name
		}
		if !found {
			t.Errorf("the list has %s, which the reader does not know", row.name)
		}
	}
}

// Every setting of the list says what it does, in the example's words.
func TestSettingsHelpFromExample(t *testing.T) {
	conf := &Config{settingsPath: t.TempDir(), UseDb: true}
	for _, s := range conf.Settings() {
		if s.Help == "" {
			t.Errorf("%s has no explanation; the example file needs ## lines above #%s = ...", s.Name, s.Name)
		}
		if strings.Contains(s.Help, "##") {
			t.Errorf("%s: the explanation keeps the ##: %q", s.Name, s.Help)
		}
	}

	help := exampleHelp()
	if want := "Save information about all books to the library. The default is on;\n"; !strings.HasPrefix(help["useDb"], want) {
		t.Errorf("useDb help = %q, want it to start %q", help["useDb"], want)
	}
	// the first paragraph only: the pattern form is for the file
	if h := help["readerTopLine"]; strings.Contains(h, "For more") || !strings.HasSuffix(h, "you are in,\nempty for a book without one.") {
		t.Errorf("readerTopLine help = %q, want the first paragraph only", h)
	}
}

// The rest of a setting's explanation, after its first paragraph, comes
// with it for a screen that has room for more (#231): the paragraphs after
// the first, an empty line between two, and nothing for an explanation of
// one paragraph.
//
// Goes red if More holds the first paragraph, loses a paragraph after it,
// or keeps the ## of the file.
func TestSettingsMoreFromExample(t *testing.T) {
	conf := &Config{settingsPath: t.TempDir(), UseDb: true}
	more := map[string]string{}
	for _, s := range conf.Settings() {
		more[s.Name] = s.More
		if strings.Contains(s.More, "##") {
			t.Errorf("%s: the rest of the explanation keeps the ##: %q", s.Name, s.More)
		}
	}
	if more["useDb"] != "" {
		t.Errorf("useDb has one paragraph, and More is %q", more["useDb"])
	}
	m := more["readerTopLine"]
	if !strings.HasPrefix(m, "For more, write a pattern") || strings.Contains(m, "you are in,") {
		t.Errorf("readerTopLine More = %q, want the paragraphs after the first", m)
	}
	if m := more["readerEndMark"]; !strings.HasPrefix(m, "On and off take the same values") {
		t.Errorf("readerEndMark More = %q, want its second paragraph", m)
	}
}

// The defaults of the list are the reader's.
func TestSettingsDefaultsAreTheReaders(t *testing.T) {
	read := &Config{settingsPath: t.TempDir()}
	read.readOptions()
	defaults := defaultConfig()
	for _, row := range settingRows {
		if got, want := row.value(defaults), row.value(read); got != want {
			t.Errorf("%s: the list's default is %q, the reader's %q", row.name, got, want)
		}
	}
}

func TestSettingsValuesAndSources(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, "justify = 1\nreaderPages = One\nreaderMaxWidth = 5\ntextColor = Red\n")
	conf, err := InitConfigIn(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := conf.SetOption("READERMOUSE=select"); err != nil {
		t.Fatal(err)
	}

	type want struct {
		value, def string
		source     Source
		expressive bool
	}
	wants := map[string]want{
		"useDb":                {"on", "on", SourceDefault, false},
		"textColor":            {"red", "default", SourceFile, false},
		"backColor":            {"default", "default", SourceDefault, false},
		"justify":              {"on", "off", SourceFile, false},
		"readerMouse":          {"select", "page", SourceCommandLine, false},
		"readerClickArea":      {"10", "10", SourceDefault, false},
		"readerPages":          {"one", "auto", SourceFile, false},
		"readerMaxWidth":       {"0", "0", SourceDefault, false}, // 5 is not taken
		"readerParagraphSpace": {"1", "1", SourceDefault, false},
		"readerMargin":         {"1", "1", SourceDefault, false},
		"readerTopLine":        {DefaultTopLine, DefaultTopLine, SourceDefault, false},
		"readerSearch":         {"text", "text", SourceDefault, false},
		"readerBoxes":          {"on", "on", SourceDefault, false},
		"readerStyles":         {"on", "on", SourceDefault, false},
		"readerEndMark":        {"on", "on", SourceDefault, false},
		"readerEndSpace":       {"10", "10", SourceDefault, false},
	}

	settings := conf.Settings()
	if len(settings) != len(wants) {
		t.Fatalf("%d settings, want %d", len(settings), len(wants))
	}
	for _, s := range settings {
		got := want{s.Value, s.Default, s.Source, s.Expressive}
		if got != wants[s.Name] {
			t.Errorf("%s: got %+v, want %+v", s.Name, got, wants[s.Name])
		}
		if s.NextStart != (s.Name == "useDb") {
			t.Errorf("%s: NextStart = %v", s.Name, s.NextStart)
		}
	}
}

// A value in a form the list cannot show is listed as set in the file, and
// neither the writer nor WithChanges changes it.
func TestSettingsExpressiveIsSetInTheFile(t *testing.T) {
	for _, tt := range []struct{ line, name, value string }{
		{"readerTopLine = %{title} [%{percent}%%]", "readerTopLine", "title"},
		{"textColor = bold white", "textColor", "red"},
		{"backColor = white red", "backColor", "red"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			content := "# mine\n" + tt.line + "\n"
			writeConfig(t, dir, content)
			conf, err := InitConfigIn(dir)
			if err != nil {
				t.Fatal(err)
			}

			for _, s := range conf.Settings() {
				if s.Name == tt.name && (!s.Expressive || s.Source != SourceFile) {
					t.Errorf("listed as %+v, want expressive and from the file", s)
				}
			}

			var expressive *ExpressiveError
			if _, _, err := conf.SaveSettings([]Change{{tt.name, tt.value}}); !errors.As(err, &expressive) {
				t.Errorf("SaveSettings: %v, want an *ExpressiveError", err)
			}
			if data, _ := os.ReadFile(filepath.Join(dir, common.CONFIGFILE)); string(data) != content {
				t.Errorf("the file was changed: %q", data)
			}
			if _, err := conf.WithChanges([]Change{{tt.name, tt.value}}, false); !errors.As(err, &expressive) {
				t.Errorf("WithChanges: %v, want an *ExpressiveError", err)
			}
		})
	}

	// a plain value given with -o over a pattern in the file: the list
	// shows it as plain, but the writer leaves the pattern's line alone
	dir := t.TempDir()
	content := "readerTopLine = %{title}\n"
	writeConfig(t, dir, content)
	overFile := mustInitConfigIn(t, dir)
	if err := overFile.SetOption("readerTopLine=title"); err != nil {
		t.Fatal(err)
	}
	var expressive *ExpressiveError
	if _, _, err := overFile.SaveSettings([]Change{{"readerTopLine", "pages"}}); !errors.As(err, &expressive) {
		t.Errorf("over a pattern in the file: %v, want an *ExpressiveError", err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, common.CONFIGFILE)); string(data) != content {
		t.Errorf("the pattern's line was changed: %q", data)
	}

	// the writer refuses an expressive value it is given, too
	conf := &Config{settingsPath: t.TempDir(), UseDb: true}
	for _, c := range []Change{
		{"readerTopLine", "%{title}"}, {"textColor", "bold red"}, {"readerMaxWidth", "5"},
		{"readerPages", "three"}, {"unknown", "1"},
	} {
		if _, _, err := conf.SaveSettings([]Change{c}); err == nil {
			t.Errorf("SaveSettings(%v) = nil, want an error", c)
		}
	}
	if entries, _ := os.ReadDir(conf.settingsPath); len(entries) != 0 {
		t.Errorf("a refused change left %d files", len(entries))
	}
}

func TestSettingsPlainTopLine(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, "readerTopLine = Pages, title\n")
	conf, err := InitConfigIn(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range conf.Settings() {
		if s.Name == "readerTopLine" && (s.Value != "pages title" || s.Expressive || s.Kind != KindNames) {
			t.Errorf("got %+v, want the plain value pages title", s)
		}
	}
}

func TestWithChanges(t *testing.T) {
	dir := t.TempDir()
	conf, err := InitConfigIn(dir)
	if err != nil {
		t.Fatal(err)
	}

	changed, err := conf.WithChanges([]Change{{"readerPages", "TWO"}, {"justify", "on"}, {"textColor", "blue"}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if changed.Pages != PagesTwo || !changed.Justify || changed.TextColor != (Colour{Name: ColourBlue}) {
		t.Errorf("changed = %+v", changed)
	}
	if conf.Pages != PagesAuto || conf.Justify || conf.overrides["readerpages"] != SourceDefault {
		t.Errorf("the original was changed: %+v", conf)
	}
	for _, s := range changed.Settings() {
		if (s.Name == "readerPages" || s.Name == "justify" || s.Name == "textColor") != (s.Source == SourceThisRun) {
			t.Errorf("%s: source %v", s.Name, s.Source)
		}
	}

	saved, err := changed.WithChanges([]Change{{"readerPages", "two"}}, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range saved.Settings() {
		if s.Name == "readerPages" && s.Source != SourceDefault {
			t.Errorf("saved, but the file was not written: source %v, want default", s.Source)
		}
	}

	if _, err := conf.WithChanges([]Change{{"readerPages", "three"}}, false); err == nil {
		t.Error("a value the reader does not take: no error")
	}
}

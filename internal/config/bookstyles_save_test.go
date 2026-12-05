package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/harleypig/termreader/internal/common"
)

// A save of readerBookStyles or readerBoxes brings the lines of the other
// into agreement about boxes, so that the file says one thing: the next
// start runs with what was saved and reports no disagreement. Only the
// value on those lines changes; a line that is not there is not added, and
// a commented-out line stays as it is. Falsifier: a save that rewrites only
// the line of the setting changed leaves the other line saying the old
// boxes, which the after bytes and the problems at the next start show.
func TestBookStylesSaveAgrees(t *testing.T) {
	for _, c := range []struct {
		name         string
		before       string
		changes      []Change
		after        string
		boxes, looks bool
	}{
		{"styles saved, boxes below", "readerBookStyles = on\nreaderBoxes = on\n",
			[]Change{{"readerBookStyles", "off"}}, "readerBookStyles = off\nreaderBoxes = off\n", false, false},
		{"styles saved, boxes above", "readerBoxes = on\nreaderBookStyles = on\n",
			[]Change{{"readerBookStyles", "off"}}, "readerBoxes = off\nreaderBookStyles = off\n", false, false},
		{"boxes saved, styles above", "readerBookStyles = on\nreaderBoxes = on\n",
			[]Change{{"readerBoxes", "off"}}, "readerBookStyles = looks\nreaderBoxes = off\n", false, true},
		{"boxes saved, styles below", "readerBoxes = on\nreaderBookStyles = on\n",
			[]Change{{"readerBoxes", "off"}}, "readerBoxes = off\nreaderBookStyles = looks\n", false, true},
		{"boxes on over off", "readerBookStyles = off\nreaderBoxes = off\n",
			[]Change{{"readerBoxes", "on"}}, "readerBookStyles = boxes\nreaderBoxes = on\n", true, false},
		{"styles to boxes", "readerBookStyles = off\nreaderBoxes = off\n",
			[]Change{{"readerBookStyles", "boxes"}}, "readerBookStyles = boxes\nreaderBoxes = on\n", true, false},
		{"spellings kept", "readerBookStyles = on\nreaderBoxes   =   true  \n",
			[]Change{{"readerBookStyles", "looks"}}, "readerBookStyles = looks\nreaderBoxes   =   false  \n", false, true},
		{"styles spelled as a bool", "readerBookStyles = true\r\nreaderBoxes = on\r\n",
			[]Change{{"readerBoxes", "off"}}, "readerBookStyles = looks\r\nreaderBoxes = off\r\n", false, true},
		{"styles off spelled as a bool", "readerBookStyles = 0\nreaderBoxes = on\n",
			[]Change{{"readerBoxes", "off"}}, "readerBookStyles = 0\nreaderBoxes = off\n", false, false},
		{"list loses boxes", "readerBookStyles = looks, boxes\nreaderBoxes = 1\n",
			[]Change{{"readerBoxes", "off"}}, "readerBookStyles = looks\nreaderBoxes = 0\n", false, true},
		{"list loses its first word", "readerBookStyles = boxes  looks\n",
			[]Change{{"readerBoxes", "off"}}, "readerBookStyles = looks\nreaderBoxes = off\n", false, true},
		{"list gains boxes", "readerBookStyles = looks,looks\nreaderBoxes = off\n",
			[]Change{{"readerBoxes", "on"}}, "readerBookStyles = looks,looks,boxes\nreaderBoxes = on\n", true, true},
		{"list ending in a separator", "readerBookStyles = looks,\nreaderBoxes = off\n",
			[]Change{{"readerBoxes", "on"}}, "readerBookStyles = looks,boxes\nreaderBoxes = on\n", true, true},
		{"list of boxes alone", "readerBookStyles = boxes, Boxes\nreaderBoxes = on\n",
			[]Change{{"readerBoxes", "off"}}, "readerBookStyles = off\nreaderBoxes = off\n", false, false},
		{"commented-out line untouched", "readerBookStyles = on\n# readerBoxes = on\n",
			[]Change{{"readerBookStyles", "off"}}, "readerBookStyles = off\n# readerBoxes = on\n", false, false},
		{"only boxes in the file", "# a comment\nreaderBoxes = on\n",
			[]Change{{"readerBookStyles", "off"}}, "# a comment\nreaderBoxes = off\nreaderBookStyles = off\n", false, false},
		{"only styles in the file", "readerBookStyles = on\n",
			[]Change{{"readerBoxes", "off"}}, "readerBookStyles = looks\nreaderBoxes = off\n", false, true},
		{"both saved", "readerBookStyles = on\nreaderBoxes = on\n",
			[]Change{{"readerBookStyles", "off"}, {"readerBoxes", "on"}}, "readerBookStyles = boxes\nreaderBoxes = on\n", true, false},
		{"every line of the two", "readerBoxes = on\nreaderBookStyles = on\nreaderBoxes = on\n",
			[]Change{{"readerBoxes", "off"}}, "readerBoxes = off\nreaderBookStyles = looks\nreaderBoxes = off\n", false, true},
		{"other lines untouched", "justify = on\nreaderBookStyles = on\nreaderBoxes = on\nreaderStyles = off",
			[]Change{{"readerBookStyles", "off"}}, "justify = on\nreaderBookStyles = off\nreaderBoxes = off\nreaderStyles = off", false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, common.CONFIGFILE)
			if err := os.WriteFile(path, []byte(c.before), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, _, err := mustInitConfigIn(t, dir).SaveSettings(c.changes); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != c.after {
				t.Errorf("file after the save:\n%q\nwant\n%q", got, c.after)
			}

			again := mustInitConfigIn(t, dir)
			if problems := again.Problems(); len(problems) != 0 {
				t.Errorf("problems at the next start: %v", problems)
			}
			if b := again.BookStyles; b.Boxes() != c.boxes || b.Looks() != c.looks {
				t.Errorf("next start: boxes %v, looks %v; want %v, %v", b.Boxes(), b.Looks(), c.boxes, c.looks)
			}
		})
	}
}

// Where one of readerBookStyles and readerBoxes changes the other, the list
// says that the other follows it: changed for this run, given with -o, or
// set in the file where the other is not. Falsifier: the other keeping the
// source of its own line or of the default, which the screen reads as a
// value the file gives (issue #190, the note "the file now says on").
func TestBookStylesLinkedSource(t *testing.T) {
	source := func(conf *Config, name string) (Source, string) {
		for _, s := range conf.Settings() {
			if s.Name == name {
				return s.Source, s.Follows
			}
		}
		t.Fatalf("no setting %s", name)
		return 0, ""
	}
	setUp := func(file string) *Config {
		dir := t.TempDir()
		if file != "" {
			if err := os.WriteFile(filepath.Join(dir, common.CONFIGFILE), []byte(file), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return mustInitConfigIn(t, dir)
	}

	for _, c := range []struct {
		name, file, option string
		change             Change
		saved              bool
		of                 string
		want               Source
		follows            string
	}{
		{"this run, no file", "", "", Change{"readerBookStyles", "off"}, false, "readerBoxes", SourceLinked, "readerBookStyles"},
		{"this run, the other way", "", "", Change{"readerBoxes", "off"}, false, "readerBookStyles", SourceLinked, "readerBoxes"},
		{"this run, over the file", "readerBoxes = on\n", "", Change{"readerBookStyles", "off"}, false, "readerBoxes", SourceLinked, "readerBookStyles"},
		{"this run, boxes kept", "", "", Change{"readerBookStyles", "boxes"}, false, "readerBoxes", SourceDefault, ""},
		{"-o", "readerBoxes = on\n", "readerBookStyles=off", Change{}, false, "readerBoxes", SourceLinked, "readerBookStyles"},
		{"in the file alone", "readerBookStyles = off\n", "", Change{}, false, "readerBoxes", SourceLinked, "readerBookStyles"},
		{"both in the file", "readerBookStyles = off\nreaderBoxes = off\n", "", Change{}, false, "readerBoxes", SourceFile, ""},
		{"saved over the file", "readerBoxes = on\n", "", Change{"readerBookStyles", "off"}, true, "readerBoxes", SourceFile, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			conf := setUp(c.file)
			if c.option != "" {
				if err := conf.SetOption(c.option); err != nil {
					t.Fatal(err)
				}
			}
			if c.change.Name != "" {
				if c.saved {
					if _, _, err := conf.SaveSettings([]Change{c.change}); err != nil {
						t.Fatal(err)
					}
				}
				var err error
				if conf, err = conf.WithChanges([]Change{c.change}, c.saved); err != nil {
					t.Fatal(err)
				}
			}
			if got, follows := source(conf, c.of); got != c.want || follows != c.follows {
				t.Errorf("%s from %v following %q, want from %v following %q", c.of, got, follows, c.want, c.follows)
			}
		})
	}
}

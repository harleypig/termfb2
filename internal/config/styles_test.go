package config

import (
	"errors"
	"os"
	"strings"
	"testing"
)

// readerStyles (issue #191): on by default, off for plain text, and a list
// of kind:look for whoever wants to say how each kind looks.

// looksOf writes the look of every kind of s as "kind=look".
func looksOf(s Styles) string {
	var out []string
	for _, k := range StyleKinds() {
		out = append(out, k.String()+"="+s.Look(k).String())
	}
	return strings.Join(out, " ")
}

const defaultLooksText = "italic=italic bold=bold bolditalic=bold+italic underline=underline struck=strike fixed=dim smallcaps=plain"

// The default, and the plain form: on gives every kind its default look,
// off gives plain text to every kind. Goes red if the zero value is off, or
// off leaves a look.
func TestStylesPlainForm(t *testing.T) {
	plain := "italic=plain bold=plain bolditalic=plain underline=plain struck=plain fixed=plain smallcaps=plain"
	for _, tt := range []struct {
		value, looks string
		on           bool
	}{
		{"on", defaultLooksText, true},
		{"1", defaultLooksText, true},
		{"TRUE", defaultLooksText, true},
		{"off", plain, false},
		{"0", plain, false},
		{"false", plain, false},
	} {
		s, problem := parseStyles(tt.value)
		if problem != "" {
			t.Errorf("%q: %s", tt.value, problem)
			continue
		}
		if got := looksOf(s); got != tt.looks || s.On() != tt.on || !s.Plain() || s.String() != tt.value {
			t.Errorf("%q: on %v, plain %v, %q, looks %s; want on %v, %s", tt.value, s.On(), s.Plain(), s.String(), got, tt.on, tt.looks)
		}
	}
	if got := looksOf(Styles{}); got != defaultLooksText || !(Styles{}).On() || (Styles{}).String() != "on" {
		t.Errorf("the zero value: %s, %q", got, (Styles{}).String())
	}
	for _, k := range StyleKinds() {
		if DefaultLook(k) != (Styles{}).Look(k) {
			t.Errorf("DefaultLook(%s) = %s, want the zero value's", k, DefaultLook(k))
		}
	}
}

// The expressive form: each kind named gets its look, the others keep
// their defaults, bolditalic follows italic and bold until it is named,
// and the last of a kind named twice counts.
func TestStylesExpressiveForm(t *testing.T) {
	for _, tt := range []struct{ value, looks string }{
		{"italic:underline", "italic=underline bold=bold bolditalic=bold+underline underline=underline struck=strike fixed=dim smallcaps=plain"},
		{"SmallCaps:dim", "italic=italic bold=bold bolditalic=bold+italic underline=underline struck=strike fixed=dim smallcaps=dim"},
		{"italic:underline+cyan, bold:yellow", "italic=underline+cyan bold=yellow bolditalic=underline+yellow underline=underline struck=strike fixed=dim smallcaps=plain"},
		{"bolditalic:red fixed:plain", "italic=italic bold=bold bolditalic=red underline=underline struck=strike fixed=plain smallcaps=plain"},
		{"Struck:Dim+Strike UNDERLINE:underlined+bold", "italic=italic bold=bold bolditalic=bold+italic underline=bold+underline struck=dim+strike fixed=dim smallcaps=plain"},
		{"italic:bold italic:italic+default", defaultLooksText},
		{"  fixed:white  ,,  ", "italic=italic bold=bold bolditalic=bold+italic underline=underline struck=strike fixed=white smallcaps=plain"},
		// Spaces around ":" and "+", as a user may write them: the value
		// reads as two kind:look, and is kept as it was written (String),
		// so a save of another option leaves the line as it was. Goes red
		// if the spaces split a kind from its look again.
		{"italic : underline + cyan, fixed:\tplain", "italic=underline+cyan bold=bold bolditalic=bold+underline+cyan underline=underline struck=strike fixed=plain smallcaps=plain"},
		{"bold: yellow", "italic=italic bold=yellow bolditalic=italic+yellow underline=underline struck=strike fixed=dim smallcaps=plain"},
	} {
		s, problem := parseStyles(tt.value)
		if problem != "" {
			t.Errorf("%q: %s", tt.value, problem)
			continue
		}
		if got := looksOf(s); got != tt.looks || !s.On() || s.Plain() || s.String() != tt.value {
			t.Errorf("%q: on %v, plain %v, %q, looks\n %s\nwant %s", tt.value, s.On(), s.Plain(), s.String(), got, tt.looks)
		}
	}
}

// What is wrong with a value is said, with the names it could have been.
// Goes red if a wrong value is taken, or a message loses what to write.
func TestStylesProblems(t *testing.T) {
	for _, tt := range []struct{ value, problem string }{
		{"yes", "is not on or off; use 1, on or true, or 0, off or false, or say how each kind looks, as in italic:underline bold:yellow"},
		{"", "is not on or off"},
		{"italic:underline bold", `"bold" is no kind:look, as in italic:underline`},
		{"slanted:underline", `"slanted" is none of italic, bold, bolditalic, underline, struck, fixed and smallcaps`},
		{"italic:blink", `"italic:blink": "blink" is none of bold, dim, italic, underline, strike and plain, nor a colour: default, black, red, green, yellow, blue, magenta, cyan and white`},
		{"italic:reverse", `"italic:reverse": reverse is how the matches of a search are shown, and no look of a kind`},
		{"bold:red+blue", `"bold:red+blue": two colours, red and blue`},
		{"bold:plain+bold", `"bold:plain+bold": plain is no look at all, and goes with nothing else`},
		{"bold:", `"bold:": a look is missing; plain shows the kind as plain text`},
		{"bold:+red", `"bold:+red": a look is missing`},
		// spaces around ":" and "+" join; a look still has to follow
		{"bold: ", `"bold:": a look is missing`},
		{"bold : red + blue", `"bold:red+blue": two colours, red and blue`},
		// a kind:look and a bare word after it stay two parts
		{"italic:underline cyan", `"cyan" is no kind:look`},
		// a kind with no look before the next kind:look, joined to it
		// (#160): the missing look is named, not "bold:yellow" as one
		{"italic: bold:yellow", `"italic:bold:yellow": the look of italic is missing before bold:yellow`},
		{"italic:red:yellow", `"italic:red:yellow": "red:yellow" is none of`},
	} {
		if _, problem := parseStyles(tt.value); !strings.HasPrefix(problem, tt.problem) {
			t.Errorf("%q: problem %q, want %q", tt.value, problem, tt.problem)
		}
	}
}

// From the file: a wrong value is reported with what the option stays, and
// changes nothing; the last line counts.
func TestReaderStylesOption(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, "readerStyles = italic:underline\nreaderStyles = italic:wobbly\nREADERSTYLES = Off\nreaderstyles = maybe\n")
	conf := &Config{settingsPath: dir}
	problems := conf.readOptions()
	want := []string{
		`readerStyles = "italic:wobbly": "italic:wobbly": "wobbly" is none of`,
		`readerStyles = "maybe": is not on or off;`,
	}
	if len(problems) != len(want) {
		t.Fatalf("problems %v, want %d", problems, len(want))
	}
	for i, w := range want {
		if !strings.HasPrefix(problems[i].Text, w) {
			t.Errorf("problem %q, want it to begin %q", problems[i].Text, w)
		}
	}
	if !strings.HasSuffix(problems[0].Text, `. It stays "italic:underline"`) || !strings.HasSuffix(problems[1].Text, `. It stays "off"`) {
		t.Errorf("the problems do not say what the option stays: %v", problems)
	}
	if conf.Styles.On() {
		t.Error("readerStyles = Off, then a wrong value: the styles are on")
	}

	writeConfig(t, dir, "")
	conf.Styles, _ = parseStyles("off")
	if conf.readOptions(); !conf.Styles.On() || looksOf(conf.Styles) != defaultLooksText {
		t.Error("a file without the option does not give the default")
	}
}

// On the command line the option is set over the file, and a wrong value is
// an error that changes nothing.
func TestReaderStylesSetOption(t *testing.T) {
	conf := &Config{}
	if err := conf.SetOption("readerStyles=bold:red"); err != nil {
		t.Fatal(err)
	}
	if conf.Styles.Look(StyleBold) != (Look{Colour: ColourRed}) {
		t.Errorf("bold looks %s after -o readerStyles=bold:red", conf.Styles.Look(StyleBold))
	}
	err := conf.SetOption("readerStyles=bold:loud")
	if err == nil || !strings.Contains(err.Error(), `"loud" is none of`) || strings.Contains(err.Error(), "It stays") {
		t.Errorf("SetOption(readerStyles=bold:loud) = %v, want an error naming the words, without what it stays", err)
	}
	if conf.Styles.Look(StyleBold) != (Look{Colour: ColourRed}) {
		t.Error("a wrong value changed the option")
	}
}

// The list of settings: on or off is a plain value the list sets and saves,
// the expressive form is listed as set in the file and is not changed
// through the list. Goes red if the expressive form is overwritten by a
// switch of the list.
func TestReaderStylesInTheList(t *testing.T) {
	dir := t.TempDir()
	conf := mustInitConfigIn(t, dir)
	for _, tt := range []struct {
		value, line string
		on          bool
	}{
		{"off", "readerStyles = 0", false},
		{"on", "readerStyles = 1", true},
	} {
		path, _, err := conf.SaveSettings([]Change{{"readerStyles", tt.value}})
		if err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(path)
		if !strings.Contains(string(data), "\n"+tt.line+"\n") || strings.Count(string(data), "readerStyles =") != 1 {
			t.Errorf("saved %s: the file has no line %q, or more than one", tt.value, tt.line)
		}
		conf = mustInitConfigIn(t, dir)
		if conf.Styles.On() != tt.on {
			t.Errorf("saved %s: read back on = %v", tt.value, conf.Styles.On())
		}
	}

	if err := conf.SetOption("readerStyles=italic:underline"); err != nil {
		t.Fatal(err)
	}
	for _, s := range conf.Settings() {
		if s.Name == "readerStyles" && (!s.Expressive || s.Value != "italic:underline" || s.Default != "on" || s.Kind != KindOnOff) {
			t.Errorf("the expressive form is listed as %+v", s)
		}
	}
	var expressive *ExpressiveError
	if _, err := conf.WithChanges([]Change{{"readerStyles", "off"}}, false); !errors.As(err, &expressive) {
		t.Errorf("WithChanges over the expressive form = %v, want an ExpressiveError", err)
	}
}

// Look.With puts two looks together; the colour of the second wins where it
// has one.
func TestLookWith(t *testing.T) {
	a := Look{Italic: true, Colour: ColourCyan}
	if got := a.With(Look{Bold: true}); got != (Look{Italic: true, Bold: true, Colour: ColourCyan}) {
		t.Errorf("with bold: %s", got)
	}
	if got := a.With(Look{Strike: true, Dim: true, Underline: true, Colour: ColourRed}); got.String() != "dim+italic+underline+strike+red" {
		t.Errorf("with the rest: %s", got)
	}
	if !(Look{}).Plain() || a.Plain() || StyleKind(99).String() != "style 99" || (Styles{}).Look(StyleKind(-1)) != (Look{}) {
		t.Error("Plain, String or Look of a kind that is none")
	}
}

// An expressive value written by hand, spaces, letter case and all, is
// left as it is by a save of another option from the settings screen, and
// still reads as it did. The settings screen cannot change that value
// (ExpressiveError), so a save that rewrote its line, normalised it to on,
// or dropped it would lose what the user wrote with nothing to say so.
// Goes red if a save rewrites every option's line, or if the value read
// back loses a look. Does not cover a save of readerStyles itself, which
// TestReaderStylesInTheList does.
func TestReaderStylesExpressiveKeptBySaveOfAnother(t *testing.T) {
	dir := t.TempDir()
	line := "  readerStyles   =   Italic : Underline + Cyan ,  fixed:plain"
	writeConfig(t, dir, "useDb = 0\n"+line+"\njustify = 0\n")
	conf := mustInitConfigIn(t, dir)

	path, _, err := conf.SaveSettings([]Change{{"justify", "on"}})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// justify is written in the spelling its line had (0 → 1); only its
	// line may change
	if want := "useDb = 0\n" + line + "\njustify = 1\n"; string(data) != want {
		t.Errorf("saved file\n%q\nwant\n%q", data, want)
	}

	back := mustInitConfigIn(t, dir)
	if got, want := looksOf(back.Styles), "italic=underline+cyan bold=bold bolditalic=bold+underline+cyan underline=underline struck=strike fixed=plain smallcaps=plain"; got != want {
		t.Errorf("read back: %s\nwant %s", got, want)
	}
}

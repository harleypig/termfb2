package config

import (
	"strings"
	"testing"
)

// What the line at the top of the reader shows (readerTopLine, issue #165).

// sampleValues are the values of a book with an author at its fifth screen.
var sampleValues = map[string]string{
	"percent": "35", "lines": "56/160", "pages": "5/12",
	"author": "J.Doe", "title": "The Golden Sample", "chapter": "Chapter Three",
}

// noAuthor are sampleValues of a book without an author.
var noAuthor = func() map[string]string {
	v := map[string]string{}
	for name, value := range sampleValues {
		v[name] = value
	}
	v["author"] = ""
	return v
}()

// render reads value as the setting and renders it with values.
func render(t *testing.T, value string, values map[string]string) string {
	t.Helper()
	line, problem := parseTopLine(value)
	if problem != "" {
		t.Fatalf("readerTopLine = %q: %s", value, problem)
	}
	return line.Render(func(name string) string {
		if !knownTopName(name) {
			t.Errorf("Render asked for %q, which is no name", name)
		}
		return values[name]
	})
}

// The plain form: each name alone, in another order, and the empty list.
// An author directly followed by the title is joined to it with the dash
// of the default line only when the book has both; anywhere else an empty
// part is left out.
func TestTopLinePlain(t *testing.T) {
	tests := []struct {
		name, value string
		values      map[string]string
		want        string
	}{
		{"percent", "percent", sampleValues, "[35%]"},
		{"lines", "lines", sampleValues, "[56/160]"},
		{"pages", "pages", sampleValues, "[5/12]"},
		{"author", "author", sampleValues, "J.Doe"},
		{"title", "title", sampleValues, "The Golden Sample"},
		{"chapter", "chapter", sampleValues, "Chapter Three"},
		{"title and chapter", "percent title chapter", sampleValues, "[35%] The Golden Sample Chapter Three"},
		{"an empty chapter is left out", "percent chapter pages", map[string]string{"percent": "1", "pages": "1/2"}, "[1%] [1/2]"},
		{"the default", DefaultTopLine, sampleValues, "[35%] [56/160] J.Doe - The Golden Sample"},
		{"another order", "title, pages percent", sampleValues, "The Golden Sample [5/12] [35%]"},
		{"title before author has no dash", "title author", sampleValues, "The Golden Sample J.Doe"},
		{"commas and spaces, any letter case", " Pages,,TITLE ", sampleValues, "[5/12] The Golden Sample"},
		{"an empty list", "", sampleValues, ""},
		{"an empty author alone is left out", "percent author pages", noAuthor, "[35%] [5/12]"},
		{"author and title without an author have no dash", "author title", noAuthor, "The Golden Sample"},
		{"the default without an author has no dash", DefaultTopLine, noAuthor, "[35%] [56/160] The Golden Sample"},
		{"author and title without a title have no dash", "author title pages", map[string]string{"author": "J.Doe", "pages": "1/2"}, "J.Doe [1/2]"},
		{"author and title without either are left out", "percent author title", map[string]string{"percent": "1"}, "[1%]"},
		{"an empty page counter is left out", "percent pages title", map[string]string{"percent": "0", "title": "T"}, "[0%] T"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := render(t, tt.value, tt.values); got != tt.want {
				t.Errorf("readerTopLine = %q gives %q, want %q", tt.value, got, tt.want)
			}
		})
	}
}

// The zero value is the default, and is the plain form.
func TestTopLineZeroValue(t *testing.T) {
	var line TopLine
	if line.String() != DefaultTopLine || !line.Plain() {
		t.Errorf("the zero value is %q, plain %v; want %q, plain", line.String(), line.Plain(), DefaultTopLine)
	}
	if got := line.Render(func(n string) string { return sampleValues[n] }); got != "[35%] [56/160] J.Doe - The Golden Sample" {
		t.Errorf("the zero value gives %q", got)
	}
}

// The pattern form: every value, text around them, a percent sign, and
// groups that go with their empty value and stay with a present one.
func TestTopLinePattern(t *testing.T) {
	tests := []struct {
		name, value string
		values      map[string]string
		want        string
	}{
		{"every value", "%{percent} %{lines} %{pages} %{author} %{title}", sampleValues, "35 56/160 5/12 J.Doe The Golden Sample"},
		{"text and brackets of one's own", "%{title} <%{pages}> (%{percent}%%)", sampleValues, "The Golden Sample <5/12> (35%)"},
		{"the default written as a pattern", "[%{percent}%%] [%{lines}] %{author} - %{title}", sampleValues, "[35%] [56/160] J.Doe - The Golden Sample"},
		{"the default as a pattern, no author", "[%{percent}%%] [%{lines}] %{author} - %{title}", noAuthor, "[35%] [56/160]  - The Golden Sample"},
		{"a group stays with its value", "%(%{author}: %)%{title}", sampleValues, "J.Doe: The Golden Sample"},
		{"a group goes with its empty value", "%(%{author}: %)%{title}", noAuthor, "The Golden Sample"},
		{"the chapter in a group", "%{title}%( / %{chapter}%)", sampleValues, "The Golden Sample / Chapter Three"},
		{"a group goes without a chapter", "%{title}%( / %{chapter}%)", map[string]string{"title": "T"}, "T"},
		{"a group with one value of two present stays", "%(%{author} %{title}%)!", noAuthor, " The Golden Sample!"},
		{"a group in a group", "%(<%(%{author}%)>%)%{title}", noAuthor, "The Golden Sample"},
		{"a group without values stays", "%(text%)%{title}", sampleValues, "textThe Golden Sample"},
		{"a value in any letter case", "%{Title}", sampleValues, "The Golden Sample"},
		{"the README's example", "%(%{author}: %)%{title} - page %{pages}", sampleValues, "J.Doe: The Golden Sample - page 5/12"},
		{"the README's example, no author", "%(%{author}: %)%{title} - page %{pages}", noAuthor, "The Golden Sample - page 5/12"},
		{"the example file's", "%(%{author}: %)%{title} - page %{pages} (%{percent}%%)", sampleValues, "J.Doe: The Golden Sample - page 5/12 (35%)"},
		{"only a percent sign", "%%", sampleValues, "%"},
		{"nothing outside the group", "%(%{author}%)", noAuthor, ""},
		{"a book's own percent sign and braces are not read", "%{title}", map[string]string{"title": "100% %{lines} %("}, "100% %{lines} %("},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := render(t, tt.value, tt.values); got != tt.want {
				t.Errorf("readerTopLine = %q gives %q, want %q", tt.value, got, tt.want)
			}
		})
	}
}

// A percent sign makes a pattern; nothing else does. A list is never read
// as a pattern, nor a pattern as a list.
func TestTopLineForms(t *testing.T) {
	for value, plain := range map[string]bool{
		"":                      true,
		"title":                 true,
		"percent lines":         true,
		"title, author":         true,
		"%{title}":              false,
		"percent %{lines}":      false,
		"%%":                    false,
		"[%{percent}%%] title":  false,
		"%(%{author} - %)title": false,
	} {
		line, problem := parseTopLine(value)
		if problem != "" {
			t.Errorf("%q: %s", value, problem)
			continue
		}
		if line.Plain() != plain {
			t.Errorf("%q: Plain() = %v, want %v", value, line.Plain(), plain)
		}
		if line.String() != value {
			t.Errorf("%q: String() = %q", value, line.String())
		}
	}

	// "percent title" as a pattern would be text; as a list it is two parts
	if got := render(t, "percent title", sampleValues); got != "[35%] The Golden Sample" {
		t.Errorf("a list was read as text: %q", got)
	}
	// "%{title} title" as a list would be a wrong name; as a pattern the
	// second word is text
	if got := render(t, "%{title} title", sampleValues); got != "The Golden Sample title" {
		t.Errorf("a pattern was not read as one: %q", got)
	}
}

// patternHint ends the refusal of a word in the plain form, which may be
// text the user meant to show and which only the pattern form takes.
const patternHint = "; for text between the values, write the pattern form, as in %{title} - %{author}"

// What is wrong with a value is told with where it is, counted in
// characters from 1.
func TestTopLineProblems(t *testing.T) {
	names := "percent, lines, pages, author, title and chapter"
	tests := []struct{ value, want string }{
		{"percent titel", `"titel" is none of ` + names + patternHint},
		{"percent, Chapters", `"Chapters" is none of ` + names + patternHint},
		{"title - author", `"-" is none of ` + names + patternHint},
		{"[%{percent}%%] %{titel}", "at character 16, %{titel} is none of " + names},
		{"%{}", "at character 1, %{} is none of " + names},
		{"ж %{title", "at character 3, %{ is not closed with }"},
		{"%(%{author} - %{title}", "at character 1, %( is not closed with %)"},
		{"%(%(x%)", "at character 1, %( is not closed with %)"},
		{"%{title}%)", "at character 9, %) closes no group"},
		{"50%", "at character 3, the pattern ends in a single %; write %% for a percent sign"},
		{"%t", `at character 1, % is followed by "t"; write %{name} for a value, %( and %) around a group, and %% for a percent sign`},
	}
	for _, tt := range tests {
		if _, got := parseTopLine(tt.value); got != tt.want {
			t.Errorf("readerTopLine = %q: problem %q, want %q", tt.value, got, tt.want)
		}
	}
}

// From the file: a wrong value is told with its line, and the line stays
// what it was, the default here.
func TestReaderTopLineOptionWrongValue(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, "readerTopLine = %{title\n")
	conf := &Config{settingsPath: dir}
	problems := conf.readOptions()
	if len(problems) != 1 {
		t.Fatalf("problems = %v, want one", problems)
	}
	want := `readerTopLine = "%{title": at character 1, %{ is not closed with }. It stays "percent lines author title"`
	if problems[0].Line != 1 || problems[0].Text != want {
		t.Errorf("problem = %d: %q, want 1: %q", problems[0].Line, problems[0].Text, want)
	}
	if conf.TopLine.String() != DefaultTopLine {
		t.Errorf("after a wrong value the setting is %q, want the default", conf.TopLine.String())
	}
}

// From the file, the last line counts, and a wrong one after a right one
// keeps the right one.
func TestReaderTopLineOption(t *testing.T) {
	tests := []struct{ content, want string }{
		{"", DefaultTopLine},
		{"readerTopLine = title author\n", "title author"},
		{"READERTOPLINE = %(%{author} - %)%{title}\n", "%(%{author} - %)%{title}"},
		{"readerTopLine = title\nreaderTopLine = pages\n", "pages"},
		{"readerTopLine =\n", ""},
		{"readerTopLine = a = %{title}\n", "a = %{title}"},
	}
	for _, tt := range tests {
		dir := t.TempDir()
		writeConfig(t, dir, tt.content)
		conf := &Config{settingsPath: dir}
		if problems := conf.readOptions(); len(problems) != 0 {
			t.Errorf("%q: problems %v", tt.content, problems)
		}
		if got := conf.TopLine.String(); got != tt.want {
			t.Errorf("%q: the setting is %q, want %q", tt.content, got, tt.want)
		}
	}

	dir := t.TempDir()
	writeConfig(t, dir, "readerTopLine = title\nreaderTopLine = titel\n")
	conf := &Config{settingsPath: dir}
	problems := conf.readOptions()
	if len(problems) != 1 || !strings.HasSuffix(problems[0].Text, `. It stays "title"`) {
		t.Errorf("problems = %v, want one that keeps title", problems)
	}
	if conf.TopLine.String() != "title" {
		t.Errorf("a wrong line after a right one gives %q", conf.TopLine.String())
	}
}

// A value is trimmed, so a space at either end of a pattern is written in a
// group without values, which is always shown: from the file and with -o,
// "%( %)%{title}%( %)" gives the title with a space on each side. Goes red
// if a group without values is dropped, or the space in it is trimmed.
//
// — agent-authored
func TestReaderTopLineSpaceAtTheEnds(t *testing.T) {
	const value = "%( %)%{title}%( %)"
	want := " " + sampleValues["title"] + " "

	dir := t.TempDir()
	writeConfig(t, dir, "readerTopLine =  "+value+"  \n")
	fromFile := &Config{settingsPath: dir}
	if problems := fromFile.readOptions(); len(problems) != 0 {
		t.Fatalf("problems %v", problems)
	}

	fromOption := &Config{}
	if err := fromOption.SetOption("readerTopLine=" + value); err != nil {
		t.Fatal(err)
	}

	for name, conf := range map[string]*Config{"the file": fromFile, "-o": fromOption} {
		if got := conf.TopLine.Render(func(n string) string { return sampleValues[n] }); got != want {
			t.Errorf("from %s, readerTopLine = %q gives %q, want %q", name, value, got, want)
		}
	}
}

// With -o the value arrives as the shell left it: spaces, brackets and
// percent signs survive, and a wrong value is an error.
func TestReaderTopLineSetOption(t *testing.T) {
	conf := &Config{}
	const value = "%{title} [%{percent}%%] = done?"
	if err := conf.SetOption("readerTopLine=" + value); err != nil {
		t.Fatal(err)
	}
	if conf.TopLine.String() != value || conf.TopLine.Plain() {
		t.Errorf("after -o the setting is %q, plain %v", conf.TopLine.String(), conf.TopLine.Plain())
	}
	if err := conf.SetOption("readerTopLine = title, pages"); err != nil || conf.TopLine.String() != "title, pages" {
		t.Errorf("-o with a list: %v, %q", err, conf.TopLine.String())
	}

	err := conf.SetOption("readerTopLine=%{tilte}")
	if err == nil || !strings.Contains(err.Error(), "at character 1, %{tilte} is none of") {
		t.Errorf("SetOption with a wrong name = %v, want an error with where it is", err)
	}
	if conf.TopLine.String() != "title, pages" {
		t.Error("a wrong value changed the setting")
	}
}

// Every name has a look in the plain form; TopLineNames is what package app
// gives a value for.
func TestTopLineNames(t *testing.T) {
	want := []string{"percent", "lines", "pages", "author", "title", "chapter"}
	if got := TopLineNames(); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("TopLineNames() = %v, want %v", got, want)
	}
	for _, name := range want {
		if plainNodes[name] == nil {
			t.Errorf("%s has no look in the plain form", name)
		}
	}
}

// The edges of the plain form a casual user reaches by writing names the
// way they think of them: a name twice, author not directly before title
// (no dash then), author twice before title, a tab between names, mixed case
// with commas, and a word that is a name with a letter more or less, which
// is refused rather than taken for the name it starts. Goes red if the dash
// joins anything but author directly before title, if a repeated name is
// dropped, or if a prefix or a plural is accepted.
//
// — agent-authored
func TestTopLinePlainEdges(t *testing.T) {
	tests := []struct {
		name, value string
		values      map[string]string
		want        string
	}{
		{"a casual title alone", "title", sampleValues, "The Golden Sample"},
		{"a casual list with commas", "author, title, percent", sampleValues, "J.Doe - The Golden Sample [35%]"},
		{"a casual list with commas, no author", "author, title, percent", noAuthor, "The Golden Sample [35%]"},
		{"a name twice", "title title", sampleValues, "The Golden Sample The Golden Sample"},
		{"author not directly before title", "author percent title", sampleValues, "J.Doe [35%] The Golden Sample"},
		{"author not before title, no author", "author percent title", noAuthor, "[35%] The Golden Sample"},
		{"author twice before title", "author author title", sampleValues, "J.Doe J.Doe - The Golden Sample"},
		{"a tab between names", "author\ttitle", sampleValues, "J.Doe - The Golden Sample"},
		{"mixed case, commas and spaces", "Author ,TITLE,, Pages", sampleValues, "J.Doe - The Golden Sample [5/12]"},
		{"only commas", ", ,", sampleValues, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := render(t, tt.value, tt.values); got != tt.want {
				t.Errorf("readerTopLine = %q gives %q, want %q", tt.value, got, tt.want)
			}
		})
	}

	names := "percent, lines, pages, author, title and chapter"
	for value, want := range map[string]string{
		"page":            `"page" is none of ` + names + patternHint,
		"titles":          `"titles" is none of ` + names + patternHint,
		"percentage":      `"percentage" is none of ` + names + patternHint,
		"title; percent":  `"title;" is none of ` + names + patternHint,
		"title author by": `"by" is none of ` + names + patternHint,
	} {
		if _, got := parseTopLine(value); got != want {
			t.Errorf("readerTopLine = %q: problem %q, want %q", value, got, want)
		}
	}
}

// The edges of the pattern form: text alone is a pattern and is kept, a
// group in a group drops only the inner one when only its value is empty, a
// percent sign at the very end and a %) first are told where they are, and
// %{ title } with spaces is refused rather than read as title. Goes red if
// a group's emptiness leaks to the group around it, if a pattern without a
// value is dropped or read as a list, or if a name is trimmed.
//
// — agent-authored
func TestTopLinePatternEdges(t *testing.T) {
	tests := []struct {
		name, value string
		values      map[string]string
		want        string
	}{
		{"text alone is kept", "Reading %%", sampleValues, "Reading %"},
		{"only the inner group goes", "%(%{title}%( by %{author}%)!%)", noAuthor, "The Golden Sample!"},
		{"both groups stay", "%(%{title}%( by %{author}%)!%)", sampleValues, "The Golden Sample by J.Doe!"},
		{"an empty group in text", "a%(%)b", sampleValues, "ab"},
		{"three deep, innermost empty", "%(<%(%(%{author}%)|%{pages}%)>%)", noAuthor, "<|5/12>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := render(t, tt.value, tt.values); got != tt.want {
				t.Errorf("readerTopLine = %q gives %q, want %q", tt.value, got, tt.want)
			}
		})
	}

	if line, _ := parseTopLine("Reading %%"); line.Plain() {
		t.Error("a pattern without a value was read as a list")
	}

	names := "percent, lines, pages, author, title and chapter"
	for value, want := range map[string]string{
		"%{title} %":    "at character 10, the pattern ends in a single %; write %% for a percent sign",
		"%)%{title}":    "at character 1, %) closes no group",
		"%{ title }":    "at character 1, %{ title } has spaces in the braces; write %{title}",
		"x%{Title }":    "at character 2, %{Title } has spaces in the braces; write %{Title}",
		"%{ titel }":    "at character 1, %{ titel } is none of " + names,
		"%{title}%(":    "at character 9, %( is not closed with %)",
		"%(a%)%(b%(c%)": "at character 6, %( is not closed with %)",
	} {
		if _, got := parseTopLine(value); got != want {
			t.Errorf("readerTopLine = %q: problem %q, want %q", value, got, want)
		}
	}
}

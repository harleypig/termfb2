package config

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/harleypig/termreader"
	"github.com/harleypig/termreader/internal/fb2text"
)

// The settings that have a plain form (issue #168): what a screen inside
// the program shows and changes, for somebody who does not want to edit the
// file. The file stays the full way to set things. A setting whose value is
// in a form the list cannot show (a pattern for readerTopLine, a colour with
// bold in it) is listed as set in the file, and is not changed through the
// list.

// SettingKind is how a setting's value is chosen.
type SettingKind int

const (
	// KindOnOff - on or off.
	KindOnOff SettingKind = iota
	// KindChoice - one of Setting.Choices.
	KindChoice
	// KindNumber - a whole number from Setting.Min to Setting.Max, or 0
	// where Setting.ZeroMeans says what it means.
	KindNumber
	// KindColour - one of the colour names in Setting.Choices.
	KindColour
	// KindNames - Setting.Choices in an order, separated by spaces; the
	// value is the names in that order.
	KindNames
)

// Source is where a setting's value comes from.
type Source int

const (
	// SourceDefault - neither the file nor this start sets it.
	SourceDefault Source = iota
	// SourceFile - a line of the settings file.
	SourceFile
	// SourceCommandLine - -o NAME=VALUE for this start.
	SourceCommandLine
	// SourceThisRun - changed in the program and kept for this run only
	// (WithChanges).
	SourceThisRun
	// SourceLinked - the value follows another setting, named by
	// Setting.Follows, of which it is a part or which is a part of it:
	// readerBoxes and readerBookStyles, where the other was changed in the
	// program or given with -o, or sets the boxes where this one is not in
	// the file.
	SourceLinked
)

// Setting is a setting with a plain form, as the list gives it.
type Setting struct {
	// Name is the option's name in the file, as the example spells it.
	Name string
	Kind SettingKind
	// Value is the value the program runs with, in its plain spelling: on
	// or off, a name of Choices in lower case, a number. Where Expressive
	// is set it is the value as it is written, or for a colour a spelling
	// of it the file reads the same.
	Value string
	// Default is the value without the file, in the same spelling.
	Default string
	// Choices are the values of KindChoice and KindColour, and the names of
	// KindNames.
	Choices []string
	// Min and Max bound KindNumber; Max 0 is no upper bound. ZeroMeans,
	// where it is not empty, tells that 0 is taken too and what it means.
	Min, Max  int
	ZeroMeans string
	Source    Source
	// Follows names the setting the value follows, where Source is
	// SourceLinked; "" otherwise.
	Follows string
	// Expressive tells that the value is in a form the list cannot show; the
	// setting is then not changed through the list (SaveSettings and
	// WithChanges refuse it).
	Expressive bool
	// NextStart tells that a change takes effect at the next start only.
	NextStart bool
	// Help says what the setting does: the first paragraph of the example
	// file's explanation of it, with the file's line breaks.
	Help string
}

// Change is a new value for a setting of the list, in the spelling of
// Setting.Value.
type Change struct {
	Name, Value string
}

// settingRow is a setting of the list. A setting is added to the list with
// one row; TestSettingsListEveryOption fails while an option the reader
// knows has none.
type settingRow struct {
	name      string
	kind      SettingKind
	choices   []string
	min, max  int
	zeroMeans string
	nextStart bool
	// value is what conf runs with, in the spelling of Setting.Value
	value func(conf *Config) string
}

// onOffChoices are the plain spellings of an option that is on or off.
var onOffChoices = []string{"off", "on"}

// colourChoices are the colours that have a name in the settings, in the
// order of ColourName.
var colourChoices = []string{"default", "black", "red", "green", "yellow", "blue", "magenta", "cyan", "white"}

var settingRows = []settingRow{
	{name: "useDb", kind: KindOnOff, nextStart: true,
		value: func(c *Config) string { return onOff(c.UseDb) }},
	{name: "textColor", kind: KindColour, choices: colourChoices,
		value: func(c *Config) string { return colourText(c.TextColor) }},
	{name: "backColor", kind: KindColour, choices: colourChoices,
		value: func(c *Config) string { return colourText(c.BackColor) }},
	{name: "justify", kind: KindOnOff,
		value: func(c *Config) string { return onOff(c.Justify) }},
	{name: "readerMouse", kind: KindChoice, choices: []string{"page", "select"},
		value: func(c *Config) string { return mouseText(c.MouseSelects) }},
	{name: "readerClickArea", kind: KindNumber, min: 0, max: MaxClickArea,
		value: func(c *Config) string { return strconv.Itoa(c.ClickArea) }},
	{name: "readerPages", kind: KindChoice, choices: pagesValues,
		value: func(c *Config) string { return pagesValues[c.Pages] }},
	{name: "readerMaxWidth", kind: KindNumber, min: fb2text.MinWidth, zeroMeans: "no limit",
		value: func(c *Config) string { return strconv.Itoa(c.MaxPageWidth) }},
	{name: "readerParagraphSpace", kind: KindNumber, min: 0, max: MaxParagraphSpace,
		value: func(c *Config) string { return strconv.Itoa(c.ParagraphSpace) }},
	{name: "readerMargin", kind: KindNumber, min: 0, max: MaxMargin,
		value: func(c *Config) string { return strconv.Itoa(c.Margin) }},
	{name: "readerTopLine", kind: KindNames, choices: TopLineNames(),
		value: func(c *Config) string { return topLineText(c.TopLine) }},
	{name: "readerSearch", kind: KindChoice, choices: []string{"text", "regexp"},
		value: func(c *Config) string { return searchText(c.SearchRegexp) }},
	{name: "readerBookStyles", kind: KindChoice, choices: bookStylesChoices,
		value: func(c *Config) string { return bookStylesText(c.BookStyles) }},
	{name: "readerBoxes", kind: KindOnOff,
		value: func(c *Config) string { return onOff(!c.NoBoxes) }},
	{name: "readerStyles", kind: KindOnOff,
		value: func(c *Config) string { return stylesText(c.Styles) }},
	{name: "readerEndMark", kind: KindOnOff,
		value: func(c *Config) string { return endMarkText(c.EndMark) }},
	{name: "readerEndSpace", kind: KindNumber, min: 0, max: MaxEndSpace,
		value: func(c *Config) string { return strconv.Itoa(c.EndSpace) }},
}

// searchText is the value of readerSearch for SearchRegexp.
func searchText(regexp bool) string {
	if regexp {
		return "regexp"
	}
	return "text"
}

// onOff is the plain spelling of on.
func onOff(on bool) string {
	if on {
		return onOffChoices[1]
	}
	return onOffChoices[0]
}

// mouseText is the value of readerMouse for MouseSelects.
func mouseText(selects bool) string {
	if selects {
		return "select"
	}
	return "page"
}

// colourText returns a value of a colour option that reads as colour: the
// name of a lighter colour is white with the darker one (see ColourName),
// and the words bold, underline and reverse come first.
func colourText(colour Colour) string {
	var words []string
	for _, w := range []struct {
		on   bool
		word string
	}{{colour.Bold, "bold"}, {colour.Underline, "underline"}, {colour.Reverse, "reverse"}} {
		if w.on {
			words = append(words, w.word)
		}
	}

	name := colour.Name
	if name > ColourWhite {
		words = append(words, "white")
		name -= ColourWhite
	}
	return strings.Join(append(words, colourChoices[name]), " ")
}

// topLineText returns the value of readerTopLine: the names of the plain
// form in lower case, separated by a space, or a pattern as it is written.
func topLineText(t TopLine) string {
	if !t.Plain() || !t.set {
		return t.String()
	}
	return strings.Join(t.parts, " ")
}

// plain returns the plain spelling of value, and whether value is one the
// row takes. It does not ask the reader; see checkValue.
func (row settingRow) plain(value string) (string, bool) {
	value = strings.TrimSpace(value)

	switch row.kind {
	case KindOnOff:
		on, ok := parseBool(value)
		return onOff(on), ok
	case KindChoice, KindColour:
		for _, choice := range row.choices {
			if strings.EqualFold(value, choice) {
				return choice, true
			}
		}
	case KindNumber:
		if value == "" && row.zeroMeans != "" {
			// the reader reads nothing as 0
			return "0", true
		}
		n, err := strconv.Atoi(value)
		ok := err == nil && ((n == 0 && row.zeroMeans != "") || (n >= row.min && (row.max == 0 || n <= row.max)))
		return strconv.Itoa(n), ok
	case KindNames:
		names := strings.FieldsFunc(strings.ToLower(value), func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
		for _, name := range names {
			if !knownTopName(name) {
				return "", false
			}
		}
		return strings.Join(names, " "), !strings.Contains(value, "%")
	}
	return "", false
}

// readerTakes tells whether the reader reads value for the row's option
// without a problem.
func (row settingRow) readerTakes(value string) bool {
	problem := false
	var scratch Config
	scratch.setOption(row.name+"="+value, func(string, ...any) { problem = true }, false)
	return !problem
}

// expressive tells whether value is one the reader takes for the row's
// option but the list cannot show.
func (row settingRow) expressive(value string) bool {
	_, ok := row.plain(value)
	return !ok && row.readerTakes(value)
}

// findRow returns the row of the option name, in any letter case.
func findRow(name string) (settingRow, bool) {
	for _, row := range settingRows {
		if strings.EqualFold(row.name, name) {
			return row, true
		}
	}
	return settingRow{}, false
}

// checkValue returns the row of change and the plain spelling of its value,
// or an error if the option is not in the list or the value is not a plain
// one the reader takes.
func checkValue(change Change) (settingRow, string, error) {
	row, ok := findRow(change.Name)
	if !ok {
		return row, "", fmt.Errorf("%q is not a setting of the list", change.Name)
	}

	value, ok := row.plain(change.Value)
	if !ok || !row.readerTakes(value) {
		return row, "", fmt.Errorf("%s = %q is not a value the list can set", row.name, change.Value)
	}
	return row, value, nil
}

// Settings returns the settings that have a plain form, in the order of the
// example file, with the values conf runs with. Where a value comes from is
// found in the settings file as it is now; a file that is not there counts
// as setting nothing, and for one that is there and cannot be read it is
// what the file set when conf read it.
func (conf *Config) Settings() []Setting {
	inFile, err := optionsInFile(conf.SettingsFile())
	if errors.Is(err, fs.ErrNotExist) {
		inFile = nil
	} else if err != nil {
		inFile = conf.fileSet
	}

	defaults := defaultConfig()
	help := exampleHelp()

	settings := make([]Setting, 0, len(settingRows))
	for _, row := range settingRows {
		value := row.value(conf)

		source := conf.overrides[strings.ToLower(row.name)]
		follows := linkedTo(row.name)
		switch {
		case source == SourceDefault && inFile[row.name]:
			source = SourceFile
		case source == SourceDefault && follows != "" && value != row.value(defaults):
			source = SourceLinked
		}
		if source != SourceLinked {
			follows = ""
		}

		_, plain := row.plain(value)
		settings = append(settings, Setting{
			Name: row.name, Kind: row.kind, Value: value, Default: row.value(defaults),
			Choices: row.choices, Min: row.min, Max: row.max, ZeroMeans: row.zeroMeans,
			Source: source, Follows: follows, Expressive: !plain, NextStart: row.nextStart, Help: help[row.name],
		})
	}
	return settings
}

// optionsInFile returns the options, by their names in settingRows, that
// the settings file path sets: those with a line the reader takes
// (settingsText.obeyed). The file is read line by line, as the reader reads
// it, so that one of any size is not held whole.
func optionsInFile(path string) (map[string]bool, error) {
	file, err := openWhenFree(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	set := map[string]bool{}
	_, err = eachSettingsLine(file, func(lineNo int, line string, long bool) {
		if lineNo == 1 {
			line = strings.TrimPrefix(line, byteOrderMark)
		}
		name, ok := optionName(line)
		if !ok || long {
			return
		}
		_, value, _ := strings.Cut(line, "=")
		if row, ok := findRow(name); ok && row.readerTakes(strings.TrimSpace(value)) {
			set[row.name] = true
		}
	})
	return set, err
}

// defaultConfig returns the options as readOptions starts them, before the
// file is read.
func defaultConfig() *Config {
	return &Config{
		Pages: PagesAuto, UseDb: true, ClickArea: DefaultClickArea, EndSpace: DefaultEndSpace,
		ParagraphSpace: DefaultParagraphSpace, Margin: DefaultMargin,
	}
}

// WithChanges returns a copy of conf with changes applied, for the program
// to run with; nothing is written. With saved, the changes count as set in
// the file (call it after SaveSettings), else as kept for this run only.
// A change of a setting that is not in the list, or that is Expressive, or
// a value the list cannot set, is an error, and nothing is changed.
func (conf *Config) WithChanges(changes []Change, saved bool) (*Config, error) {
	changed := *conf
	changed.overrides = make(map[string]Source, len(conf.overrides)+len(changes))
	for name, source := range conf.overrides {
		changed.overrides[name] = source
	}

	for _, change := range changes {
		row, value, err := checkValue(change)
		if err != nil {
			return nil, err
		}
		if row.expressive(row.value(conf)) {
			return nil, &ExpressiveError{Name: row.name}
		}

		other, before := changed.linkedValue(row.name)
		changed.setOption(row.name+"="+value, func(string, ...any) {}, false)
		delete(changed.overrides, strings.ToLower(row.name))
		if !saved {
			changed.overrides[strings.ToLower(row.name)] = SourceThisRun
		}

		// The other of readerBookStyles and readerBoxes follows this one
		// for this run. Saved, the file says so (SaveSettings), or the
		// other is not there and Settings finds that it follows.
		if other != "" && !slices.ContainsFunc(changes, func(c Change) bool { return strings.EqualFold(c.Name, other) }) {
			key := strings.ToLower(other)
			_, after := changed.linkedValue(row.name)
			switch {
			case saved && changed.overrides[key] == SourceLinked:
				delete(changed.overrides, key)
			case !saved && after != before:
				changed.overrides[key] = SourceLinked
			}
		}
	}
	return &changed, nil
}

// ExpressiveError is the refusal to change a setting through the list whose
// value is in a form the list cannot show.
type ExpressiveError struct {
	Name string
}

// Error says that the setting is set in the file.
func (e *ExpressiveError) Error() string {
	return e.Name + " is set in a form the list cannot show; change it in the settings file"
}

// exampleHelp returns the explanation of each option of the list, by name,
// from the example file: the first paragraph of the ## lines above the line
// "#name = value", without the ## and the space after it.
var exampleHelp = sync.OnceValue(func() map[string]string {
	help := map[string]string{}
	var block []string
	for _, line := range strings.Split(termreader.ConfigExample, "\n") {
		line = strings.TrimSuffix(line, "\r")
		switch {
		case strings.HasPrefix(line, "##"):
			block = append(block, strings.TrimPrefix(strings.TrimPrefix(line, "##"), " "))
		case strings.HasPrefix(line, "#") && strings.Contains(line, "="):
			name := strings.TrimSpace(strings.SplitN(line[1:], "=", 2)[0])
			if row, ok := findRow(name); ok {
				first := block
				for i, l := range block {
					if l == "" {
						first = block[:i]
						break
					}
				}
				help[row.name] = strings.Join(first, "\n")
			}
			block = nil
		default:
			block = nil
		}
	}
	return help
})

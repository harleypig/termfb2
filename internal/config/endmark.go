package config

import "fmt"

// What the reader shows below the last line of a book (readerEndMark,
// issue #227). The setting has two forms:
//
//   - the plain form, on or off as every on/off option is written: on, the
//     default, shows DefaultEndMark; off shows nothing in its row.
//   - any other value is the text itself, shown as it is written. A value
//     in double quotes is the text between them, as it is, so that the
//     words on and off, or a text with spaces at its ends, can be shown.
//     The quotes are this option's: no other value of the file is quoted.

// DefaultEndMark is the text readerEndMark = on shows.
const DefaultEndMark = "--- END OF FILE ---"

// EndMark is the value of readerEndMark. The zero value is the default,
// on.
type EndMark struct {
	// written is the value as it was written; set tells that it was
	// written at all.
	written string
	set     bool
	off     bool
	// text is the text of the expressive form, where isText says the value
	// is in that form.
	text   string
	isText bool
}

// Text returns what the reader shows below the last line of a book: empty
// with the setting off.
func (m EndMark) Text() string {
	switch {
	case m.isText:
		return m.text
	case m.off:
		return ""
	}
	return DefaultEndMark
}

// Plain tells whether the setting is in the plain form, on or off.
func (m EndMark) Plain() bool {
	return !m.isText
}

// String returns the value of the setting as it was written, or on for the
// default.
func (m EndMark) String() string {
	if !m.set {
		return onOffChoices[1]
	}
	return m.written
}

// endMarkText returns the value of readerEndMark for the list of settings:
// on or off in the plain form, else the value as it is written.
func endMarkText(m EndMark) string {
	if m.Plain() {
		return onOff(!m.off)
	}
	return m.written
}

// readEndMark reads the value of readerEndMark. Only an empty value is
// wrong; it is reported and changes nothing: old, what the option was, is
// returned. See setOption for fromFile.
func readEndMark(report func(string, ...any), value string, old EndMark, fromFile bool) EndMark {
	if value == "" {
		stays := ""
		if fromFile {
			stays = fmt.Sprintf(". It stays %q", old.String())
		}
		report("readerEndMark = %q is empty; use on, off or the text to show%s", value, stays)
		return old
	}

	if n := len(value); n >= 2 && value[0] == '"' && value[n-1] == '"' {
		return EndMark{written: value, set: true, text: value[1 : n-1], isText: true}
	}
	if on, ok := parseBool(value); ok {
		return EndMark{written: value, set: true, off: !on}
	}
	return EndMark{written: value, set: true, text: value, isText: true}
}

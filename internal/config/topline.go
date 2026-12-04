package config

import (
	"fmt"
	"strings"
	"unicode"
)

// What the line at the top of the reader shows (readerTopLine, issue #165).
// The setting has two forms, told apart by the percent sign, which only the
// pattern has:
//
//   - the plain form, a list of names in order, separated by spaces or
//     commas: "percent lines author title". Each part looks as it does in
//     the default line, parts are separated by a space, a part whose value
//     is empty is left out, and an author directly followed by the title is
//     joined to it with a dash when the book has both.
//   - the pattern form, in the notation of the status line of vim without
//     its styling, widths and alignment: %{name} is a value, %( and %)
//     enclose a group that is left out when it holds a value and every
//     value in it is empty, and %% is a percent sign. Any other text is
//     shown as it is. The value is trimmed where it is read, so a space at
//     either end is written in a group without values, %( %), which is
//     always shown; that needs no notation of its own.

// DefaultTopLine is the value of readerTopLine that gives the line the
// reader always had: "[35%] [56/160] J.Doe - The Golden Sample".
const DefaultTopLine = "percent lines author title"

// topLineValues are the values the line can show, in the order the
// messages name them, each with how it looks in the plain form. A value is
// added here and in what package app gives for it (its topLineValues).
var topLineValues = []struct{ name, plain string }{
	{"percent", "[%{percent}%%]"},
	{"lines", "[%{lines}]"},
	{"pages", "[%{pages}]"},
	{"author", "%{author}"},
	{"title", "%{title}"},
	{"chapter", "%{chapter}"},
}

// TopLineNames returns the names of the values the line can show.
func TopLineNames() []string {
	names := make([]string, len(topLineValues))
	for i, v := range topLineValues {
		names[i] = v.name
	}
	return names
}

// knownTopName tells whether name, in lower case, is one of TopLineNames.
func knownTopName(name string) bool {
	for _, v := range topLineValues {
		if v.name == name {
			return true
		}
	}
	return false
}

// topLineNameList is the names for a message: "a, b and c".
func topLineNameList() string {
	names := TopLineNames()
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// TopLine is the value of readerTopLine. The zero value is the default,
// DefaultTopLine.
type TopLine struct {
	// text is the value as it was written; set tells that it was written
	// at all.
	text string
	set  bool
	// parts is the names of the plain form, in lower case, and pattern the
	// nodes of the pattern form; pattern is nil in the plain form.
	parts   []string
	pattern []topNode
}

// topNode is a piece of a pattern: text shown as it is, a value (name), or
// a group of nodes.
type topNode struct {
	text  string
	name  string
	group []topNode
	// isGroup tells a group from text, as an empty group has no nodes
	isGroup bool
}

// String returns the value of the setting as it was written, or
// DefaultTopLine for the default.
func (t TopLine) String() string {
	if !t.set {
		return DefaultTopLine
	}
	return t.text
}

// Plain tells whether the setting is in the plain form, a list of names.
func (t TopLine) Plain() bool {
	return t.pattern == nil
}

// Render returns the line for the values value gives by name; value gets
// only the names of TopLineNames.
func (t TopLine) Render(value func(name string) string) string {
	if t.pattern != nil {
		line, _, _ := renderTop(t.pattern, value)
		return line
	}

	parts := t.parts
	if !t.set {
		parts = strings.Fields(DefaultTopLine)
	}

	var shown []string
	for i := 0; i < len(parts); i++ {
		line, _, _ := renderTop([]topNode{{isGroup: true, group: plainNodes[parts[i]]}}, value)
		if parts[i] == "author" && i+1 < len(parts) && parts[i+1] == "title" {
			// the dash only between the two, so that a book without an
			// author shows no stray " - " before its title
			line = joinNonEmpty(" - ", line, value("title"))
			i++
		}
		if line != "" {
			shown = append(shown, line)
		}
	}
	return strings.Join(shown, " ")
}

// joinNonEmpty joins the texts that are not empty with sep.
func joinNonEmpty(sep string, texts ...string) string {
	var kept []string
	for _, text := range texts {
		if text != "" {
			kept = append(kept, text)
		}
	}
	return strings.Join(kept, sep)
}

// plainNodes are the patterns of topLineValues by name.
var plainNodes = func() map[string][]topNode {
	nodes := make(map[string][]topNode, len(topLineValues))
	for _, v := range topLineValues {
		nodes[v.name] = mustParseTopPattern(v.plain)
	}
	return nodes
}()

// renderTop returns the text of nodes, with how many values are in them at
// any depth and how many of those are not empty. A group whose values are
// all empty gives no text; a group without values is kept.
func renderTop(nodes []topNode, value func(string) string) (line string, values, filled int) {
	var b strings.Builder
	for _, n := range nodes {
		switch {
		case n.isGroup:
			text, v, f := renderTop(n.group, value)
			values += v
			filled += f
			if v == 0 || f > 0 {
				b.WriteString(text)
			}
		case n.name != "":
			text := value(n.name)
			values++
			if text != "" {
				filled++
			}
			b.WriteString(text)
		default:
			b.WriteString(n.text)
		}
	}
	return b.String(), values, filled
}

// readTopLine reads the value of readerTopLine and reports what is wrong
// with it, and where. A wrong value changes nothing: old, what the option
// was, is returned. See setOption for fromFile.
func readTopLine(report func(string, ...any), value string, old TopLine, fromFile bool) TopLine {
	line, problem := parseTopLine(value)
	if problem == "" {
		return line
	}

	stays := ""
	if fromFile {
		stays = fmt.Sprintf(". It stays %q", old.String())
	}
	report("readerTopLine = %q: %s%s", value, problem, stays)
	return old
}

// parseTopLine reads a value of readerTopLine, and returns what is wrong
// with it, or "". A value with a percent sign is a pattern, and any other
// value a list of names.
func parseTopLine(value string) (TopLine, string) {
	if strings.Contains(value, "%") {
		nodes, problem := parseTopPattern(value)
		if problem != "" {
			return TopLine{}, problem
		}
		if nodes == nil {
			nodes = []topNode{}
		}
		return TopLine{text: value, set: true, pattern: nodes}, ""
	}

	parts := strings.FieldsFunc(value, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
	for i, part := range parts {
		parts[i] = strings.ToLower(part)
		if !knownTopName(parts[i]) {
			return TopLine{}, fmt.Sprintf("%q is none of %s; for text between the values, write the pattern form, as in %%{title} - %%{author}", part, topLineNameList())
		}
	}
	return TopLine{text: value, set: true, parts: parts}, ""
}

// parseTopPattern reads a pattern into nodes, and returns what is wrong
// with it, with the character it is at, counted from 1, or "".
func parseTopPattern(pattern string) ([]topNode, string) {
	runes := []rune(pattern)
	// open holds the nodes of the groups that are not closed yet, outermost
	// first, and where each was opened
	type openGroup struct {
		nodes []topNode
		at    int
	}
	open := []openGroup{{}}
	var text strings.Builder
	add := func(n topNode) {
		top := &open[len(open)-1]
		if text.Len() > 0 {
			top.nodes = append(top.nodes, topNode{text: text.String()})
			text.Reset()
		}
		if n.name != "" || n.isGroup {
			top.nodes = append(top.nodes, n)
		}
	}

	for i := 0; i < len(runes); i++ {
		if runes[i] != '%' {
			text.WriteRune(runes[i])
			continue
		}

		at := i + 1
		if i+1 == len(runes) {
			return nil, fmt.Sprintf("at character %d, the pattern ends in a single %%; write %%%% for a percent sign", at)
		}
		i++
		switch runes[i] {
		case '%':
			text.WriteRune('%')
		case '{':
			end := i + 1
			for end < len(runes) && runes[end] != '}' {
				end++
			}
			if end == len(runes) {
				return nil, fmt.Sprintf("at character %d, %%{ is not closed with }", at)
			}
			name := strings.ToLower(string(runes[i+1 : end]))
			if trimmed := strings.TrimSpace(name); trimmed != name && knownTopName(trimmed) {
				return nil, fmt.Sprintf("at character %d, %%{%s} has spaces in the braces; write %%{%s}", at, string(runes[i+1:end]), strings.TrimSpace(string(runes[i+1:end])))
			}
			if !knownTopName(name) {
				return nil, fmt.Sprintf("at character %d, %%{%s} is none of %s", at, string(runes[i+1:end]), topLineNameList())
			}
			add(topNode{name: name})
			i = end
		case '(':
			add(topNode{})
			open = append(open, openGroup{at: at})
		case ')':
			if len(open) == 1 {
				return nil, fmt.Sprintf("at character %d, %%) closes no group", at)
			}
			add(topNode{})
			group := open[len(open)-1]
			open = open[:len(open)-1]
			add(topNode{isGroup: true, group: group.nodes})
		default:
			return nil, fmt.Sprintf("at character %d, %% is followed by %q; write %%{name} for a value, %%( and %%) around a group, and %%%% for a percent sign", at, string(runes[i]))
		}
	}

	if len(open) > 1 {
		return nil, fmt.Sprintf("at character %d, %%( is not closed with %%)", open[len(open)-1].at)
	}
	add(topNode{})
	return open[0].nodes, ""
}

// mustParseTopPattern reads a pattern of this file, which has no mistakes.
func mustParseTopPattern(pattern string) []topNode {
	nodes, problem := parseTopPattern(pattern)
	if problem != "" {
		panic(problem)
	}
	return nodes
}

package confirm

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/harleypig/termfb2/internal/app"
)

// Tests for how the question of the delete confirmation is fitted into its
// window (issue #83): its words, the title that is shortened, the lines.
// The layouts as a whole - where the window goes in terminals of many sizes,
// and what is left of long titles - are tested through the display that
// draws them, in internal/tui, and in a terminal (internal/termtest).

// The question of the confirmation without the title.
const (
	confirmBefore = "Information about book '"
	confirmAfter  = "' will be removed from the library. Continue?"
)

// The title in the question: whole, or its first and last characters with
// three dots between them.
func TestRemoveBookWords(t *testing.T) {
	tests := []struct {
		title string
		keep  int
		want  string // the words of the title, glued ones after a "+"
	}{
		{"War and Peace", 13, "'War and Peace'"},
		{"War and Peace", 99, "'War and Peace'"},
		{"War and Peace", 9, "'War a +... +eace'"},
		// no space next to the dots
		{"War and Peace", 8, "'War +... +eace'"},
		{"War and Peace", 7, "'War +... +ace'"},
		{"War and Peace", 12, "'War an +... +Peace'"},
		// a quote is not a word of its own
		{"War and Peace", 1, "'W +...'"},
		{"War and Peace", 0, "'...'"},
		{"Война и мир", 4, "'Во +... +ир'"},
		{"", 0, "''"},
	}
	for _, tt := range tests {
		var got []string
		for _, word := range questionWords(app.RemoveBookQuestion(tt.title), tt.keep) {
			switch {
			case !word.Title && word.Glued:
				t.Errorf("title %q, keep %d: %q is glued", tt.title, tt.keep, word.Text)
			case word.Title && word.Glued:
				got = append(got, "+"+word.Text)
			case word.Title:
				got = append(got, word.Text)
			}
		}
		if got := strings.Join(got, " "); got != tt.want {
			t.Errorf("title %q, keep %d: the title is %q, want %q", tt.title, tt.keep, got, tt.want)
		}
	}

	var all []string
	for _, word := range questionWords(app.RemoveBookQuestion("Bleak House"), 99) {
		all = append(all, word.Text)
	}
	if got, want := strings.Join(all, " "), confirmBefore+"Bleak House"+confirmAfter; got != want {
		t.Errorf("the question is %q, want %q", got, want)
	}
}

func TestWrapConfirmWords(t *testing.T) {
	// a word after a "+" is glued to the one before it
	words := func(text string) []Word {
		var words []Word
		for _, word := range strings.Fields(text) {
			glued := strings.HasPrefix(word, "+")
			words = append(words, Word{Text: strings.TrimPrefix(word, "+"), Glued: glued})
		}
		return words
	}
	tests := []struct {
		text  string
		width int
		want  string // the lines, with "|" between them
	}{
		{"", 10, ""},
		{"one", 10, "one"},
		{"one two", 7, "one two"},
		{"one two", 6, "one|two"},
		{"one two three four", 9, "one two|three|four"},
		{"one two three four", 10, "one two|three four"},
		// a word that is longer than a line: on lines of its own, and the
		// line of its last piece goes on
		{"a abcdefghij b", 4, "a|abcd|efgh|ij b"},
		{"abcdefgh", 4, "abcd|efgh"},
		{"abcdefgh i", 4, "abcd|efgh|i"},
		{"мир и война", 5, "мир и|война"},
		// glued words: no space between them, but a line can end there
		{"one +... +two", 9, "one...two"},
		{"one +... +two", 8, "one...|two"},
		{"four +... +two", 6, "four|...two"},
		{"four +... +two", 5, "four|...|two"},
		{"a one +... +two b", 6, "a one|...two|b"},
	}
	for _, tt := range tests {
		var lines []string
		for _, line := range wrapWords(words(tt.text), tt.width) {
			text := LineText(line)
			lines = append(lines, text)
			if got := LineLength(line); got != utf8.RuneCountInString(text) || got > tt.width {
				t.Errorf("%q in lines of %d: LineLength of %q = %d", tt.text, tt.width, text, got)
			}
		}
		if got := strings.Join(lines, "|"); got != tt.want {
			t.Errorf("%q in lines of %d: %q, want %q", tt.text, tt.width, got, tt.want)
		}
	}
}

// A question is whatever pieces the application gives: with spaces between
// them or without, with a title or without one, with more than one.
func TestConfirmWordsOfAnyQuestion(t *testing.T) {
	// the words, a title word in brackets, a glued one after a "+"
	shown := func(words []Word) string {
		var out []string
		for _, word := range words {
			text := word.Text
			if word.Title {
				text = "[" + text + "]"
			}
			if word.Glued {
				text = "+" + text
			}
			out = append(out, text)
		}
		return strings.Join(out, " ")
	}
	tests := []struct {
		name     string
		question []app.TextPart
		keep     int
		want     string
	}{
		{"nothing", nil, 0, ""},
		{"no title", []app.TextPart{{Text: "Remove the book?"}}, 0, "Remove the book?"},
		{"only spaces", []app.TextPart{{Text: " \n "}}, 0, ""},
		{
			"spaces in the pieces around the title",
			[]app.TextPart{{Text: "Remove "}, {Text: "'Emma'", Title: true}, {Text: " now?"}}, 4,
			"Remove ['Emma'] now?",
		},
		{
			"the space at one side only",
			[]app.TextPart{{Text: "Remove"}, {Text: " 'Emma'", Title: true}, {Text: " now?"}}, 99,
			"Remove ['Emma'] now?",
		},
		{
			// what follows a piece without a space goes on in the same word
			"no spaces between the pieces",
			[]app.TextPart{{Text: "Remove:"}, {Text: "'Emma'", Title: true}, {Text: "?"}}, 99,
			"Remove: +['Emma'] +?",
		},
		{
			"a line break between the pieces",
			[]app.TextPart{{Text: "Remove\n"}, {Text: "'Emma'", Title: true}, {Text: "\tnow?"}}, 99,
			"Remove ['Emma'] now?",
		},
		{
			"an empty piece between two",
			[]app.TextPart{{Text: "Remove"}, {Text: ""}, {Text: "'Emma'", Title: true}}, 99,
			"Remove +['Emma']",
		},
		{
			"a shortened title that is glued",
			[]app.TextPart{{Text: "Remove:"}, {Text: "'War and Peace'", Title: true}, {Text: "?"}}, 8,
			"Remove: +['War] +[...] +[eace'] +?",
		},
		{
			"a title shortened to its dots that is glued",
			[]app.TextPart{{Text: "Remove:"}, {Text: "'War and Peace'", Title: true}, {Text: "?"}}, 0,
			"Remove: +['...'] +?",
		},
		{
			// only the first title is shortened
			"two titles",
			[]app.TextPart{{Text: "'War and Peace'", Title: true}, {Text: " or "}, {Text: "'War and Peace'", Title: true}}, 2,
			"['W] +[...] +[e'] or ['War] [and] [Peace']",
		},
		{
			// also where the first one is shown whole
			"a short title and a long one",
			[]app.TextPart{{Text: "'Emma'", Title: true}, {Text: " or "}, {Text: "'War and Peace'", Title: true}}, 4,
			"['Emma'] or ['War] [and] [Peace']",
		},
		{
			// nothing around the title: its first and last character stay
			"a title without quotation marks",
			[]app.TextPart{{Text: "Remove "}, {Text: "Villette", Title: true}}, 2,
			"Remove [Vi] +[...] +[te]",
		},
		{"a title of one character", []app.TextPart{{Text: "X", Title: true}}, 0, "[X]"},
		{"a title of no character", []app.TextPart{{Text: "Remove "}, {Text: "", Title: true}, {Text: "?"}}, 0, "Remove ?"},
	}
	for _, tt := range tests {
		if got := shown(questionWords(tt.question, tt.keep)); got != tt.want {
			t.Errorf("%s, keep %d: the words are %q, want %q", tt.name, tt.keep, got, tt.want)
		}
	}
}

// The number of characters of a title that can be left out.
func TestTitleLength(t *testing.T) {
	tests := []struct {
		question []app.TextPart
		want     int
	}{
		{app.RemoveBookQuestion("Villette"), 8},
		{app.RemoveBookQuestion("War and Peace"), 13},
		{app.RemoveBookQuestion("  Bleak\n\tHouse "), 11},
		{app.RemoveBookQuestion("Война и мир"), 11},
		{app.RemoveBookQuestion(""), 0},
		{[]app.TextPart{{Text: "Remove the book?"}}, -1},
		{nil, -1},
	}
	for _, tt := range tests {
		if got := titleLength(tt.question); got != tt.want {
			t.Errorf("titleLength(%+v) = %d, want %d", tt.question, got, tt.want)
		}
	}
}

// A question without a title is laid out as it is: nothing is left out of
// words that are not a title, also where they do not fit.
func TestQuestionWithoutATitle(t *testing.T) {
	question := []app.TextPart{{Text: strings.Repeat("Remove the book? ", 12)}}
	layout := Question(question, 27, 17)
	var lines []string
	for _, line := range layout.Lines {
		lines = append(lines, LineText(line))
		if n := LineLength(line); n > layout.TextWidth {
			t.Errorf("the line %q is %d characters long, the text is %d wide", LineText(line), n, layout.TextWidth)
		}
	}
	if got, want := strings.Join(lines, " "), strings.TrimSpace(question[0].Text); got != want {
		t.Errorf("the question is %q, want %q", got, want)
	}
}

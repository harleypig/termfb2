package app

import (
	"slices"
	"strings"
	"testing"
)

// The question of the confirmation without the title.
const (
	confirmBefore = "Information about book '"
	confirmAfter  = "' will be removed from the library. Continue?"
)

func TestRemoveBookQuestion(t *testing.T) {
	tests := []struct {
		name  string
		title string
		// the title as the question has it
		want string
	}{
		{"a title", "Sample Book", "Sample Book"},
		{"one word", "Villette", "Villette"},
		{"outside ASCII", "Война и мир", "Война и мир"},
		{"no title", "", ""},
		// a title is one line: spaces of any kind and number are one
		{"line breaks and spaces", "  Bleak\n\tHouse ", "Bleak House"},
		{"only spaces", " \n ", ""},
		// nothing in a title is written for a display: it is given as it is
		{"what a display may read as a command", "a <c:red>b< <b:blue> <t:> <", "a <c:red>b< <b:blue> <t:> <"},
		{"quotation marks", "The 'Quoted' One", "The 'Quoted' One"},
		{"a long title", strings.Repeat("The Extraordinarily Long Title of a Book. ", 5), strings.TrimSpace(strings.Repeat("The Extraordinarily Long Title of a Book. ", 5))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parts := RemoveBookQuestion(tt.title)

			// the pieces one after another are the question
			var text strings.Builder
			var titles []string
			for _, part := range parts {
				text.WriteString(part.Text)
				if part.Title {
					titles = append(titles, part.Text)
				}
			}
			if got, want := text.String(), confirmBefore+tt.want+confirmAfter; got != want {
				t.Errorf("the question is %q, want %q", got, want)
			}
			// the title, with its quotation marks, is one piece that says so
			if want := []string{"'" + tt.want + "'"}; !slices.Equal(titles, want) {
				t.Errorf("the pieces that are the title: %q, want %q", titles, want)
			}
		})
	}
}

package app

import (
	"strings"
	"testing"
)

// The list of the keys is the one source of the help (#112); what is made
// from it here has to hold all of it.

func TestKeysOfEndsWithTheKeysOfEveryView(t *testing.T) {
	for _, view := range KeyViews {
		lines := KeysOf(view)
		if len(lines) <= len(everywhereKeys) {
			t.Fatalf("the %s has no keys of its own", KeyViewName(view))
		}
		tail := lines[len(lines)-len(everywhereKeys):]
		for i, line := range tail {
			if line.What != everywhereKeys[i].What {
				t.Errorf("the help of the %s ends with %q, want %q", KeyViewName(view), line.What, everywhereKeys[i].What)
			}
		}
		for _, line := range lines {
			if len(line.Keys) == 0 || line.What == "" {
				t.Errorf("a line of the help of the %s is incomplete: %+v", KeyViewName(view), line)
			}
		}

		// what a caller does with the lines does not change the list
		lines[0].What = "changed"
		if again := KeysOf(view); again[0].What == "changed" {
			t.Errorf("changing what KeysOf returned for the %s changed the list", KeyViewName(view))
		}
	}
}

// Ctrl+D and Ctrl+U move half a page in the reader, as d and u do and as in
// less and vi (issue #152); in the library Ctrl+U stays the key that clears
// the filter.
func TestKeysOfHalfAPage(t *testing.T) {
	keysFor := func(view KeyView, what string) []string {
		for _, line := range KeysOf(view) {
			if line.What == what {
				return line.Keys
			}
		}
		return nil
	}
	for what, want := range map[string]string{"half a page down": "d, Ctrl+D", "half a page up": "u, Ctrl+U"} {
		if got := strings.Join(keysFor(ViewReader, what), ", "); got != want {
			t.Errorf("the reader's keys for %s are %q, want %q", what, got, want)
		}
	}
	if got := strings.Join(keysFor(ViewLibrary, "clear the filter"), ", "); got != "Ctrl+U" {
		t.Errorf("the library's keys to clear the filter are %q, want Ctrl+U", got)
	}
}

// TestKeyHint and TestKeyViewName go over the program's own list of views
// (KeyViews), so a view added to it with no hint or name written here goes
// red, rather than being left out of both tests.
func TestKeyHint(t *testing.T) {
	hints := map[KeyView]string{
		ViewReader:        "F1 help  q quit",
		ViewLibrary:       "F1 help  Esc back",
		ViewQuestion:      "F1 help  Esc cancel",
		ViewHelp:          "Esc close",
		ViewContents:      "F1 help  Esc back",
		ViewSettings:      "F1 help  Esc back",
		ViewSettingValues: "F1 help  Esc close",
		ViewLeaveSettings: "F1 help  Esc back",
	}
	for _, view := range KeyViews {
		want, ok := hints[view]
		if !ok {
			t.Errorf("the %s (view %d) has no hint in this test", KeyViewName(view), view)
			continue
		}
		if got := KeyHint(view); got != want {
			t.Errorf("the hint of the %s is %q, want %q", KeyViewName(view), got, want)
		}
		// it has to fit into the bottom line of the smallest terminal
		if len(want) > MinTerminalWidth-2 {
			t.Errorf("the hint of the %s is %d characters long", KeyViewName(view), len(want))
		}
	}
}

// A view that KeyViewName does not know is named "Reader"; the names of all
// views being different catches that even where the name below is wrong.
func TestKeyViewName(t *testing.T) {
	names := map[KeyView]string{
		ViewReader: "Reader", ViewLibrary: "Library", ViewQuestion: "Remove book", ViewHelp: "Help",
		ViewContents: "Contents", ViewSettings: "Settings", ViewSettingValues: "Values", ViewLeaveSettings: "Settings changed",
	}
	seen := map[string]KeyView{}
	for _, view := range KeyViews {
		got := KeyViewName(view)
		if want, ok := names[view]; !ok {
			t.Errorf("view %d (%q) has no name in this test", view, got)
		} else if got != want {
			t.Errorf("KeyViewName(%d) = %q, want %q", view, got, want)
		}
		if other, ok := seen[got]; ok {
			t.Errorf("views %d and %d are both named %q", other, view, got)
		}
		seen[got] = view
	}
}

// The help on the command line lists every line of every view, under a
// heading for the view, and the keys that work everywhere once.
func TestKeysText(t *testing.T) {
	text := KeysText()
	for _, view := range KeyViews {
		section, _, found := strings.Cut(text[strings.Index(text, "\n"+KeyViewName(view)+":\n")+1:], "\n\n")
		if !found {
			t.Fatalf("no section for the %s in\n%s", KeyViewName(view), text)
		}
		for _, line := range viewKeys[view] {
			if !strings.Contains(section, strings.Join(line.Keys, ", ")) || !strings.Contains(section, line.What) {
				t.Errorf("the section of the %s does not list %v: %s", KeyViewName(view), line.Keys, line.What)
			}
		}
	}
	for _, line := range everywhereKeys {
		if strings.Count(text, line.What) != 1 {
			t.Errorf("%q is not listed once", line.What)
		}
	}

	// the mouse of the reader with readerMouse = select (#160), under a
	// heading of its own right after the reader's, which names the lines
	// it stands for
	selecting := "\nReader with readerMouse=select, instead of Wheel, Click, Shift+drag:\n"
	reader := strings.Index(text, "\n"+KeyViewName(ViewReader)+":\n")
	at := strings.Index(text, selecting)
	// the empty line that ends the reader's section begins the next heading
	if at < 0 || reader < 0 || at != reader+1+strings.Index(text[reader+1:], "\n\n")+1 {
		t.Errorf("no section %q right after the reader's in\n%s", strings.TrimSpace(selecting), text)
	} else {
		section, _, _ := strings.Cut(text[at+len(selecting):], "\n\n")
		for _, line := range selectingMouse {
			if !strings.Contains(section, strings.Join(line.Keys, ", ")) || !strings.Contains(section, line.What) {
				t.Errorf("the section of readerMouse = select does not list %v: %s", line.Keys, line.What)
			}
		}
	}

	// a long list of keys gets a line of its own, and what they do the next
	if want := "  Tab, Shift+Tab, Up, Down, Left, Right\n" + strings.Repeat(" ", 26) + "choose the other answer\n"; !strings.Contains(text, want) {
		t.Errorf("a long list of keys is not on its own line:\n%s", text)
	}
	if want := "  Down, j" + strings.Repeat(" ", 24-len("Down, j")) + "one line down\n"; !strings.Contains(text, want) {
		t.Errorf("a short list of keys is not in its column:\n%s", text)
	}
	for _, row := range strings.Split(text, "\n") {
		if len([]rune(row)) > 79 {
			t.Errorf("the row %q is wider than 79 characters", row)
		}
	}
}

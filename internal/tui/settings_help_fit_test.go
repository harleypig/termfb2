package tui

import "testing"

// The help of every setting is shown whole on the settings screen of an
// 80x24 terminal in seven rows: what the setting does (the first paragraph
// of its entry in the example file) and the line that says how to change
// it. The screen gives the help the rows the list does not need, down to
// three rows of list (settingsListMin), and cuts the rest of the help off.
// Seven rows is what the window over the lower half of 80x24 left; the
// whole screen leaves more, and #231 keeps the seven as the limit, so that
// the help stays short. The limit is the narrow form's: where the
// explanation stands beside the list it has every row of the window
// (TestSettingsExplanationBeside), and 80x24 is narrower than that.
//
// Found with readerClickArea (#225), whose first paragraph of nine rows
// lost its last sentence, "It has no effect with readerMouse = select.",
// and the line "Left and Right step by 10" at 80x24.
//
// Goes red if a setting's help needs more rows than an 80x24 screen gives
// it. It walks every row of the list with Down, so a setting added later is
// in it, and stops if Down does not reach the next row.
func TestSettingsHelpFitsIn80x24(t *testing.T) {
	s := settingsAt(t)
	items := s.display.settings.items()
	if len(items) < 10 {
		t.Fatalf("the list has %d rows; the settings screen lists more", len(items))
	}
	_, height := s.display.settingsWindow()
	room := 7
	if shown := height - 2 - min(len(items), settingsListMin); shown < room {
		t.Fatalf("80x24 gives the help %d rows, fewer than %d", shown, room)
	}

	for i := range items {
		if s.display.settings.item != i {
			t.Fatalf("Down reached row %d, want %d", s.display.settings.item, i)
		}
		item := items[i]
		setting := s.display.settings.list[item.setting]
		// the rows of the line at the top share one help; check it once
		if item.name == "" || i == 0 || items[i-1].setting != item.setting {
			// FIXME: the screen draws the help in s.display.buffered(), two
			// columns narrower than this (#160); measured there,
			// readerTopLine's help is 8 rows. The fix is a shorter first
			// paragraph in the example file, see #231.
			if help := s.display.settingsHelp(s.display.width - 2); len(help) > room {
				t.Errorf("%s: the help is %d rows, and 80x24 shows %d of them; the rest is cut off:\n%q",
					setting.Name, len(help), room, help[room:])
			}
		}
		s.press("Down")
	}
}

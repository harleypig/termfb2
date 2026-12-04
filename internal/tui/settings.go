package tui

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/harleypig/termreader/internal/app"
	cf "github.com/harleypig/termreader/internal/config"
)

// The settings screen (issue #168): s in the reader opens it. It lists the
// settings that have a plain form (cf.Config.Settings), each with its value
// and where the value comes from, and says what the selected one does. It
// takes the whole screen (#231). A change takes effect at once all the same,
// and p, or a click on the label (P)review in the bottom line, shows the
// reader with it: the screen is also the way to try a setting.
//
// The settings are in groups, each under a heading row (settingGroups). Up
// and Down select a setting, Page Up and Page Down one a page away, Home
// and End the first and the last; a heading is never selected, and the
// keys and the mouse pass over it. Right gives the selected setting the
// next value, Left the one before: on and off flip, a choice and a colour
// step through their names and go round, and a number steps by ten, down to
// 0 where 0 means something. Enter on a setting with a fixed list of values
// opens the list (settings_values.go), and on a number of more than ten
// values gives it the next value. Digits on a number type it; Enter takes
// it. A click on a row
// selects it, and a click on the selected row opens its list where it has
// one. readerTopLine is a
// row for each value the line can show, each on or off, in one fixed order
// (topLineOrder), so that the screen never has to edit an order.
//
// p shows the preview: the reader as it is with the changes so far, and a
// line in its bottom line that says how to come back. It is only a look:
// any key or click comes back to the screen, at the selected setting, and
// does nothing else; nothing is saved, dropped or given to the program by
// it, and the screen cannot be left from it.
//
// Escape leaves. Without a change nothing is asked; with one, a question
// over the screen asks whether to save the changes to the settings file,
// keep them for this run only, or drop them, when the reader goes back to
// what it showed.

// topLineOrder is the order the settings screen shows the values of the line
// at the top in: those of the default line in its order, then the others.
// A line in another order is set in the file, and is left alone.
var topLineOrder = func() []string {
	order := strings.Fields(cf.DefaultTopLine)
	for _, name := range cf.TopLineNames() {
		if !slices.Contains(order, name) {
			order = append(order, name)
		}
	}
	return order
}()

// The answers to the question on leaving, in the order of their buttons.
const (
	leaveSave = iota
	leaveThisRun
	leaveDrop
	leaveAnswers
)

// leaveNames are the names of the buttons of the question on leaving.
var leaveNames = [leaveAnswers]string{"Save", "This run", "Drop"}

// leaveQuestion is what the question on leaving asks.
const leaveQuestion = "Save the changes to the settings file, keep them for this run only, or drop them?"

// numberStep is how much Left and Right change a number.
const numberStep = 10

// maxTyped is the most digits a typed number has.
const maxTyped = 4

// settingItem is a row of the settings screen: a setting, or for
// readerTopLine one of the values the line shows.
type settingItem struct {
	// setting is the index of the setting in the list.
	setting int
	// name is the value of readerTopLine the row turns on or off; empty for
	// a row that is the whole setting.
	name string
}

// settingsView is the settings screen while settingsOpen is set.
type settingsView struct {
	// base is the configuration the program ran with when the screen was
	// opened, and baseList its settings: dropping the changes goes back to
	// it, and a change back to its value is no change.
	base     *cf.Config
	baseList []cf.Setting
	// changes are the settings changed on the screen, in the order they
	// were first changed, and list the settings with them.
	changes []cf.Change
	list    []cf.Setting
	// item is the selected row and top the first row on the screen.
	item, top int
	// typing is set while a number is typed, and typed is what is typed.
	typing bool
	typed  string
	// leaving is set while the question on leaving is asked, and answer is
	// the chosen answer.
	leaving bool
	answer  int
	// previewing is set while the reader is shown instead of the screen
	// (previewEnded).
	previewing bool
	// values is the open list of the selected row, while it is open.
	values valueList
	// notice is what the screen says about the last thing that went wrong
	// - a save that failed, a setting that cannot be changed here - until
	// the next key; empty for nothing.
	notice pathNotice
	// fileSays is, by name, what the settings file sets when the screen was
	// opened, for each setting it sets to another value than the one the
	// program runs with (fileSays).
	fileSays map[string]string
}

// settingEditable tells whether the screen can change s.
func settingEditable(s cf.Setting) bool {
	return !s.Expressive && (s.Kind != cf.KindNames || topLineEditable(s))
}

// notChangeableWhere says where a value the screen cannot change was set:
// with -o for this start, or in the file.
func notChangeableWhere(s cf.Setting) string {
	if s.Source == cf.SourceCommandLine {
		return noteSetWithO
	}
	return noteSetInFile
}

// topLineEditable tells whether the screen can turn the values of
// readerTopLine on and off: its value is the plain form with the names in
// topLineOrder.
func topLineEditable(s cf.Setting) bool {
	if s.Kind != cf.KindNames || s.Expressive {
		return false
	}
	at := 0
	for _, name := range strings.Fields(s.Value) {
		i := slices.Index(topLineOrder[at:], name)
		if i < 0 {
			return false
		}
		at += i + 1
	}
	return true
}

// settingGroup is a group of the settings screen (#231): a heading row, and
// below it the rows of the settings it names, in the order of the list.
type settingGroup struct {
	name     string
	settings []string
}

// settingGroups are the groups of the settings screen, in their order: the
// areas of the settings screen in docs/GOAL.md. They are the screen's
// alone; the settings file and its example keep one order of their own.
// TestSettingsGroupsHoldEverySettingOnce fails while a setting of the list
// is in no group or in two.
var settingGroups = []settingGroup{
	{"Library", []string{"useDb"}},
	{"Colours and styles", []string{"textColor", "backColor", "readerStyles", "readerBookStyles", "readerBoxes", "readerEndMark"}},
	{"Page", []string{
		"justify", "readerPages", "readerMaxWidth", "readerParagraphSpace", "readerMargin",
		"readerTopLine", "readerEndSpace",
	}},
	{"Mouse", []string{"readerMouse", "readerClickArea"}},
	{"Search", []string{"readerSearch"}},
}

// settingsLine is a row of the list as the screen shows it: the heading of
// a group, or the row item of items.
type settingsLine struct {
	heading string
	item    int
}

// layout returns the rows that can be selected, group by group, and the
// rows of the list on the screen: those with the heading of each group
// above its own.
func (v settingsView) layout() (items []settingItem, lines []settingsLine) {
	for _, group := range settingGroups {
		lines = append(lines, settingsLine{heading: group.name, item: -1})
		for i, s := range v.list {
			if !slices.Contains(group.settings, s.Name) {
				continue
			}
			names := []string{""}
			if topLineEditable(s) {
				names = topLineOrder
			}
			for _, name := range names {
				lines = append(lines, settingsLine{item: len(items)})
				items = append(items, settingItem{setting: i, name: name})
			}
		}
	}
	return items, lines
}

// items returns the rows that can be selected: the settings, and the
// values of readerTopLine, group by group. A heading is none of them.
func (v settingsView) items() []settingItem {
	items, _ := v.layout()
	return items
}

// lines returns the rows of the list on the screen (layout).
func (v settingsView) lines() []settingsLine {
	_, lines := v.layout()
	return lines
}

// lineOf returns the row of the list on the screen that shows item, and the
// row of the heading of its group.
func (v settingsView) lineOf(item int) (line, heading int) {
	for i, l := range v.lines() {
		switch {
		case l.heading != "":
			heading = i
		case l.item == item:
			return i, heading
		}
	}
	return 0, 0
}

// selected returns the setting of the selected row, and the row.
func (v settingsView) selected() (cf.Setting, settingItem) {
	items := v.items()
	item := items[min(v.item, len(items)-1)]
	return v.list[item.setting], item
}

// changed tells whether a setting was changed on the screen.
func (v settingsView) changed(name string) bool {
	return slices.ContainsFunc(v.changes, func(c cf.Change) bool { return c.Name == name })
}

// openSettings returns the display with the settings screen open, the first
// setting selected.
func (d display) openSettings() display {
	base := d.session.Config()
	list := base.Settings()
	d.settings = settingsView{base: base, baseList: list, list: list, fileSays: fileSays(base, list)}
	d.settingsOpen = true
	return d
}

// fileSays returns, by name, the value the settings file gives now for each
// setting of list that the program runs with another value of, where that
// value is the file's own: the file read at the start, or the default. That
// happens when another running reader saved since, or a line was changed or
// taken out by hand (#160); the screen shows what this reader runs with,
// and says what the file says - for a line taken out, or the file removed,
// the default. A file that is there and cannot be read says nothing here:
// its lines may still be what they were. A value given with -o or kept for
// this run is meant to differ from the file, and is left out.
func fileSays(base *cf.Config, list []cf.Setting) map[string]string {
	if base.SettingsDir() == "" {
		return nil
	}
	file, err := cf.InitConfigIn(base.SettingsDir())
	if err != nil || file.SettingsUnread() {
		return nil
	}

	says := map[string]string{}
	for _, inFile := range file.Settings() {
		for _, running := range list {
			if running.Name == inFile.Name && inFile.Value != running.Value &&
				(running.Source == cf.SourceFile || running.Source == cf.SourceDefault) {
				says[inFile.Name] = inFile.Value
			}
		}
	}
	return says
}

// configured returns the display after the running program was given conf
// (app.Session.Configure): the reader as it shows the book with it, and the
// colours and the mouse of the settings, which the display keeps itself.
func (d display) configured(conf *cf.Config) display {
	result := d.session.Configure(conf, textWidth(d.width))
	d = d.held(result.Book)
	d.style = textStyle(result.TextColor, result.BackColor)
	d.mouseSelects = result.MouseSelects
	if result.SearchDropped {
		d.search.marked = false
	}
	return d
}

// settingsPressed returns the display after a key while the settings screen
// is open. Every key that is not the screen's does nothing: q, c, F2 and the
// keys of the search are the reader's.
func (d display) settingsPressed(key tea.Key) display {
	d.settings.notice = pathNotice{}
	switch {
	case d.settings.leaving:
		return d.leavePressed(key)
	case d.settings.typing:
		return d.typingPressed(key)
	case d.settings.values.open:
		return d.valuesPressed(key)
	}

	switch moveOf(key) {
	case moveLineUp:
		return d.settingSelected(d.settings.item - 1)
	case moveLineDown:
		return d.settingSelected(d.settings.item + 1)
	case movePageUp:
		return d.settingSelected(d.settings.paged(-d.settingsPage()))
	case movePageDown:
		return d.settingSelected(d.settings.paged(d.settingsPage()))
	case moveHome:
		return d.settingSelected(0)
	case moveEnd:
		return d.settingSelected(len(d.settings.items()) - 1)
	case moveRight:
		return d.settingStepped(1)
	case moveLeft:
		return d.settingStepped(-1)
	}

	if letter, _ := letterOf(key); letter == 'p' {
		d.settings.previewing = true
		return d
	}

	known, text := appKey(key)
	switch {
	case known == app.KeyEnter:
		return d.valuesOpened()
	case known == app.KeyEscape:
		return d.settingsLeft()
	case known == app.KeyChar && len(text) == 1 && text[0] >= '0' && text[0] <= '9':
		if s, _ := d.settings.selected(); s.Kind == cf.KindNumber && !s.Expressive {
			d.settings.typing, d.settings.typed = true, text
		}
	}
	return d
}

// typingPressed returns the display after a key while a number is typed:
// digits are typed, Backspace takes one back, Enter takes the number and
// Escape stops typing without it.
func (d display) typingPressed(key tea.Key) display {
	known, text := appKey(key)
	switch {
	case known == app.KeyEscape:
		d.settings.typing = false
	case known == app.KeyBackspace:
		d.settings.typed = d.settings.typed[:max(len(d.settings.typed)-1, 0)]
	case known == app.KeyEnter:
		d.settings.typing = false
		s, _ := d.settings.selected()
		n, err := strconv.Atoi(d.settings.typed)
		if err != nil || !numberTaken(s, n) {
			d.settings.notice = pathNotice{before: s.Name + ": " + numberRange(s)}
			return d
		}
		return d.settingSet(s.Name, strconv.Itoa(n))
	case known == app.KeyChar && len(text) == 1 && text[0] >= '0' && text[0] <= '9' && len(d.settings.typed) < maxTyped:
		d.settings.typed += text
	}
	return d
}

// numberTaken tells whether a number setting takes n.
func numberTaken(s cf.Setting, n int) bool {
	if n == 0 && s.ZeroMeans != "" {
		return true
	}
	return n >= s.Min && (s.Max == 0 || n <= s.Max)
}

// numberRange says what a number setting takes.
func numberRange(s cf.Setting) string {
	text := strconv.Itoa(s.Min) + " or more"
	if s.Max > 0 {
		text = "from " + strconv.Itoa(s.Min) + " to " + strconv.Itoa(s.Max)
	}
	if s.ZeroMeans != "" {
		text += ", or 0 for " + s.ZeroMeans
	}
	return text
}

// settingSelected returns the display with another row selected; it stops
// at the first and the last row.
func (d display) settingSelected(item int) display {
	d.settings.item = min(max(item, 0), len(d.settings.items())-1)
	d.settings = d.settings.shown(d.settingsListRows())
	return d
}

// shown returns the screen scrolled so that the selected row is among the
// rows rows of the list on the screen, and the heading of its group with it
// where both fit: going up to the first setting of a group shows its
// heading. top counts the rows of the list on the screen, headings and all.
func (v settingsView) shown(rows int) settingsView {
	rows = max(rows, 1)
	at, heading := v.lineOf(v.item)
	v.top = min(max(v.top, at-rows+1), at)
	if at-heading < rows {
		v.top = min(v.top, heading)
	}
	v.top = max(min(v.top, len(v.lines())-rows), 0)
	return v
}

// settingsPage is how many rows of the list a page key moves by: one less
// than the screen shows, as in the reader.
func (d display) settingsPage() int {
	return max(d.settingsListRows()-1, 1)
}

// paged returns the row that is by rows of the list on the screen below the
// selected one (above it for rows below 0), headings counted: the first
// setting at or after that row going down, the last at or before it going
// up, and the last or the first setting where there is none.
func (v settingsView) paged(rows int) int {
	at, _ := v.lineOf(v.item)
	lines := v.lines()
	if rows > 0 {
		for _, l := range lines[min(at+rows, len(lines)):] {
			if l.heading == "" {
				return l.item
			}
		}
		return len(v.items()) - 1
	}

	for i := min(at+rows, len(lines)-1); i >= 0; i-- {
		if lines[i].heading == "" {
			return lines[i].item
		}
	}
	return 0
}

// settingStepped returns the display after the selected setting was given
// the next value (step 1) or the one before (step -1). A setting that is set
// in the file in a form the screen cannot show is not changed.
func (d display) settingStepped(step int) display {
	s, item := d.settings.selected()
	if !settingEditable(s) {
		d.settings.notice = pathNotice{before: s.Name + " is " + notChangeableWhere(s) + " in a form this screen cannot change"}
		return d
	}

	switch s.Kind {
	case cf.KindOnOff:
		if s.Value == "on" {
			return d.settingSet(s.Name, "off")
		}
		return d.settingSet(s.Name, "on")
	case cf.KindChoice, cf.KindColour:
		i := slices.Index(s.Choices, s.Value)
		return d.settingSet(s.Name, s.Choices[(i+step+len(s.Choices))%len(s.Choices)])
	case cf.KindNumber:
		n, _ := strconv.Atoi(s.Value)
		return d.settingSet(s.Name, strconv.Itoa(steppedNumber(s, n, step)))
	case cf.KindNames:
		names := strings.Fields(s.Value)
		on := slices.Contains(names, item.name)
		if on && len(names) == 1 {
			d.settings.notice = pathNotice{before: "the line at the top shows one value at least"}
			return d
		}
		var value []string
		for _, name := range topLineOrder {
			if name == item.name && !on || name != item.name && slices.Contains(names, name) {
				value = append(value, name)
			}
		}
		return d.settingSet(s.Name, strings.Join(value, " "))
	}
	return d
}

// stepOf returns how much Left and Right change a number setting:
// numberStep, or 1 for a setting whose numbers are fewer than that, as the
// space between paragraphs (issue #187).
func stepOf(s cf.Setting) int {
	if s.Max > 0 && s.Max-s.Min < numberStep {
		return 1
	}
	return numberStep
}

// steppedNumber returns the number after n for a number setting (step 1), or
// the one before (step -1): the next multiple of its step (stepOf), not
// below Min, and 0 below Min where 0 means something. It stops at its
// bounds.
func steppedNumber(s cf.Setting, n, step int) int {
	by := stepOf(s)
	if step > 0 {
		next := max((n/by+1)*by, s.Min)
		if s.Max > 0 {
			next = min(next, s.Max)
		}
		return next
	}

	if n <= s.Min {
		if s.ZeroMeans != "" {
			return 0
		}
		return s.Min
	}
	before := (n - 1) / by * by
	if before < s.Min {
		before = s.Min
	}
	return before
}

// settingSet returns the display after a setting was given a value on the
// screen: the running program has it at once, and the list shows it.
func (d display) settingSet(name, value string) display {
	v := d.settings
	v.changes = slices.DeleteFunc(slices.Clone(v.changes), func(c cf.Change) bool { return c.Name == name })
	for _, s := range v.baseList {
		if s.Name == name && s.Value != value {
			v.changes = append(v.changes, cf.Change{Name: name, Value: value})
		}
	}

	conf, err := v.base.WithChanges(v.changes, false)
	if err != nil {
		d.settings.notice = pathNotice{before: err.Error()}
		return d
	}
	v.list = conf.Settings()
	if len(v.changes) == 0 {
		// nothing changed: the program runs with what it ran with, sources
		// and all
		conf = v.base
		v.list = v.baseList
	}
	d.settings = v
	return d.configured(v.tried(conf))
}

// tried returns the configuration the running program is given while the
// screen is open: conf, but with the readerSearch the screen was opened
// with. A new kind could drop the kept search (app.Session.Configure),
// which Drop could not give back; Save and This run give the program the
// new kind. So the preview shows the marks of a kept search as the old kind
// found them, where leaving with the new kind may take them away.
func (v settingsView) tried(conf *cf.Config) *cf.Config {
	if conf.SearchRegexp == v.base.SearchRegexp {
		return conf
	}
	running := *conf
	running.SearchRegexp = v.base.SearchRegexp
	return &running
}

// settingsLeft returns the display after Escape on the settings screen: it
// closes if nothing was changed, and asks what to do with the changes
// otherwise.
func (d display) settingsLeft() display {
	if len(d.settings.changes) == 0 {
		d.settingsOpen = false
		return d
	}
	d.settings.leaving, d.settings.answer = true, leaveSave
	return d
}

// leavePressed returns the display after a key while the question on leaving
// is asked: Tab, Shift+Tab and the arrows choose an answer, Enter and Space
// give it, Escape goes back to the screen.
func (d display) leavePressed(key tea.Key) display {
	held := heldWith(key)
	switch {
	case key.Code == tea.KeyTab && held == 0, moveOf(key) == moveRight, moveOf(key) == moveLineDown:
		d.settings.answer = (d.settings.answer + 1) % leaveAnswers
		return d
	case key.Code == tea.KeyTab && held == tea.ModShift, moveOf(key) == moveLeft, moveOf(key) == moveLineUp:
		d.settings.answer = (d.settings.answer + leaveAnswers - 1) % leaveAnswers
		return d
	case key.Code == tea.KeySpace && held == 0:
		return d.leaveAnswered(d.settings.answer)
	}

	switch known, _ := appKey(key); known {
	case app.KeyEnter:
		return d.leaveAnswered(d.settings.answer)
	case app.KeyEscape:
		d.settings.leaving = false
	}
	return d
}

// leaveAnswered returns the display after the question on leaving was
// answered.
//
//   - Save writes the changes into the settings file. The screen closes, and
//     the bottom line of the reader says where the file is, and that it was
//     made if it was. A file that cannot be written leaves the screen open
//     to say so, with the changes kept for this run.
//   - This run keeps the changes for this run only: the program has them
//     already, all but readerSearch, which it is given now (tried).
//   - Drop gives the program the configuration it had when the screen was
//     opened.
func (d display) leaveAnswered(answer int) display {
	v := d.settings
	d.settings.leaving = false

	switch answer {
	case leaveSave:
		path, created, err := v.base.SaveSettings(v.changes)
		if err != nil {
			return d.saveFailed(err, false)
		}
		conf, err := v.base.WithChanges(v.changes, true)
		if err != nil {
			return d.saveFailed(err, true)
		}
		d = d.configured(conf)
		d.settingsNotice = pathNotice{before: "settings saved to", path: path}
		if created {
			d.settingsNotice = pathNotice{before: "settings file made:", path: path}
		}
	case leaveThisRun:
		if conf, err := v.base.WithChanges(v.changes, false); err == nil {
			d = d.configured(conf)
		}
	case leaveDrop:
		d = d.configured(v.base)
	}
	d.settingsOpen = false
	return d
}

// saveFailed returns the display after the changes could not be saved, or
// were saved and the running program could not take them (saved): the
// screen says why, with the path of the file, whether the file is changed,
// and whether the changes are kept for this run, which they are where the
// running program can take them; leaving then asks nothing about them any
// more.
func (d display) saveFailed(err error, saved bool) display {
	conf, keepErr := d.settings.base.WithChanges(d.settings.changes, false)
	if keepErr == nil {
		d.settings.base, d.settings.changes = conf, nil
		d.settings.list = conf.Settings()
		d.settings.baseList = d.settings.list
		// what the file says is worked out again: a setting kept for this
		// run is meant to differ from it
		d.settings.fileSays = fileSays(conf, d.settings.list)
		d = d.configured(conf)
	}

	// A refusal before anything is written - a line put meanwhile in a form
	// the list cannot show - leaves the file as it is too.
	notice := pathNotice{before: err.Error()}
	var writeErr *cf.SettingsWriteError
	if errors.As(err, &writeErr) {
		notice = pathNotice{before: "cannot save the settings to", path: writeErr.Path, after: ": " + withoutPath(writeErr.Err).Error()}
	}
	if saved {
		notice.after += "; the file is saved"
	} else {
		notice.after += "; the file is not changed"
	}
	if keepErr == nil {
		notice.after += "; the changes are kept for this run"
	}
	d.settings.notice = notice
	return d
}

// withoutPath returns the reason of an error of the system without the path
// it names, where it names one: the notice names the settings file once,
// and a path of the system's own - a file made beside it - only makes the
// notice longer.
func withoutPath(err error) error {
	switch e := err.(type) {
	case *fs.PathError:
		return e.Err
	case *os.LinkError:
		return e.Err
	}
	return err
}

// previewEnded returns the display after a key or a click while the
// preview is shown: the settings screen again, as it was, and nothing
// else.
func (d display) previewEnded() display {
	d.settings.previewing = false
	return d
}

// settingsWheeled returns the display after a turn of the mouse wheel on the
// settings screen: the setting above or below is selected.
func (d display) settingsWheeled(button tea.MouseButton) display {
	// the wheel in the preview is no key and no click: it neither comes
	// back nor moves anything
	// nor does it move the list under the open list
	if d.settings.leaving || d.settings.typing || d.settings.previewing || d.settings.values.open {
		return d
	}
	switch button {
	case tea.MouseWheelUp:
		return d.settingSelected(d.settings.item - 1)
	case tea.MouseWheelDown:
		return d.settingSelected(d.settings.item + 1)
	}
	return d
}

// settingsClicked returns the display after the left mouse button was
// pressed on the settings screen, in column x of row y of the terminal: a
// click on a row selects it and changes nothing (#231), a click on the
// selected row opens its list where it has one, so that the mouse alone can
// change a setting, and does nothing on a number without one - readerTopLine
// in its pattern form, which has none either, gets the notice of Enter; a
// click on the label (P)review shows the preview as p does. The frame and the empty
// column inside it at each side, the heading of a group and the
// explanation take no clicks. With the question open a click on a button answers it, and
// with the open list open the click is the list's (valuesClicked).
func (d display) settingsClicked(x, y int) display {
	d.settings.notice = pathNotice{}
	if d.settings.leaving {
		if answer, ok := d.leaveButtonAt(x, y); ok {
			return d.leaveAnswered(answer)
		}
		return d
	}
	if d.settings.typing {
		return d
	}
	if d.settings.values.open {
		return d.valuesClicked(x, y)
	}
	if _, label, at := d.settingsHint(); y == d.height-1 && x >= at && x < at+len(label) {
		d.settings.previewing = true
		return d
	}

	top, rows := d.settingsListArea()
	left, _ := d.buffered()
	if x < left || x >= left+d.settingsListWidth() || y < top || y >= top+rows {
		return d
	}
	lines := d.settings.lines()
	line := d.settings.top + y - top
	if line >= len(lines) || lines[line].heading != "" {
		return d
	}
	if item := lines[line].item; item != d.settings.item {
		return d.settingSelected(item)
	}
	s, item := d.settings.selected()
	if _, _, ok := settingValues(s, item); ok {
		d = d.valuesOpened()
		d.settings.values.byClick, d.settings.values.clickX, d.settings.values.clickY = true, x, y
	} else if !settingEditable(s) {
		// readerTopLine in its pattern form has no list: the click says why
		// nothing changes, as Enter does
		return d.settingStepped(1)
	}
	return d
}

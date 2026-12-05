package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Writing a changed setting into the settings file (issue #168). The
// promise is the one the file always had: everything a person wrote there
// that was not changed stays byte for byte. Only the line of a changed
// option is rewritten, and on it only the value - and the lines of the
// other of readerBookStyles and readerBoxes, brought into agreement about
// boxes (agreeAboutBoxes); comments, blank lines, the
// order, lines that are not options, a byte order mark and the file's own
// line ends are left as they are.

// SettingsWriteError is what SaveSettings returns when the file cannot be
// read or written. The file is then as it was.
type SettingsWriteError struct {
	// Path is the settings file.
	Path string
	Err  error
}

// Error names the file and says that it is not changed.
func (e *SettingsWriteError) Error() string {
	return "cannot save the settings to " + e.Path + ": " + e.Err.Error() + "; the file is not changed"
}

// Unwrap returns what went wrong.
func (e *SettingsWriteError) Unwrap() error {
	return e.Err
}

// SaveSettings writes changes into the settings file, where this
// configuration reads it, and returns its path, and created if the file was
// not there and was made first, with WriteSettingsFile. conf itself is not
// changed (see WithChanges). Pass only what was changed: a value given with
// -o is written only if it is among changes.
//
// The file is read at the moment of writing, so an edit made to it since
// the start is kept. For each change the last line that sets the option is
// changed, as it is the one the reader goes by; its value is replaced and
// the rest of the line kept. An option without such a line is switched on
// at the last line that has it commented out, "# name = value", and is
// otherwise added at the end. The file is written to a new file beside it
// that then takes its place, with the permission bits it had; a symbolic
// link is written through, so the link stays.
//
// A change the list cannot make (see WithChanges), or of a setting whose
// line in the file is in an expressive form, is an error before anything
// is written. A line too long for the reader (maxSettingsLine) is kept as
// it is and never changed. Any error from the file is a *SettingsWriteError, and the file is then as it
// was; only a file made by created is left, which changes nothing. A file
// larger than maxSettingsFile is such an error.
func (conf *Config) SaveSettings(changes []Change) (path string, created bool, err error) {
	type planned struct {
		row   settingRow
		value string
	}
	plan := make([]planned, 0, len(changes))
	for _, change := range changes {
		row, value, err := checkValue(change)
		if err != nil {
			return conf.SettingsFile(), false, err
		}
		if row.expressive(row.value(conf)) {
			return conf.SettingsFile(), false, &ExpressiveError{Name: row.name}
		}
		plan = append(plan, planned{row, value})
	}

	path = conf.SettingsFile()
	fail := func(err error) (string, bool, error) {
		return path, created, &SettingsWriteError{Path: path, Err: err}
	}

	// A directory that was there at start and is gone, as one given with
	// -config-dir on a drive that went away, is not made again here.
	if conf.settingsDirFound && !exists(conf.settingsPath) {
		return fail(fmt.Errorf("the directory %s is not there any more: %w", conf.settingsPath, fs.ErrNotExist))
	}

	data, err := readWhenFree(path)
	if errors.Is(err, fs.ErrNotExist) {
		var made string
		made, err = conf.WriteSettingsFile()
		var there *SettingsFileExistsError
		switch {
		case err == nil:
			created = true
		case errors.As(err, &there) && there.Target != "":
			// a link that leads nowhere, which -write-config refuses too
			return fail(errors.New("it is " + LinkNowhereText(there.Target)))
		case errors.As(err, &there):
			// made by somebody else meanwhile: it is changed as it is
		default:
			return fail(errors.Unwrap(err))
		}
		path = made
		data, err = readWhenFree(path)
	}
	if err != nil {
		return fail(err)
	}

	text := parseSettingsText(data)
	for _, p := range plan {
		if i := text.obeyed(p.row); i >= 0 && p.row.expressive(text.value(i)) {
			return path, created, &ExpressiveError{Name: p.row.name}
		}
	}
	for _, p := range plan {
		text.set(p.row, p.value)
		text.agreeAboutBoxes(p.row, p.value)
	}

	if err := replaceFile(path, text.bytes()); err != nil {
		return fail(err)
	}
	return path, created, nil
}

// renameFile is os.Rename, a variable so that a test can make it fail.
var renameFile = os.Rename

// renameRetryFor is how long a rename refused with one of renameInUse is
// tried again: the 2 seconds the go command waits out the same refusal
// (cmd/internal/robustio). Another save holds the file for the
// milliseconds it takes to read and replace it; a refusal that lasts is
// told after the wait, as a file held open in an editor or one the user
// may not replace, which Windows refuses with the same error.
var renameRetryFor = 2 * time.Second

// renameWhenFree is renameFile, tried again while it is refused (whenFree).
func renameWhenFree(from, to string) error {
	return whenFree(func() error { return renameFile(from, to) })
}

// maxSettingsFile is the most bytes of a settings file a save reads: it
// holds the file whole, and its new text beside it. The reader at start and
// the settings screen read a file of any size line by line.
const maxSettingsFile = 16 << 20

// errSettingsTooLarge is the refusal to save into a file larger than
// maxSettingsFile.
var errSettingsTooLarge = fmt.Errorf("the file is larger than %d MiB, the most a save reads; change it in an editor",
	maxSettingsFile>>20)

// readFile is readSettingsFile, a variable so that a test can make it fail.
var readFile = readSettingsFile

// readSettingsFile returns the content of the file path, or
// errSettingsTooLarge for one of more than maxSettingsFile bytes.
func readSettingsFile(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxSettingsFile+1))
	if err == nil && len(data) > maxSettingsFile {
		return nil, errSettingsTooLarge
	}
	return data, err
}

// readWhenFree is readFile, tried again while it is refused (whenFree):
// Windows can refuse to open the file while another process replaces it,
// as the go command found (cmd/internal/robustio, ReadFile). A file that
// is not there is not waited for: it is made (SaveSettings).
func readWhenFree(path string) ([]byte, error) {
	var data []byte
	err := whenFree(func() (err error) {
		data, err = readFile(path)
		return err
	})
	return data, err
}

// openFile is os.Open, a variable so that a test can make it fail.
var openFile = os.Open

// openWhenFree is openFile, tried again while it is refused (whenFree), as
// readWhenFree is: for the read of the settings at start and the settings
// screen's.
func openWhenFree(path string) (*os.File, error) {
	var file *os.File
	err := whenFree(func() (err error) {
		file, err = openFile(path)
		return err
	})
	return file, err
}

// whenFree calls op, and again for renameRetryFor, at growing intervals,
// while it fails with one of renameInUse; the last error is returned.
func whenFree(op func() error) error {
	deadline := time.Now().Add(renameRetryFor)
	wait := time.Millisecond
	for {
		err := op()
		inUse := slices.ContainsFunc(renameInUse, func(e error) bool { return errors.Is(err, e) })
		if err == nil || !inUse || time.Now().Add(wait).After(deadline) {
			return err
		}

		time.Sleep(wait)
		wait = min(2*wait, 100*time.Millisecond)
	}
}

// replaceFile writes data to a new file beside path, the file a symbolic
// link path leads to, and moves it onto that file with its permission bits.
// A file without the owner's right to write is not replaced.
func replaceFile(path string, data []byte) error {
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}

	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.Mode().Perm()&0o200 == 0 {
		return fmt.Errorf("the file is read-only: %w", fs.ErrPermission)
	}

	removeStaleTemps(filepath.Dir(path), filepath.Base(path), time.Now())

	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}

	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Chmod(info.Mode().Perm())
	}
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = renameWhenFree(tmp.Name(), path)
	}

	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}

// staleTempAge is how old a file a save writes before its move must be for
// a later save to remove it: a save that was killed left it. A save in
// another running reader holds its own for the milliseconds of a write and
// at most renameRetryFor more, so one this old is no live save's.
var staleTempAge = 10 * time.Minute

// removeStaleTemps removes from dir what replaceFile left there for the file
// base when a save was killed between its write and its move: a regular
// file "."+base+".NUMBER.tmp", as os.CreateTemp names it, last modified
// more than staleTempAge before now. What cannot be removed is left; it
// does not stop the save.
func removeStaleTemps(dir, base string, now time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}

	prefix := "." + base + "."
	for _, e := range entries {
		number, found := strings.CutPrefix(e.Name(), prefix)
		number, isTemp := strings.CutSuffix(number, ".tmp")
		if !found || !isTemp || number == "" || strings.Trim(number, "0123456789") != "" {
			continue
		}

		// Lstat, not e.Info(): a link is not followed, and on Windows the
		// listing's time can lag behind the file's.
		path := filepath.Join(dir, e.Name())
		info, err := os.Lstat(path)
		if err == nil && info.Mode().IsRegular() && now.Sub(info.ModTime()) > staleTempAge {
			os.Remove(path)
		}
	}
}

// settingsText is the settings file as lines, to change some of them and
// give back every other byte as it was.
type settingsText struct {
	lines []settingsLine
}

// settingsLine is a line of the file: its text, the first with the byte
// order mark if the file has one, and its line end: "\n", "\r\n", or for
// the last line "\r" or nothing. The text is what the reader reads, unless
// long: a line the reader reads past (eachSettingsLine).
type settingsLine struct {
	text, end string
	long      bool
}

// byteOrderMark is what some editors on Windows start a file with.
const byteOrderMark = "\xef\xbb\xbf"

// parseSettingsText splits data into lines as the reader does
// (eachSettingsLine), and marks those it reads past as long.
func parseSettingsText(data []byte) *settingsText {
	text := &settingsText{}
	rest := string(data)
	for rest != "" {
		line, after, found := strings.Cut(rest, "\n")
		l := settingsLine{text: line, long: len(line) > maxSettingsLine}
		switch {
		case strings.HasSuffix(line, "\r") && found:
			l.text, l.end = line[:len(line)-1], "\r\n"
		case found:
			l.end = "\n"
		case strings.HasSuffix(line, "\r"):
			l.text, l.end = line[:len(line)-1], "\r"
		}
		text.lines = append(text.lines, l)
		rest = after
	}
	return text
}

// bytes returns the file.
func (t *settingsText) bytes() []byte {
	var b bytes.Buffer
	for _, l := range t.lines {
		b.WriteString(l.text)
		b.WriteString(l.end)
	}
	return b.Bytes()
}

// body returns the text of line i without a byte order mark, and the mark.
func (t *settingsText) body(i int) (body, mark string) {
	body = t.lines[i].text
	if i == 0 && strings.HasPrefix(body, byteOrderMark) {
		return body[len(byteOrderMark):], byteOrderMark
	}
	return body, ""
}

// optionName returns the name an option line sets, as setOption reads it,
// or false for a comment, a blank line, or a line without "=".
func optionName(body string) (string, bool) {
	trimmed := strings.TrimSpace(body)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "/") {
		return "", false
	}

	name, _, found := strings.Cut(body, "=")
	name = strings.TrimSpace(name)
	return name, found && name != ""
}

// commented returns what follows the single # of a line that is an option
// commented out, "# name = value", with what comes before the #. It is
// false for any other line; a line of ## is explanation.
func commented(body string) (lead, option string, ok bool) {
	rest := strings.TrimLeftFunc(body, unicode.IsSpace)
	if !strings.HasPrefix(rest, "#") || strings.HasPrefix(rest, "##") {
		return "", "", false
	}

	lead = body[:len(body)-len(rest)]
	option = strings.TrimLeftFunc(rest[1:], unicode.IsSpace)
	_, ok = optionName(option)
	return lead, option, ok
}

// value returns the value of option line i, without the spaces around it.
func (t *settingsText) value(i int) string {
	body, _ := t.body(i)
	_, value, _ := strings.Cut(body, "=")
	return strings.TrimSpace(value)
}

// find returns the last line that sets row's option and, with valid, has a
// value the reader takes; -1 if there is none. A long line sets nothing, as
// the reader reads past it.
func (t *settingsText) find(row settingRow, valid bool) int {
	for i := len(t.lines) - 1; i >= 0; i-- {
		body, _ := t.body(i)
		if name, ok := optionName(body); ok && !t.lines[i].long && strings.EqualFold(name, row.name) &&
			(!valid || row.readerTakes(t.value(i))) {
			return i
		}
	}
	return -1
}

// obeyed returns the line whose value of row's option the reader goes by:
// the last with a value it takes; -1 if there is none.
func (t *settingsText) obeyed(row settingRow) int {
	return t.find(row, true)
}

// set gives row's option value: on its last line, else on the last line
// that has it commented out, else on a line added at the end.
func (t *settingsText) set(row settingRow, value string) {
	if i := t.find(row, false); i >= 0 {
		body, mark := t.body(i)
		t.lines[i].text = mark + withValue(row, body, value)
		return
	}

	for i := len(t.lines) - 1; i >= 0; i-- {
		body, mark := t.body(i)
		if lead, option, ok := commented(body); ok && !t.lines[i].long {
			if name, _ := optionName(option); strings.EqualFold(name, row.name) {
				t.lines[i].text = mark + lead + withValue(row, option, value)
				return
			}
		}
	}

	t.add(row.name + " = " + value)
}

// add puts line at the end, after a line end for the last line if it has
// none. The new line ends as the others do; it has no line end if the last
// line had none.
func (t *settingsText) add(line string) {
	end := "\n"
	for i := len(t.lines) - 1; i >= 0; i-- {
		if strings.HasSuffix(t.lines[i].end, "\n") {
			end = t.lines[i].end
			break
		}
	}

	newEnd := end
	if n := len(t.lines); n > 0 && !strings.HasSuffix(t.lines[n-1].end, "\n") {
		newEnd = ""
		if t.lines[n-1].end == "\r" {
			t.lines[n-1].end = "\r\n"
		} else {
			t.lines[n-1].end = end
		}
	}
	t.lines = append(t.lines, settingsLine{text: line, end: newEnd})
}

// withValue returns option, "name = value", with its value replaced by
// value; the name and the spaces around the value stay. An on or off value
// is written as the one it replaces is: 1 or 0, on or off, true or false.
func withValue(row settingRow, option, value string) string {
	name, old, _ := strings.Cut(option, "=")
	trimmed := strings.TrimLeftFunc(old, unicode.IsSpace)
	before := old[:len(old)-len(trimmed)]
	trimmed = strings.TrimRightFunc(trimmed, unicode.IsSpace)
	after := old[len(before)+len(trimmed):]

	if trimmed == "" && before == "" && strings.TrimRightFunc(name, unicode.IsSpace) != name {
		before = " "
	}
	if row.kind == KindOnOff {
		value = spelledLike(trimmed, value == onOffChoices[1])
	}
	return name + "=" + before + value + after
}

// onOffSpellings are the pairs of values of an option that is on or off,
// off first.
var onOffSpellings = [][2]string{{"0", "1"}, {"off", "on"}, {"false", "true"}}

// spelledLike returns on in the spelling of old: 1 or 0 for 1 or 0, and so
// on; on or off where old is none of these.
func spelledLike(old string, on bool) string {
	pair := onOffSpellings[1]
	for _, p := range onOffSpellings {
		if strings.EqualFold(old, p[0]) || strings.EqualFold(old, p[1]) {
			pair = p
		}
	}
	if on {
		return pair[1]
	}
	return pair[0]
}

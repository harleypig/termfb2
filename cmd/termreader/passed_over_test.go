package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harleypig/termreader"
	"github.com/harleypig/termreader/internal/testsupport"
)

// -show-passed-over tells the session to say, as a book opens, what of its
// styles was passed over (#190, decision 5), with the looks part of
// readerBookStyles on or off; without it nothing is said.
//
// Falsifier: the option not declared (a usage error), or declared and not
// handed to the session (main without TellPassedOver), or the book read
// without its form with the looks part off (ReadsForm not used).
func TestShowPassedOverReachesTheReader(t *testing.T) {
	dir := t.TempDir()
	book := testsupport.WriteFile(t, filepath.Join(dir, "cascade.epub"), testsupport.BuildKind(t, "epub-style-cascade").Data)
	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"looks on", []string{"-show-passed-over"}, "styles: 2 passed over, first: OEBPS/cascade.css: "},
		{"looks off", []string{"-show-passed-over", "-o", "readerBookStyles=off"}, "styles: 2 passed over, first: OEBPS/cascade.css: "},
		{"not given", nil, ""},
	} {
		args := append([]string{"-config-dir", filepath.Join(dir, c.name)}, c.args...)
		code, _, stderr, ui := runToBuffers(t, append(args, book)...)
		if code != 0 || !ui.started {
			t.Fatalf("%s: exit code %d, UI started %v: %s", c.name, code, ui.started, stderr)
		}
		view, err := ui.session.Start(ui.book, 80, 22)
		if err != nil {
			t.Fatal(err)
		}
		if got := view.PlaceNotice; (c.want == "" && got != "") || !strings.HasPrefix(got, c.want) {
			t.Errorf("%s: the reader says %q, want %q first", c.name, got, c.want)
		}
	}
}

// -show-passed-over is no setting: -write-config does not write it, -paths
// does not show it, -o does not take it, and the settings (the file and
// the settings screen) have no such name. It goes with nothing that ends
// without the reader.
//
// Falsifier: the option made a setting (a name in the settings or the
// example file), or accepted beside -paths, -write-config, -add, -styles
// or -version and silently doing nothing there.
func TestShowPassedOverIsNoSetting(t *testing.T) {
	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf")
	book := sampleBook(t, dir)

	if code, _, stderr, _ := runToBuffers(t, "-config-dir", confDir, "-write-config"); code != 0 {
		t.Fatalf("-write-config: exit code %d: %s", code, stderr)
	}
	written, err := os.ReadFile(filepath.Join(confDir, "termreader.conf"))
	if err != nil {
		t.Fatal(err)
	}
	// the directory of the test is named after the test, and so the option
	_, paths, _, _ := runToBuffers(t, "-config-dir", confDir, "-paths")
	paths = strings.ReplaceAll(paths, dir, "DIR")
	for what, text := range map[string]string{"-write-config": string(written), "the example": termreader.ConfigExample, "-paths": paths} {
		if strings.Contains(strings.ToLower(text), "passed") {
			t.Errorf("%s names the option:\n%s", what, text)
		}
	}

	code, _, _, ui := runToBuffers(t, "-config-dir", confDir, book)
	if code != 0 {
		t.Fatalf("the reader: exit code %d", code)
	}
	for _, s := range ui.conf.Settings() {
		if strings.Contains(strings.ToLower(s.Name), "passed") {
			t.Errorf("a setting %q", s.Name)
		}
	}
	for _, name := range []string{"show-passed-over", "showPassedOver", "passedOver"} {
		if code, _, stderr, _ := runToBuffers(t, "-config-dir", confDir, "-o", name+"=1", book); code != exitUsage || !strings.Contains(stderr, "unknown option") {
			t.Errorf("-o %s=1: exit code %d, %q; want %d and an unknown option", name, code, stderr, exitUsage)
		}
	}

	for _, tt := range []struct {
		args []string
		with string
	}{
		{[]string{"-paths"}, "-paths"},
		{[]string{"-write-config"}, "-write-config"},
		{[]string{"-version"}, "-version"},
		{[]string{"-add", book}, "-add"},
		{[]string{"-styles", book}, "-styles"},
	} {
		args := append([]string{"-config-dir", confDir, "-show-passed-over"}, tt.args...)
		code, stdout, stderr, ui := runToBuffers(t, args...)
		want := "termreader: -show-passed-over and " + tt.with + " cannot be given together\n\n" + usageText
		if code != exitUsage || stdout != "" || stderr != want || ui.started {
			t.Errorf("%v: exit code %d, standard output %q, standard error %q, UI started %v; want %d, nothing, %q",
				tt.args, code, stdout, stderr, ui.started, exitUsage, want)
		}
	}
}

// -h describes the option, under its name, in its place among the others.
// Falsifier: the entry left out of the help.
func TestShowPassedOverInTheHelp(t *testing.T) {
	_, _, stderr, _ := runToBuffers(t, "-h")
	at := strings.Index(stderr, "\n  -show-passed-over\n")
	if at < 0 || at < strings.Index(stderr, "\n  -paths\n") || at > strings.Index(stderr, "\n  -styles BOOK\n") {
		t.Errorf("-h has no entry -show-passed-over between -paths and -styles:\n%s", stderr)
	}
	if !strings.Contains(stderr, "\n       termreader [-config-dir DIR] [-o NAME=VALUE]... -show-passed-over [BOOK]\n") {
		t.Errorf("the usage lines do not show -show-passed-over:\n%s", stderr)
	}
}

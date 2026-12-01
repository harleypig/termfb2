package tui

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// display is one display of the program: the only directory of the module,
// from its root, whose files may import the libraries it draws with.
type display struct {
	// dir is the directory of the package, and of what is below it.
	dir string
	// libraries are the libraries: the import path of a module, or of
	// everything a host or an organisation publishes. An import is of a
	// library if it is that path or below it.
	libraries []string
}

// displays are the displays of the program. There are two while the UI
// library is replaced (issue #19): this package, which draws with clui and
// the terminal library under it, and the one that is written with Bubble
// Tea, which may use what Charm publishes, under either of its two names.
// Neither may use the libraries of the other.
var displays = []display{
	{dir: uiPackage, libraries: []string{
		"github.com/VladimirMarkelov/clui",
		"github.com/nsf/termbox-go",
	}},
	{dir: "internal/teaui", libraries: []string{
		"charm.land",
		"github.com/charmbracelet",
	}},
}

// uiPackage is the directory of this package from the root of the module.
const uiPackage = "internal/tui"

// moduleRoot returns the directory of the module: the nearest one above the
// directory of this package that has a go.mod.
func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod above the directory of the test")
		}
		dir = parent
	}
}

// uses tells whether an import path is one of the libraries of the display,
// or a package of one.
func (d display) uses(path string) bool {
	for _, library := range d.libraries {
		if path == library || strings.HasPrefix(path, library+"/") {
			return true
		}
	}
	return false
}

// uiImports returns what is wrong in the Go files below root: every import
// of a library of one of the displays in a file that is not of that display,
// as "file: imports path". Every Go file counts, tests and files of any
// build tag and any system as well; only their imports are read.
//
// Left out is what the go command leaves out of a module too: directories
// whose names begin with "." or "_", testdata, vendor, and a directory that
// is a module of its own.
func uiImports(root string, displays []display) ([]string, error) {
	var found []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := entry.Name()
		if entry.IsDir() {
			if path == root {
				return nil
			}
			if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "testdata" || name == "vendor" {
				return fs.SkipDir
			}
			if _, err := os.Stat(filepath.Join(path, "go.mod")); err == nil {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") {
			return nil
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)

		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range file.Imports {
			imported, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			for _, d := range displays {
				if d.uses(imported) && !strings.HasPrefix(rel, d.dir+"/") {
					found = append(found, rel+": imports "+imported)
				}
			}
		}
		return nil
	})

	return found, err
}

// Only a display knows the libraries it draws with (issue #103): everything
// else in the module - the application, the settings, the library of books,
// the parsers, the command, the other display, and the terminal tests, which
// drive the program from outside - is written without them, so that the
// libraries can be replaced by replacing the package. That is what is being
// done (issue #19).
//
// If this fails, the import is not what to argue with. What the file needs
// of the library belongs into the display; the application gives its data as
// it is, in types of its own, and the display translates (see translate.go).
func TestOnlyTheDisplaysImportTheUILibraries(t *testing.T) {
	root := moduleRoot(t)

	// the test itself is in a package it allows: it would not see that
	// package being moved without it
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(uiPackage), "imports_test.go")); err != nil {
		t.Fatalf("this test is not in %s of the module at %s: %v", uiPackage, root, err)
	}
	// a display that is not where the test thinks would be found as a
	// package that may not import its own libraries; say what is wrong
	for _, d := range displays {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(d.dir))); err != nil {
			t.Fatalf("no display in %s of the module at %s: %v", d.dir, root, err)
		}
	}

	found, err := uiImports(root, displays)
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range found {
		t.Errorf("%s: only the display that draws with a UI library may import it and the terminal library under it", problem)
	}
}

// The check finds an import wherever it is and however it is written, and
// leaves alone what it must.
func TestUIImportsFindsThem(t *testing.T) {
	root := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write("go.mod", "module example.test/m\n")
	// allowed
	write("internal/tui/tui.go", "package tui\n\nimport ui \"github.com/VladimirMarkelov/clui\"\n\nvar _ = ui.AlignLeft\n")
	write("internal/tui/sub/sub.go", "package sub\n\nimport _ \"github.com/nsf/termbox-go\"\n")
	write("internal/teaui/teaui.go", "package teaui\n\nimport (\n\ttea \"charm.land/bubbletea/v2\"\n\t\"github.com/charmbracelet/x/ansi\"\n)\n\nvar _, _ = tea.Quit, ansi.ResetStyle\n")
	write("internal/teaui/teaui_test.go", "package teaui\n\nimport uv \"github.com/charmbracelet/ultraviolet\"\n")
	write("internal/teaui/sub/sub.go", "package sub\n\nimport _ \"charm.land/lipgloss/v2\"\n")
	// not allowed
	write("internal/app/logic.go", "package app\n\nimport (\n\t\"fmt\"\n\n\tterm \"github.com/nsf/termbox-go\"\n)\n\nvar _ = fmt.Sprint(term.KeyEsc)\n")
	write("internal/app/logic_test.go", "package app\n\nimport ui \"github.com/VladimirMarkelov/clui\"\n")
	write("internal/config/config.go", "package config\n\nimport \"github.com/VladimirMarkelov/clui\"\n")
	write("internal/termtest/keys_test.go", "//go:build terminal\n\npackage termtest\n\nimport `github.com/nsf/termbox-go`\n")
	write("internal/app/draw_windows.go", "package app\n\nimport . \"github.com/nsf/termbox-go\"\n")
	write("cmd/termfb2/main.go", "package main\n\nimport _ \"github.com/VladimirMarkelov/clui/sub\"\n")
	write("internal/tuiother/other.go", "package tuiother\n\nimport _ \"github.com/nsf/termbox-go\"\n")
	write("internal/app/session.go", "package app\n\nimport tea \"charm.land/bubbletea/v2\"\n")
	write("internal/config/colour.go", "package config\n\nimport \"github.com/charmbracelet/x/ansi\"\n")
	write("internal/config/colour_test.go", "package config\n\nimport \"charm.land/lipgloss/v2\"\n")
	write("internal/termtest/screen_test.go", "//go:build terminal\n\npackage termtest\n\nimport `github.com/charmbracelet/x/vt`\n")
	write("cmd/termfb2/display.go", "package main\n\nimport _ \"charm.land/bubbles/v2/table\"\n")
	write("internal/teauiother/other.go", "package teauiother\n\nimport _ \"github.com/charmbracelet/colorprofile\"\n")
	// neither display may draw with the libraries of the other
	write("internal/tui/tea.go", "package tui\n\nimport _ \"charm.land/bubbletea/v2\"\n")
	write("internal/teaui/clui.go", "package teaui\n\nimport _ \"github.com/VladimirMarkelov/clui\"\n")
	write("internal/teaui/term_test.go", "package teaui\n\nimport _ \"github.com/nsf/termbox-go\"\n")
	// nothing wrong: other packages, the name in a comment or in a string,
	// and a name that only begins like a library
	write("internal/db/db.go", "package db\n\n// clui: github.com/VladimirMarkelov/clui\n// charm.land/bubbletea/v2\nimport \"strings\"\n\nvar _ = strings.ToLower(\"github.com/nsf/termbox-go charm.land/bubbletea/v2\")\n")
	write("internal/common/common.go", "package common\n\nimport (\n\t_ \"charm.landing/bubbletea\"\n\t_ \"github.com/charmbraceletx/ansi\"\n\t_ \"github.com/nsf/termbox-go-other\"\n)\n")
	// what is no part of the module
	write("internal/app/testdata/data.go", "package data\n\nimport _ \"github.com/nsf/termbox-go\"\n")
	write(".claude/worktrees/other/internal/app/logic.go", "package app\n\nimport _ \"github.com/nsf/termbox-go\"\n")
	write("_old/old.go", "package old\n\nimport _ \"github.com/nsf/termbox-go\"\n")
	write("vendor/github.com/nsf/termbox-go/api.go", "package termbox\n\nimport _ \"github.com/nsf/termbox-go\"\n")
	write("vendor/charm.land/bubbletea/v2/tea.go", "package tea\n\nimport _ \"github.com/charmbracelet/x/ansi\"\n")
	write("tools/go.mod", "module example.test/tools\n")
	write("tools/tool.go", "package main\n\nimport (\n\t_ \"charm.land/bubbletea/v2\"\n\t_ \"github.com/nsf/termbox-go\"\n)\n")
	write("README.md", "import \"github.com/nsf/termbox-go\"\nimport \"charm.land/bubbletea/v2\"\n")

	want := []string{
		"cmd/termfb2/display.go: imports charm.land/bubbles/v2/table",
		"cmd/termfb2/main.go: imports github.com/VladimirMarkelov/clui/sub",
		"internal/app/draw_windows.go: imports github.com/nsf/termbox-go",
		"internal/app/logic.go: imports github.com/nsf/termbox-go",
		"internal/app/logic_test.go: imports github.com/VladimirMarkelov/clui",
		"internal/app/session.go: imports charm.land/bubbletea/v2",
		"internal/config/colour.go: imports github.com/charmbracelet/x/ansi",
		"internal/config/colour_test.go: imports charm.land/lipgloss/v2",
		"internal/config/config.go: imports github.com/VladimirMarkelov/clui",
		"internal/teaui/clui.go: imports github.com/VladimirMarkelov/clui",
		"internal/teaui/term_test.go: imports github.com/nsf/termbox-go",
		"internal/teauiother/other.go: imports github.com/charmbracelet/colorprofile",
		"internal/termtest/keys_test.go: imports github.com/nsf/termbox-go",
		"internal/termtest/screen_test.go: imports github.com/charmbracelet/x/vt",
		"internal/tui/tea.go: imports charm.land/bubbletea/v2",
		"internal/tuiother/other.go: imports github.com/nsf/termbox-go",
	}
	got, err := uiImports(root, displays)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("found:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	// a file that is not Go is an error, not a file without imports
	write("internal/app/broken.go", "this is not Go\n")
	if _, err := uiImports(root, displays); err == nil {
		t.Error("a file that cannot be read as Go is passed over")
	}
}

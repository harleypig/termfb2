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

// uiLibraries are the libraries the program draws with: the UI library and
// the terminal library under it.
var uiLibraries = []string{
	"github.com/VladimirMarkelov/clui",
	"github.com/nsf/termbox-go",
}

// uiPackage is the only directory of the module, from its root, whose files
// may import them: this package.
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

// isUILibrary tells whether an import path is one of the libraries, or a
// package of one.
func isUILibrary(path string) bool {
	for _, library := range uiLibraries {
		if path == library || strings.HasPrefix(path, library+"/") {
			return true
		}
	}
	return false
}

// uiImports returns what is wrong in the Go files below root: every import
// of a UI library in a file that is not of the package allowed, as "file:
// imports path". Every Go file counts, tests and files of any build tag and
// any system as well; only their imports are read.
//
// Left out is what the go command leaves out of a module too: directories
// whose names begin with "." or "_", testdata, vendor, and a directory that
// is a module of its own.
func uiImports(root, allowed string) ([]string, error) {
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
		if strings.HasPrefix(rel, allowed+"/") {
			return nil
		}

		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range file.Imports {
			imported, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			if isUILibrary(imported) {
				found = append(found, rel+": imports "+imported)
			}
		}
		return nil
	})

	return found, err
}

// Only this package knows the UI library and the terminal library (issue
// #103): everything else in the module - the application, the settings, the
// library of books, the parsers, the command, and the terminal tests, which
// drive the program from outside - is written without them, so that the
// libraries can be replaced by replacing this package.
//
// If this fails, the import is not what to argue with. What the file needs
// of the library belongs here; the application gives its data as it is, in
// types of its own, and this package translates (see translate.go).
func TestOnlyThisPackageImportsTheUILibraries(t *testing.T) {
	root := moduleRoot(t)

	// the test itself is in the package it allows: it would not see that
	// package being moved without it
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(uiPackage), "imports_test.go")); err != nil {
		t.Fatalf("this test is not in %s of the module at %s: %v", uiPackage, root, err)
	}

	found, err := uiImports(root, uiPackage)
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range found {
		t.Errorf("%s: only %s may import the UI library and the terminal library", problem, uiPackage)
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
	// not allowed
	write("internal/app/logic.go", "package app\n\nimport (\n\t\"fmt\"\n\n\tterm \"github.com/nsf/termbox-go\"\n)\n\nvar _ = fmt.Sprint(term.KeyEsc)\n")
	write("internal/app/logic_test.go", "package app\n\nimport ui \"github.com/VladimirMarkelov/clui\"\n")
	write("internal/config/config.go", "package config\n\nimport \"github.com/VladimirMarkelov/clui\"\n")
	write("internal/termtest/keys_test.go", "//go:build terminal\n\npackage termtest\n\nimport `github.com/nsf/termbox-go`\n")
	write("internal/app/draw_windows.go", "package app\n\nimport . \"github.com/nsf/termbox-go\"\n")
	write("cmd/termfb2/main.go", "package main\n\nimport _ \"github.com/VladimirMarkelov/clui/sub\"\n")
	write("internal/tuiother/other.go", "package tuiother\n\nimport _ \"github.com/nsf/termbox-go\"\n")
	// nothing wrong: other packages, the name in a comment or in a string,
	// and a name that only begins like a library
	write("internal/db/db.go", "package db\n\n// clui: github.com/VladimirMarkelov/clui\nimport \"strings\"\n\nvar _ = strings.ToLower(\"github.com/nsf/termbox-go\")\n")
	write("internal/common/common.go", "package common\n\nimport _ \"github.com/nsf/termbox-go-other\"\n")
	// what is no part of the module
	write("internal/app/testdata/data.go", "package data\n\nimport _ \"github.com/nsf/termbox-go\"\n")
	write(".claude/worktrees/other/internal/app/logic.go", "package app\n\nimport _ \"github.com/nsf/termbox-go\"\n")
	write("_old/old.go", "package old\n\nimport _ \"github.com/nsf/termbox-go\"\n")
	write("vendor/github.com/nsf/termbox-go/api.go", "package termbox\n\nimport _ \"github.com/nsf/termbox-go\"\n")
	write("tools/go.mod", "module example.test/tools\n")
	write("tools/tool.go", "package main\n\nimport _ \"github.com/nsf/termbox-go\"\n")
	write("README.md", "import \"github.com/nsf/termbox-go\"\n")

	want := []string{
		"cmd/termfb2/main.go: imports github.com/VladimirMarkelov/clui/sub",
		"internal/app/draw_windows.go: imports github.com/nsf/termbox-go",
		"internal/app/logic.go: imports github.com/nsf/termbox-go",
		"internal/app/logic_test.go: imports github.com/VladimirMarkelov/clui",
		"internal/config/config.go: imports github.com/VladimirMarkelov/clui",
		"internal/termtest/keys_test.go: imports github.com/nsf/termbox-go",
		"internal/tuiother/other.go: imports github.com/nsf/termbox-go",
	}
	got, err := uiImports(root, uiPackage)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("found:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	// a file that is not Go is an error, not a file without imports
	write("internal/app/broken.go", "this is not Go\n")
	if _, err := uiImports(root, uiPackage); err == nil {
		t.Error("a file that cannot be read as Go is passed over")
	}
}
